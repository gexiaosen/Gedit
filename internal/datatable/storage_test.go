package datatable

import (
	"testing"
)

func TestTypeSpecMapping(t *testing.T) {
	specs := TypeSpecs()
	seen := map[FieldType]TypeSpec{}
	for _, s := range specs {
		seen[s.Type] = s
		if s.Stored && s.Affinity == "" {
			t.Errorf("类型 %s 缺少 SQLite 亲和", s.Type)
		}
		if s.Encoding == "" || s.Empty == "" {
			t.Errorf("类型 %s 缺少编码/空值语义说明", s.Type)
		}
	}
	for _, typ := range []FieldType{TypeText, TypeNumber, TypeDate, TypeCheckbox, TypeSelect,
		TypeMultiSelect, TypeURL, TypeRelation, TypeNote, TypeFormula} {
		if _, ok := seen[typ]; !ok {
			t.Errorf("映射表缺少类型 %s", typ)
		}
	}
	if seen[TypeNumber].Affinity != "REAL" {
		t.Errorf("number affinity = %q", seen[TypeNumber].Affinity)
	}
	if seen[TypeCheckbox].Affinity != "INTEGER" {
		t.Errorf("checkbox affinity = %q", seen[TypeCheckbox].Affinity)
	}
	if seen[TypeFormula].Stored {
		t.Error("公式列不应物理存储")
	}
	for _, typ := range []FieldType{TypeText, TypeNumber, TypeDate, TypeSelect, TypeMultiSelect, TypeURL, TypeRelation, TypeNote} {
		if !seen[typ].Stored {
			t.Errorf("类型 %s 应物理存储", typ)
		}
	}
}

func TestNoteTypeStoredAndTrimmed(t *testing.T) {
	spec := TypeSpecOf(TypeNote)
	if spec == nil || !spec.Stored || spec.Affinity != "TEXT" {
		t.Fatalf("note spec = %+v", spec)
	}
	if !ValidType("note") {
		t.Fatal("note 未登记为合法字段类型")
	}
	v, changed := NormalizeCell(TypeNote, nil, "  笔记.md  ")
	if v != "笔记.md" || !changed {
		t.Fatalf("note normalize = %q, changed %v", v, changed)
	}
}

func TestNormalizeCell(t *testing.T) {
	cases := []struct {
		typ   FieldType
		input string
		want  string
	}{
		{TypeCheckbox, "yes", "true"},
		{TypeCheckbox, "否", "false"},
		{TypeCheckbox, "", ""},
		{TypeDate, "2026/12/1", "2026-12-01"},
		{TypeDate, "2026.1.2", "2026-01-02"},
		{TypeNumber, "12.00", "12"},
		{TypeNumber, "N/A", "N/A"}, // 无法解析：原样保留，不丢数据
		{TypeMultiSelect, "后端, 前端;后端", "后端|前端"},
		{TypeURL, "  https://example.com/a ", "https://example.com/a"},
		{TypeText, "  原文 ", "原文"},
	}
	for _, c := range cases {
		got, _ := NormalizeCell(c.typ, nil, c.input)
		if got != c.want {
			t.Errorf("NormalizeCell(%s, %q) = %q, want %q", c.typ, c.input, got, c.want)
		}
	}
}

func TestValidateCell(t *testing.T) {
	ok := []struct {
		typ   FieldType
		value string
	}{
		{TypeNumber, "42"}, {TypeNumber, ""},
		{TypeDate, "2026-12-15"}, {TypeDate, ""},
		{TypeURL, "https://x.io"}, {TypeURL, "#anchor"}, {TypeURL, ""},
		{TypeCheckbox, "是"}, {TypeMultiSelect, "a;b"},
	}
	for _, c := range ok {
		f := Field{Type: c.typ}
		if err := ValidateCell(f, c.value); err != nil {
			t.Errorf("ValidateCell(%s, %q) 不应报错: %v", c.typ, c.value, err)
		}
	}
	bad := []struct {
		typ   FieldType
		value string
	}{
		{TypeNumber, "abc"},
		{TypeDate, "昨天"},
		{TypeURL, "not a url"},
	}
	for _, c := range bad {
		f := Field{Type: c.typ}
		if err := ValidateCell(f, c.value); err == nil {
			t.Errorf("ValidateCell(%s, %q) 应报错", c.typ, c.value)
		}
	}
}

func TestAddRowWithValues(t *testing.T) {
	tbl := newTable("v.csv", []Field{
		{Name: "标题", Type: TypeText},
		{Name: "工时", Type: TypeNumber},
		{Name: "成本", Type: TypeFormula, Expression: "{工时}*2"},
	}, nil, nil)

	idx, err := tbl.AddRowWithValues(map[string]string{"标题": " 任务 ", "工时": "8.00"})
	if err != nil {
		t.Fatal(err)
	}
	if idx != 0 || len(tbl.Rows) != 1 {
		t.Fatalf("idx=%d rows=%d", idx, len(tbl.Rows))
	}
	full := tbl.rowFull(tbl.Rows[0])
	if full[0] != "任务" || full[1] != "8" {
		t.Fatalf("row = %+v", full)
	}

	before := len(tbl.Rows)
	if _, err := tbl.AddRowWithValues(map[string]string{"不存在": "x"}); err == nil {
		t.Fatal("未知字段应报错")
	}
	if _, err := tbl.AddRowWithValues(map[string]string{"成本": "1"}); err == nil {
		t.Fatal("公式列应报错")
	}
	if _, err := tbl.AddRowWithValues(map[string]string{"工时": "abc"}); err == nil {
		t.Fatal("非法数字应报错")
	}
	if len(tbl.Rows) != before {
		t.Fatal("校验失败不应追加半填充行")
	}
}
