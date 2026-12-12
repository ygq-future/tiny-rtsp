package media

import (
	"bytes"
	"sync"
	"testing"
	"time"
)

func makeTestPATPacket(pmtPID uint16) []byte {
	pkt := make([]byte, tsPacketSize)
	pkt[0] = tsSyncByte
	pkt[1] = 0x40 // PUSI = 1, PID = 0x0000
	pkt[2] = 0x00
	pkt[3] = 0x10 // payload only
	pkt[4] = 0x00 // pointer_field
	pkt[5] = 0x00 // table_id = 0x00 (PAT)
	pkt[6] = 0xB0
	pkt[7] = 13 // section_length = 5 + 4 (program) + 4 (CRC)
	// program_number = 1, pmtPID
	pkt[13] = 0x00
	pkt[14] = 0x01
	pkt[15] = byte(0xE0 | ((pmtPID >> 8) & 0x1F))
	pkt[16] = byte(pmtPID & 0xFF)
	return pkt
}

func makeTestTSPacket(pid uint16, payload byte) []byte {
	pkt := make([]byte, tsPacketSize)
	pkt[0] = tsSyncByte
	pkt[1] = byte((pid >> 8) & 0x1F)
	pkt[2] = byte(pid & 0xFF)
	pkt[3] = 0x10
	for i := 4; i < tsPacketSize; i++ {
		pkt[i] = payload
	}
	return pkt
}

func TestTSHubSyncReplayAndNonBlockingDrop(t *testing.T) {
	hub := NewTSHub()
	defer hub.Close()

	pat := makeTestPATPacket(0x100)
	pmt := makeTestTSPacket(0x100, 0xAA)
	vid := makeTestTSPacket(0x101, 0xBB)

	// Feed garbage prefix + split PAT/PMT across odd chunks to verify 188-byte sync recovery.
	var stream bytes.Buffer
	stream.Write([]byte{0x11, 0x22, 0x33, 0x44, 0x55})
	stream.Write(pat)
	stream.Write(pmt)
	stream.Write(vid)
	raw := stream.Bytes()

	hub.WriteChunk(raw[:50])
	hub.WriteChunk(raw[50:250])
	hub.WriteChunk(raw[250:])

	if !hub.HasCachedTables() {
		t.Fatalf("expected PAT and PMT to be cached after sync recovery")
	}

	// Late subscriber should immediately receive cached PAT+PMT header.
	lateSub, unsubLate := hub.Subscribe("late")
	defer unsubLate()

	select {
	case hdr := <-lateSub.Ch():
		if len(hdr) != tsPacketSize*2 {
			t.Fatalf("expected 376-byte PAT+PMT replay, got %d", len(hdr))
		}
		if !bytes.Equal(hdr[:tsPacketSize], pat) || !bytes.Equal(hdr[tsPacketSize:], pmt) {
			t.Fatalf("replayed PAT/PMT bytes mismatch")
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for PAT+PMT replay")
	}

	// A full slow subscriber queue must drop without blocking ingestion.
	slowSub, unsubSlow := hub.Subscribe("slow")
	defer unsubSlow()
	for i := range maxSubQueue {
		hub.WriteChunk(makeTestTSPacket(0x101, byte(i)))
	}
	if hub.DroppedChunks() == 0 {
		t.Fatalf("expected slow subscriber to trigger non-blocking drops")
	}

	// The fast subscriber receives the replayed PAT+PMT header plus maxSubQueue-1
	// payload chunks; both fit exactly in its bounded queue, so delivery is
	// deterministic regardless of goroutine scheduling.
	fastSub, unsubFast := hub.Subscribe("fast")
	defer unsubFast()

	var wg sync.WaitGroup
	var fastReceived int
	wg.Go(func() {
		for range fastSub.Ch() {
			fastReceived++
		}
	})

	for i := range maxSubQueue - 1 {
		hub.WriteChunk(makeTestTSPacket(0x101, byte(i)))
	}
	unsubFast()
	wg.Wait()

	if got, want := fastReceived, maxSubQueue; got != want {
		t.Fatalf("expected fast subscriber to receive %d chunks, got %d", want, got)
	}
	_ = slowSub
}
