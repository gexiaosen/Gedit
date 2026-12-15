package docxml

import (
	"errors"
	"strconv"
	"strings"

	"github.com/gexiaosen/gedit/internal/richmeta"
)

// TableModel is the structured view of one <table> element: its occupancy
// grid (which cell anchor owns each slot), the per-column widths kept in
// <colgroup>/<col>, and the source attributes and child elements Gedit has
// no model for. The latter are written back verbatim, so a table the
// structured editor did not touch survives byte for byte.
type TableModel struct {
	node        *node
	trs         []*node
	anchors     map[*node]anchor
	grid        [][]*node
	colset      []*node
	origGroup   bool
	groupEdited bool
	modified    bool
	groups      []mergeGroup
}

type anchor struct {
	row, col, colSpan, rowSpan int
	head                       bool
}

// mergeGroup records what one MergeCells did, so SplitCell can restore the
// covered cells and the anchor's original attributes exactly. The record
// lives in memory only; a saved and reloaded table cannot reconstruct cells
// the XML no longer lists (the same data-safety rule as Quiet).
type mergeGroup struct {
	anchor *node
	record anchorRecord
	cells  []stashed
}

type anchorRecord struct {
	attrs   map[string]string
	order   []string
	colspan string
	rowspan string
}

type stashed struct {
	parent *node
	child  *node
	index  int
	row    int
	col    int
	attrs  map[string]string
	order  []string
}

// TableCell is one anchor cell of the model, in document order.
type TableCell struct {
	Row, Col, ColSpan, RowSpan int
	Header                     bool
	Text                       string
	Attrs                      map[string]string
	Order                      []string
}

// ParseTable parses the first <table> element of src into a TableModel.
func ParseTable(src string) (*TableModel, error) {
	root, err := Parse(src)
	if err != nil {
		return nil, err
	}
	var tn *node
	for _, c := range root.Children {
		if c.Name == "table" {
			tn = c
			break
		}
	}
	if tn == nil {
		return nil, errors.New("docxml: no <table> element")
	}
	return tableFromNode(tn), nil
}

func tableFromNode(tn *node) *TableModel {
	m := &TableModel{node: tn, anchors: map[*node]anchor{}}
	m.collectRows(tn, false)
	m.collectCols()
	m.buildGrid()
	return m
}

// ApplyTableEdit parses the table containing caret (or the first table when
// the caret is outside one), runs fn against its model, and splices the
// serialized model back into src. Every byte outside the table element stays
// untouched.
func ApplyTableEdit(src string, caret int64, fn func(*TableModel) error) (string, error) {
	root, err := Parse(src)
	if err != nil {
		return src, err
	}
	var tn *node
	for _, c := range root.Children {
		if c.Name != "table" {
			continue
		}
		tn = c
		if caret >= c.Start && caret < c.End {
			break
		}
	}
	if tn == nil {
		return src, errors.New("docxml: 未找到表格")
	}
	m := tableFromNode(tn)
	if err := fn(m); err != nil {
		return src, err
	}
	return src[:tn.Start] + m.XML() + src[tn.End:], nil
}

// Span returns the table element's byte offset inside the parsed source.
func (m *TableModel) Span() (int64, int64) { return m.node.Start, m.node.End }

// CellAtOffset returns the anchor cell whose source range contains offset.
// The caret may sit in a covered slot with no element of its own; callers
// fall back to (0, 0) when ok is false.
func (m *TableModel) CellAtOffset(offset int64) (row, col int, ok bool) {
	for _, tr := range m.trs {
		for _, el := range tr.Children {
			if el.Name != "td" && el.Name != "th" {
				continue
			}
			if offset >= el.Start && offset < el.End {
				a := m.anchors[el]
				return a.row, a.col, true
			}
		}
	}
	return 0, 0, false
}

func (m *TableModel) collectRows(n *node, head bool) {
	for _, c := range n.Children {
		switch c.Name {
		case "thead":
			m.collectRows(c, true)
		case "tbody", "tfoot":
			m.collectRows(c, false)
		case "tr":
			m.trs = append(m.trs, c)
			for _, el := range c.Children {
				if el.Name == "td" || el.Name == "th" {
					m.anchors[el] = anchor{head: head}
				}
			}
		}
	}
}

func (m *TableModel) collectCols() {
	for _, c := range m.node.Children {
		if c.Name != "colgroup" {
			continue
		}
		m.origGroup = true
		for _, col := range c.Children {
			if col.Name == "col" {
				m.colset = append(m.colset, col)
			}
		}
	}
}

func (m *TableModel) buildGrid() {
	for ri, tr := range m.trs {
		c := 0
		for _, el := range tr.Children {
			if el.Name != "td" && el.Name != "th" {
				continue
			}
			for m.slotTaken(ri, c) {
				c++
			}
			cs := spanAttr(el, "colspan")
			rs := spanAttr(el, "rowspan")
			for cc := c; cc < c+cs; cc++ {
				for rr := ri; rr < ri+rs; rr++ {
					m.ensureSlot(rr, cc)
					m.grid[rr][cc] = el
				}
			}
			prev := m.anchors[el]
			m.anchors[el] = anchor{row: ri, col: c, colSpan: cs, rowSpan: rs, head: prev.head}
			c += cs
		}
	}
}

func (m *TableModel) slotTaken(r, c int) bool {
	return r < len(m.grid) && c < len(m.grid[r]) && m.grid[r][c] != nil
}

func (m *TableModel) ensureSlot(r, c int) {
	for len(m.grid) <= r {
		m.grid = append(m.grid, nil)
	}
	for len(m.grid[r]) <= c {
		m.grid[r] = append(m.grid[r], nil)
	}
}

func spanAttr(el *node, key string) int {
	v := strings.TrimSpace(el.Attrs[key])
	if v == "" {
		return 1
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 1
	}
	return n
}

// Rows returns the number of table rows (tr elements).
func (m *TableModel) Rows() int { return len(m.trs) }

// Cols returns the number of columns the occupancy grid covers.
func (m *TableModel) Cols() int {
	n := 0
	for _, a := range m.anchors {
		if a.col+a.colSpan > n {
			n = a.col + a.colSpan
		}
	}
	return n
}

// Cells returns the anchor cells in row-major document order.
func (m *TableModel) Cells() []TableCell {
	var out []TableCell
	for _, tr := range m.trs {
		for _, el := range tr.Children {
			if el.Name != "td" && el.Name != "th" {
				continue
			}
			a := m.anchors[el]
			out = append(out, TableCell{
				Row: a.row, Col: a.col, ColSpan: a.colSpan, RowSpan: a.rowSpan,
				Header: el.Name == "th", Text: textOf(el),
				Attrs: m.copyAttrs(el), Order: append([]string(nil), el.AttrOrder...),
			})
		}
	}
	return out
}

// ColWidths returns the per-column width as written in the source, "" when
// the column has no width attribute.
func (m *TableModel) ColWidths() []string {
	n := m.Cols()
	out := make([]string, n)
	for i, col := range m.colset {
		if i < n {
			out[i] = strings.TrimSpace(col.Attrs["width"])
		}
	}
	return out
}

// CellAt returns the anchor cell owning the slot (row, col), if any.
func (m *TableModel) CellAt(row, col int) (*TableCell, bool) {
	el, ok := m.slotEl(row, col)
	if !ok {
		return nil, false
	}
	a := m.anchors[el]
	cell := TableCell{
		Row: a.row, Col: a.col, ColSpan: a.colSpan, RowSpan: a.rowSpan,
		Header: el.Name == "th", Text: textOf(el),
		Attrs: m.copyAttrs(el), Order: append([]string(nil), el.AttrOrder...),
	}
	return &cell, true
}

// Caption returns the table title kept in the table's caption attribute, ""
// when the source had none.
func (m *TableModel) Caption() string { return strings.TrimSpace(m.node.Attrs["caption"]) }

// SetCaption records the table title; an empty caption removes the attribute
// so an unset title never reappears on write-back.
func (m *TableModel) SetCaption(caption string) error {
	setAttrEl(m.node, "caption", strings.TrimSpace(caption))
	m.modified = true
	return nil
}

// HeaderRow reports whether the first row is a header row (th cells).
func (m *TableModel) HeaderRow() bool {
	if len(m.trs) == 0 {
		return false
	}
	for _, el := range m.trs[0].Children {
		if el.Name == "th" {
			return true
		}
	}
	return false
}

// SetHeaderRow marks the first row as header (th) or body (td) cells.
func (m *TableModel) SetHeaderRow(on bool) error {
	if len(m.trs) == 0 {
		return errors.New("docxml: 表格没有行")
	}
	want := "td"
	if on {
		want = "th"
	}
	for _, el := range m.trs[0].Children {
		if el.Name != "td" && el.Name != "th" {
			continue
		}
		el.Name = want
	}
	m.modified = true
	return nil
}

// SetCellBackground records one cell's background color; an empty color
// removes the attribute.
func (m *TableModel) SetCellBackground(row, col int, color string) error {
	return m.setCellAttr(row, col, "background-color", strings.TrimSpace(color))
}

// SetCellVAlign records one cell's vertical alignment (top/middle/bottom).
func (m *TableModel) SetCellVAlign(row, col int, vAlign string) error {
	v := richmeta.NormalizeVAlign(vAlign)
	if v == "" {
		return errors.New("docxml: 垂直对齐只能是 top / middle / bottom")
	}
	return m.setCellAttr(row, col, "valign", v)
}

func (m *TableModel) setCellAttr(row, col int, key, value string) error {
	el, ok := m.slotEl(row, col)
	if !ok {
		return errors.New("docxml: 单元格超出表格")
	}
	setAttrEl(el, key, value)
	m.modified = true
	return nil
}

// MergeCells merges the rectangle (r1,c1)-(r2,c2) into its top-left cell.
// The covered cells are stashed in memory so SplitCell can restore them
// exactly; their elements leave the serialized XML until then.
func (m *TableModel) MergeCells(r1, c1, r2, c2 int) error {
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	anchorEl, ok := m.slotEl(r1, c1)
	if !ok {
		return errors.New("docxml: 合并起点不是单元格")
	}
	var removed []*node
	for r := r1; r <= r2; r++ {
		for c := c1; c <= c2; c++ {
			el, ok := m.slotEl(r, c)
			if !ok {
				return errors.New("docxml: 选区超出表格")
			}
			if el == anchorEl {
				continue
			}
			other := m.anchors[el]
			if other.row < r1 || other.row+other.rowSpan-1 > r2 || other.col < c1 || other.col+other.colSpan-1 > c2 {
				return errors.New("docxml: 选区与合并单元格交叉")
			}
			removed = append(removed, el)
		}
	}
	record := anchorRecord{
		attrs:   m.copyAttrs(anchorEl),
		order:   append([]string(nil), anchorEl.AttrOrder...),
		colspan: anchorEl.Attrs["colspan"],
		rowspan: anchorEl.Attrs["rowspan"],
	}
	var cells []stashed
	for _, el := range removed {
		parent := m.parentOf(el)
		if parent == nil {
			continue
		}
		idx := childIndex(parent, el)
		cells = append(cells, stashed{
			parent: parent, child: el, index: idx,
			row: m.anchors[el].row, col: m.anchors[el].col,
			attrs: m.copyAttrs(el), order: append([]string(nil), el.AttrOrder...),
		})
		removeChild(parent, el)
	}
	cs := c2 - c1 + 1
	rs := r2 - r1 + 1
	setSpan(anchorEl, "colspan", cs)
	setSpan(anchorEl, "rowspan", rs)
	m.anchors[anchorEl] = anchor{row: r1, col: c1, colSpan: cs, rowSpan: rs, head: m.anchors[anchorEl].head}
	m.groups = append(m.groups, mergeGroup{anchor: anchorEl, record: record, cells: cells})
	m.modified = true
	m.refreshGrid()
	return nil
}

// SplitCell restores the cells a previous MergeCells covered, and the
// anchor cell's original attributes. The restore uses the in-memory record;
// after the model has been serialized and reloaded, covered cells cannot be
// reconstructed from the XML alone.
func (m *TableModel) SplitCell(row, col int) error {
	el, ok := m.slotEl(row, col)
	if !ok {
		return errors.New("docxml: 拆分位置不是单元格")
	}
	var gi int
	var group *mergeGroup
	for i := range m.groups {
		if m.groups[i].anchor == el {
			gi = i
			group = &m.groups[i]
			break
		}
	}
	if group == nil {
		return errors.New("docxml: 该单元格未合并")
	}
	for _, st := range group.cells {
		st.child.Attrs = copyMap(st.attrs)
		st.child.AttrOrder = append([]string(nil), st.order...)
		idx := min(st.index, len(st.parent.Children))
		st.parent.Children = insertNode(st.parent.Children, idx, st.child)
		a := m.anchors[st.child]
		m.anchors[st.child] = anchor{row: st.row, col: st.col, colSpan: spanAttr(st.child, "colspan"), rowSpan: spanAttr(st.child, "rowspan"), head: a.head}
	}
	el.Attrs = copyMap(group.record.attrs)
	el.AttrOrder = append([]string(nil), group.record.order...)
	m.groups = append(m.groups[:gi], m.groups[gi+1:]...)
	if len(m.groups) == 0 {
		m.modified = false
	}
	m.refreshGrid()
	return nil
}

// SetColWidth records one column's width in the <colgroup>/<col> markup.
// An empty width removes the attribute; a column that had no width never
// gains one. The <colgroup> is created lazily and removed again when no
// column carries a width and the source had none.
func (m *TableModel) SetColWidth(col int, width string) error {
	n := m.Cols()
	if col < 0 || col >= n {
		return errors.New("docxml: 列索引超出表格")
	}
	width = strings.TrimSpace(width)
	m.ensureCol(col)
	setAttrEl(m.colset[col], "width", width)
	hasWidth := false
	for _, c := range m.colset {
		if strings.TrimSpace(c.Attrs["width"]) != "" {
			hasWidth = true
			break
		}
	}
	if !m.origGroup && !hasWidth {
		m.removeGeneratedGroup()
		m.groupEdited = false
	} else {
		m.groupEdited = true
	}
	return nil
}

func (m *TableModel) ensureCol(col int) {
	for len(m.colset) <= col {
		m.colset = append(m.colset, &node{Name: "col", Attrs: map[string]string{}})
	}
	group := m.groupNode()
	if group == nil {
		return
	}
	for _, c := range m.colset {
		if !childExists(group, c) {
			group.Children = append(group.Children, c)
		}
	}
}

func (m *TableModel) groupNode() *node {
	for _, c := range m.node.Children {
		if c.Name == "colgroup" {
			return c
		}
	}
	if !m.origGroup {
		group := &node{Name: "colgroup", Attrs: map[string]string{}}
		m.node.Children = append([]*node{group}, m.node.Children...)
		return group
	}
	return nil
}

func (m *TableModel) removeGeneratedGroup() {
	if m.origGroup {
		return
	}
	var kept []*node
	for _, c := range m.node.Children {
		if c.Name != "colgroup" {
			kept = append(kept, c)
		}
	}
	m.node.Children = kept
	for _, c := range m.colset {
		delete(c.Attrs, "width")
	}
}

func (m *TableModel) refreshGrid() {
	m.grid = nil
	rebuilt := map[*node]anchor{}
	for ri, tr := range m.trs {
		for _, el := range tr.Children {
			if el.Name != "td" && el.Name != "th" {
				continue
			}
			prev := m.anchors[el]
			rebuilt[el] = anchor{row: ri, head: prev.head}
		}
	}
	m.anchors = rebuilt
	m.buildGrid()
}

func (m *TableModel) parentOf(child *node) *node {
	for _, tr := range m.trs {
		if childExists(tr, child) {
			return tr
		}
	}
	return nil
}

func (m *TableModel) slotEl(row, col int) (*node, bool) {
	if row < 0 || row >= len(m.grid) || col < 0 || col >= len(m.grid[row]) {
		return nil, false
	}
	el := m.grid[row][col]
	return el, el != nil
}

func (m *TableModel) copyAttrs(el *node) map[string]string {
	out := make(map[string]string, len(el.AttrOrder))
	for _, k := range el.AttrOrder {
		out[k] = el.Attrs[k]
	}
	return out
}

// XML serializes the model back to DocxXML. Known attributes are kept in
// source order; an unset span or width never appears. Unknown child elements
// are copied back from their preserved source slice.
func (m *TableModel) XML() string {
	// An untouched model writes the source element back verbatim, so neither
	// an unset span/width nor a reordered attribute can appear.
	if !m.modified && !m.groupEdited && m.node.Raw != "" {
		return m.node.Raw
	}
	var b strings.Builder
	b.WriteString("<table" + attrString(m.node.Attrs, m.node.AttrOrder) + ">")
	for _, ch := range m.node.Children {
		switch ch.Name {
		case "colgroup":
			b.WriteString(m.groupXML())
		case "thead", "tbody", "tfoot":
			b.WriteString(m.sectionXML(ch))
		default:
			b.WriteString(rawOrSelf(ch))
		}
	}
	b.WriteString("</table>")
	return b.String()
}

func (m *TableModel) groupXML() string {
	var b strings.Builder
	b.WriteString("<colgroup>")
	n := m.Cols()
	for i := 0; i < n; i++ {
		var col *node
		if i < len(m.colset) {
			col = m.colset[i]
		}
		if col == nil {
			b.WriteString("<col/>")
			continue
		}
		b.WriteString("<col" + attrString(col.Attrs, col.AttrOrder) + "/>")
	}
	b.WriteString("</colgroup>")
	return b.String()
}

func (m *TableModel) sectionXML(sec *node) string {
	var b strings.Builder
	b.WriteString("<" + sec.Name + attrString(sec.Attrs, sec.AttrOrder) + ">")
	for _, ch := range sec.Children {
		if ch.Name == "tr" {
			b.WriteString(m.rowXML(ch))
		} else {
			b.WriteString(rawOrSelf(ch))
		}
	}
	b.WriteString("</" + sec.Name + ">")
	return b.String()
}

func (m *TableModel) rowXML(tr *node) string {
	var b strings.Builder
	b.WriteString("<tr" + attrString(tr.Attrs, tr.AttrOrder) + ">")
	for _, ch := range tr.Children {
		if ch.Name == "td" || ch.Name == "th" {
			b.WriteString(m.cellXML(ch))
		} else {
			b.WriteString(rawOrSelf(ch))
		}
	}
	b.WriteString("</tr>")
	return b.String()
}

func (m *TableModel) cellXML(el *node) string {
	inner := childrenXML(el)
	if inner == "" && strings.TrimSpace(el.Text) == "" {
		return "<" + el.Name + attrString(el.Attrs, el.AttrOrder) + "/>"
	}
	return "<" + el.Name + attrString(el.Attrs, el.AttrOrder) + ">" + inner + "</" + el.Name + ">"
}

func childrenXML(el *node) string {
	var b strings.Builder
	if strings.TrimSpace(el.Text) != "" {
		b.WriteString(xmlEscape(el.Text))
	}
	for _, ch := range el.Children {
		switch ch.Name {
		case "p", "ul", "ol", "blockquote", "pre", "callout", "img", "source":
			b.WriteString(blockChildXML(ch))
		default:
			b.WriteString(rawOrSelf(ch))
		}
	}
	return b.String()
}

func blockChildXML(el *node) string {
	var b strings.Builder
	b.WriteString("<" + el.Name + attrString(el.Attrs, el.AttrOrder) + ">")
	for _, ch := range el.Children {
		b.WriteString(rawOrSelf(ch))
	}
	if strings.TrimSpace(el.Text) != "" {
		b.WriteString(xmlEscape(el.Text))
	}
	b.WriteString("</" + el.Name + ">")
	return b.String()
}

// rawOrSelf copies an element back from its preserved source slice when
// available; otherwise it renders an empty self-closing tag with attrs.
func rawOrSelf(el *node) string {
	if el.Raw != "" {
		return el.Raw
	}
	if len(el.Children) == 0 && strings.TrimSpace(el.Text) == "" {
		return "<" + el.Name + attrString(el.Attrs, el.AttrOrder) + "/>"
	}
	var b strings.Builder
	b.WriteString("<" + el.Name + attrString(el.Attrs, el.AttrOrder) + ">")
	if strings.TrimSpace(el.Text) != "" {
		b.WriteString(xmlEscape(el.Text))
	}
	for _, ch := range el.Children {
		b.WriteString(rawOrSelf(ch))
	}
	b.WriteString("</" + el.Name + ">")
	return b.String()
}

func setSpan(el *node, key string, n int) {
	if n > 1 {
		setAttrEl(el, key, strconv.Itoa(n))
		return
	}
	delete(el.Attrs, key)
	var order []string
	for _, k := range el.AttrOrder {
		if k != key {
			order = append(order, k)
		}
	}
	el.AttrOrder = order
}

func setAttrEl(el *node, key, value string) {
	if el.Attrs == nil {
		el.Attrs = map[string]string{}
	}
	if value == "" {
		delete(el.Attrs, key)
		var order []string
		for _, k := range el.AttrOrder {
			if k != key {
				order = append(order, k)
			}
		}
		el.AttrOrder = order
		return
	}
	if _, ok := el.Attrs[key]; !ok {
		el.AttrOrder = append(el.AttrOrder, key)
	}
	el.Attrs[key] = value
}

func copyMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func childIndex(parent, child *node) int {
	for i, c := range parent.Children {
		if c == child {
			return i
		}
	}
	return len(parent.Children)
}

func removeChild(parent, child *node) {
	var kept []*node
	for _, c := range parent.Children {
		if c != child {
			kept = append(kept, c)
		}
	}
	parent.Children = kept
}

func childExists(parent, child *node) bool {
	for _, c := range parent.Children {
		if c == child {
			return true
		}
	}
	return false
}

func insertNode(nodes []*node, at int, n *node) []*node {
	at = max(0, min(at, len(nodes)))
	out := make([]*node, 0, len(nodes)+1)
	out = append(out, nodes[:at]...)
	out = append(out, n)
	return append(out, nodes[at:]...)
}
