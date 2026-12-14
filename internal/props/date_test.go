package props

import (
	"reflect"
	"testing"
)

func TestParseDate(t *testing.T) {
	src := "---\ntags: [工作]\naliases: [收件箱]\nicon: 📥\ncover: cover.png\ndate: 2026-12-14\n---\n# 标题\n"
	p := Parse(src)
	want := Props{
		Tags:    []string{"工作"},
		Aliases: []string{"收件箱"},
		Icon:    "📥",
		Cover:   "cover.png",
		Date:    "2026-12-14",
	}
	if !reflect.DeepEqual(p, want) {
		t.Errorf("Parse = %+v, 期望 %+v", p, want)
	}
}
