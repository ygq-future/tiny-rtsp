//go:build !windows

package app

import (
	"os"

	"github.com/egoist/mygo"
)

func openPathInExplorer(path string) {
	info, err := os.Stat(path)
	if err == nil && !info.IsDir() {
		mygo.Shell.ShowItemInFolder(path)
		return
	}
	_ = os.MkdirAll(path, 0o755)
	_ = mygo.Shell.OpenPath(path)
}
