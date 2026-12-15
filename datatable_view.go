package main

import (
	"fmt"
	"log"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/datatable"
	"github.com/gexiaosen/gedit/internal/library"
)

// Type labels shown in the grid and the field-management dialog. The stored
// metadata keeps the stable datatable.FieldType identifiers; these Chinese
// labels are only the UI side of that mapping.
var tableTypeLabels = map[datatable.FieldType]string{
	datatable.TypeText:     "文本",
	datatable.TypeNumber:   "数字",
	datatable.TypeDate:     "日期",
	datatable.TypeCheckbox: "勾选",
	datatable.TypeSelect:   "选择",
}

var tableTypeLabelOrder = []string{"文本", "数字", "日期", "勾选", "选择"}

func tableTypeLabel(t datatable.FieldType) string {
	if label, ok := tableTypeLabels[t]; ok {
		return label
	}
	return tableTypeLabels[datatable.TypeText]
}

func tableTypeFromLabel(label string) datatable.FieldType {
	for typ, l := range tableTypeLabels {
		if l == label {
			return typ
		}
	}
	return datatable.TypeText
}

// ---- dirty and metadata ----

func (a *app) tableDirty() {
	a.markDirty()
}

// persistTableMeta writes the current columns and default sort to the
// metadata JSON. A metadata failure never blocks the CSV save: the CSV is
// the source of truth, and missing metadata falls back to inferred types.
func (a *app) persistTableMeta() {
	if a.dt == nil || a.root == "" {
		return
	}
	if err := a.dt.SaveMeta(a.root, a.dtSortCol, a.dtSortDesc); err != nil {
		log.Printf("datatable metadata: %v", err)
	}
}

// ---- layout ----

func (a *app) datatableView(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Surface).Children(func() {
		if a.dtSource {
			a.datatableSource(c)
			return
		}
		a.dtToolbar(c)
		if a.dtReloadNote != "" {
			ui.Row(c).Padding(8, 14).Children(func() {
				ui.Text(c, a.dtReloadNote).FontSize(11).TextColor(t.TextMuted)
			})
		}
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).WidthPercent(100).Children(func() {
				a.dtGrid(c)
			})
		})
	})
}

func (a *app) dtToolbar(c *ui.Context) {
	ui.Row(c).Padding(10, 14).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, &a.dtFilter).Placeholder("筛选全表…").Width(180)
		if ui.Button(c, "增行").Clicked() {
			a.dtAddRow()
		}
		del := ui.Button(c, "删行").Disabled(a.dtSelRow < 0)
		if del.Clicked() {
			a.dtRemoveRow()
		}
		if ui.Button(c, "字段…").Clicked() {
			a.dtFieldsOpen = true
		}
		if ui.Button(c, "源码").Clicked() {
			a.dtSource = true
		}
		ui.Column(c).Grow(1)
		if a.saveErr != "" {
			ui.Text(c, a.saveErr).FontSize(11).TextColor(c.Theme().Danger).MaxLines(2)
		}
	})
}

func (a *app) dtGrid(c *ui.Context) {
	t := c.Theme()
	if a.dt == nil {
		return
	}
	ui.Column(c).WidthPercent(100).Children(func() {
		// Header row: field name, type tag and, for sortable types, a
		// click to sort by that column.
		ui.Row(c).Height(32).Background(t.SurfaceHover).
			BorderWidth(0, 0, 1, 0).BorderColor(semBorder(t)).Children(func() {
			for ci, f := range a.dt.Fields {
				a.dtCellBox(c, f.Width, func() {
					head := ui.Row(c).Gap(4).WidthPercent(100).AlignItems(ui.Center)
					if f.Type == datatable.TypeNumber {
						head.Justify(ui.End)
					}
					if f.Type.Sortable() {
						if head.Clicked() {
							if a.dtSortCol == ci {
								a.dtSortDesc = !a.dtSortDesc
							} else {
								a.dtSortCol = ci
								a.dtSortDesc = false
							}
							a.persistTableMeta()
						}
					}
					head.Children(func() {
						name := f.Name
						if name == "" {
							name = fmt.Sprintf("列%d", ci+1)
						}
						suffix := ""
						if a.dtSortCol == ci {
							if a.dtSortDesc {
								suffix = " ↓"
							} else {
								suffix = " ↑"
							}
						}
						label := ui.Text(c, name+suffix).FontSize(12).Bold().MaxLines(1)
						if f.Type != datatable.TypeNumber {
							label.Grow(1)
						}
						ui.Text(c, tableTypeLabel(f.Type)).FontSize(9.5).TextColor(t.TextMuted)
					})
				})
			}
		})

		view := a.dt.View(a.dtFilter, a.dtSortCol, a.dtSortDesc)
		if len(view) == 0 {
			empty := "这张表还是空的"
			if strings.TrimSpace(a.dtFilter) != "" {
				empty = "没有匹配的记录"
			}
			ui.Row(c).Padding(24).Justify(ui.Center).Children(func() {
				ui.Text(c, empty).FontSize(12).TextColor(t.TextMuted)
			})
			return
		}
		for _, vr := range view {
			a.dtRow(c, vr)
		}
	})
}

func (a *app) dtCellBox(c *ui.Context, width float32, fn func()) {
	box := ui.Row(c).PaddingLeft(8).PaddingRight(8)
	if width > 0 {
		box.Width(width)
	} else {
		box.Grow(1)
	}
	box.Children(fn)
}

func (a *app) dtRow(c *ui.Context, vr datatable.ViewRow) {
	t := c.Theme()
	rowIdx := vr.Idx
	if rowIdx < 0 || rowIdx >= len(a.dt.Rows) {
		return
	}
	row := a.dt.Rows[rowIdx]
	if len(row) < len(a.dt.Fields) {
		row = append(row, make([]string, len(a.dt.Fields)-len(row))...)
		a.dt.Rows[rowIdx] = row
	}

	rowBox := ui.Row(c).Height(34).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(semBorder(t))
	if rowIdx == a.dtSelRow {
		rowBox.Background(rowSelected(t))
	} else if rowBox.Hovered() {
		rowBox.Background(t.SurfaceHover)
	}
	if rowBox.Clicked() {
		a.dtSelRow = rowIdx
	}
	rowBox.Children(func() {
		for ci, f := range a.dt.Fields {
			cell := &row[ci]
			editing := a.dtEditRow == rowIdx && a.dtEditCol == ci
			a.dtCellBox(c, f.Width, func() {
				if editing {
					a.dtEditCell(c, rowIdx, ci, cell, f)
					return
				}
				a.dtDisplayCell(c, rowIdx, ci, cell, f)
			})
		}
	})
}

func (a *app) dtDisplayCell(c *ui.Context, rowIdx, col int, cell *string, f datatable.Field) {
	switch f.Type {
	case datatable.TypeCheckbox:
		checked := datatable.BoolValue(*cell)
		ui.Checkbox(c, &checked, "")
		canon := "false"
		if checked {
			canon = "true"
		}
		if canon != *cell {
			*cell = canon
			a.tableDirty()
		}
	case datatable.TypeSelect:
		if len(f.Options) > 0 {
			sel := *cell
			ui.Select(c, &sel, f.Options)
			if sel != *cell {
				*cell = sel
				a.tableDirty()
			}
			return
		}
		a.dtTextCell(c, rowIdx, col, cell, f)
	case datatable.TypeNumber:
		box := ui.Row(c).WidthPercent(100).Justify(ui.End)
		box.Children(func() {
			ui.Text(c, *cell).FontSize(12).MaxLines(1)
		})
		if box.Clicked() {
			a.dtSelRow = rowIdx
			a.dtEditRow, a.dtEditCol = rowIdx, col
		}
	default:
		a.dtTextCell(c, rowIdx, col, cell, f)
	}
}

func (a *app) dtTextCell(c *ui.Context, rowIdx, col int, cell *string, f datatable.Field) {
	box := ui.Row(c).WidthPercent(100)
	box.Children(func() {
		ui.Text(c, *cell).FontSize(12).MaxLines(1)
	})
	if box.Clicked() {
		a.dtSelRow = rowIdx
		a.dtEditRow, a.dtEditCol = rowIdx, col
	}
}

func (a *app) dtEditCell(c *ui.Context, rowIdx, col int, cell *string, f datatable.Field) {
	value := *cell
	prev := value
	input := ui.TextInput(c, &value).AutoFocus()
	if input.Submitted() {
		_ = a.dt.SetCell(rowIdx, col, value)
		a.tableDirty()
		a.dtEditRow, a.dtEditCol = -1, -1
		return
	}
	if value != prev {
		_ = a.dt.SetCell(rowIdx, col, value)
		a.tableDirty()
	}
}

// ---- row and field operations ----

func (a *app) dtAddRow() {
	if a.dt == nil {
		return
	}
	i := a.dt.AddRow()
	a.dtSelRow = i
	a.dtEditRow, a.dtEditCol = -1, -1
	a.tableDirty()
}

func (a *app) dtRemoveRow() {
	if a.dt == nil || a.dtSelRow < 0 {
		return
	}
	if err := a.dt.RemoveRow(a.dtSelRow); err != nil {
		return
	}
	a.dtSelRow = -1
	a.tableDirty()
}

func (a *app) dtRenameField(i int, name string) {
	if err := a.dt.RenameField(i, name); err == nil {
		a.persistTableMeta()
		a.tableDirty()
	}
}

func (a *app) dtFieldType(i int, label string) {
	typ := tableTypeFromLabel(label)
	opts := append([]string(nil), a.dt.Fields[i].Options...)
	if typ == datatable.TypeSelect && len(opts) == 0 {
		opts = []string{"选项 1", "选项 2"}
	}
	_ = a.dt.SetFieldType(i, string(typ), opts)
	a.persistTableMeta()
	a.tableDirty()
}

func (a *app) dtFieldOptions(i int, draft string) {
	var opts []string
	for _, p := range strings.Split(draft, ",") {
		if s := strings.TrimSpace(p); s != "" {
			opts = append(opts, s)
		}
	}
	_ = a.dt.SetFieldType(i, string(datatable.TypeSelect), opts)
	a.persistTableMeta()
	a.tableDirty()
}

func (a *app) dtAddField() {
	if a.dt == nil {
		return
	}
	typ := tableTypeFromLabel(a.dtNewType)
	if err := a.dt.AddField(a.dtNewName, string(typ), nil, 0); err == nil {
		a.persistTableMeta()
		a.tableDirty()
		a.dtNewName = ""
	}
}

func (a *app) dtRemoveField(i int) {
	if a.dt == nil {
		return
	}
	_ = a.dt.RemoveField(i)
	a.persistTableMeta()
	a.tableDirty()
}

// ---- source view ----

func (a *app) datatableSource(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Padding(10, 14).Gap(8).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, "← 网格").Clicked() {
				a.dtSource = false
			}
			ui.Column(c).Grow(1)
			ui.Text(c, "CSV 源码 · 只读").FontSize(11.5).TextColor(t.TextMuted)
		})
		ui.Scroll(c).Grow(1).Padding(20, 28).Children(func() {
			ui.Text(c, a.content).Font("monospace").FontSize(12).LineHeight(1.5).Selectable()
		})
	})
}

// ---- field management dialog ----

func (a *app) datatableFieldsModal(c *ui.Context) {
	if a.dt == nil || a.kind != library.DataTable {
		return
	}
	ui.Modal(c, &a.dtFieldsOpen, func() {
		ui.Column(c).Width(460).Gap(10).Padding(18).Children(func() {
			ui.Text(c, "字段管理").FontSize(15).Bold()
			for i := range a.dt.Fields {
				f := a.dt.Fields[i]
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					name := f.Name
					if input := ui.TextInput(c, &name).Width(118); input.Submitted() || name != f.Name {
						a.dtRenameField(i, name)
					}
					typeDraft := tableTypeLabel(f.Type)
					ui.Select(c, &typeDraft, tableTypeLabelOrder)
					if typeDraft != tableTypeLabel(f.Type) {
						a.dtFieldType(i, typeDraft)
					}
					if f.Type == datatable.TypeSelect {
						optDraft := strings.Join(f.Options, ", ")
						if input := ui.TextInput(c, &optDraft).Width(96); input.Submitted() ||
							optDraft != strings.Join(f.Options, ", ") {
							a.dtFieldOptions(i, optDraft)
						}
					}
					del := ui.Button(c, "删除")
					if del.Clicked() {
						a.dtRemoveField(i)
					}
				})
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				name := a.dtNewName
				typ := a.dtNewType
				ui.TextInput(c, &name).Placeholder("字段名").Width(140)
				ui.Select(c, &typ, tableTypeLabelOrder)
				if ui.PrimaryButton(c, "加字段").Clicked() {
					a.dtNewType = typ
					a.dtNewName = name
					a.dtAddField()
				}
			})
			ui.Row(c).Justify(ui.End).Children(func() {
				if ui.Button(c, "关闭").Clicked() {
					a.dtFieldsOpen = false
				}
			})
		})
	})
}
