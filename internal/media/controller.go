package media

import (
	"context"
	"errors"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/applog"
	"tiny-rtsp/internal/settings"
)

type Telemetry struct {
	State          ConnState
	Connected      bool
	LastError      string
	ReconnectCount int

	Recording      bool
	RecordDuration time.Duration
	RecordBytes    int64
	RecordFile     string

	ResolutionW int
	ResolutionH int
	FPS         float64
	BitrateBps  uint64

	RSSBytes  uint64
	HeapBytes uint64

	PreviewActive bool
	PreviewPaused bool
	Muted         bool

	FFmpegReady bool
	HWEncoder   string
	RecentFiles []RecordingFile
}

// StreamController coordinates a single RTSP ingest, MPEG-TS fan-out hub,
// on-demand preview/audio runners, and crash-safe timestamped recording.
type StreamController struct {
	mu          sync.Mutex
	binaries    Binaries
	caps        Capabilities
	capsProbed  bool
	logger      *applog.Logger
	hub         *TSHub
	mailbox     *FrameMailbox
	ingest      *IngestRunner
	preview     *PreviewRunner
	audio       *AudioMonitor
	recorder    *RecorderRunner
	bitrate     BitrateTracker
	cfg         settings.Settings
	activeURL   string
	activeTrans settings.Transport

	connected     bool
	windowVisible bool
	previewPaused bool
	muted         bool

	onTelemetry   func(Telemetry)
	telemetryStop chan struct{}
	telemetryDone chan struct{}
	closed        bool
}

func NewStreamController(
	bins Binaries,
	cfg settings.Settings,
	logger *applog.Logger,
	onFrame func(),
	onTelemetry func(Telemetry),
) *StreamController {
	hub := NewTSHub()
	mb := NewFrameMailbox(onFrame)
	sc := &StreamController{
		binaries:      bins,
		logger:        logger,
		hub:           hub,
		mailbox:       mb,
		ingest:        NewIngestRunner(hub, logger),
		preview:       NewPreviewRunner(hub, mb, logger),
		audio:         NewAudioMonitor(hub, logger),
		recorder:      NewRecorderRunner(hub, logger),
		cfg:           cfg.Clone(),
		windowVisible: true,
		previewPaused: false,
		muted:         true,
		onTelemetry:   onTelemetry,
		telemetryStop: make(chan struct{}),
		telemetryDone: make(chan struct{}),
	}

	if bins.Ready() {
		go sc.probeCapsBackground()
	}
	go sc.runTelemetryLoop()
	return sc
}

func (sc *StreamController) probeCapsBackground() {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	caps := ProbeCapabilities(ctx, sc.binaries.FFmpeg)
	sc.mu.Lock()
	sc.caps = caps
	sc.capsProbed = true
	sc.mu.Unlock()
}

func (sc *StreamController) ensureCapabilities() Capabilities {
	sc.mu.Lock()
	probed := sc.capsProbed
	caps := sc.caps
	ffmpegPath := sc.binaries.FFmpeg
	sc.mu.Unlock()
	if probed {
		return caps
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	caps = ProbeCapabilities(ctx, ffmpegPath)
	sc.mu.Lock()
	sc.caps = caps
	sc.capsProbed = true
	sc.mu.Unlock()
	return caps
}

func (sc *StreamController) SetFrameNotify(fn func()) {
	sc.mailbox.SetNotify(fn)
}

func (sc *StreamController) SetTelemetryNotify(fn func(Telemetry)) {
	sc.mu.Lock()
	sc.onTelemetry = fn
	sc.mu.Unlock()
}

func (sc *StreamController) ConsumeDisplayFrame() (*ui.YUVImage, bool) {
	return sc.mailbox.ConsumeDisplay()
}

func (sc *StreamController) UpdateSettings(cfg settings.Settings) {
	sc.mu.Lock()
	sc.cfg = cfg.Clone()
	sc.reconcileMediaLocked()
	sc.mu.Unlock()
	sc.emitTelemetry()
}

func (sc *StreamController) Connect(rawURL string, transport settings.Transport) error {
	urlStr := strings.TrimSpace(rawURL)
	if urlStr == "" {
		return errors.New("stream URL is empty")
	}

	sc.mu.Lock()
	if sc.closed {
		sc.mu.Unlock()
		return errors.New("controller is closed")
	}
	if !sc.binaries.Ready() {
		sc.mu.Unlock()
		return errors.New("ffmpeg binary not found")
	}
	if transport != settings.TransportUDP {
		transport = settings.TransportTCP
	}
	sc.activeURL = urlStr
	sc.activeTrans = transport
	sc.connected = true
	sc.previewPaused = false
	recAudio := sc.cfg.RecordAudio
	ffmpegPath := sc.binaries.FFmpeg
	sc.mu.Unlock()

	sc.ingest.Start(IngestConfig{
		FFmpegPath:  ffmpegPath,
		URL:         urlStr,
		Transport:   transport,
		RecordAudio: recAudio,
	})

	sc.mu.Lock()
	sc.reconcileMediaLocked()
	sc.mu.Unlock()

	sc.emitTelemetry()
	return nil
}

func (sc *StreamController) Disconnect() {
	sc.recorder.Stop()
	sc.audio.Stop()
	sc.preview.Stop()
	sc.ingest.Stop()

	sc.mu.Lock()
	sc.connected = false
	sc.mu.Unlock()

	sc.emitTelemetry()
}

func (sc *StreamController) StartRecording() error {
	sc.mu.Lock()
	if sc.closed {
		sc.mu.Unlock()
		return errors.New("controller is closed")
	}
	if !sc.binaries.Ready() {
		sc.mu.Unlock()
		return errors.New("ffmpeg binary not found")
	}
	connected := sc.connected
	urlStr := sc.activeURL
	if urlStr == "" {
		urlStr = strings.TrimSpace(sc.cfg.LastURL)
	}
	tr := sc.activeTrans
	if tr == "" {
		tr = sc.cfg.Transport
	}
	cfg := sc.cfg.Clone()
	ffmpegPath := sc.binaries.FFmpeg
	sc.mu.Unlock()

	if urlStr == "" {
		return errors.New("stream URL is empty")
	}

	if !connected {
		if err := sc.Connect(urlStr, tr); err != nil {
			return err
		}
	}

	caps := sc.ensureCapabilities()
	streamName := settings.SuggestStreamName(urlStr)
	for _, p := range cfg.Streams {
		if strings.TrimSpace(p.URL) == urlStr && strings.TrimSpace(p.Name) != "" {
			streamName = p.Name
			break
		}
	}

	err := sc.recorder.Start(RecordConfig{
		FFmpegPath:        ffmpegPath,
		Caps:              caps,
		OutputDir:         cfg.OutputDir,
		StreamName:        streamName,
		Container:         cfg.Container,
		SegmentMinutes:    cfg.SegmentMinutes,
		TimestampEnabled:  cfg.TimestampEnabled,
		TimestampMode:     cfg.TimestampMode,
		TimestampPosition: cfg.TimestampPosition,
		TimestampFormat:   cfg.TimestampFormat,
		TimestampFontSize: cfg.TimestampFontSize,
		Encoder:           cfg.Encoder,
		RecordAudio:       cfg.RecordAudio,
		MaxRetentionFiles: cfg.MaxRetentionFiles,
	})
	sc.emitTelemetry()
	return err
}

func (sc *StreamController) StopRecording() {
	sc.recorder.Stop()
	sc.emitTelemetry()
}

func (sc *StreamController) IsRecording() bool {
	return sc.recorder.Active()
}

func (sc *StreamController) SetWindowVisible(visible bool) {
	sc.mu.Lock()
	if sc.windowVisible == visible {
		sc.mu.Unlock()
		return
	}
	sc.windowVisible = visible
	shouldFree := !visible && sc.cfg.PausePreviewInBackground
	sc.reconcileMediaLocked()
	sc.mu.Unlock()

	if shouldFree {
		go func() {
			runtime.GC()
			debug.FreeOSMemory()
		}()
	}
	sc.emitTelemetry()
}

func (sc *StreamController) TogglePreviewPause() bool {
	sc.mu.Lock()
	sc.previewPaused = !sc.previewPaused
	paused := sc.previewPaused
	sc.reconcileMediaLocked()
	sc.mu.Unlock()
	sc.emitTelemetry()
	return paused
}

func (sc *StreamController) ToggleMute() bool {
	sc.mu.Lock()
	sc.muted = !sc.muted
	muted := sc.muted
	sc.reconcileMediaLocked()
	sc.mu.Unlock()
	sc.emitTelemetry()
	return muted
}

func (sc *StreamController) SaveSnapshot() (string, error) {
	sc.mu.Lock()
	outDir := sc.cfg.OutputDir
	sc.mu.Unlock()
	return sc.mailbox.SnapshotPNG(outDir)
}

func (sc *StreamController) reconcileMediaLocked() {
	if sc.closed || !sc.connected || !sc.binaries.Ready() {
		sc.audio.Stop()
		sc.preview.Stop()
		return
	}

	wantPreview := !sc.previewPaused && (sc.windowVisible || !sc.cfg.PausePreviewInBackground)
	if wantPreview {
		if !sc.preview.Active() {
			sc.preview.Start(sc.binaries.FFmpeg, sc.cfg.PreviewMaxHeight)
		}
		if !sc.muted && sc.windowVisible && sc.cfg.RecordAudio {
			if !sc.audio.Active() {
				sc.audio.Start(sc.binaries.FFmpeg)
			}
		} else {
			sc.audio.Stop()
		}
	} else {
		sc.audio.Stop()
		sc.preview.Stop()
	}
}

func (sc *StreamController) SnapshotTelemetry() Telemetry {
	sc.mu.Lock()
	connected := sc.connected
	previewPaused := sc.previewPaused
	muted := sc.muted
	ffmpegReady := sc.binaries.Ready()
	outDir := sc.cfg.OutputDir
	caps := sc.caps
	preferCPU := sc.cfg.Encoder == settings.EncoderLibx264
	sc.mu.Unlock()

	connState, ingestErr, reconnects := sc.ingest.Snapshot()
	recActive, recDur, recBytes, recFile, recErr := sc.recorder.Stats()
	w, h, fps := sc.preview.Metrics()
	bps := sc.bitrate.Sample(sc.hub.TotalBytes(), time.Now())
	rss, heap := ReadMemoryUsage()

	lastErr := ingestErr
	if recErr != "" {
		lastErr = recErr
	}

	return Telemetry{
		State:          connState,
		Connected:      connected,
		LastError:      lastErr,
		ReconnectCount: reconnects,
		Recording:      recActive,
		RecordDuration: recDur,
		RecordBytes:    recBytes,
		RecordFile:     recFile,
		ResolutionW:    w,
		ResolutionH:    h,
		FPS:            fps,
		BitrateBps:     bps,
		RSSBytes:       rss,
		HeapBytes:      heap,
		PreviewActive:  sc.preview.Active(),
		PreviewPaused:  previewPaused,
		Muted:          muted,
		FFmpegReady:    ffmpegReady,
		HWEncoder:      caps.BestEncoder(preferCPU),
		RecentFiles:    ListRecentRecordings(outDir, 10),
	}
}

func (sc *StreamController) emitTelemetry() {
	sc.mu.Lock()
	cb := sc.onTelemetry
	closed := sc.closed
	sc.mu.Unlock()
	if cb != nil && !closed {
		cb(sc.SnapshotTelemetry())
	}
}

func (sc *StreamController) runTelemetryLoop() {
	defer close(sc.telemetryDone)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-sc.telemetryStop:
			return
		case <-ticker.C:
			sc.emitTelemetry()
		}
	}
}

func (sc *StreamController) Shutdown(timeout time.Duration) {
	sc.mu.Lock()
	if sc.closed {
		sc.mu.Unlock()
		return
	}
	sc.closed = true
	sc.connected = false
	close(sc.telemetryStop)
	sc.mu.Unlock()

	<-sc.telemetryDone

	done := make(chan struct{})
	go func() {
		defer close(done)
		sc.recorder.Stop()
		sc.audio.Stop()
		sc.preview.Stop()
		sc.ingest.Stop()
		sc.hub.Close()
	}()

	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	select {
	case <-done:
	case <-time.After(timeout):
	}
}
