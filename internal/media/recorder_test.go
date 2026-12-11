package media

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tiny-rtsp/internal/settings"
)

func TestBuildRecordArgsModes(t *testing.T) {
	now := time.Date(2026, 12, 11, 1, 2, 3, 0, time.UTC)

	// 1. Burn-in single MP4
	args, single, seg := buildRecordArgs(RecordConfig{
		FFmpegPath:        "ffmpeg",
		Caps:              Capabilities{Drawtext: true, Encoders: []string{"libx264"}},
		OutputDir:         "/tmp/rec",
		StreamName:        "front_cam",
		Container:         settings.ContainerMP4,
		SegmentMinutes:    0,
		TimestampEnabled:  true,
		TimestampMode:     settings.TimestampBurnIn,
		TimestampPosition: settings.PosBottomLeft,
		TimestampFormat:   "%Y-%m-%d %H:%M:%S",
		TimestampFontSize: 24,
		Encoder:           settings.EncoderAuto,
		RecordAudio:       true,
		FontFile:          "/usr/share/fonts/test.ttf",
	}, now)
	if seg || !strings.HasSuffix(single, "front_cam_2026-12-11_01-02-03.mp4") {
		t.Fatalf("unexpected single path=%q seg=%v", single, seg)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"-vf drawtext=",
		"-c:v libx264",
		"-movflags +frag_keyframe+empty_moov+default_base_moof",
		"-c:a copy",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in args: %s", want, joined)
		}
	}

	// 2. Copy + SRT segmented MKV
	args2, single2, seg2 := buildRecordArgs(RecordConfig{
		FFmpegPath:       "ffmpeg",
		Caps:             Capabilities{Drawtext: true, Encoders: []string{"libx264"}},
		OutputDir:        "/tmp/rec",
		StreamName:       "gate/cam:1",
		Container:        settings.ContainerMKV,
		SegmentMinutes:   30,
		TimestampEnabled: true,
		TimestampMode:    settings.TimestampCopySRT,
		RecordAudio:      false,
	}, now)
	if !seg2 || single2 != "" {
		t.Fatalf("expected segmented mode, single=%q seg=%v", single2, seg2)
	}
	if !slices.Contains(args2, "copy") || !slices.Contains(args2, "matroska") || !slices.Contains(args2, "-an") {
		t.Fatalf("expected copy+matroska+-an in args2: %v", args2)
	}
}

func TestSRTTimestampLoopAndPrune(t *testing.T) {
	dir := t.TempDir()
	vid := filepath.Join(dir, "cam_2026-12-11_01-00-00.mp4")
	if err := os.WriteFile(vid, []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		runSRTTimestampLoop(stop, RecordConfig{
			OutputDir:       dir,
			StreamName:      "cam",
			TimestampFormat: "%Y-%m-%d %H:%M:%S",
		}, vid, time.Now())
	}()

	time.Sleep(150 * time.Millisecond)
	close(stop)
	<-done

	srtData, err := os.ReadFile(strings.TrimSuffix(vid, ".mp4") + ".srt")
	if err != nil {
		t.Fatalf("read srt: %v", err)
	}
	if !strings.Contains(string(srtData), "00:00:00,000 --> 00:00:01,000") {
		t.Fatalf("unexpected srt contents: %q", string(srtData))
	}

	// Retention pruning test
	for i := range 4 {
		p := filepath.Join(dir, time.Now().Add(time.Duration(i)*time.Second).Format("cam_15-04-05")+".mp4")
		_ = os.WriteFile(p, []byte("x"), 0o644)
		_ = os.WriteFile(strings.TrimSuffix(p, ".mp4")+".srt", []byte("x"), 0o644)
		now := time.Now().Add(time.Duration(i) * time.Minute)
		_ = os.Chtimes(p, now, now)
	}
	if err := PruneOldRecordings(dir, 2, ""); err != nil {
		t.Fatalf("PruneOldRecordings: %v", err)
	}
	remaining := ListRecentRecordings(dir, 0)
	if len(remaining) != 2 {
		t.Fatalf("expected 2 remaining recordings after prune, got %d", len(remaining))
	}
}
