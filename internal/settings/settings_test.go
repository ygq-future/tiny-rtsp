package settings

import (
	"path/filepath"
	"testing"
)

func TestLoadSaveRoundtripAndNormalize(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "settings.json")
	outDir := filepath.Join(dir, "recordings")

	// Missing file returns defaults without error.
	got, err := Load(cfgPath, outDir)
	if err != nil {
		t.Fatalf("Load missing: %v", err)
	}
	if got.Theme != ThemeDark || got.Language != LangZH || got.SegmentMinutes != 30 {
		t.Fatalf("unexpected default settings: %+v", got)
	}

	got.Theme = ThemeMode("invalid")
	got.SegmentMinutes = 999
	got.TimestampFontSize = 11
	got.MaxRetentionFiles = -5
	got.LastURL = "rtsp://admin:secret@192.168.1.50:554/stream1"
	got.Streams = []StreamPreset{{ID: "s1", URL: got.LastURL}}

	if err := Save(cfgPath, got, outDir); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := Load(cfgPath, outDir)
	if err != nil {
		t.Fatalf("Load saved: %v", err)
	}
	if loaded.Theme != ThemeDark {
		t.Fatalf("expected normalized theme dark, got %s", loaded.Theme)
	}
	if loaded.SegmentMinutes != 30 {
		t.Fatalf("expected normalized segment 30, got %d", loaded.SegmentMinutes)
	}
	if loaded.TimestampFontSize != 24 {
		t.Fatalf("expected normalized font size 24, got %d", loaded.TimestampFontSize)
	}
	if loaded.MaxRetentionFiles != 0 {
		t.Fatalf("expected clamped retention 0, got %d", loaded.MaxRetentionFiles)
	}
	if len(loaded.Streams) != 1 || loaded.Streams[0].Name == "" || loaded.Streams[0].Transport != TransportTCP {
		t.Fatalf("expected normalized stream preset, got %+v", loaded.Streams)
	}
}

func TestMaskRTSPURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"rtsp://192.168.1.10/live", "rtsp://192.168.1.10/live"},
		{"rtsp://admin:pass123@192.168.1.10:554/ch1?tcp", "rtsp://admin:****@192.168.1.10:554/ch1?tcp"},
		{"rtsp://admin@192.168.1.10/ch1", "rtsp://admin@192.168.1.10/ch1"},
	}
	for _, tc := range cases {
		if got := MaskRTSPURL(tc.in); got != tc.want {
			t.Errorf("MaskRTSPURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
