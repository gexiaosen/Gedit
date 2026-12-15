package docxml

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/richtext"
)

// docNow is the clock countdown blocks count down from. Tests pin it; the
// reading view and export use the wall clock otherwise.
var docNow = time.Now

// specialAttrs lists the attributes Gedit models per special block. An
// attribute outside the list keeps the block in its source form, so it is
// written back byte for byte instead of being dropped.
var specialAttrs = map[string][]string{
	"countdown":     {"duration", "start-time", "notify", "color", "timing", "days", "hours", "minutes", "seconds", "date", "time"},
	"button":        {"action", "src", "background-color"},
	"time":          {"expire-time", "notify-time", "should-notify", "is-whole-day"},
	"sub-page-list": {"title"},
	"datatable":     {"src", "caption"},
}

func supportedSpecial(n *node) bool {
	allowed, ok := specialAttrs[n.Name]
	if !ok {
		return false
	}
	if !onlyAttrs(n, allowed...) {
		return false
	}
	for _, c := range n.Children {
		if n.Name == "countdown" || c.Name != "br" {
			return false
		}
	}
	return true
}

// specialParagraph turns a supported special block into the attachment
// paragraph the structured editor keeps beside the rich text. The block's
// attributes and inner label ride on a BlockMeta, so write-back restores
// them in source order; an unset attribute never reappears.
func specialParagraph(n *node) richtext.Paragraph {
	kind := n.Name
	attrs, order := attrsOf(n)
	text := strings.TrimSpace(textOf(n))
	meta := &BlockMeta{Kind: kind, Attrs: attrs, Order: order, Text: text}
	if kind == "datatable" {
		var lines []string
		for _, c := range n.Children {
			if c.Name == "p" {
				lines = append(lines, strings.TrimSuffix(textOf(c), "\n"))
			}
		}
		meta.Text = strings.Join(lines, "\n")
	}
	name := text
	if name == "" {
		switch kind {
		case "countdown":
			name = "倒计时"
		case "button":
			name = "按钮"
		case "time":
			name = "提醒"
		case "sub-page-list":
			name = "子页面列表"
		case "datatable":
			name = "数据表"
		}
	}
	at := &richtext.Attachment{URL: attrs["src"], Name: name, Data: meta}
	run := richtext.Run{
		Text:       string(richtext.ObjectReplacement),
		Attributes: richtext.Attributes{Attachment: at},
	}
	if kind == "button" && strings.TrimSpace(attrs["src"]) != "" {
		run.Attributes.Link = strings.TrimSpace(attrs["src"])
	}
	return richtext.Paragraph{Runs: []richtext.Run{run}}
}

// --- countdown -------------------------------------------------------------

func countdownRemaining(n *node, now time.Time) (string, bool) {
	if strings.TrimSpace(n.Attrs["timing"]) == "date" {
		t, err := countdownTarget(n, now)
		if err != nil {
			return "", false
		}
		if d := t.Sub(now); d > 0 {
			return formatRemain(d), true
		}
		return "已结束", true
	}
	start, _ := strconv.ParseInt(strings.TrimSpace(n.Attrs["start-time"]), 10, 64)
	dur, _ := strconv.ParseFloat(strings.TrimSpace(n.Attrs["duration"]), 64)
	var rem time.Duration
	if start > 0 {
		end := time.UnixMilli(start).Add(time.Duration(dur * float64(time.Second)))
		rem = end.Sub(now)
	} else {
		rem = time.Duration(dur * float64(time.Second))
	}
	if rem <= 0 {
		return "已结束", true
	}
	return formatRemain(rem), true
}

func countdownTarget(n *node, now time.Time) (time.Time, error) {
	date := strings.TrimSpace(n.Attrs["date"])
	if date == "" {
		return time.Time{}, fmt.Errorf("docxml: countdown has no date")
	}
	day, err := time.ParseInLocation("2006-01-02", date, now.Location())
	if err != nil {
		return time.Time{}, err
	}
	clock := strings.TrimSpace(n.Attrs["time"])
	if clock == "" {
		clock = "23:59"
	}
	layout := "15:04"
	if len(clock) >= 8 {
		layout = "15:04:05"
	}
	hm, err := time.ParseInLocation(layout, clock, now.Location())
	if err != nil {
		return day, nil
	}
	return time.Date(day.Year(), day.Month(), day.Day(), hm.Hour(), hm.Minute(), hm.Second(), 0, now.Location()), nil
}

func formatRemain(d time.Duration) string {
	secs := int64(d.Seconds())
	days := secs / 86400
	secs %= 86400
	h := secs / 3600
	secs %= 3600
	m := secs / 60
	s := secs % 60
	if days > 0 {
		return fmt.Sprintf("%d天 %02d:%02d:%02d", days, h, m, s)
	}
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}

func writeCountdown(n *node, out *strings.Builder, export bool) {
	rem, ok := countdownRemaining(n, docNow())
	if !ok {
		rem = "--:--:--"
	}
	if export {
		// The Markdown export keeps a plain text remaining-time line; no
		// markup, no live timer.
		fmt.Fprintf(out, "⏳ 倒计时：%s\n\n", rem)
		return
	}
	line := "⏳ 倒计时：" + rem
	if date := strings.TrimSpace(n.Attrs["date"]); date != "" {
		clock := strings.TrimSpace(n.Attrs["time"])
		if clock != "" {
			date += " " + clock
		}
		line += "（目标 " + date + "）"
	}
	out.WriteString(line + "\n\n")
}

// --- button ----------------------------------------------------------------

func buttonLabel(n *node) string {
	label := strings.TrimSpace(textOf(n))
	if label == "" {
		label = "按钮"
	}
	return label
}

func writeButton(n *node, b *strings.Builder, export bool, inline bool) {
	label := buttonLabel(n)
	target := strings.TrimSpace(n.Attrs["src"])
	if target == "" {
		if inline {
			b.WriteString(escape(label))
		} else {
			fmt.Fprintf(b, "**%s**\n\n", escape(label))
		}
		return
	}
	if export || inline {
		fmt.Fprintf(b, "[%s](%s)", escape(label), escape(target))
	} else {
		fmt.Fprintf(b, "[%s](%s)\n\n", escape(label), escape(target))
	}
}

// --- reminder (<time>) ------------------------------------------------------

func writeTime(n *node, b *strings.Builder, export bool, inline bool) {
	label := strings.TrimSpace(textOf(n))
	if label == "" {
		label = "提醒"
	}
	if inline {
		b.WriteString("📅 " + escape(label))
		return
	}
	if export {
		// The lightweight reminder degrades to a quoted emoji line, the
		// same shape as a one-line callout.
		fmt.Fprintf(b, "> 📅 %s\n\n", escape(label))
		return
	}
	b.WriteString("📅 " + escape(label) + "\n\n")
}
