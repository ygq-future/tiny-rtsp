package media

import (
	"context"
	"encoding/binary"
	"io"
	"math"
	"os/exec"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"

	"tiny-rtsp/internal/applog"
)

const (
	audioSampleRate = 48000
	audioChannels   = 2
)

// pcmPipeDecoder implements audio.Decoder reading raw 32-bit little-endian float PCM
// from FFmpeg stdout. It blocks until at least one stereo frame is available or EOF.
type pcmPipeDecoder struct {
	r       io.ReadCloser
	byteBuf []byte
}

func newPCMPipeDecoder(r io.ReadCloser) *pcmPipeDecoder {
	return &pcmPipeDecoder{
		r:       r,
		byteBuf: make([]byte, 2048*audioChannels*4),
	}
}

func (d *pcmPipeDecoder) SampleRate() int { return audioSampleRate }
func (d *pcmPipeDecoder) Channels() int   { return audioChannels }
func (d *pcmPipeDecoder) Len() int64      { return -1 }

func (d *pcmPipeDecoder) SetPosition(int64) error {
	return io.ErrUnexpectedEOF
}

func (d *pcmPipeDecoder) Read(buf []float32) (int, error) {
	if len(buf) < audioChannels {
		return 0, io.EOF
	}
	wantSamples := len(buf) - (len(buf) % audioChannels)
	wantBytes := wantSamples * 4
	if cap(d.byteBuf) < wantBytes {
		d.byteBuf = make([]byte, wantBytes)
	}
	raw := d.byteBuf[:wantBytes]

	// Ensure at least one full stereo frame (8 bytes) so audio.stream doesn't treat n==0 as EOF.
	const frameBytes = audioChannels * 4
	n, err := io.ReadAtLeast(d.r, raw, frameBytes)
	if n > 0 {
		validBytes := n - (n % frameBytes)
		samples := validBytes / 4
		for i := range samples {
			bits := binary.LittleEndian.Uint32(raw[i*4 : i*4+4])
			buf[i] = math.Float32frombits(bits)
		}
		if samples > 0 {
			return samples, nil
		}
	}
	if err == nil {
		return 0, io.EOF
	}
	return 0, err
}

func (d *pcmPipeDecoder) Close() error {
	if d.r != nil {
		return d.r.Close()
	}
	return nil
}

// AudioMonitor plays live decoded audio from the MPEG-TS hub when unmuted and visible.
type AudioMonitor struct {
	hub    *TSHub
	logger *applog.Logger

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	active bool
}

func NewAudioMonitor(hub *TSHub, logger *applog.Logger) *AudioMonitor {
	return &AudioMonitor{
		hub:    hub,
		logger: logger,
	}
}

func (a *AudioMonitor) Start(ffmpegPath string) {
	a.Stop()
	if ffmpegPath == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	a.mu.Lock()
	a.cancel = cancel
	a.done = done
	a.active = true
	a.mu.Unlock()

	go a.runLoop(ctx, done, ffmpegPath)
}

func (a *AudioMonitor) Stop() {
	a.mu.Lock()
	cancel := a.cancel
	done := a.done
	a.cancel = nil
	a.done = nil
	a.active = false
	a.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (a *AudioMonitor) Active() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.active
}

func (a *AudioMonitor) runLoop(ctx context.Context, done chan struct{}, ffmpegPath string) {
	defer close(done)
	for {
		if ctx.Err() != nil {
			return
		}
		_ = a.runOnce(ctx, ffmpegPath)
		if ctx.Err() != nil {
			return
		}
		timer := time.NewTimer(600 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (a *AudioMonitor) runOnce(ctx context.Context, ffmpegPath string) error {
	sub, unsub := a.hub.Subscribe("audio")
	defer unsub()

	procCtx, procCancel := context.WithCancel(ctx)
	defer procCancel()

	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-nostdin",
		"-fflags", "+nobuffer+discardcorrupt",
		"-flags", "low_delay",
		"-probesize", "200000",
		"-analyzeduration", "200000",
		"-f", "mpegts",
		"-i", "pipe:0",
		"-vn",
		"-f", "f32le",
		"-ar", "48000",
		"-ac", "2",
		"pipe:1",
	}
	cmd := exec.CommandContext(procCtx, ffmpegPath, args...)
	configureBackgroundCmd(cmd)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	var pipeWG sync.WaitGroup
	pipeWG.Add(1)
	go func() {
		defer pipeWG.Done()
		_ = PipeSubscriber(sub, stdin, nil)
		if procCtx.Err() == nil {
			procCancel()
		}
	}()

	dec := newPCMPipeDecoder(stdout)
	player := audio.NewPlayer(dec)
	player.SetVolume(1.0).Play()

	// Wait until context cancelled or playback stops (e.g. no audio track in stream).
	ended := make(chan struct{})
	off := player.OnEnd(func() {
		close(ended)
	})

	select {
	case <-procCtx.Done():
	case <-ended:
	}
	off()
	player.Close()
	unsub()
	procCancel()
	pipeWG.Wait()
	return cmd.Wait()
}
