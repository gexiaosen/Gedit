package spell

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEmbeddedDictionaryLoads(t *testing.T) {
	if n := len(loadBase()); n < 1000 {
		t.Fatalf("embedded dictionary has %d words, want at least 1000", n)
	}
}

func knownWord(t *testing.T, w string) {
	t.Helper()
	if !New("en").known(w) {
		t.Errorf("known word %q should be accepted", w)
	}
}

func TestCommonWordsAndInflections(t *testing.T) {
	for _, w := range []string{"the", "quick", "brown", "fox", "running", "boxes",
		"quickly", "stopped", "working", "played", "highest", "faster"} {
		knownWord(t, w)
	}
}

func TestFlagsMisspelling(t *testing.T) {
	c := New("en")
	issues := c.Check("The qick brown fox")
	if len(issues) != 1 || issues[0].Word != "qick" {
		t.Fatalf("issues = %+v, want one qick", issues)
	}
	if issues[0].Start != 4 || issues[0].End != 8 {
		t.Errorf("offsets = %d..%d, want 4..8", issues[0].Start, issues[0].End)
	}
}

func TestSkipsCodeURLLinksMentionsAcronymsAndCamel(t *testing.T) {
	c := New("en")
	text := []string{
		"```\nboguswordx\nboguswordy\n```",
		"inline `boguswordz` here",
		"see https://example.com/boguspath?x=1 for docs",
		"visit [[BogusWikiLink]] today",
		"@bogusmention wrote it",
		"HTTP TODO XML API are skipped",
		"a bogusWord and BogusName identifier",
	}
	for _, line := range text {
		if issues := c.Check(line); len(issues) != 0 {
			t.Errorf("line %q flagged %+v, want none", line, issues)
		}
	}
}

func TestUserDictionaryAddsAndPersists(t *testing.T) {
	c := New("en")
	const invented = "qwzx"
	if issues := c.Check("the " + invented + " fox"); len(issues) != 1 {
		t.Fatalf("expected %s flagged before adding, issues %+v", invented, issues)
	}
	c.AddUser("Qwzx")
	if issues := c.Check("the " + invented + " fox"); len(issues) != 0 {
		t.Errorf("%s should be accepted after AddUser, issues %+v", invented, issues)
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "dictionary.txt")
	if err := SaveUserDictionary(path, c.UserWords()); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadUserDictionary(path)
	if err != nil {
		t.Fatal(err)
	}
	var next Checker
	next.SetUserWords(loaded)
	if !next.known(invented) {
		t.Error("user dictionary should reload accepted words")
	}
	// A missing file is an empty dictionary, not an error.
	if _, err := LoadUserDictionary(filepath.Join(dir, "missing.txt")); err != nil {
		t.Errorf("missing dictionary: %v", err)
	}
}

func TestIgnoreLastsForSessionOnly(t *testing.T) {
	c := New("en")
	c.Ignore("qick")
	if issues := c.Check("the qick fox"); len(issues) != 0 {
		t.Errorf("ignored word should not be flagged: %+v", issues)
	}
	// A fresh checker does not remember the ignore.
	if issues := New("en").Check("the qick fox"); len(issues) != 1 {
		t.Errorf("fresh checker should flag the ignored word again: %+v", issues)
	}
}

func TestSuggestionsNearestFirstWithinTwoEdits(t *testing.T) {
	c := New("en")
	sug := c.Suggest("qick", 5)
	if len(sug) == 0 {
		t.Fatal("want suggestions for qick")
	}
	if sug[0] != "quick" {
		t.Errorf("first suggestion = %q, want quick", sug[0])
	}
	for _, w := range sug[1:] {
		if w == "quick" {
			continue
		}
		if d := levenshtein("qick", w, 2); d < 0 || d > 2 {
			t.Errorf("suggestion %q is more than two edits away", w)
		}
	}
	// Nothing is suggested for a word too far from every dictionary entry.
	if sug := c.Suggest("zzzzzzzzzz", 5); len(sug) != 0 {
		t.Errorf("far word should have no suggestions: %v", sug)
	}
}

func TestSuggestionOrdering(t *testing.T) {
	c := New("en")
	got := c.Suggest("teh", 15)
	if len(got) == 0 {
		t.Fatal("want suggestions for teh")
	}
	found := false
	for _, w := range got {
		if w == "the" {
			found = true
		}
	}
	if !found {
		t.Errorf("teh suggestions %v should contain the", got)
	}
	// Candidates stay sorted by non-decreasing edit distance.
	prev := -1
	for _, w := range got {
		d := levenshtein("teh", w, 2)
		if prev >= 0 && d < prev {
			t.Errorf("suggestions out of order: %v", got)
		}
		prev = d
	}
}

func TestChineseLanguageSkipsEverything(t *testing.T) {
	c := New("zh")
	if issues := c.Check("the qick brown fox 中文笔记"); len(issues) != 0 {
		t.Errorf("zh checker should skip all words: %+v", issues)
	}
}

func TestMissingUserDictionaryIsEmpty(t *testing.T) {
	words, err := LoadUserDictionary(os.DevNull)
	if err != nil || len(words) != 0 {
		t.Errorf("devnull load = %v, %v", words, err)
	}
}
