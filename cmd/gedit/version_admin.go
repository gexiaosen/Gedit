package main

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/gexiaosen/gedit/internal/safety"
)

// versionByIndex resolves the snapshot at index (0 = newest) for rel,
// returning the store, snapshot and exit code. On failure it has already
// printed the business error.
func (c *cli) versionByIndex(rel string, index int) (safety.Store, safety.Version, int) {
	store := safety.Store{Root: c.root}
	versions, err := store.Versions(rel)
	if err != nil {
		return store, safety.Version{}, c.failBusiness("读取版本快照失败: %v", err)
	}
	if index < 0 || index >= len(versions) {
		return store, safety.Version{}, c.failBusiness("版本序号超出范围: %d（共 %d 份）", index, len(versions))
	}
	return store, versions[index], exitOK
}

// versionLabel sets or clears the label of one snapshot. An empty --name
// clears the label, matching the GUI rename action.
func (c *cli) versionLabel(argv []string) int {
	fs := newFlagSet("version label", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.version")) })
	index := fs.Int("index", -1, "快照序号（0 为最新）")
	name := fs.String("name", "", "版本标签；留空清除标签")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"index", "name"})); err != nil {
		return c.failUsage("解析 version label 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 || *index < 0 {
		return c.failUsage("version label 需要 <相对路径> --index N [--name 标签]")
	}
	rel, code := c.docRel(args[0])
	if code != 0 {
		return code
	}
	store, v, code := c.versionByIndex(rel, *index)
	if code != 0 {
		return code
	}
	if err := store.SetName(v, *name); err != nil {
		return c.failBusiness("设置标签失败: %v", err)
	}
	if !c.json {
		fmt.Fprintln(c.stdout, rel)
	}
	c.emit(map[string]any{"rel": rel, "index": *index, "name": strings.TrimSpace(*name)})
	return exitOK
}

// versionDelete permanently removes one snapshot, its label and sidecar.
// The document itself and every other snapshot stay untouched.
func (c *cli) versionDelete(argv []string) int {
	fs := newFlagSet("version delete", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.version")) })
	index := fs.Int("index", -1, "快照序号（0 为最新）")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"index"})); err != nil {
		return c.failUsage("解析 version delete 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 || *index < 0 {
		return c.failUsage("version delete 需要 <相对路径> --index N")
	}
	rel, code := c.docRel(args[0])
	if code != 0 {
		return code
	}
	store, v, code := c.versionByIndex(rel, *index)
	if code != 0 {
		return code
	}
	if err := store.Delete(rel, v); err != nil {
		return c.failBusiness("删除快照失败: %v", err)
	}
	if !c.json {
		fmt.Fprintln(c.stdout, rel)
	}
	c.emit(map[string]any{"rel": rel, "index": *index, "deleted": filepath.Base(v.Path)})
	return exitOK
}

// versionCopy writes one snapshot into the library as a new document, leaving
// the snapshot and the current document untouched. --to names the target
// library-relative path; without it the copy sits beside the source with a
// "-copy" suffix and a snapshot timestamp.
func (c *cli) versionCopy(argv []string) int {
	fs := newFlagSet("version copy", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.version")) })
	index := fs.Int("index", -1, "快照序号（0 为最新）")
	to := fs.String("to", "", "副本的库内相对路径（可选）")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"index", "to"})); err != nil {
		return c.failUsage("解析 version copy 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 || *index < 0 {
		return c.failUsage("version copy 需要 <相对路径> --index N [--to 目标路径]")
	}
	rel, code := c.docRel(args[0])
	if code != 0 {
		return code
	}
	store, v, code := c.versionByIndex(rel, *index)
	if code != 0 {
		return code
	}
	target := strings.TrimSpace(*to)
	if target == "" {
		dir := filepath.Dir(rel)
		base := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
		stamp := v.At.Local().Format("20060102-150405")
		target = filepath.ToSlash(filepath.Join(dir, base+"-copy-"+stamp+filepath.Ext(rel)))
	}
	outRel, err := store.CopyToLibrary(v, target)
	if err != nil {
		return c.failBusiness("另存副本失败: %v", err)
	}
	if !c.json {
		fmt.Fprintln(c.stdout, outRel)
	}
	c.emit(map[string]any{"rel": rel, "index": *index, "copy": outRel})
	return exitOK
}
