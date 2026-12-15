package docxml

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAllBlocksByteRoundTrip parses the all-blocks fixture, converts it to the
// structured editor's model and writes it back, and requires the result to be
// byte for byte equal to the fixture. Blocks the editor cannot model (hr,
// callout, table, img and the unknown aside) are kept as source XML: they
// are rejected from the structured path and copied back unchanged, in place.
func TestAllBlocksByteRoundTrip(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("testdata", "all-blocks.xml"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(src)

	// The source editing path keeps the page untouched: ToRichText refuses a
	// page with blocks it cannot round trip, instead of modelling them.
	if _, err := ToRichText(page); err == nil {
		t.Error("expected ToRichText to reject the blocks kept as source")
	}

	rich, err := ToRichPage(page)
	if err != nil {
		t.Fatal(err)
	}
	out, err := FromRichTextRaw(rich.Text, rich.TitleXML, rich.PropertiesXML, rich.PreLangs, rich.PreMetas, rich.Raw, rich.Extras)
	if err != nil {
		t.Fatal(err)
	}
	if out != page {
		t.Fatalf("round trip mismatch:\n--- source ---\n%s\n--- output ---\n%s", page, out)
	}

	// A second pass must stay stable: write back, read back, write back again.
	rich2, err := ToRichPage(out)
	if err != nil {
		t.Fatal(err)
	}
	out2, err := FromRichTextRaw(rich2.Text, rich2.TitleXML, rich2.PropertiesXML, rich2.PreLangs, rich2.PreMetas, rich2.Raw, rich2.Extras)
	if err != nil {
		t.Fatal(err)
	}
	if out2 != out {
		t.Fatalf("second pass mismatch:\n--- pass 1 ---\n%s\n--- pass 2 ---\n%s", out, out2)
	}
}

// TestFuzzRandomBlocksIdempotent builds 200 random pages from a fixed seed,
// each a mix of supported blocks and source-only blocks, and requires that
// write-back → read-back → write-back is stable (idempotent) for whatever
// the model accepts. Unsupported content is recorded as source, never forced
// into the rich text.
func TestFuzzRandomBlocksIdempotent(t *testing.T) {
	rnd := rand.New(rand.NewSource(20261214))
	langs := []string{"go", "rust", "ts", ""}
	words := []string{"项目", "note", "quiet", "文档", "block", "text", "代码", "列表"}

	for round := 0; round < 200; round++ {
		var b strings.Builder
		for k := 0; k < 1+rnd.Intn(8); k++ {
			switch rnd.Intn(12) {
			case 0:
				b.WriteString(fuzzHeading(rnd))
			case 1:
				b.WriteString(fuzzParagraph(rnd, words))
			case 2:
				b.WriteString(fuzzList(rnd, "ul", words))
			case 3:
				b.WriteString(fuzzList(rnd, "ol", words))
			case 4:
				b.WriteString(fuzzCheckbox(rnd, words, 0))
			case 5:
				b.WriteString(fuzzQuote(rnd, words))
			case 6:
				b.WriteString(fuzzPre(rnd, langs))
			case 7:
				b.WriteString(fuzzRaw(rnd, words))
			case 8:
				b.WriteString(fuzzCallout(rnd, words))
			case 9:
				b.WriteString(fuzzImage(rnd))
			case 10:
				b.WriteString(fuzzSource(rnd))
			case 11:
				b.WriteString(fuzzColorSpan(rnd, words))
			}
		}
		src := b.String()

		rich, err := ToRichPage(src)
		if err != nil {
			t.Fatalf("round %d: ToRichPage(%q): %v", round, src, err)
		}
		out1, err := FromRichTextRaw(rich.Text, rich.TitleXML, rich.PropertiesXML, rich.PreLangs, rich.PreMetas, rich.Raw, rich.Extras)
		if err != nil {
			t.Fatalf("round %d: write back: %v\n%s", round, err, src)
		}
		rich2, err := ToRichPage(out1)
		if err != nil {
			t.Fatalf("round %d: second read back: %v\n%s", round, err, out1)
		}
		out2, err := FromRichTextRaw(rich2.Text, rich2.TitleXML, rich2.PropertiesXML, rich2.PreLangs, rich2.PreMetas, rich2.Raw, rich2.Extras)
		if err != nil {
			t.Fatalf("round %d: second write back: %v\n%s", round, err, out1)
		}
		if out1 != out2 {
			t.Errorf("round %d: src=%q\n--- pass 1 ---\n%s\n--- pass 2 ---\n%s", round, src, out1, out2)
		}
	}
}

func fuzzHeading(rnd *rand.Rand) string {
	level := 1 + rnd.Intn(6)
	return fmt.Sprintf("<h%d>%s</h%d>", level, xmlEscape(pickWord(rnd)), level)
}

func fuzzParagraph(rnd *rand.Rand, words []string) string {
	var b strings.Builder
	b.WriteString("<p>")
	for i := 0; i < 1+rnd.Intn(4); i++ {
		if i > 0 && rnd.Intn(3) == 0 {
			b.WriteString("<br/>")
		}
		switch rnd.Intn(6) {
		case 0:
			b.WriteString(xmlEscape(pickFrom(rnd, words)))
		case 1:
			b.WriteString("<b>" + xmlEscape(pickFrom(rnd, words)) + "</b>")
		case 2:
			b.WriteString("<em>" + xmlEscape(pickFrom(rnd, words)) + "</em>")
		case 3:
			b.WriteString("<u>" + xmlEscape(pickFrom(rnd, words)) + "</u>")
		case 4:
			b.WriteString("<del>" + xmlEscape(pickFrom(rnd, words)) + "</del>")
		case 5:
			href := attrEscape("https://example.com/" + pickFrom(rnd, words))
			b.WriteString(`<a href="` + href + `">` + xmlEscape(pickFrom(rnd, words)) + `</a>`)
		}
	}
	b.WriteString("</p>")
	return b.String()
}

func fuzzList(rnd *rand.Rand, tag string, words []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "<%s>\n", tag)
	for i := 0; i < 1+rnd.Intn(3); i++ {
		b.WriteString("  <li>" + xmlEscape(pickFrom(rnd, words)))
		if rnd.Intn(3) == 0 {
			fmt.Fprintf(&b, "\n  <%s>\n    <li>%s</li>\n  </%s>\n  ", tag, xmlEscape(pickFrom(rnd, words)), tag)
		}
		b.WriteString("</li>\n")
	}
	fmt.Fprintf(&b, "</%s>", tag)
	return b.String()
}

func fuzzCheckbox(rnd *rand.Rand, words []string, depth int) string {
	done := "false"
	if rnd.Intn(2) == 0 {
		done = "true"
	}
	indent := strings.Repeat("  ", depth)
	var b strings.Builder
	fmt.Fprintf(&b, `%s<checkbox done="%s">%s`, indent, done, xmlEscape(pickFrom(rnd, words)))
	if depth == 0 && rnd.Intn(2) == 0 {
		b.WriteString("\n" + fuzzCheckbox(rnd, words, 1))
	}
	b.WriteString("</checkbox>\n")
	return b.String()
}

func fuzzQuote(rnd *rand.Rand, words []string) string {
	var b strings.Builder
	b.WriteString("<blockquote><p>")
	if rnd.Intn(2) == 0 {
		b.WriteString("<em>" + xmlEscape(pickFrom(rnd, words)) + "</em>")
	} else {
		b.WriteString(xmlEscape(pickFrom(rnd, words)))
	}
	b.WriteString("</p></blockquote>")
	return b.String()
}

func fuzzPre(rnd *rand.Rand, langs []string) string {
	lang := langs[rnd.Intn(len(langs))]
	var lines []string
	for i := 0; i < 1+rnd.Intn(3); i++ {
		lines = append(lines, pickFrom(rnd, langs)+" "+pickFrom(rnd, []string{"x := 1", "y := 2", "return"}))
	}
	code := xmlEscape(strings.Join(lines, "\n"))
	if lang != "" {
		return fmt.Sprintf(`<pre lang="%s"><code>%s</code></pre>`, attrEscape(lang), code)
	}
	return "<pre><code>" + code + "</code></pre>"
}

func fuzzRaw(rnd *rand.Rand, words []string) string {
	switch rnd.Intn(4) {
	case 0:
		return "<hr/>"
	case 1:
		return `<img path=".assets/a.png" height="200"/>`
	case 2:
		return "<aside>未建模块 " + xmlEscape(pickFrom(rnd, words)) + "</aside>"
	default:
		return `<callout scheme="todo" emoji="📌"><p>` + xmlEscape(pickFrom(rnd, words)) + "</p></callout>"
	}
}

func fuzzCallout(rnd *rand.Rand, words []string) string {
	emoji := pickFrom(rnd, []string{"💡", "⚠️", "❗", "ℹ️"})
	bg := pickFrom(rnd, []string{"light-orange", "light-red", "light-yellow", "light-blue"})
	var b strings.Builder
	fmt.Fprintf(&b, `<callout emoji="%s" background-color="%s" border-color="%s"><p>`, emoji, bg, strings.TrimPrefix(bg, "light-"))
	if rnd.Intn(2) == 0 {
		b.WriteString("<em>" + xmlEscape(pickFrom(rnd, words)) + "</em>")
	} else {
		b.WriteString(xmlEscape(pickFrom(rnd, words)))
	}
	b.WriteString("</p></callout>")
	return b.String()
}

func fuzzImage(rnd *rand.Rand) string {
	var attrs []string
	attrs = append(attrs, `path=".assets/a.png"`)
	if rnd.Intn(2) == 0 {
		attrs = append(attrs, `caption="图 `+pickFrom(rnd, []string{"一", "二"})+`"`)
	}
	if rnd.Intn(2) == 0 {
		attrs = append(attrs, `align="`+pickFrom(rnd, []string{"left", "center", "right"})+`"`)
	}
	if rnd.Intn(2) == 0 {
		attrs = append(attrs, `width="`+pickFrom(rnd, []string{"240", "50%", "320"})+`"`)
	}
	return "<img " + strings.Join(attrs, " ") + "/>"
}

func fuzzSource(rnd *rand.Rand) string {
	name := pickFrom(rnd, []string{"报告.pdf", "数据.xlsx", "说明.txt"})
	src := fmt.Sprintf(`<source path=".assets/%s" name="%s"/>`, name, name)
	if rnd.Intn(2) == 0 {
		src = "<figure>" + src + "</figure>"
	}
	return src
}

func fuzzColorSpan(rnd *rand.Rand, words []string) string {
	tc := pickFrom(rnd, []string{"red", "blue", "green", "purple"})
	bc := pickFrom(rnd, []string{"light-yellow", "light-blue", "light-green"})
	var b strings.Builder
	b.WriteString("<p>")
	open := `<span text-color="` + tc + `" background-color="` + bc + `">`
	b.WriteString(open)
	b.WriteString(xmlEscape(pickFrom(rnd, words)))
	b.WriteString("</span></p>")
	return b.String()
}

func pickWord(rnd *rand.Rand) string {
	return pickFrom(rnd, []string{"plain", "正文", "text"})
}

func pickFrom(rnd *rand.Rand, options []string) string {
	return options[rnd.Intn(len(options))]
}
