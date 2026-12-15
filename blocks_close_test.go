package main

import (
	"strings"
	"testing"
	"time"

	"github.com/gexiaosen/gedit/internal/docxml"
)

// TestReminderScanOnceNotifiesOnce fires a due reminder exactly once per
// session, even when the scan runs again before the one-minute throttle.
func TestReminderScanOnceNotifiesOnce(t *testing.T) {
	root := t.TempDir()
	past := time.Date(2000, 1, 1, 9, 0, 0, 0, time.Local)
	docxml.SetNow(func() time.Time { return past })
	defer docxml.SetNow(time.Now)

	auxWriteFile(t, root, "提醒.xml",
		`<time expire-time="2000-01-01 08:00" should-notify="true" is-whole-day="true">站会</time>`)
	a := openRichTestDoc(t, root, "提醒.xml")

	first := a.scanReminders(past)
	if len(first) != 1 || first[0] != "站会" {
		t.Fatalf("first scan = %v, want [站会]", first)
	}
	if second := a.scanReminders(past); len(second) != 0 {
		t.Errorf("second scan fired duplicates: %v", second)
	}

	// The whole-day flag survives the structured round trip on the meta record.
	at := firstRichAttachment(a.xmlRich)
	meta := docxml.AttachmentMeta(at)
	if meta == nil {
		t.Fatal("reminder attachment missing")
	}
	if meta.Attrs["is-whole-day"] != "true" {
		t.Errorf("is-whole-day = %q", meta.Attrs["is-whole-day"])
	}
	if !docxml.ReminderWholeDay(meta.Attrs) {
		t.Error("ReminderWholeDay should read the persisted flag")
	}
}

// TestReminderNotifyOffSuppresses keeps a should-notify="false" reminder on
// the status bar only: the scan must not enqueue a notification.
func TestReminderNotifyOffSuppresses(t *testing.T) {
	root := t.TempDir()
	past := time.Date(2000, 1, 1, 9, 0, 0, 0, time.Local)
	docxml.SetNow(func() time.Time { return past })
	defer docxml.SetNow(time.Now)

	auxWriteFile(t, root, "静默提醒.xml",
		`<time expire-time="2000-01-01 08:00" should-notify="false">静默提醒</time>`)
	a := openRichTestDoc(t, root, "静默提醒.xml")

	if labels := a.scanReminders(past); len(labels) != 0 {
		t.Errorf("notify=false reminder must not fire: %v", labels)
	}
}

// TestButtonActionUnknownCommandReportsStatus dispatches a registered command
// and rejects an unknown command with a visible status instead of a silent
// no-op; an invalid action never runs.
func TestButtonActionUnknownCommandReportsStatus(t *testing.T) {
	root := t.TempDir()
	auxWriteFile(t, root, "按钮.xml",
		`<button action="command:no-such-command">文案</button>`)
	a := openRichTestDoc(t, root, "按钮.xml")

	if !a.hasCommand("save") {
		t.Error("save should be a registered palette command")
	}
	if a.hasCommand("no-such-command") {
		t.Error("unknown command must not resolve")
	}

	meta := docxml.AttachmentMeta(firstRichAttachment(a.xmlRich))
	if meta == nil {
		t.Fatal("button attachment missing")
	}
	a.status = ""
	a.runButtonAction(meta)
	if strings.TrimSpace(a.status) == "" {
		t.Error("unknown command should surface a status message")
	}

	// An invalid action classifies as invalid and never dispatches.
	invalid := docxml.NewBlockMeta("button", map[string]string{"action": "javascript:alert(1)"}, nil, false)
	a.status = ""
	a.runButtonAction(invalid)
	if strings.TrimSpace(a.status) == "" {
		t.Error("invalid action should surface a status message")
	}
}

// TestCustomColorRejectsIllegalHex keeps an illegal color out of the run tag:
// the editor status reports it, and the run color is left untouched.
func TestCustomColorRejectsIllegalHex(t *testing.T) {
	root := t.TempDir()
	auxWriteFile(t, root, "颜色.xml", "<p>正文</p>")
	a := openRichTestDoc(t, root, "颜色.xml")

	a.status = ""
	a.applyRichColor("#gg0011", false, false)
	if strings.TrimSpace(a.status) == "" {
		t.Error("illegal color should report a status message")
	}
	if _, ok := docxml.NormalizeColor("#gg0011"); ok {
		t.Error("#gg0011 must be rejected")
	}
	if norm, ok := docxml.NormalizeColor("ABCdef"); !ok || norm != "#abcdef" {
		t.Errorf("normalized = %q, %v", norm, ok)
	}
}

// TestFootnoteJumpResolvesDefinition moves the caret to the definition
// paragraph; a missing definition degrades to false instead of panicking.
func TestFootnoteJumpResolvesDefinition(t *testing.T) {
	root := t.TempDir()
	auxWriteFile(t, root, "脚注.xml",
		"<p>正文[^1]</p>\n<p>[^1]: 第一处定义</p>")
	a := openRichTestDoc(t, root, "脚注.xml")

	if !a.jumpToFootnote("1") {
		t.Error("jumpToFootnote should locate the definition paragraph")
	}
	if a.jumpToFootnote("missing") {
		t.Error("missing definition must degrade to false")
	}
}
