package importer

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// SourceSiyuan identifies a SiYuan Note workspace: a conf/ configuration
// directory next to a data/ directory whose .sy files hold JSON block trees.
const SourceSiyuan Source = 100

// siyuanIDPattern matches a SiYuan block id used as a file name.
var siyuanIDPattern = regexp.MustCompile(`^\d{14}-[0-9a-z]{7}$`)

// SiyuanFailure records one document or attachment the import could not
// process. A bad .sy file never aborts the whole import; it lands here with
// the parse error so the report can list it.
type SiyuanFailure struct {
	Rel   string `json:"rel"`
	Error string `json:"error"`
}

// SiyuanReport counts and lists what a SiYuan import planned or copied. Paths
// are destination-relative for Docs and Attachments, source-relative (under
// data/) for Skipped and Failed.
type SiyuanReport struct {
	Docs              []string        `json:"docs"`
	Attachments       []string        `json:"attachments"`
	Skipped           []string        `json:"skipped"`
	Failed            []SiyuanFailure `json:"failed"`
	UnsupportedBlocks []string        `json:"unsupportedBlocks,omitempty"`
	DataTables        []DataTableRef  `json:"dataTables,omitempty"`
	DegradedFields    []string        `json:"degradedFields,omitempty"`
	MissingAVs        []string        `json:"missingAv,omitempty"`
	DryRun            bool            `json:"dryRun"`
	ReportPath        string          `json:"reportPath,omitempty"`
}

// DetectSiyuan reports whether root looks like a SiYuan workspace: both conf/
// and data/ directories present.
func DetectSiyuan(root string) bool {
	return dirExists(filepath.Join(root, "conf")) && dirExists(filepath.Join(root, "data"))
}

// ImportSiyuan converts the .sy block trees under srcRoot/data into Markdown
// documents copied into dstRoot, preserving the directory hierarchy.
// Attachments living under an assets/ directory land in dstRoot/.assets;
// collisions are renamed instead of overwriting. When apply is false the
// function only builds the plan: no file, snapshot or report is written.
//
// Conversion drops block IDs, custom attributes and blockquote cross links
// degrade to plain text links; unsupported block types are recorded in the
// report instead of aborting the import.
func ImportSiyuan(srcRoot, dstRoot string, apply bool) (SiyuanReport, error) {
	var rep SiyuanReport
	srcRoot = filepath.Clean(srcRoot)
	dstRoot = filepath.Clean(dstRoot)

	info, err := os.Stat(srcRoot)
	if err != nil {
		return rep, err
	}
	if !info.IsDir() {
		return rep, fmt.Errorf("import: %s is not a directory", srcRoot)
	}
	if !DetectSiyuan(srcRoot) {
		return rep, fmt.Errorf("import: %s does not look like a SiYuan workspace (missing conf/ or data/)", srcRoot)
	}

	dataRoot := filepath.Join(srcRoot, "data")
	notebookNames := loadSiyuanNotebooks(srcRoot)
	docs, assets, others, failed := collectSiyuanEntries(dataRoot)

	// Resize attachments first so document Markdown can point at their final
	// destination-relative paths.
	assetPlans := make([]siyuanAsset, 0, len(assets))
	for _, rel := range assets {
		rel = filepath.ToSlash(rel)
		destRel := siyuanAssetDest(rel)
		final, err := uniquePath(filepath.Join(dstRoot, filepath.FromSlash(destRel)))
		if err != nil {
			failed = append(failed, SiyuanFailure{Rel: rel, Error: err.Error()})
			continue
		}
		relFinal, _ := filepath.Rel(dstRoot, final)
		assetPlans = append(assetPlans, siyuanAsset{
			dataRel: rel,
			srcAbs:  filepath.Join(dataRoot, filepath.FromSlash(rel)),
			destRel: filepath.ToSlash(relFinal),
			destAbs: final,
		})
	}

	docPlans := make([]siyuanDoc, 0, len(docs))
	for _, rel := range docs {
		rel = filepath.ToSlash(rel)
		doc, md, unsupported, ferr := renderSiyuanDoc(filepath.Join(dataRoot, filepath.FromSlash(rel)))
		if ferr != nil {
			failed = append(failed, SiyuanFailure{Rel: rel, Error: ferr.Error()})
			continue
		}
		md = rewriteSiyuanAssets(md, assetPlans)
		md = withSiyuanTitle(md, doc.Title)
		destRel := siyuanDestRel(rel, doc.Title, notebookNames)
		destRel = sanitizeRel(destRel)
		final, err := uniquePath(filepath.Join(dstRoot, filepath.FromSlash(destRel)))
		if err != nil {
			failed = append(failed, SiyuanFailure{Rel: rel, Error: err.Error()})
			continue
		}
		relFinal, _ := filepath.Rel(dstRoot, final)
		blockID, _ := readSyDocIdentity(mustReadFile(filepath.Join(dataRoot, filepath.FromSlash(rel))))
		docPlans = append(docPlans, siyuanDoc{
			dataRel: rel,
			title:   doc.Title,
			blockID: blockID,
			md:      md,
			destRel: filepath.ToSlash(relFinal),
			destAbs: final,
		})
		rep.UnsupportedBlocks = append(rep.UnsupportedBlocks, unsupported...)
	}

	if err := placeSiyuanDatabases(srcRoot, dataRoot, dstRoot, docPlans, &rep, apply); err != nil {
		return rep, err
	}

	rep.Skipped = others
	rep.Failed = failed
	rep.DryRun = !apply

	if apply {
		if err := os.MkdirAll(dstRoot, 0o755); err != nil {
			return rep, err
		}
		for _, a := range assetPlans {
			data, err := os.ReadFile(a.srcAbs)
			if err != nil {
				rep.Failed = append(rep.Failed, SiyuanFailure{Rel: a.dataRel, Error: err.Error()})
				continue
			}
			if err := writeCopied(a.destAbs, data); err != nil {
				rep.Failed = append(rep.Failed, SiyuanFailure{Rel: a.dataRel, Error: err.Error()})
				continue
			}
			rep.Attachments = append(rep.Attachments, a.destRel)
		}
		for _, d := range docPlans {
			if err := writeCopied(d.destAbs, []byte(d.md)); err != nil {
				rep.Failed = append(rep.Failed, SiyuanFailure{Rel: d.dataRel, Error: err.Error()})
				continue
			}
			rep.Docs = append(rep.Docs, d.destRel)
		}
		rep.ReportPath, err = writeSiyuanReport(dstRoot, rep)
		if err != nil {
			return rep, err
		}
	} else {
		for _, a := range assetPlans {
			rep.Attachments = append(rep.Attachments, a.destRel)
		}
		for _, d := range docPlans {
			rep.Docs = append(rep.Docs, d.destRel)
		}
	}

	sort.Strings(rep.Docs)
	sort.Strings(rep.Attachments)
	sort.Strings(rep.Skipped)
	sort.Strings(rep.UnsupportedBlocks)
	return rep, nil
}

type siyuanAsset struct {
	dataRel string
	srcAbs  string
	destRel string
	destAbs string
}

type siyuanDoc struct {
	dataRel string
	title   string
	blockID string
	md      string
	destRel string
	destAbs string
}

// collectSiyuanEntries splits everything under data/ into .sy documents,
// attachments (files inside an assets/ directory) and other files that are
// skipped but reported. Hidden directories and junk files are skipped quietly
// the same way the generic importer does.
func collectSiyuanEntries(dataRoot string) (docs, assets, others []string, failed []SiyuanFailure) {
	_ = filepath.WalkDir(dataRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			failed = append(failed, SiyuanFailure{Rel: filepath.ToSlash(strings.TrimPrefix(path, dataRoot)), Error: err.Error()})
			return nil
		}
		rel, err := filepath.Rel(dataRoot, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		parts := strings.Split(rel, "/")
		if d.IsDir() {
			if isConfigDir(parts[0]) || strings.HasPrefix(parts[0], ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if isJunkFile(d.Name()) {
			others = append(others, rel)
			return nil
		}
		switch strings.ToLower(filepath.Ext(d.Name())) {
		case ".sy":
			docs = append(docs, rel)
		default:
			if hasAssetsSegment(parts) {
				assets = append(assets, rel)
			} else {
				others = append(others, rel)
			}
		}
		return nil
	})
	sort.Strings(docs)
	sort.Strings(assets)
	sort.Strings(others)
	return docs, assets, others, failed
}

func hasAssetsSegment(parts []string) bool {
	for _, p := range parts[:len(parts)-1] {
		if p == "assets" {
			return true
		}
	}
	return false
}

// siyuanAssetDest maps a source data-relative asset path to its destination
// relative path under .assets, collapsing the source assets/ prefix so the
// global attachment folder does not nest again.
func siyuanAssetDest(dataRel string) string {
	rest := strings.TrimPrefix(dataRel, "assets/")
	if rest == dataRel {
		// Nested assets/ directory: keep the path after that segment.
		if idx := strings.Index(rest, "assets/"); idx >= 0 {
			rest = rest[idx:]
		}
	}
	return filepath.ToSlash(filepath.Join(".assets", rest))
}

// ---- .sy block tree parsing and rendering ----

type syBlock struct {
	Type     string     `json:"type"`
	Level    int        `json:"level"`
	Subtype  string     `json:"subtype"`
	Text     string     `json:"text"`
	Content  string     `json:"content"`
	Markdown string     `json:"markdown"`
	Lang     string     `json:"lang"`
	Code     string     `json:"code"`
	Src      string     `json:"src"`
	Href     string     `json:"href"`
	Alt      string     `json:"alt"`
	RefID    string     `json:"refID"`
	Ref      string     `json:"ref"`
	Checked  *bool      `json:"checked"`
	Ordered  bool       `json:"ordered"`
	Items    []syBlock  `json:"items"`
	Children []syBlock  `json:"children"`
	Rows     [][]string `json:"rows"`
	Cells    [][]string `json:"cells"`
	Title    string     `json:"title"`
}

type syDoc struct {
	Title   string    `json:"title"`
	Blocks  []syBlock `json:"blocks"`
	Root    syBlock   `json:"-"`
	IsArray bool      `json:"-"`
}

// renderSiyuanDoc parses one .sy file and returns the converted Markdown,
// the title (when the document block carries one), the unsupported block
// types encountered, and a parse error.
func renderSiyuanDoc(path string) (*syDoc, string, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", nil, err
	}
	// A real workspace only ever writes the NodeDocument array shape, which
	// needs its own converter; the legacy lowercase reader stays as a fallback
	// for hand-written or exported JSON.
	if title, md, unsupported, ok, _ := convertSiyuanReal(data); ok {
		if md != "" {
			md += "\n"
		}
		return &syDoc{Title: title}, md, unsupported, nil
	}
	doc, err := parseSiyuan(data)
	if err != nil {
		return nil, "", nil, err
	}
	var unsupported []string
	blocks := doc.Blocks
	if len(blocks) == 0 && doc.Root.Type != "" {
		blocks = []syBlock{doc.Root}
	}
	var lines []string
	for _, b := range blocks {
		lines = append(lines, renderSyBlock(b, 0, &unsupported)...)
	}
	md := strings.TrimSpace(strings.Join(lines, "\n\n"))
	if md != "" {
		md += "\n"
	}
	return doc, md, unsupported, nil
}

func parseSiyuan(data []byte) (*syDoc, error) {
	var doc syDoc
	if err := json.Unmarshal(data, &doc); err == nil {
		// The document itself may be the root block: keep its fields as the
		// first block when no blocks/children collection is present.
		var root syBlock
		if err := json.Unmarshal(data, &root); err == nil {
			if root.Type != "" || root.Content != "" || root.Markdown != "" {
				doc.Root = root
			}
		}
		if doc.Title == "" {
			doc.Title = root.Title
		}
		if len(doc.Blocks) > 0 || len(doc.Root.Children) > 0 || doc.Root.Type != "" || doc.Title != "" {
			if len(doc.Blocks) == 0 && len(doc.Root.Children) > 0 {
				doc.Blocks = doc.Root.Children
			}
			return &doc, nil
		}
	}
	var arr []syBlock
	if err := json.Unmarshal(data, &arr); err != nil {
		return nil, fmt.Errorf("parsing .sy block tree: %w", err)
	}
	doc.Blocks = arr
	doc.IsArray = true
	return &doc, nil
}

func renderSyBlock(b syBlock, depth int, unsupported *[]string) []string {
	text := firstNonEmpty(b.Text, b.Content, b.Markdown)
	indent := strings.Repeat("  ", depth)
	switch normalizeBlockType(b.Type) {
	case "heading":
		level := b.Level
		if level < 1 || level > 6 {
			level = headingLevel(b.Subtype, text)
		}
		text = strings.TrimLeft(text, "#")
		text = strings.TrimSpace(text)
		if text == "" {
			return nil
		}
		return []string{indent + strings.Repeat("#", level) + " " + text}
	case "paragraph":
		if text == "" {
			return nil
		}
		return []string{indent + text}
	case "list", "listitem", "bullet", "ordered":
		return renderSyItems(b, depth, unsupported)
	case "quote", "blockquote":
		inner := renderSyChildren(b, depth, unsupported)
		var out []string
		for _, l := range inner {
			out = append(out, "> "+l)
		}
		return out
	case "code", "codeblock", "fence":
		code := firstNonEmpty(b.Code, text)
		code = strings.TrimRight(code, "\n")
		if code == "" {
			return nil
		}
		lang := b.Lang
		return []string{"```" + lang, code, "```"}
	case "table":
		return renderSyTable(b)
	case "image":
		src := firstNonEmpty(b.Src, b.Href)
		if src == "" {
			return nil
		}
		alt := b.Alt
		if alt == "" {
			alt = strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
		}
		return []string{fmt.Sprintf("![%s](%s)", alt, src)}
	case "blockref":
		ref := firstNonEmpty(b.RefID, b.Ref)
		label := firstNonEmpty(text, "块引用")
		if ref == "" {
			return []string{indent + label}
		}
		return []string{indent + fmt.Sprintf("[%s](siyuan://blocks/%s)", label, ref)}
	default:
		if b.Type != "" {
			*unsupported = append(*unsupported, b.Type)
		}
		if text == "" {
			return nil
		}
		return []string{indent + text}
	}
}

func renderSyChildren(b syBlock, depth int, unsupported *[]string) []string {
	kids := b.Children
	if len(kids) == 0 {
		kids = b.Items
	}
	var out []string
	for _, k := range kids {
		out = append(out, renderSyBlock(k, depth, unsupported)...)
	}
	return out
}

func renderSyItems(b syBlock, depth int, unsupported *[]string) []string {
	indent := strings.Repeat("  ", depth)
	kids := b.Items
	if len(kids) == 0 {
		kids = b.Children
	}
	if len(kids) == 0 {
		// Standalone item carrying its own text and checkbox.
		kids = []syBlock{b}
	}
	var out []string
	for i, k := range kids {
		marker := "-"
		if b.Ordered || k.Ordered || normalizeBlockType(k.Type) == "ordered" {
			marker = fmt.Sprintf("%d.", i+1)
		}
		prefix := indent + marker + " "
		if k.Checked != nil {
			check := " "
			if *k.Checked {
				check = "x"
			}
			prefix = indent + "- [" + check + "] "
		}
		itemText := firstNonEmpty(k.Text, k.Content, k.Markdown)
		if itemText == "" {
			// Nested structure: render children under this item.
			child := renderSyChildren(k, depth+1, unsupported)
			if len(child) == 0 {
				continue
			}
			out = append(out, prefix+"(子项)")
			out = append(out, child...)
			continue
		}
		out = append(out, prefix+itemText)
	}
	return out
}

func renderSyTable(b syBlock) []string {
	rows := b.Rows
	if len(rows) == 0 {
		rows = b.Cells
	}
	var cleaned [][]string
	for _, r := range rows {
		if len(r) == 0 {
			continue
		}
		cleaned = append(cleaned, r)
	}
	if len(cleaned) == 0 {
		return nil
	}
	width := 0
	for _, r := range cleaned {
		if len(r) > width {
			width = len(r)
		}
	}
	pad := func(row []string) []string {
		out := make([]string, width)
		for i := 0; i < width; i++ {
			if i < len(row) {
				out[i] = strings.TrimSpace(row[i])
			} else {
				out[i] = ""
			}
		}
		return out
	}
	var lines []string
	lines = append(lines, "| "+strings.Join(pad(cleaned[0]), " | ")+" |")
	sep := make([]string, width)
	for i := range sep {
		sep[i] = "---"
	}
	lines = append(lines, "| "+strings.Join(sep, " | ")+" |")
	for _, r := range cleaned[1:] {
		lines = append(lines, "| "+strings.Join(pad(r), " | ")+" |")
	}
	return lines
}

func normalizeBlockType(t string) string {
	t = strings.ToLower(strings.TrimSpace(t))
	switch t {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return "heading"
	case "todo", "task", "tasklist":
		return "list"
	case "codeblock", "pre":
		return "code"
	case "image", "img", "attachment":
		return "image"
	case "blockquote":
		return "quote"
	}
	return t
}

func headingLevel(subtype, text string) int {
	if n := atoiPrefixed(subtype); n >= 1 && n <= 6 {
		return n
	}
	for i := 1; i <= 6; i++ {
		if strings.HasPrefix(strings.TrimSpace(text), strings.Repeat("#", i)+" ") {
			return i
		}
	}
	return 2
}

func atoiPrefixed(s string) int {
	s = strings.TrimSpace(s)
	if len(s) == 1 && s >= "1" && s <= "6" {
		return int(s[0] - '0')
	}
	return 0
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

// rewriteSiyuanAssets rewrites source-relative asset references in the
// converted Markdown to their final destination-relative .assets paths.
// Placeholders shield the replacement from cascading: an already rewritten
// .assets/... path must not match a shorter source candidate again.
func rewriteSiyuanAssets(md string, assets []siyuanAsset) string {
	type cand struct {
		key, dest string
	}
	var cands []cand
	seen := map[string]int{}
	for i, a := range assets {
		rest := strings.TrimPrefix(a.dataRel, "assets/")
		keys := []string{a.dataRel, "assets/" + filepath.Base(a.dataRel)}
		if rest != a.dataRel {
			keys = append(keys, rest)
		}
		for _, k := range keys {
			if k == "" || k == "." {
				continue
			}
			if _, ok := seen[k]; !ok {
				seen[k] = i
				cands = append(cands, cand{key: k, dest: fmt.Sprintf("\x00%d\x00", i)})
			}
		}
	}
	sort.Slice(cands, func(i, j int) bool { return len(cands[i].key) > len(cands[j].key) })
	for _, c := range cands {
		md = strings.ReplaceAll(md, c.key, c.dest)
	}
	for _, a := range assets {
		md = strings.ReplaceAll(md, fmt.Sprintf("\x00%d\x00", seen[a.dataRel]), a.destRel)
	}
	return md
}

// withSiyuanTitle prepends a level-1 heading when the document carries a
// title and the converted body does not already start with one.
func withSiyuanTitle(md, title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return md
	}
	if strings.HasPrefix(md, "# ") {
		return md
	}
	return "# " + title + "\n\n" + md
}

func mustReadFile(path string) []byte {
	data, _ := os.ReadFile(path)
	return data
}

func sanitizeRel(rel string) string {
	rel = filepath.ToSlash(rel)
	parts := strings.Split(rel, "/")
	for i, p := range parts {
		for _, bad := range []string{":", "\\", "\"", "*", "?", "<", ">", "|"} {
			p = strings.ReplaceAll(p, bad, "_")
		}
		parts[i] = p
	}
	return strings.Join(parts, "/")
}

// writeSiyuanReport records the finished import under .gedit so it does not
// show up as a regular note in the library scanner.
func writeSiyuanReport(dstRoot string, rep SiyuanReport) (string, error) {
	name := fmt.Sprintf("siyuan-import-%s.md", time.Now().Format("20060102-150405"))
	path := filepath.Join(dstRoot, ".gedit", name)
	var sb strings.Builder
	sb.WriteString("# 思源笔记导入报告\n\n")
	fmt.Fprintf(&sb, "- 文档：%d\n", len(rep.Docs))
	fmt.Fprintf(&sb, "- 附件：%d\n", len(rep.Attachments))
	fmt.Fprintf(&sb, "- 跳过：%d\n", len(rep.Skipped))
	fmt.Fprintf(&sb, "- 失败：%d\n", len(rep.Failed))
	if len(rep.UnsupportedBlocks) > 0 {
		fmt.Fprintf(&sb, "- 未识别块类型：%s\n", strings.Join(rep.UnsupportedBlocks, ", "))
	}
	if len(rep.DataTables) > 0 {
		fmt.Fprintf(&sb, "- 导入数据表：%d 张\n", len(rep.DataTables))
	}
	if len(rep.DegradedFields) > 0 {
		fmt.Fprintf(&sb, "- 降级为文本的字段类型：%s\n", strings.Join(rep.DegradedFields, ", "))
	}
	if len(rep.MissingAVs) > 0 {
		fmt.Fprintf(&sb, "- 缺少定义文件的数据库：%s\n", strings.Join(rep.MissingAVs, ", "))
	}
	sb.WriteString("\n## 导入文档\n\n")
	for _, d := range rep.Docs {
		sb.WriteString("- " + d + "\n")
	}
	sb.WriteString("\n## 附件\n\n")
	for _, a := range rep.Attachments {
		sb.WriteString("- " + a + "\n")
	}
	if len(rep.Skipped) > 0 {
		sb.WriteString("\n## 跳过\n\n")
		for _, s := range rep.Skipped {
			sb.WriteString("- " + s + "\n")
		}
	}
	if len(rep.DataTables) > 0 {
		sb.WriteString("\n## 数据表\n\n")
		for _, t := range rep.DataTables {
			fmt.Fprintf(&sb, "- %s（%d 列 × %d 行，后端 %s）\n", t.Rel, t.Columns, t.Rows, t.Backend)
		}
	}
	if len(rep.Failed) > 0 {
		sb.WriteString("\n## 失败\n\n")
		for _, f := range rep.Failed {
			fmt.Fprintf(&sb, "- %s：%s\n", f.Rel, f.Error)
		}
	}
	if err := writeCopied(path, []byte(sb.String())); err != nil {
		return "", err
	}
	rel, _ := filepath.Rel(dstRoot, path)
	return filepath.ToSlash(rel), nil
}

// siyuanDestRel decides the destination path for one imported document. Real
// workspaces name files by block id and keep the title in Properties, so the
// title is a far better file name; the notebook id in the first path segment
// becomes the notebook name when conf/conf.json knows it.
func siyuanDestRel(rel, title string, notebooks map[string]string) string {
	rel = filepath.ToSlash(rel)
	dir, base := path.Split(rel)
	stem := strings.TrimSuffix(base, path.Ext(base))
	if t := strings.TrimSpace(title); t != "" {
		// A SiYuan id is 14 digits, a dash and a 7 character suffix; only then
		// does the title replace it, so exported/legacy files keep their name.
		if siyuanIDPattern.MatchString(stem) {
			stem = t
		}
	}
	if dir != "" && len(notebooks) > 0 {
		parts := strings.SplitN(strings.TrimSuffix(dir, "/"), "/", 2)
		if name, ok := notebooks[parts[0]]; ok && name != "" {
			parts[0] = name
			dir = strings.Join(parts, "/") + "/"
		}
	}
	return dir + stem + ".md"
}
