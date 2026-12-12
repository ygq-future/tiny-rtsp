package media

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"tiny-rtsp/internal/applog"
	"tiny-rtsp/internal/settings"
)

type RecordingFile struct {
	Name    string
	Path    string
	Size    int64
	ModTime time.Time
}

type RecordConfig struct {
	FFmpegPath        string
	Caps              Capabilities
	OutputDir         string
	StreamName        string
	Container         settings.Container
	SegmentMinutes    int
	TimestampEnabled  bool
	TimestampMode     settings.TimestampMode
	TimestampPosition settings.TimestampPosition
	TimestampFormat   string
	TimestampFontSize int
	Encoder           settings.EncoderMode
	RecordAudio       bool
	MaxRetentionFiles int
	FontFile          string
}

type RecorderRunner struct {
	hub    *TSHub
	logger *applog.Logger

	mu         sync.Mutex
	cancel     context.CancelFunc
	done       chan struct{}
	active     bool
	startedAt  time.Time
	cfg        RecordConfig
	singlePath string
	lastError  string
}

func NewRecorderRunner(hub *TSHub, logger *applog.Logger) *RecorderRunner {
	return &RecorderRunner{
		hub:    hub,
		logger: logger,
	}
}

func SanitizeStreamName(name string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(name) {
		switch {
		case r <= 127 && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
		case r == '-' || r == '_':
			b.WriteRune(r)
		case unicode.IsSpace(r) || r == '/' || r == ':' || r == '.':
			b.WriteByte('_')
		}
		if b.Len() >= 32 {
			break
		}
	}
	res := strings.Trim(b.String(), "_-")
	if res == "" {
		return "stream"
	}
	return res
}

func recordingExt(c settings.Container) string {
	if c == settings.ContainerMKV {
		return "mkv"
	}
	return "mp4"
}

// buildRecordArgs builds FFmpeg arguments for single or segmented crash-safe recording,
// returning both the FFmpeg argument list and the target single file path (empty when segmented).
func buildRecordArgs(cfg RecordConfig, now time.Time) (args []string, singleTarget string, isSegmented bool) {
	safeName := SanitizeStreamName(cfg.StreamName)
	ext := recordingExt(cfg.Container)

	args = []string{
		"-hide_banner",
		"-loglevel", "error",
		"-nostdin",
		"-fflags", "+genpts+discardcorrupt",
		"-probesize", "500000",
		"-analyzeduration", "500000",
		"-f", "mpegts",
		"-i", "pipe:0",
		"-map", "0:v:0",
	}

	if cfg.RecordAudio {
		args = append(args, "-map", "0:a:0?")
	} else {
		args = append(args, "-an")
	}

	burnIn := cfg.TimestampEnabled && cfg.TimestampMode == settings.TimestampBurnIn && cfg.Caps.Drawtext
	if burnIn {
		font := cfg.FontFile
		if font == "" {
			font = FindMonospaceFont()
		}
		vf := BuildDrawtextFilter(DrawtextOptions{
			FontFile: font,
			Format:   cfg.TimestampFormat,
			FontSize: cfg.TimestampFontSize,
			Position: cfg.TimestampPosition,
		})
		args = append(args, "-vf", vf, "-pix_fmt", "yuv420p")

		enc := cfg.Caps.BestEncoder(cfg.Encoder == settings.EncoderLibx264)
		args = append(args, encoderArgs(enc)...)
	} else {
		args = append(args, "-c:v", "copy")
	}

	if cfg.RecordAudio {
		args = append(args, "-c:a", "copy")
		if cfg.Container == settings.ContainerMP4 {
			args = append(args, "-bsf:a", "aac_adtstoasc")
		}
	}

	if cfg.SegmentMinutes > 0 {
		segSec := cfg.SegmentMinutes * 60
		pattern := filepath.Join(cfg.OutputDir, fmt.Sprintf("%s_%%Y-%%m-%%d_%%H-%%M-%%S.%s", safeName, ext))
		args = append(args,
			"-f", "segment",
			"-segment_time", fmt.Sprintf("%d", segSec),
			"-segment_atclocktime", "1",
			"-reset_timestamps", "1",
			"-strftime", "1",
		)
		if cfg.Container == settings.ContainerMKV {
			args = append(args, "-segment_format", "matroska")
		} else {
			args = append(args,
				"-segment_format", "mp4",
				"-segment_format_options", "movflags=+frag_keyframe+empty_moov+default_base_moof",
			)
		}
		args = append(args, pattern)
		return args, "", true
	}

	outPath := filepath.Join(cfg.OutputDir, fmt.Sprintf("%s_%s.%s", safeName, now.Format("2006-01-02_15-04-05"), ext))
	if cfg.Container == settings.ContainerMKV {
		args = append(args, "-f", "matroska", outPath)
	} else {
		args = append(args,
			"-movflags", "+frag_keyframe+empty_moov+default_base_moof",
			"-f", "mp4",
			outPath,
		)
	}
	return args, outPath, false
}

func encoderArgs(enc string) []string {
	switch enc {
	case "h264_nvenc":
		return []string{"-c:v", "h264_nvenc", "-preset", "p1", "-tune", "ll", "-zerolatency", "1", "-g", "50"}
	case "h264_qsv":
		return []string{"-c:v", "h264_qsv", "-preset", "veryfast", "-look_ahead", "0", "-g", "50"}
	case "h264_amf":
		return []string{"-c:v", "h264_amf", "-usage", "ultralowlatency", "-quality", "speed", "-g", "50"}
	case "h264_videotoolbox":
		return []string{"-c:v", "h264_videotoolbox", "-realtime", "1", "-g", "50"}
	case "libx264":
		return []string{
			"-c:v", "libx264",
			"-preset", "ultrafast",
			"-tune", "zerolatency",
			"-crf", "23",
			"-g", "50",
			"-threads", "2",
			"-x264-params", "sync-lookahead=0:rc-lookahead=0:bframes=0:ref=1:threads=2",
		}
	default:
		return []string{"-c:v", enc, "-g", "50"}
	}
}

func (r *RecorderRunner) Start(cfg RecordConfig) error {
	r.Stop()
	if cfg.FFmpegPath == "" {
		return fmt.Errorf("ffmpeg binary not configured")
	}
	if err := os.MkdirAll(cfg.OutputDir, 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	r.mu.Lock()
	r.cancel = cancel
	r.done = done
	r.active = true
	r.startedAt = time.Now()
	r.cfg = cfg
	r.singlePath = ""
	r.lastError = ""
	r.mu.Unlock()

	go r.runLoop(ctx, done, cfg)
	return nil
}

func (r *RecorderRunner) Stop() {
	r.mu.Lock()
	cancel := r.cancel
	done := r.done
	r.cancel = nil
	r.done = nil
	r.active = false
	r.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (r *RecorderRunner) Active() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.active
}

func (r *RecorderRunner) Stats() (active bool, elapsed time.Duration, fileBytes int64, filePath string, lastErr string) {
	r.mu.Lock()
	active = r.active
	startedAt := r.startedAt
	cfg := r.cfg
	singlePath := r.singlePath
	lastErr = r.lastError
	r.mu.Unlock()

	if !active {
		return false, 0, 0, "", lastErr
	}
	elapsed = time.Since(startedAt)

	if singlePath != "" {
		if info, err := os.Stat(singlePath); err == nil {
			fileBytes = info.Size()
			filePath = singlePath
		}
	} else if cfg.OutputDir != "" {
		if newest, ok := latestMatchingRecording(cfg.OutputDir, SanitizeStreamName(cfg.StreamName), startedAt.Add(-2*time.Second)); ok {
			fileBytes = newest.Size
			filePath = newest.Path
		}
	}
	return active, elapsed, fileBytes, filePath, lastErr
}

func (r *RecorderRunner) runLoop(ctx context.Context, done chan struct{}, cfg RecordConfig) {
	defer close(done)
	stderrRing := newRingStderr(4 * 1024)

	for {
		if ctx.Err() != nil {
			return
		}
		stderrRing.Reset()
		err := r.runOnce(ctx, cfg, stderrRing)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			msg := err.Error()
			if det := stderrRing.String(); det != "" {
				lines := strings.Split(det, "\n")
				if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
					msg = last
				}
			}
			r.mu.Lock()
			r.lastError = msg
			r.mu.Unlock()
			if r.logger != nil {
				r.logger.Warnf("recorder exited unexpectedly: %s", msg)
			}
		}

		// Wait briefly before spawning next segment/session after an ingest drop.
		timer := time.NewTimer(800 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (r *RecorderRunner) runOnce(ctx context.Context, cfg RecordConfig, stderrRing *ringStderr) error {
	sub, unsub := r.hub.Subscribe("recorder")
	defer unsub()

	now := time.Now()
	args, singleTarget, isSegmented := buildRecordArgs(cfg, now)
	r.mu.Lock()
	r.singlePath = singleTarget
	r.mu.Unlock()

	// Do NOT pass ctx directly to CommandContext so we can gracefully flush stdin on Stop().
	// WithoutCancel keeps ctx values while preventing premature FFmpeg teardown.
	procCtx, procCancel := context.WithCancel(context.WithoutCancel(ctx))
	defer procCancel()

	cmd := exec.CommandContext(procCtx, cfg.FFmpegPath, args...)
	configureBackgroundCmd(cmd)
	cmd.Stderr = stderrRing

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return err
	}

	if r.logger != nil {
		r.logger.Infof("recorder started (burnIn=%v segmented=%v dir=%s)",
			cfg.TimestampEnabled && cfg.TimestampMode == settings.TimestampBurnIn,
			isSegmented,
			cfg.OutputDir,
		)
	}

	// Optional SRT timestamp writer when copy+SRT mode is enabled.
	srtStop := make(chan struct{})
	var srtWG sync.WaitGroup
	if cfg.TimestampEnabled && cfg.TimestampMode == settings.TimestampCopySRT {
		srtWG.Go(func() {
			runSRTTimestampLoop(srtStop, cfg, singleTarget, now)
		})
	}

	// Retention cleanup ticker while recording.
	retStop := make(chan struct{})
	var retWG sync.WaitGroup
	if cfg.MaxRetentionFiles > 0 {
		retWG.Go(func() {
			ticker := time.NewTicker(15 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-retStop:
					return
				case <-ticker.C:
					_, _, _, activeFile, _ := r.Stats()
					_ = PruneOldRecordings(cfg.OutputDir, cfg.MaxRetentionFiles, activeFile)
				}
			}
		})
	}

	pipeDone := make(chan error, 1)
	go func() {
		pipeDone <- PipeSubscriber(sub, stdin, nil)
	}()

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()

	var waitErr error
	var pipeErr error
	select {
	case waitErr = <-waitDone:
		unsub()
		pipeErr = <-pipeDone
	case <-ctx.Done():
		// Gracefully close stdin via unsub() so FFmpeg flushes moof/trailer before exit.
		unsub()
		pipeErr = <-pipeDone
		select {
		case waitErr = <-waitDone:
		case <-time.After(4 * time.Second):
			procCancel()
			waitErr = <-waitDone
		}
	}
	if pipeErr != nil && ctx.Err() == nil && r.logger != nil {
		r.logger.Warnf("recorder pipe stopped: %v", pipeErr)
	}

	close(srtStop)
	srtWG.Wait()
	close(retStop)
	retWG.Wait()

	if cfg.MaxRetentionFiles > 0 {
		_ = PruneOldRecordings(cfg.OutputDir, cfg.MaxRetentionFiles, "")
	}
	return waitErr
}

func runSRTTimestampLoop(stop <-chan struct{}, cfg RecordConfig, singleTarget string, startedAt time.Time) {
	safeName := SanitizeStreamName(cfg.StreamName)
	goFmt := strftimeToGoLayout(cfg.TimestampFormat)

	var (
		curVideoPath string
		curSRTFile   *os.File
		cueIdx       int
		segStart     time.Time
	)
	closeCur := func() {
		if curSRTFile != nil {
			_ = curSRTFile.Close()
			curSRTFile = nil
		}
	}
	defer closeCur()

	openSRTFor := func(videoPath string) {
		closeCur()
		ext := filepath.Ext(videoPath)
		srtPath := strings.TrimSuffix(videoPath, ext) + ".srt"
		f, err := os.Create(srtPath)
		if err != nil {
			return
		}
		curVideoPath = videoPath
		curSRTFile = f
		cueIdx = 0
		segStart = time.Now()
	}

	writeCue := func(now time.Time) {
		if singleTarget != "" && curSRTFile == nil {
			openSRTFor(singleTarget)
		} else if singleTarget == "" {
			if newest, ok := latestMatchingRecording(cfg.OutputDir, safeName, startedAt.Add(-2*time.Second)); ok && newest.Path != curVideoPath {
				openSRTFor(newest.Path)
			}
		}
		if curSRTFile == nil {
			return
		}
		cueIdx++
		rel := max(now.Sub(segStart), 0)
		startTC := formatSRTDuration(rel)
		endTC := formatSRTDuration(rel + time.Second)
		_, _ = fmt.Fprintf(curSRTFile, "%d\n%s --> %s\n%s\n\n", cueIdx, startTC, endTC, now.Format(goFmt))
	}

	writeCue(time.Now())
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-ticker.C:
			writeCue(now)
		}
	}
}

func formatSRTDuration(d time.Duration) string {
	totalMs := max(int(d.Milliseconds()), 0)
	ms := totalMs % 1000
	totalSec := totalMs / 1000
	s := totalSec % 60
	m := (totalSec / 60) % 60
	h := totalSec / 3600
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}

func strftimeToGoLayout(fmtStr string) string {
	switch fmtStr {
	case "%Y/%m/%d %H:%M:%S":
		return "2006/01/02 15:04:05"
	case "%Y-%m-%dT%H:%M:%S":
		return "2006-01-02T15:04:05"
	default:
		return "2006-01-02 15:04:05"
	}
}

// ListRecentRecordings scans dir and returns video recordings sorted newest first.
func ListRecentRecordings(dir string, limit int) []RecordingFile {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []RecordingFile
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".mp4" && ext != ".mkv" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, RecordingFile{
			Name:    e.Name(),
			Path:    filepath.Join(dir, e.Name()),
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ModTime.After(out[j].ModTime)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func latestMatchingRecording(dir, safePrefix string, notBefore time.Time) (RecordingFile, bool) {
	files := ListRecentRecordings(dir, 0)
	for _, f := range files {
		if strings.HasPrefix(f.Name, safePrefix+"_") && !f.ModTime.Before(notBefore) {
			return f, true
		}
	}
	return RecordingFile{}, false
}

// PruneOldRecordings keeps at most maxFiles recordings (plus companion .srt files) in dir.
func PruneOldRecordings(dir string, maxFiles int, activePath string) error {
	if maxFiles <= 0 {
		return nil
	}
	files := ListRecentRecordings(dir, 0)
	if len(files) <= maxFiles {
		return nil
	}
	for _, f := range files[maxFiles:] {
		if activePath != "" && f.Path == activePath {
			continue
		}
		_ = os.Remove(f.Path)
		ext := filepath.Ext(f.Path)
		_ = os.Remove(strings.TrimSuffix(f.Path, ext) + ".srt")
	}
	return nil
}
