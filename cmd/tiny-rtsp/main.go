package main

import (
	"runtime/debug"

	"tiny-rtsp/internal/app"
)

func main() {
	// Keep Go runtime heap ultra-compact for 24/7 background operation.
	debug.SetGCPercent(50)
	debug.SetMemoryLimit(64 << 20) // 64 MiB soft cap

	app.Run()
}
