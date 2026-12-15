package docxml

// Benchmarks for the DocxXML parse → rich model → write-back path.

import "testing"

const benchDocXML = `<document><title>基准文档</title><h1>一、标题</h1><p>正文段落，包含 <b>加粗</b> 与 <i>斜体</i>。</p><ul><li>第一项</li><li>第二项</li></ul><callout align="center">提示内容</callout><pre lang="go">fmt.Println("hi")</pre></document>`

// BenchmarkRichRoundTrip parses a representative page, partitions it into
// the rich model and unsupported raw blocks, and writes it back once.
func BenchmarkRichRoundTrip(b *testing.B) {
	src := benchDocXML
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rich, err := ToRichPage(src)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := FromRichTextRaw(rich.Text, rich.TitleXML, rich.PropertiesXML, rich.PreLangs, rich.PreMetas, rich.Raw, rich.Extras); err != nil {
			b.Fatal(err)
		}
	}
}
