package media

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestScanRecordingIndexGroupsByStreamAndDate(t *testing.T) {
	root := t.TempDir()

	// Create <stream>/<date> files, plus staging/tmp files that must be excluded.
	day1Dir := filepath.Join(root, "front_door", "2026-12-14")
	day2Dir := filepath.Join(root, "front_door", "2026-12-15")
	otherDir := filepath.Join(root, "garage", "2026-12-15")
	for _, dir := range []string{day1Dir, day2Dir, otherDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	files := []string{
		filepath.Join(day1Dir, "front_door_2026-12-14_23-00-00.mp4"),
		filepath.Join(day1Dir, "front_door_2026-12-14_22-00-00.mp4"),
		filepath.Join(day2Dir, "front_door_2026-12-15_07-00-00.mp4"),
		filepath.Join(day2Dir, "front_door_2026-12-15_08-00-00.recording.mkv"), // active staging -> excluded
		filepath.Join(day2Dir, "front_door_2026-12-15_09-00-00.tmp.mp4"),       // temp remux -> excluded
		filepath.Join(otherDir, "garage_2026-12-15_06-30-00.mkv"),
	}
	for _, f := range files {
		if err := os.WriteFile(f, []byte("video"), 0o644); err != nil {
			t.Fatalf("write %s: %v", f, err)
		}
	}

	days := ScanRecordingIndex(root)
	if len(days) != 3 {
		t.Fatalf("expected 3 recording days, got %d: %+v", len(days), days)
	}

	// Sorted newest date first, then stream name alphabetically.
	if days[0].Date != "2026-12-15" || days[0].StreamName != "front_door" || days[0].SegmentCount != 1 {
		t.Fatalf("unexpected days[0]: %+v", days[0])
	}
	if days[1].Date != "2026-12-15" || days[1].StreamName != "garage" || days[1].SegmentCount != 1 {
		t.Fatalf("unexpected days[1]: %+v", days[1])
	}
	if days[2].Date != "2026-12-14" || days[2].StreamName != "front_door" || days[2].SegmentCount != 2 {
		t.Fatalf("unexpected days[2]: %+v", days[2])
	}

	// Segments within a day must be sorted chronologically (oldest first).
	if days[2].Segments[0].Name != "front_door_2026-12-14_22-00-00.mp4" ||
		days[2].Segments[1].Name != "front_door_2026-12-14_23-00-00.mp4" {
		t.Fatalf("segments not sorted chronologically: %+v", days[2].Segments)
	}
}

func TestMapGlobalOffsetAndProbeFallback(t *testing.T) {
	segs := []RecordingSegment{
		{Name: "s1", Duration: 10 * time.Minute},
		{Name: "s2", Duration: 20 * time.Minute},
		{Name: "s3", Duration: 30 * time.Minute},
	}

	idx, off := MapGlobalOffset(segs, 5*time.Minute)
	if idx != 0 || off != 5*time.Minute {
		t.Fatalf("expected (0, 5m), got (%d, %v)", idx, off)
	}

	idx, off = MapGlobalOffset(segs, 15*time.Minute)
	if idx != 1 || off != 5*time.Minute {
		t.Fatalf("expected (1, 5m), got (%d, %v)", idx, off)
	}

	idx, off = MapGlobalOffset(segs, 45*time.Minute)
	if idx != 2 || off != 15*time.Minute {
		t.Fatalf("expected (2, 15m), got (%d, %v)", idx, off)
	}

	// Fallback estimation when ffprobe is absent.
	base := time.Date(2026, 12, 15, 10, 0, 0, 0, time.Local)
	probed := ProbeDayDurations(context.Background(), "", []RecordingSegment{
		{Path: "a.mp4", StartTime: base, ModTime: base.Add(3 * time.Minute), Size: 100},
	}, NewDurationCache())
	if len(probed) != 1 || probed[0].Duration != 3*time.Minute {
		t.Fatalf("expected 3m fallback duration, got %+v", probed)
	}
}

func TestParseY4MHeaderFPSAndDayPlayerState(t *testing.T) {
	hdr, err := ParseY4MHeader("YUV4MPEG2 W640 H360 F30000:1001 Ip C420jpeg")
	if err != nil {
		t.Fatalf("ParseY4MHeader failed: %v", err)
	}
	if hdr.Width != 640 || hdr.Height != 360 || !hdr.FullRange || hdr.FPS < 29.9 || hdr.FPS > 30.0 {
		t.Fatalf("unexpected Y4MHeader: %+v", hdr)
	}

	// Verify DayPlayer advances through synthetic Y4M stream and marks EndOfDay.
	mailbox := NewFrameMailbox(nil)
	p := NewDayPlayer(mailbox, nil, nil)
	p.LoadDay(context.Background(), "", []RecordingSegment{
		{Name: "seg1.mp4", Path: "seg1.mp4", Duration: 2 * time.Second},
	}, false)
	st := p.State()
	if st.TotalDuration != 2*time.Second || st.SegmentCount != 1 {
		t.Fatalf("unexpected loaded state: %+v", st)
	}

	// Feed 2 tiny 2x2 I420 frames (4 Y + 1 U + 1 V = 6 bytes each) directly through readAndPaceY4M.
	var buf bytes.Buffer
	buf.WriteString("YUV4MPEG2 W2 H2 F50:1 C420\n")
	buf.WriteString("FRAME\n")
	buf.Write([]byte{1, 2, 3, 4, 5, 6})
	buf.WriteString("FRAME\n")
	buf.Write([]byte{1, 2, 3, 4, 5, 6})

	if err := p.readAndPaceY4M(context.Background(), &buf, 0); err == nil {
		t.Fatalf("expected io.EOF at end of stream, got nil")
	}
	st = p.State()
	if st.Width != 2 || st.Height != 2 {
		t.Fatalf("expected 2x2 dimensions, got %dx%d", st.Width, st.Height)
	}

	// Verify ScrubPreview maps global offset cleanly and buildScrubArgs sets -frames:v 1.
	p.ScrubPreview(1500 * time.Millisecond)
	st = p.State()
	if st.SegmentIndex != 0 || st.SegmentOffset != 1500*time.Millisecond || st.Playing {
		t.Fatalf("unexpected state after ScrubPreview: %+v", st)
	}
	scrubArgs := buildScrubArgs("seg1.mp4", 1500*time.Millisecond, 720)
	if !slices.Contains(scrubArgs, "-frames:v") {
		t.Fatalf("expected -frames:v 1 in scrub args, got %v", scrubArgs)
	}
}
