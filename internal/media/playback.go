package media

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tiny-rtsp/internal/applog"
)

var segFilenameTimeRe = regexp.MustCompile(`_(\d{4}-\d{2}-\d{2})_(\d{2}-\d{2}-\d{2})$`)

// RecordingSegment describes one finalized recorded segment file belonging to a stream and date.
type RecordingSegment struct {
	Name       string
	Path       string
	StreamName string
	Date       string
	StartTime  time.Time
	Duration   time.Duration
	Size       int64
	ModTime    time.Time
}

// RecordingDay aggregates all finalized recording segments for one stream on one date.
type RecordingDay struct {
	StreamName    string
	Date          string
	SegmentCount  int
	TotalDuration time.Duration
	TotalSize     int64
	Segments      []RecordingSegment
}

type durationCacheKey struct {
	path    string
	size    int64
	modNano int64
}

// DurationCache caches ffprobe segment durations keyed by (path, size, modTime).
type DurationCache struct {
	mu    sync.Mutex
	items map[durationCacheKey]time.Duration
}

func NewDurationCache() *DurationCache {
	return &DurationCache{
		items: make(map[durationCacheKey]time.Duration),
	}
}

func (c *DurationCache) get(seg RecordingSegment) (time.Duration, bool) {
	if c == nil {
		return 0, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.items[durationCacheKey{path: seg.Path, size: seg.Size, modNano: seg.ModTime.UnixNano()}]
	return d, ok
}

func (c *DurationCache) set(seg RecordingSegment, d time.Duration) {
	if c == nil || d <= 0 {
		return
	}
	c.mu.Lock()
	c.items[durationCacheKey{path: seg.Path, size: seg.Size, modNano: seg.ModTime.UnixNano()}] = d
	c.mu.Unlock()
}

// ScanRecordingIndex scans outputDir (<stream>/<YYYY-MM-DD>/* and legacy flat files)
// and groups finalized recordings into RecordingDay entries sorted newest-date first.
// Segments within each day are sorted chronologically (oldest first).
func ScanRecordingIndex(outputDir string) []RecordingDay {
	root := filepath.Clean(strings.TrimSpace(outputDir))
	if root == "" || root == "." {
		return nil
	}

	type dayKey struct {
		stream string
		date   string
	}
	groups := make(map[dayKey][]RecordingSegment)

	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr == nil && d != nil {
			name := d.Name()
			if d.IsDir() {
				if path != root && strings.HasPrefix(name, ".") {
					return filepath.SkipDir
				}
				return nil
			}
			lower := strings.ToLower(name)
			ext := filepath.Ext(lower)
			if !strings.HasPrefix(name, ".") &&
				!strings.HasSuffix(lower, stagingMKVSuffix) &&
				!strings.HasSuffix(lower, ".tmp.mp4") &&
				(ext == ".mp4" || ext == ".mkv") {
				if info, err := d.Info(); err == nil {
					streamName, dateStr, startTime := parseRecordingLocation(root, path, name, info.ModTime())
					seg := RecordingSegment{
						Name:       name,
						Path:       path,
						StreamName: streamName,
						Date:       dateStr,
						StartTime:  startTime,
						Size:       info.Size(),
						ModTime:    info.ModTime(),
					}
					k := dayKey{stream: streamName, date: dateStr}
					groups[k] = append(groups[k], seg)
				}
			}
		}
		return nil
	})

	days := make([]RecordingDay, 0, len(groups))
	for k, segs := range groups {
		sort.Slice(segs, func(i, j int) bool {
			if !segs[i].StartTime.Equal(segs[j].StartTime) {
				return segs[i].StartTime.Before(segs[j].StartTime)
			}
			return segs[i].Name < segs[j].Name
		})
		var totalSize int64
		for _, s := range segs {
			totalSize += s.Size
		}
		days = append(days, RecordingDay{
			StreamName:   k.stream,
			Date:         k.date,
			SegmentCount: len(segs),
			TotalSize:    totalSize,
			Segments:     segs,
		})
	}

	sort.Slice(days, func(i, j int) bool {
		if days[i].Date != days[j].Date {
			return days[i].Date > days[j].Date
		}
		return days[i].StreamName < days[j].StreamName
	})
	return days
}

func parseRecordingLocation(root, fullPath, name string, modTime time.Time) (streamName, dateStr string, startTime time.Time) {
	rel, err := filepath.Rel(root, fullPath)
	if err == nil {
		parts := strings.Split(filepath.ToSlash(rel), "/")
		switch {
		case len(parts) >= 3:
			streamName = parts[0]
			if _, perr := time.Parse("2006-01-02", parts[1]); perr == nil {
				dateStr = parts[1]
			}
		case len(parts) == 2:
			streamName = parts[0]
		}
	}

	stem := strings.TrimSuffix(name, filepath.Ext(name))
	if m := segFilenameTimeRe.FindStringSubmatch(stem); len(m) == 3 {
		if parsed, perr := time.ParseInLocation("2006-01-02_15-04-05", m[1]+"_"+m[2], time.Local); perr == nil {
			startTime = parsed
			if dateStr == "" {
				dateStr = m[1]
			}
			if streamName == "" {
				prefix := strings.TrimSuffix(stem, m[0])
				if prefix != "" {
					streamName = prefix
				}
			}
		}
	}

	if startTime.IsZero() {
		startTime = modTime
	}
	if dateStr == "" {
		dateStr = startTime.Format("2006-01-02")
	}
	if streamName == "" {
		streamName = "stream"
	}
	return streamName, dateStr, startTime
}

// ProbeDayDurations fills Duration for each segment using ffprobe (with caching).
// If ffprobe is unavailable or fails for a segment, it falls back to a safe positive estimate.
func ProbeDayDurations(ctx context.Context, ffprobePath string, segments []RecordingSegment, cache *DurationCache) []RecordingSegment {
	out := make([]RecordingSegment, len(segments))
	copy(out, segments)

	for i := range out {
		if ctx.Err() != nil {
			break
		}
		if d, ok := cache.get(out[i]); ok {
			out[i].Duration = d
			continue
		}
		if ffprobePath != "" {
			if d := probeSegmentDuration(ctx, ffprobePath, out[i].Path); d > 0 {
				out[i].Duration = d
				cache.set(out[i], d)
				continue
			}
		}
		// Fallback estimate if ffprobe is missing or file lacks container duration.
		if d := out[i].ModTime.Sub(out[i].StartTime); d > 2*time.Second && d <= 24*time.Hour {
			out[i].Duration = d
		} else {
			out[i].Duration = time.Second
		}
	}
	return out
}

func probeSegmentDuration(ctx context.Context, ffprobePath, path string) time.Duration {
	c, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		c,
		ffprobePath,
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		path,
	)
	hideCmdWindow(cmd)
	raw, err := cmd.Output()
	if err != nil {
		return 0
	}
	sec, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
	if err != nil || sec <= 0 {
		return 0
	}
	return time.Duration(sec * float64(time.Second))
}

// DayPlaybackState is an immutable snapshot of DayPlayer progress for UI binding.
type DayPlaybackState struct {
	Playing        bool
	Paused         bool
	Speed          float64
	SegmentIndex   int
	SegmentCount   int
	SegmentOffset  time.Duration
	GlobalPosition time.Duration
	TotalDuration  time.Duration
	Width          int
	Height         int
	ActiveSegment  RecordingSegment
	EndOfDay       bool
}

// DayPlayer decodes a day's ordered RecordingSegments sequentially into a zero-copy FrameMailbox,
// supporting continuous cross-segment playback, global timeline seeking, pause/resume, and speed control.
type DayPlayer struct {
	mailbox  *FrameMailbox
	logger   *applog.Logger
	onChange func(DayPlaybackState)

	mu         sync.Mutex
	baseCtx    context.Context
	ffmpegPath string
	segments   []RecordingSegment
	segStarts  []time.Duration
	totalDur   time.Duration
	playing    bool
	paused     bool
	speed      float64
	segIdx     int
	segOffset  time.Duration
	width      int
	height     int
	endOfDay   bool

	cancel  context.CancelFunc
	done    chan struct{}
	pauseCh chan struct{}

	// Coalescing live-scrub worker (inspired by tiny-cut's scrubWorker).
	scrubMu         sync.Mutex
	scrubCond       *sync.Cond
	scrubStarted    bool
	scrubClosed     bool
	scrubPending    bool
	scrubFFmpeg     string
	scrubPath       string
	scrubOffset     time.Duration
	scrubSeq        atomic.Uint64
	scrubProcCancel context.CancelFunc
	scrubWG         sync.WaitGroup
}

func NewDayPlayer(mailbox *FrameMailbox, logger *applog.Logger, onChange func(DayPlaybackState)) *DayPlayer {
	p := &DayPlayer{
		mailbox:  mailbox,
		logger:   logger,
		onChange: onChange,
		baseCtx:  context.Background(),
		speed:    1.0,
		pauseCh:  make(chan struct{}, 1),
	}
	p.scrubCond = sync.NewCond(&p.scrubMu)
	return p
}

func (p *DayPlayer) Mailbox() *FrameMailbox {
	return p.mailbox
}

func (p *DayPlayer) State() DayPlaybackState {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.snapshotLocked()
}

func (p *DayPlayer) snapshotLocked() DayPlaybackState {
	var globalPos time.Duration
	if p.segIdx >= 0 && p.segIdx < len(p.segStarts) {
		globalPos = p.segStarts[p.segIdx] + p.segOffset
	}
	if p.totalDur > 0 && globalPos > p.totalDur {
		globalPos = p.totalDur
	}
	var active RecordingSegment
	if p.segIdx >= 0 && p.segIdx < len(p.segments) {
		active = p.segments[p.segIdx]
	}
	return DayPlaybackState{
		Playing:        p.playing,
		Paused:         p.paused,
		Speed:          p.speed,
		SegmentIndex:   p.segIdx,
		SegmentCount:   len(p.segments),
		SegmentOffset:  p.segOffset,
		GlobalPosition: globalPos,
		TotalDuration:  p.totalDur,
		Width:          p.width,
		Height:         p.height,
		ActiveSegment:  active,
		EndOfDay:       p.endOfDay,
	}
}

func (p *DayPlayer) emitChange() {
	if p.onChange == nil {
		return
	}
	p.onChange(p.State())
}

// LoadDay replaces the active playlist and optionally starts playback from segment 0.
func (p *DayPlayer) LoadDay(ctx context.Context, ffmpegPath string, segments []RecordingSegment, autoPlay bool) {
	p.Stop()

	starts, total := computeSegmentOffsets(segments)

	p.mu.Lock()
	p.baseCtx = ctx
	p.ffmpegPath = ffmpegPath
	p.segments = append([]RecordingSegment(nil), segments...)
	p.segStarts = starts
	p.totalDur = total
	p.segIdx = 0
	p.segOffset = 0
	p.paused = false
	p.endOfDay = false
	p.mu.Unlock()

	p.emitChange()
	if autoPlay && len(segments) > 0 && ffmpegPath != "" {
		p.startAt(ctx, 0, 0)
	}
}

func computeSegmentOffsets(segments []RecordingSegment) ([]time.Duration, time.Duration) {
	starts := make([]time.Duration, len(segments))
	var acc time.Duration
	for i, s := range segments {
		starts[i] = acc
		dur := s.Duration
		if dur <= 0 {
			dur = time.Second
		}
		acc += dur
	}
	return starts, acc
}

// MapGlobalOffset maps a day-wide timeline position to (segmentIndex, segmentOffset).
func MapGlobalOffset(segments []RecordingSegment, globalPos time.Duration) (int, time.Duration) {
	if len(segments) == 0 {
		return 0, 0
	}
	if globalPos <= 0 {
		return 0, 0
	}
	var acc time.Duration
	for i, seg := range segments {
		dur := seg.Duration
		if dur <= 0 {
			dur = time.Second
		}
		if globalPos < acc+dur || i == len(segments)-1 {
			off := min(max(globalPos-acc, 0), dur)
			return i, off
		}
		acc += dur
	}
	return len(segments) - 1, 0
}

func (p *DayPlayer) TogglePlayPause() {
	p.mu.Lock()
	hasSegs := len(p.segments) > 0
	ffmpegPath := p.ffmpegPath
	playing := p.playing
	paused := p.paused
	endOfDay := p.endOfDay
	idx := p.segIdx
	off := p.segOffset
	p.mu.Unlock()

	if !hasSegs || ffmpegPath == "" {
		return
	}
	if !playing {
		if endOfDay {
			p.startAt(p.currentBaseCtx(), 0, 0)
		} else {
			p.startAt(p.currentBaseCtx(), idx, off)
		}
		return
	}
	p.mu.Lock()
	p.paused = !paused
	p.mu.Unlock()
	select {
	case p.pauseCh <- struct{}{}:
	default:
	}
	p.emitChange()
}

func (p *DayPlayer) SetSpeed(speed float64) {
	if speed <= 0 {
		speed = 1.0
	}
	p.mu.Lock()
	p.speed = speed
	p.mu.Unlock()
	p.emitChange()
}

// ScrubPreview pauses continuous playback and coalesces rapid pointer-drag scrub
// requests into throttled single-frame keyframe decodes so the preview updates live.
func (p *DayPlayer) ScrubPreview(globalPos time.Duration) {
	p.mu.Lock()
	segs := append([]RecordingSegment(nil), p.segments...)
	ffmpegPath := p.ffmpegPath
	wasPlaying := p.playing
	p.mu.Unlock()

	if len(segs) == 0 {
		return
	}
	idx, off := MapGlobalOffset(segs, globalPos)

	if wasPlaying {
		p.stopPlaybackOnly()
	}

	p.mu.Lock()
	p.segIdx = idx
	p.segOffset = off
	p.playing = false
	p.paused = false
	p.endOfDay = false
	p.mu.Unlock()
	p.emitChange()

	if ffmpegPath == "" {
		return
	}
	p.enqueueScrub(ffmpegPath, segs[idx].Path, off)
}

func (p *DayPlayer) Seek(globalPos time.Duration) {
	p.cancelPendingScrub()

	p.mu.Lock()
	segs := append([]RecordingSegment(nil), p.segments...)
	ffmpegPath := p.ffmpegPath
	p.mu.Unlock()

	if len(segs) == 0 || ffmpegPath == "" {
		return
	}
	idx, off := MapGlobalOffset(segs, globalPos)
	p.startAt(p.currentBaseCtx(), idx, off)
}

func (p *DayPlayer) SelectSegment(idx int) {
	p.mu.Lock()
	n := len(p.segments)
	ffmpegPath := p.ffmpegPath
	p.mu.Unlock()

	if n == 0 || ffmpegPath == "" {
		return
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= n {
		idx = n - 1
	}
	p.startAt(p.currentBaseCtx(), idx, 0)
}

func (p *DayPlayer) currentBaseCtx() context.Context {
	p.mu.Lock()
	base := p.baseCtx
	p.mu.Unlock()
	return base
}

func (p *DayPlayer) stopPlaybackOnly() {
	p.mu.Lock()
	cancel := p.cancel
	done := p.done
	p.cancel = nil
	p.done = nil
	p.playing = false
	p.paused = false
	p.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (p *DayPlayer) Stop() {
	p.cancelPendingScrub()
	p.stopPlaybackOnly()
	if p.mailbox != nil {
		p.mailbox.Release()
	}
}

const scrubThrottleInterval = 40 * time.Millisecond

func (p *DayPlayer) cancelPendingScrub() {
	p.scrubSeq.Add(1)
	p.scrubMu.Lock()
	p.scrubPending = false
	cancel := p.scrubProcCancel
	p.scrubMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (p *DayPlayer) enqueueScrub(ffmpegPath, path string, offset time.Duration) {
	p.scrubMu.Lock()
	if p.scrubClosed {
		p.scrubMu.Unlock()
		return
	}
	if !p.scrubStarted {
		p.scrubStarted = true
		p.scrubWG.Add(1)
		go p.runScrubWorker()
	}
	// Coalesce into the single pending slot without killing an in-flight decode,
	// so continuous drags render live frames smoothly instead of aborting every 16ms.
	p.scrubFFmpeg = ffmpegPath
	p.scrubPath = path
	p.scrubOffset = max(offset, 0)
	p.scrubPending = true
	p.scrubCond.Signal()
	p.scrubMu.Unlock()
}

func (p *DayPlayer) runScrubWorker() {
	defer p.scrubWG.Done()
	var lastDecode time.Time

	for {
		p.scrubMu.Lock()
		for !p.scrubPending && !p.scrubClosed {
			p.scrubCond.Wait()
		}
		if p.scrubClosed {
			p.scrubMu.Unlock()
			return
		}
		ffmpegPath := p.scrubFFmpeg
		path := p.scrubPath
		offset := p.scrubOffset
		p.scrubPending = false
		gen := p.scrubSeq.Load()
		p.scrubMu.Unlock()

		if !lastDecode.IsZero() {
			if wait := scrubThrottleInterval - time.Since(lastDecode); wait > 0 {
				time.Sleep(wait)
				// Re-read the latest coalesced target after throttle sleep.
				p.scrubMu.Lock()
				if p.scrubClosed {
					p.scrubMu.Unlock()
					return
				}
				if p.scrubPending {
					ffmpegPath = p.scrubFFmpeg
					path = p.scrubPath
					offset = p.scrubOffset
					p.scrubPending = false
				}
				p.scrubMu.Unlock()
				if p.scrubSeq.Load() != gen {
					continue
				}
			}
		}

		lastDecode = time.Now()
		p.decodeSingleScrubFrame(ffmpegPath, path, offset, gen)
	}
}

func buildScrubArgs(path string, offset time.Duration, maxHeight int) []string {
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-nostdin",
		"-noaccurate_seek",
		"-threads", "2",
	}
	if offset > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.3f", offset.Seconds()))
	}
	args = append(args, "-i", path, "-an", "-sn", "-dn", "-frames:v", "1")
	if maxHeight > 0 {
		args = append(args, "-vf", fmt.Sprintf("scale=-2:'min(ih,%d)'", maxHeight))
	}
	args = append(args, "-pix_fmt", "yuv420p", "-f", "yuv4mpegpipe", "pipe:1")
	return args
}

func (p *DayPlayer) decodeSingleScrubFrame(ffmpegPath, path string, offset time.Duration, gen uint64) {
	if p.scrubSeq.Load() != gen {
		return
	}
	ctx, cancel := context.WithTimeout(p.currentBaseCtx(), 3*time.Second)
	p.scrubMu.Lock()
	p.scrubProcCancel = cancel
	p.scrubMu.Unlock()
	defer func() {
		cancel()
		p.scrubMu.Lock()
		p.scrubProcCancel = nil
		p.scrubMu.Unlock()
	}()

	cmd := exec.CommandContext(ctx, ffmpegPath, buildScrubArgs(path, offset, 720)...)
	hideCmdWindow(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	if err := cmd.Start(); err != nil {
		return
	}

	br := bufio.NewReaderSize(stdout, 64*1024)
	hdrLine, err := br.ReadString('\n')
	if err == nil && p.scrubSeq.Load() == gen {
		if hdr, herr := ParseY4MHeader(strings.TrimSpace(hdrLine)); herr == nil {
			frameLine, ferr := br.ReadString('\n')
			if ferr == nil && strings.HasPrefix(frameLine, "FRAME") && p.scrubSeq.Load() == gen {
				cw, ch := (hdr.Width+1)/2, (hdr.Height+1)/2
				total := hdr.Width*hdr.Height + 2*cw*ch
				if p.mailbox != nil && p.mailbox.PushY4MFrame(br, hdr, total) == nil {
					p.mu.Lock()
					p.width = hdr.Width
					p.height = hdr.Height
					p.mu.Unlock()
					p.emitChange()
				}
			}
		}
	}

	cancel()
	_ = cmd.Wait()
}

func (p *DayPlayer) startAt(base context.Context, segIdx int, segOffset time.Duration) {
	p.Stop()

	p.mu.Lock()
	if len(p.segments) == 0 || p.ffmpegPath == "" {
		p.mu.Unlock()
		return
	}
	if segIdx < 0 {
		segIdx = 0
	}
	if segIdx >= len(p.segments) {
		segIdx = len(p.segments) - 1
	}
	p.segIdx = segIdx
	p.segOffset = segOffset
	p.playing = true
	p.paused = false
	p.endOfDay = false

	ctx, cancel := context.WithCancel(base)
	done := make(chan struct{})
	p.cancel = cancel
	p.done = done
	ffmpegPath := p.ffmpegPath
	p.mu.Unlock()

	p.emitChange()
	go p.runLoop(ctx, done, ffmpegPath, segIdx, segOffset)
}

func (p *DayPlayer) runLoop(ctx context.Context, done chan struct{}, ffmpegPath string, startIdx int, startOffset time.Duration) {
	defer close(done)

	idx := startIdx
	offset := startOffset

	for {
		if ctx.Err() != nil {
			return
		}
		p.mu.Lock()
		if idx >= len(p.segments) {
			p.playing = false
			p.paused = false
			p.endOfDay = true
			p.mu.Unlock()
			p.emitChange()
			return
		}
		seg := p.segments[idx]
		p.segIdx = idx
		p.segOffset = offset
		p.mu.Unlock()
		p.emitChange()

		if err := p.playSegment(ctx, ffmpegPath, seg, offset); err != nil {
			if ctx.Err() != nil {
				return
			}
			if p.logger != nil {
				p.logger.Warnf("day replay segment %s error: %v", seg.Name, err)
			}
		}

		idx++
		offset = 0
	}
}

func buildReplayArgs(path string, offset time.Duration, maxHeight int) []string {
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-nostdin",
	}
	if offset > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.3f", offset.Seconds()))
	}
	args = append(args, "-i", path, "-an")
	if maxHeight > 0 {
		args = append(args, "-vf", fmt.Sprintf("scale=-2:'min(ih,%d)'", maxHeight))
	}
	args = append(args, "-pix_fmt", "yuv420p", "-f", "yuv4mpegpipe", "pipe:1")
	return args
}

func (p *DayPlayer) playSegment(ctx context.Context, ffmpegPath string, seg RecordingSegment, offset time.Duration) error {
	procCtx, procCancel := context.WithCancel(ctx)
	defer procCancel()

	cmd := exec.CommandContext(procCtx, ffmpegPath, buildReplayArgs(seg.Path, offset, 720)...)
	hideCmdWindow(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	readErr := p.readAndPaceY4M(ctx, stdout, offset)
	procCancel()
	waitErr := cmd.Wait()
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		return readErr
	}
	return waitErr
}

func (p *DayPlayer) readAndPaceY4M(ctx context.Context, r io.Reader, baseOffset time.Duration) error {
	br := bufio.NewReaderSize(r, 64*1024)
	hdrLine, err := br.ReadString('\n')
	if err != nil {
		return err
	}
	hdr, err := ParseY4MHeader(strings.TrimSpace(hdrLine))
	if err != nil {
		return err
	}

	fps := hdr.FPS
	if fps <= 0 || fps > 240 {
		fps = 25.0
	}
	frameDur := time.Duration(float64(time.Second) / fps)
	cw, ch := (hdr.Width+1)/2, (hdr.Height+1)/2
	total := hdr.Width*hdr.Height + 2*cw*ch

	var frameCount int64
	lastTick := time.Now()
	lastEmit := time.Time{}

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !p.waitIfPaused(ctx) {
			return ctx.Err()
		}

		frameLine, err := br.ReadString('\n')
		if err != nil {
			return err
		}
		if !strings.HasPrefix(frameLine, "FRAME") {
			return fmt.Errorf("y4m: expected FRAME header, got %q", strings.TrimSpace(frameLine))
		}

		if p.mailbox != nil {
			if err := p.mailbox.PushY4MFrame(br, hdr, total); err != nil {
				return err
			}
		} else {
			if _, err := io.CopyN(io.Discard, br, int64(total)); err != nil {
				return err
			}
		}

		frameCount++
		curOffset := baseOffset + time.Duration(frameCount)*frameDur
		p.mu.Lock()
		p.width = hdr.Width
		p.height = hdr.Height
		p.segOffset = curOffset
		spd := p.speed
		p.mu.Unlock()

		now := time.Now()
		if lastEmit.IsZero() || now.Sub(lastEmit) >= 250*time.Millisecond {
			lastEmit = now
			p.emitChange()
		}

		if spd <= 0 {
			spd = 1.0
		}
		targetDelay := time.Duration(float64(frameDur) / spd)
		elapsed := now.Sub(lastTick)
		if sleep := targetDelay - elapsed; sleep > 0 {
			timer := time.NewTimer(sleep)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
			lastTick = time.Now()
		} else {
			lastTick = now
		}
	}
}

func (p *DayPlayer) waitIfPaused(ctx context.Context) bool {
	for {
		p.mu.Lock()
		paused := p.paused
		p.mu.Unlock()
		if !paused {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-p.pauseCh:
		}
	}
}
