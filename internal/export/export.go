// Package export turns Gedit documents into standalone HTML and imports
// folders of Markdown or DocxXML into a library. The Markdown to HTML renderer
// is hand-written on the standard library: it pulls every piece of text and
// attribute through html.EscapeString and has no third-party dependency.
package export

import (
	"errors"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/gexiaosen/gedit/internal/docxml"
)

// css is the inline stylesheet. It is a constant, so it carries no user data;
// the layout stays a light neutral page with a 720px reading column.
const css = `
:root { color: #1f2328; background: #f6f7f8; }
* { box-sizing: border-box; }
body { margin: 0; background: #f6f7f8; color: #1f2328;
	font: 16px/1.7 -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC",
		"Hiragino Sans GB", "Microsoft YaHei", sans-serif; }
main { max-width: 720px; margin: 0 auto; padding: 32px 24px 64px; background: #fff;
	min-height: 100vh; }
h1, h2, h3, h4, h5, h6 { line-height: 1.3; margin: 1.6em 0 0.6em; }
h1 { font-size: 1.8em; } h2 { font-size: 1.5em; } h3 { font-size: 1.25em; }
p { margin: 0.8em 0; }
a { color: #0969da; text-decoration: none; }
a:hover { text-decoration: underline; }
code { font: 0.875em/1.5 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
	background: #f3f4f6; padding: 0.15em 0.35em; border-radius: 4px; }
pre { margin: 1em 0; padding: 14px 16px; background: #f6f8fa; border-radius: 8px;
	overflow-x: auto; }
pre code { background: none; padding: 0; border-radius: 0; }
.code-lang { margin: 0 0 6px; font: 0.75em/1.4 ui-monospace, SFMono-Regular, Menlo,
	Consolas, monospace; color: #6b7280; text-transform: uppercase; letter-spacing: 0.04em; }
blockquote { margin: 1em 0; padding: 2px 16px; color: #57606a;
	border-left: 3px solid #d0d7de; }
ul, ol { margin: 0.8em 0; padding-left: 1.6em; }
li { margin: 0.3em 0; }
li.task input[type="checkbox"] { margin-right: 0.5em; }
table { border-collapse: collapse; margin: 1em 0; display: block; overflow-x: auto; }
th, td { border: 1px solid #d0d7de; padding: 8px 12px; }
th { background: #f6f8fa; }
img { max-width: 100%; }
`

// MarkdownToHTML renders src as a self-contained HTML document. title goes
// into the <title>; every other piece of text and attribute is escaped by the
// renderer. The document has no external JavaScript or CSS, and image paths
// are left as the relative paths they were.
func MarkdownToHTML(src, title string) string {
	// The front matter is document metadata, not body text: strip it before
	// rendering so YAML keys and values never show up as paragraphs.
	if _, body, ok := splitFrontRaw(src); ok {
		src = body
	}
	var b strings.Builder
	b.WriteString("<!doctype html>\n")
	b.WriteString(`<html lang="zh-CN"><head><meta charset="utf-8">`)
	b.WriteString(`<meta name="viewport" content="width=device-width, initial-scale=1">`)
	b.WriteString("<title>" + html.EscapeString(title) + "</title>")
	b.WriteString("<style>" + css + "</style></head><body><main>")
	writeBlocks(&b, strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n"))
	b.WriteString("</main></body></html>")
	return b.String()
}

// RenderHTML converts one document to a standalone HTML string. A .md file
// is converted as-is; a .xml file goes through docxml.ToMarkdown first. The
// returned HTML is the same document ExportHTML writes to disk.
func RenderHTML(root, rel string) (string, error) {
	src := filepath.Join(root, rel)
	data, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	var md, title string
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".md":
		front, body, hasFront := splitFrontRaw(string(data))
		md = body
		if hasFront {
			title = frontMatterTitle(front)
		}
		if title == "" {
			title = headingTitle(md)
		}
	case ".xml":
		view, err := docxml.ToMarkdown(string(data))
		if err != nil {
			return "", err
		}
		md = view.Markdown
		title = view.Title
	default:
		return "", fmt.Errorf("export: unsupported extension %q", filepath.Ext(rel))
	}
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	}
	return MarkdownToHTML(md, title), nil
}

// ExportHTML converts one document to HTML and writes it to out. A .md file
// is converted as-is; a .xml file goes through docxml.ToMarkdown first. The
// HTML lands in out, creating its parent directory if needed.
func ExportHTML(root, rel, out string) error {
	html, err := RenderHTML(root, rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	return os.WriteFile(out, []byte(html), 0o644)
}

// ExportMarkdown converts one document to Markdown and writes it to out. A
// .md file keeps its front matter verbatim and normalizes only the body's
// line endings and blank lines; a .xml file goes through docxml.ToMarkdown.
// The parent directory of out is created if needed.
func ExportMarkdown(root, rel, out string) error {
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return err
	}
	var md string
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".md", ".markdown":
		md = NormalizeMarkdown(string(data))
	case ".xml":
		view, err := docxml.ToMarkdownExport(string(data))
		if err != nil {
			return err
		}
		var b strings.Builder
		if view.Title != "" {
			b.WriteString("# " + view.Title + "\n\n")
		}
		b.WriteString(strings.TrimSpace(view.Markdown))
		md = b.String()
		if !strings.HasSuffix(md, "\n") {
			md += "\n"
		}
	default:
		return fmt.Errorf("export: unsupported extension %q", filepath.Ext(rel))
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	return os.WriteFile(out, []byte(md), 0o644)
}

// NormalizeMarkdown keeps the front matter block verbatim and tidies the
// body: LF line endings, no trailing spaces, at most one blank line between
// blocks, one final newline. A document without front matter is normalized
// the same way.
func NormalizeMarkdown(src string) string {
	front, body, ok := splitFrontRaw(src)
	body = strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.Split(body, "\n")
	var kept []string
	blanks := 0
	for _, l := range lines {
		l = strings.TrimRight(l, " \t")
		if strings.TrimSpace(l) == "" {
			blanks++
			if blanks <= 1 {
				kept = append(kept, "")
			}
			continue
		}
		blanks = 0
		kept = append(kept, l)
	}
	for len(kept) > 0 && kept[0] == "" {
		kept = kept[1:]
	}
	body = strings.Join(kept, "\n")
	if body != "" && !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	if !ok {
		return body
	}
	return "---\n" + front + "\n---\n" + body
}

// splitFrontRaw cuts the leading front matter block from src, returning the
// block's raw lines (without the --- fences) and the body.
func splitFrontRaw(src string) (front, body string, ok bool) {
	s := strings.ReplaceAll(src, "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") {
		return "", s, false
	}
	rest := s[len("---\n"):]
	i := strings.Index(rest, "\n---")
	if i < 0 {
		return "", s, false
	}
	return rest[:i], rest[i+len("\n---"):], true
}

// ImportReport describes what ImportMarkdown copied and what it left behind.
// Files are destination-relative final paths; Skipped are source-relative
// paths that were not copied.
type ImportReport struct {
	Files   []string
	Skipped []string
}

// ImportMarkdown recursively copies .md and .xml files (together with any
// .assets directory they sit in) from srcRoot into dstRoot, preserving the
// relative directory layout. Hidden directories and other extensions are
// recorded in Skipped. Existing files are never overwritten: a collision is
// renamed "name 2.ext", "name 3.ext", and so on.
func ImportMarkdown(srcRoot, dstRoot string) (ImportReport, error) {
	var rep ImportReport
	srcRoot = filepath.Clean(srcRoot)
	dstRoot = filepath.Clean(dstRoot)
	info, err := os.Stat(srcRoot)
	if err != nil {
		return rep, err
	}
	if !info.IsDir() {
		return rep, fmt.Errorf("import: %s is not a directory", srcRoot)
	}
	if err := os.MkdirAll(dstRoot, 0o755); err != nil {
		return rep, err
	}
	err = filepath.WalkDir(srcRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcRoot, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		parts := strings.Split(rel, string(os.PathSeparator))
		inAssets := false
		for _, p := range parts {
			if p == ".assets" {
				inAssets = true
			}
		}
		hidden := false
		for _, p := range parts {
			if strings.HasPrefix(p, ".") && p != ".assets" {
				hidden = true
			}
		}
		if d.IsDir() {
			if hidden {
				rep.Skipped = append(rep.Skipped, rel)
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if hidden || (!inAssets && ext != ".md" && ext != ".xml") {
			rep.Skipped = append(rep.Skipped, rel)
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		dest := filepath.Join(dstRoot, rel)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		final, err := uniquePath(dest)
		if err != nil {
			return err
		}
		if err := os.WriteFile(final, data, 0o644); err != nil {
			return err
		}
		relFinal, err := filepath.Rel(dstRoot, final)
		if err != nil {
			return err
		}
		rep.Files = append(rep.Files, relFinal)
		return nil
	})
	if err != nil {
		return rep, err
	}
	sort.Strings(rep.Files)
	sort.Strings(rep.Skipped)
	return rep, nil
}

// uniquePath returns dest if it does not exist, otherwise the first free
// sibling "stem 2.ext", "stem 3.ext", ... It never returns an existing path.
func uniquePath(dest string) (string, error) {
	if _, err := os.Stat(dest); errors.Is(err, os.ErrNotExist) {
		return dest, nil
	} else if err != nil {
		return "", err
	}
	dir, base := filepath.Split(dest)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for n := 2; n < 10000; n++ {
		cand := filepath.Join(dir, stem+" "+strconv.Itoa(n)+ext)
		if _, err := os.Stat(cand); errors.Is(err, os.ErrNotExist) {
			return cand, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", errors.New("import: too many file collisions")
}

// frontMatterTitle reads a scalar `title:` value out of the raw front matter
// block (the lines between the --- fences), trimming surrounding quotes. An
// empty or list-valued title leaves the caller to fall back to the heading.
func frontMatterTitle(front string) string {
	for _, line := range strings.Split(front, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		i := strings.IndexByte(line, ':')
		if i <= 0 || !strings.EqualFold(strings.TrimSpace(line[:i]), "title") {
			continue
		}
		v := strings.TrimSpace(line[i+1:])
		if v == "" || strings.HasPrefix(v, "[") || strings.HasPrefix(v, "{") {
			return ""
		}
		return strings.Trim(v, `"'`)
	}
	return ""
}

// headingTitle takes the first Markdown heading as the document title, with
// inline markers stripped lightly.
func headingTitle(md string) string {
	for _, line := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		trim := strings.TrimSpace(line)
		if !strings.HasPrefix(trim, "#") {
			continue
		}
		level := 0
		for level < len(trim) && trim[level] == '#' {
			level++
		}
		if level == 0 || level > 6 || level == len(trim) || trim[level] != ' ' {
			continue
		}
		t := strings.TrimSpace(trim[level+1:])
		t = strings.ReplaceAll(t, "`", "")
		t = strings.ReplaceAll(t, "*", "")
		t = strings.ReplaceAll(t, "_", "")
		t = strings.ReplaceAll(t, "~~", "")
		return t
	}
	return ""
}
