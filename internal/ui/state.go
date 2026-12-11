package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"sync"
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
	Controller   *media.StreamController
	SaveSettings func(settings.Settings)
	OpenFolder   func(path string)
	BrowseDir    func(current string) string
	Window       WindowControls
	OnTraySync   func()
}

// AppState holds all retained reactive signals for the TinyRTSP UI.
type AppState struct {
	hooks      AppHooks
	AppVersion string

	ctxMu sync.Mutex
	uiCtx *ui.Context

	// Single GPU-backed YUV-capable bitmap reused for every incoming frame.
	Bitmap *ui.Bitmap

	// Appearance & Shell
	ThemeMode     *ui.Signal[settings.ThemeMode]
	SystemDark    *ui.Signal[bool]
	Lang          *ui.Signal[settings.Language]
	SidebarOpen   *ui.Signal[bool]
	SettingsOpen  *ui.Signal[bool]
	AddStreamOpen *ui.Signal[bool]
	AddStreamName *ui.Signal[string]
	AddStreamURL  *ui.Signal[string]

	// Stream Connection & Presets
	URLInput    *ui.Signal[string]
	Transport   *ui.Signal[settings.Transport]
	Streams     *ui.Signal[[]settings.StreamPreset]
	RecentFiles *ui.Signal[[]media.RecordingFile]

	// Settings Signals
	OutputDir         *ui.Signal[string]
	Container         *ui.Signal[settings.Container]
	SegmentMinutes    *ui.Signal[int]
	TimestampEnabled  *ui.Signal[bool]
	TimestampMode     *ui.Signal[settings.TimestampMode]
	TimestampPosition *ui.Signal[settings.TimestampPosition]
	TimestampFormat   *ui.Signal[string]
	TimestampFontSize *ui.Signal[int]
	Encoder           *ui.Signal[settings.EncoderMode]
	PreviewMaxHeight  *ui.Signal[int]
	RecordAudio       *ui.Signal[bool]
	CloseToTray       *ui.Signal[bool]
	PausePreviewBg    *ui.Signal[bool]
	MaxRetentionFiles *ui.Signal[int]

	// Live Telemetry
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
}

// NewAppState initializes reactive UI signals from initial settings and environment flags.
func NewAppState(cfg settings.Settings, version string, ffmpegReady bool, hooks AppHooks) *AppState {
	blank := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			blank.SetRGBA(x, y, color.RGBA{R: 7, G: 7, B: 9, A: 255})
		}
	}
	if hooks.Window.IsMaximized == nil {
		hooks.Window.IsMaximized = ui.NewSignal(false)
	}
	if strings.TrimSpace(version) == "" {
		version = "1.0.0"
	}

	st := &AppState{
		hooks:             hooks,
		AppVersion:        version,
		Bitmap:            ui.NewBitmap(blank),
		ThemeMode:         ui.NewSignal(cfg.Theme),
		SystemDark:        ui.NewSignal(true),
		Lang:              ui.NewSignal(cfg.Language),
		SidebarOpen:       ui.NewSignal(cfg.SidebarOpen),
		SettingsOpen:      ui.NewSignal(false),
		AddStreamOpen:     ui.NewSignal(false),
		AddStreamName:     ui.NewSignal(""),
		AddStreamURL:      ui.NewSignal(""),
		URLInput:          ui.NewSignal(cfg.LastURL),
		Transport:         ui.NewSignal(cfg.Transport),
		Streams:           ui.NewSignalFunc(slices.Clone(cfg.Streams), slices.Equal),
		RecentFiles:       ui.NewSignalFunc(media.ListRecentRecordings(cfg.OutputDir, 10), slices.Equal),
		OutputDir:         ui.NewSignal(cfg.OutputDir),
		Container:         ui.NewSignal(cfg.Container),
		SegmentMinutes:    ui.NewSignal(cfg.SegmentMinutes),
		TimestampEnabled:  ui.NewSignal(cfg.TimestampEnabled),
		TimestampMode:     ui.NewSignal(cfg.TimestampMode),
		TimestampPosition: ui.NewSignal(cfg.TimestampPosition),
		TimestampFormat:   ui.NewSignal(cfg.TimestampFormat),
		TimestampFontSize: ui.NewSignal(cfg.TimestampFontSize),
		Encoder:           ui.NewSignal(cfg.Encoder),
		PreviewMaxHeight:  ui.NewSignal(cfg.PreviewMaxHeight),
		RecordAudio:       ui.NewSignal(cfg.RecordAudio),
		CloseToTray:       ui.NewSignal(cfg.CloseToTray),
		PausePreviewBg:    ui.NewSignal(cfg.PausePreviewInBackground),
		MaxRetentionFiles: ui.NewSignal(cfg.MaxRetentionFiles),
		ConnState:         ui.NewSignal(media.StateIdle),
		Connected:         ui.NewSignal(false),
		Recording:         ui.NewSignal(false),
		RecordDuration:    ui.NewSignal(time.Duration(0)),
		RecordBytes:       ui.NewSignal(int64(0)),
		ResW:              ui.NewSignal(0),
		ResH:              ui.NewSignal(0),
		FPS:               ui.NewSignal(0.0),
		BitrateBps:        ui.NewSignal(uint64(0)),
		RSSBytes:          ui.NewSignal(uint64(0)),
		HeapBytes:         ui.NewSignal(uint64(0)),
		PreviewActive:     ui.NewSignal(false),
		PreviewPaused:     ui.NewSignal(false),
		Muted:             ui.NewSignal(true),
		WindowHidden:      ui.NewSignal(false),
		HasFrame:          ui.NewSignal(false),
		FFmpegReady:       ui.NewSignal(ffmpegReady),
		HWEncoder:         ui.NewSignal("libx264"),
		LastError:         ui.NewSignal(""),
		ClockText:         ui.NewSignal(FormatTimestampNow(cfg.TimestampFormat)),
	}
	return st
}

// BindContext registers the active MyGo UI context for safe cross-goroutine updates.
func (s *AppState) BindContext(c *ui.Context) {
	s.ctxMu.Lock()
	s.uiCtx = c
	s.ctxMu.Unlock()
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

// NotifyFrame is invoked by FrameMailbox when a new decoded I420 frame is ready.
func (s *AppState) NotifyFrame() {
	s.Post(func() {
		if s.hooks.Controller == nil {
			return
		}
		if img, ok := s.hooks.Controller.ConsumeDisplayFrame(); ok {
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
	prevState := s.ConnState.Peek()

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
	s.ClockText.Set(FormatTimestampNow(s.TimestampFormat.Peek()))

	if !tel.PreviewActive {
		// Keep last frame visible only if user manually paused; clear if disconnected or background-shed.
		if !tel.Connected || (s.WindowHidden.Peek() && s.PausePreviewBg.Peek()) {
			s.HasFrame.Set(false)
		}
	}

	if (prevRec != tel.Recording || prevState != tel.State) && s.hooks.OnTraySync != nil {
		s.hooks.OnTraySync()
	}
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
		TimestampFormat:          s.TimestampFormat.Peek(),
		TimestampFontSize:        s.TimestampFontSize.Peek(),
		Encoder:                  s.Encoder.Peek(),
		PreviewMaxHeight:         s.PreviewMaxHeight.Peek(),
		RecordAudio:              s.RecordAudio.Peek(),
		CloseToTray:              s.CloseToTray.Peek(),
		PausePreviewInBackground: s.PausePreviewBg.Peek(),
		MaxRetentionFiles:        s.MaxRetentionFiles.Peek(),
		SidebarOpen:              s.SidebarOpen.Peek(),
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

func (s *AppState) ToggleConnect() {
	if s.Connected.Peek() {
		if s.hooks.Controller != nil {
			s.hooks.Controller.Disconnect()
		} else {
			s.Connected.Set(false)
			s.ConnState.Set(media.StateIdle)
			s.HasFrame.Set(false)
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
	} else {
		s.Connected.Set(true)
		s.ConnState.Set(media.StateLive)
	}
}

func (s *AppState) ConnectPreset(p settings.StreamPreset) {
	s.URLInput.Set(p.URL)
	s.Transport.Set(p.Transport)
	s.PersistSettings()
	if s.hooks.Controller != nil {
		if err := s.hooks.Controller.Connect(p.URL, p.Transport); err != nil {
			s.LastError.Set(err.Error())
		}
	} else {
		s.Connected.Set(true)
		s.ConnState.Set(media.StateLive)
	}
}

func (s *AppState) ToggleRecording() {
	if s.Recording.Peek() {
		if s.hooks.Controller != nil {
			s.hooks.Controller.StopRecording()
		} else {
			s.Recording.Set(false)
		}
		if s.hooks.OnTraySync != nil {
			s.hooks.OnTraySync()
		}
		return
	}
	s.PersistSettings()
	if s.hooks.Controller != nil {
		if err := s.hooks.Controller.StartRecording(); err != nil {
			s.LastError.Set(err.Error())
		}
	} else if strings.TrimSpace(s.URLInput.Peek()) != "" {
		s.Recording.Set(true)
		s.Connected.Set(true)
		s.ConnState.Set(media.StateLive)
	}
	if s.hooks.OnTraySync != nil {
		s.hooks.OnTraySync()
	}
}

func (s *AppState) TogglePreviewPause() {
	if s.hooks.Controller != nil {
		paused := s.hooks.Controller.TogglePreviewPause()
		s.PreviewPaused.Set(paused)
	} else {
		s.PreviewPaused.Update(func(v bool) bool { return !v })
	}
}

func (s *AppState) ToggleMute() {
	if s.hooks.Controller != nil {
		muted := s.hooks.Controller.ToggleMute()
		s.Muted.Set(muted)
	} else {
		s.Muted.Update(func(v bool) bool { return !v })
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
	s.ctxMu.Lock()
	c := s.uiCtx
	s.ctxMu.Unlock()
	if c != nil {
		c.Toast(fmt.Sprintf("%s: %s", s.TPeek(i18n.KeySnapshotSaved), outPath))
	}
}

func (s *AppState) OpenAddStreamModal() {
	curURL := strings.TrimSpace(s.URLInput.Peek())
	s.AddStreamURL.Set(curURL)
	if curURL != "" {
		s.AddStreamName.Set(settings.SuggestStreamName(curURL))
	} else {
		s.AddStreamName.Set("")
	}
	s.AddStreamOpen.Set(true)
}

func (s *AppState) CommitAddStream() {
	rawURL := strings.TrimSpace(s.AddStreamURL.Peek())
	if rawURL == "" {
		return
	}
	name := strings.TrimSpace(s.AddStreamName.Peek())
	if name == "" {
		name = settings.SuggestStreamName(rawURL)
	}
	preset := settings.StreamPreset{
		ID:        fmt.Sprintf("stream-%d", time.Now().UnixNano()),
		Name:      name,
		URL:       rawURL,
		Transport: s.Transport.Peek(),
	}
	s.Streams.Update(func(list []settings.StreamPreset) []settings.StreamPreset {
		out := slices.Clone(list)
		return append(out, preset)
	})
	s.URLInput.Set(rawURL)
	s.AddStreamOpen.Set(false)
	s.PersistSettings()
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

// FormatTimestampNow formats current time using the configured strftime format.
func FormatTimestampNow(fmtStr string) string {
	now := time.Now()
	switch fmtStr {
	case "%Y/%m/%d %H:%M:%S":
		return now.Format("2006/01/02 15:04:05")
	case "%Y-%m-%dT%H:%M:%S":
		return now.Format("2006-01-02T15:04:05")
	default:
		return now.Format("2006-01-02 15:04:05")
	}
}
