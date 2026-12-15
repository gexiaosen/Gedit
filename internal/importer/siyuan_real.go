package importer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// SiYuan stores one document per .sy file as a JSON array whose first element
// is the NodeDocument block; every block uses PascalCase keys (Type, Children,
// Data, Properties). The legacy lowercase reader in siyuan.go covers
// hand-written or exported JSON, but a real workspace only ever uses this
// shape, so it gets its own converter.
//
// Everything here is deliberately read-only over a generic map: SiYuan keeps
// adding block types, and an unknown type must degrade to its children rather
// than abort the import.

// syInlineRef matches an inline block reference, ((id "anchor")), which has no
// Markdown equivalent: the anchor text survives, the id goes away.
var syInlineRef = regexp.MustCompile(`\(\((\d{14}-[0-9a-z]+)\s+"([^"]*)"\)\)`)

// syInlineBlockRef matches ((id)) without anchor text.
var syInlineBlockRef = regexp.MustCompile(`\(\((\d{14}-[0-9a-z]+)\)\)`)

// convertSiyuanReal converts a real .sy file. ok is false when the bytes are
// not the NodeDocument array shape, so the caller can fall back to the legacy
// reader.
func convertSiyuanReal(data []byte) (title, markdown string, unsupported []string, ok bool, err error) {
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return "", "", nil, false, err
	}
	arr, isArr := root.([]any)
	if !isArr {
		return "", "", nil, false, fmt.Errorf("not a block array")
	}
	if len(arr) == 0 {
		return "", "", nil, false, fmt.Errorf("empty block array")
	}
	doc, isMap := arr[0].(map[string]any)
	if !isMap || !strings.HasPrefix(syType(doc), "node") {
		return "", "", nil, false, fmt.Errorf("first block is not a document")
	}
	title = syProperties(doc)["title"]
	seen := map[string]bool{}
	var groups []string
	for _, child := range syChildren(doc) {
		if block := renderSyNode(child, 0, seen); len(block) > 0 {
			// Blocks are separated by a blank line; the lines of one block are
			// not, so tables and code fences stay intact.
			groups = append(groups, strings.Join(block, "\n"))
		}
	}
	return title, strings.TrimSpace(strings.Join(groups, "\n\n")), keysOf(seen), true, nil
}

// keysOf returns the sorted block type names collected while rendering.
func keysOf(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sortStrings(out)
	return out
}

func sortStrings(v []string) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && v[j] < v[j-1]; j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}

// renderSyNode converts one block to Markdown lines. depth is the list nesting
// level; unhandled types are recorded in unsupported and their children are
// still walked so nothing silently disappears.
func renderSyNode(node any, depth int, unsupported map[string]bool) []string {
	m, ok := node.(map[string]any)
	if !ok {
		return nil
	}
	typ := syType(m)
	props := syProperties(m)
	data := syData(m)
	indent := strings.Repeat("  ", depth)

	switch typ {
	case "nodedocument":
		return renderNodeChildren(m, depth, unsupported)

	case "nodeparagraph":
		text := syInline(data)
		if strings.TrimSpace(text) == "" {
			// An empty paragraph that only hosts an image or math block still
			// has children worth keeping.
			return renderNodeChildren(m, depth, unsupported)
		}
		return prefixLines(indent, text)

	case "nodeheading":
		level := syInt(m, "HeadingLevel", "headingLevel")
		if level < 1 || level > 6 {
			level = 2
		}
		return []string{strings.Repeat("#", level) + " " + syInline(data)}

	case "nodelist":
		return renderSyList(m, depth, unsupported)

	case "nolistitem", "nodelistitem":
		return renderNodeChildren(m, depth, unsupported)

	case "nodeblockquote":
		return quoteLines(renderNodeChildren(m, 0, unsupported))

	case "nodecodeblock":
		lang := props["language"]
		if lang == "" {
			lang = props["lang"]
		}
		return []string{"```" + lang, strings.TrimRight(data, "\n"), "```"}

	case "nodemathblock":
		return []string{"$$", strings.TrimSpace(data), "$$"}

	case "nodetable":
		return renderNodeTable(m, unsupported)

	case "nodeimage":
		src := props["src"]
		if src == "" {
			src = data
		}
		if src == "" {
			return nil
		}
		return []string{fmt.Sprintf("![%s](%s)", props["title"], src)}

	case "nodeattributeview":
		// Database blocks are imported as datatable documents by the av
		// pipeline; the block itself contributes no Markdown prose.
		return nil

	case "nodeattachment":
		src := props["src"]
		if src == "" {
			return nil
		}
		label := props["title"]
		if label == "" {
			label = filepath.Base(src)
		}
		return []string{fmt.Sprintf("[%s](%s)", label, src)}

	case "nodethematicbreak":
		return []string{"---"}

	case "nodehtmlblock":
		return []string{strings.TrimSpace(data)}

	case "nodesuperblock":
		return renderNodeChildren(m, depth, unsupported)

	case "nodeiframe":
		if data != "" {
			return []string{fmt.Sprintf("[iframe](%s)", strings.TrimSpace(data))}
		}
		return nil

	case "nodevideoblock", "nodeaudioblock", "nodewidget":
		if src := props["src"]; src != "" {
			return []string{fmt.Sprintf("[%s](%s)", strings.TrimPrefix(strings.ToLower(typ), "node"), src)}
		}
		return renderNodeChildren(m, depth, unsupported)

	case "":
		return renderNodeChildren(m, depth, unsupported)
	}

	// Anything else keeps its text and children so no content is lost, and the
	// block type is listed in the report.
	unsupported[typ] = true
	out := renderNodeChildren(m, depth, unsupported)
	text := strings.TrimSpace(syInline(data))
	// A JSON payload (attribute view, database) is not prose: listing the type
	// in the report is the whole treatment it gets.
	if text != "" && !strings.HasPrefix(text, "{") {
		out = append(prefixLines(indent, text), out...)
	}
	return out
}

func renderNodeChildren(m map[string]any, depth int, unsupported map[string]bool) []string {
	var out []string
	for _, child := range syChildren(m) {
		out = append(out, renderSyNode(child, depth, unsupported)...)
	}
	return out
}

// renderSyList renders a NodeList. SiYuan marks ordered lists with
// ListData.Typ == "o"; everything else is a bullet list.
func renderSyList(m map[string]any, depth int, unsupported map[string]bool) []string {
	ordered := syListOrdered(m)
	var out []string
	n := 0
	for _, child := range syChildren(m) {
		item, ok := child.(map[string]any)
		if !ok {
			continue
		}
		n++
		marker := "- "
		if ordered {
			marker = fmt.Sprintf("%d. ", n)
		}
		pad := strings.Repeat("  ", depth+1)
		body := renderNodeChildren(item, depth+1, unsupported)
		if len(body) == 0 {
			continue
		}
		// The first line carries the marker, nested lines keep their indent.
		first := strings.TrimPrefix(body[0], strings.Repeat("  ", depth+1))
		out = append(out, strings.Repeat("  ", depth)+marker+first)
		out = append(out, body[1:]...)
		_ = pad
	}
	return out
}

func syListOrdered(m map[string]any) bool {
	if ld, ok := m["ListData"].(map[string]any); ok {
		if t, _ := ld["Typ"].(string); strings.EqualFold(t, "o") {
			return true
		}
	}
	if ld, ok := m["listData"].(map[string]any); ok {
		if t, _ := ld["typ"].(string); strings.EqualFold(t, "o") {
			return true
		}
	}
	return false
}

// renderNodeTable turns NodeTable/NodeTableRow/NodeTableCell into a GFM table.
// A cell's children are flattened to one line so the table stays valid.
func renderNodeTable(m map[string]any, unsupported map[string]bool) []string {
	var rows [][]string
	for _, rowNode := range syChildren(m) {
		row, ok := rowNode.(map[string]any)
		if !ok {
			continue
		}
		var cells []string
		for _, cellNode := range syChildren(row) {
			cell, ok := cellNode.(map[string]any)
			if !ok {
				continue
			}
			cells = append(cells, flattenCells(renderNodeChildren(cell, 0, unsupported)))
		}
		if len(cells) > 0 {
			rows = append(rows, cells)
		}
	}
	if len(rows) == 0 {
		return nil
	}
	width := 0
	for _, r := range rows {
		if len(r) > width {
			width = len(r)
		}
	}
	var out []string
	for i, r := range rows {
		for len(r) < width {
			r = append(r, "")
		}
		out = append(out, "| "+strings.Join(r, " | ")+" |")
		if i == 0 {
			sep := make([]string, width)
			for j := range sep {
				sep[j] = "---"
			}
			out = append(out, "| "+strings.Join(sep, " | ")+" |")
		}
	}
	return out
}

func flattenCells(lines []string) string {
	var parts []string
	for _, l := range lines {
		l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "- "))
		if l != "" {
			parts = append(parts, l)
		}
	}
	s := strings.Join(parts, " ")
	return strings.ReplaceAll(strings.ReplaceAll(s, "|", "\\|"), "\n", " ")
}

func prefixLines(prefix, text string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		out = append(out, prefix+l)
	}
	return out
}

func quoteLines(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		out = append(out, "> "+l)
	}
	return out
}

// syInline resolves the inline references SiYuan embeds in Data; the rest of
// the string is already Markdown.
func syInline(s string) string {
	s = syInlineRef.ReplaceAllString(s, "$2")
	s = syInlineBlockRef.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

// syType returns the lowercased block type name.
func syType(m map[string]any) string {
	for _, k := range []string{"Type", "type"} {
		if v, ok := m[k].(string); ok && v != "" {
			return strings.ToLower(v)
		}
	}
	return ""
}

// syData returns a block's text payload across the field names SiYuan uses.
func syData(m map[string]any) string {
	for _, k := range []string{"Data", "data", "Text", "text", "Content", "content", "Markdown", "markdown"} {
		if v, ok := m[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func syProperties(m map[string]any) map[string]string {
	out := map[string]string{}
	for _, k := range []string{"Properties", "properties"} {
		raw, ok := m[k].(map[string]any)
		if !ok {
			continue
		}
		for pk, pv := range raw {
			if s, ok := pv.(string); ok {
				out[strings.ToLower(pk)] = s
			}
		}
	}
	return out
}

func syChildren(m map[string]any) []any {
	for _, k := range []string{"Children", "children", "Blocks", "blocks", "Items", "items"} {
		if v, ok := m[k].([]any); ok {
			return v
		}
	}
	return nil
}

func syInt(m map[string]any, keys ...string) int {
	for _, k := range keys {
		switch v := m[k].(type) {
		case float64:
			return int(v)
		case int:
			return v
		case string:
			if n := atoiPrefixed(v); n > 0 {
				return n
			}
		}
	}
	return 0
}

// loadSiyuanNotebooks reads conf/conf.json for the notebook id → name mapping.
// A missing or unreadable file just yields an empty map: the import then keeps
// the id as the folder name.
func loadSiyuanNotebooks(srcRoot string) map[string]string {
	out := map[string]string{}
	data, err := os.ReadFile(filepath.Join(srcRoot, "conf", "conf.json"))
	if err != nil {
		return out
	}
	var conf struct {
		Notebooks []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Closed bool   `json:"closed"`
		} `json:"notebooks"`
	}
	if err := json.Unmarshal(data, &conf); err != nil {
		return out
	}
	for _, nb := range conf.Notebooks {
		if nb.ID != "" && nb.Name != "" {
			out[nb.ID] = nb.Name
		}
	}
	return out
}
