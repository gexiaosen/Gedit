package appurl

import (
	"errors"
	"testing"
)

func TestParseDocURL(t *testing.T) {
	a, err := Parse("gedit://doc/notes/Weekly.md?library=work")
	if err != nil {
		t.Fatal(err)
	}
	if a.Rel != "notes/Weekly.md" || a.Library != "work" {
		t.Fatalf("action = %+v", a)
	}

	// Weak shells that drop the host still resolve through the path.
	a, err = Parse("gedit:///doc/notes/Today.xml")
	if err != nil {
		t.Fatal(err)
	}
	if a.Rel != "notes/Today.xml" {
		t.Fatalf("rel = %q", a.Rel)
	}
}

func TestParseRejectsMalformed(t *testing.T) {
	cases := []struct {
		raw string
		err error
	}{
		{"https://example.com/doc/x.md", ErrBadScheme},
		{"gedit://other/x.md", ErrBadHost},
		{"gedit://doc/", ErrMissingDoc},
		{"gedit://doc/../secret.md", ErrTraversal},
		{"gedit://doc/sub/../../etc/passwd", ErrTraversal},
	}
	for _, tc := range cases {
		if _, err := Parse(tc.raw); !errors.Is(err, tc.err) {
			t.Errorf("Parse(%q) = %v, want %v", tc.raw, err, tc.err)
		}
	}
}

func TestIsAppURL(t *testing.T) {
	if !IsAppURL("gedit://doc/a.md") {
		t.Error("gedit:// should be recognized")
	}
	if IsAppURL("notes/a.md") || IsAppURL("/abs/path.md") {
		t.Error("plain paths must not be treated as URLs")
	}
}
