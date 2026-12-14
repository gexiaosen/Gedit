package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

const tableDoc = "# 标题\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n| 3 | 4 |\n\n尾段\n"

// tableCaretDoc puts the caret in the first body row's first cell.
func tableCaretDoc(t *testing.T) (richtext.Text, int) {
	t.Helper()
	text := richtext.ParseMarkdown(tableDoc)
	at := runeIndexOf(text.String(), "1")
	if at < 0 {
		t.Fatalf("caret cell not found in %q", text.String())
	}
	return text, at
}

func TestTableAtFindsTable(t *testing.T) {
	text, at := tableCaretDoc(t)
	info, ok := tableAt(text, at)
	if !ok {
		t.Fatal("table not found")
	}
	if info.rows != 3 || info.cols != 2 {
		t.Fatalf("rows=%d cols=%d", info.rows, info.cols)
	}
	if info.row != 1 || info.col != 0 {
		t.Fatalf("caret row=%d col=%d", info.row, info.col)
	}
	// A paragraph outside the table has none.
	if _, ok := tableAt(text, len(text.String())-1); ok {
		t.Fatal("table found outside it")
	}
}

func TestTableInsertRowBelow(t *testing.T) {
	text, at := tableCaretDoc(t)
	next, caret, ok := editTable(text, at, tableRowBelow)
	if !ok {
		t.Fatal("edit failed")
	}
	out := next.Markdown()
	if !strings.Contains(out, "| 1 | 2 |\n|  |  |\n| 3 | 4 |") {
		t.Fatalf("new row missing:\n%s", out)
	}
	info, ok := tableAt(next, caret)
	if !ok || info.rows != 4 || info.row != 2 {
		t.Fatalf("caret after insert: %+v ok=%v", info, ok)
	}
}

func TestTableDeleteRow(t *testing.T) {
	text, at := tableCaretDoc(t)
	next, _, ok := editTable(text, at, tableRowDelete)
	if !ok {
		t.Fatal("edit failed")
	}
	out := next.Markdown()
	if strings.Contains(out, "| 1 | 2 |") {
		t.Fatalf("row not deleted:\n%s", out)
	}
	if !strings.Contains(out, "| A | B |") || !strings.Contains(out, "| 3 | 4 |") {
		t.Fatalf("other rows lost:\n%s", out)
	}
}

func TestTableInsertAndDeleteColumn(t *testing.T) {
	text, at := tableCaretDoc(t)
	next, _, ok := editTable(text, at, tableColumnRight)
	if !ok {
		t.Fatal("insert column failed")
	}
	out := next.Markdown()
	if !strings.Contains(out, "| A |  | B |") {
		t.Fatalf("header column missing:\n%s", out)
	}
	if !strings.Contains(out, "| --- | --- | --- |") {
		t.Fatalf("delimiter not widened:\n%s", out)
	}
	if !strings.Contains(out, "| 1 |  | 2 |") {
		t.Fatalf("body column missing:\n%s", out)
	}
	info, ok := tableAt(next, runeIndexOf(next.String(), "A"))
	if !ok || info.cols != 3 {
		t.Fatalf("cols after insert: %+v ok=%v", info, ok)
	}

	// The inserted empty column is between the two original cells.
	mid := runeIndexOf(next.String(), "B") - 1
	back, _, ok := editTable(next, mid, tableColumnDelete)
	if !ok {
		t.Fatal("delete column failed")
	}
	if got := back.Markdown(); got != richtext.ParseMarkdown(tableDoc).Markdown() {
		t.Fatalf("delete column did not restore the table:\n%s\nwant:\n%s", got, richtext.ParseMarkdown(tableDoc).Markdown())
	}
}

func TestTableDeleteLastColumnRemovesTable(t *testing.T) {
	text := richtext.ParseMarkdown("| A |\n| --- |\n| 1 |\n\n尾\n")
	at := runeIndexOf(text.String(), "1")
	next, _, ok := editTable(text, at, tableColumnDelete)
	if !ok {
		t.Fatal("delete failed")
	}
	out := next.Markdown()
	if strings.Contains(out, "|") {
		t.Fatalf("table left behind:\n%s", out)
	}
	if !strings.Contains(out, "尾") {
		t.Fatalf("following paragraph lost:\n%s", out)
	}
}

func TestTableOpsRejectPlainText(t *testing.T) {
	text := richtext.ParseMarkdown("只是正文\n")
	if _, _, ok := editTable(text, 1, tableRowBelow); ok {
		t.Fatal("edit succeeded outside a table")
	}
}

// runeIndexOf returns where sub starts in s, in runes.
func runeIndexOf(s, sub string) int {
	i := strings.Index(s, sub)
	if i < 0 {
		return -1
	}
	return len([]rune(s[:i]))
}
