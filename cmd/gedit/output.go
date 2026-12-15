package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/htmltext"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
)

// Process exit codes shared by every subcommand:
//
//	0 success
//	1 business failure: document not found, validation or write failure
//	2 usage error: unknown command/flag, wrong argument count, illegal path
const (
	exitOK       = 0
	exitBusiness = 1
	exitUsage    = 2
)

// cli carries the resolved library root and the output streams for one
// command invocation.
type cli struct {
	root   string
	json   bool
	locale string
	stdout io.Writer
	stderr io.Writer
}

// fail reports an error and returns its exit code. In JSON mode the stderr
// payload is a JSON object `{"error": ...}`; otherwise it is a Chinese
// plain-text line. Errors always go to stderr, never stdout.
func (c *cli) fail(code int, format string, args ...any) int {
	msg := fmt.Sprintf(format, args...)
	if c.json {
		_ = json.NewEncoder(c.stderr).Encode(map[string]string{"error": msg})
	} else {
		fmt.Fprintln(c.stderr, i18n.In(c.locale, "cli.errorPrefix")+msg)
	}
	return code
}

func (c *cli) failBusiness(format string, args ...any) int {
	return c.fail(exitBusiness, format, args...)
}

// helpText returns the localized subcommand help for a locale-bound key.
func (c *cli) helpText(key string) string {
	return i18n.In(c.locale, key)
}

// t localizes a message for the resolved CLI locale.
func (c *cli) t(key string, args map[string]any) string {
	return i18n.In(c.locale, key, args)
}

func (c *cli) failUsage(format string, args ...any) int {
	return c.fail(exitUsage, format, args...)
}

// emit writes the structured payload as JSON when --json is set. In text
// mode the payload is unused; subcommands print their own plain format.
func (c *cli) emit(payload any) {
	if !c.json {
		return
	}
	enc := json.NewEncoder(c.stdout)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

// scan loads the library root, turning an I/O failure into a business
// failure: the root itself was given, but cannot be read as a library.
func (c *cli) scan() (library.Result, int) {
	res, err := library.Scan(c.root)
	if err != nil {
		return library.Result{}, c.failBusiness("无法扫描库目录 %q: %v", c.root, err)
	}
	return res, exitOK
}

// findDoc locates a scanned document by its relative path. A missing or
// unsupported document is a business failure, not a usage error.
func (c *cli) findDoc(res library.Result, rel string) (*library.File, int) {
	f := findFile(res, rel)
	if f == nil {
		return nil, c.failBusiness("%s", c.t("cli.errNotFound", map[string]any{"Rel": cleanRel(rel)}))
	}
	if f.Kind == library.Unsupported {
		return nil, c.failBusiness("%s", c.t("cli.errUnsupportedType", map[string]any{"Rel": f.Rel}))
	}
	return f, exitOK
}

// docSourceText returns the readable source used for matching: Markdown
// without its front matter, DocxXML plain text. It mirrors the GUI backlink
// and search text extraction.
func docSourceText(f library.File) string {
	b, err := os.ReadFile(f.Path)
	if err != nil {
		return ""
	}
	switch f.Kind {
	case library.Markdown:
		return stripFrontMatter(string(b))
	case library.DocxXML:
		return docxml.ReferencedText(string(b), f.Rel)
	case library.HTML:
		return htmltext.Extract(string(b))
	}
	return ""
}

// safeRelArg validates a user-supplied library-relative path and returns it
// slashed. An absolute path or a ".." segment is a usage error.
func (c *cli) safeRelArg(arg string) (string, int) {
	rel, ok := safeRel(arg)
	if !ok {
		return "", c.failUsage("%s", c.t("cli.errInvalidRelPath", map[string]any{"Rel": arg}))
	}
	return rel, exitOK
}

// joinRel resolves a root-relative path to an absolute path inside the root.
func (c *cli) joinRel(rel string) string {
	return filepath.Join(c.root, filepath.FromSlash(rel))
}
