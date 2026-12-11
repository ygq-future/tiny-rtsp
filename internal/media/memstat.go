package media

import (
	"os"
	"runtime"
	"strconv"
	"strings"
)

// ReadMemoryUsage returns current process RSS bytes (on Linux via /proc/self/statm,
// falling back to Go HeapSys elsewhere) and current Go heap in-use bytes.
func ReadMemoryUsage() (rssBytes, heapBytes uint64) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	heapBytes = ms.HeapInuse

	if runtime.GOOS == "linux" {
		if data, err := os.ReadFile("/proc/self/statm"); err == nil {
			fields := strings.Fields(string(data))
			if len(fields) >= 2 {
				if pages, err := strconv.ParseUint(fields[1], 10, 64); err == nil {
					rssBytes = pages * uint64(os.Getpagesize())
					return rssBytes, heapBytes
				}
			}
		}
	}

	rssBytes = ms.Sys
	return rssBytes, heapBytes
}
