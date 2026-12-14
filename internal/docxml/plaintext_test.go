package docxml

import "testing"

func TestPlainText(t *testing.T) {
	src := "<p>Hello <b>world</b></p><p>第二段</p>"
	got := PlainText(src)
	want := "Hello world 第二段"
	if got != want {
		t.Errorf("PlainText = %q, 期望 %q", got, want)
	}
}
