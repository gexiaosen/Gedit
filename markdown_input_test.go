package main

import "testing"

func TestApplyWrapSelection(t *testing.T) {
	// Empty selection inserts the pair around the caret.
	out, a, b, applied := ApplyWrap("abc", 1, 1, "**")
	if !applied || out != "a**bc" || a != 3 || b != 3 {
		t.Errorf("empty: out=%q sel=%d,%d applied=%v", out, a, b, applied)
	}

	// A plain selection wraps with the marker pair, inner text selected.
	out, a, b, _ = ApplyWrap("foo", 0, 3, "**")
	if out != "**foo**" || a != 2 || b != 5 {
		t.Errorf("wrap: out=%q sel=%d,%d", out, a, b)
	}

	// An already wrapped selection strips the outer pair.
	out, a, b, _ = ApplyWrap("**foo**", 0, 7, "**")
	if out != "foo" || a != 0 || b != 3 {
		t.Errorf("unwrap: out=%q sel=%d,%d", out, a, b)
	}

	// Selection leading/trailing whitespace stays outside the pair.
	out, _, _, _ = ApplyWrap("  foo  ", 0, 7, "*")
	if out != "  *foo*  " {
		t.Errorf("whitespace outside pair: %q", out)
	}

	// An inner existing marker survives an outer wrap (nesting).
	out, _, _, _ = ApplyWrap("`foo`", 0, 5, "**")
	if out != "**`foo`**" {
		t.Errorf("nesting preserved: %q", out)
	}
}

func TestInsertFenceLanguage(t *testing.T) {
	buf := "```\n\n```"
	out, ok := InsertFenceLanguage(buf, 4, "go")
	if !ok || out != "```go\n\n```" {
		t.Errorf("language written to fence line: %q ok=%v", out, ok)
	}

	if _, ok := InsertFenceLanguage(buf, 4, "py thon"); ok {
		t.Error("space-bearing language must be rejected")
	}
	if _, ok := InsertFenceLanguage(buf, 4, ""); ok {
		t.Error("empty language must be rejected")
	}
	if _, ok := InsertFenceLanguage("no fence here", 0, "go"); ok {
		t.Error("missing fence must report false")
	}
}
