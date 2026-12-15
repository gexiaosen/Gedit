package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// scriptResult is one executed DSL line, captured for the --json report.
type scriptResult struct {
	Line    int    `json:"line"`
	Command string `json:"command"`
	Exit    int    `json:"exit"`
	DryRun  bool   `json:"dry_run,omitempty"`
	Stdout  string `json:"stdout,omitempty"`
	Stderr  string `json:"stderr,omitempty"`
}

// varRe expands $name and ${name} in a token.
var varRe = regexp.MustCompile(`\$\{([^}]+)\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// assignRe matches `$name = value` (and an optional leading "set").
var assignRe = regexp.MustCompile(`^\$?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$`)

// cmdRun executes a restricted Gedit CLI DSL script. The DSL is deliberately
// not a shell and not JavaScript: each non-comment line invokes one gedit
// subcommand through the same dispatch as the interactive CLI, so scripts
// inherit dry-run/apply, snapshot and atomic-write semantics.
func (c *cli) cmdRun(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.run"))
		return exitOK
	}
	fs := newFlagSet("run", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.run")) })
	apply := fs.Bool("apply", false, "把 --apply 传给未显式指定开关的写命令（默认整体 dry-run）")
	dryRun := fs.Bool("dry-run", false, "强制所有写命令 dry-run（默认行为）")
	if err := fs.Parse(reorderArgs(argv, []string{"apply", "dry-run"}, nil)); err != nil {
		return c.failUsage("解析 run 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("run 需要一个脚本文件（.md / .txt / .gedit）")
	}
	if *apply && *dryRun {
		return c.failUsage("--apply 与 --dry-run 不能同时指定")
	}

	data, err := os.ReadFile(args[0])
	if err != nil {
		return c.failBusiness("读取脚本失败: %v", err)
	}
	forceApply := *apply && !*dryRun
	forceDry := !forceApply

	vars := map[string]string{}
	results := []scriptResult{}
	failed := false

	for i, raw := range strings.Split(string(data), "\n") {
		line := i + 1
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "#!") {
			return c.failUsage("第 %d 行：脚本 DSL 不支持 shebang / shell 解释器", line)
		}
		if strings.HasPrefix(trimmed, "#") {
			continue
		}

		// Assignment: $name = value (optionally written `set name = value`).
		rest := trimmed
		if strings.HasPrefix(rest, "set ") {
			rest = strings.TrimSpace(rest[3:])
		}
		if m := assignRe.FindStringSubmatch(rest); m != nil && !strings.Contains(m[1], " ") {
			name := m[1]
			value := expandVars(strings.Trim(m[2], "\"'"), vars)
			vars[name] = value
			results = append(results, scriptResult{Line: line, Command: "set " + name, Exit: exitOK})
			continue
		}

		tokens, err := tokenize(expandVars(trimmed, vars))
		if err != nil {
			return c.failUsage("第 %d 行: %v", line, err)
		}
		if len(tokens) == 0 {
			continue
		}
		if tokens[0] == "run" {
			results = append(results, scriptResult{Line: line, Command: "run", Exit: exitUsage, Stderr: "脚本不允许递归调用 run"})
			failed = true
			break
		}

		inner := propagateFlags(tokens[1:], forceApply, forceDry)
		code, out, errOut := c.runInner(append([]string{tokens[0]}, inner...))
		results = append(results, scriptResult{
			Line:    line,
			Command: tokens[0],
			Exit:    code,
			DryRun:  forceDry,
			Stdout:  strings.TrimSpace(out),
			Stderr:  strings.TrimSpace(errOut),
		})
		if code != exitOK {
			failed = true
		}
	}

	c.emit(map[string]any{"script": args[0], "results": results, "ok": !failed})
	if !c.json {
		for _, r := range results {
			verb := "预览"
			if !r.DryRun {
				verb = "执行"
			}
			fmt.Fprintf(c.stdout, "行%d %s: %s（%s，退出 %d）\n", r.Line, r.Command, verb, strings.ToLower(strconv.Itoa(r.Exit)), r.Exit)
			if r.Stdout != "" {
				for _, l := range strings.Split(r.Stdout, "\n") {
					fmt.Fprintf(c.stdout, "  %s\n", l)
				}
			}
		}
		if failed {
			fmt.Fprintln(c.stdout, "脚本存在失败步骤。")
			return exitBusiness
		}
		fmt.Fprintln(c.stdout, "脚本完成。")
	}
	if failed {
		return exitBusiness
	}
	return exitOK
}

// runInner executes one subcommand against a buffered CLI so the script can
// capture stdout / stderr without leaking inner text into the report.
func (c *cli) runInner(argv []string) (int, string, string) {
	var out, errOut bytes.Buffer
	sub := &cli{root: c.root, json: false, locale: c.locale, stdout: &out, stderr: &errOut}
	code := sub.dispatch(argv[0], argv[1:])
	return code, out.String(), errOut.String()
}

// boolScriptFlags are DSL flags that never take a value; everything else that
// starts with -- consumes the next token when hoisted ahead of positionals.
var boolScriptFlags = map[string]bool{
	"apply": true, "dry-run": true, "all": true, "regex": true,
	"overwrite": true, "yes": true, "permanent": true,
}

// propagateFlags forces the script-level dry-run/apply mode onto a line that
// did not name either flag, strips the conflicting one, and hoists flags ahead
// of positionals so flag parsing stops at the first positional argument.
func propagateFlags(args []string, forceApply, forceDry bool) []string {
	hasApply := false
	cleaned := make([]string, 0, len(args))
	for _, a := range args {
		switch a {
		case "--apply":
			hasApply = true
			if !forceDry {
				cleaned = append(cleaned, a)
			}
		case "--dry-run":
			// Never forwarded: read-only commands do not accept it, and
			// mutating commands default to dry-run.
		default:
			cleaned = append(cleaned, a)
		}
	}
	// Write commands default to dry-run, so the script only has to push
	// --apply when the whole script is applied; --dry-run is never forwarded
	// (read-only commands do not define it, and mutating commands default to
	// dry-run anyway).
	if forceApply && !hasApply {
		cleaned = append(cleaned, "--apply")
	}
	_ = forceDry

	var flags, positional []string
	for i := 0; i < len(cleaned); i++ {
		a := cleaned[i]
		if !strings.HasPrefix(a, "--") {
			positional = append(positional, a)
			continue
		}
		flags = append(flags, a)
		name := strings.TrimPrefix(a, "--")
		if !boolScriptFlags[name] && i+1 < len(cleaned) && !strings.HasPrefix(cleaned[i+1], "--") {
			flags = append(flags, cleaned[i+1])
			i++
		}
	}
	return append(flags, positional...)
}

func expandVars(token string, vars map[string]string) string {
	return varRe.ReplaceAllStringFunc(token, func(m string) string {
		parts := varRe.FindStringSubmatch(m)
		name := parts[1]
		if name == "" {
			name = parts[2]
		}
		return vars[name]
	})
}

// tokenize splits a DSL line on spaces, respecting single and double quotes.
func tokenize(s string) ([]string, error) {
	var tokens []string
	var cur strings.Builder
	inDouble, inSingle := false, false
	flush := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, cur.String())
			cur.Reset()
		}
	}
	for _, r := range s {
		switch {
		case r == '"' && !inSingle:
			inDouble = !inDouble
		case r == '\'' && !inDouble:
			inSingle = !inSingle
		case unicode.IsSpace(r) && !inDouble && !inSingle:
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	if inDouble || inSingle {
		return nil, fmt.Errorf("引号未闭合: %q", s)
	}
	return tokens, nil
}
