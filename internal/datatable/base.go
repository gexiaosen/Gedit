package datatable

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// BaseDef is an Obsidian-style `.base` definition recognised as a read-only
// external view. The file itself is never written back: only its filters,
// view presets and visible columns are mirrored into the table pipeline.
type BaseDef struct {
	Rel      string
	Name     string
	Columns  []string
	Filters  []ColumnFilter
	Views    []ViewMeta
	Problems []string
}

// BaseSuffix is the library file extension treated as an external view.
const BaseSuffix = ".base"

// ParseBase parses a `.base` document with a deliberately small YAML
// subset: `key: value`, scalar lists (`- item`) and one level of nested
// maps / lists. Malformed input never panics: what could not be parsed goes
// into Problems and the rest of the definition still applies.
func ParseBase(rel, text string) *BaseDef {
	def := &BaseDef{Rel: rel, Name: baseNameFromRel(rel)}
	root, problems := parseYAMLSubset(text)
	def.Problems = append(def.Problems, problems...)

	if name, ok := scalar(root, "name", "title"); ok && strings.TrimSpace(name) != "" {
		def.Name = strings.TrimSpace(name)
	}
	if cols, ok := stringList(root, "columns"); ok {
		def.Columns = cols
	}
	if filters, ok := filterList(root, "filters"); ok {
		def.Filters = filters
	}
	if views, ok := viewList(root, "views"); ok {
		def.Views = views
	}
	for key := range root {
		switch key {
		case "name", "title", "columns", "filters", "views", "description", "query", "icon":
		default:
			def.Problems = append(def.Problems, "未识别的字段: "+key)
		}
	}
	return def
}

// LoadBaseFile reads and parses one `.base` file under the library root.
// A readable-but-corrupt file still returns a partial BaseDef with Problems;
// only an unreadable file yields an error.
func LoadBaseFile(root, rel string) (*BaseDef, error) {
	abs := filepath.Join(root, filepath.FromSlash(rel))
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	return ParseBase(filepath.ToSlash(rel), string(data)), nil
}

// DiscoverBases walks the library for `.base` files and parses each one.
// Unreadable files are skipped silently; parse warnings stay on the returned
// definition. Results are sorted by relative path for a stable sidebar.
func DiscoverBases(root string) []*BaseDef {
	var out []*BaseDef
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if hiddenFolderEntry(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), BaseSuffix) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		if def, err := LoadBaseFile(root, filepath.ToSlash(rel)); err == nil {
			out = append(out, def)
		}
		return nil
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out
}

// ExternalView turns the base definition into a read-only table view: its
// filters and visible columns apply, the view carries the base name. The
// returned ViewMeta is metadata only and is never persisted back to the file.
func (b *BaseDef) ExternalView() ViewMeta {
	v := ViewMeta{ID: "base:" + b.Rel, Name: b.Name, Type: ViewTable}
	v.Filter.Columns = append(v.Filter.Columns, b.Filters...)
	v.VisibleFields = append(v.VisibleFields, b.Columns...)
	return v
}

func baseNameFromRel(rel string) string {
	base := strings.TrimSuffix(filepath.Base(rel), BaseSuffix)
	if base == "" {
		base = rel
	}
	return base
}

// ---- minimal YAML subset ----

type yamlMap = map[string]any

// parseYAMLSubset splits the document into nested maps, scalar lists and
// map lists. Unknown shapes fall back to an empty map rather than panicking.
func parseYAMLSubset(text string) (yamlMap, []string) {
	lines := splitYAMLLines(text)
	var problems []string
	node, i := parseYAMLBlock(lines, 0, 0, &problems)
	if i < len(lines) {
		problems = append(problems, "存在未解析的行")
	}
	if node == nil {
		node = yamlMap{}
	}
	return node, problems
}

type yamlLine struct {
	indent  int
	content string
	dash    bool
	rest    string // content after the leading "- "
}

func splitYAMLLines(text string) []yamlLine {
	text = strings.TrimPrefix(strings.TrimPrefix(text, "\uFEFF"), "\ufeff")
	var out []yamlLine
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := 0
		for indent < len(line) && line[indent] == ' ' {
			indent++
		}
		dash := false
		rest := trimmed
		if strings.HasPrefix(trimmed, "- ") || trimmed == "-" {
			dash = true
			rest = strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
		}
		out = append(out, yamlLine{indent: indent, content: trimmed, dash: dash, rest: rest})
	}
	return out
}

// parseYAMLBlock parses a map block at the given indent. It returns the map
// and the index of the first line belonging to the parent again.
func parseYAMLBlock(lines []yamlLine, i, indent int, problems *[]string) (yamlMap, int) {
	out := yamlMap{}
	for i < len(lines) {
		line := lines[i]
		if line.indent < indent {
			break
		}
		if line.indent > indent {
			*problems = append(*problems, "缩进异常，已跳过一行")
			i++
			continue
		}
		if line.dash {
			*problems = append(*problems, "列表项出现在映射位置，已跳过")
			i++
			continue
		}
		key, value, found := strings.Cut(line.content, ":")
		if !found {
			*problems = append(*problems, "无法解析的行: "+line.content)
			i++
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(strings.Trim(value, "'\""))
		switch {
		case value != "":
			out[key] = value
			i++
		case i+1 < len(lines) && lines[i+1].indent > indent:
			child := lines[i+1]
			if child.dash {
				if strings.Contains(child.rest, ":") {
					items, next := parseYAMLMapList(lines, i+1, problems)
					out[key] = items
					i = next
				} else {
					items, next := parseYAMLScalarList(lines, i+1)
					out[key] = items
					i = next
				}
			} else {
				childMap, next := parseYAMLBlock(lines, i+1, child.indent, problems)
				out[key] = childMap
				i = next
			}
		default:
			out[key] = ""
			i++
		}
	}
	return out, i
}

// parseYAMLScalarList parses `- item` lines attached to a parent key.
func parseYAMLScalarList(lines []yamlLine, i int) ([]string, int) {
	var out []string
	parent := lines[i].indent
	for i < len(lines) {
		line := lines[i]
		if line.indent < parent || (!line.dash && line.indent == parent) {
			break
		}
		if line.dash {
			out = append(out, strings.TrimSpace(strings.Trim(line.rest, "'\"")))
		}
		i++
	}
	return out, i
}

// parseYAMLMapList parses `- key: value` items whose further `key: value`
// continuation lines sit under the dash. Each item becomes a map.
func parseYAMLMapList(lines []yamlLine, i int, problems *[]string) ([]yamlMap, int) {
	var out []yamlMap
	parent := lines[i].indent
	for i < len(lines) {
		line := lines[i]
		if line.indent < parent || (!line.dash && line.indent <= parent) {
			break
		}
		if !line.dash {
			i++
			continue
		}
		item := yamlMap{}
		if line.rest != "" {
			if k, v, found := strings.Cut(line.rest, ":"); found {
				item[strings.TrimSpace(k)] = strings.TrimSpace(strings.Trim(v, "'\""))
			}
		}
		itemIndent := line.indent
		i++
		for i < len(lines) && lines[i].indent > itemIndent && !lines[i].dash {
			cont := lines[i]
			if k, v, found := strings.Cut(cont.content, ":"); found {
				k = strings.TrimSpace(k)
				v = strings.TrimSpace(strings.Trim(v, "'\""))
				if v == "" && i+1 < len(lines) && lines[i+1].indent > cont.indent {
					// Nested block under a map key (sort, filter, …).
					child := lines[i+1]
					if child.dash && strings.Contains(child.rest, ":") {
						nested, next := parseYAMLMapList(lines, i+1, problems)
						item[k] = nested
						i = next
					} else if child.dash {
						nested, next := parseYAMLScalarList(lines, i+1)
						item[k] = nested
						i = next
					} else {
						nested, next := parseYAMLBlock(lines, i+1, child.indent, problems)
						item[k] = nested
						i = next
					}
				} else {
					item[k] = v
					i++
				}
			} else {
				*problems = append(*problems, "跳过无法解析的映射行: "+cont.content)
				i++
			}
		}
		out = append(out, item)
	}
	return out, i
}

// ---- value coercion ----

func scalar(m yamlMap, keys ...string) (string, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok {
				return s, true
			}
		}
	}
	return "", false
}

func stringList(m yamlMap, keys ...string) ([]string, bool) {
	var v any
	var ok bool
	for _, key := range keys {
		if v, ok = m[key]; ok {
			break
		}
	}
	if !ok {
		return nil, false
	}
	list, ok := v.([]string)
	if ok {
		return list, true
	}
	maps, ok := v.([]yamlMap)
	if ok {
		var out []string
		for _, item := range maps {
			if s, ok := scalar(item, "name", "column"); ok {
				out = append(out, s)
			}
		}
		return out, true
	}
	return nil, false
}

func filterList(m yamlMap, key string) ([]ColumnFilter, bool) {
	v, ok := m[key]
	if !ok {
		return nil, false
	}
	items, ok := v.([]yamlMap)
	if !ok {
		return nil, false
	}
	var out []ColumnFilter
	for _, item := range items {
		col, _ := scalar(item, "column", "field")
		op, _ := scalar(item, "op", "operator")
		if op == "" {
			op = OpContains
		}
		value, _ := scalar(item, "value")
		out = append(out, ColumnFilter{Column: col, Op: op, Value: value})
	}
	return out, true
}

func viewList(m yamlMap, key string) ([]ViewMeta, bool) {
	v, ok := m[key]
	if !ok {
		return nil, false
	}
	items, ok := v.([]yamlMap)
	if !ok {
		return nil, false
	}
	var out []ViewMeta
	for _, item := range items {
		view := ViewMeta{}
		view.Name, _ = scalar(item, "name", "title")
		view.Type, _ = scalar(item, "type", "layout")
		if view.Type == "" {
			view.Type = ViewTable
		}
		view.GroupBy, _ = scalar(item, "groupBy", "group_by")
		view.BoardField, _ = scalar(item, "boardField", "board_field")
		view.CalendarField, _ = scalar(item, "calendarField", "calendar_field")
		if cols, ok := stringList(item, "visibleFields", "columns"); ok {
			view.VisibleFields = cols
		}
		if sortMap, ok := item["sort"].(yamlMap); ok {
			if col, ok := scalar(sortMap, "column", "field"); ok {
				rule := SortRule{Column: col}
				if desc, _ := scalar(sortMap, "desc", "descending"); desc == "true" {
					rule.Desc = true
				}
				view.Sort = []SortRule{rule}
			}
		}
		if filterMap, ok := item["filter"].(yamlMap); ok {
			if cols, ok := filterList(filterMap, "columns"); ok {
				view.Filter.Columns = cols
			}
		}
		out = append(out, view)
	}
	return out, true
}
