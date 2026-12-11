package media

import (
	"bytes"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

const (
	tsPacketSize    = 188
	tsSyncByte      = 0x47
	patPID          = uint16(0x0000)
	maxSubQueue     = 48
	maxChunkPackets = 32 // 32 * 188 = 6016 bytes per chunk
)

// TSSubscriber receives bounded MPEG-TS packet chunks without blocking ingestion.
type TSSubscriber struct {
	name string
	ch   chan []byte
}

// Ch exposes the read-only MPEG-TS chunk channel (closed when unsubscribed or hub closes).
func (s *TSSubscriber) Ch() <-chan []byte {
	return s.ch
}

// TSHub fans out a single MPEG-TS stream to independent subscribers (Preview, Recorder, Audio)
// while caching PAT/PMT so newly attached subscribers lock on in <200ms.
type TSHub struct {
	mu        sync.RWMutex
	subs      map[*TSSubscriber]struct{}
	closed    bool
	patPacket []byte
	pmtPacket []byte
	pmtPID    uint16

	// Scratch state used only by single ingest goroutine (or guarded by ingestMu).
	ingestMu sync.Mutex
	carry    []byte

	totalBytes    atomic.Uint64
	droppedChunks atomic.Uint64
}

// NewTSHub creates an empty MPEG-TS fan-out hub.
func NewTSHub() *TSHub {
	return &TSHub{
		subs:  make(map[*TSSubscriber]struct{}),
		carry: make([]byte, 0, tsPacketSize*maxChunkPackets),
	}
}

// Subscribe attaches a new subscriber and replays cached [PAT, PMT] packets immediately.
func (h *TSHub) Subscribe(name string) (*TSSubscriber, func()) {
	sub := &TSSubscriber{
		name: name,
		ch:   make(chan []byte, maxSubQueue),
	}

	h.mu.Lock()
	if h.closed {
		close(sub.ch)
		h.mu.Unlock()
		return sub, func() {}
	}
	if len(h.patPacket) == tsPacketSize {
		hdr := make([]byte, 0, tsPacketSize*2)
		hdr = append(hdr, h.patPacket...)
		if len(h.pmtPacket) == tsPacketSize {
			hdr = append(hdr, h.pmtPacket...)
		}
		select {
		case sub.ch <- hdr:
		default:
		}
	}
	h.subs[sub] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	unsub := func() {
		once.Do(func() {
			h.mu.Lock()
			if _, ok := h.subs[sub]; ok {
				delete(h.subs, sub)
				close(sub.ch)
			}
			h.mu.Unlock()
		})
	}
	return sub, unsub
}

// ResetStreamState clears cached PAT/PMT and carry buffer when a new ingest connection starts.
func (h *TSHub) ResetStreamState() {
	h.ingestMu.Lock()
	h.carry = h.carry[:0]
	h.ingestMu.Unlock()

	h.mu.Lock()
	h.patPacket = nil
	h.pmtPacket = nil
	h.pmtPID = 0
	h.mu.Unlock()
}

// Close closes all active subscribers and marks the hub closed.
func (h *TSHub) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	for sub := range h.subs {
		delete(h.subs, sub)
		close(sub.ch)
	}
	h.mu.Unlock()
}

// TotalBytes returns total synchronized TS bytes ingested.
func (h *TSHub) TotalBytes() uint64 {
	return h.totalBytes.Load()
}

// DroppedChunks returns total chunks dropped because a subscriber fell behind.
func (h *TSHub) DroppedChunks() uint64 {
	return h.droppedChunks.Load()
}

// WriteChunk synchronizes data on 188-byte MPEG-TS packet boundaries, updates PAT/PMT cache,
// and performs non-blocking delivery to all current subscribers.
func (h *TSHub) WriteChunk(data []byte) {
	if len(data) == 0 {
		return
	}
	h.ingestMu.Lock()
	defer h.ingestMu.Unlock()

	h.carry = append(h.carry, data...)

	// Synchronize on 0x47 boundaries.
	offset := findTSSyncOffset(h.carry)
	if offset < 0 {
		// Retain tail in case sync byte straddles read boundary.
		if len(h.carry) > tsPacketSize {
			copy(h.carry, h.carry[len(h.carry)-tsPacketSize:])
			h.carry = h.carry[:tsPacketSize]
		}
		return
	}
	if offset > 0 {
		copy(h.carry, h.carry[offset:])
		h.carry = h.carry[:len(h.carry)-offset]
	}

	alignedLen := (len(h.carry) / tsPacketSize) * tsPacketSize
	if alignedLen == 0 {
		return
	}

	aligned := h.carry[:alignedLen]
	for off := 0; off+tsPacketSize <= len(aligned); off += tsPacketSize {
		pkt := aligned[off : off+tsPacketSize]
		if pkt[0] != tsSyncByte {
			// Resync mid-buffer if stream was corrupted.
			next := findTSSyncOffset(aligned[off:])
			if next < 0 {
				alignedLen = off
				break
			}
			// Drop misaligned region by copying remainder after flush.
			alignedLen = off
			break
		}
		h.inspectPacket(pkt)
	}

	if alignedLen > 0 {
		h.totalBytes.Add(uint64(alignedLen))
		// Emit immutable slices of at most maxChunkPackets*188 bytes.
		maxBytes := maxChunkPackets * tsPacketSize
		for start := 0; start < alignedLen; start += maxBytes {
			end := min(start+maxBytes, alignedLen)
			chunk := make([]byte, end-start)
			copy(chunk, h.carry[start:end])
			h.broadcast(chunk)
		}
		rem := len(h.carry) - alignedLen
		if rem > 0 {
			copy(h.carry, h.carry[alignedLen:])
		}
		h.carry = h.carry[:rem]
	}
}

func (h *TSHub) broadcast(chunk []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.closed {
		return
	}
	for sub := range h.subs {
		select {
		case sub.ch <- chunk:
		default:
			h.droppedChunks.Add(1)
		}
	}
}

// PumpReader reads MPEG-TS bytes from r into the hub until EOF or error, invoking onData
// whenever bytes arrive (for watchdog liveness tracking).
func (h *TSHub) PumpReader(r io.Reader, onData func(int)) error {
	buf := make([]byte, 32*1024)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if onData != nil {
				onData(n)
			}
			h.WriteChunk(buf[:n])
		}
		if err != nil {
			return err
		}
	}
}

// PipeSubscriber drains sub.Ch() into w until sub closes or w fails.
func PipeSubscriber(sub *TSSubscriber, w io.WriteCloser, onWrite func(int)) error {
	if w == nil {
		return nil
	}
	defer func() { _ = w.Close() }()
	for chunk := range sub.Ch() {
		if len(chunk) == 0 {
			continue
		}
		if _, err := w.Write(chunk); err != nil {
			return err
		}
		if onWrite != nil {
			onWrite(len(chunk))
		}
	}
	return nil
}

func findTSSyncOffset(buf []byte) int {
	for i := 0; i < len(buf); i++ {
		if buf[i] != tsSyncByte {
			continue
		}
		// If we have enough bytes to check a second packet, confirm it too.
		if i+tsPacketSize < len(buf) {
			if buf[i+tsPacketSize] == tsSyncByte {
				return i
			}
			continue
		}
		return i
	}
	return -1
}

func (h *TSHub) inspectPacket(pkt []byte) {
	if len(pkt) != tsPacketSize || pkt[0] != tsSyncByte {
		return
	}
	pid := ((uint16(pkt[1]) & 0x1F) << 8) | uint16(pkt[2])

	if pid == patPID {
		pmtPID := parsePMTPIDFromPAT(pkt)
		h.mu.Lock()
		if len(h.patPacket) != tsPacketSize {
			h.patPacket = make([]byte, tsPacketSize)
		}
		copy(h.patPacket, pkt)
		if pmtPID != 0 {
			h.pmtPID = pmtPID
		}
		h.mu.Unlock()
		return
	}

	h.mu.RLock()
	knownPMT := h.pmtPID
	h.mu.RUnlock()

	if knownPMT != 0 && pid == knownPMT {
		h.mu.Lock()
		if len(h.pmtPacket) != tsPacketSize {
			h.pmtPacket = make([]byte, tsPacketSize)
		}
		copy(h.pmtPacket, pkt)
		h.mu.Unlock()
	}
}

func parsePMTPIDFromPAT(pkt []byte) uint16 {
	pusi := (pkt[1] & 0x40) != 0
	if !pusi {
		return 0
	}
	afc := (pkt[3] >> 4) & 0x03
	if afc == 0 || afc == 2 {
		return 0 // no payload
	}
	pos := 4
	if afc == 3 {
		if pos >= tsPacketSize {
			return 0
		}
		afLen := int(pkt[pos])
		pos += 1 + afLen
	}
	if pos >= tsPacketSize {
		return 0
	}
	pointerField := int(pkt[pos])
	pos += 1 + pointerField
	// PAT table header: table_id (1), flags+section_length (2), ts_id (2), ver (1), sec_num (1), last_sec_num (1) = 8 bytes
	if pos+8 > tsPacketSize || pkt[pos] != 0x00 {
		return 0
	}
	secLen := int(pkt[pos+1]&0x0F)<<8 | int(pkt[pos+2])
	secEnd := min(pos+3+secLen-4, tsPacketSize) // exclude 4-byte CRC32
	entryPos := pos + 8
	for entryPos+4 <= secEnd {
		progNum := uint16(pkt[entryPos])<<8 | uint16(pkt[entryPos+1])
		pid := (uint16(pkt[entryPos+2])&0x1F)<<8 | uint16(pkt[entryPos+3])
		if progNum != 0 && pid != 0 {
			return pid
		}
		entryPos += 4
	}
	return 0
}

// BitrateTracker computes smoothed bytes-per-second over a sliding 1-second window.
type BitrateTracker struct {
	mu       sync.Mutex
	lastTime time.Time
	lastBytes uint64
	bps      uint64
}

func (b *BitrateTracker) Sample(totalBytes uint64, now time.Time) uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.lastTime.IsZero() {
		b.lastTime = now
		b.lastBytes = totalBytes
		return 0
	}
	dt := now.Sub(b.lastTime).Seconds()
	if dt >= 0.5 {
		delta := uint64(0)
		if totalBytes >= b.lastBytes {
			delta = totalBytes - b.lastBytes
		}
		b.bps = uint64(float64(delta) / dt)
		b.lastTime = now
		b.lastBytes = totalBytes
	}
	return b.bps
}

// HasCachedTables reports whether both PAT and PMT packets have been seen.
func (h *TSHub) HasCachedTables() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return bytes.HasPrefix(h.patPacket, []byte{tsSyncByte}) && bytes.HasPrefix(h.pmtPacket, []byte{tsSyncByte})
}
