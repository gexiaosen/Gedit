package session

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func paths(ts []Tab) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.Path
	}
	return out
}

func TestOrderedPinnedFirst(t *testing.T) {
	tests := []struct {
		name string
		in   []Tab
		want []string
	}{
		{
			name: "pinned first, insertion order kept in each group",
			in: []Tab{
				{Path: "a", Pinned: false},
				{Path: "b", Pinned: true},
				{Path: "c", Pinned: false},
				{Path: "d", Pinned: true},
			},
			want: []string{"b", "d", "a", "c"},
		},
		{
			name: "all unpinned keeps order",
			in:   []Tab{{"x", false}, {"y", false}, {"z", false}},
			want: []string{"x", "y", "z"},
		},
		{
			name: "all pinned keeps order",
			in:   []Tab{{"x", true}, {"y", true}},
			want: []string{"x", "y"},
		},
		{
			name: "empty",
			in:   nil,
			want: []string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := paths(State{Tabs: tt.in}.Ordered())
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Ordered() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidateDropsInvalidPaths(t *testing.T) {
	existing := map[string]bool{
		"/lib/keep1.md":  true,
		"/lib/keep2.md":  true,
		"/lib/pinned.md": true,
	}
	tests := []struct {
		name       string
		tabs       []Tab
		active     string
		wantTabs   []string
		wantActive string
	}{
		{
			name: "missing paths removed, active kept",
			tabs: []Tab{
				{Path: "/lib/keep1.md"},
				{Path: "/lib/gone.md"},
				{Path: "/lib/keep2.md"},
			},
			active:     "/lib/keep2.md",
			wantTabs:   []string{"/lib/keep1.md", "/lib/keep2.md"},
			wantActive: "/lib/keep2.md",
		},
		{
			name: "active missing falls back to first tab",
			tabs: []Tab{
				{Path: "/lib/keep1.md"},
				{Path: "/lib/gone.md"},
			},
			active:     "/lib/gone.md",
			wantTabs:   []string{"/lib/keep1.md"},
			wantActive: "/lib/keep1.md",
		},
		{
			name: "active path not among tabs falls back to first",
			tabs: []Tab{
				{Path: "/lib/keep1.md"},
				{Path: "/lib/keep2.md"},
			},
			active:     "/lib/other.md",
			wantTabs:   []string{"/lib/keep1.md", "/lib/keep2.md"},
			wantActive: "/lib/keep1.md",
		},
		{
			name:       "everything invalid leaves empty state",
			tabs:       []Tab{{Path: "/lib/gone.md"}, {Path: ""}},
			active:     "/lib/gone.md",
			wantTabs:   []string{},
			wantActive: "",
		},
		{
			name:       "pinned flag survives filtering",
			tabs:       []Tab{{Path: "/lib/pinned.md", Pinned: true}, {Path: "/lib/gone.md"}},
			active:     "/lib/pinned.md",
			wantTabs:   []string{"/lib/pinned.md"},
			wantActive: "/lib/pinned.md",
		},
	}
	exists := func(p string) bool { return existing[p] }
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := State{Tabs: tt.tabs, Active: tt.active}.Validate(exists)
			if gotPaths := paths(got.Tabs); !reflect.DeepEqual(gotPaths, tt.wantTabs) {
				t.Errorf("tabs = %v, want %v", gotPaths, tt.wantTabs)
			}
			if got.Active != tt.wantActive {
				t.Errorf("active = %q, want %q", got.Active, tt.wantActive)
			}
		})
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	root := t.TempDir()
	in := State{
		Tabs: []Tab{
			{Path: "/lib/notes.md", Pinned: true},
			{Path: "/lib/today.md"},
		},
		Active: "/lib/today.md",
	}
	if err := Save(root, in); err != nil {
		t.Fatalf("Save: %v", err)
	}
	// Save must create the missing parent directory itself.
	if info, err := os.Stat(filepath.Join(root, ".gedit")); err != nil || !info.IsDir() {
		t.Errorf(".gedit dir missing or not a directory: %v", err)
	}
	got, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(got, in) {
		t.Errorf("round trip = %+v, want %+v", got, in)
	}

	// The persisted JSON uses stable field names.
	raw, err := os.ReadFile(filepath.Join(root, ".gedit", "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"tabs"`, `"path"`, `"pinned"`, `"active"`} {
		if !strings.Contains(string(raw), field) {
			t.Errorf("session.json missing %s: %s", field, raw)
		}
	}
}

func TestLoadMissingFileReturnsZeroState(t *testing.T) {
	st, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load on missing file: %v", err)
	}
	if !reflect.DeepEqual(st, State{}) {
		t.Errorf("Load on missing file = %+v, want zero State", st)
	}
}

func TestLoadCorruptJSONReturnsErrorWithoutPanic(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".gedit")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "session.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := Load(root)
	if err == nil {
		t.Fatal("Load on corrupt JSON: want error, got nil")
	}
	if !reflect.DeepEqual(st, State{}) {
		t.Errorf("corrupt load = %+v, want zero State", st)
	}
}

func TestSaveCreatesParentDirectoryWhenMissing(t *testing.T) {
	root := filepath.Join(t.TempDir(), "nested", "root")
	if err := Save(root, State{Active: "/lib/only.md"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := Load(root); err != nil {
		t.Fatalf("Load after Save: %v", err)
	}
}

func TestHistoryNavigation(t *testing.T) {
	type op struct {
		op           string // visit, back, forward
		path         string
		wantCurrent  string
		wantBack     bool
		wantForward  bool
		wantOpReturn string // expected path from back/forward; "" when op fails
		wantOpOK     bool
	}
	tests := []struct {
		name string
		ops  []op
	}{
		{
			name: "same path visited twice does not duplicate",
			ops: []op{
				{op: "visit", path: "a", wantCurrent: "a", wantBack: false, wantForward: false},
				{op: "visit", path: "a", wantCurrent: "a", wantBack: false, wantForward: false},
			},
		},
		{
			name: "back and forward walk the stack",
			ops: []op{
				{op: "visit", path: "a", wantCurrent: "a", wantBack: false, wantForward: false},
				{op: "visit", path: "b", wantCurrent: "b", wantBack: true, wantForward: false},
				{op: "visit", path: "c", wantCurrent: "c", wantBack: true, wantForward: false},
				{op: "back", wantCurrent: "b", wantBack: true, wantForward: true, wantOpReturn: "b", wantOpOK: true},
				{op: "back", wantCurrent: "a", wantBack: false, wantForward: true, wantOpReturn: "a", wantOpOK: true},
				{op: "back", wantCurrent: "a", wantBack: false, wantForward: true, wantOpReturn: "", wantOpOK: false},
				{op: "forward", wantCurrent: "b", wantBack: true, wantForward: true, wantOpReturn: "b", wantOpOK: true},
				{op: "forward", wantCurrent: "c", wantBack: true, wantForward: false, wantOpReturn: "c", wantOpOK: true},
				{op: "forward", wantCurrent: "c", wantBack: true, wantForward: false, wantOpReturn: "", wantOpOK: false},
			},
		},
		{
			name: "visiting after back clears forward history",
			ops: []op{
				{op: "visit", path: "a", wantCurrent: "a"},
				{op: "visit", path: "b", wantCurrent: "b", wantBack: true},
				{op: "visit", path: "c", wantCurrent: "c", wantBack: true},
				{op: "back", wantCurrent: "b", wantBack: true, wantForward: true, wantOpReturn: "b", wantOpOK: true},
				{op: "back", wantCurrent: "a", wantBack: false, wantForward: true, wantOpReturn: "a", wantOpOK: true},
				{op: "visit", path: "d", wantCurrent: "d", wantBack: true, wantForward: false},
				{op: "forward", wantCurrent: "d", wantBack: true, wantForward: false, wantOpReturn: "", wantOpOK: false},
			},
		},
		{
			name: "empty path is ignored",
			ops: []op{
				{op: "visit", path: "a", wantCurrent: "a"},
				{op: "visit", path: "", wantCurrent: "a", wantBack: false},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHistory()
			for i, o := range tt.ops {
				switch o.op {
				case "visit":
					h.Visit(o.path)
				case "back":
					got, ok := h.Back()
					if ok != o.wantOpOK || got != o.wantOpReturn {
						t.Fatalf("op %d Back() = %q, %v; want %q, %v", i, got, ok, o.wantOpReturn, o.wantOpOK)
					}
				case "forward":
					got, ok := h.Forward()
					if ok != o.wantOpOK || got != o.wantOpReturn {
						t.Fatalf("op %d Forward() = %q, %v; want %q, %v", i, got, ok, o.wantOpReturn, o.wantOpOK)
					}
				}
				if h.Current() != o.wantCurrent {
					t.Errorf("op %d: Current() = %q, want %q", i, h.Current(), o.wantCurrent)
				}
				if h.CanBack() != o.wantBack {
					t.Errorf("op %d: CanBack() = %v, want %v", i, h.CanBack(), o.wantBack)
				}
				if h.CanForward() != o.wantForward {
					t.Errorf("op %d: CanForward() = %v, want %v", i, h.CanForward(), o.wantForward)
				}
			}
		})
	}
}

func TestHistoryCapsAtFifty(t *testing.T) {
	h := NewHistory()
	const total = historyCap + 5
	for i := 1; i <= total; i++ {
		h.Visit("/doc/" + strconv.Itoa(i))
	}
	if h.Current() != "/doc/"+strconv.Itoa(total) {
		t.Errorf("Current() = %q", h.Current())
	}
	// Walk back through the retained window; the oldest surviving entry is
	// number 6 (55 - 50 + 1).
	for i := 0; i < historyCap-1; i++ {
		if _, ok := h.Back(); !ok {
			t.Fatalf("Back() %d: expected retained entry", i)
		}
	}
	if h.Current() != "/doc/6" {
		t.Errorf("after cap, oldest current = %q, want /doc/6", h.Current())
	}
	if h.CanBack() {
		t.Error("CanBack() = true at oldest retained entry, want false")
	}
}

func TestValidateDropsMissingRecent(t *testing.T) {
	st := State{Recent: []string{"/l/a.md", "/l/gone.md", "/l/a.md", ""}}
	st = st.Validate(func(p string) bool { return p == "/l/a.md" })
	if len(st.Recent) != 1 || st.Recent[0] != "/l/a.md" {
		t.Fatalf("recent = %v, want only /l/a.md", st.Recent)
	}
}

func TestLegacySingleWindowFormatNormalizes(t *testing.T) {
	dir := t.TempDir()
	old := `{"tabs":[{"path":"/l/a.md","pinned":true},{"path":"/l/b.md","pinned":false}],"active":"/l/b.md","recent":["/l/a.md"]}`
	if err := os.MkdirAll(filepath.Join(dir, ".gedit"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gedit", "session.json"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	st = st.Validate(func(p string) bool { return true })
	if len(st.Windows) != 1 {
		t.Fatalf("windows = %d, want 1", len(st.Windows))
	}
	w := st.Windows[0]
	if w.Main.Active != "/l/b.md" || len(w.Main.Tabs) != 2 {
		t.Fatalf("main pane = %+v", w.Main)
	}
	if !w.Main.Tabs[0].Pinned || w.Main.Tabs[1].Pinned {
		t.Errorf("pinned flags = %+v", w.Main.Tabs)
	}
	if len(w.Main.Recent) != 1 || w.Main.Recent[0] != "/l/a.md" {
		t.Errorf("recent = %v", w.Main.Recent)
	}
}

func TestMultiWindowSessionRoundtrip(t *testing.T) {
	dir := t.TempDir()
	st := State{Windows: []WindowRecord{
		{
			Main:    PaneRecord{Tabs: []Tab{{Path: "/l/a.md"}}, Active: "/l/a.md"},
			SplitOn: true, SplitVertical: true, SplitRatio: 62,
			Split: PaneRecord{Tabs: []Tab{{Path: "/l/b.md"}}, Active: "/l/b.md"},
		},
		{Main: PaneRecord{Tabs: []Tab{{Path: "/l/c.md"}}, Active: "/l/c.md"}},
	}}
	if err := Save(dir, st); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got = got.Validate(func(p string) bool { return true })
	if len(got.Windows) != 2 {
		t.Fatalf("windows = %d, want 2", len(got.Windows))
	}
	w0, w1 := got.Windows[0], got.Windows[1]
	if !w0.SplitOn || !w0.SplitVertical || w0.SplitRatio != 62 {
		t.Errorf("split layout = on %v vertical %v ratio %v", w0.SplitOn, w0.SplitVertical, w0.SplitRatio)
	}
	if w0.Split.Active != "/l/b.md" || len(w0.Split.Tabs) != 1 {
		t.Errorf("split pane = %+v", w0.Split)
	}
	if w1.Main.Active != "/l/c.md" {
		t.Errorf("secondary window active = %q", w1.Main.Active)
	}
	if got.Active != "/l/a.md" || len(got.Tabs) != 1 {
		t.Errorf("legacy mirror = tabs %v active %q", got.Tabs, got.Active)
	}
}

func TestValidateDropsSplitWithoutTabs(t *testing.T) {
	st := State{Windows: []WindowRecord{{
		Main:    PaneRecord{Active: "/l/a.md"},
		SplitOn: true,
		Split:   PaneRecord{Active: "/l/gone"},
	}}}
	st = st.Validate(func(p string) bool { return p == "/l/a.md" })
	if st.Windows[0].SplitOn {
		t.Error("split kept after its second pane lost every tab")
	}
	if st.Windows[0].SplitRatio != 50 {
		t.Errorf("ratio = %v, want restored default 50", st.Windows[0].SplitRatio)
	}
}
