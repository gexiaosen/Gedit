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
  list <相对路径>          打印数据表表头与前 10 行；--json 输出结构化结果
  add-row <相对路径>       追加一行空记录（原子写回 CSV，写前保留一份版本快照）
  views <相对路径>         列出已保存的视图（--json 输出视图定义）
  view <相对路径> <名称>    按视图输出记录，含分组、排序与公式计算值；--json 结构化输出
  migrate-sqlite <路径>     把 CSV 数据表迁移到 SQLite 后端；--dry-run 只出计划，--revert 回退到 CSV
  sql <路径> "<SELECT>"     在 SQLite 后端上执行只读 SELECT（白名单校验，禁止写操作与多语句）
  export-sqlite <路径> --out <文件>
                            把数据表导出为独立的 SQLite 数据库文件
  query <文档路径>          执行 Markdown 文档中的 query 查询块并输出只读结果表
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
		return c.failUsage("table 需要子命令: list / add-row / views / view")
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
	case "migrate-sqlite":
		return c.tableMigrateSQLite(rest)
	case "sql":
		return c.tableSQL(rest)
	case "export-sqlite":
		return c.tableExportSQLite(rest)
	case "query":
		return c.tableQuery(rest)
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
	// Keep a SQLite-configured backend's database in step with the CSV
	// write; CSV-backed tables take the no-op path.
	_ = datatable.PersistBackend(c.root, rel, tbl)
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

// ---- SQLite backend: migration, raw SQL, export, embedded query blocks ----

type tableMigrateOut struct {
	Rel           string   `json:"rel"`
	Action        string   `json:"action"`
	DryRun        bool     `json:"dryRun"`
	Rows          int      `json:"rows"`
	SourceBackend string   `json:"sourceBackend"`
	TargetBackend string   `json:"targetBackend"`
	BackupDir     string   `json:"backupDir,omitempty"`
	Plan          []string `json:"plan,omitempty"`
}

func (c *cli) tableMigrateSQLite(argv []string) int {
	fs := newFlagSet("table migrate-sqlite", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, tableHelp) })
	dryRun := fs.Bool("dry-run", false, "只输出迁移计划，不写盘")
	revert := fs.Bool("revert", false, "从 SQLite 后端回退到 CSV 后端")
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 table migrate-sqlite 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("table migrate-sqlite 需要一个相对路径")
	}
	rel, code := c.docRel(args[0])
	if code != 0 {
		return code
	}
	var rep *datatable.MigrationReport
	var err error
	if *revert {
		rep, err = datatable.RevertToCSV(c.root, rel)
	} else {
		rep, err = datatable.MigrateToSQLite(c.root, rel, *dryRun)
	}
	if err != nil {
		return c.failBusiness("迁移失败: %v", err)
	}
	out := tableMigrateOut{
		Rel: rep.Rel, Action: rep.Action, DryRun: rep.DryRun, Rows: rep.Rows,
		SourceBackend: string(rep.SourceBackend), TargetBackend: string(rep.TargetBackend),
		BackupDir: rep.BackupDir, Plan: rep.Plan,
	}
	if !c.json {
		verb := "迁移"
		if *revert {
			verb = "回退"
		}
		fmt.Fprintf(c.stdout, "%s · %s（%d 行，%s → %s）\n", rep.Rel, verb, rep.Rows, rep.SourceBackend, rep.TargetBackend)
		if rep.BackupDir != "" {
			fmt.Fprintf(c.stdout, "备份: %s\n", rep.BackupDir)
		}
		for _, step := range rep.Plan {
			fmt.Fprintln(c.stdout, " - "+step)
		}
	}
	c.emit(out)
	return exitOK
}

type tableSQLOut struct {
	Rel      string     `json:"rel"`
	Backend  string     `json:"backend"`
	Columns  []string   `json:"columns"`
	Rows     [][]string `json:"rows"`
	RowCount int        `json:"rowCount"`
}

func (c *cli) tableSQL(argv []string) int {
	fs := newFlagSet("table sql", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, tableHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 table sql 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 2 {
		return c.failUsage("table sql 需要数据表路径和一条 SELECT 语句")
	}
	rel, code := c.docRel(args[0])
	if code != 0 {
		return code
	}
	store := datatable.NewStore(c.root, rel)
	runner, ok := store.(datatable.RawSQLRunner)
	if !ok {
		return c.failBusiness("当前数据表后端不支持 SQL 查询（仅 SQLite 后端可用）")
	}
	cols, rows, err := runner.QuerySQL(args[1])
	if err != nil {
		return c.failBusiness("SQL 执行失败: %v", err)
	}
	out := tableSQLOut{Rel: rel, Backend: string(store.Kind()), Columns: cols, Rows: rows, RowCount: len(rows)}
	if !c.json {
		fmt.Fprintln(c.stdout, joinTabs(cols))
		for _, row := range rows {
			fmt.Fprintln(c.stdout, joinTabs(row))
		}
		fmt.Fprintf(c.stdout, "共 %d 行\n", len(rows))
	}
	c.emit(out)
	return exitOK
}

func (c *cli) tableExportSQLite(argv []string) int {
	fs := newFlagSet("table export-sqlite", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, tableHelp) })
	outPath := fs.String("out", "", "导出的 SQLite 数据库文件路径")
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 table export-sqlite 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 || *outPath == "" {
		return c.failUsage("table export-sqlite 需要数据表路径和 --out <文件>")
	}
	rel, code := c.docRel(args[0])
	if code != 0 {
		return code
	}
	if err := datatable.ExportToSQLite(c.root, rel, *outPath); err != nil {
		return c.failBusiness("导出 SQLite 失败: %v", err)
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "%s · 已导出到 %s\n", rel, *outPath)
	}
	c.emit(map[string]any{"rel": rel, "out": *outPath})
	return exitOK
}

func (c *cli) tableQuery(argv []string) int {
	fs := newFlagSet("table query", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, tableHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 table query 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("table query 需要一个 Markdown 文档路径")
	}
	rel, code := c.docRel(args[0])
	if code != 0 {
		return code
	}
	src, err := os.ReadFile(c.joinRel(rel))
	if err != nil {
		return c.failBusiness("读取文档 %q 失败: %v", rel, err)
	}
	var results []*datatable.QueryResult
	for _, body := range datatable.ExtractQueryBodies(string(src)) {
		spec, err := datatable.ParseQueryBlock(body)
		if err != nil {
			return c.failBusiness("解析查询块失败: %v", err)
		}
		res, err := datatable.RunQuery(c.root, spec)
		if err != nil {
			return c.failBusiness("执行查询失败: %v", err)
		}
		results = append(results, res)
	}
	if !c.json {
		for _, res := range results {
			fmt.Fprintf(c.stdout, "%d 行 · 来源 %s（后端 %s）\n", res.Total, res.Source, res.Backend)
			fmt.Fprintln(c.stdout, joinTabs(res.Columns))
			for _, row := range res.Rows {
				fmt.Fprintln(c.stdout, joinTabs(row))
			}
			fmt.Fprintln(c.stdout)
		}
	}
	c.emit(map[string]any{"rel": rel, "results": results})
	return exitOK
}
