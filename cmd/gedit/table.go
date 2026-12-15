package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/gexiaosen/gedit/internal/datatable"
	"github.com/gexiaosen/gedit/internal/safety"
)

// ---- datatable ----

const tableHelp = `用法: gedit table <子命令> <相对路径>

子命令:
  list <相对路径>      打印数据表表头与前 10 行；--json 输出结构化结果
  add-row <相对路径>   追加一行空记录（原子写回 CSV，写前保留一份版本快照）
  views <相对路径>     列出已保存的视图（--json 输出视图定义）
  view <相对路径> <名称> 按视图输出记录，含分组、排序与公式计算值；--json 结构化输出
  page <相对路径> [--view 名称] [--offset N] [--limit M]
                       分页输出当前视图的一个窗口，配合虚拟化按需取行；--json 结构化
  export-csv <相对路径> <输出.csv>  把数据表导出为 CSV（输出路径可在库外）
  export-xlsx <相对路径> <输出.xlsx> 用 inlineStr 导出单表 xlsx（无第三方依赖）
  import-xlsx <文件.xlsx> <目标.csv> 读取第一个工作表（共享字符串/数值/日期/布尔），写入库内 CSV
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
		return c.failUsage("table 需要子命令: list / add-row / views / view / page / export-csv / export-xlsx / import-xlsx")
	}
	sub, rest := argv[0], argv[1:]
	switch sub {
	case "list":
		return c.tableList(rest)
	case "add-row":
		return c.tableAddRow(rest)
	case "views":
		return c.tableViews(rest)
	case "view":
		return c.tableView(rest)
	case "page":
		return c.tablePage(rest)
	case "export-csv":
		return c.tableExportCSV(rest)
	case "export-xlsx":
		return c.tableExportXLSX(rest)
	case "import-xlsx":
		return c.tableImportXLSX(rest)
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
	tbl, rel, code := c.loadTable(args[0])
	if code != 0 {
		return code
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

type tableViewMetaOut struct {
	ID            string                   `json:"id"`
	Name          string                   `json:"name"`
	Type          string                   `json:"type"`
	GroupBy       string                   `json:"groupBy,omitempty"`
	BoardField    string                   `json:"boardField,omitempty"`
	CalendarField string                   `json:"calendarField,omitempty"`
	VisibleFields []string                 `json:"visibleFields,omitempty"`
	Sort          []datatable.SortRule     `json:"sort,omitempty"`
	Filters       []datatable.ColumnFilter `json:"filter,omitempty"`
}

type tableViewsOut struct {
	Rel   string             `json:"rel"`
	Views []tableViewMetaOut `json:"views"`
}

func (c *cli) tableViews(argv []string) int {
	fs := newFlagSet("table views", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, tableHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 table views 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("table views 需要一个相对路径")
	}
	rel, code := c.docRel(args[0])
	if code != 0 {
		return code
	}
	tbl, err := datatable.Load(c.root, rel)
	if err != nil {
		return c.failBusiness("读取数据表 %q 失败: %v", rel, err)
	}
	out := tableViewsOut{Rel: rel}
	for _, v := range tbl.MetaViews() {
		out.Views = append(out.Views, tableViewMetaOut{
			ID:            v.ID,
			Name:          v.Name,
			Type:          v.Type,
			GroupBy:       v.GroupBy,
			BoardField:    v.BoardField,
			CalendarField: v.CalendarField,
			VisibleFields: v.VisibleFields,
			Sort:          v.Sort,
			Filters:       v.Filter.Columns,
		})
	}
	if !c.json {
		if len(out.Views) == 0 {
			fmt.Fprintln(c.stdout, "（没有已保存的视图）")
		}
		for _, v := range out.Views {
			extra := v.Type
			if v.GroupBy != "" {
				extra += " · 分组:" + v.GroupBy
			}
			fmt.Fprintf(c.stdout, "%s\t%s\n", v.Name, extra)
		}
	}
	c.emit(out)
	return exitOK
}

type tableViewGroupOut struct {
	Key   string     `json:"key,omitempty"`
	Count int        `json:"count"`
	Rows  [][]string `json:"rows"`
}

type tableViewOut struct {
	Rel        string              `json:"rel"`
	View       string              `json:"view"`
	Type       string              `json:"type"`
	Columns    []tableColumnOut    `json:"columns"`
	Groups     []tableViewGroupOut `json:"groups"`
	Rows       [][]string          `json:"rows"`
	Total      int                 `json:"total"`
	TitleField int                 `json:"titleField,omitempty"`
}

func (c *cli) tableView(argv []string) int {
	fs := newFlagSet("table view", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, tableHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 table view 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 2 {
		return c.failUsage("table view 需要一个相对路径和视图名称")
	}
	rel, code := c.docRel(args[0])
	if code != 0 {
		return code
	}
	viewName := args[1]
	tbl, err := datatable.Load(c.root, rel)
	if err != nil {
		return c.failBusiness("读取数据表 %q 失败: %v", rel, err)
	}
	view, ok := tbl.ViewByName(viewName)
	if !ok {
		return c.failBusiness("未找到视图 %q（用 table views 列出可用视图）", viewName)
	}
	rendered := tbl.RenderView(view)
	vis := tbl.VisibleIndexes(view)

	cols := make([]tableColumnOut, 0, len(vis))
	for _, ci := range vis {
		cols = append(cols, tableColumnOut{Name: tbl.Fields[ci].Name, Type: string(tbl.Fields[ci].Type)})
	}
	project := func(r datatable.ViewRow) []string {
		cells := make([]string, len(vis))
		for k, ci := range vis {
			if ci >= 0 && ci < len(r.Cells) {
				cells[k] = r.Cells[ci]
			}
		}
		return cells
	}

	groups := make([]tableViewGroupOut, 0, len(rendered.Groups))
	for _, g := range rendered.Groups {
		rows := make([][]string, 0, len(g.Rows))
		for _, r := range g.Rows {
			rows = append(rows, project(r))
		}
		groups = append(groups, tableViewGroupOut{Key: g.Key, Count: g.Count, Rows: rows})
	}
	flat := make([][]string, 0, len(rendered.Flat))
	for _, r := range rendered.Flat {
		flat = append(flat, project(r))
	}
	out := tableViewOut{
		Rel:        rel,
		View:       viewName,
		Type:       view.Type,
		Columns:    cols,
		Groups:     groups,
		Rows:       flat,
		Total:      len(rendered.Flat),
		TitleField: rendered.TitleField,
	}

	if !c.json {
		fmt.Fprintf(c.stdout, "视图 %s · %s · 共 %d 行\n", viewName, view.Type, out.Total)
		names := make([]string, len(cols))
		for i, col := range cols {
			names[i] = col.Name + "(" + col.Type + ")"
		}
		fmt.Fprintln(c.stdout, joinTabs(names))
		for _, g := range groups {
			if g.Key != "" {
				fmt.Fprintf(c.stdout, "== %s（%d）==\n", g.Key, g.Count)
			}
			for _, row := range g.Rows {
				fmt.Fprintln(c.stdout, joinTabs(row))
			}
		}
	}
	c.emit(out)
	return exitOK
}

// loadTable resolves a table argument: a directory under the library opens
// as a read-only folder listing; anything else loads as a CSV data table.
func (c *cli) loadTable(arg string) (*datatable.Table, string, int) {
	rel, code := c.safeRelArg(arg)
	if code != 0 {
		return nil, "", code
	}
	abs := c.joinRel(rel)
	if info, err := os.Stat(abs); err == nil && info.IsDir() {
		tbl, err := datatable.LoadFolder(c.root, rel)
		if err != nil {
			return nil, rel, c.failBusiness("读取文件夹 %q 失败: %v", rel, err)
		}
		return tbl, rel, exitOK
	}
	tbl, err := datatable.Load(c.root, rel)
	if err != nil {
		return nil, rel, c.failBusiness("读取数据表 %q 失败: %v", rel, err)
	}
	return tbl, rel, exitOK
}

// resolveOutPath accepts an absolute output path or a library-relative one.
func (c *cli) resolveOutPath(arg string) (string, int) {
	if filepath.IsAbs(arg) {
		return arg, exitOK
	}
	rel, code := c.safeRelArg(arg)
	if code != 0 {
		return "", code
	}
	return c.joinRel(rel), exitOK
}

type tablePageOut struct {
	Rel       string           `json:"rel"`
	View      string           `json:"view"`
	Columns   []tableColumnOut `json:"columns"`
	Rows      [][]string       `json:"rows"`
	Total     int              `json:"total"`
	Offset    int              `json:"offset"`
	Limit     int              `json:"limit"`
	ReadOnly  bool             `json:"readOnly"`
	Truncated bool             `json:"truncated"`
}

func (c *cli) tablePage(argv []string) int {
	fs := newFlagSet("table page", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, tableHelp) })
	viewName := fs.String("view", "", "已保存视图名称")
	offset := fs.Int("offset", 0, "窗口起始行")
	limit := fs.Int("limit", 20, "窗口行数")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"view", "offset", "limit"})); err != nil {
		return c.failUsage("解析 table page 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("table page 需要一个相对路径")
	}
	tbl, rel, code := c.loadTable(args[0])
	if code != 0 {
		return code
	}
	view := tbl.LegacyView()
	if *viewName != "" {
		saved, ok := tbl.ViewByName(*viewName)
		if !ok {
			return c.failBusiness("未找到视图 %q（用 table views 列出可用视图）", *viewName)
		}
		view = saved
	}
	pv := tbl.PrepareView(view)
	vis := tbl.VisibleIndexes(view)

	cols := make([]tableColumnOut, 0, len(vis))
	for _, ci := range vis {
		cols = append(cols, tableColumnOut{Name: tbl.Fields[ci].Name, Type: string(tbl.Fields[ci].Type)})
	}
	window := pv.Window(*offset, *limit)
	rows := make([][]string, 0, len(window))
	for _, r := range window {
		cells := make([]string, len(vis))
		for k, ci := range vis {
			if ci >= 0 && ci < len(r.Cells) {
				cells[k] = r.Cells[ci]
			}
		}
		rows = append(rows, cells)
	}
	out := tablePageOut{
		Rel:       rel,
		View:      view.Name,
		Columns:   cols,
		Rows:      rows,
		Total:     pv.Len(),
		Offset:    clampOffset(*offset, pv.Len()),
		Limit:     *limit,
		ReadOnly:  tbl.ReadOnly(),
		Truncated: pv.Len() > *offset+len(window),
	}

	if !c.json {
		fmt.Fprintf(c.stdout, "视图 %s · 共 %d 行 · 窗口 %d–%d\n", out.View, out.Total, out.Offset+1, out.Offset+len(rows))
		names := make([]string, len(cols))
		for i, col := range cols {
			names[i] = col.Name + "(" + col.Type + ")"
		}
		fmt.Fprintln(c.stdout, joinTabs(names))
		for _, row := range rows {
			fmt.Fprintln(c.stdout, joinTabs(row))
		}
	}
	c.emit(out)
	return exitOK
}

func clampOffset(offset, total int) int {
	if offset < 0 {
		return 0
	}
	if offset > total {
		return total
	}
	return offset
}

func (c *cli) tableExportCSV(argv []string) int {
	fs := newFlagSet("table export-csv", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, tableHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 table export-csv 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 2 {
		return c.failUsage("table export-csv 需要一个相对路径和一个输出 CSV 路径")
	}
	tbl, rel, code := c.loadTable(args[0])
	if code != 0 {
		return code
	}
	outPath, code := c.resolveOutPath(args[1])
	if code != 0 {
		return code
	}
	text, err := tbl.SerializeCSV()
	if err != nil {
		return c.failBusiness("序列化 CSV 失败: %v", err)
	}
	if err := safety.WriteFileAtomic(outPath, []byte(text)); err != nil {
		return c.failBusiness("写出 %q 失败: %v", outPath, err)
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "%s · 已导出 CSV: %s\n", rel, outPath)
	}
	c.emit(map[string]any{"rel": rel, "out": outPath, "rows": len(tbl.Rows)})
	return exitOK
}

func (c *cli) tableExportXLSX(argv []string) int {
	fs := newFlagSet("table export-xlsx", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, tableHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 table export-xlsx 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 2 {
		return c.failUsage("table export-xlsx 需要一个相对路径和一个输出 xlsx 路径")
	}
	tbl, rel, code := c.loadTable(args[0])
	if code != 0 {
		return code
	}
	outPath, code := c.resolveOutPath(args[1])
	if code != 0 {
		return code
	}
	header, rows := tbl.DisplayRows()
	if err := datatable.ExportXLSXFile(outPath, header, rows); err != nil {
		return c.failBusiness("导出 xlsx 失败: %v", err)
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "%s · 已导出 xlsx: %s（%d 行）\n", rel, outPath, len(rows))
	}
	c.emit(map[string]any{"rel": rel, "out": outPath, "rows": len(rows)})
	return exitOK
}

func (c *cli) tableImportXLSX(argv []string) int {
	fs := newFlagSet("table import-xlsx", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, tableHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 table import-xlsx 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 2 {
		return c.failUsage("table import-xlsx 需要一个 xlsx 路径和一个目标 CSV 路径")
	}
	srcArg, targetArg := args[0], args[1]
	srcPath := srcArg
	if !filepath.IsAbs(srcArg) {
		rel, code := c.safeRelArg(srcArg)
		if code != 0 {
			return code
		}
		srcPath = c.joinRel(rel)
	}
	targetRel, code := c.safeRelArg(targetArg)
	if code != 0 {
		return code
	}
	header, rows, err := datatable.ImportXLSXFile(srcPath)
	if err != nil {
		return c.failBusiness("读取 xlsx %q 失败: %v", srcPath, err)
	}
	if len(header) == 0 {
		return c.failBusiness("xlsx %q 中没有工作表数据", srcPath)
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.UseCRLF = false
	if err := w.Write(header); err != nil {
		return c.failBusiness("写入 CSV 表头失败: %v", err)
	}
	for _, row := range rows {
		if err := w.Write(row); err != nil {
			return c.failBusiness("写入 CSV 行失败: %v", err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return c.failBusiness("CSV 编码失败: %v", err)
	}
	targetAbs := c.joinRel(targetRel)
	if err := safety.WriteFileAtomic(targetAbs, buf.Bytes()); err != nil {
		return c.failBusiness("写出 %q 失败: %v", targetAbs, err)
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "%s · 已导入 %d 行到 %s\n", srcArg, len(rows), targetRel)
	}
	c.emit(map[string]any{"source": srcArg, "target": targetRel, "rows": len(rows), "columns": len(header)})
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
