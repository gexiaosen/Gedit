package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/gexiaosen/gedit/internal/datatable"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/safety"
)

// ---- 0.3.0 datatable CLI（默认 dry-run，--apply 落盘，原子写 + 快照） ----
//
// 与既有 `table` 命令互补：`table` 偏只读浏览与导入导出；本组命令面向
// 脚本化的行/列/视图写操作，写命令默认只打印计划，加 --apply 才落盘，
// 落盘前走与 mutate03 相同的快照 + 原子写约定。

type dtSetFlags []string

func (s *dtSetFlags) String() string { return strings.Join(*s, ",") }
func (s *dtSetFlags) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func (c *cli) cmdDatatable(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.datatable"))
		return exitOK
	}
	if len(argv) == 0 {
		return c.failUsage("datatable 需要子命令: list / show / rows / insert-row / update-cell / delete-row / add-col / add-field / rename-field / delete-field / delete-col / reorder-field / set-view / migrate-schema / types")
	}
	sub, rest := argv[0], argv[1:]
	switch sub {
	case "list":
		return c.dtList(rest)
	case "show":
		return c.dtShow(rest)
	case "rows":
		return c.dtRows(rest)
	case "insert-row":
		return c.dtInsertRow(rest)
	case "update-cell":
		return c.dtUpdateCell(rest)
	case "delete-row":
		return c.dtDeleteRow(rest)
	case "add-col", "add-field":
		return c.dtAddCol(rest)
	case "rename-field":
		return c.dtRenameField(rest)
	case "delete-field", "delete-col":
		return c.dtDeleteField(rest)
	case "reorder-field":
		return c.dtReorderField(rest)
	case "set-view":
		return c.dtSetView(rest)
	case "migrate-schema":
		return c.dtMigrateSchema(rest)
	case "types":
		return c.dtTypes(rest)
	default:
		return c.failUsage("未知 datatable 子命令: %s", sub)
	}
}

func (c *cli) dtLoad(arg string) (*datatable.Table, string, int) {
	rel, code := c.docRel(arg)
	if code != 0 {
		return nil, "", code
	}
	tbl, err := datatable.Open(c.root, rel)
	if err != nil {
		return nil, rel, c.failBusiness("读取数据表 %q 失败: %v", rel, err)
	}
	return tbl, rel, exitOK
}

// dtPersist saves the mutated table through its configured backend, taking a
// snapshot of the previous CSV first. Dry-run callers report the plan without
// touching disk.
func (c *cli) dtPersist(tbl *datatable.Table, rel, summary string, apply bool) int {
	payload := map[string]any{"rel": rel, "summary": summary, "rows": len(tbl.Rows)}
	if !apply {
		payload["dry_run"] = true
		if !c.json {
			fmt.Fprintf(c.stdout, "计划: %s（未写入；加 --apply 执行）\n", summary)
		}
		c.emit(payload)
		return exitOK
	}
	abs := c.joinRel(rel)
	if old, err := os.ReadFile(abs); err == nil && len(old) > 0 {
		_, _ = (safety.Store{Root: c.root}).SnapshotPolicy(rel, old, c.snapshotPolicy())
	}
	if err := datatable.NewStore(c.root, rel).Save(c.root, rel, tbl); err != nil {
		return c.failBusiness("写入 %q 失败: %v", rel, err)
	}
	payload["applied"] = true
	c.emit(payload)
	if !c.json {
		fmt.Fprintf(c.stdout, "已写入: %s（%s，共 %d 行）\n", rel, summary, len(tbl.Rows))
	}
	return exitOK
}

func (c *cli) dtList(argv []string) int {
	fs := newFlagSet("datatable list", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.datatable")) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 datatable list 参数: %v", err)
	}
	res, code := c.scan()
	if code != 0 {
		return code
	}
	type item struct {
		Rel      string `json:"rel"`
		Backend  string `json:"backend"`
		ReadOnly bool   `json:"readOnly"`
	}
	var items []item
	for _, f := range res.Files {
		if f.Kind != library.DataTable {
			continue
		}
		items = append(items, item{Rel: f.Rel, Backend: string(datatable.BackendOf(c.root, f.Rel))})
	}
	if !c.json {
		for _, it := range items {
			fmt.Fprintf(c.stdout, "%s\t%s\n", it.Rel, it.Backend)
		}
		if len(items) == 0 {
			fmt.Fprintln(c.stdout, "（库中没有数据表）")
		}
	}
	c.emit(map[string]any{"tables": items, "total": len(items)})
	return exitOK
}

type dtFieldOut struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Options    []string `json:"options,omitempty"`
	Expression string   `json:"expression,omitempty"`
}

func (c *cli) dtShow(argv []string) int {
	fs := newFlagSet("datatable show", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.datatable")) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 datatable show 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("datatable show 需要一个数据表路径")
	}
	tbl, rel, code := c.dtLoad(args[0])
	if code != 0 {
		return code
	}
	fields := make([]dtFieldOut, 0, len(tbl.Fields))
	for _, f := range tbl.Fields {
		fields = append(fields, dtFieldOut{Name: f.Name, Type: string(f.Type), Options: f.Options, Expression: f.Expression})
	}
	out := map[string]any{
		"rel":      rel,
		"backend":  string(datatable.BackendOf(c.root, rel)),
		"rows":     len(tbl.Rows),
		"readOnly": tbl.ReadOnly(),
		"fields":   fields,
		"views":    tbl.MetaViews(),
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "%s · 后端 %s · %d 行\n", rel, out["backend"], len(tbl.Rows))
		for _, f := range fields {
			line := f.Name + " (" + f.Type + ")"
			if len(f.Options) > 0 {
				line += " 选项: " + strings.Join(f.Options, ", ")
			}
			if f.Expression != "" {
				line += " 公式: " + f.Expression
			}
			fmt.Fprintln(c.stdout, "  "+line)
		}
	}
	c.emit(out)
	return exitOK
}

func (c *cli) dtRows(argv []string) int {
	fs := newFlagSet("datatable rows", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.datatable")) })
	viewName := fs.String("view", "", "已保存视图名称")
	offset := fs.Int("offset", 0, "窗口起始行")
	limit := fs.Int("limit", 20, "窗口行数")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"view", "offset", "limit"})); err != nil {
		return c.failUsage("解析 datatable rows 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("datatable rows 需要一个数据表路径")
	}
	tbl, rel, code := c.dtLoad(args[0])
	if code != 0 {
		return code
	}
	view := tbl.LegacyView()
	if *viewName != "" {
		saved, ok := tbl.ViewByName(*viewName)
		if !ok {
			return c.failBusiness("未找到视图 %q（用 datatable show 列出可用视图）", *viewName)
		}
		view = saved
	}
	pv := tbl.PrepareView(view)
	vis := tbl.VisibleIndexes(view)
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
	out := map[string]any{"rel": rel, "view": view.Name, "columns": vis, "rows": rows, "total": pv.Len(), "offset": clampOffset(*offset, pv.Len())}
	if !c.json {
		fmt.Fprintf(c.stdout, "视图 %s · 共 %d 行 · 窗口 %d–%d\n", view.Name, pv.Len(), out["offset"].(int)+1, out["offset"].(int)+len(rows))
		for _, row := range rows {
			fmt.Fprintln(c.stdout, joinTabs(row))
		}
	}
	c.emit(out)
	return exitOK
}

func parseSetFlags(sets []string) (map[string]string, error) {
	out := map[string]string{}
	for _, s := range sets {
		k, v, found := strings.Cut(s, "=")
		if !found || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("无效的赋值 %q（应为 列名=值）", s)
		}
		out[strings.TrimSpace(k)] = v
	}
	return out, nil
}

func (c *cli) dtInsertRow(argv []string) int {
	fs := newFlagSet("datatable insert-row", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.datatable")) })
	var sets dtSetFlags
	fs.Var(&sets, "set", "列名=初始值，可重复多次")
	apply, _, args, code := c.parseEditArgs(fs, argv, nil, []string{"set"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("datatable insert-row 需要一个数据表路径")
	}
	tbl, rel, code := c.dtLoad(args[0])
	if code != 0 {
		return code
	}
	values, err := parseSetFlags(sets)
	if err != nil {
		return c.failUsage("%v", err)
	}
	idx, err := tbl.AddRowWithValues(values)
	if err != nil {
		return c.failBusiness("新增行失败: %v", err)
	}
	return c.dtPersist(tbl, rel, fmt.Sprintf("新增行 #%d", idx+1), apply)
}

// resolveRow locates a row by numeric index or `key:<首列值>`.
func (c *cli) resolveRow(tbl *datatable.Table, spec string) (int, error) {
	if i, err := strconv.Atoi(strings.TrimSpace(spec)); err == nil {
		if i >= 0 && i < len(tbl.Rows) {
			return i, nil
		}
		return -1, fmt.Errorf("行序号超出范围: %d", i)
	}
	key := strings.TrimPrefix(strings.TrimSpace(spec), "key:")
	if i := tbl.FindRowByKey(key); i >= 0 {
		return i, nil
	}
	return -1, fmt.Errorf("未找到首列值为 %q 的行", key)
}

func (c *cli) dtUpdateCell(argv []string) int {
	fs := newFlagSet("datatable update-cell", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.datatable")) })
	row := fs.String("row", "", "行序号或 key:<首列值>")
	col := fs.String("col", "", "列名")
	value := fs.String("value", "", "新单元格值")
	apply, _, args, code := c.parseEditArgs(fs, argv, nil, []string{"row", "col", "value"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("datatable update-cell 需要一个数据表路径")
	}
	tbl, rel, code := c.dtLoad(args[0])
	if code != 0 {
		return code
	}
	if *row == "" || *col == "" {
		return c.failUsage("update-cell 需要 --row 与 --col")
	}
	ri, err := c.resolveRow(tbl, *row)
	if err != nil {
		return c.failBusiness("%v", err)
	}
	ci := tbl.ColumnIndex(*col)
	if ci < 0 {
		return c.failBusiness("字段不存在: %s", *col)
	}
	f := tbl.Fields[ci]
	if f.Type == datatable.TypeFormula {
		return c.failBusiness("公式列只读: %s", *col)
	}
	if err := datatable.ValidateCell(f, *value); err != nil {
		return c.failBusiness("字段 %s: %v", *col, err)
	}
	canon, _ := datatable.NormalizeCell(f.Type, f.Options, *value)
	if err := tbl.SetCell(ri, ci, canon); err != nil {
		return c.failBusiness("写入单元格失败: %v", err)
	}
	return c.dtPersist(tbl, rel, fmt.Sprintf("更新 %s 第 %d 行", f.Name, ri+1), apply)
}

func (c *cli) dtDeleteRow(argv []string) int {
	fs := newFlagSet("datatable delete-row", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.datatable")) })
	row := fs.String("row", "", "行序号或 key:<首列值>")
	apply, _, args, code := c.parseEditArgs(fs, argv, nil, []string{"row"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("datatable delete-row 需要一个数据表路径")
	}
	tbl, rel, code := c.dtLoad(args[0])
	if code != 0 {
		return code
	}
	if *row == "" {
		return c.failUsage("delete-row 需要 --row")
	}
	ri, err := c.resolveRow(tbl, *row)
	if err != nil {
		return c.failBusiness("%v", err)
	}
	if err := tbl.RemoveRow(ri); err != nil {
		return c.failBusiness("删除行失败: %v", err)
	}
	return c.dtPersist(tbl, rel, fmt.Sprintf("删除第 %d 行", ri+1), apply)
}

func (c *cli) dtAddCol(argv []string) int {
	fs := newFlagSet("datatable add-col", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.datatable")) })
	name := fs.String("name", "", "新列名")
	typ := fs.String("type", string(datatable.TypeText), "字段类型")
	options := fs.String("options", "", "单选/多选候选，逗号分隔")
	apply, _, args, code := c.parseEditArgs(fs, argv, nil, []string{"name", "type", "options"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("datatable add-col 需要一个数据表路径")
	}
	tbl, rel, code := c.dtLoad(args[0])
	if code != 0 {
		return code
	}
	if strings.TrimSpace(*name) == "" {
		return c.failUsage("add-col 需要 --name")
	}
	var opts []string
	for _, o := range strings.Split(*options, ",") {
		if s := strings.TrimSpace(o); s != "" {
			opts = append(opts, s)
		}
	}
	if err := tbl.AddField(*name, *typ, opts, 0); err != nil {
		return c.failBusiness("新增列失败: %v", err)
	}
	if apply {
		if err := tbl.SaveMeta(c.root, tbl.DefaultSortColumn(), tbl.DefaultSortDesc()); err != nil {
			return c.failBusiness("保存字段元数据失败: %v", err)
		}
	}
	return c.dtPersist(tbl, rel, fmt.Sprintf("新增列 %s (%s)", *name, *typ), apply)
}

// dtPersistSchema writes the field metadata before the rows, mirroring
// dtAddCol: a schema mutation is only persisted when --apply is given, and
// the dry-run branch reports its plan without touching disk.
func (c *cli) dtPersistSchema(tbl *datatable.Table, rel, summary string, apply bool) int {
	if !apply {
		return c.dtPersist(tbl, rel, summary, false)
	}
	if err := tbl.SaveMeta(c.root, tbl.DefaultSortColumn(), tbl.DefaultSortDesc()); err != nil {
		return c.failBusiness("保存字段元数据失败: %v", err)
	}
	return c.dtPersist(tbl, rel, summary, true)
}

func (c *cli) dtRenameField(argv []string) int {
	fs := newFlagSet("datatable rename-field", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.datatable")) })
	field := fs.String("field", "", "原字段名")
	name := fs.String("name", "", "新字段名")
	apply, _, args, code := c.parseEditArgs(fs, argv, nil, []string{"field", "name"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("datatable rename-field 需要一个数据表路径")
	}
	tbl, rel, code := c.dtLoad(args[0])
	if code != 0 {
		return code
	}
	if *field == "" || *name == "" {
		return c.failUsage("rename-field 需要 --field 与 --name")
	}
	ci := tbl.ColumnIndex(*field)
	if ci < 0 {
		return c.failBusiness("字段不存在: %s（现有: %s）", *field, tbl.FieldNames())
	}
	newName := strings.TrimSpace(*name)
	if newName == "" {
		return c.failUsage("新字段名不能为空")
	}
	if dup := tbl.ColumnIndex(newName); dup >= 0 && dup != ci {
		return c.failBusiness("字段已存在: %s", newName)
	}
	oldName := tbl.Fields[ci].Name
	if err := tbl.RenameField(ci, newName); err != nil {
		return c.failBusiness("重命名字段失败: %v", err)
	}
	// Keep saved view filters / sorts / groups pointing at the renamed column.
	tbl.RenameReferences(oldName, newName)
	return c.dtPersistSchema(tbl, rel, fmt.Sprintf("字段 %s 改名为 %s", oldName, newName), apply)
}

func (c *cli) dtDeleteField(argv []string) int {
	fs := newFlagSet("datatable delete-field", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.datatable")) })
	field := fs.String("field", "", "要删除的字段名")
	force := fs.Bool("force", false, "即使被视图引用也强制删除（默认拒绝并列出引用）")
	apply, _, args, code := c.parseEditArgs(fs, argv, []string{"force"}, []string{"field"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("datatable delete-field 需要一个数据表路径")
	}
	tbl, rel, code := c.dtLoad(args[0])
	if code != 0 {
		return code
	}
	if *field == "" {
		return c.failUsage("delete-field 需要 --field")
	}
	ci := tbl.ColumnIndex(*field)
	if ci < 0 {
		return c.failBusiness("字段不存在: %s（现有: %s）", *field, tbl.FieldNames())
	}
	refs := tbl.FieldReferences(*field)
	if len(refs) > 0 && !*force {
		desc := make([]string, 0, len(refs))
		for _, r := range refs {
			desc = append(desc, fmt.Sprintf("视图 %s 的 %s", r.View, r.Slot))
		}
		return c.failBusiness("字段 %q 被 %d 处视图配置引用（%s）；确认删除请加 --force", *field, len(refs), strings.Join(desc, "；"))
	}
	if *force {
		tbl.DropReferences(*field)
	}
	if err := tbl.RemoveField(ci); err != nil {
		return c.failBusiness("删除字段失败: %v", err)
	}
	return c.dtPersistSchema(tbl, rel, fmt.Sprintf("删除字段 %s", *field), apply)
}

func (c *cli) dtReorderField(argv []string) int {
	fs := newFlagSet("datatable reorder-field", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.datatable")) })
	field := fs.String("field", "", "要移动的字段名")
	index := fs.Int("index", -1, "新位置（从 0 开始，按显示顺序）")
	apply, _, args, code := c.parseEditArgs(fs, argv, nil, []string{"field", "index"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("datatable reorder-field 需要一个数据表路径")
	}
	tbl, rel, code := c.dtLoad(args[0])
	if code != 0 {
		return code
	}
	if *field == "" {
		return c.failUsage("reorder-field 需要 --field")
	}
	ci := tbl.ColumnIndex(*field)
	if ci < 0 {
		return c.failBusiness("字段不存在: %s（现有: %s）", *field, tbl.FieldNames())
	}
	if *index < 0 || *index >= len(tbl.Fields) {
		return c.failUsage("新位置超出范围: %d（共 %d 个字段）", *index, len(tbl.Fields))
	}
	if err := tbl.ReorderField(ci, *index); err != nil {
		return c.failBusiness("调整字段顺序失败: %v", err)
	}
	return c.dtPersistSchema(tbl, rel, fmt.Sprintf("字段 %s 移到位置 %d", *field, *index+1), apply)
}

func (c *cli) dtSetView(argv []string) int {
	fs := newFlagSet("datatable set-view", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.datatable")) })
	name := fs.String("name", "", "视图名称")
	viewType := fs.String("type", string(datatable.ViewTable), "视图类型 table/board/calendar/gantt/form")
	groupBy := fs.String("group-by", "", "分组字段")
	boardField := fs.String("board-field", "", "看板分组字段")
	calendarField := fs.String("calendar-field", "", "日历日期字段")
	ganttStart := fs.String("gantt-start", "", "甘特开始日期字段")
	ganttEnd := fs.String("gantt-end", "", "甘特结束日期字段")
	sortCol := fs.String("sort-col", "", "排序字段")
	sortDesc := fs.Bool("sort-desc", false, "排序倒序")
	filterCol := fs.String("filter-col", "", "筛选字段")
	filterOp := fs.String("filter-op", string(datatable.OpContains), "筛选运算符")
	filterValue := fs.String("filter-value", "", "筛选值")
	visible := fs.String("visible-fields", "", "可见字段，逗号分隔")
	apply, _, args, code := c.parseEditArgs(fs, argv, nil,
		[]string{"name", "type", "group-by", "board-field", "calendar-field", "gantt-start", "gantt-end",
			"sort-col", "sort-desc", "filter-col", "filter-op", "filter-value", "visible-fields"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("datatable set-view 需要一个数据表路径")
	}
	tbl, rel, code := c.dtLoad(args[0])
	if code != 0 {
		return code
	}
	if strings.TrimSpace(*name) == "" {
		return c.failUsage("set-view 需要 --name")
	}
	view := datatable.ViewMeta{
		ID:            *name,
		Name:          *name,
		Type:          *viewType,
		GroupBy:       *groupBy,
		BoardField:    *boardField,
		CalendarField: *calendarField,
		GanttStart:    *ganttStart,
		GanttEnd:      *ganttEnd,
	}
	if *sortCol != "" {
		view.Sort = []datatable.SortRule{{Column: *sortCol, Desc: *sortDesc}}
	}
	if *filterCol != "" {
		view.Filter.Columns = []datatable.ColumnFilter{{Column: *filterCol, Op: *filterOp, Value: *filterValue}}
	}
	for _, v := range strings.Split(*visible, ",") {
		if s := strings.TrimSpace(v); s != "" {
			view.VisibleFields = append(view.VisibleFields, s)
		}
	}
	// Validate referenced columns up front, so a dry-run surfaces the mistake.
	for _, col := range []string{view.GroupBy, view.BoardField, view.CalendarField, view.GanttStart, view.GanttEnd} {
		if col != "" && tbl.ColumnIndex(col) < 0 {
			return c.failBusiness("字段不存在: %s", col)
		}
	}
	if !apply {
		if !c.json {
			fmt.Fprintf(c.stdout, "计划: 保存视图 %s（类型 %s；未写入；加 --apply 执行）\n", view.Name, view.Type)
		}
		c.emit(map[string]any{"dry_run": true, "rel": rel, "view": view})
		return exitOK
	}
	if err := tbl.SaveView(c.root, view); err != nil {
		return c.failBusiness("保存视图失败: %v", err)
	}
	c.emit(map[string]any{"applied": true, "rel": rel, "view": view})
	if !c.json {
		fmt.Fprintf(c.stdout, "已保存视图: %s（类型 %s）\n", view.Name, view.Type)
	}
	return exitOK
}

func (c *cli) dtMigrateSchema(argv []string) int {
	fs := newFlagSet("datatable migrate-schema", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.datatable")) })
	dryRun := fs.Bool("dry-run", false, "只输出迁移计划，不写盘")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"dry-run"})); err != nil {
		return c.failUsage("解析 datatable migrate-schema 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("datatable migrate-schema 需要一个数据表路径")
	}
	rel, code := c.docRel(args[0])
	if code != 0 {
		return code
	}
	rep, err := datatable.MigrateStoreSchema(c.root, rel, *dryRun)
	if err != nil {
		return c.failBusiness("schema 迁移失败: %v", err)
	}
	out := map[string]any{"rel": rep.Rel, "dryRun": rep.DryRun, "rows": rep.Rows, "columns": rep.Columns,
		"normalized": rep.Normalized, "fallback": rep.Fallback, "backupDir": rep.BackupDir, "plan": rep.Plan}
	if !c.json {
		fmt.Fprintf(c.stdout, "%s · schema 迁移（%d 行，规范化 %d，保留旧值 %d）\n", rep.Rel, rep.Rows, rep.Normalized, rep.Fallback)
		for _, step := range rep.Plan {
			fmt.Fprintln(c.stdout, " - "+step)
		}
	}
	c.emit(out)
	return exitOK
}

func (c *cli) dtTypes(argv []string) int {
	fs := newFlagSet("datatable types", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.datatable")) })
	_ = fs.Parse(argv)
	specs := datatable.TypeSpecs()
	if !c.json {
		fmt.Println("类型\tSQLite 亲和\t存储\t编码 / 空值语义")
		for _, s := range specs {
			stored := "是"
			if !s.Stored {
				stored = "否（虚拟列）"
			}
			fmt.Printf("%s\t%s\t%s\t%s；%s\n", s.Type, s.Affinity, stored, s.Encoding, s.Empty)
		}
	}
	c.emit(map[string]any{"types": specs})
	return exitOK
}
