package importer

import (
	"regexp"
	"strings"
)

// Logseq page properties at the top of a note: `property:: value`.
var logseqPropertyRe = regexp.MustCompile(`^\s*([A-Za-z][\w-]*)\s*::\s+(.*)$`)

// ((block-id "label")) and the bare ((block-id)) form.
var logseqBlockRefRe = regexp.MustCompile(`\(\(([0-9A-Za-z_-]{10,24})(?:\s+"([^"]*)")?\)\)`)

var logseqOpenTaskRe = regexp.MustCompile(`^(\s*)-\s+(TODO|DOING|NOW|WAITING|IN PROGRESS|LATER)\b(.*)$`)
var logseqClosedTaskRe = regexp.MustCompile(`^(\s*)-\s+(DONE|CANCELLED|CANCELED)\b(.*)$`)

// ConvertLogseq rewrites a Logseq page or journal entry into Gedit-flavored
// Markdown: top `property:: value` lines become YAML front matter, open/closed
// task markers become Markdown checkboxes, `((block-ref))` degrades to its
// label (or disappears when it had none), and `[[wikilink]]` links are kept.
//
// The hierarchical `- ` outline and nested lists pass through untouched: it
// is already Markdown-compatible outline syntax.
func ConvertLogseq(rel string, data []byte) []byte {
	body := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(body, "\n")

	var props []string
	i := 0
	for ; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "" {
			break
		}
		m := logseqPropertyRe.FindStringSubmatch(lines[i])
		if m == nil {
			break
		}
		props = append(props, m[1]+": "+strings.TrimSpace(m[2]))
	}

	var out strings.Builder
	if len(props) > 0 {
		out.WriteString("---\n")
		out.WriteString(strings.Join(props, "\n"))
		out.WriteString("\n---\n\n")
	}
	for ; i < len(lines); i++ {
		line := lines[i]
		line = convertLogseqTask(line)
		line = logseqBlockRefRe.ReplaceAllString(line, "$2")
		out.WriteString(line)
		out.WriteByte('\n')
	}

	// Drop the trailing blank line the front matter can leave behind.
	return []byte(strings.TrimRight(out.String(), "\n"))
}

func convertLogseqTask(line string) string {
	closed := logseqClosedTaskRe.FindStringSubmatch(line)
	open := logseqOpenTaskRe.FindStringSubmatch(line)
	if closed == nil && open == nil {
		return line
	}
	m := open
	done := false
	if closed != nil {
		m = closed
		done = true
	}
	box := " "
	if done {
		box = "x"
	}
	rest := strings.TrimLeft(m[3], " ")
	if rest != "" {
		rest = " " + rest
	}
	return m[1] + "- [" + box + "] " + m[2] + rest
}
