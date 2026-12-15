package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSafeImagesRejectsUndecodableFile reproduces A16 巡检 S2: a damaged
// picture used to reach the renderer as a typed nil bitmap and panic when the
// renderer read its size. The loader must report an ordinary error instead.
func TestSafeImagesRejectsUndecodableFile(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.png")
	if err := os.WriteFile(bad, []byte("not an image at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	load := safeImages(dir)
	if src, err := load("bad.png"); err == nil || src != nil {
		t.Fatalf("坏图片应报错而不是返回 nil 位图：src=%v err=%v", src, err)
	}
	if src, err := load("missing.png"); err == nil || src != nil {
		t.Fatalf("缺失图片应报错：src=%v err=%v", src, err)
	}
}

// TestSafeImagesLoadsGoodPicture keeps the happy path honest.
func TestSafeImagesLoadsGoodPicture(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "ok.png")
	data := []byte{
		0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 'I', 'H', 'D', 'R',
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0a, 'I', 'D', 'A', 'T',
		0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00, 0x05,
		0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00,
		0x00, 0x00, 'I', 'E', 'N', 'D', 0xae, 0x42, 0x60, 0x82,
	}
	if err := os.WriteFile(good, data, 0o644); err != nil {
		t.Fatal(err)
	}
	src, err := safeImages(dir)("ok.png")
	if err != nil || src == nil {
		t.Fatalf("正常图片应能加载：src=%v err=%v", src, err)
	}
}
