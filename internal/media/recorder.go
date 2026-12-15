package media

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"tiny-rtsp/internal/applog"
	"tiny-rtsp/internal/settings"
)

const (
	stagingMKVSuffix        = ".recording.mkv"
	wallClockTickInterval   = 2 * time.Second
	wallClockSleepThreshold = 15 * time.Second
)

var errWallClockJump = errors.New("wall-clock jump detected")

type wallClockGuard struct {
	nowFn   func() time.Time
	lastNs  atomic.Int64
	tripped atomic.Bool
	onTrip  func(jump time.Duration)
}

func newWallClockGuard(nowFn func() time.Time, onTrip func(jump time.Duration)) *wallClockGuard {
	if nowFn == nil {
		nowFn = time.Now
	}
	g := &wallClockGuard{
		nowFn:  nowFn,
		onTrip: onTrip,
	}
	g.lastNs.Store(nowFn().UnixNano())
	return g
}

func (g *wallClockGuard) check() bool {
	if g.tripped.Load() {
		return true
	}
	now := g.nowFn()
	nowNs := now.UnixNano()
	prevNs := g.lastNs.Load()
	jump := time.Duration(nowNs - prevNs)

	prevDate := time.Unix(0, prevNs).Format("2006-01-02")
	nowDate := now.Format("2006-01-02")

	// Rotate on sleep/resume (> threshold), backward clock jump, or any multi-second
	// stall that crossed midnight so post-resume frames never land in yesterday's folder.
	if jump > wallClockSleepThreshold || jump < -2*time.Second || (nowDate != prevDate && jump > 2*wallClockTickInterval) {
		if g.tripped.CompareAndSwap(false, true) && g.onTrip != nil {
			g.onTrip(jump)
		}
		return true
	}
	g.lastNs.Store(nowNs)
	return false
}

type guardWriteCloser struct {
	w     io.WriteCloser
	guard *wallClockGuard
}

func (gw *guardWriteCloser) Write(p []byte) (int, error) {
	if gw.guard.check() {
		return 0, errWallClockJump
	}
	return gw.w.Write(p)
}

func (gw *guardWriteCloser) Close() error {
	return gw.w.Close()
}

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
	TimestampFontSize int
	MaxHeight         int
	Encoder           settings.EncoderMode
	RecordAudio       bool
	MaxRetentionFiles int
	FontFile          string
}

type recordPlan struct {
	args      []string
	livePath  string
	finalPath string
	segmented bool
}

type RecorderRunner struct {
	hub    *TSHub
	logger *applog.Logger

	mu             sync.Mutex
	cancel         context.CancelFunc
	done           chan struct{}
	active         bool
	startedAt      time.Time
	cfg            RecordConfig
	singleLivePath string
	singleFinal    string
	completedBytes int64
	lastError      string
	progressBytes  atomic.Int64
}

func NewRecorderRunner(hub *TSHub, logger *applog.Logger) *RecorderRunner {
	return &RecorderRunner{
		hub:    hub,
		logger: logger,
	}
}

// SanitizeStreamName produces a Windows-safe, Unicode-preserving folder/file prefix.
func SanitizeStreamName(name string) string {
	var b strings.Builder
	lastUnderscore := false
	runeCount := 0
	for _, r := range strings.TrimSpace(name) {
		if runeCount >= 64 {
			break
		}
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastUnderscore = false
			runeCount++
		case r == '-' || r == '_':
			if r == '_' {
				if lastUnderscore {
					continue
				}
				lastUnderscore = true
			} else {
				lastUnderscore = false
			}
			b.WriteRune(r)
			runeCount++
		case unicode.IsSpace(r) || strings.ContainsRune(`/\:*?"<>|.`, r):
			if !lastUnderscore && b.Len() > 0 {
				b.WriteByte('_')
				lastUnderscore = true
				runeCount++
			}
		}
	}
	res := strings.Trim(b.String(), "_-. ")
	if res == "" {
		return "stream"
	}
	if isWindowsReservedName(res) {
		res = "_" + res
	}
	return res
}

func isWindowsReservedName(s string) bool {
	upper := strings.ToUpper(s)
	switch upper {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	default:
		return false
	}
}

// StreamRecordDir returns <outputDir>/<sanitizedStreamName>.
func StreamRecordDir(outputDir, streamName string) string {
	return filepath.Join(outputDir, SanitizeStreamName(streamName))
}

// DateRecordDir returns <outputDir>/<sanitizedStreamName>/<YYYY-MM-DD>.
func DateRecordDir(outputDir, streamName string, t time.Time) string {
	return filepath.Join(StreamRecordDir(outputDir, streamName), t.Format("2006-01-02"))
}

// RenameStreamRecordDir renames (or merges) an existing stream's recording directory
// when the user edits the stream name.
func RenameStreamRecordDir(outputDir, oldName, newName string) error {
	if strings.TrimSpace(outputDir) == "" {
		return nil
	}
	oldSafe := SanitizeStreamName(oldName)
	newSafe := SanitizeStreamName(newName)
	if oldSafe == newSafe {
		return nil
	}
	oldDir := filepath.Join(outputDir, oldSafe)
	newDir := filepath.Join(outputDir, newSafe)

	info, err := os.Stat(oldDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return nil
	}

	if _, err := os.Stat(newDir); err != nil {
		if os.IsNotExist(err) {
			return os.Rename(oldDir, newDir)
		}
		return err
	}

	if err := mergeDirectoryTree(oldDir, newDir); err != nil {
		return err
	}
	removeEmptyDirs(oldDir, outputDir)
	return nil
}

func mergeDirectoryTree(srcRoot, dstRoot string) error {
	return filepath.WalkDir(srcRoot, func(srcPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcRoot, srcPath)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		dstPath := filepath.Join(dstRoot, rel)
		if d.IsDir() {
			return os.MkdirAll(dstPath, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return err
		}
		if _, err := os.Stat(dstPath); err == nil {
			// Destination exists; avoid clobbering existing recordings.
			return nil
		}
		return moveFileSafe(srcPath, dstPath)
	})
}

func moveFileSafe(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = in.Close()
	return os.Remove(src)
}

func recordingExt(c settings.Container) string {
	if c == settings.ContainerMKV {
		return "mkv"
	}
	return "mp4"
}

// buildRecordPlan constructs FFmpeg arguments for compact, seekable, crash-safe recording
// organized into <OutputDir>/<SanitizedStreamName>/<YYYY-MM-DD>/.
func buildRecordPlan(cfg RecordConfig, now time.Time) recordPlan {
	safeName := SanitizeStreamName(cfg.StreamName)
	ext := recordingExt(cfg.Container)

	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-nostdin",
		"-progress", "pipe:1",
		"-fflags", "+discardcorrupt",
		"-probesize", "2000000",
		"-analyzeduration", "2000000",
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
	needScale := cfg.MaxHeight > 0
	if burnIn || needScale {
		filters := make([]string, 0, 2)
		if needScale {
			filters = append(filters, fmt.Sprintf("scale=-2:'min(ih,%d)':flags=lanczos", cfg.MaxHeight))
		}
		if burnIn {
			font := cfg.FontFile
			if font == "" {
				font = FindMonospaceFont()
			}
			filters = append(filters, BuildDrawtextFilter(DrawtextOptions{
				FontFile: font,
				Format:   settings.DefaultTimestampFormat,
				FontSize: cfg.TimestampFontSize,
				Position: cfg.TimestampPosition,
			}))
		}
		args = append(args, "-vf", strings.Join(filters, ","), "-pix_fmt", "yuv420p")
		if cfg.Caps.SupportsFPSMode {
			args = append(args, "-fps_mode", "vfr")
		} else {
			args = append(args, "-vsync", "vfr")
		}

		enc := cfg.Caps.BestEncoder(cfg.Encoder == settings.EncoderLibx264)
		args = append(args, encoderArgs(enc, cfg.MaxHeight)...)
	} else {
		args = append(args, "-c:v", "copy")
		if cfg.Caps.SupportsFPSMode {
			args = append(args, "-fps_mode", "passthrough")
		} else {
			args = append(args, "-vsync", "passthrough")
		}
	}

	if cfg.RecordAudio {
		args = append(args, "-c:a", "copy")
	}

	args = append(args,
		"-avoid_negative_ts", "make_zero",
		"-max_muxing_queue_size", "1024",
	)

	streamDir := StreamRecordDir(cfg.OutputDir, cfg.StreamName)
	dateDir := DateRecordDir(cfg.OutputDir, cfg.StreamName, now)

	// Record live into crash-safe Matroska (directly for .mkv, or .recording.mkv staging for .mp4),
	// then remux completed MP4 files with -movflags +faststart so moov sits up front for instant seek.
	if cfg.SegmentMinutes > 0 {
		segSec := cfg.SegmentMinutes * 60
		segExt := "mkv"
		if cfg.Container == settings.ContainerMP4 {
			segExt = "recording.mkv"
		}
		pattern := filepath.Join(streamDir, "%Y-%m-%d", fmt.Sprintf("%s_%%Y-%%m-%%d_%%H-%%M-%%S.%s", safeName, segExt))
		args = append(args,
			"-f", "segment",
			"-segment_time", fmt.Sprintf("%d", segSec),
			"-segment_atclocktime", "1",
			"-reset_timestamps", "1",
			"-strftime", "1",
			"-segment_format", "matroska",
			pattern,
		)
		return recordPlan{
			args:      args,
			segmented: true,
		}
	}

	stem := fmt.Sprintf("%s_%s", safeName, now.Format("2006-01-02_15-04-05"))
	finalPath := filepath.Join(dateDir, stem+"."+ext)
	livePath := finalPath
	if cfg.Container == settings.ContainerMP4 {
		livePath = filepath.Join(dateDir, stem+stagingMKVSuffix)
	}
	args = append(args, "-f", "matroska", livePath)
	return recordPlan{
		args:      args,
		livePath:  livePath,
		finalPath: finalPath,
		segmented: false,
	}
}

func recordRateCap(maxHeight int) (maxrate, bufsize string) {
	switch maxHeight {
	case 480:
		return "1500k", "3000k"
	case 720:
		return "2800k", "5600k"
	case 1080:
		return "4500k", "9000k"
	default:
		return "6000k", "12000k"
	}
}

func encoderArgs(enc string, maxHeight int) []string {
	mr, bs := recordRateCap(maxHeight)
	switch enc {
	case "h264_nvenc":
		return []string{
			"-c:v", "h264_nvenc",
			"-preset", "p4",
			"-rc", "vbr",
			"-cq", "23",
			"-b:v", "0",
			"-maxrate", mr,
			"-bufsize", bs,
			"-g", "50",
		}
	case "h264_qsv":
		return []string{
			"-c:v", "h264_qsv",
			"-preset", "medium",
			"-global_quality", "22",
			"-look_ahead", "0",
			"-g", "50",
		}
	case "h264_amf":
		return []string{
			"-c:v", "h264_amf",
			"-quality", "balanced",
			"-rc", "cqp",
			"-qp_i", "21",
			"-qp_p", "23",
			"-g", "50",
		}
	case "h264_videotoolbox":
		return []string{
			"-c:v", "h264_videotoolbox",
			"-q:v", "68",
			"-realtime", "1",
			"-g", "50",
		}
	case "libx264":
		return []string{
			"-c:v", "libx264",
			"-preset", "veryfast",
			"-crf", "22",
			"-maxrate", mr,
			"-bufsize", bs,
			"-g", "50",
			"-keyint_min", "25",
			"-sc_threshold", "0",
			"-threads", "2",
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
	now := time.Now()
	if err := os.MkdirAll(DateRecordDir(cfg.OutputDir, cfg.StreamName, now), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	r.mu.Lock()
	r.cancel = cancel
	r.done = done
	r.active = true
	r.startedAt = now
	r.cfg = cfg
	r.singleLivePath = ""
	r.singleFinal = ""
	r.completedBytes = 0
	r.lastError = ""
	r.mu.Unlock()
	r.progressBytes.Store(0)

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
	singleLive := r.singleLivePath
	singleFinal := r.singleFinal
	completedBytes := r.completedBytes
	lastErr = r.lastError
	r.mu.Unlock()

	if !active {
		return false, 0, 0, "", lastErr
	}
	elapsed = time.Since(startedAt)

	pb := r.progressBytes.Load()
	if singleLive != "" {
		liveSz := int64(0)
		if sz, ok := liveFileSize(singleLive); ok {
			liveSz = sz
			filePath = singleLive
		} else if singleFinal != "" {
			if sz, ok := liveFileSize(singleFinal); ok {
				liveSz = sz
				filePath = singleFinal
			}
		}
		fileBytes = completedBytes + max(pb, liveSz)
		return active, elapsed, fileBytes, filePath, lastErr
	}

	streamDir := StreamRecordDir(cfg.OutputDir, cfg.StreamName)
	sessionBytes, newestPath := sessionRecordedBytes(streamDir, SanitizeStreamName(cfg.StreamName), startedAt.Add(-2*time.Second))
	filePath = newestPath
	fileBytes = max(sessionBytes, completedBytes+pb)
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
		r.progressBytes.Store(0)
		rotated, err := r.runOnce(ctx, cfg, stderrRing)
		if pb := r.progressBytes.Load(); pb > 0 {
			r.mu.Lock()
			r.completedBytes += pb
			r.mu.Unlock()
			r.progressBytes.Store(0)
		}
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

		if rotated {
			continue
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

func (r *RecorderRunner) runOnce(ctx context.Context, cfg RecordConfig, stderrRing *ringStderr) (bool, error) {
	sub, unsub := r.hub.SubscribeWithOptions("recorder", SubscribeOptions{
		QueueSize:    maxRecorderQueue,
		WaitKeyframe: true,
	})
	defer unsub()

	now := time.Now()
	if err := os.MkdirAll(DateRecordDir(cfg.OutputDir, cfg.StreamName, now), 0o755); err != nil {
		return false, err
	}
	plan := buildRecordPlan(cfg, now)
	r.mu.Lock()
	r.singleLivePath = plan.livePath
	r.singleFinal = plan.finalPath
	r.mu.Unlock()

	rotateCtx, rotateCancel := context.WithCancel(ctx)
	defer rotateCancel()

	// Do NOT pass ctx directly to CommandContext so we can gracefully flush stdin on Stop().
	// WithoutCancel keeps ctx values while preventing premature FFmpeg teardown.
	procCtx, procCancel := context.WithCancel(context.WithoutCancel(ctx))
	defer procCancel()

	cmd := exec.CommandContext(procCtx, cfg.FFmpegPath, plan.args...)
	configureBackgroundCmd(cmd)
	cmd.Stderr = stderrRing

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return false, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return false, err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return false, err
	}

	if r.logger != nil {
		r.logger.Infof("recorder started (burnIn=%v segmented=%v dir=%s)",
			cfg.TimestampEnabled && cfg.TimestampMode == settings.TimestampBurnIn,
			plan.segmented,
			StreamRecordDir(cfg.OutputDir, cfg.StreamName),
		)
	}

	// Read FFmpeg -progress output to track live written byte count accurately.
	var progWG sync.WaitGroup
	progWG.Go(func() {
		r.consumeProgress(stdout)
	})

	auxStop := make(chan struct{})
	var auxWG sync.WaitGroup
	streamDir := StreamRecordDir(cfg.OutputDir, cfg.StreamName)
	safeName := SanitizeStreamName(cfg.StreamName)

	var rotatedByClock atomic.Bool
	clockGuard := newWallClockGuard(time.Now, func(jump time.Duration) {
		rotatedByClock.Store(true)
		if r.logger != nil {
			r.logger.Infof("recorder detected wall-clock jump (%s); rotating recording segment", jump.Round(time.Second))
		}
		rotateCancel()
	})

	// Monitor wall clock for sleep/resume jumps and pre-create date folders ahead of midnight.
	auxWG.Go(func() {
		ticker := time.NewTicker(wallClockTickInterval)
		defer ticker.Stop()
		ticks := 0
		for {
			select {
			case <-auxStop:
				return
			case t := <-ticker.C:
				if clockGuard.check() {
					return
				}
				ticks++
				if plan.segmented && ticks%15 == 0 {
					_ = os.MkdirAll(DateRecordDir(cfg.OutputDir, cfg.StreamName, t), 0o755)
					_ = os.MkdirAll(DateRecordDir(cfg.OutputDir, cfg.StreamName, t.Add(3*time.Minute)), 0o755)
				}
			}
		}
	})

	// Periodically finalize completed segmented .recording.mkv files into faststart .mp4.
	if plan.segmented && cfg.Container == settings.ContainerMP4 {
		auxWG.Add(1)
		go func(segCtx context.Context) {
			defer auxWG.Done()
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-auxStop:
					return
				case <-ticker.C:
					finalizeCompletedSegments(segCtx, cfg.FFmpegPath, streamDir, safeName, true)
				}
			}
		}(ctx)
	}

	// Optional SRT timestamp writer when copy+SRT mode is enabled.
	if cfg.TimestampEnabled && cfg.TimestampMode == settings.TimestampCopySRT {
		auxWG.Go(func() {
			runSRTTimestampLoop(auxStop, cfg, plan.livePath, now)
		})
	}

	// Retention cleanup ticker while recording.
	if cfg.MaxRetentionFiles > 0 {
		auxWG.Go(func() {
			ticker := time.NewTicker(15 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-auxStop:
					return
				case <-ticker.C:
					_, _, _, activeFile, _ := r.Stats()
					_ = PruneOldRecordings(streamDir, cfg.MaxRetentionFiles, activeFile)
				}
			}
		})
	}

	guardedStdin := &guardWriteCloser{w: stdin, guard: clockGuard}
	pipeDone := make(chan error, 1)
	go func() {
		pipeDone <- PipeSubscriberAligned(sub, guardedStdin, true, 3*time.Second, nil)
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
	case <-rotateCtx.Done():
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
	progWG.Wait()
	if pipeErr != nil && !errors.Is(pipeErr, errWallClockJump) && ctx.Err() == nil && r.logger != nil {
		r.logger.Warnf("recorder pipe stopped: %v", pipeErr)
	}

	close(auxStop)
	auxWG.Wait()

	// Finalize any staging Matroska files into faststart MP4 once FFmpeg has exited.
	if cfg.Container == settings.ContainerMP4 {
		remuxCtx, remuxCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		if !plan.segmented && plan.livePath != "" && plan.finalPath != "" {
			if err := remuxMKVToFaststartMP4(remuxCtx, cfg.FFmpegPath, plan.livePath, plan.finalPath); err != nil && r.logger != nil {
				r.logger.Warnf("finalize mp4 faststart failed (%s): %v", plan.livePath, err)
			}
		} else if plan.segmented {
			finalizeCompletedSegments(remuxCtx, cfg.FFmpegPath, streamDir, safeName, false)
		}
		remuxCancel()
	}

	if cfg.MaxRetentionFiles > 0 {
		_ = PruneOldRecordings(streamDir, cfg.MaxRetentionFiles, "")
	}
	return rotatedByClock.Load(), waitErr
}

func (r *RecorderRunner) consumeProgress(stdout io.Reader) {
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		if sz, ok := parseProgressTotalSize(sc.Text()); ok {
			r.progressBytes.Store(sz)
		}
	}
	if err := sc.Err(); err != nil && r.logger != nil {
		r.logger.Warnf("recorder progress read failed: %v", err)
	}
}

func parseProgressTotalSize(line string) (int64, bool) {
	val, ok := strings.CutPrefix(strings.TrimSpace(line), "total_size=")
	if !ok {
		return 0, false
	}
	val = strings.TrimSpace(val)
	if val == "" || strings.EqualFold(val, "N/A") {
		return 0, false
	}
	n, err := strconv.ParseInt(val, 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func finalizeCompletedSegments(ctx context.Context, ffmpegPath, streamDir, safePrefix string, skipNewest bool) {
	var staging []RecordingFile
	_ = filepath.WalkDir(streamDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr == nil && d != nil && !d.IsDir() {
			name := d.Name()
			if strings.HasSuffix(strings.ToLower(name), stagingMKVSuffix) &&
				(safePrefix == "" || strings.HasPrefix(name, safePrefix+"_")) {
				if info, infoErr := d.Info(); infoErr == nil {
					staging = append(staging, RecordingFile{
						Name:    name,
						Path:    path,
						Size:    info.Size(),
						ModTime: info.ModTime(),
					})
				}
			}
		}
		return nil
	})
	if len(staging) == 0 {
		return
	}
	sort.Slice(staging, func(i, j int) bool {
		return staging[i].ModTime.After(staging[j].ModTime)
	})
	startIdx := 0
	if skipNewest {
		startIdx = 1
	}
	for _, item := range staging[startIdx:] {
		if ctx.Err() != nil {
			return
		}
		dstMP4 := strings.TrimSuffix(item.Path, stagingMKVSuffix) + ".mp4"
		_ = remuxMKVToFaststartMP4(ctx, ffmpegPath, item.Path, dstMP4)
	}
}

func remuxMKVToFaststartMP4(ctx context.Context, ffmpegPath, srcMKV, dstMP4 string) error {
	info, err := os.Stat(srcMKV)
	if err != nil {
		return err
	}
	if info.Size() == 0 {
		_ = os.Remove(srcMKV)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dstMP4), 0o755); err != nil {
		return err
	}
	tmpMP4 := dstMP4 + ".tmp.mp4"
	_ = os.Remove(tmpMP4)

	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-y",
		"-i", srcMKV,
		"-map", "0",
		"-c", "copy",
		"-movflags", "+faststart",
		tmpMP4,
	}
	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	configureBackgroundCmd(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.Remove(tmpMP4)
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	tmpInfo, statErr := os.Stat(tmpMP4)
	if statErr != nil || tmpInfo.Size() == 0 {
		_ = os.Remove(tmpMP4)
		return fmt.Errorf("remux produced empty mp4")
	}
	if err := os.Rename(tmpMP4, dstMP4); err != nil {
		_ = os.Remove(tmpMP4)
		return err
	}
	_ = os.Remove(srcMKV)
	return nil
}

func runSRTTimestampLoop(stop <-chan struct{}, cfg RecordConfig, singleTarget string, startedAt time.Time) {
	safeName := SanitizeStreamName(cfg.StreamName)
	streamDir := StreamRecordDir(cfg.OutputDir, cfg.StreamName)
	goFmt := settings.DefaultTimestampLayout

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
		srtPath := srtPathForVideo(videoPath)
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
			newest, ok := latestMatchingRecording(streamDir, safeName, startedAt.Add(-2*time.Second))
			if !ok {
				newest, ok = latestMatchingRecording(cfg.OutputDir, safeName, startedAt.Add(-2*time.Second))
			}
			if ok && newest.Path != curVideoPath {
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

func srtPathForVideo(videoPath string) string {
	if strings.HasSuffix(strings.ToLower(videoPath), stagingMKVSuffix) {
		return videoPath[:len(videoPath)-len(stagingMKVSuffix)] + ".srt"
	}
	ext := filepath.Ext(videoPath)
	return strings.TrimSuffix(videoPath, ext) + ".srt"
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

func recordingStem(path string) string {
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, stagingMKVSuffix) {
		return path[:len(path)-len(stagingMKVSuffix)]
	}
	return strings.TrimSuffix(path, filepath.Ext(path))
}

func sessionRecordedBytes(streamDir, safePrefix string, notBefore time.Time) (int64, string) {
	files := collectRecordings(streamDir, true)
	byStem := make(map[string]RecordingFile)
	var newest RecordingFile
	for _, f := range files {
		if safePrefix != "" && !strings.HasPrefix(f.Name, safePrefix+"_") {
			continue
		}
		if f.ModTime.Before(notBefore) {
			continue
		}
		stem := recordingStem(f.Path)
		existing, ok := byStem[stem]
		// Prefer finalized .mp4 over .recording.mkv if both momentarily exist.
		if !ok || strings.HasSuffix(strings.ToLower(existing.Name), stagingMKVSuffix) {
			byStem[stem] = f
		}
		if newest.Path == "" || f.ModTime.After(newest.ModTime) {
			newest = f
		}
	}
	var total int64
	for _, f := range byStem {
		total += f.Size
	}
	return total, newest.Path
}

// ListRecentRecordings recursively scans dir (<stream>/<date>/* and legacy flat files)
// and returns video recordings sorted newest first.
func ListRecentRecordings(dir string, limit int) []RecordingFile {
	out := collectRecordings(dir, false)
	sort.Slice(out, func(i, j int) bool {
		return out[i].ModTime.After(out[j].ModTime)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func collectRecordings(dir string, includeStaging bool) []RecordingFile {
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	var raw []RecordingFile
	finalStems := make(map[string]struct{})

	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr == nil && d != nil {
			name := d.Name()
			if d.IsDir() {
				if path != dir && strings.HasPrefix(name, ".") {
					return filepath.SkipDir
				}
				return nil
			}
			lower := strings.ToLower(name)
			ext := filepath.Ext(lower)
			isStaging := strings.HasSuffix(lower, stagingMKVSuffix)
			if !strings.HasPrefix(name, ".") &&
				!strings.HasSuffix(lower, ".tmp.mp4") &&
				(ext == ".mp4" || ext == ".mkv") &&
				(!isStaging || includeStaging) {
				if info, infoErr := d.Info(); infoErr == nil {
					sz := info.Size()
					if isStaging {
						if liveSz, ok := liveFileSize(path); ok {
							sz = liveSz
						}
					} else {
						finalStems[recordingStem(path)] = struct{}{}
					}
					raw = append(raw, RecordingFile{
						Name:    name,
						Path:    path,
						Size:    sz,
						ModTime: info.ModTime(),
					})
				}
			}
		}
		return nil
	})

	if !includeStaging || len(finalStems) == 0 {
		return raw
	}
	out := make([]RecordingFile, 0, len(raw))
	for _, item := range raw {
		if strings.HasSuffix(strings.ToLower(item.Name), stagingMKVSuffix) {
			if _, hasFinal := finalStems[recordingStem(item.Path)]; hasFinal {
				continue
			}
		}
		out = append(out, item)
	}
	return out
}

func latestMatchingRecording(dir, safePrefix string, notBefore time.Time) (RecordingFile, bool) {
	files := collectRecordings(dir, true)
	sort.Slice(files, func(i, j int) bool {
		return files[i].ModTime.After(files[j].ModTime)
	})
	for _, f := range files {
		if strings.HasPrefix(f.Name, safePrefix+"_") && !f.ModTime.Before(notBefore) {
			return f, true
		}
	}
	return RecordingFile{}, false
}

// PruneOldRecordings keeps at most maxFiles recordings (plus companion .srt files) in dir
// and removes empty date subdirectories left behind.
func PruneOldRecordings(dir string, maxFiles int, activePath string) error {
	if maxFiles <= 0 {
		return nil
	}
	files := ListRecentRecordings(dir, 0)
	if len(files) <= maxFiles {
		return nil
	}
	activeStem := ""
	if activePath != "" {
		activeStem = recordingStem(activePath)
	}
	for _, f := range files[maxFiles:] {
		if activePath != "" && (f.Path == activePath || recordingStem(f.Path) == activeStem) {
			continue
		}
		_ = os.Remove(f.Path)
		_ = os.Remove(srtPathForVideo(f.Path))
	}
	removeEmptyDirs(dir, dir)
	return nil
}

func removeEmptyDirs(root, keepRoot string) {
	var dirs []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr == nil && d.IsDir() && path != keepRoot {
			dirs = append(dirs, path)
		}
		return nil
	})
	// Remove deepest directories first.
	for _, dir := range slices.Backward(dirs) {
		entries, err := os.ReadDir(dir)
		if err == nil && len(entries) == 0 {
			_ = os.Remove(dir)
		}
	}
}
