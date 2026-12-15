package fontstore

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestIsCJK(t *testing.T) {
	wantTrue := []string{
		"Noto Sans SC", "Noto Sans CJK SC", "Noto Serif SC",
		"Source Han Sans SC", "Source Han Serif SC", "PingFang SC",
		"Hiragino Sans GB", "Microsoft YaHei", "WenQuanYi Micro Hei",
		"Sarasa Gothic SC", "LXGW WenKai", "Songti SC",
	}
	wantFalse := []string{"Roboto", "Helvetica Neue", "Arial", "Menlo", "SF Mono", "Georgia"}
	for _, n := range wantTrue {
		if !IsCJK(n) {
			t.Errorf("IsCJK(%q) = false, want true", n)
		}
	}
	for _, n := range wantFalse {
		if IsCJK(n) {
			t.Errorf("IsCJK(%q) = true, want false", n)
		}
	}
}

func TestDefaultDirHonorsEnvOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GEDIT_FONT_DIR", dir)
	if got := DefaultDir(); got != dir {
		t.Errorf("DefaultDir() = %q, want %q", got, dir)
	}
}

func testSource(url string) Source {
	return Source{Key: "noto-sans-sc", Label: "Noto Sans SC", FileName: "NotoSansSC-Regular.otf", URL: url}
}

func TestDownloadSavesThenSkips(t *testing.T) {
	font := append([]byte("OTTO"), make([]byte, 64)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(font)
	}))
	defer srv.Close()
	dir := t.TempDir()

	first, err := Download(context.Background(), testSource(srv.URL), dir, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != StatusSaved || first.Size != int64(len(font)) {
		t.Fatalf("first = %+v", first)
	}
	if _, err := os.Stat(filepath.Join(dir, first.File)); err != nil {
		t.Fatal(err)
	}

	second, err := Download(context.Background(), testSource(srv.URL), dir, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if second.Status != StatusSkipped {
		t.Fatalf("second = %+v, want skipped", second)
	}
}

func TestDownloadRejectsBadMagic(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not a font file at all"))
	}))
	defer srv.Close()

	_, err := Download(context.Background(), testSource(srv.URL), t.TempDir(), srv.Client())
	if e, ok := err.(*Error); !ok || e.Kind != ErrKindValidation {
		t.Fatalf("err = %v, want validation Error", err)
	}
}

func TestDownloadRejectsHTTP500(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	_, err := Download(context.Background(), testSource(srv.URL), t.TempDir(), srv.Client())
	if e, ok := err.(*Error); !ok || e.Kind != ErrKindValidation {
		t.Fatalf("err = %v, want validation Error", err)
	}
}

func TestDownloadNetworkErrorClassified(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	_, err := Download(context.Background(), testSource(url), t.TempDir(), &http.Client{})
	if e, ok := err.(*Error); !ok || e.Kind != ErrKindNetwork {
		t.Fatalf("err = %v, want network Error", err)
	}
}

func TestLooksFont(t *testing.T) {
	good := [][]byte{{'O', 'T', 'T', 'O'}, {0, 1, 0, 0}, {'w', 'O', 'F', '2'}}
	bad := [][]byte{{}, []byte("text"), {0, 0, 0, 0}}
	for _, g := range good {
		if !LooksFont(g) {
			t.Errorf("LooksFont(% x) = false", g)
		}
	}
	for _, b := range bad {
		if LooksFont(b) {
			t.Errorf("LooksFont(% x) = true", b)
		}
	}
}
