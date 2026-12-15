package media

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/applog"
	"tiny-rtsp/internal/settings"
)

const (
	MaxPanes               = 4
	DefaultBackgroundGrace = 15 * time.Second
)

var ErrMaxPanesReached = errors.New("maximum 4 concurrent streams")

type Telemetry struct {
	State          ConnState
	Connected      bool
	LastError      string
	ReconnectCount int

	Recording      bool
	RecordingCount int
	RecordDuration time.Duration
	RecordBytes    int64
	RecordFile     string

	ResolutionW int
	ResolutionH int
	FPS         float64
	BitrateBps  uint64

	RSSBytes  uint64
	HeapBytes uint64

	PreviewActive  bool
	PreviewPaused  bool
	BackgroundShed bool
	Muted          bool

	FFmpegReady bool
	HWEncoder   string
	RecentFiles []RecordingFile

	ActivePaneID string
	Panes        []PaneTelemetry
}

// StreamController coordinates up to 4 concurrent RTSP ingest pipelines,
// each with single-connection MPEG-TS fan-out, on-demand preview/audio,
// grace-period background shedding, and crash-safe timestamped recording.
type StreamController struct {
	// opMu serializes lifecycle mutations (Connect, Disconnect, Start/StopRecording,
	// SetWindowVisible, ClosePane, UpdateStreamMetadata) without blocking Telemetry reads.
	opMu sync.Mutex

	mu         sync.RWMutex
	binaries   Binaries
	caps       Capabilities
	capsProbed bool
	logger     *applog.Logger
	cfg        settings.Settings
	panes      []*StreamSession
	// detached holds closed panes whose recording keeps running headless; ingest and
	// recorder stay alive until the recording is stopped manually or the app quits.
	detached        []*StreamSession
	activePaneID    string
	nextPaneSeq     atomic.Uint64
	windowVisible   bool
	backgroundShed  bool
	backgroundGrace time.Duration
	shedTimer       *time.Timer
	shedGen         uint64

	onFrame     func()
	onPaneFrame func(paneID string)
	onTelemetry func(Telemetry)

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
	sc := &StreamController{
		binaries:        bins,
		logger:          logger,
		cfg:             cfg.Clone(),
		windowVisible:   true,
		backgroundGrace: DefaultBackgroundGrace,
		onFrame:         onFrame,
		onTelemetry:     onTelemetry,
		telemetryStop:   make(chan struct{}),
		telemetryDone:   make(chan struct{}),
	}

	if bins.Ready() {
		go sc.probeCapsBackground()
	}
	go sc.runTelemetryLoop()

	return sc
}

// Binaries returns a snapshot of the discovered FFmpeg/FFprobe paths and readiness.
func (sc *StreamController) Binaries() Binaries {
	sc.mu.RLock()
	defer sc.mu.RUnlock()
	return sc.binaries
}

func (sc *StreamController) SetBackgroundGrace(d time.Duration) {
	sc.mu.Lock()
	if d < 0 {
		d = 0
	}
	sc.backgroundGrace = d
	sc.mu.Unlock()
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
	sc.mu.RLock()
	probed := sc.capsProbed
	caps := sc.caps
	ffmpegPath := sc.binaries.FFmpeg
	sc.mu.RUnlock()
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
	sc.mu.Lock()
	sc.onFrame = fn
	sc.mu.Unlock()
}

func (sc *StreamController) SetPaneFrameNotify(fn func(paneID string)) {
	sc.mu.Lock()
	sc.onPaneFrame = fn
	sc.mu.Unlock()
}

func (sc *StreamController) SetTelemetryNotify(fn func(Telemetry)) {
	sc.mu.Lock()
	sc.onTelemetry = fn
	sc.mu.Unlock()
}

func (sc *StreamController) dispatchPaneFrame(paneID string) {
	sc.mu.RLock()
	paneCB := sc.onPaneFrame
	legacyCB := sc.onFrame
	activeID := sc.activePaneID
	sc.mu.RUnlock()

	if paneCB != nil {
		paneCB(paneID)
	}
	if legacyCB != nil && paneID == activeID {
		legacyCB()
	}
}

func (sc *StreamController) ConsumeDisplayFrame() (*ui.YUVImage, bool) {
	sc.mu.RLock()
	p := sc.activePaneLocked()
	sc.mu.RUnlock()
	if p == nil {
		return nil, false
	}
	return p.consumeDisplayFrame()
}

func (sc *StreamController) ConsumePaneDisplayFrame(paneID string) (*ui.YUVImage, bool) {
	sc.mu.RLock()
	p := sc.findPaneLocked(paneID)
	sc.mu.RUnlock()
	if p == nil {
		return nil, false
	}
	return p.consumeDisplayFrame()
}

func (sc *StreamController) UpdateSettings(cfg settings.Settings) {
	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	sc.mu.Lock()
	if sc.closed {
		sc.mu.Unlock()
		return
	}
	prevMaxH := sc.cfg.PreviewMaxHeight
	prevRecAudio := sc.cfg.RecordAudio
	prevPauseBg := sc.cfg.PausePreviewInBackground
	sc.cfg = cfg.Clone()
	nextCfg := sc.cfg.Clone()
	bins := sc.binaries
	visible := sc.windowVisible
	shed := sc.backgroundShed
	if !nextCfg.PausePreviewInBackground && prevPauseBg && shed {
		sc.backgroundShed = false
		shed = false
	}
	if !nextCfg.PausePreviewInBackground && sc.shedTimer != nil {
		sc.shedTimer.Stop()
		sc.shedTimer = nil
		sc.shedGen++
	}
	panes := slices.Clone(sc.panes)
	activeID := sc.activePaneID
	sc.mu.Unlock()

	if prevMaxH != nextCfg.PreviewMaxHeight || prevRecAudio != nextCfg.RecordAudio {
		for _, p := range panes {
			p.preview.Stop()
			if prevRecAudio != nextCfg.RecordAudio {
				p.mu.RLock()
				connected := p.connected
				urlStr := p.url
				trans := p.transport
				p.mu.RUnlock()
				if connected && bins.Ready() && !shed {
					p.ingest.Start(IngestConfig{
						FFmpegPath:  bins.FFmpeg,
						URL:         urlStr,
						Transport:   trans,
						RecordAudio: nextCfg.RecordAudio,
					})
				}
			}
		}
	}
	for _, p := range panes {
		p.mu.RLock()
		connected := p.connected
		urlStr := p.url
		trans := p.transport
		p.mu.RUnlock()
		if !shed && connected && !p.ingest.Active() && bins.Ready() {
			p.ingest.Start(IngestConfig{
				FFmpegPath:  bins.FFmpeg,
				URL:         urlStr,
				Transport:   trans,
				RecordAudio: nextCfg.RecordAudio,
			})
		}
		p.reconcilePreviewAudio(bins, nextCfg, visible, shed, p.id == activeID, len(panes))
	}
	sc.emitTelemetry()
}

func effectiveTransport(t settings.Transport) settings.Transport {
	if t == settings.TransportUDP {
		return settings.TransportUDP
	}
	return settings.TransportTCP
}

func sameStreamEndpoint(aURL string, aTrans settings.Transport, bURL string, bTrans settings.Transport) bool {
	return strings.TrimSpace(aURL) == strings.TrimSpace(bURL) &&
		effectiveTransport(aTrans) == effectiveTransport(bTrans)
}

func resolveStreamName(streamName, urlStr string, cfg settings.Settings) string {
	if n := strings.TrimSpace(streamName); n != "" {
		return n
	}
	trimmedURL := strings.TrimSpace(urlStr)
	for _, p := range cfg.Streams {
		if strings.TrimSpace(p.URL) == trimmedURL && strings.TrimSpace(p.Name) != "" {
			return strings.TrimSpace(p.Name)
		}
	}
	return settings.SuggestStreamName(trimmedURL)
}

// Connect connects the active pane (or creates one) to rawURL.
// If the active pane is already streaming the exact same (url, transport), it is a no-op
// that avoids disconnecting/stuttering the live feed.
func (sc *StreamController) Connect(rawURL string, transport settings.Transport) error {
	urlStr := strings.TrimSpace(rawURL)
	if urlStr == "" {
		return errors.New("stream URL is empty")
	}
	tr := effectiveTransport(transport)

	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	sc.mu.Lock()
	if sc.closed {
		sc.mu.Unlock()
		return errors.New("controller is closed")
	}
	if !sc.binaries.Ready() {
		sc.mu.Unlock()
		return errors.New("ffmpeg binary not found")
	}
	cfg := sc.cfg.Clone()
	bins := sc.binaries
	visible := sc.windowVisible
	shed := sc.backgroundShed
	if visible {
		shed = false
		sc.backgroundShed = false
	}
	// Reconnecting a stream that is still recording headless reattaches the same
	// session so the camera is never pulled twice (single-connection fan-out).
	if p := sc.attachDetachedLocked(urlStr, tr, "", resolveStreamName("", urlStr, cfg)); p != nil {
		paneCount := len(sc.panes)
		sc.mu.Unlock()

		p.reconcilePreviewAudio(bins, cfg, visible, shed, true, paneCount)
		sc.emitTelemetry()
		return nil
	}
	active := sc.activePaneLocked()
	if active != nil {
		active.mu.RLock()
		isSame := active.connected && sameStreamEndpoint(active.url, active.transport, urlStr, tr)
		active.mu.RUnlock()
		if isSame {
			active.mu.Lock()
			active.previewPaused = false
			active.mu.Unlock()
			panesCount := len(sc.panes)
			sc.mu.Unlock()

			if !shed && !active.ingest.Active() {
				active.ingest.Start(IngestConfig{
					FFmpegPath:  bins.FFmpeg,
					URL:         urlStr,
					Transport:   tr,
					RecordAudio: cfg.RecordAudio,
				})
			}
			active.reconcilePreviewAudio(bins, cfg, visible, shed, true, panesCount)
			sc.emitTelemetry()
			return nil
		}
	}

	name := resolveStreamName("", urlStr, cfg)
	if active == nil {
		p := sc.createPaneLocked("", name, urlStr, tr)
		sc.activePaneID = p.id
		panes := slices.Clone(sc.panes)
		sc.mu.Unlock()

		sc.startPaneIngest(p, bins, cfg, visible, shed, p.id, panes)
		sc.emitTelemetry()
		return nil
	}
	panes := slices.Clone(sc.panes)
	activeID := sc.activePaneID
	sc.mu.Unlock()

	sc.switchPaneStream(active, "", name, urlStr, tr, bins, cfg, visible, shed, activeID, panes)
	sc.emitTelemetry()
	return nil
}

// OpenSingleOrFocusPane is used when clicking a stream in the sidebar.
// If any pane is already playing that stream, it focuses that pane without reconnecting.
// Otherwise it switches the active idle/non-recording pane, or opens a new pane if active is recording.
func (sc *StreamController) OpenSingleOrFocusPane(streamID, name, rawURL string, transport settings.Transport) (string, error) {
	urlStr := strings.TrimSpace(rawURL)
	if urlStr == "" {
		return "", errors.New("stream URL is empty")
	}
	tr := effectiveTransport(transport)

	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	sc.mu.Lock()
	if sc.closed {
		sc.mu.Unlock()
		return "", errors.New("controller is closed")
	}
	if !sc.binaries.Ready() {
		sc.mu.Unlock()
		return "", errors.New("ffmpeg binary not found")
	}
	cfg := sc.cfg.Clone()
	bins := sc.binaries
	visible := sc.windowVisible
	shed := sc.backgroundShed
	if visible {
		shed = false
		sc.backgroundShed = false
	}
	resolvedName := resolveStreamName(name, urlStr, cfg)

	if existing := sc.findPaneByEndpointLocked(urlStr, tr); existing != nil {
		existing.mu.Lock()
		if streamID != "" {
			existing.streamID = streamID
		}
		if resolvedName != "" {
			existing.streamName = resolvedName
		}
		existing.previewPaused = false
		existing.mu.Unlock()
		sc.activePaneID = existing.id
		panes := slices.Clone(sc.panes)
		sc.mu.Unlock()

		if !shed && !existing.ingest.Active() {
			existing.ingest.Start(IngestConfig{
				FFmpegPath:  bins.FFmpeg,
				URL:         urlStr,
				Transport:   tr,
				RecordAudio: cfg.RecordAudio,
			})
		}
		sc.reconcileAll(panes, bins, cfg, visible, shed, existing.id)
		sc.emitTelemetry()
		return existing.id, nil
	}
	if detached := sc.attachDetachedLocked(urlStr, tr, streamID, resolvedName); detached != nil {
		panes := slices.Clone(sc.panes)
		sc.mu.Unlock()

		sc.reconcileAll(panes, bins, cfg, visible, shed, detached.id)
		sc.emitTelemetry()
		return detached.id, nil
	}

	active := sc.activePaneLocked()
	if active == nil {
		p := sc.createPaneLocked(streamID, resolvedName, urlStr, tr)
		sc.activePaneID = p.id
		panes := slices.Clone(sc.panes)
		sc.mu.Unlock()

		sc.startPaneIngest(p, bins, cfg, visible, shed, p.id, panes)
		sc.emitTelemetry()
		return p.id, nil
	}

	if active.recorder.Active() {
		if len(sc.panes) >= MaxPanes {
			sc.mu.Unlock()
			return "", ErrMaxPanesReached
		}
		p := sc.createPaneLocked(streamID, resolvedName, urlStr, tr)
		sc.activePaneID = p.id
		panes := slices.Clone(sc.panes)
		sc.mu.Unlock()

		sc.startPaneIngest(p, bins, cfg, visible, shed, p.id, panes)
		sc.emitTelemetry()
		return p.id, nil
	}

	panes := slices.Clone(sc.panes)
	activeID := sc.activePaneID
	sc.mu.Unlock()

	sc.switchPaneStream(active, streamID, resolvedName, urlStr, tr, bins, cfg, visible, shed, activeID, panes)
	sc.emitTelemetry()
	return active.id, nil
}

// AddOrFocusPane adds a stream as a new multi-view pane (up to MaxPanes) or focuses
// an existing pane already playing that exact stream without disconnecting.
func (sc *StreamController) AddOrFocusPane(streamID, name, rawURL string, transport settings.Transport) (paneID string, added bool, err error) {
	urlStr := strings.TrimSpace(rawURL)
	if urlStr == "" {
		return "", false, errors.New("stream URL is empty")
	}
	tr := effectiveTransport(transport)

	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	sc.mu.Lock()
	if sc.closed {
		sc.mu.Unlock()
		return "", false, errors.New("controller is closed")
	}
	if !sc.binaries.Ready() {
		sc.mu.Unlock()
		return "", false, errors.New("ffmpeg binary not found")
	}
	cfg := sc.cfg.Clone()
	bins := sc.binaries
	visible := sc.windowVisible
	shed := sc.backgroundShed
	if visible {
		shed = false
		sc.backgroundShed = false
	}
	resolvedName := resolveStreamName(name, urlStr, cfg)

	if existing := sc.findPaneByEndpointLocked(urlStr, tr); existing != nil {
		existing.mu.Lock()
		if streamID != "" {
			existing.streamID = streamID
		}
		if resolvedName != "" {
			existing.streamName = resolvedName
		}
		existing.previewPaused = false
		existing.mu.Unlock()
		sc.activePaneID = existing.id
		panes := slices.Clone(sc.panes)
		sc.mu.Unlock()

		if !shed && !existing.ingest.Active() {
			existing.ingest.Start(IngestConfig{
				FFmpegPath:  bins.FFmpeg,
				URL:         urlStr,
				Transport:   tr,
				RecordAudio: cfg.RecordAudio,
			})
		}
		sc.reconcileAll(panes, bins, cfg, visible, shed, existing.id)
		sc.emitTelemetry()
		return existing.id, false, nil
	}
	if detached := sc.attachDetachedLocked(urlStr, tr, streamID, resolvedName); detached != nil {
		panes := slices.Clone(sc.panes)
		sc.mu.Unlock()

		sc.reconcileAll(panes, bins, cfg, visible, shed, detached.id)
		sc.emitTelemetry()
		return detached.id, false, nil
	}

	// Reuse a disconnected pane if one exists.
	for _, p := range sc.panes {
		p.mu.RLock()
		conn := p.connected
		p.mu.RUnlock()
		if !conn {
			sc.activePaneID = p.id
			panes := slices.Clone(sc.panes)
			sc.mu.Unlock()

			sc.switchPaneStream(p, streamID, resolvedName, urlStr, tr, bins, cfg, visible, shed, p.id, panes)
			sc.emitTelemetry()
			return p.id, false, nil
		}
	}

	if len(sc.panes) >= MaxPanes {
		sc.mu.Unlock()
		return "", false, ErrMaxPanesReached
	}

	p := sc.createPaneLocked(streamID, resolvedName, urlStr, tr)
	sc.activePaneID = p.id
	panes := slices.Clone(sc.panes)
	sc.mu.Unlock()

	sc.startPaneIngest(p, bins, cfg, visible, shed, p.id, panes)
	sc.emitTelemetry()
	return p.id, true, nil
}

func (sc *StreamController) FocusPane(paneID string) {
	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	sc.mu.Lock()
	if sc.closed {
		sc.mu.Unlock()
		return
	}
	target := sc.findPaneLocked(paneID)
	if target == nil || sc.activePaneID == paneID {
		sc.mu.Unlock()
		return
	}
	sc.activePaneID = paneID
	panes := slices.Clone(sc.panes)
	bins := sc.binaries
	cfg := sc.cfg.Clone()
	visible := sc.windowVisible
	shed := sc.backgroundShed
	sc.mu.Unlock()

	sc.reconcileAll(panes, bins, cfg, visible, shed, paneID)
	sc.emitTelemetry()
}

func (sc *StreamController) ClosePane(paneID string) {
	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	sc.closePaneLocked(paneID)
	sc.emitTelemetry()
}

func (sc *StreamController) Disconnect() {
	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	sc.mu.RLock()
	active := sc.activePaneLocked()
	var activeID string
	if active != nil {
		activeID = active.id
	}
	sc.mu.RUnlock()

	if activeID != "" {
		sc.closePaneLocked(activeID)
	}
	sc.emitTelemetry()
}

// attachDetachedLocked moves a headless recording session matching the endpoint back
// into the visible pane list, so the stream is never pulled twice. The caller holds
// sc.mu and must release it before starting preview work.
func (sc *StreamController) attachDetachedLocked(urlStr string, tr settings.Transport, streamID, name string) *StreamSession {
	for i, p := range sc.detached {
		p.mu.RLock()
		same := p.connected && sameStreamEndpoint(p.url, p.transport, urlStr, tr)
		p.mu.RUnlock()
		if !same {
			continue
		}
		sc.detached = append(sc.detached[:i], sc.detached[i+1:]...)
		p.mu.Lock()
		if streamID != "" {
			p.streamID = streamID
		}
		if name != "" {
			p.streamName = name
		}
		p.previewPaused = false
		p.mu.Unlock()
		sc.panes = append(sc.panes, p)
		sc.activePaneID = p.id
		return p
	}
	return nil
}

func (sc *StreamController) closePaneLocked(paneID string) {
	sc.mu.Lock()
	var target *StreamSession
	idx := -1
	for i, p := range sc.panes {
		if p.id == paneID {
			target = p
			idx = i
			break
		}
	}
	if target == nil {
		sc.mu.Unlock()
		return
	}
	sc.panes = append(sc.panes[:idx], sc.panes[idx+1:]...)
	if sc.activePaneID == paneID {
		if len(sc.panes) > 0 {
			nextIdx := min(idx, len(sc.panes)-1)
			sc.activePaneID = sc.panes[nextIdx].id
		} else {
			sc.activePaneID = ""
		}
	}
	// A manual recording outlives the view: keep the ingest and recorder running
	// headless instead of tearing the session down with the pane.
	recording := target.recorder.Active()
	if recording {
		sc.detached = append(sc.detached, target)
	} else {
		target.mu.Lock()
		target.connected = false
		target.mu.Unlock()
	}
	panes := slices.Clone(sc.panes)
	bins := sc.binaries
	cfg := sc.cfg.Clone()
	visible := sc.windowVisible
	shed := sc.backgroundShed
	activeID := sc.activePaneID
	sc.mu.Unlock()

	if recording {
		target.preview.Stop()
		target.audio.Stop()
	} else {
		target.stopAll()
	}
	sc.reconcileAll(panes, bins, cfg, visible, shed, activeID)
}

func (sc *StreamController) StartRecording() error {
	sc.mu.RLock()
	active := sc.activePaneLocked()
	var activeID string
	if active != nil {
		activeID = active.id
	}
	lastURL := strings.TrimSpace(sc.cfg.LastURL)
	tr := sc.cfg.Transport
	sc.mu.RUnlock()

	if activeID == "" {
		if lastURL == "" {
			return errors.New("stream URL is empty")
		}
		if err := sc.Connect(lastURL, tr); err != nil {
			return err
		}
		sc.mu.RLock()
		active = sc.activePaneLocked()
		if active != nil {
			activeID = active.id
		}
		sc.mu.RUnlock()
	}
	return sc.StartRecordingPane(activeID)
}

func (sc *StreamController) StartRecordingPane(paneID string) error {
	sc.opMu.Lock()
	defer sc.opMu.Unlock()
	return sc.startRecordingPaneOp(paneID)
}

func (sc *StreamController) startRecordingPaneOp(paneID string) error {
	sc.mu.RLock()
	if sc.closed {
		sc.mu.RUnlock()
		return errors.New("controller is closed")
	}
	if !sc.binaries.Ready() {
		sc.mu.RUnlock()
		return errors.New("ffmpeg binary not found")
	}
	pane := sc.findPaneLocked(paneID)
	cfg := sc.cfg.Clone()
	bins := sc.binaries
	visible := sc.windowVisible
	shed := sc.backgroundShed
	activeID := sc.activePaneID
	panes := slices.Clone(sc.panes)
	sc.mu.RUnlock()

	if pane == nil {
		return errors.New("stream pane not found")
	}
	if pane.recorder.Active() {
		return nil
	}

	pane.mu.RLock()
	urlStr := strings.TrimSpace(pane.url)
	tr := pane.transport
	connected := pane.connected
	pane.mu.RUnlock()
	if urlStr == "" {
		return errors.New("stream URL is empty")
	}

	if !connected || !pane.ingest.Active() {
		pane.mu.Lock()
		pane.connected = true
		pane.mu.Unlock()
		pane.ingest.Start(IngestConfig{
			FFmpegPath:  bins.FFmpeg,
			URL:         urlStr,
			Transport:   tr,
			RecordAudio: cfg.RecordAudio,
		})
		pane.reconcilePreviewAudio(bins, cfg, visible, shed, pane.id == activeID, len(panes))
	}

	caps := sc.ensureCapabilities()
	streamName := pane.effectiveStreamName(cfg)

	err := pane.recorder.Start(RecordConfig{
		FFmpegPath:        bins.FFmpeg,
		Caps:              caps,
		OutputDir:         cfg.OutputDir,
		StreamName:        streamName,
		Container:         cfg.Container,
		SegmentMinutes:    cfg.SegmentMinutes,
		TimestampEnabled:  cfg.TimestampEnabled,
		TimestampMode:     cfg.TimestampMode,
		TimestampPosition: cfg.TimestampPosition,
		TimestampFontSize: cfg.TimestampFontSize,
		MaxHeight:         cfg.PreviewMaxHeight,
		Encoder:           cfg.Encoder,
		RecordAudio:       cfg.RecordAudio,
		MaxRetentionFiles: cfg.MaxRetentionFiles,
	})
	sc.emitTelemetry()
	return err
}

func (sc *StreamController) StopRecording() {
	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	sc.mu.RLock()
	active := sc.activePaneLocked()
	panes := slices.Clone(sc.panes)
	sc.mu.RUnlock()

	if active != nil && active.recorder.Active() {
		active.recorder.Stop()
	} else {
		for _, p := range panes {
			p.recorder.Stop()
		}
	}
	sc.emitTelemetry()
}

func (sc *StreamController) StopRecordingPane(paneID string) {
	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	sc.mu.RLock()
	pane := sc.findPaneLocked(paneID)
	sc.mu.RUnlock()

	if pane != nil {
		pane.recorder.Stop()
	}
	sc.emitTelemetry()
}

func (sc *StreamController) StartRecordingAll() error {
	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	sc.mu.RLock()
	panes := slices.Clone(sc.panes)
	sc.mu.RUnlock()

	var firstErr error
	for _, p := range panes {
		if err := sc.startRecordingPaneOp(p.id); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (sc *StreamController) StopRecordingAll() {
	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	sc.mu.Lock()
	panes := slices.Clone(sc.panes)
	detached := slices.Clone(sc.detached)
	sc.detached = nil
	sc.mu.Unlock()

	for _, p := range panes {
		p.recorder.Stop()
	}
	for _, p := range detached {
		p.stopAll()
	}
	sc.emitTelemetry()
}

func (sc *StreamController) IsRecording() bool {
	sc.mu.RLock()
	panes := slices.Clone(sc.panes)
	detached := slices.Clone(sc.detached)
	sc.mu.RUnlock()
	for _, p := range panes {
		if p.recorder.Active() {
			return true
		}
	}
	for _, p := range detached {
		if p.recorder.Active() {
			return true
		}
	}
	return false
}

func (sc *StreamController) SetWindowVisible(visible bool) {
	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	sc.mu.Lock()
	if sc.closed || sc.windowVisible == visible {
		sc.mu.Unlock()
		return
	}
	sc.windowVisible = visible
	sc.shedGen++
	gen := sc.shedGen
	if sc.shedTimer != nil {
		sc.shedTimer.Stop()
		sc.shedTimer = nil
	}
	grace := sc.backgroundGrace
	pauseBg := sc.cfg.PausePreviewInBackground
	wasShed := sc.backgroundShed
	if visible {
		sc.backgroundShed = false
	}
	panes := slices.Clone(sc.panes)
	bins := sc.binaries
	cfg := sc.cfg.Clone()
	activeID := sc.activePaneID
	sc.mu.Unlock()

	if !visible {
		// Silence audio immediately on hide, but keep preview & ingest warm during grace window.
		for _, p := range panes {
			p.audio.Stop()
		}
		if !pauseBg {
			sc.emitTelemetry()
			return
		}
		if grace <= 0 {
			sc.applyBackgroundShedLocked(gen)
			return
		}
		sc.mu.Lock()
		if !sc.closed && !sc.windowVisible && sc.shedGen == gen {
			sc.shedTimer = time.AfterFunc(grace, func() {
				sc.applyBackgroundShed(gen)
			})
		}
		sc.mu.Unlock()
		sc.emitTelemetry()
		return
	}

	if wasShed {
		for _, p := range panes {
			p.mu.RLock()
			conn := p.connected
			urlStr := p.url
			trans := p.transport
			p.mu.RUnlock()
			if conn && !p.ingest.Active() && bins.Ready() {
				p.ingest.Start(IngestConfig{
					FFmpegPath:  bins.FFmpeg,
					URL:         urlStr,
					Transport:   trans,
					RecordAudio: cfg.RecordAudio,
				})
			}
		}
	}
	sc.reconcileAll(panes, bins, cfg, true, false, activeID)
	sc.emitTelemetry()
}

func (sc *StreamController) applyBackgroundShed(gen uint64) {
	sc.opMu.Lock()
	defer sc.opMu.Unlock()
	sc.applyBackgroundShedLocked(gen)
}

func (sc *StreamController) applyBackgroundShedLocked(gen uint64) {
	sc.mu.Lock()
	if sc.closed || sc.windowVisible || sc.shedGen != gen || !sc.cfg.PausePreviewInBackground {
		sc.mu.Unlock()
		return
	}
	sc.backgroundShed = true
	sc.shedTimer = nil
	panes := slices.Clone(sc.panes)
	sc.mu.Unlock()

	for _, p := range panes {
		p.audio.Stop()
		p.preview.Stop()
		if !p.recorder.Active() {
			p.ingest.Stop()
		}
	}
	go func() {
		runtime.GC()
		debug.FreeOSMemory()
	}()
	sc.emitTelemetry()
}

func (sc *StreamController) TogglePreviewPause() bool {
	sc.mu.RLock()
	active := sc.activePaneLocked()
	var activeID string
	if active != nil {
		activeID = active.id
	}
	sc.mu.RUnlock()
	return sc.TogglePreviewPausePane(activeID)
}

func (sc *StreamController) TogglePreviewPausePane(paneID string) bool {
	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	sc.mu.RLock()
	pane := sc.findPaneLocked(paneID)
	bins := sc.binaries
	cfg := sc.cfg.Clone()
	visible := sc.windowVisible
	shed := sc.backgroundShed
	activeID := sc.activePaneID
	paneCount := len(sc.panes)
	sc.mu.RUnlock()

	if pane == nil {
		return false
	}
	pane.mu.Lock()
	pane.previewPaused = !pane.previewPaused
	paused := pane.previewPaused
	pane.mu.Unlock()

	pane.reconcilePreviewAudio(bins, cfg, visible, shed, pane.id == activeID, paneCount)
	sc.emitTelemetry()
	return paused
}

func (sc *StreamController) ToggleMute() bool {
	sc.mu.RLock()
	active := sc.activePaneLocked()
	var activeID string
	if active != nil {
		activeID = active.id
	}
	sc.mu.RUnlock()
	return sc.ToggleMutePane(activeID)
}

func (sc *StreamController) ToggleMutePane(paneID string) bool {
	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	sc.mu.RLock()
	pane := sc.findPaneLocked(paneID)
	panes := slices.Clone(sc.panes)
	bins := sc.binaries
	cfg := sc.cfg.Clone()
	visible := sc.windowVisible
	shed := sc.backgroundShed
	activeID := sc.activePaneID
	sc.mu.RUnlock()

	if pane == nil {
		return true
	}
	pane.mu.Lock()
	pane.muted = !pane.muted
	muted := pane.muted
	pane.mu.Unlock()

	if !muted {
		// Unmuting one pane automatically mutes other panes to avoid overlapping audio.
		for _, other := range panes {
			if other.id != pane.id {
				other.mu.Lock()
				other.muted = true
				other.mu.Unlock()
			}
		}
		sc.mu.Lock()
		sc.activePaneID = pane.id
		activeID = pane.id
		sc.mu.Unlock()
	}

	sc.reconcileAll(panes, bins, cfg, visible, shed, activeID)
	sc.emitTelemetry()
	return muted
}

func (sc *StreamController) SaveSnapshot() (string, error) {
	sc.mu.RLock()
	active := sc.activePaneLocked()
	var activeID string
	if active != nil {
		activeID = active.id
	}
	sc.mu.RUnlock()
	return sc.SaveSnapshotPane(activeID)
}

func (sc *StreamController) SaveSnapshotPane(paneID string) (string, error) {
	sc.mu.RLock()
	pane := sc.findPaneLocked(paneID)
	cfg := sc.cfg.Clone()
	sc.mu.RUnlock()
	if pane == nil {
		return "", errors.New("no video frame available for snapshot")
	}
	return pane.snapshotPNG(cfg.OutputDir, cfg)
}

// UpdateStreamMetadata updates live panes and renames any existing recording directory
// when a saved stream preset is edited. If a matching pane is actively recording under the
// old name, its recorder is restarted seamlessly on the renamed folder.
func (sc *StreamController) UpdateStreamMetadata(
	streamID, oldName, newName, oldURL, newURL string,
	newTransport settings.Transport,
) error {
	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	newURL = strings.TrimSpace(newURL)
	oldURL = strings.TrimSpace(oldURL)
	newTransport = effectiveTransport(newTransport)

	sc.mu.RLock()
	cfg := sc.cfg.Clone()
	bins := sc.binaries
	visible := sc.windowVisible
	shed := sc.backgroundShed
	activeID := sc.activePaneID
	panes := slices.Clone(sc.panes)
	sc.mu.RUnlock()

	var matched []*StreamSession
	for _, p := range panes {
		p.mu.RLock()
		idMatch := streamID != "" && p.streamID == streamID
		urlMatch := oldURL != "" && strings.TrimSpace(p.url) == oldURL
		p.mu.RUnlock()
		if idMatch || urlMatch {
			matched = append(matched, p)
		}
	}

	nameChanged := SanitizeStreamName(oldName) != SanitizeStreamName(newName)
	var wasRecording []*StreamSession
	if nameChanged {
		for _, p := range matched {
			if p.recorder.Active() {
				wasRecording = append(wasRecording, p)
				p.recorder.Stop()
			}
		}
	}

	renameErr := RenameStreamRecordDir(cfg.OutputDir, oldName, newName)

	for _, p := range matched {
		p.mu.Lock()
		prevURL := p.url
		prevTrans := p.transport
		connected := p.connected
		if streamID != "" {
			p.streamID = streamID
		}
		if strings.TrimSpace(newName) != "" {
			p.streamName = strings.TrimSpace(newName)
		}
		endpointChanged := newURL != "" && !sameStreamEndpoint(prevURL, prevTrans, newURL, newTransport)
		if endpointChanged {
			p.url = newURL
			p.transport = newTransport
		}
		p.mu.Unlock()

		if endpointChanged && connected {
			p.audio.Stop()
			p.preview.Stop()
			p.ingest.Stop()
			p.hub.ResetStreamState()
			if !shed && bins.Ready() {
				p.ingest.Start(IngestConfig{
					FFmpegPath:  bins.FFmpeg,
					URL:         newURL,
					Transport:   newTransport,
					RecordAudio: cfg.RecordAudio,
				})
				p.reconcilePreviewAudio(bins, cfg, visible, shed, p.id == activeID, len(panes))
			}
		}
	}

	for _, p := range wasRecording {
		p.mu.RLock()
		conn := p.connected
		p.mu.RUnlock()
		if conn {
			_ = sc.startRecordingPaneOp(p.id)
		}
	}

	sc.emitTelemetry()
	return renameErr
}

func (sc *StreamController) SnapshotTelemetry() Telemetry {
	sc.mu.RLock()
	panes := slices.Clone(sc.panes)
	detached := slices.Clone(sc.detached)
	activeID := sc.activePaneID
	cfg := sc.cfg.Clone()
	ffmpegReady := sc.binaries.Ready()
	shed := sc.backgroundShed
	caps := sc.caps
	preferCPU := cfg.Encoder == settings.EncoderLibx264
	sc.mu.RUnlock()

	paneTels := make([]PaneTelemetry, 0, len(panes))
	var (
		activeTel  PaneTelemetry
		foundAct   bool
		recCount   int
		totalBps   uint64
		recPaneTel *PaneTelemetry
		recBytes   int64
	)
	for _, p := range panes {
		pt := p.snapshot(cfg, shed)
		paneTels = append(paneTels, pt)
		totalBps += pt.BitrateBps
		if pt.Recording {
			recCount++
			recBytes += pt.RecordBytes
			if recPaneTel == nil || pt.RecordDuration > recPaneTel.RecordDuration {
				cp := pt
				recPaneTel = &cp
			}
		}
		if pt.PaneID == activeID {
			activeTel = pt
			foundAct = true
		}
	}
	if !foundAct && len(paneTels) > 0 {
		activeTel = paneTels[0]
		activeID = activeTel.PaneID
	}
	// Headless recordings contribute to REC state even though they own no pane.
	for _, p := range detached {
		recActive, recDur, recFileBytes, recFile, _ := p.recorder.Stats()
		if !recActive {
			continue
		}
		recCount++
		recBytes += recFileBytes
		cand := PaneTelemetry{Recording: true, RecordDuration: recDur, RecordBytes: recFileBytes, RecordFile: recFile}
		if recPaneTel == nil || cand.RecordDuration > recPaneTel.RecordDuration {
			recPaneTel = &cand
		}
	}

	rss, heap := ReadMemoryUsage()
	out := Telemetry{
		State:          activeTel.State,
		Connected:      activeTel.Connected,
		LastError:      activeTel.LastError,
		ReconnectCount: activeTel.ReconnectCount,
		Recording:      recCount > 0,
		RecordingCount: recCount,
		RecordDuration: activeTel.RecordDuration,
		RecordBytes:    activeTel.RecordBytes,
		RecordFile:     activeTel.RecordFile,
		ResolutionW:    activeTel.ResolutionW,
		ResolutionH:    activeTel.ResolutionH,
		FPS:            activeTel.FPS,
		BitrateBps:     totalBps,
		RSSBytes:       rss,
		HeapBytes:      heap,
		PreviewActive:  activeTel.PreviewActive,
		PreviewPaused:  activeTel.PreviewPaused,
		BackgroundShed: shed,
		Muted:          activeTel.Muted,
		FFmpegReady:    ffmpegReady,
		HWEncoder:      caps.BestEncoder(preferCPU),
		RecentFiles:    ListRecentRecordings(cfg.OutputDir, 10),
		ActivePaneID:   activeID,
		Panes:          paneTels,
	}
	if !activeTel.Recording && recPaneTel != nil {
		out.RecordDuration = recPaneTel.RecordDuration
		out.RecordBytes = recBytes
		out.RecordFile = recPaneTel.RecordFile
	}
	return out
}

// dropStoppedDetached retires headless sessions once their recording is no longer active.
func (sc *StreamController) dropStoppedDetached() {
	sc.mu.Lock()
	stopped := make([]*StreamSession, 0, len(sc.detached))
	kept := sc.detached[:0]
	for _, p := range sc.detached {
		if p.recorder.Active() {
			kept = append(kept, p)
		} else {
			stopped = append(stopped, p)
		}
	}
	sc.detached = kept
	sc.mu.Unlock()

	for _, p := range stopped {
		p.stopAll()
	}
}

func (sc *StreamController) emitTelemetry() {
	sc.mu.RLock()
	cb := sc.onTelemetry
	closed := sc.closed
	sc.mu.RUnlock()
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
			sc.dropStoppedDetached()
			sc.emitTelemetry()
		}
	}
}

func (sc *StreamController) Shutdown(timeout time.Duration) {
	sc.opMu.Lock()
	defer sc.opMu.Unlock()

	sc.mu.Lock()
	if sc.closed {
		sc.mu.Unlock()
		return
	}
	sc.closed = true
	sc.shedGen++
	if sc.shedTimer != nil {
		sc.shedTimer.Stop()
		sc.shedTimer = nil
	}
	close(sc.telemetryStop)
	panes := slices.Clone(sc.panes)
	detached := slices.Clone(sc.detached)
	sc.panes = nil
	sc.detached = nil
	sc.activePaneID = ""
	sc.mu.Unlock()

	<-sc.telemetryDone

	done := make(chan struct{})
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		for _, p := range panes {
			wg.Go(func() {
				p.stopAll()
			})
		}
		for _, p := range detached {
			wg.Go(func() {
				p.stopAll()
			})
		}
		wg.Wait()
	}()

	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	select {
	case <-done:
	case <-time.After(timeout):
	}
}

func (sc *StreamController) activePaneLocked() *StreamSession {
	for _, p := range sc.panes {
		if p.id == sc.activePaneID {
			return p
		}
	}
	if len(sc.panes) > 0 {
		return sc.panes[0]
	}
	return nil
}

func (sc *StreamController) findPaneLocked(paneID string) *StreamSession {
	if paneID == "" {
		return sc.activePaneLocked()
	}
	for _, p := range sc.panes {
		if p.id == paneID {
			return p
		}
	}
	return nil
}

func (sc *StreamController) findPaneByEndpointLocked(urlStr string, tr settings.Transport) *StreamSession {
	for _, p := range sc.panes {
		p.mu.RLock()
		match := p.connected && sameStreamEndpoint(p.url, p.transport, urlStr, tr)
		p.mu.RUnlock()
		if match {
			return p
		}
	}
	return nil
}

func (sc *StreamController) createPaneLocked(streamID, name, urlStr string, tr settings.Transport) *StreamSession {
	seq := sc.nextPaneSeq.Add(1)
	id := fmt.Sprintf("pane-%d", seq)
	p := newStreamSession(id, sc.logger, sc.dispatchPaneFrame)
	p.streamID = streamID
	p.streamName = name
	p.url = urlStr
	p.transport = tr
	p.connected = true
	sc.panes = append(sc.panes, p)
	return p
}

func (sc *StreamController) startPaneIngest(
	p *StreamSession,
	bins Binaries,
	cfg settings.Settings,
	visible bool,
	shed bool,
	activeID string,
	panes []*StreamSession,
) {
	p.mu.RLock()
	urlStr := p.url
	tr := p.transport
	p.mu.RUnlock()

	if !shed {
		p.ingest.Start(IngestConfig{
			FFmpegPath:  bins.FFmpeg,
			URL:         urlStr,
			Transport:   tr,
			RecordAudio: cfg.RecordAudio,
		})
	}
	sc.reconcileAll(panes, bins, cfg, visible, shed, activeID)
}

func (sc *StreamController) switchPaneStream(
	p *StreamSession,
	streamID, name, urlStr string,
	tr settings.Transport,
	bins Binaries,
	cfg settings.Settings,
	visible, shed bool,
	activeID string,
	panes []*StreamSession,
) {
	p.audio.Stop()
	p.preview.Stop()
	p.ingest.Stop()
	p.hub.ResetStreamState()

	p.mu.Lock()
	p.streamID = streamID
	p.streamName = name
	p.url = urlStr
	p.transport = tr
	p.connected = true
	p.previewPaused = false
	p.bitrate = BitrateTracker{}
	p.mu.Unlock()

	if !shed {
		p.ingest.Start(IngestConfig{
			FFmpegPath:  bins.FFmpeg,
			URL:         urlStr,
			Transport:   tr,
			RecordAudio: cfg.RecordAudio,
		})
	}
	sc.reconcileAll(panes, bins, cfg, visible, shed, activeID)
}

func (sc *StreamController) reconcileAll(
	panes []*StreamSession,
	bins Binaries,
	cfg settings.Settings,
	visible, shed bool,
	activeID string,
) {
	for _, p := range panes {
		p.reconcilePreviewAudio(bins, cfg, visible, shed, p.id == activeID, len(panes))
	}
}
