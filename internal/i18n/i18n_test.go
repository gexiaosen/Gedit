package i18n

import (
	"strings"
	"testing"
	"time"
)

func envMap(values map[string]string) func(string) string {
	return func(k string) string { return values[k] }
}

func resetTables(t *testing.T) {
	t.Helper()
	tablesMu.Lock()
	defer tablesMu.Unlock()
	tables["zh-Hans"] = map[string]string{"hello": "你好", "greet": "{{.Name}} 你好"}
	tables["en"] = map[string]string{"hello": "Hello"}
	tables["ja"] = map[string]string{}
	tables["ar"] = map[string]string{}
	missing = map[string]map[string]bool{}
}

func TestResolvePriority(t *testing.T) {
	cases := []struct {
		flag, pref string
		env        map[string]string
		want       string
	}{
		{"en", "ja", map[string]string{"LANG": "ar"}, "en"},
		{"", "ja", map[string]string{"LANG": "ar"}, "ja"},
		{"", "", map[string]string{"LC_ALL": "ar_SA.UTF-8"}, "ar"},
		{"", "", map[string]string{"LANG": "en_US.UTF-8"}, "en"},
		{"", "", map[string]string{"LANG": "C"}, "zh-Hans"},
		{"", "", map[string]string{"LANG": "de_DE"}, "zh-Hans"},
		{"", "", nil, "zh-Hans"},
		{"zh-Hant", "", nil, "zh-Hans"},
	}
	for _, c := range cases {
		got := Resolve(c.flag, c.pref, envMap(c.env))
		if got != c.want {
			t.Errorf("Resolve(%q,%q,%v) = %q, want %q", c.flag, c.pref, c.env, got, c.want)
		}
	}
}

func TestNormalizeAliases(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "zh": "zh-Hans", "zh_CN": "zh-Hans", "zh-hans": "zh-Hans",
		"en": "en", "en-US": "en", "ja_JP": "ja", "ar": "ar", "de": "",
	} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFallbackAndNoKeyLeak(t *testing.T) {
	t.Setenv("GEDIT_I18N_STRICT", "1")
	resetTables(t)
	SetActive("en")
	if got := T("hello"); got != "Hello" {
		t.Errorf("en hello = %q", got)
	}
	// Missing in en: fall back to zh-Hans, never emit the key.
	if got := T("greet", map[string]any{"Name": "Eason"}); got != "Eason 你好" {
		t.Errorf("fallback + placeholder = %q", got)
	}
	// Unknown key renders empty, not the dotted key.
	if got := T("does.not.exist"); got != "" {
		t.Errorf("unknown key = %q, want empty", got)
	}
	if missing["en"]["greet"] != true {
		t.Errorf("missing en/greet not recorded: %v", missing)
	}
}

func TestPlaceholderSubstitution(t *testing.T) {
	resetTables(t)
	tables["zh-Hans"]["counted"] = "{{.Count}} 项 · {{.Size}}"
	SetActive("zh-Hans")
	got := T("counted", map[string]any{"Count": 1234, "Size": "12 KB"})
	want := "1,234 项 · 12 KB"
	if got != want {
		t.Errorf("placeholder = %q, want %q", got, want)
	}
}

func TestPluralSelection(t *testing.T) {
	resetTables(t)
	tables["en"]["items"] = "{{.Count}} items"
	tables["en"]["items#one"] = "{{.Count}} item"
	tables["ar"]["items#zero"] = "لا عناصر"
	tables["ar"]["items#one"] = "عنوان واحد"
	tables["ar"]["items#two"] = "عنوانان"
	tables["ar"]["items#few"] = "{{.Count}} عناصر"
	tables["ar"]["items#many"] = "{{.Count}} عنصرًا"
	tables["ar"]["items"] = "{{.Count}} عنصر"
	tables["ja"]["items"] = "{{.Count}} 件"
	tables["zh-Hans"]["items"] = "{{.Count}} 项"

	cases := []struct {
		locale string
		n      int64
		want   string
	}{
		{"en", 1, "1 item"}, {"en", 2, "2 items"}, {"en", 0, "0 items"},
		{"ar", 0, "لا عناصر"}, {"ar", 1, "عنوان واحد"}, {"ar", 2, "عنوانان"},
		{"ar", 3, "3 عناصر"}, {"ar", 11, "11 عنصرًا"}, {"ar", 100, "100 عنصر"},
		{"ja", 1, "1 件"}, {"ja", 2, "2 件"}, {"zh-Hans", 5, "5 项"},
	}
	for _, c := range cases {
		SetActive(c.locale)
		got := N("items", c.n, map[string]any{"Count": c.n})
		if got != c.want {
			t.Errorf("N(%q,%d) = %q, want %q", c.locale, c.n, got, c.want)
		}
	}
}

func TestDirection(t *testing.T) {
	if !IsRTL("ar") || !IsRTL("ar-SA") {
		t.Error("Arabic must be RTL")
	}
	if IsRTL("en") || IsRTL("zh-Hans") || IsRTL("ja") || IsRTL("") {
		t.Error("only Arabic is RTL")
	}
	if Dir("ar") != "rtl" || Dir("en") != "ltr" {
		t.Error("Dir mapping wrong")
	}
}

func TestFormatting(t *testing.T) {
	when := time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)
	wantDate := map[string]string{
		"zh-Hans": "2026年12月15日", "en": "Dec 15, 2026",
		"ja": "2026年12月15日", "ar": "2026/12/15",
	}
	for loc, want := range wantDate {
		if got := FormatDate(when, loc); got != want {
			t.Errorf("FormatDate(%s) = %q, want %q", loc, got, want)
		}
	}
	// Default digits stay Western even in Arabic; Eastern-Arabic digits are opt-in.
	if got := FormatNumber(1234567, "ar"); got != "1,234,567" {
		t.Errorf("ar default digits = %q", got)
	}
	if got := ToArabicIndicDigits("1234567"); got != "١٢٣٤٥٦٧" {
		t.Errorf("Eastern-Arabic digits = %q", got)
	}
}

// Placeholder names in a translated string must match the zh-Hans source,
// otherwise a localized UI silently blanks a substituted value.
func TestPlaceholderNamesMatch(t *testing.T) {
	zh := tables[DefaultLocale]
	ph := func(s string) map[string]bool {
		out := map[string]bool{}
		for i := 0; i < len(s); i++ {
			if i+3 < len(s) && s[i:i+3] == "{{." {
				j := i + 3
				for j < len(s) && s[j] != '}' {
					j++
				}
				out[s[i+3:j]] = true
				i = j
			}
		}
		return out
	}
	for _, loc := range []string{"en", "ja", "ar"} {
		for key, text := range tables[loc] {
			if strings.Contains(key, "#") {
				continue
			}
			base, ok := zh[key]
			if !ok {
				t.Errorf("%s/%s: key missing from zh-Hans", loc, key)
				continue
			}
			zhPh, locPh := ph(base), ph(text)
			for name := range locPh {
				if !zhPh[name] {
					t.Errorf("%s/%s: placeholder {{.%s}} not in zh source %q", loc, key, name, base)
				}
			}
		}
	}
}
