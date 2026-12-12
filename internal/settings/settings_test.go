package settings

import (
	"errors"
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
	if got.Theme != ThemeDark || got.Language != LangZH || got.SegmentMinutes != 30 || got.PreviewMaxHeight != 1080 {
		t.Fatalf("unexpected default settings: %+v", got)
	}

	got.Theme = ThemeMode("invalid")
	got.SegmentMinutes = 999
	got.TimestampFontSize = 11
	got.PreviewMaxHeight = 2160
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
	if loaded.PreviewMaxHeight != 1080 {
		t.Fatalf("expected normalized PreviewMaxHeight 1080, got %d", loaded.PreviewMaxHeight)
	}
	loaded.PreviewMaxHeight = 0
	loaded.Normalize(outDir)
	if loaded.PreviewMaxHeight != 0 {
		t.Fatalf("expected Native 0 preserved, got %d", loaded.PreviewMaxHeight)
	}
	if loaded.MaxRetentionFiles != 0 {
		t.Fatalf("expected clamped retention 0, got %d", loaded.MaxRetentionFiles)
	}
	if len(loaded.Streams) != 1 || loaded.Streams[0].Name == "" || loaded.Streams[0].Transport != TransportTCP {
		t.Fatalf("expected normalized stream preset, got %+v", loaded.Streams)
	}
}

func TestNormalizeKeepsTimestampFontLevels(t *testing.T) {
	dir := t.TempDir()
	for _, size := range TimestampFontSizes {
		cfg := Default(dir)
		cfg.TimestampFontSize = size
		cfg.Normalize(dir)
		if cfg.TimestampFontSize != size {
			t.Fatalf("font size %d normalized to %d", cfg.TimestampFontSize, size)
		}
	}
}

func TestValidateStreamPreset(t *testing.T) {
	streams := []StreamPreset{
		{ID: "s1", Name: "Front Gate", URL: "rtsp://192.168.1.10:554/live"},
		{ID: "s2", Name: "Loading Bay", URL: "rtsp://192.168.1.11:554/sub"},
	}

	if err := ValidateStreamPreset(streams, "", "Cam", "   "); !errors.Is(err, ErrStreamURLEmpty) {
		t.Fatalf("expected ErrStreamURLEmpty, got %v", err)
	}
	if err := ValidateStreamPreset(streams, "", "front gate", "rtsp://192.168.1.99/new"); !errors.Is(err, ErrStreamDuplicateName) {
		t.Fatalf("expected case-insensitive ErrStreamDuplicateName, got %v", err)
	}
	if err := ValidateStreamPreset(streams, "", "Unique", "RTSP://192.168.1.10:554/live"); !errors.Is(err, ErrStreamDuplicateURL) {
		t.Fatalf("expected normalized ErrStreamDuplicateURL, got %v", err)
	}
	// Editing a preset allows preserving its own name/URL, while conflicting with another fails.
	if err := ValidateStreamPreset(streams, "s1", "Front Gate", "rtsp://192.168.1.10:554/live"); err != nil {
		t.Fatalf("expected self edit valid, got %v", err)
	}
	if err := ValidateStreamPreset(streams, "s1", "Loading Bay", "rtsp://192.168.1.10:554/live"); !errors.Is(err, ErrStreamDuplicateName) {
		t.Fatalf("expected edit duplicate name conflict with s2, got %v", err)
	}
	if err := ValidateStreamPreset(streams, "s1", "Front Gate Renamed", "rtsp://192.168.1.11:554/sub"); !errors.Is(err, ErrStreamDuplicateURL) {
		t.Fatalf("expected edit duplicate URL conflict with s2, got %v", err)
	}
	if err := ValidateStreamPreset(streams, "", "Yard", "rtsp://192.168.1.12:554/live"); err != nil {
		t.Fatalf("expected unique preset valid, got %v", err)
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
