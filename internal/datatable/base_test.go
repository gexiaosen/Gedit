package datatable

import (
	"os"
	"path/filepath"
	"testing"
)

const goodBase = `name: 进行中任务
description: 示例外部视图
columns:
  - 任务
  - 负责人
filters:
  - column: 状态
    op: eq
    value: 进行中
views:
  - name: 紧急
    type: table
    groupBy: 负责人
    visibleFields:
      - 任务
      - 工时
    sort:
      column: 工时
      desc: true
`

func TestParseBaseGood(t *testing.T) {
	def := ParseBase("views/进行.base", goodBase)
	if def.Name != "进行中任务" {
		t.Errorf("Name = %q", def.Name)
	}
	if len(def.Columns) != 2 || def.Columns[0] != "任务" || def.Columns[1] != "负责人" {
		t.Errorf("Columns = %v", def.Columns)
	}
	if len(def.Filters) != 1 {
		t.Fatalf("Filters = %v", def.Filters)
	}
	f := def.Filters[0]
	if f.Column != "状态" || f.Op != OpEqual || f.Value != "进行中" {
		t.Errorf("Filter = %+v", f)
	}
	if len(def.Views) != 1 {
		t.Fatalf("Views = %d", len(def.Views))
	}
	v := def.Views[0]
	if v.Name != "紧急" || v.GroupBy != "负责人" {
		t.Errorf("View = %+v", v)
	}
	if len(v.VisibleFields) != 2 || v.VisibleFields[0] != "任务" {
		t.Errorf("VisibleFields = %v", v.VisibleFields)
	}
	if len(v.Sort) != 1 || v.Sort[0].Column != "工时" || !v.Sort[0].Desc {
		t.Errorf("Sort = %v", v.Sort)
	}
	ext := def.ExternalView()
	if ext.Name != "进行中任务" || len(ext.Filter.Columns) != 1 || len(ext.VisibleFields) != 2 {
		t.Errorf("ExternalView = %+v", ext)
	}
}

func TestParseBaseBadFormatDoesNotPanic(t *testing.T) {
	// Malformed YAML: a list item without a map, a line without a colon,
	// an unknown key and a broken nested indentation. The parser keeps what
	// it understood and reports the rest as problems instead of failing.
	text := "name: 坏格式\nfilters:\n  - column: 状态\n  op: broken indent\nviews:\n  - [unclosed\ngarbage line without colon\nunknownTopLevel: 1\n"
	def := ParseBase("broken.base", text)
	if def == nil {
		t.Fatal("ParseBase returned nil on bad input")
	}
	if def.Name != "坏格式" {
		t.Errorf("Name = %q", def.Name)
	}
	if len(def.Problems) == 0 {
		t.Error("expected parse problems to be recorded")
	}
	// The fallback name comes from the file stem when there is no name key.
	blank := ParseBase("plain.base", "\t\tnot: [valid\n")
	if blank.Name != "plain" {
		t.Errorf("fallback Name = %q", blank.Name)
	}
	if len(blank.Problems) == 0 {
		t.Error("blank definition should carry a problem")
	}
}

func TestDiscoverBases(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "todo.base"), []byte("name: 待办\ncolumns:\n  - 任务\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("# 不是 base"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".obsidian"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".obsidian", "hidden.base"), []byte("name: 隐藏"), 0o644); err != nil {
		t.Fatal(err)
	}
	bases := DiscoverBases(root)
	if len(bases) != 1 || bases[0].Name != "待办" {
		t.Fatalf("bases = %+v", bases)
	}

	// A corrupt file still parses to a partial definition with problems,
	// rather than surfacing an error to the sidebar.
	if err := os.WriteFile(filepath.Join(root, "broken.base"), []byte(":\n\t- x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadBaseFile(root, "broken.base")
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Problems) == 0 {
		t.Error("corrupt base should record problems")
	}
}
