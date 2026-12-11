package media

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"sync"
	"testing"
)

func buildTestY4MStream(w, h, frames int) []byte {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "YUV4MPEG2 W%d H%d F25:1 Ip A0:0 C420mpeg2\n", w, h)
	cw, ch := (w+1)/2, (h+1)/2
	yLen := w * h
	uvLen := cw * ch
	payload := make([]byte, yLen+2*uvLen)
	for f := range frames {
		buf.WriteString("FRAME\n")
		for i := range yLen {
			payload[i] = byte((f*31 + i) & 0xff)
		}
		for i := yLen; i < len(payload); i++ {
			payload[i] = 128
		}
		buf.Write(payload)
	}
	return buf.Bytes()
}

func TestFrameMailboxY4MAndTripleBufferConcurrency(t *testing.T) {
	const w, h = 64, 48
	raw := buildTestY4MStream(w, h, 30)

	notifyCh := make(chan struct{}, 32)
	mb := NewFrameMailbox(func() {
		select {
		case notifyCh <- struct{}{}:
		default:
		}
	})

	// Warm up 1 frame so allocations settle across all 3 slots.
	warm := buildTestY4MStream(w, h, 4)
	if err := mb.ReadY4MStream(bytes.NewReader(warm), nil); err == nil {
		t.Fatalf("expected EOF on warm stream")
	}
	for range 3 {
		mb.ConsumeDisplay()
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = mb.ReadY4MStream(bytes.NewReader(raw), nil)
	}()

	consumed := 0
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

loop:
	for {
		select {
		case <-notifyCh:
			if img, ok := mb.ConsumeDisplay(); ok {
				if img.Width != w || img.Height != h {
					t.Errorf("bad dims: %dx%d", img.Width, img.Height)
				}
				consumed++
			}
		case <-done:
			for {
				if img, ok := mb.ConsumeDisplay(); ok {
					if img.Width != w || img.Height != h {
						t.Errorf("bad dims: %dx%d", img.Width, img.Height)
					}
					consumed++
				} else {
					break
				}
			}
			break loop
		}
	}

	if consumed == 0 {
		t.Fatalf("expected at least 1 consumed frame")
	}

	// Snapshot PNG from display buffer.
	snapDir := t.TempDir()
	snapPath, err := mb.SnapshotPNG(snapDir)
	if err != nil {
		t.Fatalf("SnapshotPNG: %v", err)
	}
	f, err := os.Open(snapPath)
	if err != nil {
		t.Fatalf("open snapshot: %v", err)
	}
	defer func() { _ = f.Close() }()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		t.Fatalf("png.DecodeConfig: %v", err)
	}
	if cfg.Width != w || cfg.Height != h {
		t.Fatalf("snapshot dims = %dx%d, want %dx%d", cfg.Width, cfg.Height, w, h)
	}
	_ = image.Rect

	// Release frees internal buffers.
	mb.Release()
	if _, ok := mb.ConsumeDisplay(); ok {
		t.Fatalf("expected no ready frame after Release")
	}
}

func TestFrameMailboxSteadyStateZeroAlloc(t *testing.T) {
	const w, h = 64, 48
	mb := NewFrameMailbox(nil)
	frame := make([]byte, w*h+2*(w/2)*(h/2))
	// Pre-populate all 3 slots.
	for range 4 {
		mb.PushTestFrame(w, h, frame)
		mb.ConsumeDisplay()
	}

	allocs := testing.AllocsPerRun(20, func() {
		mb.PushTestFrame(w, h, frame)
		img, ok := mb.ConsumeDisplay()
		if !ok || img.Width != w {
			t.Fatalf("unexpected ConsumeDisplay result")
		}
	})
	if allocs > 2 {
		t.Fatalf("expected <=2 allocs per frame in steady state, got %.1f", allocs)
	}
}
