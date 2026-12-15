package docxml

// Fuzz targets for the DocxXML reader/writer. They run under
// `go test -fuzz=Fuzz -fuzztime=10s ./internal/docxml`; the seed corpus
// lives in testdata/fuzz/<FuzzName>/.

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/xml"
	"io"
	"math/rand"
	"strings"
	"testing"
)

// fuzzWriteBack runs ToRichPage → FromRichTextRaw once and returns the
// written page. A failure here is a writer/parser bug, not bad input:
// ToRichPage partitions unsupported blocks as raw source and never rejects
// them outright.
func fuzzWriteBack(t *testing.T, src string) string {
	t.Helper()
	rich, err := ToRichPage(src)
	if err != nil {
		t.Fatalf("ToRichPage: %v\n%s", err, src)
	}
	out, err := FromRichTextRaw(rich.Text, rich.TitleXML, rich.PropertiesXML, rich.PreLangs, rich.PreMetas, rich.Raw, rich.Extras)
	if err != nil {
		t.Fatalf("write back: %v\n%s", err, src)
	}
	if _, err := Parse(out); err != nil {
		t.Fatalf("write back produced invalid XML: %v\n--- input ---\n%s\n--- output ---\n%s", err, src, out)
	}
	return out
}

// FuzzDocXMLRoundTripBytes parses arbitrary input, writes it back through
// the rich-page model, and requires the second read-back/write-back pass to
// stay byte stable: the writer must be a deterministic function of the model.
func FuzzDocXMLRoundTripBytes(f *testing.F) {
	f.Add([]byte("<document><title>标题</title><p>hello <b>world</b></p><callout>note</callout></document>"))
	f.Fuzz(func(t *testing.T, seed []byte) {
		src := string(seed)
		if _, err := Parse(src); err != nil {
			return
		}
		out1 := fuzzWriteBack(t, src)
		out2 := fuzzWriteBack(t, out1)
		if out1 != out2 {
			t.Errorf("write-back not stable:\n--- pass 1 ---\n%s\n--- pass 2 ---\n%s", out1, out2)
		}
	})
}

// FuzzDocXMLRandomBlocksIdempotent derives a fixed-seed random block mix
// from the fuzz input and requires write-back → read-back → write-back to
// stay idempotent for whatever the model accepts.
func FuzzDocXMLRandomBlocksIdempotent(f *testing.F) {
	f.Add([]byte("idempotent-seed"))
	f.Fuzz(func(t *testing.T, seed []byte) {
		if len(seed) == 0 {
			seed = []byte("x")
		}
		sum := sha256.Sum256(seed)
		rnd := rand.New(rand.NewSource(int64(binary.LittleEndian.Uint64(sum[:8]))))
		langs := []string{"go", "rust", "ts", ""}
		words := []string{"项目", "note", "quiet", "文档", "block", "text", "代码", "列表"}

		var b strings.Builder
		for k := 0; k < 1+rnd.Intn(10); k++ {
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

		out1 := fuzzWriteBack(t, src)
		out2 := fuzzWriteBack(t, out1)
		if out1 != out2 {
			t.Errorf("random block sequence not idempotent:\n--- source ---\n%s\n--- pass 1 ---\n%s\n--- pass 2 ---\n%s", src, out1, out2)
		}
	})
}

// sourceAttrOrders returns the attribute order of every start element in
// source order, decoded independently of Parse so a regression that reorders
// attributes in the tree shows up here.
func sourceAttrOrders(src string) ([][]string, error) {
	dec := xml.NewDecoder(strings.NewReader(src))
	var flat [][]string
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if s, ok := tok.(xml.StartElement); ok {
			order := make([]string, 0, len(s.Attr))
			for _, a := range s.Attr {
				order = append(order, a.Name.Local)
			}
			flat = append(flat, order)
		}
	}
	return flat, nil
}

// flattenAttrOrders walks the parsed tree in document order and collects
// each element's recorded attribute order.
func flattenAttrOrders(n *node) [][]string {
	var out [][]string
	var walk func(*node)
	walk = func(x *node) {
		if x.Name != "#document" {
			out = append(out, append([]string(nil), x.AttrOrder...))
		}
		for _, c := range x.Children {
			walk(c)
		}
	}
	walk(n)
	return out
}

// FuzzDocXMLAttrOrder requires the parser to preserve source attribute
// order, raw blocks to reappear verbatim, and the writer to emit retained
// extras attributes in their recorded order.
func FuzzDocXMLAttrOrder(f *testing.F) {
	f.Add([]byte(`<document><callout align="center" color="blue" id="note"><p>order a b c</p></callout><img src="a.png" alt="pic" width="120"/></document>`))
	f.Fuzz(func(t *testing.T, seed []byte) {
		src := string(seed)
		root, err := Parse(src)
		if err != nil {
			return
		}
		want, err := sourceAttrOrders(src)
		if err != nil {
			return
		}
		got := flattenAttrOrders(root)
		if len(want) != len(got) {
			t.Fatalf("element count mismatch: source %d, parsed %d\n%s", len(want), len(got), src)
		}
		for i := range want {
			if strings.Join(want[i], ",") != strings.Join(got[i], ",") {
				t.Errorf("attr order element %d: source %v, parsed %v\n%s", i, want[i], got[i], src)
			}
		}

		rich, err := ToRichPage(src)
		if err != nil {
			return
		}
		// Raw blocks are copied back as the source slice, so their
		// attribute sequence survives byte for byte.
		for _, rb := range rich.Raw {
			if !strings.Contains(src, rb.XML) {
				t.Errorf("raw block lost its source bytes:\n--- source ---\n%s\n--- raw ---\n%s", src, rb.XML)
			}
		}

		out := fuzzWriteBack(t, src)
		outRoot, err := Parse(out)
		if err != nil {
			t.Fatalf("write back parse: %v\n%s", err, out)
		}
		outOrders := flattenAttrOrders(outRoot)
		for _, ex := range rich.Extras {
			var emitted []string
			for _, order := range outOrders {
				present := map[string]bool{}
				for _, k := range order {
					present[k] = true
				}
				var kept []string
				for _, k := range ex.Order {
					if present[k] {
						kept = append(kept, k)
					}
				}
				if len(kept) > 0 {
					emitted = kept
					break
				}
			}
			wantOrder := ex.Order
			if strings.Join(wantOrder, ",") != strings.Join(emitted, ",") {
				t.Errorf("extra attr order not preserved: want %v, emitted %v", wantOrder, emitted)
			}
		}
	})
}
