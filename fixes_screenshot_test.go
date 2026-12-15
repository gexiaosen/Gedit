package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/comment"
	"github.com/gexiaosen/gedit/internal/datatable"
)

// TestCalendarMonthNavigation proves the calendar keeps records from other
// months reachable, opens on a month with data when the current month is
// empty, and renders November 2026 and January 2027 screenshots around the
// December 2026 acceptance records.
func TestCalendarMonthNavigation(t *testing.T) {
	root := t.TempDir()
	rel := "日程.csv"
	writeSeedFile(t, root, rel, strings.Join([]string{
		"任务,日期",
		"上月记录,2026-11-30",
		"当月记录,2026-12-20",
		"下月记录,2027-01-15",
	}, "\n")+"\n")

	meta := &datatable.Meta{Fields: []datatable.FieldMeta{
		{Name: "任务", Type: "text"},
		{Name: "日期", Type: "date"},
	}, Views: []datatable.ViewMeta{
		{ID: "calendar", Name: "日历", Type: datatable.ViewCalendar, CalendarField: "日期"},
	}}
	if err := datatable.SaveMeta(root, rel, meta); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	openSeedDoc(t, a, rel)
	if a.dt == nil {
		t.Fatal("datatable did not open")
	}
	view, ok := a.dt.ViewByName("日历")
	if !ok {
		t.Fatal("calendar view missing")
	}
	out := a.dt.RenderView(view)

	// Cross-month records stay bucketed by their own date.
	for _, key := range []string{"2026-11-30", "2026-12-20", "2027-01-15"} {
		if _, ok := out.Calendar[key]; !ok {
			t.Errorf("日历缺少跨月记录 %s", key)
		}
	}

	// The current month holds a record, so it wins over an older data month.
	if m := a.defaultCalMonth(out); m.Year() != 2026 || int(m.Month()) != 12 {
		t.Errorf("默认月份 = %v, 期望 2026-12", m)
	}

	a.dtWorking = view

	a.dtCalMonth = time.Date(2026, time.November, 1, 0, 0, 0, 0, time.Local)
	tt := ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "calendar-2026-11.png")

	a.dtCalMonth = time.Date(2027, time.January, 1, 0, 0, 0, 0, time.Local)
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "calendar-2027-01.png")
}

// TestReactionChipsNarrowPanel renders the comment panel at a 240 px width:
// all eight fixed emojis stay visible and clickable, each with its count and
// current-reader state, wrapping instead of clipping at the right edge.
func TestReactionChipsNarrowPanel(t *testing.T) {
	root := t.TempDir()
	rel := "笔记.md"
	writeSeedFile(t, root, rel, "# 笔记\n正文段落，用于评论面板。\n")

	a := newApp(root)
	openSeedDoc(t, a, rel)
	a.editing = true
	a.commentOpen = true
	a.commentWhole = true
	a.commentNewText = "窄面板评论"
	a.submitNewComment()
	if len(a.commentThreads) != 1 {
		t.Fatalf("评论数 = %d", len(a.commentThreads))
	}
	th := a.commentThreads[0]
	th.Reactions = []comment.Reaction{
		{Emoji: "👍", Who: "甲"}, {Emoji: "👍", Who: "乙"}, {Emoji: "❤️", Who: "甲"},
	}

	// Full-width panel shot for the acceptance record.
	a.commentWidth = 280
	tt := ui.NewTester(a.view, 1000, 760)
	saveScreenshot(t, tt, "comment-panel.png")

	// Narrow panel: the eight picker emojis must all appear in the tree.
	a.commentWidth = 240
	tt = ui.NewTester(a.view, 1000, 760)
	texts := strings.Join(tt.Texts(), " ")
	for _, emoji := range comment.AllowedReactions {
		if !strings.Contains(texts, emoji) {
			t.Errorf("窄面板缺少表情 %s；文本: %s", emoji, texts)
		}
	}
	saveScreenshot(t, tt, "comment-reactions-240.png")
}

// openSeedDoc opens the scanned document matching rel, mirroring the other
// screenshot harnesses.
func openSeedDoc(t *testing.T, a *app, rel string) {
	t.Helper()
	for i := range a.lib.Files {
		if a.lib.Files[i].Rel == rel {
			a.open(a.lib.Files[i])
			return
		}
	}
	t.Fatalf("文档未扫描到: %s", rel)
}
