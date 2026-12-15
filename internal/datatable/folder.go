package datatable

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Folder data source column labels. A folder is opened as a read-only virtual
// table: one row per regular file, with its name, modification time, size and
// first line. It still sorts and filters through the regular table pipeline.
const (
	FolderColName      = "文件名"
	FolderColModTime   = "修改时间"
	FolderColSize      = "大小"
	FolderColFirstLine = "首行"
)

// maxFolderFirstLine caps the bytes copied into the first-line column so a
// huge single-line document does not bloat the virtual table.
const maxFolderFirstLine = 160

// LoadFolder reads the directory at rel under root and builds a read-only
// virtual table. Hidden files and directories (dot-prefixed, backup files
// starting with "~") are skipped; entries are sorted by file name.
func LoadFolder(root, rel string) (*Table, error) {
	abs := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("不是目录: " + rel)
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	type folderRow struct {
		name  string
		mod   string
		size  string
		first string
	}
	var rows []folderRow
	for _, e := range entries {
		if e.IsDir() || hiddenFolderEntry(e.Name()) {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		rows = append(rows, folderRow{
			name:  e.Name(),
			mod:   fi.ModTime().Format("2006-01-02 15:04"),
			size:  strconv.FormatInt(fi.Size(), 10),
			first: folderFirstLine(filepath.Join(abs, e.Name())),
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return strings.ToLower(rows[i].name) < strings.ToLower(rows[j].name)
	})
	tableRows := make([][]string, len(rows))
	for i, r := range rows {
		tableRows[i] = []string{r.name, r.mod, r.size, r.first}
	}
	fields := []Field{
		{Name: FolderColName, Type: TypeText},
		{Name: FolderColModTime, Type: TypeDate},
		{Name: FolderColSize, Type: TypeNumber},
		{Name: FolderColFirstLine, Type: TypeText},
	}
	t := &Table{Rel: rel, Fields: fields, Rows: tableRows, readOnly: true, cacheValid: true}
	return t, nil
}

func hiddenFolderEntry(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~")
}

// folderFirstLine returns the first non-empty line of a text file, trimmed
// to maxFolderFirstLine characters. Unreadable or binary files report a
// placeholder instead of failing the whole folder listing.
func folderFirstLine(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	buf := make([]byte, 4096)
	n, err := f.Read(buf)
	if err != nil && n == 0 {
		return ""
	}
	sample := buf[:n]
	for _, b := range sample {
		if b == 0 {
			return "(二进制文件)"
		}
	}
	text := strings.ReplaceAll(string(sample), "\r", "")
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[:i]
	}
	text = strings.TrimSpace(text)
	if len(text) > maxFolderFirstLine {
		text = text[:maxFolderFirstLine] + "…"
	}
	return text
}
