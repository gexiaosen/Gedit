package datatable

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// This file closes the loop between the field type system and the SQLite row
// backend: every field type maps to one declared SQLite column affinity, one
// stored value encoding and one empty-value semantic. The mapping is the
// single source of truth shared by the SQLite store, the CLI and the docs.
//
// Storage principles:
//
//   - The CSV backend stays free-form human-editable: CSV cells are raw text
//     and always round-trip byte-for-byte. Canonical encoding is enforced at
//     the SQLite boundary and by strict writers (CLI --apply, GUI commit).
//   - A value that cannot parse as its declared type is never blanked: the
//     legacy raw string is preserved verbatim and flagged as a fallback, so a
//     migration cannot lose data.
//   - The empty cell is the empty string in every backend. There is no
//     separate NULL column state: NULL and "" mean the same thing (unset),
//     which keeps CSV and SQLite semantics identical.

// TypeSpec describes how one field type is persisted.
type TypeSpec struct {
	Type        FieldType `json:"type"`
	Affinity    string    `json:"sqliteAffinity"`
	Encoding    string    `json:"encoding"`
	Empty       string    `json:"emptySemantics"`
	Stored      bool      `json:"stored"`
	InMemory    bool      `json:"inMemory"`
	Description string    `json:"description"`
}

// TypeSpecs returns the full field-type → SQLite storage mapping. The order
// is stable and powers the CLI `datatable types` report and the docs table.
func TypeSpecs() []TypeSpec {
	return []TypeSpec{
		{
			Type: TypeText, Affinity: "TEXT", Stored: true,
			Encoding:    "UTF-8 文本，原样存储；前后空格保留在 CSV，SQLite 写入前 Trim",
			Empty:       "空字符串等于未设置；NULL 与 '' 等价",
			Description: "单行/多行纯文本，不做解析",
		},
		{
			Type: TypeNumber, Affinity: "REAL", Stored: true,
			Encoding:    "规范化十进制小数（strconv g，最短往返表示）；无法解析的旧值原样保留为文本并标记 fallback",
			Empty:       "空字符串 = 未设置，不参与数值比较与聚合",
			Description: "整数或浮点，排序/比较按数值进行",
		},
		{
			Type: TypeDate, Affinity: "TEXT", Stored: true,
			Encoding:    "日期归一化为 YYYY-MM-DD；含时间的记录归一化为 RFC3339；无法解析的旧值原样保留",
			Empty:       "空字符串 = 未设置；非法日期不落库为 NULL，保留原文等待修正",
			Description: "日期（可选时间），日历/甘特视图按此列落格",
		},
		{
			Type: TypeCheckbox, Affinity: "INTEGER", Stored: true,
			Encoding:    "规范化为 'true' / 'false' 文本标记；SQLite 列声明 INTEGER 亲和；旧值 yes/no/1/0/是/否 迁移时归一化",
			Empty:       "空字符串 = 未勾选（三态中的未设置），与显式 false 区分",
			Description: "布尔勾选；空值与 false 语义不同",
		},
		{
			Type: TypeSelect, Affinity: "TEXT", Stored: true,
			Encoding:    "单个选项值文本；选项列表保存在元数据 JSON，不建关联表",
			Empty:       "空字符串 = 未选择",
			Description: "单选，候选选项来自字段元数据",
		},
		{
			Type: TypeMultiSelect, Affinity: "TEXT", Stored: true,
			Encoding:    "多个选项归一化为以 '|' 分隔的有序去重列表；输入中的逗号/分号/顿号/竖线在写入时拆分",
			Empty:       "空字符串 = 一个都未选；空列表与未设置等价",
			Description: "多选，单元格内保存选项集合",
		},
		{
			Type: TypeURL, Affinity: "TEXT", Stored: true,
			Encoding:    "Trim 后的链接文本；接受 http/https/mailto 等绝对地址或以 / # . ~ 开头的相对路径",
			Empty:       "空字符串 = 未设置",
			Description: "超链接，编辑器做轻量格式校验",
		},
		{
			Type: TypeRelation, Affinity: "TEXT", Stored: true,
			Encoding:    "`<相对路径.csv>@<首列键值>`；目标表与键在打开时解析，不建数据库外键",
			Empty:       "空字符串 = 未关联；缺路径或缺键的单元格标记为损坏引用但保留原文",
			Description: "跨表关联，弱引用、无外键约束",
		},
		{
			Type: TypeNote, Affinity: "TEXT", Stored: true,
			Encoding:    "库内文档的相对路径（与笔记链接同一种引用）；Trim 后存储，不做存在性校验",
			Empty:       "空字符串 = 未链接文档",
			Description: "笔记列，点击跳转到库内另一篇文档（弱引用，无外键约束）",
		},
		{
			Type: TypeFormula, Affinity: "-", Stored: false, InMemory: true,
			Encoding:    "不入库：表达式保存在元数据 JSON，显示值在加载/渲染时重算",
			Empty:       "公式列没有空值概念；公式错误显示错误标签，不影响原始行",
			Description: "虚拟计算列，无物理列",
		},
	}
}

// TypeSpec returns the storage description for one field type, or nil for an
// unknown type.
func TypeSpecOf(typ FieldType) *TypeSpec {
	for i := range TypeSpecs() {
		if TypeSpecs()[i].Type == typ {
			return &TypeSpecs()[i]
		}
	}
	return nil
}

// SQLiteAffinity returns the declared column affinity for a field type.
// Formula fields are virtual and have no physical column.
func SQLiteAffinity(typ FieldType) string {
	if spec := TypeSpecOf(typ); spec != nil {
		return spec.Affinity
	}
	return "TEXT"
}

// IsEmptyValue reports whether a cell counts as unset for its type. Whitespace
// only counts as empty; the checkbox empty-vs-false distinction lives in the
// stored value itself.
func IsEmptyValue(value string) bool {
	return strings.TrimSpace(value) == ""
}

// NormalizeCell applies the type's stored encoding to a raw input. A value
// that does not parse as its declared type is returned unchanged (fallback) so
// migrations and strict loaders never destroy legacy data. The returned
// changed flag tells the caller whether the canonical form differs from the
// input.
func NormalizeCell(typ FieldType, options []string, input string) (value string, changed bool) {
	trimmed := strings.TrimSpace(input)
	if IsEmptyValue(trimmed) {
		if input == "" {
			return "", false
		}
		return "", true
	}
	switch typ {
	case TypeNumber:
		if f, err := strconv.ParseFloat(trimmed, 64); err == nil {
			canon := strconv.FormatFloat(f, 'g', -1, 64)
			return canon, canon != input
		}
		return input, false
	case TypeDate:
		if when, ok := parseDate(trimmed); ok {
			canon := canonicalDate(when)
			return canon, canon != input
		}
		return input, false
	case TypeCheckbox:
		canon := canonicalBool(BoolValue(trimmed))
		return canon, canon != input
	case TypeMultiSelect:
		parts := splitMultiSelect(trimmed)
		canon := strings.Join(parts, "|")
		return canon, canon != input
	case TypeURL, TypeRelation, TypeNote, TypeSelect, TypeText:
		return trimmed, trimmed != input
	case TypeFormula:
		return "", false
	}
	return input, false
}

// AppendMultiSelect adds option to the stored multi-select value, preserving
// the existing order and dropping duplicates; an empty option is ignored.
func AppendMultiSelect(current, option string) string {
	parts := splitMultiSelect(current)
	option = strings.TrimSpace(option)
	if option == "" {
		return strings.Join(parts, "|")
	}
	for _, p := range parts {
		if p == option {
			return strings.Join(parts, "|")
		}
	}
	parts = append(parts, option)
	return strings.Join(parts, "|")
}

// ValidateCell checks a non-empty input against its field type before a
// strict write (GUI commit, CLI --apply). An empty value is always valid and
// stays unset. Select options and relation targets are not validated here:
// their checks are contextual and already surfaced as broken chips or
// warnings in the UI.
func ValidateCell(f Field, input string) error {
	if IsEmptyValue(input) {
		return nil
	}
	trimmed := strings.TrimSpace(input)
	switch f.Type {
	case TypeNumber:
		if _, err := strconv.ParseFloat(trimmed, 64); err != nil {
			return errors.New("不是有效数字")
		}
	case TypeDate:
		if _, ok := parseDate(trimmed); !ok {
			return errors.New("不是有效日期")
		}
	case TypeURL:
		if !validURLish(trimmed) {
			return errors.New("不是有效链接")
		}
	case TypeMultiSelect:
		if len(splitMultiSelect(trimmed)) == 0 {
			return errors.New("多选值为空")
		}
	}
	return nil
}

// canonicalBool renders a checkbox in the stored canonical form.
func canonicalBool(checked bool) string {
	if checked {
		return "true"
	}
	return "false"
}

// canonicalDate renders a parsed date in the stored canonical layout. A
// date-only value keeps the day granularity; a value with a non-zero time
// part keeps RFC3339 so time is not silently dropped.
func canonicalDate(when time.Time) string {
	if when.Hour() == 0 && when.Minute() == 0 && when.Second() == 0 {
		return when.Format("2006-01-02")
	}
	return when.UTC().Format(time.RFC3339)
}

// splitMultiSelect breaks a multiselect cell on the accepted separators,
// trims and de-duplicates the parts while preserving order.
func splitMultiSelect(input string) []string {
	fields := strings.FieldsFunc(input, func(r rune) bool {
		return r == ',' || r == ';' || r == '|' || r == '、' || r == '\n'
	})
	var out []string
	seen := map[string]bool{}
	for _, p := range fields {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// validURLish accepts absolute URLs with a scheme and the relative forms a
// local note library uses: in-page anchors, sibling/parent paths and home
// shortcuts.
func validURLish(v string) bool {
	if i := strings.Index(v, ":"); i > 0 {
		scheme := v[:i]
		alpha := true
		for _, r := range scheme {
			if !(r == '+' || r == '-' || r == '.' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
				alpha = false
				break
			}
		}
		if alpha {
			return true
		}
	}
	return strings.HasPrefix(v, "/") || strings.HasPrefix(v, "#") ||
		strings.HasPrefix(v, ".") || strings.HasPrefix(v, "~")
}

// AddRowWithValues validates every supplied assignment first, then appends an
// empty row and writes the canonical cell values. Field names that do not
// exist, or formula fields, produce an error before the row is appended, so a
// failed write never leaves a half-populated row behind.
func (t *Table) AddRowWithValues(values map[string]string) (int, error) {
	if t.readOnly {
		return -1, errors.New("只读数据源，不能新增行")
	}
	canonical := map[int]string{}
	for name, raw := range values {
		ci := t.ColumnIndex(name)
		if ci < 0 {
			return -1, fmt.Errorf("字段不存在: %s", name)
		}
		f := t.Fields[ci]
		if f.Type == TypeFormula {
			return -1, fmt.Errorf("公式列只读: %s", name)
		}
		if err := ValidateCell(f, raw); err != nil {
			return -1, fmt.Errorf("字段 %s: %w", name, err)
		}
		value, _ := NormalizeCell(f.Type, f.Options, raw)
		canonical[ci] = value
	}
	idx := t.AddRow()
	if idx < 0 {
		return -1, errors.New("无法追加空行")
	}
	for ci, value := range canonical {
		_ = t.SetCell(idx, ci, value)
	}
	return idx, nil
}
