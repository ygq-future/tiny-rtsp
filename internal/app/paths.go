package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const appDirName = "tiny-rtsp"

// BuildMode identifies packaging flavor ("standard" vs "portable") and can be
// overridden at link time via -ldflags "-X tiny-rtsp/internal/app.BuildMode=portable".
var BuildMode = "standard"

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

// ResolvePaths locates data and recording directories using the current executable
// directory and linked BuildMode.
func ResolvePaths() Paths {
	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	if exeDir == "" || exeDir == "." {
		exeDir, _ = os.Getwd()
	}
	return ResolvePathsFor(exeDir, BuildMode)
}

// ResolvePathsFor resolves configuration, log, binary, and recording paths for a given
// executable directory and buildMode ("standard" or "portable").
// Portable mode activates when buildMode == "portable" OR a "portable" / "portable.txt"
// marker file sits beside the executable.
func ResolvePathsFor(exeDir, buildMode string) Paths {
	portable := strings.EqualFold(strings.TrimSpace(buildMode), "portable") || hasPortableMarker(exeDir)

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

func hasPortableMarker(exeDir string) bool {
	if strings.TrimSpace(exeDir) == "" {
		return false
	}
	for _, name := range []string{"portable", "portable.txt"} {
		if info, err := os.Stat(filepath.Join(exeDir, name)); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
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
