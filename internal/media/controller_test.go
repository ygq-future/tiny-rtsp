package media

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

func startLocalTestStream(t *testing.T, ffmpegPath string, durationSec int, withAudio bool) string {
	t.Helper()
	port := reserveFreePort(t)
	streamURL := fmt.Sprintf("tcp://127.0.0.1:%d", port)
	serverURL := fmt.Sprintf("tcp://127.0.0.1:%d?listen=1", port)

	args := []string{
		"-hide_banner", "-loglevel", "error",
		"-re",
		"-f", "lavfi", "-i", "testsrc2=size=320x240:rate=15",
	}
	if withAudio {
		args = append(args, "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000")
	}
	args = append(args,
		"-t", fmt.Sprintf("%d", durationSec),
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency", "-pix_fmt", "yuv420p", "-g", "15",
	)
	if withAudio {
		args = append(args, "-c:a", "aac", "-b:a", "64k")
	}
	args = append(args, "-f", "mpegts", serverURL)

	srvCmd := exec.Command(ffmpegPath, args...)
	if err := srvCmd.Start(); err != nil {
		t.Fatalf("start stream server: %v", err)
	}
	t.Cleanup(func() {
		if srvCmd.Process != nil {
			_ = srvCmd.Process.Kill()
			_ = srvCmd.Wait()
		}
	})
	time.Sleep(250 * time.Millisecond)
	return streamURL
}

func topLevelMP4Boxes(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()

	var boxes []string
	var hdr [8]byte
	for {
		if _, err := io.ReadFull(f, hdr[:]); err != nil {
			break
		}
		sz := int64(binary.BigEndian.Uint32(hdr[0:4]))
		tag := string(hdr[4:8])
		boxes = append(boxes, tag)
		if sz == 1 {
			var ext [8]byte
			if _, err := io.ReadFull(f, ext[:]); err != nil {
				break
			}
			sz = int64(binary.BigEndian.Uint64(ext[:])) - 16
		} else {
			sz -= 8
		}
		if sz < 0 {
			break
		}
		if _, err := f.Seek(sz, io.SeekCurrent); err != nil {
			break
		}
	}
	return boxes
}

func TestControllerEndToEndPreviewBurnInGraceAndFaststart(t *testing.T) {
	bins := requireFFmpeg(t)
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "recordings")
	streamURL := startLocalTestStream(t, bins.FFmpeg, 22, true)

	cfg := settings.Default(outDir)
	cfg.LastURL = streamURL
	cfg.SegmentMinutes = 0
	cfg.TimestampEnabled = true
	cfg.TimestampMode = settings.TimestampBurnIn
	cfg.TimestampPosition = settings.PosBottomLeft
	cfg.TimestampFontSize = 24
	cfg.PausePreviewInBackground = true
	cfg.Streams = []settings.StreamPreset{
		{ID: "cam1", Name: "前门测试", URL: streamURL, Transport: settings.TransportTCP},
	}

	frameCh := make(chan struct{}, 16)
	sc := NewStreamController(bins, cfg, applog.NewLogger(nil), func() {
		select {
		case frameCh <- struct{}{}:
		default:
		}
	}, nil)
	sc.SetBackgroundGrace(450 * time.Millisecond)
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

	// 2. Save PNG snapshot into <outDir>/<stream>/<date>/snapshot_*.png.
	snapPath, err := sc.SaveSnapshot()
	if err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if _, err := os.Stat(snapPath); err != nil {
		t.Fatalf("snapshot missing: %v", err)
	}
	if !strings.Contains(snapPath, SanitizeStreamName("前门测试")) {
		t.Fatalf("expected snapshot inside stream subfolder, got %s", snapPath)
	}

	// 3. Start recording with burned-in timestamp OSD and verify live RecordBytes > 0 during capture.
	if err := sc.StartRecording(); err != nil {
		t.Fatalf("StartRecording: %v", err)
	}
	var liveBytes int64
	bytesDeadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(bytesDeadline) {
		tel := sc.SnapshotTelemetry()
		if tel.RecordBytes > 0 {
			liveBytes = tel.RecordBytes
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if liveBytes <= 0 {
		t.Fatalf("expected live RecordBytes > 0 while recording is active")
	}

	// 4. Grace-period hide (< 450ms) must NOT tear down preview!
	sc.SetWindowVisible(false)
	time.Sleep(150 * time.Millisecond)
	graceTel := sc.SnapshotTelemetry()
	if !graceTel.PreviewActive || graceTel.BackgroundShed {
		t.Fatalf("expected preview to remain warm within grace period, got %+v", graceTel)
	}
	sc.SetWindowVisible(true)
	time.Sleep(100 * time.Millisecond)
	if !sc.SnapshotTelemetry().PreviewActive {
		t.Fatalf("expected preview active after quick restore")
	}

	// 5. Full background hide (> 450ms) sheds preview while recording continues uninterrupted!
	sc.SetWindowVisible(false)
	shedDeadline := time.Now().Add(2 * time.Second)
	var bgTel Telemetry
	for time.Now().Before(shedDeadline) {
		bgTel = sc.SnapshotTelemetry()
		if bgTel.BackgroundShed && !bgTel.PreviewActive {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !bgTel.BackgroundShed || bgTel.PreviewActive {
		t.Fatalf("expected preview to shed after grace period, got %+v", bgTel)
	}
	if !bgTel.Recording {
		t.Fatalf("expected recording to continue uninterrupted in background")
	}

	// 6. Restore window visibility -> preview decoder resumes seamlessly.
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
	// Verify <outDir>/<stream>/<YYYY-MM-DD>/*.mp4 folder hierarchy.
	wantSubdir := DateRecordDir(outDir, "前门测试", time.Now())
	if filepath.Dir(recFile) != wantSubdir {
		t.Fatalf("recorded file %s not in expected <stream>/<date> folder %s", recFile, wantSubdir)
	}
	if matches, _ := filepath.Glob(filepath.Join(wantSubdir, "*"+stagingMKVSuffix)); len(matches) != 0 {
		t.Fatalf("expected staging .recording.mkv to be cleaned up, found %v", matches)
	}

	// Verify +faststart layout: moov appears BEFORE mdat!
	boxes := topLevelMP4Boxes(t, recFile)
	moovIdx := slices.Index(boxes, "moov")
	mdatIdx := slices.Index(boxes, "mdat")
	if moovIdx < 0 || mdatIdx < 0 || moovIdx > mdatIdx {
		t.Fatalf("expected faststart MP4 with moov before mdat, got boxes=%v", boxes)
	}

	// 7. Verify recorded MP4 with ffprobe.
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

	// 8. Extract a frame from recorded MP4 and verify the bottom-left OSD dark box was burned in.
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

func TestControllerDuplicateClickNoReconnect(t *testing.T) {
	bins := requireFFmpeg(t)
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "rec_dup")
	streamURL := startLocalTestStream(t, bins.FFmpeg, 10, false)

	cfg := settings.Default(outDir)
	cfg.Streams = []settings.StreamPreset{
		{ID: "cam1", Name: "Cam1", URL: streamURL, Transport: settings.TransportTCP},
	}

	frameCh := make(chan struct{}, 8)
	sc := NewStreamController(bins, cfg, applog.NewLogger(nil), func() {
		select {
		case frameCh <- struct{}{}:
		default:
		}
	}, nil)
	defer sc.Shutdown(4 * time.Second)

	paneID, err := sc.OpenSingleOrFocusPane("cam1", "Cam1", streamURL, settings.TransportTCP)
	if err != nil {
		t.Fatalf("first OpenSingleOrFocusPane: %v", err)
	}

	select {
	case <-frameCh:
		sc.ConsumeDisplayFrame()
	case <-time.After(6 * time.Second):
		t.Fatalf("timed out waiting for initial frame")
	}

	sc.mu.RLock()
	origIngest := sc.panes[0].ingest
	origHub := sc.panes[0].hub
	sc.mu.RUnlock()
	beforeBytes := origHub.TotalBytes()

	// Re-click the exact same stream multiple times -> must stay live with zero ingest restart!
	paneID2, err := sc.OpenSingleOrFocusPane("cam1", "Cam1", streamURL, settings.TransportTCP)
	if err != nil {
		t.Fatalf("duplicate OpenSingleOrFocusPane: %v", err)
	}
	if paneID2 != paneID {
		t.Fatalf("expected same paneID %s, got %s", paneID, paneID2)
	}
	if err := sc.Connect(streamURL, settings.TransportTCP); err != nil {
		t.Fatalf("duplicate Connect: %v", err)
	}

	time.Sleep(350 * time.Millisecond)
	tel := sc.SnapshotTelemetry()
	if len(tel.Panes) != 1 || tel.ReconnectCount != 0 || tel.State != StateLive {
		t.Fatalf("expected uninterrupted single live pane without reconnect, got %+v", tel)
	}
	if origHub.TotalBytes() <= beforeBytes {
		t.Fatalf("expected hub bytes to keep increasing without reset: before=%d after=%d", beforeBytes, origHub.TotalBytes())
	}
	_ = origIngest
}

func TestControllerMultiPaneRecordingAndRename(t *testing.T) {
	bins := requireFFmpeg(t)
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "rec_multi")
	urlA := startLocalTestStream(t, bins.FFmpeg, 15, false)
	urlB := startLocalTestStream(t, bins.FFmpeg, 15, false)

	cfg := settings.Default(outDir)
	cfg.SegmentMinutes = 0
	cfg.TimestampEnabled = false
	cfg.RecordAudio = false
	cfg.Streams = []settings.StreamPreset{
		{ID: "a", Name: "Cam_A", URL: urlA, Transport: settings.TransportTCP},
		{ID: "b", Name: "Cam_B", URL: urlB, Transport: settings.TransportTCP},
	}

	sc := NewStreamController(bins, cfg, applog.NewLogger(nil), nil, nil)
	defer sc.Shutdown(4 * time.Second)

	paneA, addedA, err := sc.AddOrFocusPane("a", "Cam_A", urlA, settings.TransportTCP)
	if err != nil || !addedA {
		t.Fatalf("AddOrFocusPane A failed: added=%v err=%v", addedA, err)
	}
	paneB, addedB, err := sc.AddOrFocusPane("b", "Cam_B", urlB, settings.TransportTCP)
	if err != nil || !addedB {
		t.Fatalf("AddOrFocusPane B failed: added=%v err=%v", addedB, err)
	}

	// Record only paneA first.
	if err := sc.StartRecordingPane(paneA); err != nil {
		t.Fatalf("StartRecordingPane A: %v", err)
	}
	time.Sleep(1000 * time.Millisecond)
	tel1 := sc.SnapshotTelemetry()
	if tel1.RecordingCount != 1 {
		t.Fatalf("expected RecordingCount=1, got %d", tel1.RecordingCount)
	}

	// Start recording paneB concurrently -> both recording!
	if err := sc.StartRecordingPane(paneB); err != nil {
		t.Fatalf("StartRecordingPane B: %v", err)
	}
	time.Sleep(1200 * time.Millisecond)
	tel2 := sc.SnapshotTelemetry()
	if tel2.RecordingCount != 2 {
		t.Fatalf("expected RecordingCount=2, got %d", tel2.RecordingCount)
	}

	// Rename Cam_A -> Cam_A_Renamed while actively recording!
	if err := sc.UpdateStreamMetadata("a", "Cam_A", "Cam_A_Renamed", urlA, urlA, settings.TransportTCP); err != nil {
		t.Fatalf("UpdateStreamMetadata: %v", err)
	}
	time.Sleep(1200 * time.Millisecond)

	sc.StopRecordingAll()
	sc.ClosePane(paneA)
	sc.ClosePane(paneB)

	renamedFiles := ListRecentRecordings(StreamRecordDir(outDir, "Cam_A_Renamed"), 0)
	camBFiles := ListRecentRecordings(StreamRecordDir(outDir, "Cam_B"), 0)
	if len(renamedFiles) == 0 {
		t.Fatalf("expected recordings inside renamed directory Cam_A_Renamed")
	}
	if len(camBFiles) == 0 {
		t.Fatalf("expected recordings inside Cam_B directory")
	}
	if _, err := os.Stat(StreamRecordDir(outDir, "Cam_A")); !os.IsNotExist(err) {
		t.Fatalf("expected old Cam_A directory to be renamed away")
	}
}

func TestControllerCopySRTMode(t *testing.T) {
	bins := requireFFmpeg(t)
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "rec_srt")
	streamURL := startLocalTestStream(t, bins.FFmpeg, 10, false)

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
	srtPath := srtPathForVideo(files[0].Path)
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
	streamURL := startLocalTestStream(t, bins.FFmpeg, 10, true)

	cfg := settings.Default(outDir)
	cfg.LastURL = streamURL
	cfg.SegmentMinutes = 15
	cfg.TimestampEnabled = true
	cfg.TimestampMode = settings.TimestampBurnIn
	cfg.RecordAudio = true

	sc := NewStreamController(bins, cfg, applog.NewLogger(nil), nil, nil)
	defer sc.Shutdown(4 * time.Second)

	if err := sc.StartRecording(); err != nil {
		t.Fatalf("StartRecording: %v", err)
	}
	time.Sleep(2200 * time.Millisecond)
	sc.StopRecording()
	sc.Disconnect()

	files := ListRecentRecordings(outDir, 0)
	if len(files) == 0 || files[0].Size < 2048 || filepath.Ext(files[0].Path) != ".mp4" {
		t.Fatalf("expected non-empty finalized segmented MP4 file, got %+v", files)
	}
	boxes := topLevelMP4Boxes(t, files[0].Path)
	moovIdx := slices.Index(boxes, "moov")
	mdatIdx := slices.Index(boxes, "mdat")
	if moovIdx < 0 || mdatIdx < 0 || moovIdx > mdatIdx {
		t.Fatalf("expected faststart segmented MP4 with moov before mdat, got boxes=%v", boxes)
	}
}

func TestControllerCloseViewKeepsRecordingUntilManualStop(t *testing.T) {
	bins := requireFFmpeg(t)
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "rec_detached")
	streamURL := startLocalTestStream(t, bins.FFmpeg, 30, false)

	cfg := settings.Default(outDir)
	cfg.SegmentMinutes = 0
	cfg.TimestampEnabled = false
	cfg.RecordAudio = false

	sc := NewStreamController(bins, cfg, applog.NewLogger(nil), nil, nil)
	defer sc.Shutdown(4 * time.Second)

	paneID, err := sc.OpenSingleOrFocusPane("cam1", "Cam1", streamURL, settings.TransportTCP)
	if err != nil {
		t.Fatalf("OpenSingleOrFocusPane: %v", err)
	}
	if err := sc.StartRecordingPane(paneID); err != nil {
		t.Fatalf("StartRecordingPane: %v", err)
	}
	time.Sleep(1500 * time.Millisecond)
	telBefore := sc.SnapshotTelemetry()
	if telBefore.RecordingCount != 1 || !telBefore.Recording {
		t.Fatalf("expected one active recording, got count=%d recording=%v", telBefore.RecordingCount, telBefore.Recording)
	}
	if !sc.IsRecording() {
		t.Fatalf("expected IsRecording true before closing the view")
	}

	// Closing the view keeps the recorder running headless.
	sc.ClosePane(paneID)
	time.Sleep(300 * time.Millisecond)
	telAfter := sc.SnapshotTelemetry()
	if len(telAfter.Panes) != 0 {
		t.Fatalf("expected closed pane removed from view, got %d panes", len(telAfter.Panes))
	}
	if !telAfter.Recording || telAfter.RecordingCount != 1 {
		t.Fatalf("recording stopped with the view: count=%d recording=%v", telAfter.RecordingCount, telAfter.Recording)
	}
	if !sc.IsRecording() {
		t.Fatalf("expected IsRecording true after closing the view")
	}
	waitDeadline := time.Now().Add(3 * time.Second)
	for telAfter.RecordFile == "" && time.Now().Before(waitDeadline) {
		time.Sleep(100 * time.Millisecond)
		telAfter = sc.SnapshotTelemetry()
	}
	if telAfter.RecordFile == "" {
		t.Fatalf("expected headless recording file path")
	}
	if !telAfter.Recording || telAfter.RecordingCount != 1 {
		t.Fatalf("headless recording ended while waiting for its file: count=%d recording=%v", telAfter.RecordingCount, telAfter.Recording)
	}

	// The headless recorder keeps accumulating wall-clock time after the pane is gone.
	time.Sleep(1200 * time.Millisecond)
	telLater := sc.SnapshotTelemetry()
	if !telLater.Recording || telLater.RecordingCount != 1 {
		t.Fatalf("headless recording stopped before any manual stop: count=%d recording=%v", telLater.RecordingCount, telLater.Recording)
	}
	if telLater.RecordDuration <= telAfter.RecordDuration {
		t.Fatalf("headless recording duration stalled: after=%v later=%v", telAfter.RecordDuration, telLater.RecordDuration)
	}

	// Reconnecting the same stream reattaches that session instead of opening a second pull.
	if err := sc.Connect(streamURL, settings.TransportTCP); err != nil {
		t.Fatalf("reconnect detached stream: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	telReattach := sc.SnapshotTelemetry()
	if len(telReattach.Panes) != 1 || telReattach.Panes[0].PaneID != paneID {
		t.Fatalf("expected reattached pane %q, got %+v", paneID, telReattach.Panes)
	}
	if !telReattach.Panes[0].Recording {
		t.Fatalf("expected reattached pane to keep recording")
	}

	// Only the explicit stop ends the recording.
	sc.StopRecordingAll()
	telStopped := sc.SnapshotTelemetry()
	if telStopped.Recording || telStopped.RecordingCount != 0 {
		t.Fatalf("expected recording stopped manually, got count=%d recording=%v", telStopped.RecordingCount, telStopped.Recording)
	}
	if sc.IsRecording() {
		t.Fatalf("expected IsRecording false after manual stop")
	}

	if files := ListRecentRecordings(StreamRecordDir(outDir, "Cam1"), 0); len(files) == 0 {
		t.Fatalf("expected finalized recording in Cam1 directory")
	}
}
