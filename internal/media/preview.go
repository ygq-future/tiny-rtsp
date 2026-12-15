package media

import (
	"context"
	"fmt"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"tiny-rtsp/internal/applog"
)

type PreviewRunner struct {
	hub     *TSHub
	mailbox *FrameMailbox
	logger  *applog.Logger

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	active bool

	width  atomic.Int32
	height atomic.Int32

	fpsMu      sync.Mutex
	fpsFrames  int
	fpsStarted time.Time
	fpsValue   float64
}

func NewPreviewRunner(hub *TSHub, mailbox *FrameMailbox, logger *applog.Logger) *PreviewRunner {
	return &PreviewRunner{
		hub:     hub,
		mailbox: mailbox,
		logger:  logger,
	}
}

func buildPreviewArgs(maxHeight, threads int, supportsFPSMode bool) []string {
	if threads <= 0 {
		threads = 2
	}
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-nostdin",
		"-fflags", "+nobuffer+discardcorrupt",
		"-flags", "low_delay",
		"-probesize", "200000",
		"-analyzeduration", "200000",
		"-threads", fmt.Sprintf("%d", threads),
		"-f", "mpegts",
		"-i", "pipe:0",
		"-an",
	}
	if maxHeight > 0 {
		args = append(args, "-vf", fmt.Sprintf("scale=-2:'min(ih,%d)'", maxHeight))
	}
	args = append(args, "-pix_fmt", "yuv420p")
	// Prevent yuv4mpegpipe from duplicating frames across PTS jumps after reconnect/background.
	if supportsFPSMode {
		args = append(args, "-fps_mode", "vfr")
	} else {
		args = append(args, "-vsync", "vfr")
	}
	args = append(args,
		"-f", "yuv4mpegpipe",
		"pipe:1",
	)
	return args
}

func (p *PreviewRunner) Start(ffmpegPath string, maxHeight int, threads ...int) {
	p.Stop()
	if ffmpegPath == "" {
		return
	}
	th := 2
	if len(threads) > 0 && threads[0] > 0 {
		th = threads[0]
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	p.mu.Lock()
	p.cancel = cancel
	p.done = done
	p.active = true
	p.mu.Unlock()

	go p.runLoop(ctx, done, ffmpegPath, maxHeight, th)
}

func (p *PreviewRunner) Stop() {
	p.mu.Lock()
	cancel := p.cancel
	done := p.done
	p.cancel = nil
	p.done = nil
	p.active = false
	p.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
	p.width.Store(0)
	p.height.Store(0)
	p.resetFPS()
	if p.mailbox != nil {
		p.mailbox.Release()
	}
}

func (p *PreviewRunner) resetFPS() {
	p.fpsMu.Lock()
	p.fpsFrames = 0
	p.fpsStarted = time.Time{}
	p.fpsValue = 0
	p.fpsMu.Unlock()
}

func (p *PreviewRunner) recordFrameFPS(now time.Time) {
	p.fpsMu.Lock()
	if p.fpsStarted.IsZero() || now.Before(p.fpsStarted) || now.Sub(p.fpsStarted) > 5*time.Second {
		if !p.fpsStarted.IsZero() && now.Before(p.fpsStarted) {
			p.fpsValue = 0
		}
		p.fpsStarted = now
		p.fpsFrames = 1
	} else {
		p.fpsFrames++
		dt := now.Sub(p.fpsStarted).Seconds()
		if dt >= 1.0 {
			p.fpsValue = float64(p.fpsFrames) / dt
			p.fpsFrames = 0
			p.fpsStarted = now
		}
	}
	p.fpsMu.Unlock()
}

func (p *PreviewRunner) Active() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.active
}

func (p *PreviewRunner) Metrics() (width, height int, fps float64) {
	width = int(p.width.Load())
	height = int(p.height.Load())
	p.fpsMu.Lock()
	if !p.fpsStarted.IsZero() && time.Since(p.fpsStarted) > 3*time.Second {
		p.fpsValue = 0
	}
	fps = p.fpsValue
	p.fpsMu.Unlock()
	return width, height, fps
}

func (p *PreviewRunner) runLoop(ctx context.Context, done chan struct{}, ffmpegPath string, maxHeight, threads int) {
	defer close(done)
	stderrRing := newRingStderr(4 * 1024)
	supportsFPSMode := probeFPSMode(ctx, ffmpegPath)

	for {
		if ctx.Err() != nil {
			return
		}
		stderrRing.Reset()
		_ = p.runOnce(ctx, ffmpegPath, maxHeight, threads, supportsFPSMode, stderrRing)
		if ctx.Err() != nil {
			return
		}
		timer := time.NewTimer(500 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (p *PreviewRunner) runOnce(ctx context.Context, ffmpegPath string, maxHeight, threads int, supportsFPSMode bool, stderrRing *ringStderr) error {
	p.resetFPS()

	sub, unsub := p.hub.Subscribe("preview")
	defer unsub()

	procCtx, procCancel := context.WithCancel(ctx)
	defer procCancel()

	cmd := exec.CommandContext(procCtx, ffmpegPath, buildPreviewArgs(maxHeight, threads, supportsFPSMode)...)
	configureBackgroundCmd(cmd)
	cmd.Stderr = stderrRing

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return err
	}

	if err := cmd.Start(); err != nil {
		return err
	}

	// Feed MPEG-TS chunks into preview FFmpeg stdin.
	var pipeWG sync.WaitGroup
	pipeWG.Go(func() {
		_ = PipeSubscriber(sub, stdin, nil)
		// If subscriber closed or pipe failed, ensure subprocess terminates if context alive.
		if procCtx.Err() == nil {
			procCancel()
		}
	})

	// Decode Y4M frames into zero-alloc triple-buffer mailbox.
	readErr := p.mailbox.ReadY4MStream(stdout, func(w, h int) {
		p.width.Store(int32(w))
		p.height.Store(int32(h))
		p.recordFrameFPS(time.Now())
	})

	unsub()
	pipeWG.Wait()
	_ = cmd.Wait()
	return readErr
}
