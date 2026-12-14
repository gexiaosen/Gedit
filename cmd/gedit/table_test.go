package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTableListAndAddRow(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "表格/项目.csv", "项目,预算,完成\n\"首页, 改版\",12,true\n")

	code, out, err := runCLI(t, root, "table", "list", "表格/项目.csv")
	if code != 0 {
		t.Fatalf("table list: %s / %s", out, err)
	}
	if !strings.Contains(out, "项目") || !strings.Contains(out, "预算") {
		t.Fatalf("list output = %q", out)
	}

	code, jout, err := runCLI(t, root, "--json", "table", "list", "表格/项目.csv")
	if code != 0 {
		t.Fatalf("table list --json: %s / %s", jout, err)
	}
	var payload tableListOut
	if err := json.Unmarshal([]byte(jout), &payload); err != nil {
		t.Fatalf("json: %v", err)
	}
	if len(payload.Columns) != 3 || payload.Total != 1 || len(payload.Rows) != 1 {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.Columns[1].Type != "number" || payload.Columns[2].Type != "checkbox" {
		t.Fatalf("types = %+v", payload.Columns)
	}

	code, out, err = runCLI(t, root, "table", "add-row", "表格/项目.csv")
	if code != 0 {
		t.Fatalf("table add-row: %s / %s", out, err)
	}
	code, jout, _ = runCLI(t, root, "--json", "table", "list", "表格/项目.csv")
	if code != 0 {
		t.Fatalf("list after add-row: %s", jout)
	}
	var after tableListOut
	if err := json.Unmarshal([]byte(jout), &after); err != nil {
		t.Fatalf("json: %v", err)
	}
	if after.Total != 2 {
		t.Fatalf("rows after add-row = %d", after.Total)
	}
	if len(after.Rows[1]) != 3 {
		t.Fatalf("empty row width = %d", len(after.Rows[1]))
	}
}
