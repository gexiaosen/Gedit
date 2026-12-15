package typo

import "testing"

func TestPairClose(t *testing.T) {
	cases := map[rune]rune{'(': ')', '[': ']', '{': '}', '"': '"', '\'': '\''}
	for open, want := range cases {
		got, ok := PairClose(open)
		if !ok || got != want {
			t.Errorf("PairClose(%q) = %q, %v", open, got, ok)
		}
	}
	if _, ok := PairClose('/'); ok {
		t.Error("slash is not a pair opener")
	}
}

func TestSpacing(t *testing.T) {
	cases := map[string]string{
		"中文hello":    "中文 hello",
		"hello中文":    "hello 中文",
		"中文123":      "中文 123",
		"123中文":      "123 中文",
		"already 中文": "already 中文",
		"中文\nhello":  "中文\nhello",
		"日本語A":       "日本語 A",
	}
	for in, want := range cases {
		if got := Spacing(in); got != want {
			t.Errorf("Spacing(%q) = %q, want %q", in, got, want)
		}
	}
	if SpaceBefore('中', 'a') != " " || SpaceBefore('a', '中') != " " {
		t.Error("boundary runes need a prefix space")
	}
	if SpaceBefore('a', 'b') != "" || SpaceBefore('中', '文') != "" {
		t.Error("same-script neighbors need no space")
	}
}

func TestCalculate(t *testing.T) {
	cases := map[string]string{
		"1+2=":     "1+2 = 3",
		"3*4+2=":   "3*4+2 = 14",
		"(3+4)*2=": "(3+4)*2 = 14",
		"10/4=":    "10/4 = 2.5",
		"-5+2=":    "-5+2 = -3",
		"100-1=":   "100-1 = 99",
	}
	for in, want := range cases {
		got, ok := Calculate(in)
		if !ok || got != want {
			t.Errorf("Calculate(%q) = %q, %v", in, got, ok)
		}
	}
	invalid := []string{"1+2", "1/0=", "abc=", "1 + ", "", "1+2=3"}
	for _, in := range invalid {
		if _, ok := Calculate(in); ok {
			t.Errorf("Calculate(%q) should fail", in)
		}
	}
}

func TestRangeOf(t *testing.T) {
	cases := map[string]string{
		"autoPair":       "both",
		"pastePlainText": "rich",
		"softWrap":       "source",
		"cjkSpacing":     "source",
		"autoCalculate":  "source",
		"unknown":        "source",
	}
	for key, want := range cases {
		if got := RangeOf(key); got != want {
			t.Errorf("RangeOf(%q) = %q, want %q", key, got, want)
		}
	}
}
