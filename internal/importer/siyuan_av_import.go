package importer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gexiaosen/gedit/internal/datatable"
)

// DataTableRef is one database the SiYuan import turned into a Gedit table.
type DataTableRef struct {
	Rel     string `json:"rel"`
	Name    string `json:"name"`
	Rows    int    `json:"rows"`
	Columns int    `json:"columns"`
	Backend string `json:"backend"`
}

// placeSiyuanDatabases loads every attribute-view database under the SiYuan
// workspace, resolves its columns and rows, and writes one Gedit datatable
// per database into the destination library. When apply is false only the
// plan (destination relative paths, row and column counts) is filled into
// the report; nothing is written.
func placeSiyuanDatabases(srcRoot, dataRoot, dstRoot string, docPlans []siyuanDoc, rep *SiyuanReport, apply bool) error {
	raws, missing, err := loadAvRaws(srcRoot, dataRoot)
	if err != nil {
		return err
	}
	rep.MissingAVs = append(rep.MissingAVs, missing...)
	if len(raws) == 0 {
		return nil
	}

	// Document block id → imported title, so block and relation cells resolve
	// to a readable name instead of a raw SiYuan id.
	docTitle := map[string]string{}
	for _, d := range docPlans {
		if d.blockID != "" && d.title != "" {
			docTitle[d.blockID] = d.title
		}
	}
	title := func(id string) string { return docTitle[id] }

	folder := ""
	if len(docPlans) > 0 {
		if dir := filepath.Dir(docPlans[0].destRel); dir != "." && dir != "" {
			folder = dir
		}
	}

	degraded := map[string]bool{}
	for id, raw := range raws {
		av := raw.materialize(title)
		for k := range av.degraded {
			degraded[k] = true
		}

		fields := make([]datatable.Field, len(av.Columns))
		for i, c := range av.Columns {
			fields[i] = datatable.Field{Name: c.Name, Type: c.Gedit, Options: c.Options}
		}

		name := strings.TrimSpace(av.Name)
		if name == "" {
			name = "数据库 " + id
		}
		rel := filepath.ToSlash(filepath.Join(folder, sanitizeRel(name)+".csv"))
		if apply {
			final, err := uniquePath(filepath.Join(dstRoot, rel))
			if err != nil {
				rep.Failed = append(rep.Failed, SiyuanFailure{Rel: rel, Error: err.Error()})
				continue
			}
			rel, _ = filepath.Rel(dstRoot, final)
			rel = filepath.ToSlash(rel)
			if _, err := datatable.Create(dstRoot, rel, fields, av.Rows, datatable.BackendSQLite); err != nil {
				rep.Failed = append(rep.Failed, SiyuanFailure{Rel: rel, Error: err.Error()})
				continue
			}
		}
		rep.DataTables = append(rep.DataTables, DataTableRef{
			Rel: rel, Name: av.Name, Rows: len(av.Rows), Columns: len(av.Columns),
			Backend: string(datatable.BackendSQLite),
		})
		_ = id
	}

	for k := range degraded {
		rep.DegradedFields = append(rep.DegradedFields, k)
	}
	sort.Strings(rep.DegradedFields)
	sort.Slice(rep.DataTables, func(i, j int) bool { return rep.DataTables[i].Rel < rep.DataTables[j].Rel })
	return nil
}

// loadAvRaws reads every storage/av/<id>.json under the workspace, following
// relation references to related databases transitively. The second return
// lists referenced databases whose file could not be read.
func loadAvRaws(srcRoot, dataRoot string) (map[string]*avRaw, []string, error) {
	out := map[string]*avRaw{}
	var missing []string
	queue := []string{}
	for _, dir := range findAvDirs(srcRoot, dataRoot) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, nil, err
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			id := strings.TrimSuffix(e.Name(), ".json")
			raw, err := readAvFile(filepath.Join(dir, e.Name()), "")
			if err != nil {
				missing = append(missing, id)
				continue
			}
			out[id] = raw
			queue = append(queue, raw.related...)
		}
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if _, ok := out[id]; ok {
			continue
		}
		path := findAvFile(dataRoot, id)
		if path == "" {
			missing = append(missing, id)
			continue
		}
		raw, err := readAvFile(path, "")
		if err != nil {
			missing = append(missing, id)
			continue
		}
		out[id] = raw
		queue = append(queue, raw.related...)
	}
	sort.Strings(missing)
	return out, missing, nil
}

func findAvFile(dataRoot, id string) string {
	for _, dir := range findAvDirs("", dataRoot) {
		p := filepath.Join(dir, id+".json")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// readSyDocIdentity returns the document block id and its title from a .sy
// block array, for the av cell title resolver.
func readSyDocIdentity(data []byte) (id, title string) {
	var arr []map[string]any
	if err := json.Unmarshal(data, &arr); err != nil || len(arr) == 0 {
		return "", ""
	}
	doc := arr[0]
	id = strOr(doc["ID"])
	if props, ok := doc["Properties"].(map[string]any); ok {
		title = strOr(props["title"])
	}
	return id, title
}
