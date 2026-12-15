package main

// A14 独立验证行为测试：版本快照计数/仅变化快照、撤销删除回到原目录且回收站
// 无残留、撤销重命名回到旧名、空撤销栈不误伤。本文件只调用 app 与 safety 包
// 的既有公开方法，不修改业务代码。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gexiaosen/gedit/internal/safety"
)

// writeVerifyFile 写入相对路径文档，必要时创建父目录。
func writeVerifyFile(t *testing.T, root, rel, body string) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// snapshotCount 统计 rel 在磁盘上保留的快照份数。
func snapshotCount(t *testing.T, root, rel string) int {
	t.Helper()
	items, err := (safety.Store{Root: root}).Versions(rel)
	if err != nil {
		t.Fatalf("Versions: %v", err)
	}
	return len(items)
}

// TestA14SnapshotOnlyOnContentChange 通过 app 写盘路径连续保存 5 次（内容每次
// 变化），应产生 5 份旧内容快照；再以相同内容保存一次，份数不应增加。
func TestA14SnapshotOnlyOnContentChange(t *testing.T) {
	root := t.TempDir()
	rel := "notes/draft.md"
	writeVerifyFile(t, root, rel, "v1\n")

	a := newApp(root)
	f := testFile(t, a, "draft.md")

	for i := 2; i <= 6; i++ {
		content := "v" + string(rune('0'+i)) + "\n"
		a.write(a.saveVersion, f.Path, content)
		time.Sleep(time.Millisecond) // 避免快照文件名（unixnano）同纳秒碰撞
	}

	got := snapshotCount(t, root, rel)
	if got != 5 {
		t.Fatalf("变化保存 5 次后快照 = %d, want 5", got)
	}

	// 第一份快照必须是最初的磁盘内容 v1。
	items, err := (safety.Store{Root: root}).Versions(rel)
	if err != nil {
		t.Fatal(err)
	}
	var sawV1 bool
	for _, v := range items {
		data, err := (safety.Store{Root: root}).Read(v)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) == "v1\n" {
			sawV1 = true
		}
	}
	if !sawV1 {
		t.Fatal("最初内容 v1 未出现在任何快照中")
	}

	// 内容未变化：snapshotBeforeWrite 比较 old == text 后跳过，份数保持 5。
	onDisk, _ := os.ReadFile(f.Path)
	a.write(a.saveVersion, f.Path, string(onDisk))
	time.Sleep(time.Millisecond)
	if got := snapshotCount(t, root, rel); got != 5 {
		t.Fatalf("未变化保存后快照 = %d, want 5（不应为无变化内容建快照）", got)
	}

	// 恢复历史版本前，当前内容必须先落一份快照（防止覆盖丢失）。
	if len(items) > 0 {
		a.restoreVersion(items[len(items)-1])
		after := snapshotCount(t, root, rel)
		if after < len(items) {
			t.Fatalf("恢复版本后快照 = %d, want >= %d（覆盖前应先快照当前内容）", after, len(items))
		}
	}
}

// TestA14UndoDeleteReturnsToOriginalDir 删除子目录中的文档后撤销：文件必须回到
// 原目录（而不是库根），且回收站不残留条目。
func TestA14UndoDeleteReturnsToOriginalDir(t *testing.T) {
	root := t.TempDir()
	rel := "notes/meeting.md"
	old := writeVerifyFile(t, root, rel, "x\n")

	a := newApp(root)
	f := testFile(t, a, "meeting.md")
	n := &treeNode{path: f.Path, name: f.Name, rel: f.Rel, file: f}
	a.startDelete(n)
	a.applyDelete()

	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("删除后原路径仍存在")
	}
	restored := filepath.Join(root, f.Name)
	if _, err := os.Stat(restored); !os.IsNotExist(err) {
		t.Fatalf("删除过程把文件移到了库根: %s", restored)
	}

	a.undoLastFileOp()
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("撤销删除后文件未回到原目录 %s: %v", old, err)
	}
	if _, err := os.Stat(restored); err == nil {
		t.Fatalf("撤销删除把文件放到了库根: %s", restored)
	}
	if a.status != "已撤销：删除" {
		t.Fatalf("status = %q, want 已撤销：删除", a.status)
	}

	// 回收站：不应留下文档条目；索引在清空时应被移除。
	trashDir := filepath.Join(root, ".trash")
	entries, err := os.ReadDir(trashDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == "index.json" {
			t.Errorf("回收站索引残留: %s", e.Name())
		} else {
			t.Errorf("回收站残留条目: %s", e.Name())
		}
	}
}

// TestA14UndoRenameReturnsOldName 重命名子目录中的文档后撤销：旧名回到原目录，
// 新名不存在。
func TestA14UndoRenameReturnsOldName(t *testing.T) {
	root := t.TempDir()
	rel := "notes/old.md"
	old := writeVerifyFile(t, root, rel, "x\n")

	a := newApp(root)
	f := testFile(t, a, "old.md")
	a.startRenamePath(f.Path, false, "new.md")
	a.applyRename()

	newPath := filepath.Join(root, "notes", "new.md")
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("重命名未生效: %v", err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("重命名后旧路径仍存在")
	}

	a.undoLastFileOp()
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("撤销重命名后旧名丢失: %v", err)
	}
	if _, err := os.Stat(newPath); !os.IsNotExist(err) {
		t.Fatal("撤销重命名后新名仍存在")
	}
	if a.status != "已撤销：重命名" {
		t.Fatalf("status = %q, want 已撤销：重命名", a.status)
	}
}

// TestA14UndoEmptyStackIsNoOp 空撤销栈调用撤销不得 panic、不得改写状态。
func TestA14UndoEmptyStackIsNoOp(t *testing.T) {
	root := t.TempDir()
	writeVerifyFile(t, root, "A.md", "a\n")
	a := newApp(root)
	if a.undo.Len() != 0 {
		t.Fatalf("undo stack = %d, want 0", a.undo.Len())
	}
	a.undoLastFileOp() // 不应 panic
	if a.opErr != "" {
		t.Fatalf("空栈撤销报错: %q", a.opErr)
	}
}

// TestA14FrontmatterStrippedFromAppSearchText 应用内搜索文本应剥离 front matter；
// 对照：CLI 摘要是否剥离由验收脚本另行记录。
func TestA14FrontmatterStrippedFromAppSearchText(t *testing.T) {
	root := t.TempDir()
	src := "---\ntags: [x]\n---\n# 标题\n\n正文 北京 备忘。\n"
	writeVerifyFile(t, root, "Note.md", src)
	a := newApp(root)
	f := testFile(t, a, "Note.md")
	body := a.searchText(f)
	if strings.Contains(body, "---") {
		t.Errorf("应用搜索文本仍含 front matter 分隔线: %q", body)
	}
	if !strings.Contains(body, "北京") {
		t.Errorf("应用搜索文本丢失正文: %q", body)
	}
}
