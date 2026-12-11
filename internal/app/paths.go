package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const appDirName = "tiny-rtsp"

// Paths holds resolved configuration, log, binary, and default recording directories.
type Paths struct {
	ExeDir       string
	DataDir      string
	SettingsFile string
	LogFile      string
	BinDir       string
	Recordings   string
	Portable     bool
}

// ResolvePaths locates data and recording directories, honoring portable mode
// when an empty "portable" file sits beside the executable.
func ResolvePaths() Paths {
	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	if exeDir == "" || exeDir == "." {
		exeDir, _ = os.Getwd()
	}

	portable := false
	if exeDir != "" {
		if info, err := os.Stat(filepath.Join(exeDir, "portable")); err == nil && !info.IsDir() {
			portable = true
		}
	}

	var dataDir string
	if portable {
		dataDir = filepath.Join(exeDir, "data")
	} else {
		cfgDir, err := os.UserConfigDir()
		if err != nil || strings.TrimSpace(cfgDir) == "" {
			home, _ := os.UserHomeDir()
			if home == "" {
				home = os.TempDir()
			}
			cfgDir = filepath.Join(home, ".config")
		}
		dataDir = filepath.Join(cfgDir, appDirName)
	}

	recordingsDir := defaultRecordingsDir(portable, dataDir)

	return Paths{
		ExeDir:       exeDir,
		DataDir:      dataDir,
		SettingsFile: filepath.Join(dataDir, "settings.json"),
		LogFile:      filepath.Join(dataDir, "logs", "tiny-rtsp.log"),
		BinDir:       filepath.Join(dataDir, "bin"),
		Recordings:   recordingsDir,
		Portable:     portable,
	}
}

func defaultRecordingsDir(portable bool, dataDir string) string {
	if portable {
		return filepath.Join(dataDir, "recordings")
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(dataDir, "recordings")
	}
	if runtime.GOOS == "darwin" {
		movies := filepath.Join(home, "Movies")
		if info, err := os.Stat(movies); err == nil && info.IsDir() {
			return filepath.Join(movies, "TinyRTSP")
		}
	}
	videos := filepath.Join(home, "Videos")
	if info, err := os.Stat(videos); err == nil && info.IsDir() {
		return filepath.Join(videos, "TinyRTSP")
	}
	return filepath.Join(dataDir, "recordings")
}
