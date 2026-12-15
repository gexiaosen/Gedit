package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func testManifest(version string, assets []Asset) []byte {
	m := Manifest{Channel: "stable", Version: version, MinOS: "macOS 12", Notes: "修复若干问题，新增备份推送与更新检查。", Assets: assets}
	data, _ := json.Marshal(m)
	return data
}

func testServer(t *testing.T, manifest []byte, assetName string, assetData []byte) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(manifest)
	})
	mux.HandleFunc("/"+assetName, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(assetData)
	})
	return httptest.NewServer(mux)
}

func TestCompareVersionOrder(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.3.0", "0.3.0", 0},
		{"0.3.0", "0.2.9", 1},
		{"0.4.0", "0.3.1", 1},
		{"0.3.1", "0.3.0", 1},
		{"1.0.0", "1.0.1", -1},
		{"0.3.0", "0.3.0-rc.1", 1},
		{"0.3.0-rc.1", "0.3.0-rc.2", -1},
		{"v0.3.0", "0.3.0", 0},
	}
	for _, c := range cases {
		if got := CompareVersion(c.a, c.b); got != c.want {
			t.Errorf("CompareVersion(%q,%q)=%d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestCheckReportsUpdateAndMatchesAsset(t *testing.T) {
	assetData := []byte("fake-app-binary")
	asset := Asset{Platform: "linux", Arch: "amd64", URL: "", Size: int64(len(assetData)), SHA256: ""}
	srv := testServer(t, testManifest("0.4.0", []Asset{asset}), "gedit", assetData)
	defer srv.Close()
	asset.URL = srv.URL + "/gedit"
	manifest := testManifest("0.4.0", []Asset{asset})
	// Rebuild server with corrected URL.
	srv.Close()
	srv = testServer(t, manifest, "gedit", assetData)
	defer srv.Close()

	rep, err := Check(context.Background(), srv.Client(), srv.URL+"/manifest.json", "0.3.0", "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if !rep.HasUpdate || rep.Latest != "0.4.0" {
		t.Fatalf("report = %+v", rep)
	}
	if rep.Asset == nil || rep.Asset.Arch != "amd64" {
		t.Fatalf("asset = %+v", rep.Asset)
	}
	if rep.Notes == "" || rep.Channel != "stable" {
		t.Fatalf("report notes/channel = %q %q", rep.Notes, rep.Channel)
	}
}

func TestCheckUpToDateNoUpdate(t *testing.T) {
	srv := testServer(t, testManifest("0.3.0", nil), "gedit", nil)
	defer srv.Close()
	rep, err := Check(context.Background(), srv.Client(), srv.URL+"/manifest.json", "0.3.0", "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if rep.HasUpdate {
		t.Fatalf("unexpected update: %+v", rep)
	}
}

func TestCheckNoSourceIsStructured(t *testing.T) {
	rep, err := Check(context.Background(), nil, "", "0.3.0", "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Status != StatusNoSource || rep.Message == "" {
		t.Fatalf("report = %+v", rep)
	}
}

func TestCheckUnreachableIsStructured(t *testing.T) {
	rep, err := Check(context.Background(), nil, "http://127.0.0.1:1/nothing", "0.3.0", "linux", "amd64")
	if err != nil {
		t.Fatalf("unreachable must not return Go error: %v", err)
	}
	if rep.Status != StatusUnreachable {
		t.Fatalf("status = %q, want %q", rep.Status, StatusUnreachable)
	}
}

func TestCheckLocalManifestFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(path, testManifest("0.3.1", nil), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := Check(context.Background(), nil, path, "0.3.0", "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if !rep.HasUpdate || rep.Source != path {
		t.Fatalf("report = %+v", rep)
	}
}

func signedAsset(t *testing.T, data []byte) (Asset, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := Sign(priv.Seed(), data)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256Hex(data)
	asset := Asset{Platform: "linux", Arch: "amd64", Size: int64(len(data)), SHA256: sum, Signature: sig}
	return asset, base64.StdEncoding.EncodeToString(pub)
}

func TestDownloadVerifiesChecksumAndSignature(t *testing.T) {
	data := []byte("verified-build-payload")
	asset, pubB64 := signedAsset(t, data)
	srv := testServer(t, nil, "gedit", data)
	defer srv.Close()
	asset.URL = srv.URL + "/gedit"

	target := t.TempDir()
	rep, err := Download(context.Background(), srv.Client(), asset, "", target, true, pubB64)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.ChecksumOK || rep.SignatureOK == nil || !*rep.SignatureOK || !rep.Applied {
		t.Fatalf("report = %+v", rep)
	}
	if _, err := os.Stat(rep.Path); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadChecksumMismatch(t *testing.T) {
	data := []byte("payload")
	asset := Asset{Platform: "linux", Arch: "amd64", Size: int64(len(data)), SHA256: "0000000000000000000000000000000000000000000000000000000000000000"}
	srv := testServer(t, nil, "gedit", data)
	defer srv.Close()
	asset.URL = srv.URL + "/gedit"
	_, err := Download(context.Background(), srv.Client(), asset, "", t.TempDir(), false, "")
	if err != ErrChecksumMismatch {
		t.Fatalf("err = %v, want ErrChecksumMismatch", err)
	}
}

func TestDownloadSignatureMismatch(t *testing.T) {
	data := []byte("signed-by-other")
	asset, _ := signedAsset(t, data)
	otherPub, _, _ := ed25519.GenerateKey(nil)
	otherPubB64 := base64.StdEncoding.EncodeToString(otherPub)
	srv := testServer(t, nil, "gedit", data)
	defer srv.Close()
	asset.URL = srv.URL + "/gedit"
	_, err := Download(context.Background(), srv.Client(), asset, "", t.TempDir(), false, otherPubB64)
	if err != ErrSignatureInvalid {
		t.Fatalf("err = %v, want ErrSignatureInvalid", err)
	}
}

func TestDownloadWithoutSignatureIsSkipped(t *testing.T) {
	data := []byte("unsigned-build")
	asset := Asset{Platform: "linux", Arch: "amd64", Size: int64(len(data)), SHA256: sha256Hex(data)}
	srv := testServer(t, nil, "gedit", data)
	defer srv.Close()
	asset.URL = srv.URL + "/gedit"
	rep, err := Download(context.Background(), srv.Client(), asset, "", t.TempDir(), false, "")
	if err != nil {
		t.Fatal(err)
	}
	if !rep.SignatureSkipped || rep.SignatureOK != nil {
		t.Fatalf("report = %+v", rep)
	}
}

func TestDownloadRejectsReplacingRunningBinary(t *testing.T) {
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	base := filepath.Base(exe)
	if err := refuseRunningBinary(filepath.Join(dir, base)); err != ErrWouldReplaceRunningBinary {
		t.Fatalf("err = %v, want ErrWouldReplaceRunningBinary", err)
	}
	if err := refuseRunningBinary(filepath.Join(t.TempDir(), base)); err != nil {
		t.Fatalf("unrelated target rejected: %v", err)
	}
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
