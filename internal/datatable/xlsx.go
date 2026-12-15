package datatable

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// XLSX exchange without third-party dependencies: the reader unpacks the
// OPC package with archive/zip and reads the first worksheet plus the shared
// string table; the writer emits a single-sheet workbook using inlineStr so
// no shared string table has to be maintained.

// ---- reader ----

// ImportXLSX reads the first worksheet from an OPC zip archive and returns
// the header row plus padded data rows. Shared strings, numbers, booleans,
// inline strings and formula cached values are supported; dates use the
// 1900 date system (with the legacy leap-year quirk preserved) and land as
// local "2006-01-02" / "2006-01-02 15:04" text.
func ImportXLSX(r io.ReaderAt, size int64) (header []string, rows [][]string, err error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, nil, fmt.Errorf("打开 xlsx 失败: %w", err)
	}
	shared, err := readSharedStrings(zr)
	if err != nil {
		return nil, nil, err
	}
	dateXf, err := readDateXfs(zr)
	if err != nil {
		return nil, nil, err
	}
	sheet, err := firstWorksheet(zr)
	if err != nil {
		return nil, nil, err
	}
	grid, width, err := readSheetGrid(sheet, shared, dateXf)
	if err != nil {
		return nil, nil, err
	}
	if len(grid) == 0 {
		return nil, nil, nil
	}
	rowNums := make([]int, 0, len(grid))
	for n := range grid {
		rowNums = append(rowNums, n)
	}
	sortInts(rowNums)
	first := rowNums[0]
	firstRow := padRow(grid[first], width)
	header = firstRow
	for _, n := range rowNums {
		if n == first {
			continue
		}
		rows = append(rows, padRow(grid[n], width))
	}
	return header, rows, nil
}

// ImportXLSXFile is ImportXLSX bound to a file on disk.
func ImportXLSXFile(path string) (header []string, rows [][]string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	return ImportXLSX(f, fi.Size())
}

func readSharedStrings(zr *zip.Reader) ([]string, error) {
	entry := findEntry(zr, "xl/sharedStrings.xml")
	if entry == nil {
		return nil, nil
	}
	data, err := readEntry(entry)
	if err != nil {
		return nil, err
	}
	var doc struct {
		SI []struct {
			T string `xml:"t"`
			R []struct {
				T string `xml:"t"`
			} `xml:"r"`
		} `xml:"si"`
	}
	if err := xmlUnmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("解析共享字符串失败: %w", err)
	}
	out := make([]string, len(doc.SI))
	for i, si := range doc.SI {
		if len(si.R) > 0 {
			var b strings.Builder
			for _, r := range si.R {
				b.WriteString(r.T)
			}
			out[i] = b.String()
		} else {
			out[i] = si.T
		}
	}
	return out, nil
}

// dateXf marks cellXfs entries whose number format is a date or time format,
// so numeric cells styled as dates convert from serial numbers.
func readDateXfs(zr *zip.Reader) ([]bool, error) {
	entry := findEntry(zr, "xl/styles.xml")
	if entry == nil {
		return nil, nil
	}
	data, err := readEntry(entry)
	if err != nil {
		return nil, err
	}
	var doc struct {
		NumFmts struct {
			NumFmt []struct {
				ID   int    `xml:"numFmtId,attr"`
				Code string `xml:"formatCode,attr"`
			} `xml:"numFmt"`
		} `xml:"numFmts"`
		CellXfs struct {
			Xf []struct {
				ID int `xml:"numFmtId,attr"`
			} `xml:"xf"`
		} `xml:"cellXfs"`
	}
	if err := xmlUnmarshal(data, &doc); err != nil {
		return nil, nil
	}
	customDate := map[int]bool{}
	for _, f := range doc.NumFmts.NumFmt {
		code := strings.ToLower(f.Code)
		if strings.Contains(code, "y") || strings.Contains(code, "d") {
			customDate[f.ID] = true
		}
	}
	out := make([]bool, len(doc.CellXfs.Xf))
	for i, xf := range doc.CellXfs.Xf {
		if builtinDateNumFmt[xf.ID] || customDate[xf.ID] {
			out[i] = true
		}
	}
	return out, nil
}

var builtinDateNumFmt = map[int]bool{
	14: true, 15: true, 16: true, 17: true, 18: true, 19: true,
	20: true, 21: true, 22: true, 45: true, 46: true, 47: true,
}

func firstWorksheet(zr *zip.Reader) (*zip.File, error) {
	if e := findEntry(zr, "xl/worksheets/sheet1.xml"); e != nil {
		return e, nil
	}
	var candidates []string
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "xl/worksheets/") && strings.HasSuffix(f.Name, ".xml") {
			candidates = append(candidates, f.Name)
		}
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("xlsx 中没有工作表")
	}
	sortStrings(candidates)
	return findEntry(zr, candidates[0]), nil
}

func readSheetGrid(sheet *zip.File, shared []string, dateXf []bool) (map[int][]string, int, error) {
	data, err := readEntry(sheet)
	if err != nil {
		return nil, 0, err
	}
	var doc struct {
		SheetData struct {
			Row []struct {
				R int        `xml:"r,attr"`
				C []xlsxCell `xml:"c"`
			} `xml:"row"`
		} `xml:"sheetData"`
	}
	if err := xmlUnmarshal(data, &doc); err != nil {
		return nil, 0, fmt.Errorf("解析工作表失败: %w", err)
	}
	grid := map[int][]string{}
	width := 0
	for _, row := range doc.SheetData.Row {
		cells := map[int]string{}
		for _, cell := range row.C {
			col := refColumn(cell.R)
			cells[col] = decodeCell(cell, shared, dateXf)
			if col >= 0 && col+1 > width {
				width = col + 1
			}
		}
		out := make([]string, width)
		for col, val := range cells {
			if col < width {
				out[col] = val
			}
		}
		grid[row.R] = out
	}
	return grid, width, nil
}

type xlsxCell struct {
	R  string `xml:"r,attr"`
	T  string `xml:"t,attr"`
	S  int    `xml:"s,attr"`
	F  string `xml:"f"`
	V  string `xml:"v"`
	Is struct {
		T string `xml:"t"`
	} `xml:"is"`
}

func decodeCell(cell xlsxCell, shared []string, dateXf []bool) string {
	switch cell.T {
	case "s":
		idx, err := strconv.Atoi(strings.TrimSpace(cell.V))
		if err != nil || idx < 0 || idx >= len(shared) {
			return ""
		}
		return shared[idx]
	case "inlineStr":
		return cell.Is.T
	case "b":
		if strings.TrimSpace(cell.V) == "1" {
			return "true"
		}
		return "false"
	case "str":
		// Cached string result of a formula: read the cached value, never
		// evaluate the formula ourselves.
		return cell.V
	case "e":
		return ""
	}
	if strings.TrimSpace(cell.V) == "" {
		return ""
	}
	num, err := strconv.ParseFloat(strings.TrimSpace(cell.V), 64)
	if err != nil {
		return cell.V
	}
	if cell.S >= 0 && cell.S < len(dateXf) && dateXf[cell.S] {
		return serialToDate(num)
	}
	return trimNumber(cell.V)
}

// serialToDate converts an Excel 1900 date serial to text. The epoch is
// 1899-12-30, which absorbs the legacy 1900 leap-year bug spreadsheets keep
// for compatibility.
func serialToDate(serial float64) string {
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	days := math.Floor(serial)
	frac := serial - days
	tm := base.AddDate(0, 0, int(days))
	if frac > 1e-6 {
		tm = tm.Add(time.Duration(frac * 24 * float64(time.Hour)))
		return tm.Format("2006-01-02 15:04")
	}
	return tm.Format("2006-01-02")
}

func trimNumber(v string) string {
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return strings.TrimSpace(v)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// ---- writer ----

// ExportXLSXFile writes header and rows as a single-sheet workbook at path.
// String cells use inlineStr; numbers stay numeric.
func ExportXLSXFile(path string, header []string, rows [][]string) error {
	if err := os.MkdirAll(filepathDir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return WriteXLSX(f, header, rows)
}

// WriteXLSX streams the workbook into w.
func WriteXLSX(w io.Writer, header []string, rows [][]string) error {
	zw := zip.NewWriter(w)
	defer zw.Close()

	files := map[string]string{
		"[Content_Types].xml": xlsxContentTypes,
		"_rels/.rels":         xlsxRootRels,
		"xl/workbook.xml":     xlsxWorkbook,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`,
	}
	for name, body := range files {
		if err := writeZipEntry(zw, name, body); err != nil {
			return err
		}
	}
	sheet := buildSheet(header, rows)
	return writeZipEntry(zw, "xl/worksheets/sheet1.xml", sheet)
}

// DisplayRows returns the field names and per-row display cells (formula
// columns evaluated) for export.
func (t *Table) DisplayRows() ([]string, [][]string) {
	header := make([]string, len(t.Fields))
	for i, f := range t.Fields {
		header[i] = f.Name
	}
	rows := make([][]string, len(t.Rows))
	for i, raw := range t.Rows {
		rows[i] = t.computedCells(append([]string(nil), raw...))
	}
	return header, rows
}

func buildSheet(header []string, rows [][]string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	writeSheetRow(&b, 1, header)
	for i, row := range rows {
		writeSheetRow(&b, i+2, row)
	}
	b.WriteString(`</sheetData></worksheet>`)
	return b.String()
}

func writeSheetRow(b *strings.Builder, rowNum int, cells []string) {
	fmt.Fprintf(b, `<row r="%d">`, rowNum)
	for col, value := range cells {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		ref := cellRef(col, rowNum)
		if f, err := strconv.ParseFloat(value, 64); err == nil && !looksLikeDateText(value) {
			fmt.Fprintf(b, `<c r="%s"><v>%s</v></c>`, ref, strconv.FormatFloat(f, 'g', -1, 64))
			continue
		}
		var esc strings.Builder
		_ = xml.EscapeText(&esc, []byte(value))
		fmt.Fprintf(b, `<c r="%s" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, esc.String())
	}
	b.WriteString("</row>")
}

// looksLikeDateText keeps ISO-ish date strings as text: a numeric-looking
// date serial would round-trip through InferType anyway, but formatted date
// text must not collapse into a number.
func looksLikeDateText(v string) bool {
	for _, layout := range dateLayouts {
		if _, err := time.Parse(layout, v); err == nil {
			return true
		}
	}
	return false
}

const xlsxContentTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`

const xlsxRootRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`

const xlsxWorkbook = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="数据表" sheetId="1" r:id="rId1"/></sheets></workbook>`

// ---- small shared helpers ----

func findEntry(zr *zip.Reader, name string) *zip.File {
	for _, f := range zr.File {
		if f.Name == name {
			return f
		}
	}
	return nil
}

func readEntry(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func xmlUnmarshal(data []byte, v any) error {
	return xml.Unmarshal(data, v)
}

func writeZipEntry(zw *zip.Writer, name, body string) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, body)
	return err
}

// refColumn parses the letters prefix of an A1 reference like "B12" into a
// zero-based column index; -1 when the reference has no letters.
func refColumn(ref string) int {
	digit := strings.IndexFunc(ref, func(r rune) bool { return r >= '0' && r <= '9' })
	letters := ref
	if digit >= 0 {
		letters = ref[:digit]
	}
	if letters == "" {
		return -1
	}
	col := 0
	for _, ch := range letters {
		col = col*26 + int(strings.ToUpper(string(ch))[0]-'A') + 1
	}
	return col - 1
}

func cellRef(col, row int) string {
	letters := ""
	for col++; col > 0; col = (col - 1) / 26 {
		letters = string(rune('A'+(col-1)%26)) + letters
	}
	return fmt.Sprintf("%s%d", letters, row)
}

func padRow(row []string, width int) []string {
	out := make([]string, width)
	copy(out, row)
	return out
}

func sortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j-1] > a[j]; j-- {
			a[j-1], a[j] = a[j], a[j-1]
		}
	}
}

func sortStrings(a []string) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j-1] > a[j]; j-- {
			a[j-1], a[j] = a[j], a[j-1]
		}
	}
}

func filepathDir(p string) string {
	slash := strings.LastIndex(p, "/")
	backslash := strings.LastIndex(p, "\\")
	if slash > backslash {
		return p[:slash]
	}
	if backslash >= 0 {
		return p[:backslash]
	}
	return "."
}
