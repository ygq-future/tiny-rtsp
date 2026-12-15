package media

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

type Y4MHeader struct {
	Width     int
	Height    int
	FullRange bool
	FPS       float64
}

// ParseY4MHeader parses a single YUV4MPEG2 stream header line (without trailing newline).
func ParseY4MHeader(line string) (Y4MHeader, error) {
	fields := strings.Fields(line)
	if len(fields) == 0 || fields[0] != "YUV4MPEG2" {
		return Y4MHeader{}, fmt.Errorf("y4m: invalid magic %q", line)
	}
	var hdr Y4MHeader
	for _, f := range fields[1:] {
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case 'W':
			v, err := strconv.Atoi(f[1:])
			if err == nil {
				hdr.Width = v
			}
		case 'H':
			v, err := strconv.Atoi(f[1:])
			if err == nil {
				hdr.Height = v
			}
		case 'C':
			cs := f[1:]
			if cs == "420jpeg" {
				hdr.FullRange = true
			}
			if !strings.HasPrefix(cs, "420") {
				return Y4MHeader{}, fmt.Errorf("y4m: unsupported chroma %q", cs)
			}
		case 'F':
			if numStr, denStr, ok := strings.Cut(f[1:], ":"); ok {
				num, err1 := strconv.ParseFloat(numStr, 64)
				den, err2 := strconv.ParseFloat(denStr, 64)
				if err1 == nil && err2 == nil && num > 0 && den > 0 {
					hdr.FPS = num / den
				}
			}
		}
	}
	if hdr.Width <= 0 || hdr.Height <= 0 {
		return Y4MHeader{}, fmt.Errorf("y4m: invalid dimensions %dx%d", hdr.Width, hdr.Height)
	}
	return hdr, nil
}

// FrameMailbox is a zero-allocation triple-buffer handoff from the background Y4M
// decoder goroutine to the MyGo UI main thread.
type FrameMailbox struct {
	mu            sync.Mutex
	bufs          [3][]byte
	dims          [3][2]int
	fullRange     [3]bool
	writeIdx      int
	readyIdx      int
	displayIdx    int
	hasReady      bool
	postScheduled bool
	onNotify      func()
	frameBytes    int
}

// NewFrameMailbox creates a triple-buffer mailbox. onNotify is invoked (at most once per
// pending frame batch) when a new decoded frame is ready for UI consumption.
func NewFrameMailbox(onNotify func()) *FrameMailbox {
	return &FrameMailbox{
		writeIdx:   0,
		readyIdx:   1,
		displayIdx: 2,
		onNotify:   onNotify,
	}
}

// SetNotify updates the UI notification callback.
func (m *FrameMailbox) SetNotify(fn func()) {
	m.mu.Lock()
	m.onNotify = fn
	m.mu.Unlock()
}

// ReadY4MStream continuously reads YUV4MPEG2 frames from r into the triple buffer
// until EOF or error. onFrame is called after each completed frame.
func (m *FrameMailbox) ReadY4MStream(r io.Reader, onFrame func(w, h int)) error {
	br := bufio.NewReaderSize(r, 64*1024)
	hdrLine, err := br.ReadString('\n')
	if err != nil {
		return err
	}
	hdr, err := ParseY4MHeader(strings.TrimSpace(hdrLine))
	if err != nil {
		return err
	}

	cw, ch := (hdr.Width+1)/2, (hdr.Height+1)/2
	total := hdr.Width*hdr.Height + 2*cw*ch

	for {
		frameLine, err := br.ReadString('\n')
		if err != nil {
			return err
		}
		if !strings.HasPrefix(frameLine, "FRAME") {
			return fmt.Errorf("y4m: expected FRAME header, got %q", strings.TrimSpace(frameLine))
		}

		if err := m.PushY4MFrame(br, hdr, total); err != nil {
			return err
		}
		if onFrame != nil {
			onFrame(hdr.Width, hdr.Height)
		}
	}
}

// PushY4MFrame reads one raw I420 frame payload of length total from r into the
// triple-buffer mailbox and invokes onNotify once if no UI notification is pending.
func (m *FrameMailbox) PushY4MFrame(r io.Reader, hdr Y4MHeader, total int) error {
	m.mu.Lock()
	wIdx := m.writeIdx
	if cap(m.bufs[wIdx]) < total {
		m.bufs[wIdx] = make([]byte, total)
	} else {
		m.bufs[wIdx] = m.bufs[wIdx][:total]
	}
	dst := m.bufs[wIdx]
	m.mu.Unlock()

	if _, err := io.ReadFull(r, dst); err != nil {
		return err
	}

	var notify func()
	m.mu.Lock()
	if len(m.bufs[m.writeIdx]) == total {
		m.dims[m.writeIdx] = [2]int{hdr.Width, hdr.Height}
		m.fullRange[m.writeIdx] = hdr.FullRange
		m.frameBytes = total
		m.writeIdx, m.readyIdx = m.readyIdx, m.writeIdx
		m.hasReady = true
		if !m.postScheduled && m.onNotify != nil {
			m.postScheduled = true
			notify = m.onNotify
		}
	}
	m.mu.Unlock()

	if notify != nil {
		notify()
	}
	return nil
}

// ConsumeDisplay MUST be called on the UI main thread. It swaps the latest ready buffer
// into the display slot and returns a zero-copy ui.YUVImage backed by the display slot.
func (m *FrameMailbox) ConsumeDisplay() (*ui.YUVImage, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.postScheduled = false
	if !m.hasReady {
		return nil, false
	}
	m.displayIdx, m.readyIdx = m.readyIdx, m.displayIdx
	m.hasReady = false

	idx := m.displayIdx
	w, h := m.dims[idx][0], m.dims[idx][1]
	full := m.fullRange[idx]
	buf := m.bufs[idx]

	cw, ch := (w+1)/2, (h+1)/2
	yLen := w * h
	uvLen := cw * ch
	if w <= 0 || h <= 0 || len(buf) < yLen+2*uvLen {
		return nil, false
	}

	return &ui.YUVImage{
		Format: ui.I420,
		Width:  w,
		Height: h,
		Planes: [3][]byte{
			buf[:yLen],
			buf[yLen : yLen+uvLen],
			buf[yLen+uvLen : yLen+2*uvLen],
		},
		Strides:   [3]int{w, cw, cw},
		Matrix:    ui.BT709,
		FullRange: full,
	}, true
}

// PushTestFrame injects a single I420 frame directly (primarily for unit/UI tests).
func (m *FrameMailbox) PushTestFrame(w, h int, yuv []byte) {
	cw, ch := (w+1)/2, (h+1)/2
	total := w*h + 2*cw*ch
	if len(yuv) < total {
		return
	}
	var notify func()
	m.mu.Lock()
	if cap(m.bufs[m.writeIdx]) < total {
		m.bufs[m.writeIdx] = make([]byte, total)
	} else {
		m.bufs[m.writeIdx] = m.bufs[m.writeIdx][:total]
	}
	copy(m.bufs[m.writeIdx], yuv[:total])
	m.dims[m.writeIdx] = [2]int{w, h}
	m.fullRange[m.writeIdx] = false
	m.writeIdx, m.readyIdx = m.readyIdx, m.writeIdx
	m.hasReady = true
	if !m.postScheduled && m.onNotify != nil {
		m.postScheduled = true
		notify = m.onNotify
	}
	m.mu.Unlock()
	if notify != nil {
		notify()
	}
}

// SnapshotPNG saves the most recently displayed (or ready) frame as a PNG in dir.
func (m *FrameMailbox) SnapshotPNG(dir string) (string, error) {
	m.mu.Lock()
	idx := m.displayIdx
	if m.dims[idx][0] == 0 && m.hasReady {
		idx = m.readyIdx
	}
	w, h := m.dims[idx][0], m.dims[idx][1]
	buf := m.bufs[idx]
	cw, ch := (w+1)/2, (h+1)/2
	yLen := w * h
	uvLen := cw * ch
	if w <= 0 || h <= 0 || len(buf) < yLen+2*uvLen {
		m.mu.Unlock()
		return "", errors.New("no video frame available for snapshot")
	}
	img := &image.YCbCr{
		Y:              append([]byte(nil), buf[:yLen]...),
		Cb:             append([]byte(nil), buf[yLen:yLen+uvLen]...),
		Cr:             append([]byte(nil), buf[yLen+uvLen:yLen+2*uvLen]...),
		YStride:        w,
		CStride:        cw,
		SubsampleRatio: image.YCbCrSubsampleRatio420,
		Rect:           image.Rect(0, 0, w, h),
	}
	m.mu.Unlock()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("snapshot_%s.png", time.Now().Format("2006-01-02_15-04-05"))
	outPath := filepath.Join(dir, name)
	f, err := os.Create(outPath)
	if err != nil {
		return "", err
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		_ = os.Remove(outPath)
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return outPath, nil
}

// Release drops all frame buffer references so Go can return memory to the OS
// while the application is hidden in the background tray.
func (m *FrameMailbox) Release() {
	m.mu.Lock()
	m.bufs = [3][]byte{}
	m.dims = [3][2]int{}
	m.fullRange = [3]bool{}
	m.hasReady = false
	m.postScheduled = false
	m.frameBytes = 0
	m.mu.Unlock()
}
