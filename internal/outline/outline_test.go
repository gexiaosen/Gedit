package outline

import (
	"strings"
	"testing"
)

func TestMarkdownSkipsFrontMatterAndFence(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"tags: [x]",
		"---",
		"# 一级",
		"```",
		"## 代码块里的标题",
		"```",
		"## 二级",
		"    ## 缩进四格的标题（按代码块处理）",
		"### 三级",
	}, "\n")

	got := Markdown(src)
	var texts []string
	levels := map[string]int{}
	for _, it := range got {
		texts = append(texts, it.Text)
		levels[it.Text] = it.Level
		if it.Line < 0 {
			t.Errorf("标题 %q 缺少源行行号", it.Text)
		}
	}
	wantTexts := []string{"一级", "二级", "三级"}
	if strings.Join(texts, "|") != strings.Join(wantTexts, "|") {
		t.Fatalf("大纲标题 = %v, 期望 %v", texts, wantTexts)
	}
	if levels["二级"] != 2 || levels["三级"] != 3 {
		t.Errorf("层级 = %v", levels)
	}
}

func TestDocxXMLHeadings(t *testing.T) {
	src := "<title>旧闻</title><h1>大标题</h1><p>正文</p><h2>小节</h2>"
	got := DocxXML(src)
	if len(got) != 2 {
		t.Fatalf("XML 标题数 = %d, 期望 2: %+v", len(got), got)
	}
	if got[0].Level != 1 || got[0].Text != "大标题" {
		t.Errorf("第一个标题 = %+v", got[0])
	}
	if got[1].Level != 2 || got[1].Text != "小节" {
		t.Errorf("第二个标题 = %+v", got[1])
	}
}
