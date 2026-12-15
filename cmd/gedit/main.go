// Gedit CLI v2: a scriptable command-line front end for a Gedit document
// library. It only reads and writes through the internal packages; it does
// not import the MyGo UI packages.
//
// Every command supports --json for machine-readable output, and the whole
// CLI honors --library/-L (or GEDIT_LIBRARY) to choose the library root.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gexiaosen/gedit/internal/crash"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/prefs"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run parses argv, dispatches to one command and returns the process exit
// code: 0 success, 1 business failure, 2 usage error.
func run(argv []string, stdout, stderr io.Writer) int {
	lib, langFlag, asJSON, rest, code := extractGlobals(argv, stderr)
	if code != 0 {
		return code
	}
	if lib == "" {
		lib = defaultLibrary()
	}
	// Global panic recovery (Z02): a panic writes a local crash report (and
	// uploads only if enabled + endpoint configured), then exits with status
	// 1, matching the pre-recover failure semantics.
	defer crash.RecoverCLI(lib, nil)
	// The CLI mirrors the GUI resolution: --lang flag, the persisted
	// preference, the LANG / LC_ALL environment, then the default locale.
	locale := i18n.ResolveEnv(langFlag, prefs.Load(lib).Language)
	i18n.SetActive(locale)
	c := &cli{root: lib, json: asJSON, stdout: stdout, stderr: stderr, locale: locale}

	if len(rest) == 0 {
		c.help(stderr)
		return exitUsage
	}

	cmd, args := rest[0], rest[1:]
	return c.dispatch(cmd, args)
}

// dispatch routes one subcommand to its handler. It is shared by the top-level
// entry point and the `run` script runner, so a script line has the exact same
// semantics as an interactive CLI invocation.
func (c *cli) dispatch(cmd string, args []string) int {
	switch cmd {
	case "-h", "--help", "help":
		c.help(c.stdout)
		return exitOK
	case "ls":
		return c.cmdLs(args)
	case "cat":
		return c.cmdCat(args)
	case "new":
		return c.cmdNew(args)
	case "search":
		return c.cmdSearch(args)
	case "outline":
		return c.cmdOutline(args)
	case "recent":
		return c.cmdRecent(args)
	case "backlinks":
		return c.cmdBacklinks(args)
	case "tags":
		return c.cmdTags(args)
	case "props":
		return c.cmdPropsSub(args)
	case "mv":
		return c.cmdMv(args)
	case "rm":
		return c.cmdRm(args)
	case "trash":
		return c.cmdTrash(args)
	case "export":
		return c.cmdExport(args)
	case "version":
		return c.cmdVersion(args)
	case "open":
		return c.cmdOpen(args)
	case "table":
		return c.cmdTable(args)
	case "migrate":
		return c.cmdMigrate(args)
	case "mcp":
		return c.cmdMcp(args)
	case "agent":
		return c.cmdAgent(args)
	case "attachments":
		return c.cmdAttachments(args)
	case "import":
		return c.cmdImport(args)
	case "font":
		return c.cmdFont(args)
	case "plugin":
		return c.cmdPlugin(args)
	case "backup":
		return c.cmdBackup(args)
	case "template":
		return c.cmdTemplate(args)
	case "prefs":
		return c.cmdPrefs(args)
	case "theme":
		return c.cmdTheme(args)
	case "comment":
		return c.cmdComment(args)
	case "autostart":
		return c.cmdAutostart(args)
	case "datatable":
		return c.cmdDatatable(args)
	case "privacy":
		return c.cmdPrivacy(args)
	case "update":
		return c.cmdUpdate(args)
	case "crash":
		return c.cmdCrash(args)

	// 0.3.0 read-only commands
	case "blocks":
		return c.cmdBlocks(args)
	case "links":
		return c.cmdLinks(args)
	case "path":
		return c.cmdPath(args)
	case "info":
		return c.cmdInfo(args)
	case "check":
		return c.cmdCheck(args)
	// 0.3.0 write commands (default dry-run, --apply writes)
	case "insert":
		return c.cmdInsert(args)
	case "replace":
		return c.cmdReplace(args)
	case "delete":
		return c.cmdDelete(args)
	case "move":
		return c.cmdMove(args)
	case "set":
		return c.cmdSet(args)
	case "rename":
		return c.cmdRename(args)
	case "duplicate":
		return c.cmdDuplicate(args)
	case "pin":
		return c.cmdPin(args)
	case "unpin":
		return c.cmdUnpin(args)
	case "mkdir":
		return c.cmdMkdir(args)
	// 0.3.0 formatting / replacement
	case "format":
		return c.cmdFormat(args)
	case "replace-text":
		return c.cmdReplaceText(args)
	case "normalize":
		return c.cmdNormalize(args)
	case "guide":
		return c.cmdGuide(args)
	case "run":
		return c.cmdRun(args)
	default:
		fmt.Fprintln(c.stderr, i18n.In(c.locale, "cli.errUnknownCommand", map[string]any{"Command": cmd}))
		c.help(c.stderr)
		return exitUsage
	}
}

// extractGlobals pulls the global flags out of argv. The flags may appear
// before or after the subcommand, like common CLIs. --library/-L names the
// library directory; GEDIT_LIBRARY is the environment fallback; --json
// switches every command to machine-readable output.
func extractGlobals(argv []string, stderr io.Writer) (lib, langFlag string, asJSON bool, rest []string, code int) {
	lib = os.Getenv("GEDIT_LIBRARY")
	code = exitOK
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		switch {
		case a == "--library" || a == "-L":
			if i+1 >= len(argv) {
				locale := i18n.ResolveEnv("", "")
				fmt.Fprintln(stderr, i18n.In(locale, "cli.errMissingLibrary"))
				return "", "", false, nil, exitUsage
			}
			lib = argv[i+1]
			i++
		case strings.HasPrefix(a, "--library="):
			lib = strings.TrimPrefix(a, "--library=")
		case a == "--lang":
			if i+1 < len(argv) {
				langFlag = argv[i+1]
				i++
			}
		case strings.HasPrefix(a, "--lang="):
			langFlag = strings.TrimPrefix(a, "--lang=")
		case a == "--json":
			asJSON = true
		default:
			rest = append(rest, a)
		}
	}
	return lib, langFlag, asJSON, rest, code
}

// defaultLibrary picks ~/Documents/Gedit when it exists, then a Quiet
// library, otherwise the current working directory.
func defaultLibrary() string {
	if home, err := os.UserHomeDir(); err == nil {
		for _, name := range []string{"Gedit", "Quiet Notes", "Quiet.md"} {
			p := filepath.Join(home, "Documents", name)
			if info, err := os.Stat(p); err == nil && info.IsDir() {
				return p
			}
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return cwd
}

// help prints the localized top-level command help.
func (c *cli) help(w io.Writer) {
	fmt.Fprint(w, i18n.In(c.locale, "cli.help"))
	fmt.Fprintln(w)
}
