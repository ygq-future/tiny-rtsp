package applog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestRotatingWriterBoundsAndConcurrency(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "tiny-rtsp.log")

	w, err := NewRotatingWriter(logPath, 512, 2)
	if err != nil {
		t.Fatalf("NewRotatingWriter: %v", err)
	}
	defer func() { _ = w.Close() }()

	var wg sync.WaitGroup
	for g := range 4 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 40 {
				line := fmt.Sprintf("goroutine=%d seq=%02d payload=0123456789abcdef\n", id, i)
				if _, err := w.Write([]byte(line)); err != nil {
					t.Errorf("Write failed: %v", err)
				}
			}
		}(g)
	}
	wg.Wait()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) > 3 { // active + 2 backups
		t.Fatalf("expected at most 3 files, got %d", len(entries))
	}

	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			t.Fatalf("Info(%s): %v", e.Name(), err)
		}
		if info.Size() > 512 {
			t.Fatalf("file %s exceeded maxBytes: %d > 512", e.Name(), info.Size())
		}
		if !strings.HasPrefix(e.Name(), "tiny-rtsp.log") {
			t.Fatalf("unexpected file %s", e.Name())
		}
	}

	if _, err := os.Stat(filepath.Join(dir, "tiny-rtsp.log.3")); !os.IsNotExist(err) {
		t.Fatalf("expected .3 backup to be deleted, stat err=%v", err)
	}
}
