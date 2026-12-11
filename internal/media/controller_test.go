package media

import (
	"encoding/json"
	"fmt"
	"image/png"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tiny-rtsp/internal/applog"
	"tiny-rtsp/internal/settings"
)

func requireFFmpeg(t *testing.T) Binaries {
	t.Helper()
	bins := DiscoverBinaries(DiscoverOptions{})
	if !bins.Ready() || bins.FFprobe == "" {
		t.Skip("ffmpeg/ffprobe not installed")
	}
	return bins
}

func reserveFreePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestControllerEndToEndPreviewBurnInAndBackground(t *testing.T) {
	bins := requireFFmpeg(t)
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "recordings")

	// Start a live FFmpeg MPEG-TS TCP stream server on an ephemeral port?
	// Easier & deterministic without port races: create a 12-second real H.264+AAC .ts file first
	// OR spawn ffmpeg -f lavfi -i testsrc2=s=320x240:r=15 -f lavfi -i sine=f=440:r=48000 -t 12 ...
	// Actually, let's serve over a local FIFO or tcp listen! Let's check a free port or FIFO:
	// On Linux, a local file fed with FFmpeg or a real HTTP/TCP stream works great. Wait: if FFmpeg
	// reads a file directly with `-i file.ts`, it reads 12s of frames in 0.1s (still valid!), OR
	// with a FIFO + real-time writer it paces at real-time 15fps! Let's use a real-time TCP stream
	// on a randomly chosen free local port so Preview, Background Pause/Resume, and Burn-in Recording
	// all run concurrently over live network bytes!
	// Even simpler: use a file or local TCP? Let's test `tcp://127.0.0.1:<port>?listen=1` in background.
	port := reserveFreePort(t)
	streamURL := fmt.Sprintf("tcp://127.0.0.1:%d", port)
	serverURL := fmt.Sprintf("tcp://127.0.0.1:%d?listen=1", port)

	srvCmd := exec.Command(
		bins.FFmpeg,
		"-hide_banner", "-loglevel", "error",
		"-re",
		"-f", "lavfi", "-i", "testsrc2=size=320x240:rate=15",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000",
		"-t", "20",
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency", "-pix_fmt", "yuv420p", "-g", "15",
		"-c:a", "aac", "-b:a", "64k",
		"-f", "mpegts", serverURL,
	)
	if err := srvCmd.Start(); err != nil {
		t.Fatalf("start stream server: %v", err)
	}
	defer func() {
		if srvCmd.Process != nil {
			_ = srvCmd.Process.Kill()
			_ = srvCmd.Wait()
		}
	}()

	// Give FFmpeg TCP server 250ms to bind socket.
	time.Sleep(250 * time.Millisecond)

	cfg := settings.Default(outDir)
	cfg.LastURL = streamURL
	cfg.SegmentMinutes = 0
	cfg.TimestampEnabled = true
	cfg.TimestampMode = settings.TimestampBurnIn
	cfg.TimestampPosition = settings.PosBottomLeft
	cfg.TimestampFontSize = 24
	cfg.PausePreviewInBackground = true

	frameCh := make(chan struct{}, 16)
	sc := NewStreamController(bins, cfg, applog.NewLogger(nil), func() {
		select {
		case frameCh <- struct{}{}:
		default:
		}
	}, nil)
	defer sc.Shutdown(4 * time.Second)

	if err := sc.Connect(streamURL, settings.TransportTCP); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	// 1. Wait for live decoded YUV frame in FrameMailbox.
	deadline := time.After(6 * time.Second)
	var gotFrame bool
	for !gotFrame {
		select {
		case <-frameCh:
			if img, ok := sc.ConsumeDisplayFrame(); ok {
				if img.Width != 320 || img.Height != 240 {
					t.Fatalf("unexpected frame size %dx%d", img.Width, img.Height)
				}
				gotFrame = true
			}
		case <-deadline:
			t.Fatalf("timed out waiting for preview frame; telemetry=%+v", sc.SnapshotTelemetry())
		}
	}

	// 2. Save PNG snapshot from live display buffer.
	snapPath, err := sc.SaveSnapshot()
	if err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if _, err := os.Stat(snapPath); err != nil {
		t.Fatalf("snapshot missing: %v", err)
	}

	// 3. Start recording with burned-in timestamp OSD.
	if err := sc.StartRecording(); err != nil {
		t.Fatalf("StartRecording: %v", err)
	}
	time.Sleep(1500 * time.Millisecond)

	// 4. Hide window to background -> preview decoder must stop while recorder keeps running!
	sc.SetWindowVisible(false)
	time.Sleep(1200 * time.Millisecond)
	bgTel := sc.SnapshotTelemetry()
	if bgTel.PreviewActive {
		t.Fatalf("expected preview to pause in background")
	}
	if !bgTel.Recording {
		t.Fatalf("expected recording to continue in background")
	}
	t.Logf("Background RSS=%.2f MB Heap=%.2f MB RecBytes=%d", float64(bgTel.RSSBytes)/(1<<20), float64(bgTel.HeapBytes)/(1<<20), bgTel.RecordBytes)

	// 5. Restore window visibility -> preview decoder resumes seamlessly.
	sc.SetWindowVisible(true)
	resumeDeadline := time.After(6 * time.Second)
	resumed := false
	for !resumed {
		select {
		case <-frameCh:
			if _, ok := sc.ConsumeDisplayFrame(); ok {
				resumed = true
			}
		case <-resumeDeadline:
			t.Fatalf("timed out waiting for preview resume")
		}
	}

	sc.StopRecording()
	sc.Disconnect()

	files := ListRecentRecordings(outDir, 0)
	if len(files) == 0 {
		t.Fatalf("expected at least 1 recorded mp4 file")
	}
	recFile := files[0].Path
	if files[0].Size < 4096 {
		t.Fatalf("recorded file suspiciously small: %d bytes", files[0].Size)
	}

	// 6. Verify recorded MP4 with ffprobe.
	probeOut, err := exec.Command(bins.FFprobe,
		"-v", "error", "-show_streams", "-show_format", "-of", "json", recFile,
	).CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe failed on %s: %v\n%s", recFile, err, string(probeOut))
	}
	var parsed struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			CodecName string `json:"codec_name"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(probeOut, &parsed); err != nil {
		t.Fatalf("parse ffprobe json: %v", err)
	}
	foundVideo := false
	for _, st := range parsed.Streams {
		if st.CodecType == "video" && st.CodecName == "h264" && st.Width == 320 && st.Height == 240 {
			foundVideo = true
		}
	}
	if !foundVideo {
		t.Fatalf("expected H.264 320x240 stream in %s, got %s", recFile, string(probeOut))
	}

	// 7. Extract a frame from recorded MP4 and verify the bottom-left OSD dark box was burned in.
	framePNG := filepath.Join(tmp, "check_osd.png")
	if out, err := exec.Command(bins.FFmpeg,
		"-hide_banner", "-loglevel", "error",
		"-ss", "0.5", "-i", recFile, "-frames:v", "1", framePNG,
	).CombinedOutput(); err != nil {
		t.Fatalf("extract frame failed: %v\n%s", err, string(out))
	}
	f, err := os.Open(framePNG)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	decodedImg, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode extracted frame: %v", err)
	}
	// Check OSD region near (28, 200) has high-contrast dark box pixels and white glyph pixels.
	hasDarkBox := false
	hasBrightGlyph := false
	for y := 180; y < 230; y++ {
		for x := 16; x < 240; x++ {
			r, g, b, _ := decodedImg.At(x, y).RGBA()
			lum := (r>>8)*30/100 + (g>>8)*59/100 + (b>>8)*11/100
			if lum < 60 {
				hasDarkBox = true
			}
			if lum > 200 {
				hasBrightGlyph = true
			}
		}
	}
	if !hasDarkBox || !hasBrightGlyph {
		t.Fatalf("expected burned-in timestamp box+text in bottom-left region (hasDarkBox=%v hasBrightGlyph=%v)", hasDarkBox, hasBrightGlyph)
	}
}

func TestControllerCopySRTMode(t *testing.T) {
	bins := requireFFmpeg(t)
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "rec_srt")

	port := reserveFreePort(t)
	streamURL := fmt.Sprintf("tcp://127.0.0.1:%d", port)
	serverURL := fmt.Sprintf("tcp://127.0.0.1:%d?listen=1", port)

	srvCmd := exec.Command(
		bins.FFmpeg,
		"-hide_banner", "-loglevel", "error",
		"-re",
		"-f", "lavfi", "-i", "testsrc2=size=320x240:rate=15",
		"-t", "10",
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency", "-pix_fmt", "yuv420p", "-g", "15",
		"-f", "mpegts", serverURL,
	)
	if err := srvCmd.Start(); err != nil {
		t.Fatalf("start stream server: %v", err)
	}
	defer func() {
		if srvCmd.Process != nil {
			_ = srvCmd.Process.Kill()
			_ = srvCmd.Wait()
		}
	}()
	time.Sleep(250 * time.Millisecond)

	cfg := settings.Default(outDir)
	cfg.LastURL = streamURL
	cfg.SegmentMinutes = 0
	cfg.TimestampEnabled = true
	cfg.TimestampMode = settings.TimestampCopySRT
	cfg.RecordAudio = false

	sc := NewStreamController(bins, cfg, applog.NewLogger(nil), nil, nil)
	defer sc.Shutdown(4 * time.Second)

	if err := sc.StartRecording(); err != nil {
		t.Fatalf("StartRecording: %v", err)
	}
	time.Sleep(2200 * time.Millisecond)
	sc.StopRecording()
	sc.Disconnect()

	files := ListRecentRecordings(outDir, 0)
	if len(files) != 1 {
		t.Fatalf("expected 1 recording file, got %d", len(files))
	}
	srtPath := strings.TrimSuffix(files[0].Path, ".mp4") + ".srt"
	srtBytes, err := os.ReadFile(srtPath)
	if err != nil {
		t.Fatalf("missing companion .srt file: %v", err)
	}
	if !strings.Contains(string(srtBytes), "-->") {
		t.Fatalf("invalid .srt content: %q", string(srtBytes))
	}
}

func TestControllerSegmentedMP4(t *testing.T) {
	bins := requireFFmpeg(t)
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "rec_seg")

	port := reserveFreePort(t)
	streamURL := fmt.Sprintf("tcp://127.0.0.1:%d", port)
	serverURL := fmt.Sprintf("tcp://127.0.0.1:%d?listen=1", port)

	srvCmd := exec.Command(
		bins.FFmpeg,
		"-hide_banner", "-loglevel", "error",
		"-re",
		"-f", "lavfi", "-i", "testsrc2=size=320x240:rate=15",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000",
		"-t", "10",
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency", "-pix_fmt", "yuv420p", "-g", "15",
		"-c:a", "aac", "-b:a", "64k",
		"-f", "mpegts", serverURL,
	)
	if err := srvCmd.Start(); err != nil {
		t.Fatalf("start stream server: %v", err)
	}
	defer func() {
		if srvCmd.Process != nil {
			_ = srvCmd.Process.Kill()
			_ = srvCmd.Wait()
		}
	}()
	time.Sleep(250 * time.Millisecond)

	cfg := settings.Default(outDir)
	cfg.LastURL = streamURL
	cfg.SegmentMinutes = 15 // segmented MP4 muxer path
	cfg.TimestampEnabled = true
	cfg.TimestampMode = settings.TimestampBurnIn
	cfg.RecordAudio = true

	sc := NewStreamController(bins, cfg, applog.NewLogger(nil), nil, nil)
	defer sc.Shutdown(4 * time.Second)

	if err := sc.StartRecording(); err != nil {
		t.Fatalf("StartRecording: %v", err)
	}
	time.Sleep(2000 * time.Millisecond)
	sc.StopRecording()
	sc.Disconnect()

	files := ListRecentRecordings(outDir, 0)
	if len(files) == 0 || files[0].Size < 2048 {
		t.Fatalf("expected non-empty segmented MP4 file, got %+v", files)
	}
}

