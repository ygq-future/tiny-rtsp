package main

import (
	"os"
	"path/filepath"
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
