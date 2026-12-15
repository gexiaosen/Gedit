package i18n

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func placeholderTokens(s string) []string {
	var toks []string
	for _, m := range placeholderRe.FindAllStringSubmatch(s, -1) {
		toks = append(toks, m[1])
	}
	sort.Strings(toks)
	return toks
}

// TestLocaleKeyAndPlaceholderParity keeps the four locale tables on the same
// key set with the same {{.Placeholder}} tokens; a dropped key or a renamed
// placeholder fails here instead of degrading at runtime.
func TestLocaleKeyAndPlaceholderParity(t *testing.T) {
	var base map[string]string
	for _, loc := range Supported {
		data, err := localeFS.ReadFile("locales/" + loc.Code + ".json")
		if err != nil {
			t.Fatalf("read %s: %v", loc.Code, err)
		}
		var m map[string]string
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatalf("parse %s: %v", loc.Code, err)
		}
		if base == nil {
			base = m
			continue
		}
		if len(m) != len(base) {
			t.Errorf("%s has %d keys, base %d", loc.Code, len(m), len(base))
		}
		for k := range base {
			if strings.Contains(k, "#") {
				continue // plural variants are locale-specific
			}
			if _, ok := m[k]; !ok {
				t.Errorf("%s missing key %q", loc.Code, k)
			}
		}
		for k, baseVal := range base {
			if strings.Contains(k, "#") {
				continue
			}
			cur, ok := m[k]
			if !ok {
				continue
			}
			if want, got := placeholderTokens(baseVal), placeholderTokens(cur); !reflect.DeepEqual(want, got) {
				t.Errorf("%s key %q placeholders = %v, want %v", loc.Code, k, got, want)
			}
		}
	}
}
