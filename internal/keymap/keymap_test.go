package keymap

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func testStore(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	return New(root), root
}

func TestDefaultBindingsAndMatch(t *testing.T) {
	s, _ := testStore(t)
	if b := s.Binding("quick"); !b.Equal(Binding{Mods: []string{"Cmd"}, Key: "P"}) {
		t.Errorf("quick default = %+v", b)
	}
	if id := s.Match(Binding{Mods: []string{"Cmd"}, Key: "P"}); id != "quick" {
		t.Errorf("match Cmd+P = %q", id)
	}
	if s.Match(Binding{Key: "X"}) != "" {
		t.Error("unbound key should match nothing")
	}
}

func TestSetClearResetAndConflict(t *testing.T) {
	s, _ := testStore(t)
	if err := s.SetBinding("quick", Binding{Mods: []string{"Ctrl"}, Key: "K"}); err != nil {
		t.Fatal(err)
	}
	if other, ok := s.Conflict("quick", Binding{Mods: []string{"Cmd"}, Key: "K"}); !ok || other != "commands" {
		t.Errorf("Cmd+K should conflict with commands, got %q ok=%v", other, ok)
	}
	if _, ok := s.Conflict("quick", Binding{Mods: []string{"Ctrl"}, Key: "K"}); ok {
		t.Error("quick's own new binding must not conflict with itself")
	}
	if err := s.SetBinding("commands", Binding{Mods: []string{"Ctrl"}, Key: "K"}); err != nil {
		t.Fatal(err)
	}
	if other, ok := s.Conflict("quick", Binding{Mods: []string{"Ctrl"}, Key: "K"}); !ok || other != "commands" {
		t.Errorf("Ctrl+K should now conflict with commands, got %q", other)
	}

	_ = s.Clear("quick")
	if !s.Binding("quick").Empty() {
		t.Error("cleared quick should be empty")
	}
	if !s.IsDefault("commands") == false {
		t.Error("commands was overridden")
	}
	_ = s.Reset("quick")
	if !s.IsDefault("quick") {
		t.Error("reset should restore the factory binding")
	}

	if err := s.SetBinding("nope", Binding{Key: "X"}); err == nil {
		t.Error("unknown command must be rejected")
	}
	if err := s.Clear("nope"); err == nil {
		t.Error("unknown command clear must be rejected")
	}
}

func TestPersistenceAndCorruptFallback(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	_ = s.SetBinding("quick", Binding{Mods: []string{"Ctrl"}, Key: "K"})
	_ = s.Clear("gallery")
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	reloaded := New(root)
	if b := reloaded.Binding("quick"); !b.Equal(Binding{Mods: []string{"Ctrl"}, Key: "K"}) {
		t.Errorf("reloaded quick = %+v", b)
	}
	if !reloaded.Binding("gallery").Empty() {
		t.Error("reloaded gallery should stay cleared")
	}

	if err := os.WriteFile(Path(root), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	fallback := New(root)
	if !fallback.IsDefault("quick") || !fallback.IsDefault("gallery") {
		t.Error("corrupt keymap file should fall back to defaults")
	}
}

func TestResetAll(t *testing.T) {
	s, _ := testStore(t)
	_ = s.SetBinding("quick", Binding{Key: "X"})
	_ = s.SetBinding("save", Binding{Key: "Y"})
	s.ResetAll()
	for _, id := range []string{"quick", "save"} {
		if !s.IsDefault(id) {
			t.Errorf("%s should follow defaults after ResetAll", id)
		}
	}
}

func TestCanonicalModOrder(t *testing.T) {
	a := Binding{Mods: []string{"Shift", "Cmd"}, Key: "p"}
	b := Binding{Mods: []string{"Cmd", "Shift"}, Key: "P"}
	if !a.Equal(b) {
		t.Error("modifier order and key casing must not matter")
	}
	if got := a.Canonical().Mods; !reflect.DeepEqual(got, []string{"Cmd", "Shift"}) {
		t.Errorf("canonical mods = %v", got)
	}
	_ = filepath.Join
}
