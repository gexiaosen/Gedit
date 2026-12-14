package main

import (
	"strings"

	"github.com/egoist/mygo/ui/richtext"
)

// tableOp names the row and column edits a Markdown table offers. GFM has
// no merged cells and no column widths, so these are all of it.
type tableOp int

const (
	tableRowBelow tableOp = iota
	tableRowDelete
	tableColumnRight
	tableColumnDelete
)

// tableInfo is a table found around the caret: its rune span, how many
// rows and columns it has, and where the caret sits in it.
type tableInfo struct {
	start, end int // runes of the table, without the newline after it
	row, col   int // the caret's row (0 is the header) and column
	rows, cols int
}

// tablePara is one paragraph of a table: its rune span, style, and cells.
type tablePara struct {
	start, end int
	style      richtext.ParagraphStyle
	cells      []string
}

// tableAt finds the table whose paragraph holds rune at, or reports none.
// The rows are consecutive paragraphs marked as table rows, the header
// first, as the editor lays them out.
func tableAt(t richtext.Text, at int) (tableInfo, bool) {
	var all []tablePara
	for start, p := range t.Paragraphs() {
		end := start
		for _, r := range p.Runs {
			end += len([]rune(r.Text))
		}
		all = append(all, tablePara{start: start, end: end, style: p.Style, cells: splitRow(runsText(p.Runs))})
	}
	pi := -1
	for i, p := range all {
		if at >= p.start && at <= p.end {
			pi = i
			break
		}
	}
	if pi < 0 || all[pi].style.Row == richtext.NoRow {
		return tableInfo{}, false
	}
	first := pi
	for first > 0 && all[first-1].style.Row != richtext.NoRow {
		first--
	}
	if all[first].style.Row != richtext.HeaderRow {
		return tableInfo{}, false
	}
	last := first
	for last+1 < len(all) && all[last+1].style.Row == richtext.BodyRow {
		last++
	}
	info := tableInfo{
		start: all[first].start,
		end:   all[last].end,
		row:   pi - first,
		rows:  last - first + 1,
		cols:  len(all[first].cells),
	}
	inside := t.Slice(all[pi].start, min(at, all[pi].end)).String()
	info.col = strings.Count(inside, "\t")
	for i := range all {
		for len(all[i].cells) < info.cols {
			all[i].cells = append(all[i].cells, "")
		}
	}
	info.col = min(info.col, info.cols-1)
	return info, true
}

// tableLines writes the table's paragraphs as GFM lines: the header, the
// delimiter row from the header's columns, then the body.
func tableLines(paras []tablePara) []string {
	if len(paras) == 0 {
		return nil
	}
	var lines []string
	lines = append(lines, rowLine(paras[0].cells))
	lines = append(lines, delimiterLine(paras[0].style.Columns, paras[0].cells))
	for _, p := range paras[1:] {
		lines = append(lines, rowLine(p.cells))
	}
	return lines
}

// rowLine writes one row's cells as a GFM row.
func rowLine(cells []string) string {
	var b strings.Builder
	b.WriteString("|")
	for _, c := range cells {
		b.WriteString(" ")
		b.WriteString(cellMarkdown(c))
		b.WriteString(" |")
	}
	return b.String()
}

// delimiterLine writes the delimiter row that keeps the header's alignments.
func delimiterLine(columns string, cells []string) string {
	var b strings.Builder
	b.WriteString("|")
	for i := range cells {
		align := byte('-')
		if i < len(columns) {
			align = columns[i]
		}
		switch align {
		case 'c':
			b.WriteString(" :---: |")
		case 'r':
			b.WriteString(" ---: |")
		default:
			b.WriteString(" --- |")
		}
	}
	return b.String()
}

// cellMarkdown keeps a cell's text on one line and its pipe from parting
// the row.
func cellMarkdown(c string) string {
	c = strings.TrimSpace(c)
	c = strings.ReplaceAll(c, "\t", " ")
	c = strings.ReplaceAll(c, "\u2028", " ")
	c = strings.ReplaceAll(c, "\n", " ")
	c = strings.ReplaceAll(c, "|", "\\|")
	return c
}

// splitRow parts a row's text at its tabs.
func splitRow(text string) []string {
	cells := strings.Split(text, "\t")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

// tableParas reads the table's paragraphs into cells and styles.
func tableParas(t richtext.Text, info tableInfo) []tablePara {
	var out []tablePara
	for start, p := range t.Paragraphs() {
		end := start
		for _, r := range p.Runs {
			end += len([]rune(r.Text))
		}
		if start < info.start || end > info.end {
			continue
		}
		out = append(out, tablePara{start: start, end: end, style: p.Style, cells: splitRow(runsText(p.Runs))})
		if end >= info.end {
			break
		}
	}
	for i := range out {
		for len(out[i].cells) < info.cols {
			out[i].cells = append(out[i].cells, "")
		}
	}
	return out
}

// editTable returns the table edited by op, and where the caret goes in
// the new text. It builds the rows as Markdown and parses them back, so
// the editor gets the same paragraphs a pasted table gets.
func editTable(t richtext.Text, at int, op tableOp) (richtext.Text, int, bool) {
	info, ok := tableAt(t, at)
	if !ok {
		return t, at, false
	}
	paras := tableParas(t, info)
	if len(paras) == 0 {
		return t, at, false
	}
	switch op {
	case tableRowBelow:
		cells := make([]string, info.cols)
		row := info.row + 1
		if info.row == 0 {
			row = 1 // Below the header is the first body row.
		}
		insert := tablePara{style: bodyStyle(paras[0].style), cells: cells}
		paras = append(paras[:row], append([]tablePara{insert}, paras[row:]...)...)
		info.row = row
	case tableRowDelete:
		if info.rows == 1 {
			return deleteTable(t, info)
		}
		if info.row == 0 {
			if info.rows == 2 {
				return deleteTable(t, info)
			}
			paras = paras[1:]
			paras[0].style.Row = richtext.HeaderRow
			info.row = 0
		} else {
			paras = append(paras[:info.row], paras[info.row+1:]...)
			if info.row >= len(paras) {
				info.row = len(paras) - 1
			}
		}
	case tableColumnRight:
		for i := range paras {
			paras[i].cells = insertCell(paras[i].cells, info.col+1)
		}
		paras[0].style.Columns = columnsWith(paras[0].style.Columns, info.col+1)
		info.col = min(info.col+1, len(paras[0].cells)-1)
	case tableColumnDelete:
		if info.cols == 1 {
			return deleteTable(t, info)
		}
		for i := range paras {
			paras[i].cells = deleteCell(paras[i].cells, info.col)
		}
		paras[0].style.Columns = columnsWithout(paras[0].style.Columns, info.col)
		info.col = min(info.col, len(paras[0].cells)-1)
	}
	lines := tableLines(paras)
	with := richtext.ParseMarkdown(strings.Join(lines, "\n"))
	next := t.Replace(info.start, info.end, with)
	return next, info.start + tableCaret(with, info.row, info.col), true
}

// deleteTable removes the table's paragraphs and the newline after them
// when another paragraph follows.
func deleteTable(t richtext.Text, info tableInfo) (richtext.Text, int, bool) {
	if info.end >= t.Len() {
		start := info.start
		if start > 0 {
			start-- // Take the newline before it too.
		}
		return t.Delete(start, t.Len()), start, true
	}
	return t.Delete(info.start, info.end+1), info.start, true
}

// tableCaret returns where the given cell starts in the parsed table,
// in runes from the table's first paragraph.
func tableCaret(with richtext.Text, row, col int) int {
	i := 0
	for start, p := range with.Paragraphs() {
		if i == row {
			cells := strings.Split(runsText(p.Runs), "\t")
			off := 0
			for k := 0; k < col && k < len(cells); k++ {
				off += len([]rune(cells[k])) + 1
			}
			return start + off
		}
		i++
	}
	return 0
}

func bodyStyle(header richtext.ParagraphStyle) richtext.ParagraphStyle {
	s := header
	s.Row = richtext.BodyRow
	s.Columns = ""
	return s
}

func insertCell(cells []string, at int) []string {
	at = max(0, min(at, len(cells)))
	out := make([]string, 0, len(cells)+1)
	out = append(out, cells[:at]...)
	out = append(out, "")
	out = append(out, cells[at:]...)
	return out
}

func deleteCell(cells []string, at int) []string {
	if at < 0 || at >= len(cells) {
		return cells
	}
	out := append([]string{}, cells[:at]...)
	return append(out, cells[at+1:]...)
}

func columnsWith(columns string, at int) string {
	if at > len(columns) {
		columns += strings.Repeat("-", at-len(columns))
	}
	return columns[:at] + "-" + columns[at:]
}

func columnsWithout(columns string, at int) string {
	if at >= len(columns) {
		return columns
	}
	return columns[:at] + columns[at+1:]
}

func runsText(runs []richtext.Run) string {
	var b strings.Builder
	for _, r := range runs {
		b.WriteString(r.Text)
	}
	return b.String()
}
