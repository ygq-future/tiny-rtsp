package ui

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/i18n"
	"tiny-rtsp/internal/media"
	"tiny-rtsp/internal/settings"
)

func makeTestYUVImage(w, h int) *ui.YUVImage {
	cw, ch := (w+1)/2, (h+1)/2
	yPlane := make([]byte, w*h)
	uPlane := make([]byte, cw*ch)
	vPlane := make([]byte, cw*ch)

	for y := range h {
		for x := range w {
			luma := byte(24 + (x*40)/w + (y*28)/h)
			if x%80 == 0 || y%80 == 0 {
				luma = 72
			}
			yPlane[y*w+x] = luma
		}
	}
	for i := range uPlane {
		uPlane[i] = 128
		vPlane[i] = 128
	}

	return &ui.YUVImage{
		Format:    ui.I420,
		Width:     w,
		Height:    h,
		Planes:    [3][]byte{yPlane, uPlane, vPlane},
		Strides:   [3]int{w, cw, cw},
		Matrix:    ui.BT709,
		FullRange: false,
	}
}

func dragElementTo(tt *ui.Tester, from, to ui.Point) {
	tt.Press(from, 0)
	tt.MoveTo(ui.Point{X: from.X + 10, Y: from.Y + 6})
	tt.MoveTo(to)
	tt.Release(to)
}

func TestContainRectAndTimestampScaleHelpers(t *testing.T) {
	// 16:9 video inside taller 800x600 container -> centered vertically with letterbox bars.
	x, y, w, h := computeContainRect(800, 600, 1280, 720)
	if math.Abs(float64(x)) > 0.1 || math.Abs(float64(w-800)) > 0.1 || math.Abs(float64(h-450)) > 0.1 || math.Abs(float64(y-75)) > 0.1 {
		t.Fatalf("unexpected contain rect: (%v, %v, %v, %v)", x, y, w, h)
	}

	// Scaling 24px OSD from 720p source down to 360px display height -> 12px.
	sz := scaledTimestampFontSize(24, 360, 720)
	if math.Abs(float64(sz-12)) > 0.1 {
		t.Fatalf("scaledTimestampFontSize = %v, want 12", sz)
	}
	// Clamped floor 10px
	if szMin := scaledTimestampFontSize(18, 120, 1080); szMin != 10 {
		t.Fatalf("expected min clamp 10, got %v", szMin)
	}
}

func TestShellUIAnimationsStabilityDragMultiPaneAndModals(t *testing.T) {
	outDir := t.TempDir()
	dataDir := filepath.Join(t.TempDir(), "app-data")

	// Seed an existing recording subfolder for "Front Gate" so Edit rename can be verified.
	gateDateDir := media.DateRecordDir(outDir, "Front Gate", time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC))
	if err := os.MkdirAll(gateDateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gateDateDir, "Front_Gate_2026-12-11_01-00-00.mp4"), []byte("seed"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := settings.Default(outDir)
	cfg.Language = settings.LangZH
	cfg.Theme = settings.ThemeDark
	cfg.LastURL = "rtsp://admin:secret@192.168.1.50:554/cam1"
	cfg.TimestampEnabled = true
	cfg.TimestampPosition = settings.PosBottomLeft
	cfg.Streams = []settings.StreamPreset{
		{ID: "cam1", Name: "Front Gate", URL: "rtsp://admin:secret@192.168.1.50:554/cam1", Transport: settings.TransportTCP},
		{ID: "cam2", Name: "Loading Bay", URL: "rtsp://192.168.1.51:554/sub", Transport: settings.TransportUDP},
	}

	var minimized, toggledMax, hidTray, closed bool
	st := NewAppState(cfg, "1.0.0", true, AppHooks{
		DataDir:  dataDir,
		Portable: true,
		Window: WindowControls{
			IsMaximized: ui.NewSignal(false),
			OnMinimize:  func() { minimized = true },
			OnToggleMax: func() { toggledMax = true },
			OnHideTray:  func() { hidTray = true },
			OnClose:     func() { closed = true },
		},
	})

	tt := ui.NewTester(ShellView(st), 1080, 680)
	defer tt.Close()
	tt.Advance(400 * time.Millisecond)

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("detected untracked signal reads: %v", u)
	}

	// 1. Verify bottom transport deck stays horizontally anchored when telemetry swings wildly.
	recBtnIdle, okRec := tt.Find(i18n.T(settings.LangZH, i18n.KeyStartRec))
	deckLeftIdle, okLeft := tt.Find("deck-left")
	deckRightIdle, okRight := tt.Find("deck-right")
	if !okRec || !okLeft || !okRight {
		t.Fatalf("missing deck elements: rec=%v left=%v right=%v", okRec, okLeft, okRight)
	}

	// 2. Simulate live preview WITHOUT recording -> live timestamp overlay MUST be rendered!
	st.Bitmap.UpdateYUV(makeTestYUVImage(640, 360))
	st.applyTelemetryOnMain(media.Telemetry{
		State:         media.StateLive,
		Connected:     true,
		Recording:     false,
		ResolutionW:   1280,
		ResolutionH:   720,
		FPS:           25.0,
		BitrateBps:    420 * 1024,
		RSSBytes:      21_800_000,
		PreviewActive: true,
		Muted:         true,
		FFmpegReady:   true,
		HWEncoder:     "libx264",
		ActivePaneID:  "pane-1",
		Panes: []media.PaneTelemetry{{
			PaneID:        "pane-1",
			StreamID:      "cam1",
			StreamName:    "Front Gate",
			URL:           cfg.Streams[0].URL,
			Transport:     settings.TransportTCP,
			State:         media.StateLive,
			Connected:     true,
			Recording:     false,
			ResolutionW:   1280,
			ResolutionH:   720,
			FPS:           25.0,
			BitrateBps:    420 * 1024,
			PreviewActive: true,
			Muted:         true,
		}},
	})
	st.Panes.Peek()[0].HasFrame.Set(true)
	st.HasFrame.Set(true)
	st.ClockText.Set("2026-12-11 01:14:32")
	tt.Advance(400 * time.Millisecond)

	if !tt.HasText("LIVE · 1280×720 · 25.0 fps") {
		t.Fatalf("expected live telemetry HUD text, got %v", tt.Texts())
	}
	osdBottomLeft, okOSD := tt.Find("live-timestamp-osd")
	if !okOSD {
		t.Fatalf("expected live preview timestamp overlay to render even when not recording")
	}

	// Switch timestamp position to top-right -> live preview timestamp moves immediately.
	st.TimestampPosition.Set(settings.PosTopRight)
	tt.Advance(250 * time.Millisecond)
	osdTopRight, okOSD2 := tt.Find("live-timestamp-osd")
	if !okOSD2 || osdTopRight.X <= osdBottomLeft.X || osdTopRight.Y >= osdBottomLeft.Y {
		t.Fatalf("expected timestamp overlay to move to top-right: bl=%+v tr=%+v", osdBottomLeft, osdTopRight)
	}

	// Simulate active recording with huge bitrate & byte count -> transport deck buttons must NOT drift!
	st.applyTelemetryOnMain(media.Telemetry{
		State:          media.StateLive,
		Connected:      true,
		Recording:      true,
		RecordingCount: 1,
		RecordDuration: 12*time.Hour + 34*time.Minute + 56*time.Second,
		RecordBytes:    987_654_321,
		ResolutionW:    1280,
		ResolutionH:    720,
		FPS:            25.0,
		BitrateBps:     12_500_000,
		RSSBytes:       185_400_000,
		PreviewActive:  true,
		Muted:          true,
		FFmpegReady:    true,
		HWEncoder:      "libx264",
		ActivePaneID:   "pane-1",
		Panes: []media.PaneTelemetry{{
			PaneID:         "pane-1",
			StreamID:       "cam1",
			StreamName:     "Front Gate",
			URL:            cfg.Streams[0].URL,
			Transport:      settings.TransportTCP,
			State:          media.StateLive,
			Connected:      true,
			Recording:      true,
			RecordDuration: 12*time.Hour + 34*time.Minute + 56*time.Second,
			RecordBytes:    987_654_321,
			ResolutionW:    1280,
			ResolutionH:    720,
			FPS:            25.0,
			BitrateBps:     12_500_000,
			PreviewActive:  true,
			Muted:          true,
		}},
	})
	tt.Advance(250 * time.Millisecond)

	recBtnActive, okRecActive := tt.Find(i18n.T(settings.LangZH, i18n.KeyStopRec))
	deckLeftActive, _ := tt.Find("deck-left")
	deckRightActive, _ := tt.Find("deck-right")
	if !okRecActive {
		t.Fatalf("expected stop recording button")
	}
	if math.Abs(float64(recBtnActive.X-recBtnIdle.X)) > 0.5 ||
		math.Abs(float64(deckLeftActive.X-deckLeftIdle.X)) > 0.5 ||
		math.Abs(float64(deckRightActive.X-deckRightIdle.X)) > 0.5 {
		t.Fatalf("transport deck drifted on telemetry change: idle=(%v,%v,%v) active=(%v,%v,%v)",
			deckLeftIdle.X, recBtnIdle.X, deckRightIdle.X, deckLeftActive.X, recBtnActive.X, deckRightActive.X)
	}

	// 3. Test sidebar collapse & expand animation!
	sbRectBefore, okSB := tt.Find("sidebar-container")
	if !okSB || sbRectBefore.W < 200 {
		t.Fatalf("expected expanded sidebar width, got %+v", sbRectBefore)
	}
	if err := tt.Click(i18n.T(settings.LangZH, i18n.KeyToggleSidebar)); err != nil {
		t.Fatalf("click toggle sidebar: %v", err)
	}
	if !tt.Animating() {
		t.Fatalf("expected sidebar collapse animation in flight")
	}
	tt.Advance(90 * time.Millisecond)
	sbRectMid, _ := tt.Find("sidebar-container")
	if sbRectMid.W <= 0 || sbRectMid.W >= sbRectBefore.W {
		t.Fatalf("expected intermediate animated sidebar width in (0, %v), got %v", sbRectBefore.W, sbRectMid.W)
	}
	tt.Advance(300 * time.Millisecond)
	sbRectClosed, _ := tt.Find("sidebar-container")
	if st.SidebarOpen.Peek() || sbRectClosed.W > 0.5 {
		t.Fatalf("expected sidebar collapsed to 0, open=%v width=%v", st.SidebarOpen.Peek(), sbRectClosed.W)
	}

	// Expand sidebar back on smoothly.
	_ = tt.Click(i18n.T(settings.LangZH, i18n.KeyToggleSidebar))
	if !tt.Animating() {
		t.Fatalf("expected sidebar expand animation in flight")
	}
	tt.Advance(350 * time.Millisecond)
	sbRectReopened, _ := tt.Find("sidebar-container")
	if !st.SidebarOpen.Peek() || math.Abs(float64(sbRectReopened.W-sbRectBefore.W)) > 1 {
		t.Fatalf("expected sidebar restored to %v, got %v", sbRectBefore.W, sbRectReopened.W)
	}

	// 4. Test duplicate preset click does NOT alter/drop existing pane, and drag-and-drop creates 2-pane grid!
	if err := tt.Click("Front Gate"); err != nil {
		t.Fatalf("click existing stream preset: %v", err)
	}
	tt.Advance(100 * time.Millisecond)
	if len(st.Panes.Peek()) != 1 {
		t.Fatalf("expected duplicate preset click to keep 1 pane, got %d", len(st.Panes.Peek()))
	}

	bayRect, okBay := tt.Find("Loading Bay")
	stageRect, okStage := tt.Find("preview-stage")
	if !okBay || !okStage {
		t.Fatalf("missing drag source or stage target: bay=%v stage=%v", okBay, okStage)
	}
	dragElementTo(tt, bayRect.Center(), stageRect.Center())
	tt.Advance(300 * time.Millisecond)
	if len(st.Panes.Peek()) != 2 {
		t.Fatalf("expected 2 panes after dragging Loading Bay to stage, got %d", len(st.Panes.Peek()))
	}
	if !tt.HasText(i18n.T(settings.LangZH, i18n.KeyStopRecAll)) {
		t.Fatalf("expected multi-pane deck Stop All control when 2 panes open and 1 recording")
	}

	// Per-pane recording indicator red dot badge visible!
	if _, okBadge := tt.Find("pane-rec-indicator"); !okBadge {
		t.Fatalf("expected pane-rec-indicator badge on recording pane")
	}

	// 5. Test Stream Edit modal renames stream preset AND recording folder!
	editLabel := i18n.T(settings.LangZH, i18n.KeyEditStream) + " Front Gate"
	if err := tt.Click(editLabel); err != nil {
		t.Fatalf("click edit stream: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	st.StreamModalName.Set("Gate Renamed")
	if err := tt.Click(i18n.T(settings.LangZH, i18n.KeySave)); err != nil {
		t.Fatalf("click save edit stream: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	if _, err := os.Stat(media.StreamRecordDir(outDir, "Gate Renamed")); err != nil {
		t.Fatalf("expected recording dir renamed to Gate Renamed: %v", err)
	}

	// 6. Test Delete Confirmation modal (Cancel keeps preset, Confirm deletes preset).
	delLabel := i18n.T(settings.LangZH, i18n.KeyDeleteStream) + " Loading Bay"
	if err := tt.Click(delLabel); err != nil {
		t.Fatalf("click delete stream: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	if !st.DeleteConfirmOpen.Peek() {
		t.Fatalf("expected delete confirmation dialog to open")
	}
	if err := tt.Click(i18n.T(settings.LangZH, i18n.KeyCancel)); err != nil {
		t.Fatalf("click cancel delete: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	if len(st.Streams.Peek()) != 2 {
		t.Fatalf("expected cancel to preserve both streams, got %d", len(st.Streams.Peek()))
	}

	_ = tt.Click(delLabel)
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click(i18n.T(settings.LangZH, i18n.KeyConfirmDelete)); err != nil {
		t.Fatalf("click confirm delete: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	if len(st.Streams.Peek()) != 1 {
		t.Fatalf("expected 1 stream remaining after confirmed delete, got %d", len(st.Streams.Peek()))
	}

	// 7. Open Settings dialog and verify Data Directory + Portable badge display.
	if err := tt.Click(i18n.T(settings.LangZH, i18n.KeyOpenSettings)); err != nil {
		t.Fatalf("click settings: %v", err)
	}
	if !tt.Animating() {
		t.Fatalf("expected modal entrance animation in flight")
	}
	tt.Advance(400 * time.Millisecond)
	if !tt.HasText(i18n.T(settings.LangZH, i18n.KeyDataDir)) || !tt.HasText(i18n.T(settings.LangZH, i18n.KeyModePortable)) {
		t.Fatalf("expected data directory & portable badge in settings, got %v", tt.Texts())
	}

	// Switch theme inside Settings and close cleanly.
	if err := tt.Click(i18n.T(settings.LangZH, i18n.KeyThemeLight)); err != nil {
		t.Fatalf("click Light radio option in settings: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	if st.ThemeMode.Peek() != settings.ThemeLight {
		t.Fatalf("expected ThemeLight selected, got %s", st.ThemeMode.Peek())
	}
	if err := tt.Click(i18n.T(settings.LangZH, i18n.KeyClose)); err != nil {
		t.Fatalf("click Close in settings: %v", err)
	}
	tt.Advance(400 * time.Millisecond)
	if st.SettingsOpen.Peek() || tt.Animating() {
		t.Fatalf("expected Settings dialog closed and settled")
	}

	// 8. Window controls callbacks & background hidden signal.
	_ = tt.Click(i18n.T(settings.LangZH, i18n.KeyWinMinimize))
	_ = tt.Click(i18n.T(settings.LangZH, i18n.KeyWinMaximize))
	_ = tt.Click(i18n.T(settings.LangZH, i18n.KeyHideToTray))
	_ = tt.Click(i18n.T(settings.LangZH, i18n.KeyWinClose))
	if !minimized || !toggledMax || !hidTray || !closed {
		t.Fatalf("window controls not triggered: min=%v max=%v tray=%v close=%v", minimized, toggledMax, hidTray, closed)
	}

	tt.SetWindowHidden(true)
	tt.Advance(50 * time.Millisecond)
	if !st.WindowHidden.Peek() {
		t.Fatalf("expected WindowHidden true after SetWindowHidden(true)")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("detected untracked signal reads after interactions: %v", u)
	}
}

func TestMultiPaneGridFourPanesAndTransitions(t *testing.T) {
	cfg := settings.Default(t.TempDir())
	cfg.Language = settings.LangEN
	cfg.Streams = []settings.StreamPreset{
		{ID: "s1", Name: "Cam1", URL: "rtsp://192.168.1.11/1", Transport: settings.TransportTCP},
		{ID: "s2", Name: "Cam2", URL: "rtsp://192.168.1.12/1", Transport: settings.TransportTCP},
		{ID: "s3", Name: "Cam3", URL: "rtsp://192.168.1.13/1", Transport: settings.TransportTCP},
		{ID: "s4", Name: "Cam4", URL: "rtsp://192.168.1.14/1", Transport: settings.TransportTCP},
		{ID: "s5", Name: "Cam5", URL: "rtsp://192.168.1.15/1", Transport: settings.TransportTCP},
	}

	st := NewAppState(cfg, "1.0.0", true, AppHooks{})
	tt := ui.NewTester(ShellView(st), 1080, 680)
	defer tt.Close()
	tt.Advance(300 * time.Millisecond)

	stage, ok := tt.Find("preview-stage")
	if !ok {
		t.Fatalf("missing preview-stage")
	}

	for i := range 3 {
		src, okSrc := tt.Find(cfg.Streams[i].Name)
		if !okSrc {
			t.Fatalf("missing preset %s", cfg.Streams[i].Name)
		}
		dragElementTo(tt, src.Center(), stage.Center())
		tt.Advance(250 * time.Millisecond)
	}

	if len(st.Panes.Peek()) != 3 {
		t.Fatalf("expected 3 panes, got %d", len(st.Panes.Peek()))
	}
	if _, okHint := tt.Find("drop-slot-hint"); !okHint {
		t.Fatalf("expected drop-slot-hint as 4th cell when 3 panes active")
	}

	// Add 4th stream -> fills 2x2 grid and replaces drop-slot-hint.
	src4, _ := tt.Find("Cam4")
	dragElementTo(tt, src4.Center(), stage.Center())
	tt.Advance(250 * time.Millisecond)
	if len(st.Panes.Peek()) != 4 {
		t.Fatalf("expected 4 panes, got %d", len(st.Panes.Peek()))
	}
	if _, okHint := tt.Find("drop-slot-hint"); okHint {
		t.Fatalf("expected drop-slot-hint removed when 4 panes active")
	}

	// 5th stream must not exceed MaxPanes (4).
	src5, _ := tt.Find("Cam5")
	dragElementTo(tt, src5.Center(), stage.Center())
	tt.Advance(200 * time.Millisecond)
	if len(st.Panes.Peek()) != 4 {
		t.Fatalf("expected max 4 panes enforced, got %d", len(st.Panes.Peek()))
	}

	// Close one pane -> smoothly animates back to 3 panes + drop-slot-hint.
	st.ClosePane(st.Panes.Peek()[0].ID)
	tt.Advance(250 * time.Millisecond)
	if len(st.Panes.Peek()) != 3 {
		t.Fatalf("expected 3 panes after close, got %d", len(st.Panes.Peek()))
	}
	if _, okHint := tt.Find("drop-slot-hint"); !okHint {
		t.Fatalf("expected drop-slot-hint restored when down to 3 panes")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked signal reads: %v", u)
	}
}
