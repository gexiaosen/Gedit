// Package update implements the in-app update check for Gedit (Z01):
// fetch a JSON release manifest, compare versions semver-style, verify the
// downloaded asset's size, SHA-256 and optional ed25519 signature, and only
// copy a verified build into place when the caller passes --apply.
//
// No network access happens inside this package's tests: the HTTP client is
// injected, and manifests may also be read from a local file. A missing
// source or an unreachable endpoint is reported as a structured status
// rather than a panic or a modal error.
package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Asset is one downloadable build in the manifest.
type Asset struct {
	Platform  string `json:"platform"`
	Arch      string `json:"arch"`
	URL       string `json:"url"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Signature string `json:"signature,omitempty"`
}

// Manifest is the release list document documented in docs/UPDATE.md.
type Manifest struct {
	Channel string  `json:"channel"`
	Version string  `json:"version"`
	MinOS   string  `json:"minOs"`
	Notes   string  `json:"notes"`
	Assets  []Asset `json:"assets"`
}

// Report is the structured result of an update check. Status distinguishes
// a successful check from a missing source or an unreachable endpoint so
// the UI can show a plain hint instead of an error dialog.
type Report struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	HasUpdate bool   `json:"hasUpdate"`
	Channel   string `json:"channel"`
	Notes     string `json:"notes"`
	Asset     *Asset `json:"asset,omitempty"`
	Source    string `json:"source"`
	Status    string `json:"status"` // ok | no-source | unreachable
	Message   string `json:"message,omitempty"`
	// MinOS is the manifest's declared minimum OS. OSOK reports whether the
	// current platform meets it; OSMessage explains the block when it does
	// not. An unknown current version never blocks a download.
	MinOS     string `json:"minOs,omitempty"`
	OSOK      bool   `json:"osOK"`
	OSMessage string `json:"osMessage,omitempty"`
}

const (
	StatusOK          = "ok"
	StatusNoSource    = "no-source"
	StatusUnreachable = "unreachable"
)

// BuiltinPublicKeyB64 is the release signing public key (32-byte ed25519,
// base64) compiled into the shipped build. It is empty in source snapshots;
// a release pipeline fills it, and GEDIT_UPDATE_PUBKEY overrides it locally.
var BuiltinPublicKeyB64 = ""

// OSVersionSource reports the running platform's OS version, e.g. "14.2" or
// "11.7". It is a function variable so tests can inject a fake; the default
// returns "" (unknown). An unknown current version never blocks a download:
// the gate only refuses when both sides carry a parseable version and the
// current one is older than the manifest's minimum.
var OSVersionSource = func(goos string) string { return "" }

var osVersionRe = regexp.MustCompile(`(\d+(?:\.\d+){0,2})`)

// OSMeetsRequirement reports whether current satisfies the manifest minimum.
// An empty or unparseable minimum imposes no requirement; an empty or
// unparseable current version is treated as compatible.
func OSMeetsRequirement(minOS, current string) bool {
	min := versionFromOSText(minOS)
	if min == "" {
		return true
	}
	cur := versionFromOSText(current)
	if cur == "" {
		return true
	}
	return CompareVersion(cur, min) >= 0
}

func versionFromOSText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if m := osVersionRe.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

// ErrChecksumMismatch means the downloaded bytes did not match sha256.
var ErrChecksumMismatch = errors.New("update: asset sha256 mismatch")

// ErrSignatureInvalid means the ed25519 signature did not verify.
var ErrSignatureInvalid = errors.New("update: asset signature invalid")

// ErrNoVerificationKey means a signature is present but no public key is configured.
var ErrNoVerificationKey = errors.New("update: signature present but no verification public key configured")

// ErrWouldReplaceRunningBinary means --apply targeted the running executable.
var ErrWouldReplaceRunningBinary = errors.New("update: refusing to replace the running binary; restart the installed app after applying")

// Check fetches and evaluates a manifest against currentVersion. source is
// an http(s) URL, a local file path, or empty (no source configured). The
// http client may be nil to use http.DefaultClient; tests pass an httptest
// -backed client. goos/goarch select the matching asset; empty values use
// the runtime GOOS/GOARCH.
func Check(ctx context.Context, client *http.Client, source, currentVersion, goos, goarch string) (*Report, error) {
	rep := &Report{Current: currentVersion, Source: source, Status: StatusOK}
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	if strings.TrimSpace(source) == "" {
		rep.Status = StatusNoSource
		rep.Message = "未配置更新源：可通过 --manifest 指定清单 URL 或本地文件"
		return rep, nil
	}
	data, err := fetch(ctx, client, source)
	if err != nil {
		rep.Status = StatusUnreachable
		rep.Message = err.Error()
		return rep, nil
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return rep, fmt.Errorf("update: manifest 解析失败: %w", err)
	}
	rep.Latest = m.Version
	rep.Channel = m.Channel
	rep.Notes = m.Notes
	rep.Asset = pickAsset(m.Assets, goos, goarch)
	rep.MinOS = m.MinOS
	rep.OSOK = OSMeetsRequirement(m.MinOS, OSVersionSource(goos))
	if !rep.OSOK {
		rep.OSMessage = fmt.Sprintf("更新要求系统版本 %s，当前系统不满足", m.MinOS)
	}
	rep.HasUpdate = CompareVersion(m.Version, currentVersion) > 0
	return rep, nil
}

// DownloadReport describes one verified asset download.
type DownloadReport struct {
	Asset            Asset  `json:"asset"`
	Path             string `json:"path"`
	Size             int64  `json:"size"`
	SHA256           string `json:"sha256"`
	ChecksumOK       bool   `json:"checksumOK"`
	SignatureOK      *bool  `json:"signatureOK,omitempty"`
	Applied          bool   `json:"applied"`
	Directory        string `json:"directory"`
	SignatureSkipped bool   `json:"signatureSkipped"`
}

// Download fetches one asset, verifies size/sha256 and optional signature,
// and copies it into targetDir only when apply is true. The running binary
// is never replaced: if the resolved target equals os.Args[0]/executable it
// returns ErrWouldReplaceRunningBinary. workDir holds the verified temp
// copy; empty uses the OS temp dir. pubkeyB64 overrides the built-in key.
func Download(ctx context.Context, client *http.Client, asset Asset, workDir, targetDir string, apply bool, pubkeyB64 string) (*DownloadReport, error) {
	rep := &DownloadReport{Asset: asset, Directory: targetDir}
	data, err := fetch(ctx, client, asset.URL)
	if err != nil {
		return rep, fmt.Errorf("update: 下载资产失败: %w", err)
	}
	rep.Size = int64(len(data))
	if asset.Size > 0 && asset.Size != rep.Size {
		return rep, fmt.Errorf("update: 资产大小不匹配: 清单 %d, 实际 %d", asset.Size, rep.Size)
	}
	sum := sha256.Sum256(data)
	rep.SHA256 = hex.EncodeToString(sum[:])
	if asset.SHA256 != "" && !strings.EqualFold(rep.SHA256, asset.SHA256) {
		return rep, ErrChecksumMismatch
	}
	rep.ChecksumOK = true

	if asset.Signature != "" {
		pub, err := resolvePublicKey(pubkeyB64)
		if err != nil {
			return rep, err
		}
		sig, err := base64.StdEncoding.DecodeString(asset.Signature)
		if err != nil {
			return rep, fmt.Errorf("update: 签名不是合法 base64: %w", err)
		}
		ok := ed25519.Verify(pub, data, sig)
		sigOK := ok
		rep.SignatureOK = &sigOK
		if !ok {
			return rep, ErrSignatureInvalid
		}
	} else {
		rep.SignatureSkipped = true
	}

	if workDir == "" {
		workDir, _ = os.MkdirTemp("", "gedit-update-")
	} else {
		_ = os.MkdirAll(workDir, 0o755)
	}
	name := assetFileName(asset)
	tempPath := filepath.Join(workDir, name)
	if err := os.WriteFile(tempPath, data, 0o644); err != nil {
		return rep, err
	}
	rep.Path = tempPath

	if !apply {
		return rep, nil
	}
	if targetDir == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			cache = os.TempDir()
		}
		targetDir = filepath.Join(cache, "gedit", "update")
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return rep, err
	}
	final := filepath.Join(targetDir, name)
	if err := refuseRunningBinary(final); err != nil {
		return rep, err
	}
	if err := os.WriteFile(final, data, 0o755); err != nil {
		return rep, err
	}
	rep.Path = final
	rep.Applied = true
	return rep, nil
}

// pickAsset returns the asset for platform/arch, or nil when none matches.
func pickAsset(assets []Asset, goos, arch string) *Asset {
	for i := range assets {
		if strings.EqualFold(assets[i].Platform, goos) && strings.EqualFold(assets[i].Arch, arch) {
			return &assets[i]
		}
	}
	for i := range assets {
		if strings.EqualFold(assets[i].Platform, goos) {
			return &assets[i]
		}
	}
	if len(assets) > 0 {
		return &assets[0]
	}
	return nil
}

func fetch(ctx context.Context, client *http.Client, source string) ([]byte, error) {
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		if client == nil {
			client = http.DefaultClient
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("清单请求返回状态 %d", resp.StatusCode)
		}
		return io.ReadAll(resp.Body)
	}
	return os.ReadFile(source)
}

func resolvePublicKey(override string) (ed25519.PublicKey, error) {
	b64 := strings.TrimSpace(override)
	if b64 == "" {
		b64 = BuiltinPublicKeyB64
	}
	if b64 == "" {
		return nil, ErrNoVerificationKey
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, fmt.Errorf("update: 公钥不是合法 base64: %w", err)
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("update: 公钥长度 %d, 期望 %d", len(raw), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(raw), nil
}

func assetFileName(a Asset) string {
	if i := strings.LastIndex(a.URL, "/"); i >= 0 {
		if name := strings.TrimSpace(a.URL[i+1:]); name != "" {
			return name
		}
	}
	return strings.ToLower(a.Platform + "-" + a.Arch)
}

func refuseRunningBinary(final string) error {
	running, err := os.Executable()
	if err != nil {
		return nil
	}
	if samePath(final, running) {
		return ErrWouldReplaceRunningBinary
	}
	return nil
}

func samePath(a, b string) bool {
	ra, errA := filepath.Abs(a)
	rb, errB := filepath.Abs(b)
	if errA == nil && errB == nil {
		a, b = ra, rb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// Sign produces a base64 ed25519 signature over data using a 32-byte seed.
// It is used by the release helper and by tests; client verification never
// signs locally.
func Sign(seed []byte, data []byte) (string, error) {
	if len(seed) != ed25519.SeedSize {
		return "", fmt.Errorf("update: 私钥种子长度 %d, 期望 %d", len(seed), ed25519.SeedSize)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	sig := ed25519.Sign(priv, data)
	return base64.StdEncoding.EncodeToString(sig), nil
}

// Timestamp returns a RFC3339 timestamp for manifest tooling.
func Timestamp() string { return time.Now().UTC().Format(time.RFC3339) }
