package ctheme

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseColorsAndFonts(t *testing.T) {
	src := `/* 注释：不应参与解析 */
:root {
  --bg: #faf7f2;
  --paper: #fff;
  --text: rgb(43, 38, 34);
  --muted: rgba(122, 115, 106, 0.8);
  --accent: #9c5a30;
  --code-bg: hsl(1, 2%, 3%); /* unknown-ish: rejected */
  --radius: 6px;
  --ui-font: "Noto Sans SC";
  --mono-font: 'JetBrains Mono';
  --body-scale: 1.0;
  --unknown-var: 123;
}
`
	th := Parse(src)
	if th.BG == nil || th.BG.R != 0xfa || th.BG.G != 0xf7 || th.BG.B != 0xf2 {
		t.Errorf("BG = %+v", th.BG)
	}
	if th.Paper == nil || th.Paper.R != 255 {
		t.Errorf("Paper = %+v", th.Paper)
	}
	if th.Text == nil || th.Text.R != 43 || th.Text.G != 38 {
		t.Errorf("Text = %+v", th.Text)
	}
	if th.Muted == nil || th.Muted.A != 204 {
		t.Errorf("Muted alpha = %+v", th.Muted)
	}
	if th.Accent == nil || th.Accent.R != 0x9c {
		t.Errorf("Accent = %+v", th.Accent)
	}
	if th.CodeBG != nil {
		t.Errorf("unsupported color format must be rejected: %+v", th.CodeBG)
	}
	if th.Radius == nil || *th.Radius != 6 {
		t.Errorf("Radius = %+v", th.Radius)
	}
	if th.UIFont != "Noto Sans SC" || th.MonoFont != "JetBrains Mono" {
		t.Errorf("fonts = %q %q", th.UIFont, th.MonoFont)
	}
	if th.BodyScale == nil || *th.BodyScale != 1.0 {
		t.Errorf("BodyScale = %+v", th.BodyScale)
	}
	// The unknown variable is ignored; the rejected color lands in warnings.
	if len(th.Warnings) == 0 {
		t.Error("expected a warning for the rejected code-bg value")
	}
}

func TestParseDuplicateKeyLastWins(t *testing.T) {
	th := Parse(`--bg: #111111; --bg: #222222;`)
	if th.BG == nil || th.BG.R != 0x22 {
		t.Fatalf("duplicate --bg = %+v, want last value", th.BG)
	}
}

func TestParseInvalidValuesKeepPreviousAndWarn(t *testing.T) {
	th := Parse(`--text: not-a-color; --radius: -3; --body-scale: 7;`)
	if th.Text != nil {
		t.Errorf("invalid color must be ignored: %+v", th.Text)
	}
	if th.Radius != nil {
		t.Errorf("negative radius must be ignored: %+v", th.Radius)
	}
	if th.BodyScale != nil {
		t.Errorf("out-of-range scale must be ignored: %+v", th.BodyScale)
	}
	if len(th.Warnings) != 3 {
		t.Errorf("warnings = %d, want 3: %v", len(th.Warnings), th.Warnings)
	}
}

func TestParseNamedColors(t *testing.T) {
	for name, want := range map[string]Color{
		"black": {0, 0, 0, 255}, "white": {255, 255, 255, 255},
		"red": {255, 0, 0, 255}, "teal": {0, 128, 128, 255},
	} {
		c, ok := ParseColor(name)
		if !ok || c != want {
			t.Errorf("ParseColor(%q) = %+v %v", name, c, ok)
		}
	}
	if _, ok := ParseColor("chartreuse-wrong"); ok {
		t.Error("unknown named color must fail")
	}
}

func TestParseShortHexAndPercentChannels(t *testing.T) {
	c, ok := ParseColor("#abc")
	if !ok || c.R != 0xaa || c.G != 0xbb || c.B != 0xcc {
		t.Errorf("#abc = %+v %v", c, ok)
	}
	c, ok = ParseColor("rgb(50%, 0%, 100%)")
	if !ok || c.R != 128 || c.G != 0 || c.B != 255 {
		t.Errorf("percent rgb = %+v %v", c, ok)
	}
}

func TestLoadListAndPathTraversal(t *testing.T) {
	dir := t.TempDir()
	if names, err := List(dir); err != nil || len(names) != 0 {
		t.Fatalf("empty dir List = %v %v", names, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "warm.css"), []byte("--bg: #123456;"), 0o644); err != nil {
		t.Fatal(err)
	}
	names, err := List(dir)
	if err != nil || len(names) != 1 || names[0] != "warm" {
		t.Fatalf("List = %v %v", names, err)
	}
	th, err := Load(dir, "warm")
	if err != nil || th.BG == nil {
		t.Fatalf("Load = %v %v", th, err)
	}
	if _, err := Load(dir, "missing"); err == nil {
		t.Fatal("missing theme must return an error")
	}
	for _, bad := range []string{"../evil", "a/b", "..", "/abs/path"} {
		if _, err := Path(dir, bad); err == nil {
			t.Errorf("Path(%q) must reject traversal", bad)
		}
	}
}

func TestMissingVarsStayNil(t *testing.T) {
	th := Parse(`--accent: #123456;`)
	if th.BG != nil || th.Paper != nil || th.Text != nil || th.Muted != nil ||
		th.CodeBG != nil || th.Radius != nil || th.BodyScale != nil ||
		th.UIFont != "" || th.MonoFont != "" {
		t.Errorf("undeclared vars must stay empty: %+v", th)
	}
}
