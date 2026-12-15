package export

import (
	"strings"
	"testing"
)

// TestCodeLabelAnchorAndSwitches renders the B03 label as a locatable anchor
// and honors the show-code / raw switches in the standalone HTML output.
func TestCodeLabelAnchorAndSwitches(t *testing.T) {
	hidden := strings.Join([]string{
		`<!-- gedit:code {"label":"startup","showCode":false} -->`,
		"```go",
		"secret body",
		"```",
	}, "\n")
	html := MarkdownToHTML(hidden, "t")

	if !strings.Contains(html, `id="code-startup"`) {
		t.Errorf("label anchor id missing:\n%s", html)
	}
	if !strings.Contains(html, `data-label="startup"`) {
		t.Errorf("label data-label missing:\n%s", html)
	}
	if !strings.Contains(html, "code-hidden") {
		t.Errorf("hidden code class missing:\n%s", html)
	}
	if strings.Contains(html, "secret body") {
		t.Errorf("hidden code body must not render:\n%s", html)
	}

	// Raw emits the body verbatim, without escaping or the line-number gutter.
	raw := strings.Join([]string{
		`<!-- gedit:code {"raw":true} -->`,
		"```html",
		"<p>raw verbatim</p>",
		"```",
	}, "\n")
	rawHTML := MarkdownToHTML(raw, "t")
	if !strings.Contains(rawHTML, "<p>raw verbatim</p>") {
		t.Errorf("raw body should be emitted verbatim:\n%s", rawHTML)
	}

	// A visible, non-raw code block escapes its body and keeps no anchor.
	visible := strings.Join([]string{
		"```html",
		"<p>escaped</p>",
		"```",
	}, "\n")
	visibleHTML := MarkdownToHTML(visible, "t")
	if !strings.Contains(visibleHTML, "&lt;p&gt;") {
		t.Errorf("visible code should escape body:\n%s", visibleHTML)
	}
	if strings.Contains(visibleHTML, `id="code-`) {
		t.Errorf("unlabeled code must not get an anchor:\n%s", visibleHTML)
	}
}

// TestFootnoteSuperscriptAndLink renders defined references as linked
// superscripts, missing definitions degrade to a plain superscript, and the
// definition line carries a matching anchor.
func TestFootnoteSuperscriptAndLink(t *testing.T) {
	src := strings.Join([]string{
		"正文见说明[^1]，另见缺定义[^2]。",
		"",
		"[^1]: 第一处定义",
	}, "\n")
	html := MarkdownToHTML(src, "t")

	if !strings.Contains(html, `id="fnref-1"`) || !strings.Contains(html, `<a href="#fn-1">1</a>`) {
		t.Errorf("defined ref superscript/link missing:\n%s", html)
	}
	if !strings.Contains(html, `<p id="fn-1" class="footnote-def">`) {
		t.Errorf("definition anchor missing:\n%s", html)
	}
	if !strings.Contains(html, `<sup class="footnote-ref" id="fnref-2">2</sup>`) {
		t.Errorf("undefined ref should degrade to plain superscript:\n%s", html)
	}
	if strings.Contains(html, `href="#fn-2"`) {
		t.Errorf("undefined ref must not link:\n%s", html)
	}
	if !strings.Contains(html, "第一处定义") {
		t.Errorf("definition body missing:\n%s", html)
	}
}
