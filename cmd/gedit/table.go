package main

import (
	"fmt"
	"io"
	"os"

	"github.com/gexiaosen/gedit/internal/datatable"
	"github.com/gexiaosen/gedit/internal/safety"
)

// ---- datatable ----

const tableHelp = `用法: gedit table <子命令> <相对路径>

子命令:
  list <相对路径>    打印数据表表头与前 10 行；--json 输出结构化结果
  add-row <相对路径> 追加一行空记录（原子写回 CSV，写前保留一份版本快照）
`

type tableColumnOut struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type tableListOut struct {
	Rel       string           `json:"rel"`
	Columns   []tableColumnOut `json:"columns"`
	Rows      [][]string       `json:"rows"`
	Total     int              `json:"total"`
	Truncated bool             `json:"truncated"`
}

func (c *cli) cmdTable(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, tableHelp)
		return exitOK
	}
	if len(argv) == 0 {
		return c.failUsage("table 需要子命令: list / add-row")
	}
	sub, rest := argv[0], argv[1:]
	switch sub {
	case "list":
		return c.tableList(rest)
	case "add-row":
		return c.tableAddRow(rest)
	default:
		return c.failUsage("未知 table 子命令: %s", sub)
	}
}

func (c *cli) tableList(argv []string) int {
	fs := newFlagSet("table list", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, tableHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 table list 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("table list 需要一个相对路径")
	}
	rel, code := c.docRel(args[0])
	if code != 0 {
		return code
	}
	tbl, err := datatable.Load(c.root, rel)
	if err != nil {
		return c.failBusiness("读取数据表 %q 失败: %v", rel, err)
	}

	cols := make([]tableColumnOut, 0, len(tbl.Fields))
	for _, f := range tbl.Fields {
		cols = append(cols, tableColumnOut{Name: f.Name, Type: string(f.Type)})
	}
	view := tbl.View("", -1, false)
	total := len(view)
	limit := 10
	if total < limit {
		limit = total
	}
	rows := make([][]string, 0, limit)
	for i := 0; i < limit; i++ {
		rows = append(rows, view[i].Cells)
	}
	out := tableListOut{
		Rel:       rel,
		Columns:   cols,
		Rows:      rows,
		Total:     total,
		Truncated: total > limit,
	}

	if !c.json {
		names := make([]string, len(cols))
		for i, col := range cols {
			names[i] = col.Name + "(" + col.Type + ")"
		}
		fmt.Fprintln(c.stdout, joinTabs(names))
		for _, row := range rows {
			fmt.Fprintln(c.stdout, joinTabs(row))
		}
		if out.Truncated {
			fmt.Fprintf(c.stdout, "共 %d 行，仅显示前 %d 行\n", total, limit)
		}
	}
	c.emit(out)
	return exitOK
}

func (c *cli) tableAddRow(argv []string) int {
	fs := newFlagSet("table add-row", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, tableHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 table add-row 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("table add-row 需要一个相对路径")
	}
	rel, code := c.docRel(args[0])
	if code != 0 {
		return code
	}
	tbl, err := datatable.Load(c.root, rel)
	if err != nil {
		return c.failBusiness("读取数据表 %q 失败: %v", rel, err)
	}
	tbl.AddRow()
	text, err := tbl.SerializeCSV()
	if err != nil {
		return c.failBusiness("序列化 CSV 失败: %v", err)
	}
	abs := c.joinRel(rel)
	store := safety.Store{Root: c.root}
	if old, err := os.ReadFile(abs); err == nil && string(old) != text {
		_, _ = store.Snapshot(rel, old, 20)
	}
	if err := safety.WriteFileAtomic(abs, []byte(text)); err != nil {
		return c.failBusiness("写入 %q 失败: %v", rel, err)
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "%s · 已追加空行，共 %d 行\n", rel, len(tbl.Rows))
	}
	c.emit(map[string]any{"rel": rel, "rows": len(tbl.Rows)})
	return exitOK
}

func joinTabs(cells []string) string {
	out := ""
	for i, cell := range cells {
		if i > 0 {
			out += "\t"
		}
		out += cell
	}
	return out
}
