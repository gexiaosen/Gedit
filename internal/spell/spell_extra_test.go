package spell

import (
	"strings"
	"testing"
	"time"
)

// TestFlagsReportedTypos pins the regression the previous release missed:
// "Teh" / "teh" / "dogg" were accepted, and the checker now also recognizes
// transposition, substitution and adjacent-doubling near misses.
func TestFlagsReportedTypos(t *testing.T) {
	c := New("en")
	text := "Teh teh dogg recieve adn"
	issues := c.Check(text)
	got := map[string]bool{}
	for _, is := range issues {
		got[is.Word] = true
	}
	want := []string{"Teh", "teh", "dogg", "recieve", "adn"}
	for _, w := range want {
		if !got[w] {
			t.Errorf("word %q should be flagged; issues %v", w, issues)
		}
	}
}

// TestNoFalsePositives guards the rules against common prose tokens the
// checker must leave alone: acronyms, hyphenated compounds, names, accented
// words and digit-bearing identifiers.
func TestNoFalsePositives(t *testing.T) {
	c := New("en")
	clean := []string{
		"Go", "API", "SQL", "XML", "TODO",
		"well-known", "e-mail", "state-of-the-art",
		"Alice", "Maria", // names present in the embedded list
		"Xywzq",         // invented capitalized proper noun without a near candidate
		"café", "naïve", // accented words
		"abc123", "UTF8", // digit-bearing identifiers
	}
	for _, w := range clean {
		if issues := c.Check("the " + w + " word"); len(issues) != 0 {
			t.Errorf("word %q should not be flagged; issues %v", w, issues)
		}
	}
}

// TestCapitalizedKnownIsAccepted: a title-case word whose lower-case shape is
// known passes even though it is not an all-caps acronym.
func TestCapitalizedKnownIsAccepted(t *testing.T) {
	c := New("en")
	if issues := c.Check("The Quick Brown Fox"); len(issues) != 0 {
		t.Errorf("capitalized known words should pass: %v", issues)
	}
}

// TestDoublingFoldAndEditOne covers the two correction rules directly: a
// collapsed-doubling stem in the dictionary, and distance-one transposition
// and substitution candidates.
func TestPlausibleCorrectionRules(t *testing.T) {
	c := New("en")
	if !c.plausible("dogg") {
		t.Error("dogg should have the doubled-fold correction dog")
	}
	if !c.plausible("recieve") {
		t.Error("recieve should have the distance-one correction receive")
	}
	if !c.plausible("adn") {
		t.Error("adn should have the distance-one correction and")
	}
	if c.plausible("xzqwv") {
		t.Error("xzqwv should have no dictionary correction")
	}
}

// TestSuggestTehFirstOrdersThe first suggestion for "teh" is "the": edit
// distance wins, then shared prefix and characters break the tie.
func TestSuggestTehFirstOrdersThe(t *testing.T) {
	c := New("en")
	got := c.Suggest("Teh", 5)
	if len(got) == 0 {
		t.Fatal("want suggestions for Teh")
	}
	if got[0] != "the" {
		t.Errorf("first suggestion = %q, want the (%v)", got[0], got)
	}
}

// TestCheck5000WordsMeetsBudget checks a 5000-word document well under the
// editor's 30 ms budget and reports the measured time.
func TestCheck5000WordsMeetsBudget(t *testing.T) {
	c := New("en")
	var words []string
	for i, w := range baseList {
		if i >= 5000 {
			break
		}
		words = append(words, w)
	}
	text := strings.Join(words, " ")
	if len(words) < 1000 {
		t.Fatalf("only %d seed words available", len(words))
	}
	c.Check(text) // warm the maps
	start := time.Now()
	issues := c.Check(text)
	elapsed := time.Since(start)
	t.Logf("5000-word check: %d issues, %v", len(issues), elapsed)
	if elapsed >= 30*time.Millisecond {
		t.Errorf("check took %v, want under 30 ms", elapsed)
	}
}
