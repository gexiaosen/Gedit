package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/prefs"
)

// TestPrefsZ09KeysRoundTrip registers the 0.3.0 preferences the CLI registry
// missed: set persists, get reads it back, and the JSON dump exports it.
func TestPrefsZ09KeysRoundTrip(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		key, set, want string
	}{
		{"spellLangFrontMatter", "true", "true"},
		{"cjkSpacing", "true", "true"},
		{"autoCalculate", "false", "false"},
		{"paragraphGap", "0.8", "0.8"},
		{"headingScale", "1.1", "1.1"},
		{"emojiStyle", "text", "text"},
	}
	for _, c := range cases {
		if code, out, err := runCLI(t, root, "prefs", "set", c.key, c.set); code != 0 {
			t.Fatalf("set %s=%s: exit %d\n%s\n%s", c.key, c.set, code, out, err)
		}
		code, out, err := runCLI(t, root, "prefs", "get", c.key)
		if code != 0 {
			t.Fatalf("get %s: exit %d\n%s\n%s", c.key, code, out, err)
		}
		if !strings.Contains(out, c.want) {
			t.Errorf("get %s = %q, want %q", c.key, out, c.want)
		}
	}

	// The full JSON dump must expose every registered key.
	code, out, err := runCLI(t, root, "prefs", "--json")
	if code != 0 {
		t.Fatalf("prefs --json: exit %d\n%s\n%s", code, out, err)
	}
	var dump map[string]any
	if err := json.Unmarshal([]byte(out), &dump); err != nil {
		t.Fatalf("prefs --json is not JSON: %v\n%s", err, out)
	}
	for _, c := range cases {
		if _, ok := dump[c.key]; !ok {
			t.Errorf("dump missing %q", c.key)
		}
	}

	// An unknown key still fails instead of silently being stored.
	if code, _, err := runCLI(t, root, "prefs", "get", "no-such-pref"); code == 0 || !strings.Contains(err, "未知偏好键") {
		t.Fatalf("unknown key should fail with 未知偏好键: exit %d, err %s", code, err)
	}
}

// TestPrefsRegistryParity checks every Settings json tag against the CLI
// registry, so a newly added preference fails this test until it is registered.
func TestPrefsRegistryParity(t *testing.T) {
	st := reflect.TypeOf(prefs.Settings{})
	for i := 0; i < st.NumField(); i++ {
		tag := st.Field(i).Tag.Get("json")
		if tag == "" || tag == "-" {
			continue
		}
		if idx := strings.Index(tag, ","); idx >= 0 {
			tag = tag[:idx]
		}
		if _, ok := prefRegistry[tag]; !ok {
			t.Errorf("偏好键 %q 未注册进 cmd/gedit/prefs.go", tag)
		}
	}
	for key := range prefRegistry {
		found := false
		for i := 0; i < st.NumField(); i++ {
			tag := strings.Split(st.Field(i).Tag.Get("json"), ",")[0]
			if tag == key {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("注册表键 %q 在 Settings 里没有对应字段", key)
		}
	}
}
