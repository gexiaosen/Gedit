package importer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/datatable"
)

// avColumn is one imported database field: its SiYuan source type, the Gedit
// table type it mapped to, and the select options collected from its cells.
type avColumn struct {
	Name     string
	SrcType  string
	Gedit    datatable.FieldType
	Options  []string
	Degraded bool
	keyID    string
}

// avDatabase is one SiYuan attribute-view database after its cells have been
// resolved to display text through title.
type avDatabase struct {
	ID       string
	Name     string
	Columns  []avColumn
	Rows     [][]string
	degraded map[string]bool
}

// avRaw keeps an unmaterialized database: columns and per-row raw values are
// held as JSON so the document-title resolver (which needs the imported
// documents) can be attached after the .sy pass.
type avRaw struct {
	id       string
	name     string
	columns  []avColumn
	rows     []map[string]any
	rowKeys  []string
	related  []string
	degraded map[string]bool
}

// readAvFile parses one storage/av/<id>.json database. viewID selects the
// visible view; an empty string takes the database's current view or the
// first one, matching how SiYuan opens it.
func readAvFile(path, viewID string) (*avRaw, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return readAvFileBytes(data, viewID)
}

func readAvFileBytes(data []byte, viewID string) (*avRaw, error) {
	var v map[string]any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, fmt.Errorf("解析 av 数据库 JSON: %w", err)
	}
	return parseAvRaw(v, viewID), nil
}

func parseAvRaw(v map[string]any, viewID string) *avRaw {
	keys := avArray(v["keyValues"])
	wrapperOf := func(id string) map[string]any {
		for _, k := range keys {
			km, _ := k.(map[string]any)
			if kv := kvKey(km); kv != nil && avKeyID(kv) == id {
				return km
			}
		}
		return nil
	}

	shown := avPickView(avArray(v["views"]), strOr(v["viewID"]), viewID)
	var colIDs []string
	if layout := avLayout(shown); layout != nil {
		if cols := avArray(layout["columns"]); len(cols) > 0 {
			colIDs = avColIDs(cols)
		} else if fields := avArray(layout["fields"]); len(fields) > 0 {
			colIDs = avColIDs(fields)
		}
	}

	var cols []map[string]any
	if len(colIDs) > 0 {
		for _, id := range colIDs {
			if k := wrapperOf(id); k != nil {
				cols = append(cols, k)
			}
		}
	} else {
		for _, k := range keys {
			if km, _ := k.(map[string]any); km != nil {
				cols = append(cols, km)
			}
		}
	}

	raw := &avRaw{id: strOr(v["id"]), name: strOr(v["name"]), degraded: map[string]bool{}}
	for _, k := range keys {
		km, _ := k.(map[string]any)
		if km == nil {
			continue
		}
		if rel, _ := kvKey(km)["relation"].(map[string]any); rel != nil {
			if avID := strOr(rel["avID"]); avID != "" {
				raw.related = append(raw.related, avID)
			}
		}
	}
	for _, k := range cols {
		kk := kvKey(k)
		origType := strOr(kk["type"])
		src := strings.ToLower(origType)
		gedit, degraded := mapAvType(src)
		name := avKeyName(kk)
		if name == "" {
			name = origType
		}
		raw.columns = append(raw.columns, avColumn{
			Name:     name,
			SrcType:  src,
			Gedit:    gedit,
			Degraded: degraded,
			keyID:    avKeyID(kk),
		})
		if degraded {
			raw.degraded[origType] = true
		}
	}

	// Row order: the view's rowIds/itemIds first, then any row the primary
	// (block) column lists that the view omits.
	var rowIDs []string
	if layout := avLayout(shown); layout != nil {
		rowIDs = append(rowIDs, avRowIDs(layout["rowIds"])...)
		rowIDs = append(rowIDs, avRowIDs(layout["itemIds"])...)
	}
	var primary map[string]any
	for _, k := range keys {
		km, _ := k.(map[string]any)
		if avKeyFieldType(kvKey(km)) == "block" {
			primary = km
			break
		}
	}
	if primary == nil && len(keys) > 0 {
		primary, _ = keys[0].(map[string]any)
	}
	if primary != nil {
		for _, val := range avArray(primary["values"]) {
			vm, _ := val.(map[string]any)
			if bid := strOr(vm["blockID"]); bid != "" && !containsString(rowIDs, bid) {
				rowIDs = append(rowIDs, bid)
			}
		}
	}

	for _, rowID := range rowIDs {
		cells := make(map[string]any, len(cols))
		for _, k := range cols {
			kid := avKeyID(kvKey(k))
			for _, val := range avArray(k["values"]) {
				vm, _ := val.(map[string]any)
				if strOr(vm["blockID"]) == rowID {
					cells[kid] = vm
					break
				}
			}
		}
		raw.rows = append(raw.rows, cells)
		raw.rowKeys = append(raw.rowKeys, rowID)
	}
	return raw
}

// materialize resolves each cell to display text. title maps a SiYuan block
// id to the imported document's title; an unknown id stays as-is.
func (r *avRaw) materialize(title func(id string) string) *avDatabase {
	out := &avDatabase{ID: r.id, Name: r.name, degraded: r.degraded}
	for ci, col := range r.columns {
		var opts []string
		for _, row := range r.rows {
			cell := r.cellText(col.SrcType, row[col.keyID], ci, title)
			for _, part := range strings.Split(cell, ", ") {
				part = strings.TrimSpace(part)
				if col.Gedit == datatable.TypeSelect && part != "" && !containsString(opts, part) {
					opts = append(opts, part)
				}
			}
		}
		col.Options = opts
		out.Columns = append(out.Columns, col)
	}
	for _, row := range r.rows {
		var cells []string
		for _, col := range out.Columns {
			cells = append(cells, r.cellText(col.SrcType, row[col.keyID], r.rowIndex(col), title))
		}
		out.Rows = append(out.Rows, cells)
	}
	return out
}

func (r *avRaw) rowIndex(col avColumn) int {
	for i, c := range r.columns {
		if c.keyID == col.keyID {
			return i
		}
	}
	return 0
}

func (r *avRaw) cellText(srcType string, val any, rowIndex int, title func(id string) string) string {
	vm, _ := val.(map[string]any)
	if vm == nil {
		if srcType == "checkbox" {
			return "☐"
		}
		return ""
	}
	o := vm[srcType]
	om, _ := o.(map[string]any)
	switch srcType {
	case "block":
		if c := avContent(om); c != "" {
			return c
		}
		if id := strOr(om["id"]); id != "" && title != nil {
			if t := title(id); t != "" {
				return t
			}
		}
		return ""
	case "number":
		if b, ok := om["isNotEmpty"].(bool); ok && !b {
			return ""
		}
		if fc := strOr(om["formattedContent"]); fc != "" {
			return fc
		}
		return avContent(om)
	case "date", "created", "updated":
		if srcType == "date" {
			if b, ok := om["isNotEmpty"].(bool); ok && !b {
				return ""
			}
		}
		ms, _ := om["content"].(float64)
		s := avDate(int64(ms), om)
		if hasEnd, _ := om["hasEndDate"].(bool); hasEnd {
			if end, ok := om["content2"].(float64); ok {
				s = s + " → " + avDate(int64(end), om)
			}
		}
		return s
	case "checkbox":
		if checked, _ := om["checked"].(bool); checked {
			return "☑"
		}
		return "☐"
	case "relation":
		var shown []string
		for _, c := range avArray(om["contents"]) {
			cm, _ := c.(map[string]any)
			if bm, _ := cm["block"].(map[string]any); bm != nil {
				if s := avContent(bm); s != "" {
					shown = append(shown, s)
				}
			}
		}
		if len(shown) > 0 {
			return strings.Join(shown, ", ")
		}
		for _, id := range avArray(om["blockIDs"]) {
			if s := strOr(id); s != "" && title != nil {
				if t := title(s); t != "" {
					shown = append(shown, t)
				} else {
					shown = append(shown, s)
				}
			}
		}
		return strings.Join(shown, ", ")
	case "rollup":
		var parts []string
		for _, c := range avArray(om["contents"]) {
			cm, _ := c.(map[string]any)
			if t := strOr(cm["type"]); t != "" {
				if s := r.cellText(t, cm, rowIndex, title); s != "" {
					parts = append(parts, s)
				}
			}
		}
		return strings.Join(parts, ", ")
	case "mselect", "select":
		return avArrayJoin(vm["mSelect"])
	case "masset":
		return avArrayJoin(vm["mAsset"])
	case "lineNumber":
		return strconv.Itoa(rowIndex + 1)
	default:
		return avContent(om)
	}
}

// mapAvType maps a SiYuan field type onto Gedit's datatable field types. The
// second result reports whether the source type has no real Gedit counterpart
// and was degraded to text (or, for mSelect, kept as a single select).
func mapAvType(src string) (datatable.FieldType, bool) {
	switch strings.ToLower(src) {
	case "number":
		return datatable.TypeNumber, false
	case "date", "created", "updated":
		return datatable.TypeDate, false
	case "checkbox":
		return datatable.TypeCheckbox, false
	case "select":
		return datatable.TypeSelect, false
	case "mselect":
		// Gedit has no dedicated multi-select: options survive and several
		// picked values sit comma-joined in one cell.
		return datatable.TypeSelect, true
	case "relation":
		// A relation points at another SiYuan database, not at a library
		// document; Gedit's relation cells resolve as <csv>@<row>, so the
		// imported titles stay plain text.
		return datatable.TypeText, true
	case "block", "text", "template", "location":
		return datatable.TypeText, false
	default:
		// url, email, phone, mAsset, rollup, lineNumber and anything newer
		// SiYuan adds: text is the nearest thing, and the type is listed in
		// the import report.
		return datatable.TypeText, true
	}
}

// ---- small JSON helpers (kept local so the av reader stays read-only over
// generic maps, like siyuan_real.go) ----

func avArray(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	return nil
}

func avPickView(views []any, current, wanted string) map[string]any {
	pick := func(id string) map[string]any {
		for _, v := range views {
			vm, _ := v.(map[string]any)
			if vm != nil && strOr(vm["id"]) == id {
				return vm
			}
		}
		return nil
	}
	if wanted != "" {
		if v := pick(wanted); v != nil {
			return v
		}
	}
	if v := pick(current); v != nil {
		return v
	}
	if len(views) > 0 {
		vm, _ := views[0].(map[string]any)
		return vm
	}
	return nil
}

// avLayout returns the view's layout object: every layout keeps its fields
// under its own name (`table`, `gallery`, `kanban`, …).
func avLayout(view map[string]any) map[string]any {
	if view == nil {
		return nil
	}
	for _, val := range view {
		om, _ := val.(map[string]any)
		if om == nil {
			continue
		}
		if _, ok := om["columns"]; ok {
			return om
		}
		if _, ok := om["fields"]; ok {
			return om
		}
	}
	return nil
}

func avColIDs(cols []any) []string {
	var out []string
	for _, c := range cols {
		cm, _ := c.(map[string]any)
		if cm == nil {
			continue
		}
		if hidden, _ := cm["hidden"].(bool); hidden {
			continue
		}
		if id := strOr(cm["id"]); id != "" {
			out = append(out, id)
		}
	}
	return out
}

func avRowIDs(v any) []string {
	var out []string
	for _, x := range avArray(v) {
		if s := strOr(x); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func kvKey(km map[string]any) map[string]any {
	if km == nil {
		return nil
	}
	k, _ := km["key"].(map[string]any)
	return k
}

func avKeyID(k map[string]any) string        { return strOr(k["id"]) }
func avKeyName(k map[string]any) string      { return strOr(k["name"]) }
func avKeyFieldType(k map[string]any) string { return strings.ToLower(strOr(k["type"])) }

func avContent(om map[string]any) string {
	if om == nil {
		return ""
	}
	switch c := om["content"].(type) {
	case string:
		return strings.TrimSpace(c)
	case float64:
		if c == float64(int64(c)) {
			return strconv.FormatInt(int64(c), 10)
		}
		return strconv.FormatFloat(c, 'g', -1, 64)
	case json.Number:
		return c.String()
	default:
		return ""
	}
}

func avArrayJoin(payload any) string {
	var parts []string
	for _, v := range avArray(payload) {
		vm, _ := v.(map[string]any)
		if vm == nil {
			continue
		}
		if name := strOr(vm["name"]); name != "" {
			parts = append(parts, name)
			continue
		}
		if s := avContent(vm); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, ", ")
}

func avDate(ms int64, om map[string]any) string {
	if ms <= 0 {
		return ""
	}
	when := time.UnixMilli(ms)
	noTime, _ := om["isNotTime"].(bool)
	if noTime {
		return when.Format("2006-01-02")
	}
	return when.Format("2006-01-02 15:04")
}

func strOr(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case float64:
		if s == float64(int64(s)) {
			return strconv.FormatInt(int64(s), 10)
		}
		return strconv.FormatFloat(s, 'g', -1, 64)
	case bool:
		if s {
			return "true"
		}
		return "false"
	default:
		return ""
	}
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// findAvDirs locates the attribute-view storage directories under a SiYuan
// workspace: <workspace>/storage/av, <data>/storage/av and per-notebook
// <data>/<notebook>/storage/av.
func findAvDirs(srcRoot, dataRoot string) []string {
	var out []string
	add := func(p string) {
		if dirExists(p) && !containsString(out, p) {
			out = append(out, p)
		}
	}
	add(filepath.Join(srcRoot, "storage", "av"))
	add(filepath.Join(dataRoot, "storage", "av"))
	if entries, err := os.ReadDir(dataRoot); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				add(filepath.Join(dataRoot, e.Name(), "storage", "av"))
			}
		}
	}
	sort.Strings(out)
	return out
}
