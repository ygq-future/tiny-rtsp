package ui

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/media"
	"tiny-rtsp/internal/settings"
)

func TestAppStateReplayDateSelectionAndSpeed(t *testing.T) {
	outDir := t.TempDir()
	day1 := filepath.Join(outDir, "cam1", "2026-12-14")
	day2 := filepath.Join(outDir, "cam1", "2026-12-15")
	if err := os.MkdirAll(day1, 0o755); err != nil {
		t.Fatalf("mkdir day1: %v", err)
	}
	if err := os.MkdirAll(day2, 0o755); err != nil {
		t.Fatalf("mkdir day2: %v", err)
	}
	if err := os.WriteFile(filepath.Join(day1, "cam1_2026-12-14_22-00-00.mp4"), []byte("a"), 0o644); err != nil {
		t.Fatalf("write day1: %v", err)
	}
	if err := os.WriteFile(filepath.Join(day2, "cam1_2026-12-15_08-00-00.mp4"), []byte("b"), 0o644); err != nil {
		t.Fatalf("write day2: %v", err)
	}

	cfg := settings.Default(outDir)
	st := NewAppState(cfg, "1.0.0", false, AppHooks{})
	defer st.stopReplayPlayback()

	st.ToggleReplayMode()
	if !st.ReplayOpen.Peek() {
		t.Fatalf("expected ReplayOpen=true after ToggleReplayMode")
	}
	if got := st.ReplayStreams.Peek(); len(got) != 1 || got[0] != "cam1" {
		t.Fatalf("expected stream cam1, got %v", got)
	}
	if got := st.ReplaySelectedDate.Peek(); got != "2026-12-15" {
		t.Fatalf("expected newest date 2026-12-15 selected, got %q", got)
	}

	st.SelectReplayDate("2026-12-14")
	if got := st.ReplaySelectedDate.Peek(); got != "2026-12-14" {
		t.Fatalf("expected 2026-12-14 selected, got %q", got)
	}

	st.ReplayCycleSpeed()
	if got := st.ReplaySpeed.Peek(); got != 2.0 {
		t.Fatalf("expected speed 2.0, got %.1f", got)
	}
	st.ReplayCycleSpeed()
	if got := st.ReplaySpeed.Peek(); got != 4.0 {
		t.Fatalf("expected speed 4.0, got %.1f", got)
	}
	st.ReplayCycleSpeed()
	if got := st.ReplaySpeed.Peek(); got != 1.0 {
		t.Fatalf("expected speed 1.0, got %.1f", got)
	}

	st.ToggleReplayMode()
	if st.ReplayOpen.Peek() {
		t.Fatalf("expected ReplayOpen=false after closing replay mode")
	}
}

func TestReplayScrubberDragAndThumbAlignment(t *testing.T) {
	outDir := t.TempDir()
	cfg := settings.Default(outDir)
	st := NewAppState(cfg, "1.0.0", false, AppHooks{})
	defer st.stopReplayPlayback()

	// Seed replay state with a 100s segment directly so scrubber is rendered immediately.
	st.ReplayOpen.Set(true)
	st.ReplayStreams.Set([]string{"cam1"})
	st.ReplaySelectedStream.Set("cam1")
	st.ReplaySelectedDate.Set("2026-12-15")
	segs := []media.RecordingSegment{
		{Name: "cam1_2026-12-15_08-00-00.mp4", Path: filepath.Join(outDir, "a.mp4"), Duration: 100 * time.Second},
	}
	st.ReplaySegments.Set(segs)
	st.ReplayDuration.Set(100 * time.Second)
	st.ReplayPos.Set(0)
	st.replayPlayer.LoadDay(t.Context(), "", segs, false)

	tt := ui.NewTester(ShellView(st), 1000, 680)
	defer tt.Close()
	tt.Advance(50 * time.Millisecond)

	tb, ok := tt.Find("replay-scrubber")
	if !ok {
		t.Fatal("replay-scrubber not found")
	}
	thb, ok := tt.Find("replay-scrubber-thumb")
	if !ok {
		t.Fatal("replay-scrubber-thumb not found")
	}
	if tb.W < 200 {
		t.Fatalf("expected wide scrubber track, got %+v", tb)
	}
	// Verify thumb is vertically centered on the track (within 1px).
	trackCenterY := tb.Y + tb.H/2
	thumbCenterY := thb.Y + thb.H/2
	if math.Abs(float64(trackCenterY-thumbCenterY)) > 1.0 {
		t.Fatalf("thumb vertically misaligned: trackCenterY=%.1f thumbCenterY=%.1f (track=%+v thumb=%+v)", trackCenterY, thumbCenterY, tb, thb)
	}

	// Grab the thumb directly at 0% and drag to 25% then 75%, verifying IgnoreInput passthrough.
	const thumbPad float32 = 7
	usable := tb.W - 2*thumbPad
	pThumb0 := ui.Point{X: thb.X + thb.W/2, Y: thumbCenterY}
	p25 := ui.Point{X: tb.X + thumbPad + usable*0.25, Y: trackCenterY}
	p75 := ui.Point{X: tb.X + thumbPad + usable*0.75, Y: trackCenterY}

	tt.Press(pThumb0, 0)
	tt.MoveTo(p25)
	tt.Advance(32 * time.Millisecond)
	pos25 := st.ReplayPos.Peek()
	if math.Abs(pos25.Seconds()-25.0) > 2.0 {
		t.Fatalf("after dragging thumb to 25%%, expected ~25s, got %v", pos25)
	}

	tt.MoveTo(p75)
	tt.Advance(32 * time.Millisecond)
	pos75 := st.ReplayPos.Peek()
	if math.Abs(pos75.Seconds()-75.0) > 2.0 {
		t.Fatalf("after dragging thumb to 75%%, expected ~75s, got %v", pos75)
	}

	// Thumb center X must align with p75.X within 2px.
	thb75, ok := tt.Find("replay-scrubber-thumb")
	if !ok {
		t.Fatal("replay-scrubber-thumb not found after drag")
	}
	thumbCenterX := thb75.X + thb75.W/2
	if math.Abs(float64(thumbCenterX-p75.X)) > 2.0 {
		t.Fatalf("thumb X misaligned after drag: thumbCenterX=%.1f want=%.1f (track=%+v thumb=%+v)", thumbCenterX, p75.X, tb, thb75)
	}

	tt.Release(p75)
	tt.Advance(32 * time.Millisecond)
}
