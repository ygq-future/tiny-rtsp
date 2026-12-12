package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePathsStandardVsPortable(t *testing.T) {
	exeDir := t.TempDir()

	std := ResolvePathsFor(exeDir, "standard")
	if std.Portable {
		t.Fatalf("expected standard build without marker to have Portable=false")
	}
	if std.DataDir == filepath.Join(exeDir, "data") {
		t.Fatalf("expected standard DataDir outside exeDir/data, got %s", std.DataDir)
	}

	portFlag := ResolvePathsFor(exeDir, "portable")
	if !portFlag.Portable {
		t.Fatalf("expected BuildMode=portable to set Portable=true")
	}
	if portFlag.DataDir != filepath.Join(exeDir, "data") {
		t.Fatalf("portable DataDir = %s, want %s", portFlag.DataDir, filepath.Join(exeDir, "data"))
	}
	if portFlag.Recordings != filepath.Join(exeDir, "data", "recordings") {
		t.Fatalf("portable Recordings = %s, want %s", portFlag.Recordings, filepath.Join(exeDir, "data", "recordings"))
	}

	// Marker file "portable" also enables portable mode for standard binaries.
	markerDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(markerDir, "portable"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ResolvePathsFor(markerDir, "standard"); !got.Portable || got.DataDir != filepath.Join(markerDir, "data") {
		t.Fatalf("expected portable marker file to activate portable mode, got %+v", got)
	}

	// Marker file "portable.txt" also enables portable mode.
	markerTxtDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(markerTxtDir, "portable.txt"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ResolvePathsFor(markerTxtDir, "standard"); !got.Portable || got.DataDir != filepath.Join(markerTxtDir, "data") {
		t.Fatalf("expected portable.txt marker to activate portable mode, got %+v", got)
	}
}
