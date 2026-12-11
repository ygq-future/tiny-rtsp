package ui

import (
	"image/png"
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
			if x > w/2-60 && x < w/2+60 && y > h/2-40 && y < h/2+40 {
				if x == w/2-59 || x == w/2+59 || y == h/2-39 || y == h/2+39 {
					luma = 210
				}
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

func TestShellUIInteractionsAndRenderVisuals(t *testing.T) {
	outDir := t.TempDir()
	cfg := settings.Default(outDir)
	cfg.Language = settings.LangZH
	cfg.Theme = settings.ThemeDark
	cfg.LastURL = "rtsp://admin:secret@192.168.1.50:554/cam1"
	cfg.Streams = []settings.StreamPreset{
		{ID: "cam1", Name: "Front Gate", URL: "rtsp://admin:secret@192.168.1.50:554/cam1", Transport: settings.TransportTCP},
		{ID: "cam2", Name: "Loading Bay", URL: "rtsp://192.168.1.51:554/sub", Transport: settings.TransportUDP},
	}

	var minimized, toggledMax, hidTray, closed bool
	st := NewAppState(cfg, "1.0.0", true, AppHooks{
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

	// Simulate live video stream + active recording + recent files.
	st.Bitmap.UpdateYUV(makeTestYUVImage(640, 360))
	st.applyTelemetryOnMain(media.Telemetry{
		State:          media.StateLive,
		Connected:      true,
		Recording:      true,
		RecordDuration: 14*time.Minute + 32*time.Second,
		RecordBytes:    18_400_000,
		ResolutionW:    1280,
		ResolutionH:    720,
		FPS:            25.0,
		BitrateBps:     420 * 1024,
		RSSBytes:       21_800_000,
		HeapBytes:      4_200_000,
		PreviewActive:  true,
		Muted:          true,
		FFmpegReady:    true,
		HWEncoder:      "libx264",
		RecentFiles: []media.RecordingFile{
			{Name: "Front_Gate_2026-12-11_01-00-00.mp4", Path: filepath.Join(outDir, "Front_Gate_2026-12-11_01-00-00.mp4"), Size: 42_500_000},
			{Name: "Front_Gate_2026-12-11_00-30-00.mp4", Path: filepath.Join(outDir, "Front_Gate_2026-12-11_00-30-00.mp4"), Size: 38_100_000},
		},
	})
	st.HasFrame.Set(true)
	st.ClockText.Set("2026-12-11 01:14:32")
	tt.Advance(400 * time.Millisecond)

	if !tt.HasText("LIVE · 1280×720 · 25.0 fps") {
		t.Fatalf("expected live telemetry HUD text, got %v", tt.Texts())
	}

	scratchDir := "/home/antigravity/.gemini/jetski/brain/v1/default/jetski_remote_agents_3p_devbox/a9b0c21b-0c85-448d-8ae2-8f78452d938b/scratch"
	if err := os.MkdirAll(scratchDir, 0o755); err == nil {
		saveTesterPNG(t, tt, filepath.Join(scratchDir, "dark_ui.png"))
	}

	// Toggle Light Mode and export Light Mode screenshot.
	if err := tt.Click(i18n.T(settings.LangZH, i18n.KeyToggleTheme)); err != nil {
		t.Fatalf("click toggle theme: %v", err)
	}
	tt.Advance(400 * time.Millisecond)
	if st.ThemeMode.Peek() != settings.ThemeLight {
		t.Fatalf("expected light theme after toggle, got %s", st.ThemeMode.Peek())
	}
	if err := os.MkdirAll(scratchDir, 0o755); err == nil {
		saveTesterPNG(t, tt, filepath.Join(scratchDir, "light_ui.png"))
	}

	// Open Settings in Light Mode and export Light Settings screenshot.
	if err := tt.Click(i18n.T(settings.LangZH, i18n.KeyOpenSettings)); err != nil {
		t.Fatalf("click settings: %v", err)
	}
	if !tt.Animating() {
		t.Fatalf("expected modal entrance animation in flight")
	}
	tt.Advance(400 * time.Millisecond)
	if err := os.MkdirAll(scratchDir, 0o755); err == nil {
		saveTesterPNG(t, tt, filepath.Join(scratchDir, "settings_dialog_light.png"))
	}

	// Switch to Dark inside Settings using the RadioGroup option and export Dark Settings screenshot.
	if err := tt.Click(i18n.T(settings.LangZH, i18n.KeyThemeDark)); err != nil {
		t.Fatalf("click Dark radio option in settings: %v", err)
	}
	tt.Advance(400 * time.Millisecond)
	if st.ThemeMode.Peek() != settings.ThemeDark {
		t.Fatalf("expected ThemeDark selected, got %s", st.ThemeMode.Peek())
	}
	if err := os.MkdirAll(scratchDir, 0o755); err == nil {
		saveTesterPNG(t, tt, filepath.Join(scratchDir, "settings_dialog_dark.png"))
	}

	// Close settings via top-right close button and verify exit animation settles cleanly.
	if err := tt.Click(i18n.T(settings.LangZH, i18n.KeyClose)); err != nil {
		t.Fatalf("click Close in settings: %v", err)
	}
	tt.Advance(400 * time.Millisecond)
	if st.SettingsOpen.Peek() {
		t.Fatalf("expected Settings dialog closed")
	}
	if tt.Animating() {
		t.Fatalf("expected modal exit animation settled")
	}

	// Toggle sidebar off & back on.
	if err := tt.Click(i18n.T(settings.LangZH, i18n.KeyToggleSidebar)); err != nil {
		t.Fatalf("click toggle sidebar: %v", err)
	}
	tt.Advance(400 * time.Millisecond)
	if st.SidebarOpen.Peek() {
		t.Fatalf("expected sidebar closed")
	}
	_ = tt.Click(i18n.T(settings.LangZH, i18n.KeyToggleSidebar))
	tt.Advance(400 * time.Millisecond)

	// Window controls callbacks work.
	_ = tt.Click(i18n.T(settings.LangZH, i18n.KeyWinMinimize))
	_ = tt.Click(i18n.T(settings.LangZH, i18n.KeyWinMaximize))
	_ = tt.Click(i18n.T(settings.LangZH, i18n.KeyHideToTray))
	_ = tt.Click(i18n.T(settings.LangZH, i18n.KeyWinClose))
	if !minimized || !toggledMax || !hidTray || !closed {
		t.Fatalf("window controls not triggered: min=%v max=%v tray=%v close=%v", minimized, toggledMax, hidTray, closed)
	}

	// Background window hidden event updates WindowHidden signal.
	tt.SetWindowHidden(true)
	tt.Advance(50 * time.Millisecond)
	if !st.WindowHidden.Peek() {
		t.Fatalf("expected WindowHidden true after SetWindowHidden(true)")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("detected untracked signal reads after interactions: %v", u)
	}
}

func saveTesterPNG(t *testing.T, tt *ui.Tester, path string) {
	t.Helper()
	img := tt.Image()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
}
