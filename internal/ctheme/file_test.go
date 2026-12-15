package ctheme

import (
	"os"
	"path/filepath"
	"testing"
)

const sampleTheme = `/*
 * Name: Night Owl
 * Author: Eason
 * Version: 1.2.0
 */
:root {
  --bg: #1e1e2e;
  --text: #e4e4ef;
}
[data-theme="dark"] {
  --bg: #0b0b12;
  --code-bg: #151522;
}
`

func TestParseFileMetadataAndDarkBlock(t *testing.T) {
	ft := ParseFile("night", sampleTheme)
	if ft.Meta.Name != "Night Owl" || ft.Meta.Author != "Eason" || ft.Meta.Version != "1.2.0" {
		t.Errorf("meta = %+v", ft.Meta)
	}
	if ft.Light == nil || ft.Light.BG == nil || ft.Light.BG.R != 0x1e || ft.Light.BG.B != 0x2e {
		t.Errorf("light bg = %+v", ft.Light.BG)
	}
	if ft.Dark == nil || ft.Dark.BG == nil || ft.Dark.BG.R != 0x0b || ft.Dark.BG.B != 0x12 {
		t.Errorf("dark block bg = %+v", ft.Dark)
	}
	if ft.Dark.CodeBG == nil {
		t.Error("dark block should carry the code background")
	}
}

func TestLoadFileDarkVariantAndList(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "night.css"), []byte(sampleTheme), 0o644); err != nil {
		t.Fatal(err)
	}
	darkFile := `:root { --bg: #000; --text: #fff; }`
	if err := os.WriteFile(filepath.Join(dir, "night.dark.css"), []byte(darkFile), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plain.css"), []byte(":root { --bg: #fff; }"), 0o644); err != nil {
		t.Fatal(err)
	}

	ft, err := LoadFile(dir, "night")
	if err != nil {
		t.Fatal(err)
	}
	if !ft.DarkFile || ft.Dark == nil {
		t.Error("paired night.dark.css should load as the dark variant")
	}
	if ft.Dark.BG.R != 0 || ft.Dark.BG.G != 0 || ft.Dark.BG.B != 0 {
		t.Errorf("dark file bg = %+v", ft.Dark.BG)
	}

	infos, err := ListFiles(dir)
	if err != nil || len(infos) != 2 {
		t.Fatalf("list = %d, err=%v", len(infos), err)
	}
	var night, plain FileInfo
	for _, info := range infos {
		switch info.Base {
		case "night":
			night = info
		case "plain":
			plain = info
		}
	}
	if night.DisplayName != "Night Owl" || !night.DarkFile {
		t.Errorf("night info = %+v", night)
	}
	if plain.DarkFile || plain.DisplayName != "plain" {
		t.Errorf("plain info = %+v", plain)
	}

	removed, err := Delete(dir, "night")
	if err != nil || removed != 2 {
		t.Errorf("delete removed %d files, err=%v", removed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "night.dark.css")); !os.IsNotExist(err) {
		t.Error("dark variant file should be deleted too")
	}
}

func TestDeleteRejectsEscapes(t *testing.T) {
	dir := t.TempDir()
	if _, err := Delete(dir, "../escape"); err == nil {
		t.Error("path-escape theme name must be rejected")
	}
}
