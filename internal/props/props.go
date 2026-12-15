// Package props reads and writes the front matter properties Quiet keeps
// on a Markdown document, and builds new documents from templates.
package props

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Props is what the header of a document shows: its tags and aliases, and
// the icon, cover, date and explicit title it asks for.
type Props struct {
	Title   string
	Tags    []string
	Aliases []string
	Icon    string
	Cover   string
	Date    string
}

// Parse reads the front matter of src. A document without front matter
// has no properties.
func Parse(src string) Props {
	front, _, ok := splitFront(src)
	if !ok {
		return Props{}
	}
	var p Props
	lines := strings.Split(front, "\n")
	for i := 0; i < len(lines); i++ {
		key, value, ok := keyLine(lines[i])
		if !ok {
			continue
		}
		switch key {
		case "title":
			p.Title = unquote(strings.TrimSpace(value))
		case "tags", "tag":
			p.Tags, i = readList(lines, i, value)
		case "aliases", "alias":
			p.Aliases, i = readList(lines, i, value)
		case "icon":
			p.Icon = unquote(strings.TrimSpace(value))
		case "cover":
			p.Cover = unquote(strings.TrimSpace(value))
		case "date":
			p.Date = unquote(strings.TrimSpace(value))
		}
	}
	return p
}

// SetTags returns src with its tags replaced. Other front matter keys, the
// rest of the front matter and the body stay as they are. An empty list
// removes the key; when nothing is left the front matter goes too.
func SetTags(src string, tags []string) string {
	return setList(src, "tags", "tag", tags)
}

// SetAliases returns src with its aliases replaced, preserving every other
// front matter key and its original order.
func SetAliases(src string, aliases []string) string {
	return setList(src, "aliases", "alias", aliases)
}

// SetIcon returns src with its icon (an emoji or short glyph) replaced. An
// empty value removes the key.
func SetIcon(src, icon string) string {
	return setScalar(src, "icon", icon)
}

// SetCover returns src with its cover image path replaced. An empty value
// removes the key.
func SetCover(src, cover string) string {
	return setScalar(src, "cover", cover)
}

// SetScalar returns src with one scalar front matter key replaced. An empty
// value removes the key. It is the exported form shared by the CLI `set` and
// `props set` commands; unknown keys are kept verbatim like the known setters.
func SetScalar(src, key, value string) string {
	return setScalar(src, strings.ToLower(strings.TrimSpace(key)), value)
}

// UnsetKey returns src with one front matter key and its value removed. An
// unknown key leaves src unchanged.
func UnsetKey(src, key string) string {
	return setScalar(src, strings.ToLower(strings.TrimSpace(key)), "")
}

// setList replaces the front matter block list stored under canonical (and
// its legacy spelling). Existing lines are kept in their original order;
// only the target key's lines are touched, so unknown keys and YAML order
// survive a write-back.
func setList(src, canonical, legacy string, items []string) string {
	front, body, ok := splitFront(src)
	if !ok {
		if len(items) == 0 {
			return src
		}
		return "---\n" + canonical + ": " + inlineList(items) + "\n---\n" + src
	}
	lines := strings.Split(front, "\n")
	var kept []string
	for i := 0; i < len(lines); i++ {
		key, _, isKey := keyLine(lines[i])
		if !isKey {
			kept = append(kept, lines[i])
			continue
		}
		if key == canonical || key == legacy {
			// Skip the block list the key may own.
			for i+1 < len(lines) && blockItem(lines[i+1]) {
				i++
			}
			if len(items) > 0 {
				kept = append(kept, canonical+": "+inlineList(items))
			}
			continue
		}
		kept = append(kept, lines[i])
	}
	if len(items) > 0 && !hasKey(kept, canonical, legacy) {
		kept = append(kept, canonical+": "+inlineList(items))
	}
	kept = trimBlank(kept)
	if len(kept) == 0 {
		return body
	}
	return "---\n" + strings.Join(kept, "\n") + "\n---\n" + body
}

// setScalar replaces one scalar front matter key, keeping the other lines
// byte-for-byte in place. An empty value removes the key.
func setScalar(src, key, value string) string {
	value = strings.TrimSpace(value)
	front, body, ok := splitFront(src)
	if !ok {
		if value == "" {
			return src
		}
		return "---\n" + key + ": " + quoteScalar(value) + "\n---\n" + src
	}
	lines := strings.Split(front, "\n")
	var kept []string
	found := false
	for i := 0; i < len(lines); i++ {
		k, _, isKey := keyLine(lines[i])
		if !isKey {
			kept = append(kept, lines[i])
			continue
		}
		if k == key {
			found = true
			if value != "" {
				kept = append(kept, key+": "+quoteScalar(value))
			}
			continue
		}
		kept = append(kept, lines[i])
	}
	if value != "" && !found {
		kept = append(kept, key+": "+quoteScalar(value))
	}
	kept = trimBlank(kept)
	if len(kept) == 0 {
		return body
	}
	return "---\n" + strings.Join(kept, "\n") + "\n---\n" + body
}

// quoteScalar wraps a scalar in double quotes when its plain spelling could
// be read as a YAML list, mapping value or comment.
func quoteScalar(v string) string {
	if v == "" {
		return "\"\""
	}
	if strings.ContainsAny(v, ":#\"[]{}") || strings.Contains(v, " ") {
		return "\"" + strings.ReplaceAll(v, "\"", "\\\"") + "\""
	}
	return v
}

// Templates lists the template documents of a library, by display name,
// sorted. Templates live in .gedit/templates and are plain Markdown.
func Templates(root string) ([]string, error) {
	dir := filepath.Join(root, ".gedit", "templates")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if !strings.EqualFold(filepath.Ext(e.Name()), ".md") {
			continue
		}
		names = append(names, strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
	}
	sort.Strings(names)
	return names, nil
}

// TemplatePath returns the on-disk Markdown file for the named template.
func TemplatePath(root, name string) string {
	return filepath.Join(root, ".gedit", "templates", name+".md")
}

// SaveTemplate writes body to .gedit/templates/<name>.md. When overwrite is
// false and the file already exists, a " 2", " 3" … suffix picks a fresh
// name instead of touching the old template. It returns the final path and
// whether an existing template was overwritten.
func SaveTemplate(root, name, body string, overwrite bool) (string, bool, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", false, errors.New("模板名不能为空")
	}
	dir := filepath.Join(root, ".gedit", "templates")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", false, err
	}
	path := TemplatePath(root, name)
	existed := false
	if _, err := os.Stat(path); err == nil {
		existed = true
		if !overwrite {
			for n := 2; ; n++ {
				candidate := filepath.Join(dir, fmt.Sprintf("%s %d.md", name, n))
				if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
					path = candidate
					existed = false
					break
				} else if err != nil {
					return "", false, err
				}
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", false, err
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		return "", false, err
	}
	return path, existed, nil
}

// NewFromTemplate returns the body of a new document built from the named
// template, with its placeholders filled in. A missing template gives a
// plain heading so creating a document never fails.
func NewFromTemplate(root, name, title string, now time.Time) (string, error) {
	if title == "" {
		title = "未命名"
	}
	src := "# {{title}}\n\n"
	if name != "" {
		path := filepath.Join(root, ".gedit", "templates", name+".md")
		data, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if err == nil {
			src = string(data)
		}
	}
	out := RenderTemplate(src, title, now)
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out, nil
}

// placeholderRe matches {{key}} and {{key:layout}} placeholders.
var placeholderRe = regexp.MustCompile(`\{\{\s*([^}]+?)\s*\}\}`)

// RenderTemplate fills the placeholders in a template: {{title}}, {{date}},
// {{time}}, {{datetime}}, {{weekday}}, {{date:2006-01-02}} and the Chinese
// aliases {{标题}}, {{日期}}, {{时间}}, {{星期}}. An unknown placeholder is
// left verbatim, so a template can carry tokens Gedit does not know yet.
func RenderTemplate(src, title string, now time.Time) string {
	return placeholderRe.ReplaceAllStringFunc(src, func(match string) string {
		inner := strings.TrimSuffix(strings.TrimPrefix(match, "{{"), "}}")
		val, ok := placeholderValue(strings.TrimSpace(inner), title, now)
		if !ok {
			return match
		}
		return val
	})
}

func placeholderValue(key, title string, now time.Time) (string, bool) {
	layout := ""
	if i := strings.Index(key, ":"); i >= 0 {
		layout = strings.TrimSpace(key[i+1:])
		key = strings.TrimSpace(key[:i])
	}
	switch key {
	case "title", "标题":
		return title, true
	case "date", "日期":
		if layout != "" {
			return now.Format(layout), true
		}
		return now.Format("2006-01-02"), true
	case "time", "时间":
		return now.Format("15:04:05"), true
	case "datetime":
		return now.Format("2006-01-02 15:04:05"), true
	case "weekday", "星期":
		return chineseWeekday(now), true
	}
	return "", false
}

func chineseWeekday(now time.Time) string {
	return []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[int(now.Weekday())]
}

// splitFront cuts the front matter block of src from its body. The block
// starts with a --- line and ends at the next one; the body starts after
// the closing line.
func splitFront(src string) (front, body string, ok bool) {
	s := strings.ReplaceAll(src, "\r\n", "\n")
	rest := s
	if !strings.HasPrefix(rest, "---\n") {
		return "", s, false
	}
	rest = rest[len("---\n"):]
	index := strings.Index(rest, "\n---\n")
	if index < 0 {
		return "", s, false
	}
	front = rest[:index]
	body = rest[index+len("\n---\n"):]
	return front, body, true
}

// keyLine reads a "key: value" front matter line.
func keyLine(line string) (key, value string, ok bool) {
	if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "-") {
		return "", "", false
	}
	i := strings.Index(line, ":")
	if i <= 0 {
		return "", "", false
	}
	return strings.TrimSpace(line[:i]), line[i+1:], true
}

// readList reads a list value, inline on the key's line or as the block
// of "- item" lines after it, and returns the index of the last line used.
func readList(lines []string, i int, value string) ([]string, int) {
	v := strings.TrimSpace(value)
	if v != "" {
		return listOf(v), i
	}
	var items []string
	j := i + 1
	for j < len(lines) && blockItem(lines[j]) {
		item := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[j]), "-"))
		if item != "" {
			items = append(items, unquote(item))
		}
		j++
	}
	return items, j - 1
}

// listOf reads an inline list: "[a, b]" or "a, b".
func listOf(v string) []string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "[")
	v = strings.TrimSuffix(v, "]")
	var out []string
	for _, part := range strings.Split(v, ",") {
		part = unquote(strings.TrimSpace(part))
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// inlineList writes a list as [a, b], quoting items that need it.
func inlineList(items []string) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			b.WriteString(", ")
		}
		if strings.ContainsAny(item, ",:[]{}#") || strings.Contains(item, " ") {
			b.WriteString("\"" + strings.ReplaceAll(item, "\"", "\\\"") + "\"")
		} else {
			b.WriteString(item)
		}
	}
	b.WriteByte(']')
	return b.String()
}

func blockItem(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "- ")
}

func unquote(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			inner := s[1 : len(s)-1]
			return strings.ReplaceAll(inner, "\\\"", "\"")
		}
	}
	return s
}

func hasKey(lines []string, keys ...string) bool {
	for _, line := range lines {
		key, _, ok := keyLine(line)
		if !ok {
			continue
		}
		for _, k := range keys {
			if key == k {
				return true
			}
		}
	}
	return false
}

func trimBlank(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
