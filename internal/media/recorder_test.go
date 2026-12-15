package media

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tiny-rtsp/internal/settings"
)

func TestSanitizeStreamName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"前门监控 1", "前门监控_1"},
		{`cam/1:2*3?4"5<6>7|8`, "cam_1_2_3_4_5_6_7_8"},
		{"CON", "_CON"},
		{"nul", "_nul"},
		{"  ...---  ", "stream"},
	}
	for _, tc := range cases {
		if got := SanitizeStreamName(tc.in); got != tc.want {
			t.Errorf("SanitizeStreamName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestBuildRecordPlanModes(t *testing.T) {
	now := time.Date(2026, 12, 11, 1, 2, 3, 0, time.UTC)

	// 1. Burn-in + 1080p cap single MP4 -> stages to <stream>/<date>/*.recording.mkv and finalizes to .mp4
	plan := buildRecordPlan(RecordConfig{
		FFmpegPath:        "ffmpeg",
		Caps:              Capabilities{Drawtext: true, SupportsFPSMode: true, Encoders: []string{"libx264"}},
		OutputDir:         "/tmp/rec",
		StreamName:        "front_cam",
		Container:         settings.ContainerMP4,
		SegmentMinutes:    0,
		TimestampEnabled:  true,
		TimestampMode:     settings.TimestampBurnIn,
		TimestampPosition: settings.PosBottomLeft,
		TimestampFontSize: 24,
		MaxHeight:         1080,
		Encoder:           settings.EncoderAuto,
		RecordAudio:       true,
		FontFile:          "/usr/share/fonts/test.ttf",
	}, now)

	wantLive := filepath.Join("/tmp/rec", "front_cam", "2026-12-11", "front_cam_2026-12-11_01-02-03.recording.mkv")
	wantFinal := filepath.Join("/tmp/rec", "front_cam", "2026-12-11", "front_cam_2026-12-11_01-02-03.mp4")
	if plan.segmented || plan.livePath != wantLive || plan.finalPath != wantFinal {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	joined := strings.Join(plan.args, " ")
	for _, want := range []string{
		"-progress pipe:1",
		"scale=-2:'min(ih,1080)':flags=lanczos,drawtext=",
		"-fps_mode vfr",
		"-c:v libx264",
		"-crf 22",
		"-maxrate 4500k",
		"-c:a copy",
		"-f matroska",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in args: %s", want, joined)
		}
	}
	if strings.Contains(joined, "empty_moov") {
		t.Fatalf("must not emit fragmented empty_moov movflags: %s", joined)
	}

	// 2. Copy + SRT segmented MKV at Native quality (MaxHeight == 0)
	plan2 := buildRecordPlan(RecordConfig{
		FFmpegPath:       "ffmpeg",
		Caps:             Capabilities{Drawtext: true, SupportsFPSMode: false, Encoders: []string{"libx264"}},
		OutputDir:        "/tmp/rec",
		StreamName:       "gate/cam:1",
		Container:        settings.ContainerMKV,
		SegmentMinutes:   30,
		TimestampEnabled: true,
		TimestampMode:    settings.TimestampCopySRT,
		MaxHeight:        0,
		RecordAudio:      false,
	}, now)
	if !plan2.segmented || plan2.livePath != "" {
		t.Fatalf("expected segmented mode, got %+v", plan2)
	}
	if !slices.Contains(plan2.args, "copy") || !slices.Contains(plan2.args, "matroska") || !slices.Contains(plan2.args, "-an") {
		t.Fatalf("expected copy+matroska+-an in args2: %v", plan2.args)
	}
	wantPattern := filepath.Join("/tmp/rec", "gate_cam_1", "%Y-%m-%d", "gate_cam_1_%Y-%m-%d_%H-%M-%S.mkv")
	if plan2.args[len(plan2.args)-1] != wantPattern {
		t.Fatalf("pattern = %q, want %q", plan2.args[len(plan2.args)-1], wantPattern)
	}

	// 3. 720p Quality Limit without burn-in still applies Lanczos scaling + sharp CRF 22 re-encode
	plan3 := buildRecordPlan(RecordConfig{
		FFmpegPath:       "ffmpeg",
		Caps:             Capabilities{Drawtext: true, SupportsFPSMode: true, Encoders: []string{"libx264"}},
		OutputDir:        "/tmp/rec",
		StreamName:       "cam720",
		Container:        settings.ContainerMKV,
		TimestampEnabled: false,
		MaxHeight:        720,
		RecordAudio:      true,
	}, now)
	joined3 := strings.Join(plan3.args, " ")
	for _, want := range []string{"scale=-2:'min(ih,720)':flags=lanczos", "-crf 22", "-maxrate 2800k"} {
		if !strings.Contains(joined3, want) {
			t.Fatalf("expected %q in 720p plan: %s", want, joined3)
		}
	}
	if strings.Contains(joined3, "-c:v copy") || strings.Contains(joined3, "drawtext=") {
		t.Fatalf("unexpected copy/drawtext in scale-only 720p plan: %s", joined3)
	}
}

func TestParseProgressTotalSize(t *testing.T) {
	if sz, ok := parseProgressTotalSize("total_size=123456\n"); !ok || sz != 123456 {
		t.Fatalf("got (%d, %v), want (123456, true)", sz, ok)
	}
	if _, ok := parseProgressTotalSize("total_size=N/A"); ok {
		t.Fatalf("expected N/A to be ignored")
	}
	if _, ok := parseProgressTotalSize("out_time_us=500000"); ok {
		t.Fatalf("expected non-total_size line to be ignored")
	}
}

func TestRenameStreamRecordDir(t *testing.T) {
	root := t.TempDir()
	oldDate := DateRecordDir(root, "Old Cam", time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC))
	if err := os.MkdirAll(oldDate, 0o755); err != nil {
		t.Fatal(err)
	}
	oldFile := filepath.Join(oldDate, "Old_Cam_2026-12-10_08-00-00.mp4")
	if err := os.WriteFile(oldFile, []byte("video1"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Direct rename into unused target name
	if err := RenameStreamRecordDir(root, "Old Cam", "前门监控"); err != nil {
		t.Fatalf("RenameStreamRecordDir direct: %v", err)
	}
	if _, err := os.Stat(StreamRecordDir(root, "Old Cam")); !os.IsNotExist(err) {
		t.Fatalf("expected old dir to be gone")
	}
	movedFile := filepath.Join(DateRecordDir(root, "前门监控", time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)), "Old_Cam_2026-12-10_08-00-00.mp4")
	if _, err := os.Stat(movedFile); err != nil {
		t.Fatalf("expected moved file at %s: %v", movedFile, err)
	}

	// Merge rename when destination directory already exists
	otherDate := DateRecordDir(root, "Main Gate", time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC))
	if err := os.MkdirAll(otherDate, 0o755); err != nil {
		t.Fatal(err)
	}
	existingFile := filepath.Join(otherDate, "Main_Gate_2026-12-11_09-00-00.mp4")
	if err := os.WriteFile(existingFile, []byte("video2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RenameStreamRecordDir(root, "前门监控", "Main Gate"); err != nil {
		t.Fatalf("RenameStreamRecordDir merge: %v", err)
	}
	if _, err := os.Stat(existingFile); err != nil {
		t.Fatalf("existing destination file missing after merge: %v", err)
	}
	mergedOld := filepath.Join(DateRecordDir(root, "Main Gate", time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)), "Old_Cam_2026-12-10_08-00-00.mp4")
	if _, err := os.Stat(mergedOld); err != nil {
		t.Fatalf("merged file missing at %s: %v", mergedOld, err)
	}
}

func TestSRTTimestampLoopAndRecursivePrune(t *testing.T) {
	root := t.TempDir()
	date1 := DateRecordDir(root, "cam", time.Date(2026, 12, 10, 1, 0, 0, 0, time.UTC))
	date2 := DateRecordDir(root, "cam", time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC))
	if err := os.MkdirAll(date1, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(date2, 0o755); err != nil {
		t.Fatal(err)
	}

	stagingVid := filepath.Join(date2, "cam_2026-12-11_01-00-00.recording.mkv")
	if err := os.WriteFile(stagingVid, []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		runSRTTimestampLoop(stop, RecordConfig{
			OutputDir:  root,
			StreamName: "cam",
		}, stagingVid, time.Now())
	}()

	time.Sleep(150 * time.Millisecond)
	close(stop)
	<-done

	srtPath := filepath.Join(date2, "cam_2026-12-11_01-00-00.srt")
	srtData, err := os.ReadFile(srtPath)
	if err != nil {
		t.Fatalf("read srt: %v", err)
	}
	if !strings.Contains(string(srtData), "00:00:00,000 --> 00:00:01,000") {
		t.Fatalf("unexpected srt contents: %q", string(srtData))
	}
	_ = os.Remove(stagingVid)
	_ = os.Remove(srtPath)

	// Recursive retention pruning across two date subfolders
	for i := range 4 {
		dir := date1
		if i >= 2 {
			dir = date2
		}
		p := filepath.Join(dir, time.Now().Add(time.Duration(i)*time.Second).Format("cam_15-04-05")+".mp4")
		_ = os.WriteFile(p, []byte("x"), 0o644)
		_ = os.WriteFile(srtPathForVideo(p), []byte("x"), 0o644)
		ts := time.Now().Add(time.Duration(i) * time.Minute)
		_ = os.Chtimes(p, ts, ts)
	}
	streamDir := StreamRecordDir(root, "cam")
	if err := PruneOldRecordings(streamDir, 2, ""); err != nil {
		t.Fatalf("PruneOldRecordings: %v", err)
	}
	remaining := ListRecentRecordings(streamDir, 0)
	if len(remaining) != 2 {
		t.Fatalf("expected 2 remaining recordings after prune, got %d", len(remaining))
	}
	if _, err := os.Stat(date1); !os.IsNotExist(err) {
		t.Fatalf("expected empty old date folder %s to be pruned", date1)
	}
}

type nopWriteCloser struct {
	bytes.Buffer
	closed bool
}

func (n *nopWriteCloser) Close() error {
	n.closed = true
	return nil
}

func TestWallClockGuardSleepResumeAndMidnight(t *testing.T) {
	loc := time.Local

	t.Run("overnight_sleep_trips_and_blocks_post_resume_writes", func(t *testing.T) {
		cur := time.Date(2026, 12, 14, 22, 59, 58, 0, loc)
		var trips atomic.Int32
		var gotJump time.Duration

		g := newWallClockGuard(func() time.Time { return cur }, func(jump time.Duration) {
			trips.Add(1)
			gotJump = jump
		})
		sink := &nopWriteCloser{}
		gw := &guardWriteCloser{w: sink, guard: g}

		// Normal 2s tick while awake: writes succeed and guard does not trip.
		cur = cur.Add(2 * time.Second) // 23:00:00
		if n, err := gw.Write([]byte("pre-sleep")); err != nil || n != len("pre-sleep") {
			t.Fatalf("pre-sleep write failed: n=%d err=%v", n, err)
		}
		if trips.Load() != 0 {
			t.Fatalf("unexpected trip before sleep")
		}

		// Simulate sleep from 23:00:00 to 07:00:00 next day.
		cur = time.Date(2026, 12, 15, 7, 0, 0, 0, loc)
		if _, err := gw.Write([]byte("post-resume")); !errors.Is(err, errWallClockJump) {
			t.Fatalf("expected errWallClockJump after sleep, got %v", err)
		}
		if sink.String() != "pre-sleep" {
			t.Fatalf("post-resume bytes leaked into pre-sleep sink: %q", sink.String())
		}
		if trips.Load() != 1 || gotJump != 8*time.Hour {
			t.Fatalf("expected 1 trip with 8h jump, got trips=%d jump=%v", trips.Load(), gotJump)
		}

		// Subsequent checks/writes remain tripped without re-firing onTrip.
		if !g.check() {
			t.Fatalf("expected check() to remain tripped")
		}
		if _, err := gw.Write([]byte("more")); !errors.Is(err, errWallClockJump) {
			t.Fatalf("expected subsequent write to fail with errWallClockJump, got %v", err)
		}
		if trips.Load() != 1 {
			t.Fatalf("onTrip must fire only once, got %d", trips.Load())
		}
	})

	t.Run("awake_midnight_tick_does_not_spuriously_trip", func(t *testing.T) {
		cur := time.Date(2026, 12, 14, 23, 59, 59, 0, loc)
		var trips atomic.Int32
		g := newWallClockGuard(func() time.Time { return cur }, func(time.Duration) {
			trips.Add(1)
		})

		cur = cur.Add(2 * time.Second) // 00:00:01 next day, normal 2s tick
		if g.check() {
			t.Fatalf("normal 2s tick across midnight must not trip")
		}
		if trips.Load() != 0 {
			t.Fatalf("expected 0 trips, got %d", trips.Load())
		}
	})

	t.Run("short_sleep_across_midnight_trips", func(t *testing.T) {
		cur := time.Date(2026, 12, 14, 23, 59, 55, 0, loc)
		var trips atomic.Int32
		g := newWallClockGuard(func() time.Time { return cur }, func(time.Duration) {
			trips.Add(1)
		})

		cur = cur.Add(10 * time.Second) // 00:00:05 (<15s threshold, but >4s and crossed midnight)
		if !g.check() {
			t.Fatalf("expected short sleep across midnight to trip")
		}
		if trips.Load() != 1 {
			t.Fatalf("expected 1 trip, got %d", trips.Load())
		}
	})

	t.Run("same_day_sleep_and_backward_jump_trip", func(t *testing.T) {
		cur := time.Date(2026, 12, 15, 14, 0, 0, 0, loc)
		g := newWallClockGuard(func() time.Time { return cur }, nil)

		cur = cur.Add(30 * time.Minute)
		if !g.check() {
			t.Fatalf("expected 30m same-day sleep to trip")
		}

		cur2 := time.Date(2026, 12, 15, 14, 0, 0, 0, loc)
		g2 := newWallClockGuard(func() time.Time { return cur2 }, nil)
		cur2 = cur2.Add(-10 * time.Second)
		if !g2.check() {
			t.Fatalf("expected backward clock jump to trip")
		}
	})
}
