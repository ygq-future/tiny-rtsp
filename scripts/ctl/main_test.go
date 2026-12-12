package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateVersionParity(t *testing.T) {
	if err := validateVersionParity("1.0.0", ""); err != nil {
		t.Fatalf("expected valid canonical version, got error: %v", err)
	}
	if err := validateVersionParity("1.0.0", "v1.0.0"); err != nil {
		t.Fatalf("expected matching release tag, got error: %v", err)
	}
	if err := validateVersionParity("1.0.0", "v1.0.1"); err == nil {
		t.Fatal("expected mismatch error for differing RELEASE_TAG")
	}
	if err := validateVersionParity("invalid", ""); err == nil {
		t.Fatal("expected error for non-semver VERSION")
	}
}

func TestReadVersion(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "VERSION"), []byte("2.3.4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readVersion(dir)
	if err != nil {
		t.Fatalf("readVersion: %v", err)
	}
	if got != "2.3.4" {
		t.Fatalf("readVersion = %q, want %q", got, "2.3.4")
	}

	if err := os.WriteFile(filepath.Join(dir, "VERSION"), []byte("not-a-version\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readVersion(dir); err == nil {
		t.Fatal("expected error for invalid VERSION contents")
	}
}

func TestValidateCommitMessage(t *testing.T) {
	valid := []string{
		"chore: standardize repository quality gate\n",
		"feat(recorder): add clock-aligned segment rotation\n\nDetailed body line.\n",
		"fix!: flush fragmented MP4 trailer on stop\n# git comment line\n",
		"Merge branch 'main' into feat/preview\n",
		"Revert \"feat: add clip split\"\n",
	}
	for _, msg := range valid {
		if err := validateCommitMessage(msg); err != nil {
			t.Errorf("expected valid commit message %q, got error: %v", msg, err)
		}
	}

	invalid := []string{
		"",
		"# only comments\n",
		"update stuff\n",
		"Feat: capitalized type\n",
		"feat: missing blank line\nbody on second line\n",
	}
	for _, msg := range invalid {
		if err := validateCommitMessage(msg); err == nil {
			t.Errorf("expected invalid commit message %q to fail", msg)
		}
	}
}

func TestCollectGoFilesSkipsOutputDirs(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"main.go", "internal/app/app.go", "out/bin/ignored.go", ".git/hooks/hook.go", "vendor/dep/dep.go"} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package probe\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	files, err := collectGoFiles(root)
	if err != nil {
		t.Fatalf("collectGoFiles: %v", err)
	}
	want := map[string]bool{"main.go": true, filepath.Join("internal", "app", "app.go"): true}
	if len(files) != len(want) {
		t.Fatalf("collectGoFiles = %v, want %d files", files, len(want))
	}
	for _, f := range files {
		if !want[f] {
			t.Errorf("unexpected collected file %q", f)
		}
	}
}

func TestBuildLDFlagsAndPortableZip(t *testing.T) {
	stdFlags := buildLDFlags("1.2.3", "windows", "standard")
	for _, want := range []string{"-H=windowsgui", "internal/app.Version=1.2.3", "internal/app.BuildMode=standard"} {
		if !strings.Contains(stdFlags, want) {
			t.Fatalf("standard ldflags missing %q: %s", want, stdFlags)
		}
	}

	portFlags := buildLDFlags("1.2.3", "linux", "portable")
	if strings.Contains(portFlags, "windowsgui") || !strings.Contains(portFlags, "internal/app.BuildMode=portable") {
		t.Fatalf("unexpected portable ldflags: %s", portFlags)
	}

	tmp := t.TempDir()
	wantBin := binaryName
	if filepath.Base(binaryPath(tmp)) != wantBin && filepath.Base(binaryPath(tmp)) != wantBin+".exe" {
		t.Fatalf("binaryPath base = %q, want %q[.exe]", filepath.Base(binaryPath(tmp)), wantBin)
	}
	binPath := filepath.Join(tmp, "TinyRTSP.exe")
	if err := os.WriteFile(binPath, []byte("exe-bytes"), 0o755); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(tmp, "portable.zip")
	if err := writePortableZip(zipPath, binPath); err != nil {
		t.Fatalf("writePortableZip: %v", err)
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()

	names := make(map[string]bool)
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["TinyRTSP.exe"] || !names["portable"] {
		t.Fatalf("expected TinyRTSP.exe and portable marker inside zip, got %v", names)
	}
}

func TestWritePOSIXArchivePreservesExecutableMode(t *testing.T) {
	tmp := t.TempDir()
	binPath := filepath.Join(tmp, "TinyRTSP")
	payload := []byte("elf-bytes")
	if err := os.WriteFile(binPath, payload, 0o755); err != nil {
		t.Fatal(err)
	}

	archivePath := filepath.Join(tmp, "TinyRTSP-v1.0.0-linux-amd64.tar.gz")
	if err := writePOSIXArchive(archivePath, binPath); err != nil {
		t.Fatalf("writePOSIXArchive: %v", err)
	}

	f, err := os.Open(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gz.Close() }()

	tr := tar.NewReader(gz)
	hdr, err := tr.Next()
	if err != nil {
		t.Fatalf("read tar entry: %v", err)
	}
	if hdr.Name != "TinyRTSP" {
		t.Fatalf("entry name = %q, want TinyRTSP", hdr.Name)
	}
	if hdr.Mode != 0o755 {
		t.Fatalf("entry mode = %#o, want 0755", hdr.Mode)
	}
	got, err := io.ReadAll(tr)
	if err != nil {
		t.Fatalf("read entry body: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("entry body = %q, want %q", got, payload)
	}
	if _, err := tr.Next(); err != io.EOF {
		t.Fatalf("expected a single archive entry, got err=%v", err)
	}
}
