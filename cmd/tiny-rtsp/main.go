package main

import (
	"fmt"
	"os"
	"runtime/debug"

	"tiny-rtsp/internal/app"
)

func main() {
	// --version is handled before any window, tray, or single-instance setup so
	// `ctl quality --stage version` can verify the ldflags-injected VERSION.
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-version") {
		fmt.Printf("tiny-rtsp v%s\n", app.Version)
		return
	}

	// Keep Go runtime heap ultra-compact for 24/7 background operation.
	debug.SetGCPercent(50)
	debug.SetMemoryLimit(64 << 20) // 64 MiB soft cap

	app.Run()
}
