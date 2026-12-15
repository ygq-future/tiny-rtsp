package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var (
	ErrStreamURLEmpty      = errors.New("stream URL is empty")
	ErrStreamDuplicateName = errors.New("stream name already exists")
	ErrStreamDuplicateURL  = errors.New("stream URL already exists")
)

type ThemeMode string

const (
	ThemeDark   ThemeMode = "dark"
	ThemeLight  ThemeMode = "light"
	ThemeSystem ThemeMode = "system"
)

type Language string

const (
	LangZH Language = "zh"
	LangEN Language = "en"
)

type Transport string

const (
	TransportTCP Transport = "tcp"
	TransportUDP Transport = "udp"
)

type TimestampMode string

const (
	TimestampBurnIn  TimestampMode = "burnin"
	TimestampCopySRT TimestampMode = "copy_srt"
)

// TimestampFontSizes lists the supported burn-in OSD font sizes, ascending.
var TimestampFontSizes = []int{14, 18, 24, 32}

type TimestampPosition string

const (
	PosTopLeft     TimestampPosition = "top-left"
	PosTopRight    TimestampPosition = "top-right"
	PosBottomLeft  TimestampPosition = "bottom-left"
	PosBottomRight TimestampPosition = "bottom-right"
)

type Container string

const (
	ContainerMP4 Container = "mp4"
	ContainerMKV Container = "mkv"
)

type EncoderMode string

const (
	EncoderAuto    EncoderMode = "auto"
	EncoderLibx264 EncoderMode = "libx264"
)

type StreamPreset struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Transport Transport `json:"transport"`
}

type Settings struct {
	Theme                    ThemeMode         `json:"theme"`
	Language                 Language          `json:"language"`
	LastURL                  string            `json:"last_url"`
	Transport                Transport         `json:"transport"`
	Streams                  []StreamPreset    `json:"streams"`
	OutputDir                string            `json:"output_dir"`
	Container                Container         `json:"container"`
	SegmentMinutes           int               `json:"segment_minutes"`
	TimestampEnabled         bool              `json:"timestamp_enabled"`
	TimestampMode            TimestampMode     `json:"timestamp_mode"`
	TimestampPosition        TimestampPosition `json:"timestamp_position"`
	TimestampFontSize        int               `json:"timestamp_font_size"`
	Encoder                  EncoderMode       `json:"encoder"`
	PreviewMaxHeight         int               `json:"preview_max_height"`
	RecordAudio              bool              `json:"record_audio"`
	CloseToTray              bool              `json:"close_to_tray"`
	PausePreviewInBackground bool              `json:"pause_preview_in_background"`
	MaxRetentionFiles        int               `json:"max_retention_files"`
	SidebarOpen              bool              `json:"sidebar_open"`
	AutoCheckUpdates         bool              `json:"auto_check_updates"`
}

const (
	DefaultTimestampFormat = "%Y-%m-%d %H:%M:%S"
	DefaultTimestampLayout = "2006-01-02 15:04:05"
)

// NormalizeStreamURL canonicalizes whitespace and scheme/host casing for duplicate checks.
func NormalizeStreamURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return trimmed
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	return u.String()
}

// ValidateStreamPreset checks required fields and rejects duplicate names or URLs.
func ValidateStreamPreset(streams []StreamPreset, editID, name, rawURL string) error {
	trimmedURL := strings.TrimSpace(rawURL)
	if trimmedURL == "" {
		return ErrStreamURLEmpty
	}
	effectiveName := strings.TrimSpace(name)
	if effectiveName == "" {
		effectiveName = SuggestStreamName(trimmedURL)
	}
	normURL := NormalizeStreamURL(trimmedURL)
	for _, p := range streams {
		if editID != "" && p.ID == editID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(p.Name), effectiveName) {
			return ErrStreamDuplicateName
		}
		if NormalizeStreamURL(p.URL) == normURL {
			return ErrStreamDuplicateURL
		}
	}
	return nil
}

// Default returns sane defaults tuned for ultra-low-memory 24/7 operation.
func Default(defaultOutputDir string) Settings {
	return Settings{
		Theme:                    ThemeDark,
		Language:                 LangZH,
		LastURL:                  "",
		Transport:                TransportTCP,
		Streams:                  nil,
		OutputDir:                defaultOutputDir,
		Container:                ContainerMP4,
		SegmentMinutes:           30,
		TimestampEnabled:         true,
		TimestampMode:            TimestampBurnIn,
		TimestampPosition:        PosBottomLeft,
		TimestampFontSize:        24,
		Encoder:                  EncoderAuto,
		PreviewMaxHeight:         1080,
		RecordAudio:              true,
		CloseToTray:              true,
		PausePreviewInBackground: true,
		MaxRetentionFiles:        0,
		SidebarOpen:              true,
		AutoCheckUpdates:         true,
	}
}

// Normalize clamps invalid or legacy values back to safe defaults.
func (s *Settings) Normalize(defaultOutputDir string) {
	switch s.Theme {
	case ThemeDark, ThemeLight, ThemeSystem:
	default:
		s.Theme = ThemeDark
	}
	switch s.Language {
	case LangZH, LangEN:
	default:
		s.Language = LangZH
	}
	switch s.Transport {
	case TransportTCP, TransportUDP:
	default:
		s.Transport = TransportTCP
	}
	if strings.TrimSpace(s.OutputDir) == "" {
		s.OutputDir = defaultOutputDir
	}
	switch s.Container {
	case ContainerMP4, ContainerMKV:
	default:
		s.Container = ContainerMP4
	}
	switch s.SegmentMinutes {
	case 0, 15, 30, 60:
	default:
		if s.SegmentMinutes < 0 {
			s.SegmentMinutes = 0
		} else {
			s.SegmentMinutes = 30
		}
	}
	switch s.TimestampMode {
	case TimestampBurnIn, TimestampCopySRT:
	default:
		s.TimestampMode = TimestampBurnIn
	}
	switch s.TimestampPosition {
	case PosTopLeft, PosTopRight, PosBottomLeft, PosBottomRight:
	default:
		s.TimestampPosition = PosBottomLeft
	}
	if !slices.Contains(TimestampFontSizes, s.TimestampFontSize) {
		s.TimestampFontSize = 24
	}
	switch s.Encoder {
	case EncoderAuto, EncoderLibx264:
	default:
		s.Encoder = EncoderAuto
	}
	switch s.PreviewMaxHeight {
	case 0, 480, 720, 1080:
	default:
		s.PreviewMaxHeight = 1080
	}
	if s.MaxRetentionFiles < 0 {
		s.MaxRetentionFiles = 0
	}
	for i := range s.Streams {
		if s.Streams[i].Transport != TransportTCP && s.Streams[i].Transport != TransportUDP {
			s.Streams[i].Transport = TransportTCP
		}
		if strings.TrimSpace(s.Streams[i].Name) == "" {
			s.Streams[i].Name = SuggestStreamName(s.Streams[i].URL)
		}
	}
}

// Clone returns a deep copy of Settings safe to mutate outside locks.
func (s Settings) Clone() Settings {
	out := s
	if len(s.Streams) > 0 {
		out.Streams = make([]StreamPreset, len(s.Streams))
		copy(out.Streams, s.Streams)
	}
	return out
}

// Load reads settings from path, falling back to Default on missing files.
func Load(path string, defaultOutputDir string) (Settings, error) {
	def := Default(defaultOutputDir)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return def, nil
		}
		return def, fmt.Errorf("settings: read %s: %w", path, err)
	}
	loaded := def
	if err := json.Unmarshal(data, &loaded); err != nil {
		return def, fmt.Errorf("settings: decode %s: %w", path, err)
	}
	loaded.Normalize(defaultOutputDir)
	return loaded, nil
}

// Save atomically writes settings to path via temp file + rename.
func Save(path string, s Settings, defaultOutputDir string) error {
	s.Normalize(defaultOutputDir)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("settings: mkdir %s: %w", dir, err)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("settings: encode: %w", err)
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return fmt.Errorf("settings: temp: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("settings: write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("settings: close: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("settings: rename: %w", err)
	}
	cleanup = false
	return nil
}

// MaskRTSPURL hides credentials inside rtsp://user:pass@host/... for safe logging and display.
func MaskRTSPURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.User == nil {
		return trimmed
	}
	user := u.User.Username()
	if _, hasPass := u.User.Password(); hasPass {
		u.User = url.UserPassword(user, "****")
	} else if user != "" {
		u.User = url.User(user)
	}
	// url.URL.String escapes '*', replace back to literal **** for clean visual display.
	return strings.Replace(u.String(), "%2A%2A%2A%2A", "****", 1)
}

// SuggestStreamName derives a short readable preset name from an RTSP URL.
func SuggestStreamName(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "RTSP Stream"
	}
	host := u.Hostname()
	p := strings.Trim(u.Path, "/")
	if p == "" {
		return host
	}
	if len(p) > 18 {
		p = p[:18]
	}
	return host + "/" + p
}
