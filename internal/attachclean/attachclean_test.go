package attachclean

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildTestLibrary(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("note.md", "![已用](.assets/used.png)\n![空格](.assets/used%20space.png)\n[PDF](docs/ref.pdf)\n")
	write(".assets/used.png", "used-bytes")
	write(".assets/used space.png", "space-bytes")
	write(".assets/unused.png", "unused-bytes")
	write(".assets/code.png", "code-bytes")
	write("docs/ref.pdf", "pdf-bytes")
	write("docs/only-code.md", "```\n![隐藏](.assets/code.png)\n```\n\n正文没有引用附件。\n")
	write("docs/escape.md", "![逃逸](../../../etc/outside.png)\n")
	return root
}

func rels(t *testing.T, plan *Plan) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, c := range plan.Unused {
		out[c.Rel] = true
	}
	return out
}

func TestPlanKeepsReferencedFlagsUnused(t *testing.T) {
	root := buildTestLibrary(t)
	plan, err := BuildPlan(root)
	if err != nil {
		t.Fatal(err)
	}
	got := rels(t, plan)
	for _, want := range []string{".assets/unused.png", ".assets/code.png"} {
		if !got[want] {
			t.Fatalf("want unused %s; plan unused = %v", want, plan.Unused)
		}
	}
	for _, keep := range []string{".assets/used.png", ".assets/used space.png", "docs/ref.pdf"} {
		if got[keep] {
			t.Fatalf("%s must not be unused; plan = %v", keep, plan.Unused)
		}
	}
	if plan.UsedCount != 3 {
		t.Fatalf("used count = %d, want 3", plan.UsedCount)
	}
	// The space-encoded reference resolves to the file on disk.
	for _, c := range plan.Unused {
		if strings.Contains(c.Rel, "space") {
			t.Fatalf("encoded-space file listed unused: %s", c.Rel)
		}
	}
}

func TestApplyMovesToTrashAndUndoRestores(t *testing.T) {
	root := buildTestLibrary(t)
	plan, err := BuildPlan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Unused) != 2 {
		t.Fatalf("unused = %v", plan.Unused)
	}
	before := map[string][]byte{}
	for _, c := range plan.Unused {
		data, err := os.ReadFile(c.Path)
		if err != nil {
			t.Fatal(err)
		}
		before[c.Rel] = data
	}

	run, err := Apply(plan)
	if err != nil {
		t.Fatal(err)
	}
	if run.Snapshot == "" {
		t.Fatal("cleanup should record a safety snapshot")
	}
	for rel := range before {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Fatalf("original still present after apply: %s", rel)
		}
		manifest := filepath.Join(run.TrashDir, filepath.FromSlash(rel))
		if _, err := os.Lstat(manifest); err != nil {
			t.Fatalf("trash missing %s: %v", rel, err)
		}
	}
	if len(run.Manifest.Entries) != 2 {
		t.Fatalf("manifest entries = %d", len(run.Manifest.Entries))
	}
	for _, e := range run.Manifest.Entries {
		if e.SHA256 == "" || e.Size == 0 {
			t.Fatalf("manifest entry incomplete: %+v", e)
		}
	}

	if _, err := Undo(root, run.TrashName); err != nil {
		t.Fatal(err)
	}
	for rel, data := range before {
		got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("restored missing %s: %v", rel, err)
		}
		if string(got) != string(data) {
			t.Fatalf("restored bytes differ for %s", rel)
		}
	}
	if _, err := os.Lstat(run.TrashDir); !os.IsNotExist(err) {
		t.Fatalf("trash dir should be removed after undo: %v", err)
	}
}

func TestResolveRejectsEscape(t *testing.T) {
	root := t.TempDir()
	doc := filepath.Join(root, "docs", "note.md")
	for _, raw := range []string{"../../../etc/passwd", "/etc/passwd", "../docs/../../secret.png", "..\\..\\win"} {
		if _, err := Resolve(root, doc, raw); err != ErrEscape {
			t.Fatalf("Resolve(%q) = %v, want ErrEscape", raw, err)
		}
	}
	// A root-local reference resolves cleanly.
	rel, err := Resolve(root, doc, "../.assets/ok.png")
	if err != nil {
		t.Fatal(err)
	}
	if rel != filepath.ToSlash(filepath.Join(".assets", "ok.png")) {
		t.Fatalf("rel = %s", rel)
	}
}

func TestScanCandidatesSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.png")
	if err := os.WriteFile(outside, []byte("target"), 0o644); err != nil {
		t.Fatal(err)
	}
	assetDir := filepath.Join(root, ".assets")
	if err := os.MkdirAll(assetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(assetDir, "link.png")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(assetDir, "real.png")
	if err := os.WriteFile(real, []byte("real"), 0o644); err != nil {
		t.Fatal(err)
	}
	cands, err := scanCandidates(root)
	if err != nil {
		t.Fatal(err)
	}
	foundReal := false
	for _, c := range cands {
		if c.Rel == ".assets/link.png" {
			t.Fatal("symlink must not be a candidate: " + c.Rel)
		}
		if c.Rel == ".assets/real.png" {
			foundReal = true
		}
	}
	if !foundReal {
		t.Fatal("regular attachment was not listed")
	}
}

func TestUndoRejectsManifestEscape(t *testing.T) {
	root := buildTestLibrary(t)
	plan, _ := BuildPlan(root)
	run, err := Apply(plan)
	if err != nil {
		t.Fatal(err)
	}
	// Tamper the manifest with an escaping original path; undo must refuse it.
	manifestPath := filepath.Join(run.TrashDir, "manifest.json")
	data, _ := os.ReadFile(manifestPath)
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	m.Entries[0].Rel = "../evil.txt"
	m.Entries[0].Original = "../evil.txt"
	bad, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(manifestPath, bad, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Undo(root, run.TrashName); err != ErrEscape {
		t.Fatalf("Undo = %v, want ErrEscape", err)
	}
	if _, err := os.Lstat(filepath.Join(root, "evil.txt")); !os.IsNotExist(err) {
		t.Fatal("escape wrote outside root")
	}
}
