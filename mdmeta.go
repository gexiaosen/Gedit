package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/richmeta"
)

// scanMarkdownMetas splits the gedit block-metadata comments in a Markdown
// source into table, code and image metadata slices, in source order. Bad
// JSON and unknown comments are ignored here; they stay untouched on disk.
func scanMarkdownMetas(src string) (tables []richmeta.Table, codes []richmeta.Code, images []richmeta.Image) {
	for _, c := range richmeta.Scan(src) {
		switch c.Kind {
		case richmeta.KindTable:
			var m richmeta.Table
			if json.Unmarshal([]byte(c.Payload), &m) == nil {
				tables = append(tables, m)
			}
		case richmeta.KindCode:
			var m richmeta.Code
			if json.Unmarshal([]byte(c.Payload), &m) == nil {
				codes = append(codes, m)
			}
		case richmeta.KindImage:
			var m richmeta.Image
			if json.Unmarshal([]byte(c.Payload), &m) == nil {
				images = append(images, m)
			}
		}
	}
	return tables, codes, images
}

// injectMarkdownMetas writes each non-empty metadata comment immediately
// before its nth table, fence or image paragraph. The richtext model has no
// paragraph for comments, so this restores the side metadata on save; the
// table, fence and image body lines are copied byte for byte.
func injectMarkdownMetas(body string, tables []richmeta.Table, codes []richmeta.Code, images []richmeta.Image) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines)+len(tables)+len(codes)+len(images))
	ti, ci, ii := 0, 0, 0
	inFence := false
	for idx, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			if !inFence {
				if ci < len(codes) {
					if l, ok := richmeta.EncodeIf(richmeta.KindCode, codes[ci], richmeta.CodeEmpty(codes[ci])); ok {
						out = append(out, l)
					}
				}
				ci++
				inFence = true
			} else {
				inFence = false
			}
			out = append(out, line)
			continue
		}
		if inFence {
			out = append(out, line)
			continue
		}
		switch {
		case mdTableLine(lines, idx):
			if ti < len(tables) {
				if l, ok := richmeta.EncodeIf(richmeta.KindTable, tables[ti], richmeta.TableEmpty(tables[ti])); ok {
					out = append(out, l)
				}
			}
			ti++
		case strings.Contains(trim, "!["):
			if ii < len(images) {
				if l, ok := richmeta.EncodeIf(richmeta.KindImage, images[ii], richmeta.ImageEmpty(images[ii])); ok {
					out = append(out, l)
				}
			}
			ii++
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// mdTableLine reports whether lines[idx] starts a GFM table: a row containing
// pipes followed by a delimiter row of dashes and optional colons.
func mdTableLine(lines []string, idx int) bool {
	if idx+1 >= len(lines) {
		return false
	}
	header := strings.TrimSpace(lines[idx])
	sep := strings.TrimSpace(lines[idx+1])
	if !strings.Contains(header, "|") || !strings.Contains(sep, "|") {
		return false
	}
	for _, c := range strings.Split(strings.TrimPrefix(strings.TrimSuffix(sep, "|"), "|"), "|") {
		t := strings.TrimSpace(c)
		if t == "" {
			return false
		}
		for _, ch := range t {
			if ch != '-' && ch != ':' {
				return false
			}
		}
	}
	return true
}

// imageMetaAttrs serializes an Image metadata record the way the DocxXML img
// element stores its attributes, so a Markdown attachment and a structured
// image share one BlockMeta shape.
func imageMetaAttrs(m richmeta.Image) (map[string]string, []string) {
	attrs := map[string]string{}
	order := []string{}
	add := func(key, value string) {
		if value == "" {
			return
		}
		attrs[key] = value
		order = append(order, key)
	}
	add("width", m.Width)
	add("align", richmeta.NormalizeAlign(m.Align))
	add("caption", strings.TrimSpace(m.Caption))
	if len(m.Crop) == 4 {
		add("crop", fmt.Sprintf("%g,%g,%g,%g", m.Crop[0], m.Crop[1], m.Crop[2], m.Crop[3]))
	}
	if m.Remote != nil {
		if *m.Remote {
			attrs["remote"] = "true"
		} else {
			attrs["remote"] = "false"
		}
		order = append(order, "remote")
	}
	return attrs, order
}

// imageMetaFromAttrs reverses imageMetaAttrs for an attachment that survived
// a structured round trip.
func imageMetaFromAttrs(attrs map[string]string) richmeta.Image {
	m := richmeta.Image{
		Width:   strings.TrimSpace(attrs["width"]),
		Align:   richmeta.NormalizeAlign(attrs["align"]),
		Caption: strings.TrimSpace(attrs["caption"]),
		Crop:    richmeta.NormalizeCrop(parseCropFractions(attrs["crop"])),
	}
	switch strings.TrimSpace(attrs["remote"]) {
	case "true":
		v := true
		m.Remote = &v
	case "false":
		v := false
		m.Remote = &v
	}
	return m
}

func parseCropFractions(s string) []float64 {
	parts := strings.Split(s, ",")
	out := make([]float64, len(parts))
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return nil
		}
		out[i] = v
	}
	return out
}

// attachMarkdownImageMetas aligns the loaded image metadata with the image
// attachments in parse order, so the property popover and save round trip work
// on Markdown documents the same way they do on DocxXML.
func (a *app) attachMarkdownImageMetas(doc *richtext.Document, metas []richmeta.Image) {
	if doc == nil {
		return
	}
	text := doc.Text()
	n := 0
	for _, r := range text.Runs(0, text.Len()) {
		at := r.Attributes.Attachment
		if at == nil || at.URL == "" || docxml.AttachmentMeta(at) != nil {
			continue
		}
		if n >= len(metas) {
			return
		}
		m := metas[n]
		n++
		if richmeta.ImageEmpty(m) {
			continue
		}
		attrs, order := imageMetaAttrs(m)
		at.Data = docxml.NewBlockMeta("img", attrs, order, false)
	}
}

// imageMetasFromDoc collects the image metadata from the editor's attachments
// in order; it is the source of the image comments written back on save.
func imageMetasFromDoc(doc *richtext.Document) []richmeta.Image {
	if doc == nil {
		return nil
	}
	var out []richmeta.Image
	text := doc.Text()
	for _, r := range text.Runs(0, text.Len()) {
		at := r.Attributes.Attachment
		meta := docxml.AttachmentMeta(at)
		if at == nil || meta == nil || meta.Kind != "img" {
			continue
		}
		out = append(out, imageMetaFromAttrs(meta.Attrs))
	}
	return out
}
