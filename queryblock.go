package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/gexiaosen/gedit/internal/datatable"
	"github.com/gexiaosen/gedit/internal/i18n"
)

// queryCodeHook renders fenced ```query blocks as read-only result tables.
// The evaluation runs through datatable.RunQuery: a SQLite-configured table
// pushes filter / sort / grouping down to SQL, every other table uses the
// existing in-memory filter and sort pipeline. The table above the result
// shows the matched row count and the source table name.
func (a *app) queryCodeHook() map[string]func(*ui.Context, *markdown.CodeBlockView) {
	return map[string]func(*ui.Context, *markdown.CodeBlockView){
		"query": func(c *ui.Context, b *markdown.CodeBlockView) {
			spec, err := datatable.ParseQueryBlock(b.Code())
			if err != nil {
				ui.Column(c).Padding(8).Children(func() {
					ui.Text(c, i18n.T("qb.error", map[string]any{"Error": err.Error()}))
				})
				return
			}
			res, err := datatable.RunQuery(a.root, spec)
			if err != nil {
				ui.Column(c).Padding(8).Children(func() {
					ui.Text(c, i18n.T("qb.failed", map[string]any{"Error": err.Error()}))
				})
				return
			}
			ui.Column(c).Gap(4).Padding(8).Children(func() {
				ui.Text(c, i18n.T("qb.summary", map[string]any{"Rows": res.Total, "Source": res.Source}))
				queryRow(c, res.Columns)
				for _, row := range res.Rows {
					queryRow(c, row)
				}
			})
		},
	}
}

func queryRow(c *ui.Context, cells []string) {
	ui.Row(c).Gap(8).Children(func() {
		for _, cell := range cells {
			ui.Text(c, cell)
		}
	})
}
