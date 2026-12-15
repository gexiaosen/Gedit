package main

import (
	"testing"
)

func TestCommentAddRangeAnchorRoundtrip(t *testing.T) {
	root := t.TempDir()
	rel := "笔记.md"
	writeDoc(t, root, rel, "aaa bbb\nccc ddd\n")

	code, out, err := runCLI(t, root, "--json", "comment", "add", rel,
		"--body", "范围评论",
		"--start-block", "0", "--start-offset", "2",
		"--end-block", "1", "--end-offset", "3")
	if code != 0 {
		t.Fatalf("comment add range: code %d, out %s, err %s", code, out, err)
	}
	m := decodeJSON(t, out)
	th := m["thread"].(map[string]any)
	anchor, _ := th["anchor"].(map[string]any)
	if anchor == nil {
		t.Fatalf("anchor missing: %+v", th)
	}
	checks := map[string]float64{
		"startBlock": 0, "endBlock": 1, "startOffset": 2, "endOffset": 3,
	}
	for key, want := range checks {
		if got, _ := anchor[key].(float64); got != want {
			t.Errorf("anchor.%s = %v, want %v", key, got, want)
		}
	}
	if th["quote"] != "a bbbccc" {
		t.Fatalf("quote = %q, want a bbbccc", th["quote"])
	}

	// Round-trip through the stored sidecar: the anchor survives the save.
	code, listOut := jsonPayload(t, root, "comment", "list", rel, "--state", "all")
	if code != 0 {
		t.Fatalf("comment list: %s", listOut)
	}
	threads, _ := listOut["threads"].([]any)
	if len(threads) != 1 {
		t.Fatalf("threads = %+v", threads)
	}
	restored, _ := threads[0].(map[string]any)["anchor"].(map[string]any)
	if restored["endBlock"].(float64) != 1 || restored["endOffset"].(float64) != 3 {
		t.Fatalf("restored anchor = %+v", restored)
	}
}

func TestCommentAddRangeRejectsInvalidOffsetAndPairing(t *testing.T) {
	root := t.TempDir()
	rel := "笔记.md"
	writeDoc(t, root, rel, "aaa bbb\nccc ddd\n")

	// Offset past the block's rune length is a business failure (exit 1).
	code, _, stderr := runCLI(t, root, "comment", "add", rel, "--body", "x",
		"--start-block", "0", "--start-offset", "2",
		"--end-block", "1", "--end-offset", "99")
	if code != exitBusiness {
		t.Fatalf("越界偏移应退出 1, got %d (%s)", code, stderr)
	}

	// Half-specified range flags are a usage failure (exit 2).
	code, _, stderr = runCLI(t, root, "comment", "add", rel, "--body", "x", "--start-block", "0")
	if code != exitUsage {
		t.Fatalf("参数不全应退出 2, got %d (%s)", code, stderr)
	}

	// A block index past the document is a business failure (exit 1).
	code, _, _ = runCLI(t, root, "comment", "add", rel, "--body", "x",
		"--start-block", "9", "--start-offset", "0", "--end-block", "9", "--end-offset", "0")
	if code != exitBusiness {
		t.Fatalf("越界块索引应退出 1, got %d", code)
	}
}
