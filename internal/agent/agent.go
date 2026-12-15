// Package agent implements the built-in local Agent actions for Gedit. Every
// action computes a dry-run plan first (files touched + before/after change
// fragments) and only mutates the library when the plan is applied. Applied
// writes go through the atomic writer and the version snapshot store in
// internal/safety; no action ever runs a shell or passes tool output back
// into a file path.
package agent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/props"
	"github.com/gexiaosen/gedit/internal/safety"
	"github.com/gexiaosen/gedit/internal/search"
)

// MaxPreviewLines bounds the change fragments shown in a plan and CLI output.
const MaxPreviewLines = 12

// ErrUnsafe means a parameter tried to escape the library root.
var ErrUnsafe = errors.New("agent: path escapes library root")

// Param describes one input of a built-in action. The panel turns it into a
// form field; the CLI takes it from --args JSON.
type Param struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Type     string `json:"type"` // text, multiline, select
	Required bool   `json:"required"`
	Hint     string `json:"hint,omitempty"`
}

// Action is one built-in local Agent action, independent of any external
// model API.
type Action struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	Description string  `json:"description"`
	ReadOnly    bool    `json:"readOnly"`
	Params      []Param `json:"params"`
}

// Registry lists the built-in actions in panel order.
var Registry = []Action{
	{
		ID:          "read-doc",
		Label:       "读文档",
		Description: "读取库内文档，预览前若干行（只读）",
		ReadOnly:    true,
		Params:      []Param{{Name: "path", Label: "文档路径", Type: "text", Required: true, Hint: "相对库根目录"}},
	},
	{
		ID:          "search-library",
		Label:       "搜索库",
		Description: "按关键词搜索全库标题、路径与正文（只读）",
		ReadOnly:    true,
		Params:      []Param{{Name: "query", Label: "关键词", Type: "text", Required: true}},
	},
	{
		ID:          "replace-text",
		Label:       "替换文本",
		Description: "在指定文档内把旧文本替换为新文本，先预览差异",
		Params: []Param{
			{Name: "path", Label: "文档路径", Type: "text", Required: true},
			{Name: "old", Label: "旧文本", Type: "text", Required: true},
			{Name: "new", Label: "新文本", Type: "text", Required: false},
		},
	},
	{
		ID:          "new-doc",
		Label:       "新建文档",
		Description: "在库内新建 Markdown 文档，已存在时拒绝覆盖",
		Params: []Param{
			{Name: "path", Label: "文档路径", Type: "text", Required: true, Hint: "可省略 .md 后缀"},
			{Name: "title", Label: "标题", Type: "text"},
			{Name: "body", Label: "正文", Type: "multiline"},
		},
	},
	{
		ID:          "insert-block",
		Label:       "插入块",
		Description: "把一段内容追加到文档末尾，先预览新增片段",
		Params: []Param{
			{Name: "path", Label: "文档路径", Type: "text", Required: true},
			{Name: "text", Label: "插入内容", Type: "multiline", Required: true},
		},
	},
	{
		ID:          "organize-tags",
		Label:       "整理标签",
		Description: "去重并排序文档 front matter 中的标签",
		Params:      []Param{{Name: "path", Label: "文档路径", Type: "text", Required: true}},
	},
}

// Find returns the action with the given id.
func Find(id string) (Action, bool) {
	for _, a := range Registry {
		if a.ID == id {
			return a, true
		}
	}
	return Action{}, false
}

// Hunk is one line-level before/after fragment in a plan.
type Hunk struct {
	Line int    `json:"line"`
	Old  string `json:"old,omitempty"`
	New  string `json:"new,omitempty"`
}

// Change is one document the plan touches.
type Change struct {
	Rel     string `json:"rel"`
	Exists  bool   `json:"exists"`
	OldSize int64  `json:"oldSize"`
	NewSize int64  `json:"newSize"`
	Summary string `json:"summary"`
	Hunks   []Hunk `json:"hunks,omitempty"`
}

// Plan is the dry-run preview of one action: which files change and how.
type Plan struct {
	Action   string            `json:"action"`
	Label    string            `json:"label"`
	ReadOnly bool              `json:"readOnly"`
	Params   map[string]string `json:"params"`
	// Context carries the position reference the panel or CLI attached: the
	// current document, block index, selection or anchor. It is informational
	// for built-in actions and is recorded in the history entry; actions do
	// not resolve paths from it.
	Context map[string]string `json:"context,omitempty"`
	Message string            `json:"message"`
	Changes []Change          `json:"changes"`
}

// ApplyResult is what an applied action reports back to the panel and CLI.
type ApplyResult struct {
	Applied bool     `json:"applied"`
	Message string   `json:"message"`
	Files   []string `json:"files"`
}

// Runner applies built-in actions against one library root.
type Runner struct {
	Root        string
	BudgetBytes int64
	logMu       sync.Mutex
}

// New returns a Runner bound to library root.
func New(root string) *Runner { return &Runner{Root: root} }

// Plan builds the dry-run preview for actionID with params. The optional
// ctx attaches a position reference (current document, block, selection) to
// the plan and history. It reads the library but never writes a document, a
// snapshot or the agent log.
func (r *Runner) Plan(actionID string, params map[string]string, ctx ...map[string]string) (Plan, error) {
	act, ok := Find(actionID)
	if !ok {
		return Plan{}, fmt.Errorf("agent: unknown action %q", actionID)
	}
	p := Plan{Action: act.ID, Label: act.Label, ReadOnly: act.ReadOnly, Params: params}
	if len(ctx) > 0 {
		p.Context = marshalParams(ctx[0])
	}
	switch act.ID {
	case "read-doc":
		ch, msg, err := r.planRead(params)
		if err != nil {
			return Plan{}, err
		}
		p.Changes, p.Message = []Change{ch}, msg
	case "search-library":
		changes, msg, err := r.planSearch(params)
		if err != nil {
			return Plan{}, err
		}
		p.Changes, p.Message = changes, msg
	case "replace-text":
		ch, msg, err := r.planReplace(params)
		if err != nil {
			return Plan{}, err
		}
		p.Changes, p.Message = []Change{ch}, msg
	case "new-doc":
		ch, msg, err := r.planNew(params)
		if err != nil {
			return Plan{}, err
		}
		p.Changes, p.Message = []Change{ch}, msg
		p.Params["path"] = ch.Rel
	case "insert-block":
		ch, msg, err := r.planInsert(params)
		if err != nil {
			return Plan{}, err
		}
		p.Changes, p.Message = []Change{ch}, msg
	case "organize-tags":
		ch, msg, err := r.planOrganizeTags(params)
		if err != nil {
			return Plan{}, err
		}
		p.Changes, p.Message = []Change{ch}, msg
	}
	return p, nil
}

// Apply executes the action described by plan against fresh library state.
// Mutating actions snapshot the previous bytes, write atomically, and append a
// log entry. Read-only actions report their preview result without writing.
func (r *Runner) Apply(p Plan) (ApplyResult, error) {
	res := ApplyResult{Applied: false, Files: changedFiles(p.Changes)}
	switch p.Action {
	case "read-doc", "search-library":
		res.Message = p.Message
		_ = r.log(p, false, "readonly", res.Message, res.Files)
		return res, nil
	}

	// Recompute the next content from current state instead of trusting the
	// plan bytes, so a stale or tampered plan cannot write foreign content.
	files, msg, err := r.applyMutating(p.Action, p.Params)
	if err != nil {
		_ = r.log(p, false, "failed", err.Error(), nil)
		return ApplyResult{}, err
	}
	res.Applied = true
	res.Files = files
	res.Message = msg
	_ = r.log(p, true, "applied", msg, files)
	return res, nil
}

// applyMutating recomputes and writes one mutating action, returning the
// touched relative paths and a human message.
func (r *Runner) applyMutating(actionID string, params map[string]string) ([]string, string, error) {
	switch actionID {
	case "replace-text":
		return r.applyReplace(params)
	case "new-doc":
		return r.applyNew(params)
	case "insert-block":
		return r.applyInsert(params)
	case "organize-tags":
		return r.applyOrganizeTags(params)
	}
	return nil, "", fmt.Errorf("agent: unknown action %q", actionID)
}

// ---- read-only plans ----

func (r *Runner) planRead(params map[string]string) (Change, string, error) {
	f, err := r.findDoc(params["path"])
	if err != nil {
		return Change{}, "", err
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return Change{}, "", err
	}
	return Change{Rel: f.Rel, Exists: true, OldSize: int64(len(data)), NewSize: int64(len(data)),
		Summary: "读取文档（只读）"}, firstLines(stripFrontMatter(string(data)), MaxPreviewLines), nil
}

func (r *Runner) planSearch(params map[string]string) ([]Change, string, error) {
	query := strings.TrimSpace(params["query"])
	if query == "" {
		return nil, "", errors.New("agent: 搜索关键词为空")
	}
	m, err := search.Compile(query, search.Options{})
	if err != nil {
		return nil, "", fmt.Errorf("agent: 搜索表达式: %w", err)
	}
	res, err := library.Scan(r.Root)
	if err != nil {
		return nil, "", err
	}
	var changes []Change
	for _, f := range res.Files {
		if f.Kind != library.Markdown && f.Kind != library.DocxXML {
			continue
		}
		text := sourceText(f)
		hits := m.MatchIndex(search.NewIndex(text))
		if len(hits) == 0 {
			continue
		}
		changes = append(changes, Change{Rel: f.Rel, Exists: true, Summary: search.Snippet(text, hits[0], 48)})
	}
	return changes, fmt.Sprintf("命中 %d 篇文档", len(changes)), nil
}

// ---- mutating plans ----

func (r *Runner) planReplace(params map[string]string) (Change, string, error) {
	f, old, err := r.readDoc(params["path"])
	if err != nil {
		return Change{}, "", err
	}
	oldText := params["old"]
	if oldText == "" {
		return Change{}, "", errors.New("agent: 旧文本为空")
	}
	if !strings.Contains(old, oldText) {
		return Change{}, "", errors.New("agent: 文档中未找到旧文本")
	}
	next := strings.ReplaceAll(old, oldText, params["new"])
	count := strings.Count(old, oldText)
	return Change{Rel: f.Rel, Exists: true, OldSize: int64(len(old)), NewSize: int64(len(next)),
			Summary: fmt.Sprintf("替换 %d 处文本", count), Hunks: lineHunks(old, next)},
		"预览：以下片段将被替换", nil
}

func (r *Runner) planNew(params map[string]string) (Change, string, error) {
	rel, err := safeRel(params["path"])
	if err != nil {
		return Change{}, "", err
	}
	rel = ensureMarkdown(rel)
	if _, err := os.Stat(r.abs(rel)); err == nil {
		return Change{}, "", errors.New("agent: 文档已存在: " + rel)
	}
	src := buildDoc(params["title"], params["body"])
	return Change{Rel: rel, Exists: false, NewSize: int64(len(src)), Summary: "新建 Markdown 文档"},
		"预览：将新建文档并写入正文", nil
}

func (r *Runner) planInsert(params map[string]string) (Change, string, error) {
	f, old, err := r.readDoc(params["path"])
	if err != nil {
		return Change{}, "", err
	}
	block := strings.TrimSpace(params["text"])
	if block == "" {
		return Change{}, "", errors.New("agent: 插入内容为空")
	}
	next := strings.TrimRight(old, "\n") + "\n\n" + block + "\n"
	return Change{Rel: f.Rel, Exists: true, OldSize: int64(len(old)), NewSize: int64(len(next)),
			Summary: "在文档末尾插入内容", Hunks: appendedHunks(old, next)},
		"预览：以下片段将追加到文档末尾", nil
}

func (r *Runner) planOrganizeTags(params map[string]string) (Change, string, error) {
	f, old, err := r.readDoc(params["path"])
	if err != nil {
		return Change{}, "", err
	}
	current := props.Parse(old).Tags
	clean := dedupeSort(current)
	next := props.SetTags(old, clean)
	hunks := []Hunk{}
	if next != old {
		hunks = []Hunk{{Old: strings.Join(current, ", "), New: strings.Join(clean, ", ")}}
	}
	msg := "标签已规范，无需变更"
	if next != old {
		msg = "预览：标签去重并排序"
	}
	return Change{Rel: f.Rel, Exists: true, OldSize: int64(len(old)), NewSize: int64(len(next)),
		Summary: "整理 front matter 标签", Hunks: hunks}, msg, nil
}

// ---- mutating apply ----

func (r *Runner) applyReplace(params map[string]string) ([]string, string, error) {
	f, old, err := r.readDoc(params["path"])
	if err != nil {
		return nil, "", err
	}
	oldText := params["old"]
	if !strings.Contains(old, oldText) {
		return nil, "", errors.New("agent: 文档中未找到旧文本")
	}
	next := strings.ReplaceAll(old, oldText, params["new"])
	if err := r.writeDoc(f.Rel, []byte(old), []byte(next)); err != nil {
		return nil, "", err
	}
	return []string{f.Rel}, fmt.Sprintf("已替换 %d 处文本: %s", strings.Count(old, oldText), f.Rel), nil
}

func (r *Runner) applyNew(params map[string]string) ([]string, string, error) {
	rel, err := safeRel(params["path"])
	if err != nil {
		return nil, "", err
	}
	rel = ensureMarkdown(rel)
	path := r.abs(rel)
	if _, err := os.Stat(path); err == nil {
		return nil, "", errors.New("agent: 文档已存在: " + rel)
	}
	src := buildDoc(params["title"], params["body"])
	if err := safety.WriteFileAtomic(path, []byte(src)); err != nil {
		return nil, "", err
	}
	return []string{rel}, "已新建文档: " + rel, nil
}

func (r *Runner) applyInsert(params map[string]string) ([]string, string, error) {
	f, old, err := r.readDoc(params["path"])
	if err != nil {
		return nil, "", err
	}
	block := strings.TrimSpace(params["text"])
	next := strings.TrimRight(old, "\n") + "\n\n" + block + "\n"
	if err := r.writeDoc(f.Rel, []byte(old), []byte(next)); err != nil {
		return nil, "", err
	}
	return []string{f.Rel}, "已插入内容: " + f.Rel, nil
}

func (r *Runner) applyOrganizeTags(params map[string]string) ([]string, string, error) {
	f, old, err := r.readDoc(params["path"])
	if err != nil {
		return nil, "", err
	}
	clean := dedupeSort(props.Parse(old).Tags)
	next := props.SetTags(old, clean)
	if next == old {
		return []string{f.Rel}, "标签已规范，无需变更: " + f.Rel, nil
	}
	if err := r.writeDoc(f.Rel, []byte(old), []byte(next)); err != nil {
		return nil, "", err
	}
	return []string{f.Rel}, "已整理标签: " + f.Rel, nil
}

// writeDoc snapshots the previous bytes and writes the next content atomically.
func (r *Runner) writeDoc(rel string, old, next []byte) error {
	if len(old) > 0 {
		policy := safety.Policy{
			Retain:      20,
			Source:      safety.SourceAgent,
			BudgetBytes: r.BudgetBytes,
		}
		if _, err := (safety.Store{Root: r.Root}).SnapshotPolicy(rel, old, policy); err != nil {
			return err
		}
	}
	return safety.WriteFileAtomic(r.abs(rel), next)
}

// ---- helpers ----

func (r *Runner) findDoc(rel string) (library.File, error) {
	rel, err := safeRel(rel)
	if err != nil {
		return library.File{}, err
	}
	res, err := library.Scan(r.Root)
	if err != nil {
		return library.File{}, err
	}
	for _, f := range res.Files {
		if f.Rel == rel {
			if f.Kind == library.Unsupported {
				return library.File{}, errors.New("agent: 不支持的类型: " + rel)
			}
			return f, nil
		}
	}
	return library.File{}, errors.New("agent: 未找到文档: " + rel)
}

func (r *Runner) readDoc(rel string) (library.File, string, error) {
	f, err := r.findDoc(rel)
	if err != nil {
		return library.File{}, "", err
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return library.File{}, "", err
	}
	return f, string(data), nil
}

func (r *Runner) abs(rel string) string {
	return filepath.Join(r.Root, filepath.FromSlash(rel))
}

func safeRel(rel string) (string, error) {
	rel = filepath.ToSlash(strings.TrimSpace(rel))
	rel = strings.TrimPrefix(rel, "./")
	if rel == "" || filepath.IsAbs(rel) || strings.Contains(rel, "..") {
		return "", ErrUnsafe
	}
	if rel == ".gedit" || strings.HasPrefix(rel, ".gedit/") {
		return "", ErrUnsafe
	}
	return rel, nil
}

func ensureMarkdown(rel string) string {
	if ext := filepath.Ext(rel); ext == ".md" || ext == ".markdown" {
		return rel
	}
	return rel + ".md"
}

func buildDoc(title, body string) string {
	var sb strings.Builder
	title = strings.TrimSpace(title)
	if title != "" {
		sb.WriteString("# " + title + "\n\n")
	}
	body = strings.TrimSpace(body)
	if body != "" {
		sb.WriteString(body + "\n")
	}
	return sb.String()
}

func sourceText(f library.File) string {
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return ""
	}
	if f.Kind == library.Markdown {
		return stripFrontMatter(string(data))
	}
	return string(data)
}

func stripFrontMatter(src string) string {
	rest := strings.TrimPrefix(src, "---\n")
	rest = strings.TrimPrefix(rest, "---\r\n")
	if rest != src {
		if idx := strings.Index(rest, "\n---"); idx >= 0 {
			return strings.TrimLeft(rest[idx+4:], "\r\n")
		}
	}
	return src
}

func firstLines(src string, n int) string {
	lines := strings.SplitAfter(src, "\n")
	if len(lines) > n {
		lines = lines[:n]
		lines = append(lines, "…\n")
	}
	return strings.TrimSpace(strings.Join(lines, ""))
}

func lineHunks(old, next string) []Hunk {
	o := strings.Split(old, "\n")
	nw := strings.Split(next, "\n")
	if len(o) != len(nw) {
		return []Hunk{{Old: truncate(old, 400), New: truncate(next, 400)}}
	}
	var hunks []Hunk
	for i := range o {
		if o[i] != nw[i] {
			hunks = append(hunks, Hunk{Line: i + 1, Old: o[i], New: nw[i]})
		}
	}
	return hunks
}

func appendedHunks(old, next string) []Hunk {
	o := strings.Split(old, "\n")
	nw := strings.Split(next, "\n")
	start := len(o)
	if start > len(nw) {
		start = len(nw)
	}
	var hunks []Hunk
	for i := start; i < len(nw); i++ {
		hunks = append(hunks, Hunk{Line: i + 1, New: nw[i]})
	}
	return hunks
}

func dedupeSort(tags []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func changedFiles(changes []Change) []string {
	var files []string
	for _, c := range changes {
		if c.Rel != "" {
			files = append(files, c.Rel)
		}
	}
	return files
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// now is a package-level var so tests can pin the timestamp if needed.
var now = time.Now

// marshalParams keeps the log JSON compact and stable.
func marshalParams(p map[string]string) map[string]string {
	if len(p) == 0 {
		return nil
	}
	out := make(map[string]string, len(p))
	for k, v := range p {
		out[k] = v
	}
	return out
}
