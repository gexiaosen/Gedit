package richmeta

import (
	"strings"
	"testing"
)

// TestCodeShowCodeRawRoundTrip keeps the B03 show-code and raw switches in the
// richmeta payload through an encode/decode round trip, and keeps an unset
// show-code pointer absent from the JSON.
func TestCodeShowCodeRawRoundTrip(t *testing.T) {
	hidden := false
	in := Code{
		Caption:  "启动脚本",
		Label:    "startup",
		Wrap:     true,
		ShowCode: &hidden,
		Raw:      true,
	}
	line, err := Encode(KindCode, in)
	if err != nil {
		t.Fatal(err)
	}
	var out Code
	if _, ok, err := Decode(line, &out); err != nil || !ok {
		t.Fatalf("decode: %v", err)
	}
	if out.ShowCode == nil || *out.ShowCode || !out.Raw || out.Label != "startup" {
		t.Fatalf("round trip = %+v", out)
	}

	// Unset show-code stays out of the JSON; raw=false also stays omitted.
	plain, _ := Encode(KindCode, Code{Wrap: true})
	if strings.Contains(plain, "showCode") || strings.Contains(plain, "raw") {
		t.Fatalf("unset switches must be omitted: %s", plain)
	}

	// CodeEmpty treats an explicit hidden show-code as worth saving.
	if CodeEmpty(in) {
		t.Fatal("explicit showCode=false and raw=true must not be empty")
	}
	if !CodeEmpty(Code{}) {
		t.Fatal("empty code meta must be empty")
	}
}

// TestLabelAnchorSlug sanitizes a reference name into a safe HTML id segment
// and strips unsafe characters and edge dashes.
func TestLabelAnchorSlug(t *testing.T) {
	cases := map[string]string{
		"startup":     "startup",
		"Start Up 1":  "Start-Up-1",
		"a <b>&c":     "a-b-c",
		"--weird--":   "weird",
		"___safe_123": "___safe_123",
		"":            "",
		"   ":         "",
	}
	for in, want := range cases {
		if got := LabelAnchor(in); got != want {
			t.Errorf("LabelAnchor(%q) = %q, want %q", in, got, want)
		}
	}
}
