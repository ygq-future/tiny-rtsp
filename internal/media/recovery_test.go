package media

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeStagingFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRecoverInterruptedRecordingsKeepsMatroskaWithoutFFmpeg(t *testing.T) {
	root := t.TempDir()
	live := filepath.Join(root, "Cam1", "2026-12-12", "Cam1_2026-12-12_01-00-00.recording.mkv")
	writeStagingFile(t, live, 4096)

	recovered := RecoverInterruptedRecordings(root, "")
	if len(recovered) != 1 {
		t.Fatalf("expected one recovered recording, got %+v", recovered)
	}
	wantPath := filepath.Join(root, "Cam1", "2026-12-12", "Cam1_2026-12-12_01-00-00.mkv")
	if recovered[0].Path != wantPath || recovered[0].Size != 4096 {
		t.Fatalf("unexpected recovered entry: %+v (want %s)", recovered[0], wantPath)
	}
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("recovered mkv missing: %v", err)
	}
	if _, err := os.Stat(live); !os.IsNotExist(err) {
		t.Fatalf("staging file must be renamed away, stat err=%v", err)
	}
}

func TestRecoverInterruptedRecordingsIgnoresCrashedEmptyAndFinishedSessions(t *testing.T) {
	root := t.TempDir()
	dateDir := filepath.Join(root, "Cam1", "2026-12-12")
	writeStagingFile(t, filepath.Join(dateDir, "Empty_2026-12-12_01-00-00.recording.mkv"), 0)
	writeStagingFile(t, filepath.Join(dateDir, "Done_2026-12-12_01-00-00.recording.mkv"), 1024)
	if err := os.WriteFile(filepath.Join(dateDir, "Done_2026-12-12_01-00-00.mp4"), make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}

	recovered := RecoverInterruptedRecordings(root, "")
	if len(recovered) != 1 {
		t.Fatalf("expected the finished session only, got %+v", recovered)
	}
	if recovered[0].Name != "Done_2026-12-12_01-00-00.mp4" || recovered[0].Size != 2048 {
		t.Fatalf("unexpected recovered entry: %+v", recovered[0])
	}
	for _, gone := range []string{"Empty_2026-12-12_01-00-00.recording.mkv", "Done_2026-12-12_01-00-00.recording.mkv"} {
		if _, err := os.Stat(filepath.Join(dateDir, gone)); !os.IsNotExist(err) {
			t.Fatalf("%s should be cleaned up, stat err=%v", gone, err)
		}
	}
}

func TestRecoverInterruptedRecordingsRemuxesToMP4(t *testing.T) {
	bins := requireFFmpeg(t)
	root := t.TempDir()
	dateDir := filepath.Join(root, "Cam1", "2026-12-12")
	if err := os.MkdirAll(dateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dateDir, "src.mkv")
	cmd := exec.Command(bins.FFmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=160x120:rate=10",
		"-t", "1", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		src,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate mkv: %v: %s", err, out)
	}
	live := filepath.Join(dateDir, "Cam1_2026-12-12_01-00-00.recording.mkv")
	if err := os.Rename(src, live); err != nil {
		t.Fatal(err)
	}

	recovered := RecoverInterruptedRecordings(root, bins.FFmpeg)
	if len(recovered) != 1 {
		t.Fatalf("expected one recovered recording, got %+v", recovered)
	}
	wantPath := filepath.Join(dateDir, "Cam1_2026-12-12_01-00-00.mp4")
	if recovered[0].Path != wantPath || recovered[0].Size <= 0 {
		t.Fatalf("unexpected recovered entry: %+v", recovered[0])
	}
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("recovered mp4 missing: %v", err)
	}
	if _, err := os.Stat(live); !os.IsNotExist(err) {
		t.Fatalf("staging mkv must be consumed by the remux, stat err=%v", err)
	}
}

func TestRecoverInterruptedRecordingsHandlesTruncatedStaging(t *testing.T) {
	bins := requireFFmpeg(t)
	root := t.TempDir()
	dateDir := filepath.Join(root, "Cam1", "2026-12-12")
	if err := os.MkdirAll(dateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(dateDir, "full.mkv")
	cmd := exec.Command(bins.FFmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=320x240:rate=15",
		"-t", "3", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		full,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate mkv: %v: %s", err, out)
	}
	data, err := os.ReadFile(full)
	if err != nil {
		t.Fatal(err)
	}
	// A forced kill leaves Matroska without its trailer; keep the flushed prefix only.
	live := filepath.Join(dateDir, "Cam1_2026-12-12_01-00-00.recording.mkv")
	if err := os.WriteFile(live, data[:len(data)*2/3], 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(full)

	recovered := RecoverInterruptedRecordings(root, bins.FFmpeg)
	if len(recovered) != 1 || recovered[0].Size == 0 {
		t.Fatalf("expected truncated staging recovered, got %+v", recovered)
	}
	probe := exec.Command(bins.FFprobe, "-v", "error",
		"-select_streams", "v:0", "-show_entries", "stream=codec_name", "-of", "csv=p=0", recovered[0].Path)
	out, err := probe.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) == "" {
		t.Fatalf("recovered file is not playable: err=%v out=%q", err, out)
	}
}
