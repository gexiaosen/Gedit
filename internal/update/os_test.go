package update

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestOSMeetsRequirement(t *testing.T) {
	cases := []struct {
		min, current string
		want         bool
	}{
		{"", "14.2", true},
		{"macOS 12", "", true}, // unknown current never blocks
		{"macOS 12", "11.7", false},
		{"macOS 12", "12.0", true},
		{"macOS 12.1", "12.0", false},
		{"10.15.7", "11.0", true},
		{"Windows 11", "Windows 10", false},
		{"macOS 12", "ubuntu 22.04", true}, // unparseable current is unknown
	}
	for _, c := range cases {
		if got := OSMeetsRequirement(c.min, c.current); got != c.want {
			t.Errorf("OSMeetsRequirement(%q,%q)=%v, want %v", c.min, c.current, got, c.want)
		}
	}
}

func TestCheckMinOSBlocksWhenCurrentOlder(t *testing.T) {
	oldSource := OSVersionSource
	defer func() { OSVersionSource = oldSource }()
	OSVersionSource = func(goos string) string { return "11.7" }

	m := Manifest{Channel: "stable", Version: "0.4.0", MinOS: "macOS 12", Notes: "newer", Assets: nil}
	data, _ := json.Marshal(m)
	srv := testServer(t, data, "gedit", nil)
	defer srv.Close()

	rep, err := Check(context.Background(), srv.Client(), srv.URL+"/manifest.json", "0.3.0", "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if rep.OSOK {
		t.Fatalf("older current must be blocked: %+v", rep)
	}
	if rep.OSMessage == "" {
		t.Fatal("blocked report must carry an explanation")
	}
	if rep.MinOS != "macOS 12" {
		t.Fatalf("MinOS = %q", rep.MinOS)
	}
}

func TestCheckMinOSAllowsWhenCurrentMeets(t *testing.T) {
	oldSource := OSVersionSource
	defer func() { OSVersionSource = oldSource }()
	OSVersionSource = func(goos string) string { return "14.2" }

	m := Manifest{Channel: "stable", Version: "0.4.0", MinOS: "macOS 12", Assets: nil}
	data, _ := json.Marshal(m)
	srv := testServer(t, data, "gedit", nil)
	defer srv.Close()

	rep, err := Check(context.Background(), srv.Client(), srv.URL+"/manifest.json", "0.3.0", "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OSOK {
		t.Fatalf("current 14.2 meets macOS 12: %+v", rep)
	}
}

// TestDownloadVerificationFailureLeavesNoFile pins the Z01 guarantee: a
// checksum or signature failure returns before any verified asset is written
// to the work or target directory.
func TestDownloadVerificationFailureLeavesNoFile(t *testing.T) {
	data := []byte("payload-on-disk-must-not-appear")
	asset := Asset{
		Platform: "linux", Arch: "amd64", Size: int64(len(data)),
		SHA256: strings.Repeat("0", 64),
	}
	srv := testServer(t, nil, "gedit", data)
	defer srv.Close()
	asset.URL = srv.URL + "/gedit"

	work := t.TempDir()
	target := t.TempDir()
	_, err := Download(context.Background(), srv.Client(), asset, work, target, true, "")
	if err != ErrChecksumMismatch {
		t.Fatalf("err = %v, want ErrChecksumMismatch", err)
	}
	assertEmptyDir(t, work)
	assertEmptyDir(t, target)

	// Signature mismatch likewise writes nothing.
	asset2, _ := signedAsset(t, data)
	otherPub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	otherPubB64 := base64.StdEncoding.EncodeToString(otherPub)
	srv2 := testServer(t, nil, "gedit", data)
	defer srv2.Close()
	asset2.URL = srv2.URL + "/gedit"
	work2, target2 := t.TempDir(), t.TempDir()
	_, err = Download(context.Background(), srv2.Client(), asset2, work2, target2, true, otherPubB64)
	if err != ErrSignatureInvalid {
		t.Fatalf("err = %v, want ErrSignatureInvalid", err)
	}
	assertEmptyDir(t, work2)
	assertEmptyDir(t, target2)
}

func assertEmptyDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("%s is not empty: %v", dir, entries)
	}
}
