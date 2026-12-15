package main

import (
	"flag"
	"fmt"
	"runtime/debug"

	"tiny-rtsp/internal/app"
)

func main() {
	showVersion := flag.Bool("version", false, "print application version and exit")
	waitPID := flag.Int("wait-pid", 0, "wait for previous process PID to exit during self-update")
	cleanupOld := flag.String("cleanup-old", "", "remove previous backup executable after self-update")
	flag.Parse()

	// --version is handled before any window, tray, or single-instance setup so
	// `ctl quality --stage version` and the self-updater can verify VERSION.
	if *showVersion {
		fmt.Printf("tiny-rtsp v%s\n", app.Version)
		return
	}

	app.HandleUpdateHandoff(*waitPID, *cleanupOld)

	// Keep Go runtime heap ultra-compact for 24/7 background operation.
	debug.SetGCPercent(50)
	debug.SetMemoryLimit(64 << 20) // 64 MiB soft cap

	app.Run()
}
