package htmltext

import (
	"strings"
	"testing"
)

func TestExtractStripsScriptAndStyle(t *testing.T) {
	src := `<html><head><style>.x{color:red}</style><script>alert("nope")</script></head>
<body><h1>标题</h1><p>正文里的关键词 提取测试</p></body></html>`
	got := Extract(src)
	if strings.Contains(got, "alert") || strings.Contains(got, "color:red") {
		t.Fatalf("script/style leaked into text: %q", got)
	}
	if !strings.Contains(got, "标题") || !strings.Contains(got, "正文里的关键词 提取测试") {
		t.Fatalf("readable text missing: %q", got)
	}
}

func TestExtractDecodesEntities(t *testing.T) {
	src := `<p>A &amp; B &lt;tag&gt; &quot;quoted&quot; &#39;apostrophe&#39; &nbsp;space &#65; &#x42;</p>`
	got := Extract(src)
	for _, want := range []string{"A & B", "<tag>", `"quoted"`, "'apostrophe'", "A", "B"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing decoded %q in %q", want, got)
		}
	}
}

func TestExtractKeepsHeadingLevelsAndNesting(t *testing.T) {
	src := `<div><h1>一级</h1><section><h2>二级</h2><p>嵌套 <b>加粗</b> 文本</p></section></div>`
	got := Extract(src)
	if !strings.Contains(got, "# 一级") || !strings.Contains(got, "## 二级") {
		t.Fatalf("heading levels lost: %q", got)
	}
	if !strings.Contains(got, "嵌套 加粗 文本") {
		t.Fatalf("inline nesting flattened wrong: %q", got)
	}
}

func TestExtractListItemsAndBreaks(t *testing.T) {
	src := `<ul><li>第一项</li><li>第二项</li></ul><p>第一行<br>第二行</p>`
	got := Extract(src)
	if !strings.Contains(got, "• 第一项") || !strings.Contains(got, "• 第二项") {
		t.Fatalf("list bullets lost: %q", got)
	}
	if !strings.Contains(got, "第一行") || !strings.Contains(got, "第二行") {
		t.Fatalf("line break lost: %q", got)
	}
}

func TestTitle(t *testing.T) {
	src := `<html><head><title> 页面 &amp; 标题 </title></head><body>x</body></html>`
	if got := Title(src); got != "页面 & 标题" {
		t.Fatalf("Title = %q", got)
	}
	if Title("<p>no title</p>") != "" {
		t.Fatal("title should be empty")
	}
}

func TestCountIgnoresWhitespaceAndMarkup(t *testing.T) {
	if n := Count("# 标题\n\n正文 两个词"); n != len([]rune("标题正文两个词")) {
		t.Fatalf("Count = %d", n)
	}
}

func TestExtractEmptyAndComment(t *testing.T) {
	if Extract("") != "" || Extract("   ") != "" {
		t.Fatal("empty input must stay empty")
	}
	got := Extract(`<!-- 注释 --> <p>可见</p>`)
	if strings.Contains(got, "注释") {
		t.Fatalf("HTML comment leaked: %q", got)
	}
	if !strings.Contains(got, "可见") {
		t.Fatalf("visible text lost: %q", got)
	}
}
