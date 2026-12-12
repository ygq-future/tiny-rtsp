package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tiny-rtsp/internal/applog"
	"tiny-rtsp/internal/settings"
)

type ConnState string

const (
	StateIdle         ConnState = "idle"
	StateConnecting   ConnState = "connecting"
	StateLive         ConnState = "live"
	StateReconnecting ConnState = "reconnecting"
	StateError        ConnState = "error"
)

const (
	ingestWatchdogInterval = 2 * time.Second
	ingestStallTimeout     = 15 * time.Second
	maxStderrRingBytes     = 8 * 1024
)

type IngestConfig struct {
	FFmpegPath  string
	URL         string
	Transport   settings.Transport
	RecordAudio bool
}

// buildIngestArgs constructs single-connection, zero-reencode video remux args into MPEG-TS
// while preserving original PTS/DTS cadence and keeping audio synced across RTSP gaps.
func buildIngestArgs(cfg IngestConfig) []string {
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-nostdin",
		"-fflags", "+discardcorrupt",
		"-probesize", "2000000",
		"-analyzeduration", "2000000",
	}

	lower := strings.ToLower(strings.TrimSpace(cfg.URL))
	if strings.HasPrefix(lower, "rtsp://") || strings.HasPrefix(lower, "rtsps://") {
		tr := cfg.Transport
		if tr != settings.TransportUDP {
			tr = settings.TransportTCP
		}
		args = append(args,
			"-rtsp_transport", string(tr),
			"-timeout", "10000000", // 10s I/O timeout in microseconds
			"-max_delay", "500000",
		)
	}

	args = append(args,
		"-i", cfg.URL,
		"-map", "0:v:0",
		"-c:v", "copy",
	)

	if cfg.RecordAudio {
		args = append(args,
			"-map", "0:a:0?",
			"-af", "aresample=async=1:min_hard_comp=0.100000",
			"-c:a", "aac",
			"-ar", "48000",
			"-ac", "2",
			"-b:a", "96k",
		)
	} else {
		args = append(args, "-an")
	}

	args = append(args,
		"-avoid_negative_ts", "make_zero",
		"-max_interleave_delta", "0",
		"-mpegts_flags", "+resend_headers",
		"-f", "mpegts",
		"pipe:1",
	)
	return args
}

// ringStderr keeps at most capBytes of the tail of stderr output for diagnostics.
type ringStderr struct {
	mu  sync.Mutex
	buf []byte
	cap int
}

func newRingStderr(capBytes int) *ringStderr {
	return &ringStderr{cap: capBytes}
}

func (r *ringStderr) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(p) >= r.cap {
		r.buf = append(r.buf[:0], p[len(p)-r.cap:]...)
		return len(p), nil
	}
	if len(r.buf)+len(p) > r.cap {
		drop := len(r.buf) + len(p) - r.cap
		copy(r.buf, r.buf[drop:])
		r.buf = r.buf[:len(r.buf)-drop]
	}
	r.buf = append(r.buf, p...)
	return len(p), nil
}

func (r *ringStderr) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.TrimSpace(string(bytes.TrimSpace(r.buf)))
}

func (r *ringStderr) Reset() {
	r.mu.Lock()
	r.buf = r.buf[:0]
	r.mu.Unlock()
}

type IngestRunner struct {
	hub    *TSHub
	logger *applog.Logger

	mu             sync.RWMutex
	state          ConnState
	lastError      string
	reconnectCount int
	cancel         context.CancelFunc
	done           chan struct{}
}

func NewIngestRunner(hub *TSHub, logger *applog.Logger) *IngestRunner {
	return &IngestRunner{
		hub:    hub,
		logger: logger,
		state:  StateIdle,
	}
}

func (r *IngestRunner) Start(cfg IngestConfig) {
	r.Stop()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	r.mu.Lock()
	r.cancel = cancel
	r.done = done
	r.state = StateConnecting
	r.lastError = ""
	r.reconnectCount = 0
	r.mu.Unlock()

	go r.runLoop(ctx, done, cfg)
}

func (r *IngestRunner) Stop() {
	r.mu.Lock()
	cancel := r.cancel
	done := r.done
	r.cancel = nil
	r.done = nil
	r.state = StateIdle
	r.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (r *IngestRunner) Active() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.cancel != nil
}

func (r *IngestRunner) Snapshot() (state ConnState, lastErr string, reconnects int) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.state, r.lastError, r.reconnectCount
}

func (r *IngestRunner) setState(st ConnState, errMsg string) {
	r.mu.Lock()
	r.state = st
	if errMsg != "" || st == StateLive || st == StateIdle {
		r.lastError = errMsg
	}
	r.mu.Unlock()
}

func (r *IngestRunner) runLoop(ctx context.Context, done chan struct{}, cfg IngestConfig) {
	defer close(done)

	backoffs := []time.Duration{
		1 * time.Second,
		2 * time.Second,
		5 * time.Second,
		10 * time.Second,
		15 * time.Second,
	}
	attempt := 0
	stderrRing := newRingStderr(maxStderrRingBytes)

	for {
		if ctx.Err() != nil {
			r.setState(StateIdle, "")
			return
		}

		if attempt == 0 {
			r.setState(StateConnecting, "")
		} else {
			r.mu.Lock()
			r.reconnectCount++
			r.state = StateReconnecting
			r.mu.Unlock()
		}

		r.hub.ResetStreamState()
		stderrRing.Reset()

		startedAt := time.Now()
		gotBytes, err := r.runSingle(ctx, cfg, stderrRing)
		if ctx.Err() != nil {
			r.setState(StateIdle, "")
			return
		}

		msg := "stream ended"
		if err != nil && !errors.Is(err, io.EOF) {
			msg = err.Error()
		}
		if detail := stderrRing.String(); detail != "" {
			// Keep last line concise for UI.
			lines := strings.Split(detail, "\n")
			lastLine := strings.TrimSpace(lines[len(lines)-1])
			if lastLine != "" {
				msg = lastLine
			}
		}

		if r.logger != nil {
			r.logger.Warnf("ingest disconnected (%s): %s", settings.MaskRTSPURL(cfg.URL), msg)
		}

		if gotBytes && time.Since(startedAt) >= 5*time.Second {
			attempt = 0
		} else if attempt < len(backoffs)-1 {
			attempt++
		}

		r.setState(StateReconnecting, msg)
		wait := backoffs[attempt]
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			r.setState(StateIdle, "")
			return
		case <-timer.C:
		}
	}
}

func (r *IngestRunner) runSingle(ctx context.Context, cfg IngestConfig, stderrRing *ringStderr) (bool, error) {
	procCtx, procCancel := context.WithCancel(ctx)
	defer procCancel()

	args := buildIngestArgs(cfg)
	cmd := exec.CommandContext(procCtx, cfg.FFmpegPath, args...)
	configureBackgroundCmd(cmd)
	cmd.Stderr = stderrRing

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return false, err
	}
	if err := cmd.Start(); err != nil {
		return false, fmt.Errorf("ffmpeg start: %w", err)
	}

	var lastByteNs atomic.Int64
	lastByteNs.Store(time.Now().UnixNano())
	var gotAny atomic.Bool
	var stalled atomic.Bool

	watchdogStop := make(chan struct{})
	var wdWG sync.WaitGroup
	wdWG.Go(func() {
		ticker := time.NewTicker(ingestWatchdogInterval)
		defer ticker.Stop()
		for {
			select {
			case <-watchdogStop:
				return
			case <-procCtx.Done():
				return
			case now := <-ticker.C:
				last := time.Unix(0, lastByteNs.Load())
				if now.Sub(last) > ingestStallTimeout {
					stalled.Store(true)
					procCancel()
					return
				}
			}
		}
	})

	// PumpReader only returns on error (never a nil error), so an !errors.Is(io.EOF)
	// check is sufficient here.
	pumpErr := r.hub.PumpReader(stdout, func(n int) {
		if n > 0 {
			lastByteNs.Store(time.Now().UnixNano())
			if !gotAny.Swap(true) {
				r.setState(StateLive, "")
				if r.logger != nil {
					r.logger.Infof("ingest live: %s", settings.MaskRTSPURL(cfg.URL))
				}
			}
		}
	})

	close(watchdogStop)
	wdWG.Wait()

	waitErr := cmd.Wait()
	if stalled.Load() {
		return gotAny.Load(), fmt.Errorf("stream stalled for >%s", ingestStallTimeout)
	}
	if !errors.Is(pumpErr, io.EOF) {
		return gotAny.Load(), pumpErr
	}
	return gotAny.Load(), waitErr
}
