package spell

import "testing"

func TestFrontMatterLang(t *testing.T) {
	cases := map[string]string{
		"---\nspellLang: zh\n---\n":    "zh",
		"---\nlang: \"en\"\n---\n":     "en",
		"---\nLang: 'ZH'\n---\n":       "zh",
		"---\ntitle: Note\nlang: fr\n": "",
		"# spellLang: en\n":            "",
		"":                             "",
		"spellLang: zz":                "",
	}
	for front, want := range cases {
		if got := FrontMatterLang(front); got != want {
			t.Errorf("FrontMatterLang(%q) = %q, want %q", front, got, want)
		}
	}
}

func TestResolveLang(t *testing.T) {
	if got := ResolveLang("en", "spellLang: zh"); got != "zh" {
		t.Errorf("front matter should override: %q", got)
	}
	if got := ResolveLang("zh", ""); got != "zh" {
		t.Errorf("missing override should keep pref: %q", got)
	}
	if got := ResolveLang("en", "lang: fr"); got != "en" {
		t.Errorf("unsupported override should fall back to pref: %q", got)
	}
}

func TestCheckerRespectsResolvedLanguage(t *testing.T) {
	en := New("en")
	if issues := en.Check("the qick fox"); len(issues) != 1 {
		t.Errorf("en check = %d issues, want 1", len(issues))
	}
	zh := New("zh")
	if issues := zh.Check("中文笔记 一个 测试"); len(issues) != 0 {
		t.Errorf("zh check should accept Han runs, got %v", issues)
	}
	// Switching language must rebuild the accepted-word set without panicking.
	zh.SetLanguage("en")
	if issues := zh.Check("the qick fox"); len(issues) != 1 {
		t.Errorf("after SetLanguage en = %d issues", len(issues))
	}
}
