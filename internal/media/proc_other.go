//go:build !windows

package media

import "os/exec"

func hideCmdWindow(_ *exec.Cmd) {}

func configureBackgroundCmd(_ *exec.Cmd) {}
