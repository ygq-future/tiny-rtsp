package media

import (
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/applog"
	"tiny-rtsp/internal/settings"
)

// PaneTelemetry holds live health, resolution, recording, and playback telemetry for one stream pane.
type PaneTelemetry struct {
	PaneID         string
	StreamID       string
	StreamName     string
	URL            string
	Transport      settings.Transport
	State          ConnState
	Connected      bool
	LastError      string
	ReconnectCount int
	Recording      bool
	RecordDuration time.Duration
	RecordBytes    int64
	RecordFile     string
	ResolutionW    int
	ResolutionH    int
	FPS            float64
	BitrateBps     uint64
	PreviewActive  bool
	PreviewPaused  bool
	BackgroundShed bool
	Muted          bool
}

// StreamSession owns a single RTSP ingest, TSHub fan-out, preview decoder, audio monitor, and recorder.
type StreamSession struct {
	id     string
	logger *applog.Logger

	mu            sync.RWMutex
	streamID      string
	streamName    string
	url           string
	transport     settings.Transport
	connected     bool
	previewPaused bool
	muted         bool

	hub      *TSHub
	mailbox  *FrameMailbox
	ingest   *IngestRunner
	preview  *PreviewRunner
	audio    *AudioMonitor
	recorder *RecorderRunner
	bitrate  BitrateTracker
}

func newStreamSession(id string, logger *applog.Logger, onFrame func(paneID string)) *StreamSession {
	hub := NewTSHub()
	var notifyFn func()
	if onFrame != nil {
		notifyFn = func() { onFrame(id) }
	}
	mb := NewFrameMailbox(notifyFn)
	return &StreamSession{
		id:        id,
		logger:    logger,
		transport: settings.TransportTCP,
		muted:     true,
		hub:       hub,
		mailbox:   mb,
		ingest:    NewIngestRunner(hub, logger),
		preview:   NewPreviewRunner(hub, mb, logger),
		audio:     NewAudioMonitor(hub, logger),
		recorder:  NewRecorderRunner(hub, logger),
	}
}

func (s *StreamSession) effectiveStreamName(cfg settings.Settings) string {
	s.mu.RLock()
	name := strings.TrimSpace(s.streamName)
	urlStr := strings.TrimSpace(s.url)
	s.mu.RUnlock()

	if name != "" {
		return name
	}
	for _, p := range cfg.Streams {
		if strings.TrimSpace(p.URL) == urlStr && strings.TrimSpace(p.Name) != "" {
			return strings.TrimSpace(p.Name)
		}
	}
	return settings.SuggestStreamName(urlStr)
}

func (s *StreamSession) consumeDisplayFrame() (*ui.YUVImage, bool) {
	return s.mailbox.ConsumeDisplay()
}

func (s *StreamSession) snapshotPNG(outDir string, cfg settings.Settings) (string, error) {
	targetDir := DateRecordDir(outDir, s.effectiveStreamName(cfg), time.Now())
	return s.mailbox.SnapshotPNG(targetDir)
}

func (s *StreamSession) reconcilePreviewAudio(
	bins Binaries,
	cfg settings.Settings,
	windowVisible bool,
	backgroundShed bool,
	isAudioTarget bool,
	paneCount int,
) {
	s.mu.RLock()
	connected := s.connected
	paused := s.previewPaused
	muted := s.muted
	s.mu.RUnlock()

	if !connected || !bins.Ready() || backgroundShed {
		s.audio.Stop()
		s.preview.Stop()
		return
	}

	wantPreview := !paused && (windowVisible || !cfg.PausePreviewInBackground)
	if !wantPreview {
		s.audio.Stop()
		s.preview.Stop()
		return
	}

	threads := 2
	if paneCount > 1 {
		threads = 1
	}
	if !s.preview.Active() {
		s.preview.Start(bins.FFmpeg, cfg.PreviewMaxHeight, threads)
	}
	if isAudioTarget && !muted && windowVisible && cfg.RecordAudio {
		if !s.audio.Active() {
			s.audio.Start(bins.FFmpeg)
		}
	} else {
		s.audio.Stop()
	}
}

func (s *StreamSession) stopAll() {
	s.recorder.Stop()
	s.audio.Stop()
	s.preview.Stop()
	s.ingest.Stop()
	s.hub.Close()
}

func (s *StreamSession) snapshot(cfg settings.Settings, backgroundShed bool) PaneTelemetry {
	s.mu.RLock()
	streamID := s.streamID
	urlStr := s.url
	trans := s.transport
	connected := s.connected
	previewPaused := s.previewPaused
	muted := s.muted
	s.mu.RUnlock()

	streamName := s.effectiveStreamName(cfg)
	connState, ingestErr, reconnects := s.ingest.Snapshot()
	recActive, recDur, recBytes, recFile, recErr := s.recorder.Stats()
	w, h, fps := s.preview.Metrics()
	bps := s.bitrate.Sample(s.hub.TotalBytes(), time.Now())

	lastErr := ingestErr
	if recErr != "" {
		lastErr = recErr
	}

	return PaneTelemetry{
		PaneID:         s.id,
		StreamID:       streamID,
		StreamName:     streamName,
		URL:            urlStr,
		Transport:      trans,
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
		PreviewActive:  s.preview.Active(),
		PreviewPaused:  previewPaused,
		BackgroundShed: backgroundShed,
		Muted:          muted,
	}
}
