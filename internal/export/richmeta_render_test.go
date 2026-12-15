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
