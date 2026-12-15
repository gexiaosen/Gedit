// Package migrate inspects a library written by an earlier build and
// produces a per-item migration plan. Applying the plan rewrites legacy
// state files atomically, after copying every affected file into a backup
// directory under the library's .gedit folder.
//
// The package reads and writes plain JSON and snapshot filenames; it does
// not change document content, and it never deletes the backup.
package migrate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/prefs"
	"github.com/gexiaosen/gedit/internal/safety"
	trashpkg "github.com/gexiaosen/gedit/internal/trash"
)

// Item is one migration check reported to the CLI. Needs marks whether the
// library actually holds a legacy shape; clean items are listed so the
// report covers every supported state file.
type Item struct {
	ID          string `json:"id"`
	Path        string `json:"path"`
	Kind        string `json:"kind"`
	Detail      string `json:"detail"`
	Needs       bool   `json:"needsMigration"`
	backupFiles []string
	applySteps  []func() error
}

// Report is the plan (Applied=false) or the result of Apply (Applied=true,
// BackupDir set when anything was touched).
type Report struct {
	Root      string `json:"root"`
	Applied   bool   `json:"applied"`
	BackupDir string `json:"backupDir,omitempty"`
	Changed   int    `json:"changed"`
	Items     []Item `json:"items"`
}

// legacy snapshot extensions earlier builds used beside the current
// `<unixnano>.snap` snapshots.
var legacySnapExts = []string{"quiet", "xml", "dat", "snapshot"}

// settingsFields are the keys the current settings file persists. An older
// file that predates a newer field keeps the field's default on load; Apply
// writes the completed file so the on-disk shape matches the current app.
var settingsFields = []string{
	"theme", "fontSize", "lineHeight", "pageWidth", "typewriter",
	"paragraphFocus", "versionRetention", "versionMinIntervalSec",
	"trashRetentionDays", "author",
}

func relPath(root, abs string) string {
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return abs
	}
	return filepath.ToSlash(rel)
}

// inspect builds the migration items and their apply steps for root. A
// missing legacy file reports a clean item; an unreadable or corrupt file
// is skipped rather than treated as a migration failure.
func inspect(root string) ([]Item, error) {
	var items []Item

	if item, err := inspectTrash(root); err != nil {
		return nil, err
	} else {
		items = append(items, item)
	}
	if item, err := inspectVersions(root); err != nil {
		return nil, err
	} else {
		items = append(items, item)
	}
	if item, err := inspectSession(root); err != nil {
		return nil, err
	} else {
		items = append(items, item)
	}
	if item, err := inspectDatatableMeta(root); err != nil {
		return nil, err
	} else {
		items = append(items, item)
	}
	if item, err := inspectSettings(root); err != nil {
		return nil, err
	} else {
		items = append(items, item)
	}
	return items, nil
}

// Plan reports the current legacy-state checks without touching the library.
func Plan(root string) (*Report, error) {
	items, err := inspect(root)
	if err != nil {
		return nil, err
	}
	return &Report{Root: root, Items: items}, nil
}

// Apply creates a backup directory, copies every file about to be changed
// into it, then runs the atomic rewrites and snapshot renames. A second
// Plan on the same library reports every item clean.
func Apply(root string) (*Report, error) {
	items, err := inspect(root)
	if err != nil {
		return nil, err
	}
	var needed []Item
	changed := 0
	for i := range items {
		if items[i].Needs {
			needed = append(needed, items[i])
			changed++
		}
	}
	if len(needed) == 0 {
		return &Report{Root: root, Items: items, Changed: 0}, nil
	}

	backupDir := filepath.Join(root, ".gedit",
		"migrate-backup-"+time.Now().Format("20060102-150405.000000"))
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建备份目录: %w", err)
	}

	for _, item := range needed {
		for _, rel := range item.backupFiles {
			src := filepath.Join(root, filepath.FromSlash(rel))
			data, err := os.ReadFile(src)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("备份 %s: %w", rel, err)
			}
			dst := filepath.Join(backupDir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(dst, data, 0o644); err != nil {
				return nil, fmt.Errorf("写入备份 %s: %w", rel, err)
			}
		}
	}

	for _, item := range needed {
		for _, step := range item.applySteps {
			if err := step(); err != nil {
				return nil, fmt.Errorf("迁移 %s: %w", item.ID, err)
			}
		}
	}

	manifest := map[string]any{
		"createdAt": time.Now().UTC().Format(time.RFC3339),
		"root":      root,
		"items":     itemIDs(needed),
	}
	if data, err := json.MarshalIndent(manifest, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(backupDir, "report.json"), append(data, '\n'), 0o644)
	}

	return &Report{Root: root, Applied: true, BackupDir: relPath(root, backupDir), Items: items, Changed: changed}, nil
}

func itemIDs(items []Item) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

// ---- trash index ----

type legacyTrashEntry struct {
	TrashName string     `json:"trash_name"`
	Name      string     `json:"name"`
	Original  string     `json:"original"`
	Dir       *bool      `json:"dir"`
	DeletedAt *time.Time `json:"deleted_at"`
}

func inspectTrash(root string) (Item, error) {
	idxPath := trashpkg.IndexPath(root)
	item := Item{ID: "trash-index", Path: relPath(root, idxPath), Kind: "trash-index",
		Detail: "回收站索引字段完整性"}

	data, err := os.ReadFile(idxPath)
	if errors.Is(err, os.ErrNotExist) {
		item.Detail = "无回收站索引，无需迁移"
		return item, nil
	}
	if err != nil {
		item.Detail = fmt.Sprintf("索引不可读，跳过: %v", err)
		return item, nil
	}
	var legacy []legacyTrashEntry
	if json.Unmarshal(data, &legacy) != nil {
		item.Detail = "索引 JSON 无法解析，跳过"
		return item, nil
	}

	missing := 0
	entries := make([]trashpkg.Entry, 0, len(legacy))
	for _, e := range legacy {
		original := strings.TrimSpace(e.Original)
		legacyRecord := original == "" || e.DeletedAt == nil || e.Dir == nil
		if legacyRecord {
			missing++
		}
		if original == "" {
			original = strings.TrimSpace(e.Name)
		}
		dir := false
		if e.Dir != nil {
			dir = *e.Dir
		}
		deletedAt := time.Time{}
		if e.DeletedAt != nil {
			deletedAt = *e.DeletedAt
		}
		entries = append(entries, trashpkg.Entry{
			TrashName: e.TrashName,
			Name:      e.Name,
			Original:  original,
			Dir:       dir,
			DeletedAt: deletedAt,
		})
	}

	if missing == 0 {
		item.Detail = "索引字段完整"
		return item, nil
	}
	item.Needs = true
	item.Detail = fmt.Sprintf("有 %d 条记录缺少 original / deleted_at / dir 字段，补默认值后重写索引", missing)
	item.backupFiles = []string{relPath(root, idxPath)}
	item.applySteps = []func() error{
		func() error { return trashpkg.Save(root, entries) },
	}
	return item, nil
}

// ---- version snapshot naming ----

func inspectVersions(root string) (Item, error) {
	vdir := filepath.Join(root, ".gedit", "versions")
	item := Item{ID: "versions-naming", Path: relPath(root, vdir), Kind: "versions-naming",
		Detail: "快照文件命名（<unixnano>.snap 与 <unixnano>.name）"}

	renames := map[string]string{} // legacy abs → current abs
	var sidecars []string
	err := filepath.WalkDir(vdir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		name := d.Name()
		for _, ext := range legacySnapExts {
			suffix := "." + ext
			if strings.HasSuffix(name, suffix+".name") {
				base := strings.TrimSuffix(name, suffix+".name")
				renames[path] = filepath.Join(filepath.Dir(path), base+".name")
				sidecars = append(sidecars, path)
				return nil
			}
			if strings.HasSuffix(name, suffix) {
				base := strings.TrimSuffix(name, suffix)
				if _, perr := strconv.ParseInt(base, 10, 64); perr != nil {
					continue
				}
				renames[path] = filepath.Join(filepath.Dir(path), base+".snap")
				return nil
			}
		}
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		item.Detail = "无版本快照目录，无需迁移"
		return item, nil
	}
	if err != nil {
		return item, fmt.Errorf("扫描快照目录: %w", err)
	}

	if len(renames) == 0 {
		item.Detail = "快照命名已是当前格式"
		return item, nil
	}
	item.Needs = true
	item.Detail = fmt.Sprintf("发现 %d 个旧命名快照/标签文件，重命名为 .snap / .name", len(renames))
	for old := range renames {
		item.backupFiles = append(item.backupFiles, relPath(root, old))
	}
	sort.Strings(item.backupFiles)
	item.applySteps = []func() error{
		func() error {
			for oldPath, newPath := range renames {
				if _, err := os.Stat(newPath); err == nil {
					continue
				}
				if err := os.Rename(oldPath, newPath); err != nil {
					return fmt.Errorf("重命名 %s: %w", relPath(root, oldPath), err)
				}
			}
			return nil
		},
	}
	return item, nil
}

// ---- session legacy single-window format ----

func inspectSession(root string) (Item, error) {
	sessPath := filepath.Join(root, ".gedit", "session.json")
	item := Item{ID: "session-legacy", Path: relPath(root, sessPath), Kind: "session-legacy",
		Detail: "会话文件格式（当前为 tabs + active 结构）"}

	data, err := os.ReadFile(sessPath)
	if errors.Is(err, os.ErrNotExist) {
		item.Detail = "无会话文件，无需迁移"
		return item, nil
	}
	if err != nil {
		item.Detail = fmt.Sprintf("会话文件不可读，跳过: %v", err)
		return item, nil
	}

	// Oldest builds stored the open document as a bare JSON string.
	var bare string
	if json.Unmarshal(data, &bare) == nil && bare != "" {
		return sessionLegacyItem(item, root, sessPath, bare), nil
	}

	var raw map[string]any
	if json.Unmarshal(data, &raw) != nil {
		item.Detail = "会话 JSON 无法解析，跳过"
		return item, nil
	}

	legacyKey := ""
	for _, key := range []string{"document", "open", "path"} {
		if v, ok := raw[key].(string); ok && v != "" {
			legacyKey = key
			break
		}
	}
	if v, ok := raw["tabs"].(string); ok && v != "" {
		return sessionLegacyItem(item, root, sessPath, v), nil
	}
	if legacyKey == "" {
		item.Detail = "会话已是当前格式"
		return item, nil
	}
	oldPath := raw[legacyKey].(string)
	return sessionLegacyItem(item, root, sessPath, oldPath), nil
}

func sessionLegacyItem(item Item, root, sessPath, oldPath string) Item {
	item.Needs = true
	item.Detail = fmt.Sprintf("旧单窗会话格式（活动文档 %q），转换为 tabs 结构", oldPath)
	item.backupFiles = []string{relPath(root, sessPath)}
	state := map[string]any{
		"tabs":   []map[string]any{{"path": oldPath, "pinned": false}},
		"active": oldPath,
		"recent": []string{},
	}
	data, _ := json.MarshalIndent(state, "", "  ")
	data = append(data, '\n')
	item.applySteps = []func() error{
		func() error { return safety.WriteFileAtomic(sessPath, data) },
	}
	return item
}

// ---- datatable metadata ----

func inspectDatatableMeta(root string) (Item, error) {
	metaDir := filepath.Join(root, ".gedit", "datatable")
	item := Item{ID: "datatable-meta", Path: relPath(root, metaDir), Kind: "datatable-meta",
		Detail: "数据表元数据格式（fields 对象数组 + sortColumn 名称）"}

	entries, err := os.ReadDir(metaDir)
	if errors.Is(err, os.ErrNotExist) {
		item.Detail = "无数据表元数据目录，无需迁移"
		return item, nil
	}
	if err != nil {
		item.Detail = fmt.Sprintf("元数据目录不可读，跳过: %v", err)
		return item, nil
	}

	var targets []string
	var backups []string
	var steps []func() error
	legacyCount := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		path := filepath.Join(metaDir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var raw map[string]any
		if json.Unmarshal(data, &raw) != nil {
			continue
		}
		why := legacyMetaWhy(raw)
		if why == "" {
			continue
		}
		legacyCount++
		targets = append(targets, e.Name())
		backups = append(backups, relPath(root, path))
		normalized := normalizeMeta(raw)
		out, _ := json.MarshalIndent(normalized, "", "  ")
		out = append(out, '\n')
		steps = append(steps, func() error { return safety.WriteFileAtomic(path, out) })
	}

	if legacyCount == 0 {
		item.Detail = "数据表元数据已是当前格式"
		return item, nil
	}
	item.Needs = true
	item.Detail = fmt.Sprintf("%d 个旧版数据表元数据（%s），规范化为当前 fields/sortColumn 结构",
		legacyCount, strings.Join(targets, ", "))
	item.backupFiles = backups
	item.applySteps = steps
	return item, nil
}

// legacyMetaWhy reports why a metadata file predates the current format,
// and "" when it already matches.
func legacyMetaWhy(raw map[string]any) string {
	if _, ok := raw["columns"]; ok {
		return "columns 旧字段"
	}
	if _, ok := raw["sortCol"]; ok {
		return "sortCol 旧排序字段"
	}
	if fields, ok := raw["fields"].([]any); ok {
		for _, f := range fields {
			if _, isMap := f.(map[string]any); !isMap {
				return "fields 为旧字符串列表"
			}
		}
	}
	if v, ok := raw["version"].(float64); ok && int(v) != 1 {
		return fmt.Sprintf("version=%d 非当前 v1", int(v))
	}
	return ""
}

func normalizeMeta(raw map[string]any) map[string]any {
	fieldsOut := []any{}
	if columns, ok := raw["columns"].([]any); ok {
		for _, c := range columns {
			fieldsOut = append(fieldsOut, map[string]any{
				"name": fmt.Sprint(c), "type": "text",
			})
		}
	} else if fields, ok := raw["fields"].([]any); ok {
		for _, f := range fields {
			if m, isMap := f.(map[string]any); isMap {
				fieldsOut = append(fieldsOut, m)
			} else {
				fieldsOut = append(fieldsOut, map[string]any{
					"name": fmt.Sprint(f), "type": "text",
				})
			}
		}
	}
	sortColumn := ""
	if sc, ok := raw["sortColumn"].(string); ok {
		sortColumn = sc
	}
	sortDesc := false
	if sd, ok := raw["sortDesc"].(bool); ok {
		sortDesc = sd
	}
	return map[string]any{
		"version":    1,
		"fields":     fieldsOut,
		"sortColumn": sortColumn,
		"sortDesc":   sortDesc,
	}
}

// ---- settings missing fields ----

func inspectSettings(root string) (Item, error) {
	path := prefs.Path(root)
	item := Item{ID: "settings-fields", Path: relPath(root, path), Kind: "settings-fields",
		Detail: "设置文件新字段补全"}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		item.Detail = "无 settings.json，默认值在加载时生效，无需迁移"
		return item, nil
	}
	if err != nil {
		item.Detail = fmt.Sprintf("设置文件不可读，跳过: %v", err)
		return item, nil
	}
	var raw map[string]any
	if json.Unmarshal(data, &raw) != nil {
		item.Detail = "设置 JSON 无法解析，跳过"
		return item, nil
	}

	var missing []string
	for _, key := range settingsFields {
		if _, ok := raw[key]; !ok {
			missing = append(missing, key)
		}
	}
	if len(missing) == 0 {
		item.Detail = "设置字段完整"
		return item, nil
	}
	item.Needs = true
	item.Detail = fmt.Sprintf("缺少 %d 个新字段（%s），用默认值补全后原子重写", len(missing), strings.Join(missing, ", "))
	item.backupFiles = []string{relPath(root, path)}
	item.applySteps = []func() error{
		func() error {
			st := prefs.Load(root)
			return st.Save(root)
		},
	}
	return item, nil
}
