package updater

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCompareSemVerAndIsNewer(t *testing.T) {
	cases := []struct {
		cur, latest string
		wantNewer   bool
	}{
		{"1.0.0", "1.0.1", true},
		{"v1.0.0", "v1.1.0", true},
		{"1.0.0-beta.1", "1.0.0", true},
		{"1.0.0-alpha.1", "1.0.0-alpha.2", true},
		{"1.0.0", "1.0.0", false},
		{"1.2.0", "1.1.9", false},
	}
	for _, tc := range cases {
		got, err := IsNewer(tc.cur, tc.latest)
		if err != nil {
			t.Fatalf("IsNewer(%q, %q) unexpected err: %v", tc.cur, tc.latest, err)
		}
		if got != tc.wantNewer {
			t.Fatalf("IsNewer(%q, %q) = %v, want %v", tc.cur, tc.latest, got, tc.wantNewer)
		}
	}
}

func TestSelectWindowsAMD64AssetPrefersStandaloneExe(t *testing.T) {
	assets := []ReleaseAsset{
		{Name: "SHA256SUMS.txt", BrowserDownloadURL: "https://example.test/SHA256SUMS.txt"},
		{Name: "TinyRTSP-v1.1.0-windows-amd64-portable.zip", BrowserDownloadURL: "https://example.test/portable.zip"},
		{Name: "TinyRTSP-v1.1.0-windows-amd64.exe", BrowserDownloadURL: "https://example.test/TinyRTSP.exe"},
	}
	asset, isZip, ok := SelectWindowsAMD64Asset("1.1.0", assets)
	if !ok || isZip || asset.Name != "TinyRTSP-v1.1.0-windows-amd64.exe" {
		t.Fatalf("unexpected asset selection: asset=%+v isZip=%v ok=%v", asset, isZip, ok)
	}

	// Fallback to portable zip when standalone exe is absent.
	asset, isZip, ok = SelectWindowsAMD64Asset("1.1.0", assets[:2])
	if !ok || !isZip || asset.Name != "TinyRTSP-v1.1.0-windows-amd64-portable.zip" {
		t.Fatalf("expected zip fallback, got asset=%+v isZip=%v ok=%v", asset, isZip, ok)
	}
}

func TestCheckLatestAndStageUpdate(t *testing.T) {
	fakePayload := fakePlatformBinary(runtime.GOOS)
	sum := sha256.Sum256(fakePayload)
	sumHex := hex.EncodeToString(sum[:])

	assetName := fmt.Sprintf("TinyRTSP-v1.2.0-%s-%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		assetName += ".exe"
	}

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/ygq-future/tiny-rtsp/releases/latest":
			_ = json.NewEncoder(w).Encode(githubReleasePayload{
				TagName: "v1.2.0",
				Name:    "v1.2.0",
				HTMLURL: "https://github.com/ygq-future/tiny-rtsp/releases/tag/v1.2.0",
				Assets: []ReleaseAsset{
					{Name: assetName, BrowserDownloadURL: srv.URL + "/download/" + assetName, Size: int64(len(fakePayload))},
					{Name: "SHA256SUMS.txt", BrowserDownloadURL: srv.URL + "/download/SHA256SUMS.txt"},
				},
			})
		case "/download/" + assetName:
			_, _ = w.Write(fakePayload)
		case "/download/SHA256SUMS.txt":
			_, _ = fmt.Fprintf(w, "%s  %s\n", sumHex, assetName)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	res, err := CheckLatest(context.Background(), CheckOptions{
		Owner:          "ygq-future",
		Repo:           "tiny-rtsp",
		CurrentVersion: "1.0.0",
		APIBaseURL:     srv.URL,
		HTTPClient:     srv.Client(),
	})
	if err != nil {
		t.Fatalf("CheckLatest error: %v", err)
	}
	if !res.UpdateAvailable || res.LatestVersion != "1.2.0" || res.Release.ChecksumURL == "" {
		t.Fatalf("unexpected CheckResult: %+v", res)
	}

	dir := t.TempDir()
	curExe := filepath.Join(dir, "TinyRTSP.exe")
	if err := os.WriteFile(curExe, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	staged, err := StageUpdate(context.Background(), StageOptions{
		Release:       res.Release,
		TargetExePath: curExe,
		HTTPClient:    srv.Client(),
		VerifyBinary: func(context.Context, string, string) error {
			return nil
		},
	})
	if err != nil {
		t.Fatalf("StageUpdate error: %v", err)
	}

	// Verify ApplyAndRelaunch swaps atomically and passes handoff flags.
	var launchedExe string
	var launchedArgs []string
	if err := ApplyAndRelaunch(curExe, staged, ApplyOptions{
		CurrentPID: 4242,
		StartProcess: func(exePath string, args []string) error {
			launchedExe = exePath
			launchedArgs = append([]string(nil), args...)
			return nil
		},
	}); err != nil {
		t.Fatalf("ApplyAndRelaunch error: %v", err)
	}
	if launchedExe != curExe || len(launchedArgs) != 4 || launchedArgs[0] != "--wait-pid" || launchedArgs[1] != "4242" {
		t.Fatalf("unexpected launch invocation: exe=%q args=%v", launchedExe, launchedArgs)
	}
	gotBytes, err := os.ReadFile(curExe)
	if err != nil || !bytes.Equal(gotBytes, fakePayload) {
		t.Fatalf("expected updated binary at %q, err=%v", curExe, err)
	}
}

func TestStageUpdateExtractsPortableZipAndRollbackOnLaunchFailure(t *testing.T) {
	fakePayload := fakePlatformBinary(runtime.GOOS)
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	entryName := "TinyRTSP"
	if runtime.GOOS == "windows" {
		entryName = "TinyRTSP.exe"
	}
	fw, err := zw.Create(entryName)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(fakePayload)
	_ = zw.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(zipBuf.Bytes())
	}))
	defer srv.Close()

	dir := t.TempDir()
	curExe := filepath.Join(dir, entryName)
	orig := []byte("original-exe")
	if err := os.WriteFile(curExe, orig, 0o755); err != nil {
		t.Fatal(err)
	}

	staged, err := StageUpdate(context.Background(), StageOptions{
		Release: ReleaseInfo{
			Version:    "1.2.0",
			AssetName:  "TinyRTSP-v1.2.0-portable.zip",
			AssetURL:   srv.URL,
			AssetIsZip: true,
		},
		TargetExePath: curExe,
		HTTPClient:    srv.Client(),
		VerifyBinary:  func(context.Context, string, string) error { return nil },
	})
	if err != nil {
		t.Fatalf("StageUpdate zip error: %v", err)
	}

	errBoom := errors.New("launch boom")
	err = ApplyAndRelaunch(curExe, staged, ApplyOptions{
		CurrentPID: 99,
		StartProcess: func(string, []string) error {
			return errBoom
		},
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("expected launch error, got %v", err)
	}
	restored, err := os.ReadFile(curExe)
	if err != nil || !bytes.Equal(restored, orig) {
		t.Fatalf("expected rollback to restore original executable, got %q (err=%v)", restored, err)
	}
}

func fakePlatformBinary(goos string) []byte {
	switch goos {
	case "windows":
		return append([]byte{'M', 'Z', 0x90, 0x00}, bytes.Repeat([]byte{0x00}, 64)...)
	case "darwin":
		return append([]byte{0xCF, 0xFA, 0xED, 0xFE}, bytes.Repeat([]byte{0x00}, 64)...)
	default:
		return append([]byte{0x7f, 'E', 'L', 'F'}, bytes.Repeat([]byte{0x00}, 64)...)
	}
}
