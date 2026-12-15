package media

import (
	"math"
	"slices"
	"testing"
	"time"
)

func TestBuildPreviewArgsUsesVFR(t *testing.T) {
	argsNew := buildPreviewArgs(720, 2, true)
	if !slices.Contains(argsNew, "-fps_mode") {
		t.Fatalf("expected -fps_mode flag when supportsFPSMode=true, got %v", argsNew)
	}
	idx := slices.Index(argsNew, "-fps_mode")
	if idx < 0 || idx+1 >= len(argsNew) || argsNew[idx+1] != "vfr" {
		t.Fatalf("expected -fps_mode vfr, got %v", argsNew)
	}

	argsOld := buildPreviewArgs(720, 2, false)
	if !slices.Contains(argsOld, "-vsync") {
		t.Fatalf("expected -vsync flag when supportsFPSMode=false, got %v", argsOld)
	}
	idx = slices.Index(argsOld, "-vsync")
	if idx < 0 || idx+1 >= len(argsOld) || argsOld[idx+1] != "vfr" {
		t.Fatalf("expected -vsync vfr, got %v", argsOld)
	}
}

func TestPreviewRunnerRecordFrameFPS(t *testing.T) {
	p := NewPreviewRunner(nil, nil, nil)
	base := time.Now().Add(-1500 * time.Millisecond)

	// 40 fps cadence over 1 second -> ~40 fps.
	for i := range 41 {
		p.recordFrameFPS(base.Add(time.Duration(i) * 25 * time.Millisecond))
	}
	_, _, fps := p.Metrics()
	if math.Abs(fps-40.0) > 1.5 {
		t.Fatalf("expected ~40 fps, got %.2f", fps)
	}

	// Long background/stall gap (>5s) resets window instead of skewing subsequent FPS.
	p2 := NewPreviewRunner(nil, nil, nil)
	p2.recordFrameFPS(time.Now().Add(-30 * time.Minute))
	resumed := time.Now()
	p2.recordFrameFPS(resumed)
	for i := 1; i <= 40; i++ {
		p2.recordFrameFPS(resumed.Add(time.Duration(i) * 25 * time.Millisecond))
	}
	_, _, fps = p2.Metrics()
	if math.Abs(fps-40.0) > 1.5 {
		t.Fatalf("expected ~40 fps after resume gap, got %.2f", fps)
	}

	// Backward clock jump resets FPS cleanly.
	p2.recordFrameFPS(resumed.Add(-10 * time.Second))
	_, _, fps = p2.Metrics()
	if fps != 0 {
		t.Fatalf("expected 0 fps on backward clock jump, got %.2f", fps)
	}
}
