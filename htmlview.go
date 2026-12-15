package main

import (
	"os"
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/htmltext"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
)

// headTextLimit caps the bytes read for a card excerpt or word count; a
// large document never blocks the folder page over its full body.
const headTextLimit = 256 << 10

func readHeadLimit(path string, limit int) ([]byte, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	buf := make([]byte, limit)
	n, err := fh.Read(buf)
	if err != nil && n == 0 {
		return nil, err
	}
	return buf[:n], nil
}

var htmlHeadingRe = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)

// htmlView renders the read-only HTML document: de-tagged plain text by
// default, raw monospace source on request. Nothing in this view edits or
// saves the file; the document header hides the edit and save controls for
// the HTML kind.
func (a *app) htmlView(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Surface).Children(func() {
		ui.Row(c).Padding(10, 12).Radius(6).Background(bannerColor(t)).Children(func() {
			ui.Text(c, i18n.T("html.banner")).FontSize(12).TextColor(t.TextMuted).Grow(1)
		})
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Row(c).WidthPercent(100).Justify(ui.Center).Children(func() {
				ui.Column(c).WidthPercent(100).MaxWidth(a.contentMax(800)).Padding(28, 42).Gap(14).Children(func() {
					if a.htmlSource {
						ui.Text(c, a.content).Font("monospace").FontSize(12).LineHeight(1.5).Selectable()
						return
					}
					a.renderHtmlText(c, a.shown)
				})
			})
		})
	})
}

// renderHtmlText draws the extracted plain text line by line, keeping the
// heading level the extractor preserved as a Markdown-style "#" prefix.
func (a *app) renderHtmlText(c *ui.Context, text string) {
	t := c.Theme()
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			ui.Row(c).Height(8)
			continue
		}
		if m := htmlHeadingRe.FindStringSubmatch(trimmed); m != nil {
			level := len(m[1])
			size := headingSize(level)
			ui.Text(c, strings.TrimSpace(m[2])).FontSize(size).Bold().LineHeight(1.4)
			continue
		}
		ui.Text(c, trimmed).FontSize(float32(a.prefs.FontSize)).LineHeight(float32(a.prefs.LineHeight)).TextColor(t.Text)
	}
}

func headingSize(level int) float32 {
	sizes := map[int]float32{1: 1.9, 2: 1.55, 3: 1.3, 4: 1.12, 5: 1.0, 6: 0.92}
	if s, ok := sizes[level]; ok {
		return s
	}
	return 1.0
}

// htmlWordCount reports the readable character count of an HTML document,
// cached per path so a card or status label pays the extraction once.
func (a *app) htmlWordCount(f library.File) int {
	if n, ok := a.wordCache[f.Path]; ok {
		return n
	}
	data, err := readHeadLimit(f.Path, headTextLimit)
	if err != nil {
		return 0
	}
	n := htmltext.Count(htmltext.Extract(string(data)))
	if a.wordCache == nil {
		a.wordCache = map[string]int{}
	}
	a.wordCache[f.Path] = n
	return n
}
