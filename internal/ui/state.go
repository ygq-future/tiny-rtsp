package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/i18n"
	"tiny-rtsp/internal/media"
	"tiny-rtsp/internal/settings"
)

// WindowControls bridges window chrome actions (minimize, maximize/restore, hide, close)
// into the native UI without tightly coupling internal/ui to package mygo.
type WindowControls struct {
	IsMaximized *ui.Signal[bool]
	OnMinimize  func()
	OnToggleMax func()
	OnHideTray  func()
	OnClose     func()
}

// AppHooks supplies OS and media controller operations to the UI layer.
type AppHooks struct {
	Controller      *media.StreamController
	SaveSettings    func(settings.Settings)
	OpenFolder      func(path string)
	OpenExternalURL func(url string)
	BrowseDir       func(current string) string
	Window          WindowControls
	OnTraySync      func()
	Updater         *UpdateState
	RepoURL         string
	DataDir         string
	Portable        bool
}

// PaneState holds reactive UI signals and a dedicated GPU-backed YUV bitmap for one stream tile.
type PaneState struct {
	ID             string
	StreamID       *ui.Signal[string]
	StreamName     *ui.Signal[string]
	URL            *ui.Signal[string]
	Transport      *ui.Signal[settings.Transport]
	Bitmap         *ui.Bitmap
	ConnState      *ui.Signal[media.ConnState]
	Connected      *ui.Signal[bool]
	Recording      *ui.Signal[bool]
	RecordDuration *ui.Signal[time.Duration]
	RecordBytes    *ui.Signal[int64]
	ResW           *ui.Signal[int]
	ResH           *ui.Signal[int]
	FPS            *ui.Signal[float64]
	BitrateBps     *ui.Signal[uint64]
	PreviewActive  *ui.Signal[bool]
	PreviewPaused  *ui.Signal[bool]
	BackgroundShed *ui.Signal[bool]
	Muted          *ui.Signal[bool]
	HasFrame       *ui.Signal[bool]
	LastError      *ui.Signal[string]
	Zoom           *ui.Signal[float32]
	PanX           *ui.Signal[float32]
	PanY           *ui.Signal[float32]
}

func newBlankBitmap() *ui.Bitmap {
	blank := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			blank.SetRGBA(x, y, color.RGBA{R: 7, G: 7, B: 9, A: 255})
		}
	}
	return ui.NewBitmap(blank)
}

func newPaneState(id, streamID, name, rawURL string, trans settings.Transport) *PaneState {
	if trans != settings.TransportUDP {
		trans = settings.TransportTCP
	}
	return &PaneState{
		ID:             id,
		StreamID:       ui.NewSignal(streamID),
		StreamName:     ui.NewSignal(name),
		URL:            ui.NewSignal(rawURL),
		Transport:      ui.NewSignal(trans),
		Bitmap:         newBlankBitmap(),
		ConnState:      ui.NewSignal(media.StateIdle),
		Connected:      ui.NewSignal(false),
		Recording:      ui.NewSignal(false),
		RecordDuration: ui.NewSignal(time.Duration(0)),
		RecordBytes:    ui.NewSignal(int64(0)),
		ResW:           ui.NewSignal(0),
		ResH:           ui.NewSignal(0),
		FPS:            ui.NewSignal(0.0),
		BitrateBps:     ui.NewSignal(uint64(0)),
		PreviewActive:  ui.NewSignal(false),
		PreviewPaused:  ui.NewSignal(false),
		BackgroundShed: ui.NewSignal(false),
		Muted:          ui.NewSignal(true),
		HasFrame:       ui.NewSignal(false),
		LastError:      ui.NewSignal(""),
		Zoom:           ui.NewSignal[float32](1.0),
		PanX:           ui.NewSignal[float32](0.5),
		PanY:           ui.NewSignal[float32](0.5),
	}
}

// applyLiveFrame publishes a decoded preview frame. Source dimensions are published
// before HasFrame flips so the first rendered frame is letterboxed at its real aspect
// instead of filling the pane until the next telemetry tick.
func (p *PaneState) applyLiveFrame(img *ui.YUVImage) {
	if img.Width > 0 && img.Height > 0 {
		if p.ResW.Peek() != img.Width {
			p.ResW.Set(img.Width)
		}
		if p.ResH.Peek() != img.Height {
			p.ResH.Set(img.Height)
		}
	}
	p.Bitmap.UpdateYUV(img)
	if !p.HasFrame.Peek() {
		p.HasFrame.Set(true)
	}
}

// ResetZoom resets preview magnification to 1:1 centered view.
func (p *PaneState) ResetZoom() {
	p.Zoom.Set(1.0)
	p.PanX.Set(0.5)
	p.PanY.Set(0.5)
}

func (p *PaneState) applyTelemetry(pt media.PaneTelemetry) {
	p.StreamID.Set(pt.StreamID)
	p.StreamName.Set(pt.StreamName)
	p.URL.Set(pt.URL)
	p.Transport.Set(pt.Transport)
	p.ConnState.Set(pt.State)
	p.Connected.Set(pt.Connected)
	p.Recording.Set(pt.Recording)
	p.RecordDuration.Set(pt.RecordDuration)
	p.RecordBytes.Set(pt.RecordBytes)
	// A frame already published the true dimensions; a telemetry tick taken before the
	// preview decoder reports them again must not blank them back to a full-pane stretch.
	if pt.ResolutionW > 0 && pt.ResolutionH > 0 {
		p.ResW.Set(pt.ResolutionW)
		p.ResH.Set(pt.ResolutionH)
	}
	p.FPS.Set(pt.FPS)
	p.BitrateBps.Set(pt.BitrateBps)
	p.PreviewActive.Set(pt.PreviewActive)
	p.PreviewPaused.Set(pt.PreviewPaused)
	p.BackgroundShed.Set(pt.BackgroundShed)
	p.Muted.Set(pt.Muted)
	p.LastError.Set(pt.LastError)

	if !pt.Connected || (!pt.PreviewActive && pt.BackgroundShed) {
		p.HasFrame.Set(false)
		p.ResetZoom()
	}
}

// AppState holds all retained reactive signals for the TinyRTSP UI.
type AppState struct {
	hooks      AppHooks
	AppVersion string
	Portable   bool

	ctxMu        sync.Mutex
	uiCtx        *ui.Context
	pendingToast []string
	clockStop    chan struct{}

	// Legacy single-pane bitmap preserved for test/single-view mirroring.
	Bitmap *ui.Bitmap

	// Multi-pane stage state
	Panes          *ui.Signal[[]*PaneState]
	ActivePaneID   *ui.Signal[string]
	RecordingCount *ui.Signal[int]
	StageDragOver  *ui.Signal[bool]
	localPaneSeq   atomic.Uint64

	// Appearance & Shell
	ThemeMode       *ui.Signal[settings.ThemeMode]
	SystemDark      *ui.Signal[bool]
	Lang            *ui.Signal[settings.Language]
	SidebarOpen     *ui.Signal[bool]
	StreamsExpanded *ui.Signal[bool]
	RecentExpanded  *ui.Signal[bool]
	SettingsOpen    *ui.Signal[bool]

	// Add / Edit Stream Modal
	StreamModalOpen      *ui.Signal[bool]
	StreamModalEditID    *ui.Signal[string]
	StreamModalName      *ui.Signal[string]
	StreamModalURL       *ui.Signal[string]
	StreamModalTransport *ui.Signal[settings.Transport]
	StreamModalError     *ui.Signal[string]

	// Delete Stream Confirmation Modal
	DeleteConfirmOpen *ui.Signal[bool]
	DeleteTarget      *ui.Signal[settings.StreamPreset]

	// Stream Connection & Presets
	URLInput    *ui.Signal[string]
	Transport   *ui.Signal[settings.Transport]
	Streams     *ui.Signal[[]settings.StreamPreset]
	RecentFiles *ui.Signal[[]media.RecordingFile]

	// Settings Signals
	DataDir           *ui.Signal[string]
	OutputDir         *ui.Signal[string]
	Container         *ui.Signal[settings.Container]
	SegmentMinutes    *ui.Signal[int]
	TimestampEnabled  *ui.Signal[bool]
	TimestampMode     *ui.Signal[settings.TimestampMode]
	TimestampPosition *ui.Signal[settings.TimestampPosition]
	TimestampFontSize *ui.Signal[int]
	Encoder           *ui.Signal[settings.EncoderMode]
	PreviewMaxHeight  *ui.Signal[int]
	RecordAudio       *ui.Signal[bool]
	CloseToTray       *ui.Signal[bool]
	PausePreviewBg    *ui.Signal[bool]
	MaxRetentionFiles *ui.Signal[int]
	AutoCheckUpdates  *ui.Signal[bool]

	// Self-Update
	RepoURL    string
	Updater    *UpdateState
	UpdateSnap *ui.Signal[UpdateSnapshot]

	// Active/Aggregate Live Telemetry
	ConnState      *ui.Signal[media.ConnState]
	Connected      *ui.Signal[bool]
	Recording      *ui.Signal[bool]
	RecordDuration *ui.Signal[time.Duration]
	RecordBytes    *ui.Signal[int64]
	ResW           *ui.Signal[int]
	ResH           *ui.Signal[int]
	FPS            *ui.Signal[float64]
	BitrateBps     *ui.Signal[uint64]
	RSSBytes       *ui.Signal[uint64]
	HeapBytes      *ui.Signal[uint64]
	PreviewActive  *ui.Signal[bool]
	PreviewPaused  *ui.Signal[bool]
	Muted          *ui.Signal[bool]
	WindowHidden   *ui.Signal[bool]
	HasFrame       *ui.Signal[bool]
	FFmpegReady    *ui.Signal[bool]
	HWEncoder      *ui.Signal[string]
	LastError      *ui.Signal[string]
	ClockText      *ui.Signal[string]

	// In-App Day Replay
	ReplayOpen           *ui.Signal[bool]
	ReplayBitmap         *ui.Bitmap
	ReplayHasFrame       *ui.Signal[bool]
	ReplayStreams        *ui.Signal[[]string]
	ReplaySelectedStream *ui.Signal[string]
	ReplayDates          *ui.Signal[[]media.RecordingDay]
	ReplaySelectedDate   *ui.Signal[string]
	ReplaySegments       *ui.Signal[[]media.RecordingSegment]
	ReplaySegIdx         *ui.Signal[int]
	ReplayPlaying        *ui.Signal[bool]
	ReplayPaused         *ui.Signal[bool]
	ReplaySpeed          *ui.Signal[float64]
	ReplayPos            *ui.Signal[time.Duration]
	ReplayDuration       *ui.Signal[time.Duration]
	ReplayResW           *ui.Signal[int]
	ReplayResH           *ui.Signal[int]
	ReplayLoading        *ui.Signal[bool]
	ReplayEndOfDay       *ui.Signal[bool]
	replayIndex          []media.RecordingDay
	replayCache          *media.DurationCache
	replayPlayer         *media.DayPlayer
	replayProbeCancel    context.CancelFunc
}

// NewAppState initializes reactive UI signals from initial settings and environment flags.
func NewAppState(cfg settings.Settings, version string, ffmpegReady bool, hooks AppHooks) *AppState {
	if hooks.Window.IsMaximized == nil {
		hooks.Window.IsMaximized = ui.NewSignal(false)
	}
	if strings.TrimSpace(version) == "" {
		version = "1.1.0"
	}
	dataDir := strings.TrimSpace(hooks.DataDir)
	if dataDir == "" {
		dataDir = cfg.OutputDir
	}

	st := &AppState{
		hooks:                hooks,
		AppVersion:           version,
		Portable:             hooks.Portable,
		Bitmap:               newBlankBitmap(),
		Panes:                ui.NewSignalFunc([]*PaneState(nil), slices.Equal),
		ActivePaneID:         ui.NewSignal(""),
		RecordingCount:       ui.NewSignal(0),
		StageDragOver:        ui.NewSignal(false),
		ThemeMode:            ui.NewSignal(cfg.Theme),
		SystemDark:           ui.NewSignal(true),
		Lang:                 ui.NewSignal(cfg.Language),
		SidebarOpen:          ui.NewSignal(cfg.SidebarOpen),
		StreamsExpanded:      ui.NewSignal(true),
		RecentExpanded:       ui.NewSignal(true),
		SettingsOpen:         ui.NewSignal(false),
		StreamModalOpen:      ui.NewSignal(false),
		StreamModalEditID:    ui.NewSignal(""),
		StreamModalName:      ui.NewSignal(""),
		StreamModalURL:       ui.NewSignal(""),
		StreamModalTransport: ui.NewSignal(cfg.Transport),
		StreamModalError:     ui.NewSignal(""),
		DeleteConfirmOpen:    ui.NewSignal(false),
		DeleteTarget:         ui.NewSignal(settings.StreamPreset{}),
		URLInput:             ui.NewSignal(cfg.LastURL),
		Transport:            ui.NewSignal(cfg.Transport),
		Streams:              ui.NewSignalFunc(slices.Clone(cfg.Streams), slices.Equal),
		RecentFiles:          ui.NewSignalFunc(media.ListRecentRecordings(cfg.OutputDir, 10), slices.Equal),
		DataDir:              ui.NewSignal(dataDir),
		OutputDir:            ui.NewSignal(cfg.OutputDir),
		Container:            ui.NewSignal(cfg.Container),
		SegmentMinutes:       ui.NewSignal(cfg.SegmentMinutes),
		TimestampEnabled:     ui.NewSignal(cfg.TimestampEnabled),
		TimestampMode:        ui.NewSignal(cfg.TimestampMode),
		TimestampPosition:    ui.NewSignal(cfg.TimestampPosition),
		TimestampFontSize:    ui.NewSignal(cfg.TimestampFontSize),
		Encoder:              ui.NewSignal(cfg.Encoder),
		PreviewMaxHeight:     ui.NewSignal(cfg.PreviewMaxHeight),
		RecordAudio:          ui.NewSignal(cfg.RecordAudio),
		CloseToTray:          ui.NewSignal(cfg.CloseToTray),
		PausePreviewBg:       ui.NewSignal(cfg.PausePreviewInBackground),
		MaxRetentionFiles:    ui.NewSignal(cfg.MaxRetentionFiles),
		AutoCheckUpdates:     ui.NewSignal(cfg.AutoCheckUpdates),
		RepoURL:              strings.TrimSpace(hooks.RepoURL),
		Updater:              hooks.Updater,
		UpdateSnap: ui.NewSignalFunc(hooks.Updater.Snapshot(), func(_, _ UpdateSnapshot) bool {
			return false
		}),
		ConnState:            ui.NewSignal(media.StateIdle),
		Connected:            ui.NewSignal(false),
		Recording:            ui.NewSignal(false),
		RecordDuration:       ui.NewSignal(time.Duration(0)),
		RecordBytes:          ui.NewSignal(int64(0)),
		ResW:                 ui.NewSignal(0),
		ResH:                 ui.NewSignal(0),
		FPS:                  ui.NewSignal(0.0),
		BitrateBps:           ui.NewSignal(uint64(0)),
		RSSBytes:             ui.NewSignal(uint64(0)),
		HeapBytes:            ui.NewSignal(uint64(0)),
		PreviewActive:        ui.NewSignal(false),
		PreviewPaused:        ui.NewSignal(false),
		Muted:                ui.NewSignal(true),
		WindowHidden:         ui.NewSignal(false),
		HasFrame:             ui.NewSignal(false),
		FFmpegReady:          ui.NewSignal(ffmpegReady),
		HWEncoder:            ui.NewSignal("libx264"),
		LastError:            ui.NewSignal(""),
		ClockText:            ui.NewSignal(FormatTimestampNow()),
		ReplayOpen:           ui.NewSignal(false),
		ReplayBitmap:         newBlankBitmap(),
		ReplayHasFrame:       ui.NewSignal(false),
		ReplayStreams:        ui.NewSignalFunc([]string(nil), slices.Equal),
		ReplaySelectedStream: ui.NewSignal(""),
		ReplayDates:          ui.NewSignalFunc([]media.RecordingDay(nil), nil),
		ReplaySelectedDate:   ui.NewSignal(""),
		ReplaySegments:       ui.NewSignalFunc([]media.RecordingSegment(nil), nil),
		ReplaySegIdx:         ui.NewSignal(0),
		ReplayPlaying:        ui.NewSignal(false),
		ReplayPaused:         ui.NewSignal(false),
		ReplaySpeed:          ui.NewSignal(1.0),
		ReplayPos:            ui.NewSignal(time.Duration(0)),
		ReplayDuration:       ui.NewSignal(time.Duration(0)),
		ReplayResW:           ui.NewSignal(0),
		ReplayResH:           ui.NewSignal(0),
		ReplayLoading:        ui.NewSignal(false),
		ReplayEndOfDay:       ui.NewSignal(false),
		replayCache:          media.NewDurationCache(),
	}
	if st.Updater != nil {
		st.Updater.SetOnChange(func(snap UpdateSnapshot) {
			st.UpdateSnap.Set(snap)
			st.Post(func() {
				st.UpdateSnap.Set(snap)
			})
		})
	}
	st.initReplayPlayer()
	return st
}

// BindContext registers the active MyGo UI context for safe cross-goroutine updates
// and starts a live wall-clock ticker for preview timestamp overlays.
func (s *AppState) BindContext(c *ui.Context) {
	s.ctxMu.Lock()
	if s.clockStop != nil {
		close(s.clockStop)
		s.clockStop = nil
	}
	s.uiCtx = c
	pending := s.pendingToast
	s.pendingToast = nil
	var stop chan struct{}
	if c != nil {
		stop = make(chan struct{})
		s.clockStop = stop
	}
	s.ctxMu.Unlock()

	for _, msg := range pending {
		if c != nil {
			c.Toast(msg)
		}
	}

	if stop != nil {
		go s.runClockLoop(stop)
	}
}

func (s *AppState) runClockLoop(stop <-chan struct{}) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			s.Post(func() {
				next := FormatTimestampNow()
				if s.ClockText.Peek() != next {
					s.ClockText.Set(next)
				}
			})
		}
	}
}

// Post schedules fn onto the UI main thread if a window context is bound.
func (s *AppState) Post(fn func()) {
	s.ctxMu.Lock()
	c := s.uiCtx
	s.ctxMu.Unlock()
	if c != nil {
		c.Post(fn)
	}
}

func (s *AppState) showToast(msg string) {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return
	}
	s.ctxMu.Lock()
	c := s.uiCtx
	if c == nil {
		s.pendingToast = append(s.pendingToast, msg)
		s.ctxMu.Unlock()
		return
	}
	s.ctxMu.Unlock()
	c.Toast(msg)
}

// NotifyRecoveredRecordings reports recordings salvaged after an abnormal shutdown.
func (s *AppState) NotifyRecoveredRecordings(files []media.RecordingFile) {
	if len(files) == 0 {
		return
	}
	s.showToast(fmt.Sprintf(s.T(i18n.KeyRecoveryNotice), len(files)))
}

// NotifyFrame is invoked for legacy single-pane FrameMailbox notifications.
func (s *AppState) NotifyFrame() {
	s.NotifyPaneFrame(s.ActivePaneID.Peek())
}

// NotifyPaneFrame is invoked when a pane's FrameMailbox has a new decoded I420 frame ready.
func (s *AppState) NotifyPaneFrame(paneID string) {
	s.Post(func() {
		if s.hooks.Controller == nil {
			return
		}
		img, ok := s.hooks.Controller.ConsumePaneDisplayFrame(paneID)
		if !ok {
			return
		}
		var target *PaneState
		for _, p := range s.Panes.Peek() {
			if p.ID == paneID {
				target = p
				break
			}
		}
		if target != nil {
			target.applyLiveFrame(img)
		}
		if paneID == s.ActivePaneID.Peek() || paneID == "" {
			s.Bitmap.UpdateYUV(img)
			if !s.HasFrame.Peek() {
				s.HasFrame.Set(true)
			}
		}
	})
}

// ApplyTelemetry posts a controller telemetry snapshot onto the UI main thread.
func (s *AppState) ApplyTelemetry(tel media.Telemetry) {
	s.Post(func() {
		s.applyTelemetryOnMain(tel)
	})
}

func (s *AppState) applyTelemetryOnMain(tel media.Telemetry) {
	prevRec := s.Recording.Peek()
	prevRecCount := s.RecordingCount.Peek()
	prevState := s.ConnState.Peek()

	// Reconcile pane view models by stable PaneID so live bitmaps & transitions stay intact.
	paneList := tel.Panes
	// A headless recording (pane closed) reports REC state without owning a pane.
	if len(paneList) == 0 && tel.Connected {
		paneID := tel.ActivePaneID
		if paneID == "" {
			paneID = "pane-1"
		}
		paneList = []media.PaneTelemetry{{
			PaneID:         paneID,
			StreamName:     settings.SuggestStreamName(s.URLInput.Peek()),
			URL:            s.URLInput.Peek(),
			Transport:      s.Transport.Peek(),
			State:          tel.State,
			Connected:      tel.Connected,
			LastError:      tel.LastError,
			ReconnectCount: tel.ReconnectCount,
			Recording:      tel.Recording,
			RecordDuration: tel.RecordDuration,
			RecordBytes:    tel.RecordBytes,
			RecordFile:     tel.RecordFile,
			ResolutionW:    tel.ResolutionW,
			ResolutionH:    tel.ResolutionH,
			FPS:            tel.FPS,
			BitrateBps:     tel.BitrateBps,
			PreviewActive:  tel.PreviewActive,
			PreviewPaused:  tel.PreviewPaused,
			BackgroundShed: tel.BackgroundShed,
			Muted:          tel.Muted,
		}}
	}

	existing := s.Panes.Peek()
	byID := make(map[string]*PaneState, len(existing))
	for _, p := range existing {
		byID[p.ID] = p
	}
	nextPanes := make([]*PaneState, 0, len(paneList))
	for _, pt := range paneList {
		p, ok := byID[pt.PaneID]
		if !ok {
			p = newPaneState(pt.PaneID, pt.StreamID, pt.StreamName, pt.URL, pt.Transport)
			if len(tel.Panes) == 0 && s.Bitmap != nil {
				p.Bitmap = s.Bitmap
			}
		}
		p.applyTelemetry(pt)
		nextPanes = append(nextPanes, p)
	}
	s.Panes.Set(nextPanes)

	activeID := tel.ActivePaneID
	if activeID == "" && len(nextPanes) > 0 {
		activeID = nextPanes[0].ID
	}
	s.ActivePaneID.Set(activeID)

	recCount := tel.RecordingCount
	if recCount == 0 && tel.Recording {
		recCount = 1
	}
	s.RecordingCount.Set(recCount)

	s.ConnState.Set(tel.State)
	s.Connected.Set(tel.Connected)
	s.Recording.Set(tel.Recording)
	s.RecordDuration.Set(tel.RecordDuration)
	s.RecordBytes.Set(tel.RecordBytes)
	s.ResW.Set(tel.ResolutionW)
	s.ResH.Set(tel.ResolutionH)
	s.FPS.Set(tel.FPS)
	s.BitrateBps.Set(tel.BitrateBps)
	s.RSSBytes.Set(tel.RSSBytes)
	s.HeapBytes.Set(tel.HeapBytes)
	s.PreviewActive.Set(tel.PreviewActive)
	s.PreviewPaused.Set(tel.PreviewPaused)
	s.Muted.Set(tel.Muted)
	s.FFmpegReady.Set(tel.FFmpegReady)
	s.HWEncoder.Set(tel.HWEncoder)
	s.LastError.Set(tel.LastError)
	s.RecentFiles.Set(tel.RecentFiles)
	s.ClockText.Set(FormatTimestampNow())

	if !tel.PreviewActive && (!tel.Connected || tel.BackgroundShed) {
		s.HasFrame.Set(false)
	}

	if (prevRec != tel.Recording || prevRecCount != recCount || prevState != tel.State) && s.hooks.OnTraySync != nil {
		s.hooks.OnTraySync()
	}
}

// ActivePane returns the currently focused pane reactively (for UI bindings).
func (s *AppState) ActivePane() *PaneState {
	panes := s.Panes.Get()
	if len(panes) == 0 {
		return nil
	}
	aid := s.ActivePaneID.Get()
	for _, p := range panes {
		if p.ID == aid {
			return p
		}
	}
	return panes[0]
}

// ActivePanePeek returns the currently focused pane non-reactively (for event handlers).
func (s *AppState) ActivePanePeek() *PaneState {
	panes := s.Panes.Peek()
	if len(panes) == 0 {
		return nil
	}
	aid := s.ActivePaneID.Peek()
	for _, p := range panes {
		if p.ID == aid {
			return p
		}
	}
	return panes[0]
}

// PresetStatus reports reactively whether a preset is currently playing and/or recording in any pane.
func (s *AppState) PresetStatus(p settings.StreamPreset) (playing, recording bool) {
	wantURL := strings.TrimSpace(p.URL)
	for _, pane := range s.Panes.Get() {
		idMatch := p.ID != "" && pane.StreamID.Get() == p.ID
		urlMatch := wantURL != "" && strings.TrimSpace(pane.URL.Get()) == wantURL
		if !idMatch && !urlMatch {
			continue
		}
		if pane.Connected.Get() {
			playing = true
		}
		if pane.Recording.Get() {
			recording = true
		}
	}
	return playing, recording
}

// SnapshotSettings reads current UI settings signals into a concrete settings.Settings.
// Must be called on the UI main thread (reads signals with Peek).
func (s *AppState) SnapshotSettings() settings.Settings {
	return settings.Settings{
		Theme:                    s.ThemeMode.Peek(),
		Language:                 s.Lang.Peek(),
		LastURL:                  strings.TrimSpace(s.URLInput.Peek()),
		Transport:                s.Transport.Peek(),
		Streams:                  slices.Clone(s.Streams.Peek()),
		OutputDir:                s.OutputDir.Peek(),
		Container:                s.Container.Peek(),
		SegmentMinutes:           s.SegmentMinutes.Peek(),
		TimestampEnabled:         s.TimestampEnabled.Peek(),
		TimestampMode:            s.TimestampMode.Peek(),
		TimestampPosition:        s.TimestampPosition.Peek(),
		TimestampFontSize:        s.TimestampFontSize.Peek(),
		Encoder:                  s.Encoder.Peek(),
		PreviewMaxHeight:         s.PreviewMaxHeight.Peek(),
		RecordAudio:              s.RecordAudio.Peek(),
		CloseToTray:              s.CloseToTray.Peek(),
		PausePreviewInBackground: s.PausePreviewBg.Peek(),
		MaxRetentionFiles:        s.MaxRetentionFiles.Peek(),
		SidebarOpen:              s.SidebarOpen.Peek(),
		AutoCheckUpdates:         s.AutoCheckUpdates.Peek(),
	}
}

// OpenExternalURL opens a web URL via the host OS hook when configured.
func (s *AppState) OpenExternalURL(rawURL string) {
	if strings.TrimSpace(rawURL) != "" && s.hooks.OpenExternalURL != nil {
		s.hooks.OpenExternalURL(rawURL)
	}
}

// PersistSettings saves current settings to disk and notifies the StreamController.
func (s *AppState) PersistSettings() {
	cfg := s.SnapshotSettings()
	if s.hooks.Controller != nil {
		s.hooks.Controller.UpdateSettings(cfg)
	}
	if s.hooks.SaveSettings != nil {
		s.hooks.SaveSettings(cfg)
	}
}

func (s *AppState) T(k i18n.Key) string {
	return i18n.T(s.Lang.Get(), k)
}

func (s *AppState) TPeek(k i18n.Key) string {
	return i18n.T(s.Lang.Peek(), k)
}

func sameEndpointUI(aURL string, aTrans settings.Transport, bURL string, bTrans settings.Transport) bool {
	if aTrans != settings.TransportUDP {
		aTrans = settings.TransportTCP
	}
	if bTrans != settings.TransportUDP {
		bTrans = settings.TransportTCP
	}
	return strings.TrimSpace(aURL) == strings.TrimSpace(bURL) && aTrans == bTrans
}

func (s *AppState) syncSummaryFromLocalPanes() {
	panes := s.Panes.Peek()
	active := s.ActivePanePeek()
	recCount := 0
	for _, p := range panes {
		if p.Recording.Peek() {
			recCount++
		}
	}
	s.RecordingCount.Set(recCount)
	s.Recording.Set(recCount > 0)
	if active == nil {
		s.Connected.Set(false)
		s.ConnState.Set(media.StateIdle)
		s.HasFrame.Set(false)
		s.PreviewPaused.Set(false)
		s.Muted.Set(true)
		return
	}
	s.ActivePaneID.Set(active.ID)
	s.Connected.Set(active.Connected.Peek())
	s.ConnState.Set(active.ConnState.Peek())
	s.HasFrame.Set(active.HasFrame.Peek())
	s.PreviewPaused.Set(active.PreviewPaused.Peek())
	s.Muted.Set(active.Muted.Peek())
	s.URLInput.Set(active.URL.Peek())
	s.Transport.Set(active.Transport.Peek())
}

func (s *AppState) ToggleConnect() {
	active := s.ActivePanePeek()
	if active != nil && active.Connected.Peek() {
		if s.hooks.Controller != nil {
			s.hooks.Controller.Disconnect()
		} else {
			s.closeLocalPane(active.ID)
		}
		return
	}
	rawURL := strings.TrimSpace(s.URLInput.Peek())
	if rawURL == "" {
		return
	}
	s.PersistSettings()
	if s.hooks.Controller != nil {
		if err := s.hooks.Controller.Connect(rawURL, s.Transport.Peek()); err != nil {
			s.LastError.Set(err.Error())
		}
		return
	}
	p := s.addOrReuseLocalPane("", settings.SuggestStreamName(rawURL), rawURL, s.Transport.Peek(), true)
	if p != nil {
		s.ActivePaneID.Set(p.ID)
		s.syncSummaryFromLocalPanes()
	}
}

func (s *AppState) ConnectPreset(p settings.StreamPreset) {
	s.URLInput.Set(p.URL)
	s.Transport.Set(p.Transport)
	s.PersistSettings()

	if s.hooks.Controller != nil {
		if _, err := s.hooks.Controller.OpenSingleOrFocusPane(p.ID, p.Name, p.URL, p.Transport); err != nil {
			if errors.Is(err, media.ErrMaxPanesReached) {
				s.showToast(s.TPeek(i18n.KeyMaxPanesReached))
			} else {
				s.LastError.Set(err.Error())
			}
		}
		return
	}

	// Headless UI fallback: focus existing matching pane without reconnecting.
	for _, pane := range s.Panes.Peek() {
		if pane.Connected.Peek() && sameEndpointUI(pane.URL.Peek(), pane.Transport.Peek(), p.URL, p.Transport) {
			pane.StreamID.Set(p.ID)
			pane.StreamName.Set(p.Name)
			pane.PreviewPaused.Set(false)
			s.ActivePaneID.Set(pane.ID)
			s.syncSummaryFromLocalPanes()
			return
		}
	}
	active := s.ActivePanePeek()
	switch {
	case active == nil:
		pane := s.addOrReuseLocalPane(p.ID, p.Name, p.URL, p.Transport, false)
		if pane != nil {
			s.ActivePaneID.Set(pane.ID)
		}
	case !active.Recording.Peek():
		active.StreamID.Set(p.ID)
		active.StreamName.Set(p.Name)
		active.URL.Set(p.URL)
		active.Transport.Set(p.Transport)
		active.Connected.Set(true)
		active.ConnState.Set(media.StateLive)
		active.PreviewPaused.Set(false)
		active.ResetZoom()
	case len(s.Panes.Peek()) < media.MaxPanes:
		pane := s.addOrReuseLocalPane(p.ID, p.Name, p.URL, p.Transport, false)
		if pane != nil {
			s.ActivePaneID.Set(pane.ID)
		}
	default:
		s.showToast(s.TPeek(i18n.KeyMaxPanesReached))
		return
	}
	s.syncSummaryFromLocalPanes()
}

// DropPresetToStage adds a stream preset into the multi-pane stage grid (or focuses it if already active).
func (s *AppState) DropPresetToStage(p settings.StreamPreset) {
	if strings.TrimSpace(p.URL) == "" {
		return
	}
	s.StageDragOver.Set(false)
	s.URLInput.Set(p.URL)
	s.Transport.Set(p.Transport)
	s.PersistSettings()

	if s.hooks.Controller != nil {
		if _, _, err := s.hooks.Controller.AddOrFocusPane(p.ID, p.Name, p.URL, p.Transport); err != nil {
			if errors.Is(err, media.ErrMaxPanesReached) {
				s.showToast(s.TPeek(i18n.KeyMaxPanesReached))
			} else {
				s.LastError.Set(err.Error())
			}
		}
		return
	}

	pane := s.addOrReuseLocalPane(p.ID, p.Name, p.URL, p.Transport, false)
	if pane == nil {
		s.showToast(s.TPeek(i18n.KeyMaxPanesReached))
		return
	}
	s.ActivePaneID.Set(pane.ID)
	s.syncSummaryFromLocalPanes()
}

func (s *AppState) addOrReuseLocalPane(streamID, name, rawURL string, trans settings.Transport, replaceActive bool) *PaneState {
	for _, pane := range s.Panes.Peek() {
		if pane.Connected.Peek() && sameEndpointUI(pane.URL.Peek(), pane.Transport.Peek(), rawURL, trans) {
			if streamID != "" {
				pane.StreamID.Set(streamID)
			}
			if name != "" {
				pane.StreamName.Set(name)
			}
			pane.PreviewPaused.Set(false)
			return pane
		}
	}
	if replaceActive {
		if active := s.ActivePanePeek(); active != nil {
			active.StreamID.Set(streamID)
			active.StreamName.Set(name)
			active.URL.Set(rawURL)
			active.Transport.Set(trans)
			active.Connected.Set(true)
			active.ConnState.Set(media.StateLive)
			active.PreviewPaused.Set(false)
			return active
		}
	}
	for _, pane := range s.Panes.Peek() {
		if !pane.Connected.Peek() {
			pane.StreamID.Set(streamID)
			pane.StreamName.Set(name)
			pane.URL.Set(rawURL)
			pane.Transport.Set(trans)
			pane.Connected.Set(true)
			pane.ConnState.Set(media.StateLive)
			return pane
		}
	}
	panes := s.Panes.Peek()
	if len(panes) >= media.MaxPanes {
		return nil
	}
	seq := s.localPaneSeq.Add(1)
	p := newPaneState(fmt.Sprintf("pane-%d", seq), streamID, name, rawURL, trans)
	if len(panes) == 0 && s.Bitmap != nil {
		p.Bitmap = s.Bitmap
	}
	p.Connected.Set(true)
	p.ConnState.Set(media.StateLive)
	p.PreviewActive.Set(true)
	next := append(slices.Clone(panes), p)
	s.Panes.Set(next)
	return p
}

func (s *AppState) closeLocalPane(paneID string) {
	panes := s.Panes.Peek()
	next := make([]*PaneState, 0, len(panes))
	for _, p := range panes {
		if p.ID != paneID {
			next = append(next, p)
		}
	}
	s.Panes.Set(next)
	if s.ActivePaneID.Peek() == paneID {
		if len(next) > 0 {
			s.ActivePaneID.Set(next[0].ID)
		} else {
			s.ActivePaneID.Set("")
		}
	}
	s.syncSummaryFromLocalPanes()
}

func (s *AppState) FocusPane(paneID string) {
	if paneID == "" || s.ActivePaneID.Peek() == paneID {
		return
	}
	if s.hooks.Controller != nil {
		s.hooks.Controller.FocusPane(paneID)
		return
	}
	for _, p := range s.Panes.Peek() {
		if p.ID == paneID {
			s.ActivePaneID.Set(paneID)
			s.syncSummaryFromLocalPanes()
			return
		}
	}
}

func (s *AppState) ClosePane(paneID string) {
	if paneID == "" {
		return
	}
	if s.hooks.Controller != nil {
		s.hooks.Controller.ClosePane(paneID)
		return
	}
	s.closeLocalPane(paneID)
}

func (s *AppState) ToggleRecording() {
	active := s.ActivePanePeek()
	if active != nil {
		s.ToggleRecordingPane(active.ID)
		return
	}
	if s.Recording.Peek() {
		s.ToggleRecordingAll()
		return
	}
	s.PersistSettings()
	if s.hooks.Controller != nil {
		if err := s.hooks.Controller.StartRecording(); err != nil {
			s.LastError.Set(err.Error())
		}
	} else if rawURL := strings.TrimSpace(s.URLInput.Peek()); rawURL != "" {
		p := s.addOrReuseLocalPane("", settings.SuggestStreamName(rawURL), rawURL, s.Transport.Peek(), false)
		if p != nil {
			p.Recording.Set(true)
			s.ActivePaneID.Set(p.ID)
			s.syncSummaryFromLocalPanes()
		}
	}
	if s.hooks.OnTraySync != nil {
		s.hooks.OnTraySync()
	}
}

func (s *AppState) ToggleRecordingPane(paneID string) {
	var target *PaneState
	for _, p := range s.Panes.Peek() {
		if p.ID == paneID {
			target = p
			break
		}
	}
	if target == nil {
		return
	}
	if target.Recording.Peek() {
		if s.hooks.Controller != nil {
			s.hooks.Controller.StopRecordingPane(paneID)
		} else {
			target.Recording.Set(false)
			s.syncSummaryFromLocalPanes()
		}
		if s.hooks.OnTraySync != nil {
			s.hooks.OnTraySync()
		}
		return
	}
	s.PersistSettings()
	if s.hooks.Controller != nil {
		if err := s.hooks.Controller.StartRecordingPane(paneID); err != nil {
			s.LastError.Set(err.Error())
		}
	} else {
		target.Recording.Set(true)
		s.syncSummaryFromLocalPanes()
	}
	if s.hooks.OnTraySync != nil {
		s.hooks.OnTraySync()
	}
}

func (s *AppState) ToggleRecordingAll() {
	if s.RecordingCount.Peek() > 0 {
		if s.hooks.Controller != nil {
			s.hooks.Controller.StopRecordingAll()
		} else {
			for _, p := range s.Panes.Peek() {
				p.Recording.Set(false)
			}
			s.syncSummaryFromLocalPanes()
		}
		if s.hooks.OnTraySync != nil {
			s.hooks.OnTraySync()
		}
		return
	}
	s.PersistSettings()
	if s.hooks.Controller != nil {
		if err := s.hooks.Controller.StartRecordingAll(); err != nil {
			s.LastError.Set(err.Error())
		}
	} else {
		for _, p := range s.Panes.Peek() {
			p.Recording.Set(true)
		}
		s.syncSummaryFromLocalPanes()
	}
	if s.hooks.OnTraySync != nil {
		s.hooks.OnTraySync()
	}
}

func (s *AppState) TogglePreviewPause() {
	if active := s.ActivePanePeek(); active != nil {
		s.TogglePreviewPausePane(active.ID)
		return
	}
	if s.hooks.Controller != nil {
		paused := s.hooks.Controller.TogglePreviewPause()
		s.PreviewPaused.Set(paused)
	}
}

func (s *AppState) TogglePreviewPausePane(paneID string) {
	if s.hooks.Controller != nil {
		paused := s.hooks.Controller.TogglePreviewPausePane(paneID)
		if paneID == s.ActivePaneID.Peek() {
			s.PreviewPaused.Set(paused)
		}
		return
	}
	for _, p := range s.Panes.Peek() {
		if p.ID == paneID {
			p.PreviewPaused.Update(func(v bool) bool { return !v })
			s.syncSummaryFromLocalPanes()
			return
		}
	}
}

func (s *AppState) ToggleMute() {
	if active := s.ActivePanePeek(); active != nil {
		s.ToggleMutePane(active.ID)
		return
	}
	if s.hooks.Controller != nil {
		muted := s.hooks.Controller.ToggleMute()
		s.Muted.Set(muted)
	}
}

func (s *AppState) ToggleMutePane(paneID string) {
	if s.hooks.Controller != nil {
		muted := s.hooks.Controller.ToggleMutePane(paneID)
		if paneID == s.ActivePaneID.Peek() {
			s.Muted.Set(muted)
		}
		return
	}
	for _, p := range s.Panes.Peek() {
		if p.ID == paneID {
			nextMuted := !p.Muted.Peek()
			p.Muted.Set(nextMuted)
			if !nextMuted {
				for _, other := range s.Panes.Peek() {
					if other.ID != p.ID {
						other.Muted.Set(true)
					}
				}
				s.ActivePaneID.Set(p.ID)
			}
			s.syncSummaryFromLocalPanes()
			return
		}
	}
}

func (s *AppState) SaveSnapshot() {
	if s.hooks.Controller == nil {
		return
	}
	outPath, err := s.hooks.Controller.SaveSnapshot()
	if err != nil {
		s.LastError.Set(err.Error())
		return
	}
	s.showToast(fmt.Sprintf("%s: %s", s.TPeek(i18n.KeySnapshotSaved), outPath))
}

// ToggleSidebar toggles the left sidebar and restores collapsed sections when reopening.
func (s *AppState) ToggleSidebar() {
	opening := !s.SidebarOpen.Peek()
	if opening && !s.StreamsExpanded.Peek() && !s.RecentExpanded.Peek() {
		s.StreamsExpanded.Set(true)
		s.RecentExpanded.Set(true)
	}
	s.SidebarOpen.Set(opening)
	s.PersistSettings()
}

// ToggleStreamsSection collapses/expands the top Streams section, auto-hiding the sidebar if both collapse.
func (s *AppState) ToggleStreamsSection() {
	next := !s.StreamsExpanded.Peek()
	s.StreamsExpanded.Set(next)
	if !next && !s.RecentExpanded.Peek() && s.SidebarOpen.Peek() {
		s.SidebarOpen.Set(false)
		s.PersistSettings()
	}
}

// ToggleRecentSection collapses/expands the bottom Recent Recordings section, auto-hiding the sidebar if both collapse.
func (s *AppState) ToggleRecentSection() {
	next := !s.RecentExpanded.Peek()
	s.RecentExpanded.Set(next)
	if !next && !s.StreamsExpanded.Peek() && s.SidebarOpen.Peek() {
		s.SidebarOpen.Set(false)
		s.PersistSettings()
	}
}

func (s *AppState) OpenAddStreamModal() {
	curURL := strings.TrimSpace(s.URLInput.Peek())
	s.StreamModalEditID.Set("")
	s.StreamModalError.Set("")
	s.StreamModalURL.Set(curURL)
	if curURL != "" {
		s.StreamModalName.Set(settings.SuggestStreamName(curURL))
	} else {
		s.StreamModalName.Set("")
	}
	s.StreamModalTransport.Set(s.Transport.Peek())
	s.StreamModalOpen.Set(true)
}

func (s *AppState) OpenEditStreamModal(p settings.StreamPreset) {
	tr := p.Transport
	if tr != settings.TransportUDP {
		tr = settings.TransportTCP
	}
	s.StreamModalEditID.Set(p.ID)
	s.StreamModalError.Set("")
	s.StreamModalName.Set(p.Name)
	s.StreamModalURL.Set(p.URL)
	s.StreamModalTransport.Set(tr)
	s.StreamModalOpen.Set(true)
}

func (s *AppState) CommitStreamModal() {
	rawURL := strings.TrimSpace(s.StreamModalURL.Peek())
	name := strings.TrimSpace(s.StreamModalName.Peek())
	editID := strings.TrimSpace(s.StreamModalEditID.Peek())

	if err := settings.ValidateStreamPreset(s.Streams.Peek(), editID, name, rawURL); err != nil {
		switch {
		case errors.Is(err, settings.ErrStreamURLEmpty):
			s.StreamModalError.Set(s.TPeek(i18n.KeyStreamURLEmpty))
		case errors.Is(err, settings.ErrStreamDuplicateName):
			s.StreamModalError.Set(s.TPeek(i18n.KeyStreamDuplicateName))
		case errors.Is(err, settings.ErrStreamDuplicateURL):
			s.StreamModalError.Set(s.TPeek(i18n.KeyStreamDuplicateURL))
		default:
			s.StreamModalError.Set(err.Error())
		}
		return
	}
	s.StreamModalError.Set("")
	if name == "" {
		name = settings.SuggestStreamName(rawURL)
	}
	tr := s.StreamModalTransport.Peek()
	if tr != settings.TransportUDP {
		tr = settings.TransportTCP
	}

	if editID == "" {
		preset := settings.StreamPreset{
			ID:        fmt.Sprintf("stream-%d", time.Now().UnixNano()),
			Name:      name,
			URL:       rawURL,
			Transport: tr,
		}
		s.Streams.Update(func(list []settings.StreamPreset) []settings.StreamPreset {
			out := slices.Clone(list)
			return append(out, preset)
		})
		s.URLInput.Set(rawURL)
		s.Transport.Set(tr)
		s.StreamModalOpen.Set(false)
		s.PersistSettings()
		return
	}

	var oldPreset settings.StreamPreset
	var found bool
	s.Streams.Update(func(list []settings.StreamPreset) []settings.StreamPreset {
		out := slices.Clone(list)
		for i := range out {
			if out[i].ID == editID {
				oldPreset = out[i]
				found = true
				out[i].Name = name
				out[i].URL = rawURL
				out[i].Transport = tr
				break
			}
		}
		return out
	})
	s.StreamModalOpen.Set(false)
	if !found {
		return
	}

	if strings.TrimSpace(s.URLInput.Peek()) == strings.TrimSpace(oldPreset.URL) {
		s.URLInput.Set(rawURL)
		s.Transport.Set(tr)
	}
	s.PersistSettings()

	var renameErr error
	if s.hooks.Controller != nil {
		renameErr = s.hooks.Controller.UpdateStreamMetadata(editID, oldPreset.Name, name, oldPreset.URL, rawURL, tr)
	} else {
		renameErr = media.RenameStreamRecordDir(s.OutputDir.Peek(), oldPreset.Name, name)
		for _, pane := range s.Panes.Peek() {
			if pane.StreamID.Peek() == editID || strings.TrimSpace(pane.URL.Peek()) == strings.TrimSpace(oldPreset.URL) {
				pane.StreamID.Set(editID)
				pane.StreamName.Set(name)
				pane.URL.Set(rawURL)
				pane.Transport.Set(tr)
			}
		}
	}
	s.RecentFiles.Set(media.ListRecentRecordings(s.OutputDir.Peek(), 10))
	if renameErr != nil {
		msg := fmt.Sprintf("%s: %v", s.TPeek(i18n.KeyRenameDirFailed), renameErr)
		s.LastError.Set(msg)
		s.showToast(msg)
	}
}

func (s *AppState) RequestDeleteStream(p settings.StreamPreset) {
	s.DeleteTarget.Set(p)
	s.DeleteConfirmOpen.Set(true)
}

func (s *AppState) CancelDeleteStream() {
	s.DeleteConfirmOpen.Set(false)
}

func (s *AppState) ConfirmDeleteStream() {
	target := s.DeleteTarget.Peek()
	s.DeleteConfirmOpen.Set(false)
	if target.ID == "" {
		return
	}
	s.DeleteStream(target.ID)
}

func (s *AppState) DeleteStream(id string) {
	s.Streams.Update(func(list []settings.StreamPreset) []settings.StreamPreset {
		out := make([]settings.StreamPreset, 0, len(list))
		for _, item := range list {
			if item.ID != id {
				out = append(out, item)
			}
		}
		return out
	})
	s.PersistSettings()
}

func (s *AppState) OpenOutputFolder() {
	if s.hooks.OpenFolder != nil {
		s.hooks.OpenFolder(s.OutputDir.Peek())
	}
}

func (s *AppState) OpenDataFolder() {
	if s.hooks.OpenFolder != nil {
		s.hooks.OpenFolder(s.DataDir.Peek())
	}
}

func (s *AppState) BrowseOutputFolder() {
	if s.hooks.BrowseDir == nil {
		return
	}
	go func() {
		chosen := s.hooks.BrowseDir(s.OutputDir.Peek())
		if strings.TrimSpace(chosen) != "" {
			s.Post(func() {
				s.OutputDir.Set(chosen)
				s.PersistSettings()
			})
		}
	}()
}

// FormatDuration formats d as HH:MM:SS.
func FormatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	totalSec := int64(d.Seconds())
	h := totalSec / 3600
	m := (totalSec / 60) % 60
	sec := totalSec % 60
	return fmt.Sprintf("%02d:%02d:%02d", h, m, sec)
}

// FormatBytes formats a byte count concisely (B / KB / MB / GB).
func FormatBytes(b int64) string {
	if b <= 0 {
		return "0 B"
	}
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case b >= gb:
		return fmt.Sprintf("%.2f GB", float64(b)/float64(gb))
	case b >= mb:
		return fmt.Sprintf("%.1f MB", float64(b)/float64(mb))
	case b >= kb:
		return fmt.Sprintf("%.0f KB", float64(b)/float64(kb))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

// FormatTimestampNow formats the current wall clock time as yyyy-MM-dd HH:mm:ss.
func FormatTimestampNow() string {
	return time.Now().Format(settings.DefaultTimestampLayout)
}
