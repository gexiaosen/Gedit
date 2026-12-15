package export

import (
	"strings"
	"testing"
)

func TestTableMetadataCommentRenders(t *testing.T) {
	src := strings.Join([]string{
		`<!-- gedit:table {"caption":"项目清单","header":false,"cols":["120","160"],"cells":{"1,0":{"bg":"light-red","valign":"middle"}}} -->`,
		"| A | B |",
		"| --- | --- |",
		"| 1 | 2 |",
	}, "\n")
	html := MarkdownToHTML(src, "t")
	for _, want := range []string{
		"<caption>项目清单</caption>",
		`<col style="width:120">`,
		`<col style="width:160">`,
		`data-cell-bg="light-red"`,
		`data-valign="middle"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in:\n%s", want, html)
		}
	}
	if strings.Contains(html, "<th") {
		t.Fatalf("headerless table still rendered a th:\n%s", html)
	}
	if strings.Contains(html, "gedit:") {
		t.Fatalf("metadata comment leaked into HTML:\n%s", html)
	}
}

func TestCodeMetadataCommentRenders(t *testing.T) {
	src := strings.Join([]string{
		`<!-- gedit:code {"caption":"启动脚本","label":"startup","wrap":true,"lines":true} -->`,
		"```go",
		"line one",
		"line two",
		"```",
	}, "\n")
	html := MarkdownToHTML(src, "t")
	for _, want := range []string{
		`<div class="code-caption">启动脚本</div>`,
		`class="language-go code-wrap"`,
		`<span class="code-no">1</span>`,
		`<span class="code-no">2</span>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in:\n%s", want, html)
		}
	}
	if strings.Contains(html, "gedit:") {
		t.Fatalf("code metadata comment leaked:\n%s", html)
	}
}

func TestTableCellBackgroundRendersStyle(t *testing.T) {
	src := strings.Join([]string{
		`<!-- gedit:table {"cells":{"0,0":{"bg":"light-red","valign":"middle"}}} -->`,
		"| A | B |",
		"| --- | --- |",
		"| 1 | 2 |",
	}, "\n")
	html := MarkdownToHTML(src, "t")
	for _, want := range []string{
		`data-cell-bg="light-red"`,
		`style="background-color:#fecaca;vertical-align:middle"`,
		`data-valign="middle"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in:\n%s", want, html)
		}
	}
}

func TestBlockedRemoteImageRendersPlaceholder(t *testing.T) {
	src := `<!-- gedit:image {"remote":false} -->` + "\n" + `![架构](https://example.com/a.png)`
	html := MarkdownToHTML(src, "t")
	for _, want := range []string{
		`class="remote-image"`,
		`data-url="https://example.com/a.png"`,
		`data-action="load-remote"`,
		"加载此图",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in:\n%s", want, html)
		}
	}
	if strings.Contains(html, "<img") {
		t.Fatalf("blocked remote image must not render an img tag:\n%s", html)
	}
}

func TestAllowedRemoteImageRendersImg(t *testing.T) {
	src := `<!-- gedit:image {"remote":true} -->` + "\n" + `![架构](https://example.com/a.png)`
	html := MarkdownToHTML(src, "t")
	if !strings.Contains(html, `<img src="https://example.com/a.png"`) {
		t.Fatalf("allowed remote image missing img tag:\n%s", html)
	}
}

func TestUnknownCommentIsSkipped(t *testing.T) {
	src := "<!-- 作者备注：保留 -->\n\n正文段落\n"
	html := MarkdownToHTML(src, "t")
	if strings.Contains(html, "作者备注") {
		t.Fatalf("plain HTML comment leaked into HTML:\n%s", html)
	}
	if !strings.Contains(html, "正文段落") {
		t.Fatalf("body dropped:\n%s", html)
	}
}
