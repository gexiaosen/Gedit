package library

import (
	"testing"
	"time"
)

func TestDocFilterTagsFolderWindow(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	files := []File{
		{Rel: "project/A.md", Title: "A", Tags: []string{"工作", "重要"}, ModTime: now.Add(-24 * time.Hour)},
		{Rel: "project/B.md", Title: "B", Tags: []string{"生活"}, ModTime: now.Add(-48 * time.Hour)},
		{Rel: "archive/C.md", Title: "C", Tags: []string{"工作"}, ModTime: now.Add(-20 * 24 * time.Hour)},
	}
	cases := []struct {
		name   string
		tags   []string
		folder string
		window string
		want   []string
	}{
		{"tag subset", []string{"工作"}, "", "any", []string{"project/A.md", "archive/C.md"}},
		{"tag missing", []string{"重要", "生活"}, "", "any", nil},
		{"folder exact", []string{}, "project", "any", []string{"project/A.md", "project/B.md"}},
		{"empty folder is no constraint", []string{}, "", "any", []string{"project/A.md", "project/B.md", "archive/C.md"}},
		{"since 7 keeps fresh", []string{}, "", "7", []string{"project/A.md", "project/B.md"}},
		{"since 30 keeps all", []string{}, "", "30", []string{"project/A.md", "project/B.md", "archive/C.md"}},
		{"combined", []string{"工作"}, "project", "7", []string{"project/A.md"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fl := NewDocFilter(tc.tags, tc.folder, tc.window, now)
			got := ApplyDocFilter(files, fl)
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for i, w := range tc.want {
				if got[i].Rel != w {
					t.Errorf("[%d] = %s, want %s", i, got[i].Rel, w)
				}
			}
		})
	}
}

func TestResolveWindowUnknownFallsBackAny(t *testing.T) {
	now := time.Now()
	if _, ok := ResolveWindow("nonsense", now); ok {
		t.Error("unknown window should be off")
	}
	if _, ok := ResolveWindow("today", now); !ok {
		t.Error("today should resolve")
	}
}
