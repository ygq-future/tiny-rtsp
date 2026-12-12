package media

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

type Source string

const (
	SourceNone       Source = ""
	SourcePath       Source = "path"
	SourceExeBin     Source = "exe-bin"
	SourceAppDataBin Source = "appdata-bin"
)

type Binaries struct {
	FFmpeg        string
	FFprobe       string
	FFmpegSource  Source
	FFprobeSource Source
}

func (b Binaries) Ready() bool {
	return b.FFmpeg != ""
}

func ExecutableName(base, goos string) string {
	if goos == "windows" {
		return base + ".exe"
	}
	return base
}

type DiscoverOptions struct {
	ExeDir        string
	AppDataBinDir string
	LookPath      func(string) (string, error)
	Verify        func(string) error
}

// DiscoverBinaries searches for ffmpeg and ffprobe in PATH, <exe-dir>/bin, and <appdata>/bin.
func DiscoverBinaries(opts DiscoverOptions) Binaries {
	lookPath := opts.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	verify := opts.Verify
	if verify == nil {
		verify = verifyExecutable
	}
	ffName := ExecutableName("ffmpeg", runtime.GOOS)
	fpName := ExecutableName("ffprobe", runtime.GOOS)

	ffmpegPath, ffmpegSrc := discoverSingle(ffName, opts.ExeDir, opts.AppDataBinDir, lookPath, verify)
	ffprobePath, ffprobeSrc := discoverSingle(fpName, opts.ExeDir, opts.AppDataBinDir, lookPath, verify)

	return Binaries{
		FFmpeg:        ffmpegPath,
		FFprobe:       ffprobePath,
		FFmpegSource:  ffmpegSrc,
		FFprobeSource: ffprobeSrc,
	}
}

func discoverSingle(name, exeDir, appDataBinDir string, lookPath func(string) (string, error), verify func(string) error) (string, Source) {
	if p, err := lookPath(name); err == nil && p != "" {
		if isRegularFile(p) && verify(p) == nil {
			return p, SourcePath
		}
	}
	if exeDir != "" {
		cand := filepath.Join(exeDir, "bin", name)
		if isRegularFile(cand) && verify(cand) == nil {
			return cand, SourceExeBin
		}
	}
	if appDataBinDir != "" {
		cand := filepath.Join(appDataBinDir, name)
		if isRegularFile(cand) && verify(cand) == nil {
			return cand, SourceAppDataBin
		}
	}
	return "", SourceNone
}

func isRegularFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func verifyExecutable(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-version")
	hideCmdWindow(cmd)
	return cmd.Run()
}

type Capabilities struct {
	Drawtext        bool
	SupportsFPSMode bool
	Encoders        []string
}

// BestEncoder picks the preferred hardware H.264 encoder, falling back to libx264.
func (c Capabilities) BestEncoder(preferCPU bool) string {
	if preferCPU {
		return "libx264"
	}
	for _, enc := range c.Encoders {
		if enc != "libx264" {
			return enc
		}
	}
	return "libx264"
}

var (
	capCacheMu sync.Mutex
	capCache   = map[string]Capabilities{}
)

// ProbeCapabilities checks whether drawtext and -fps_mode are compiled in and probes local hardware encoders.
func ProbeCapabilities(ctx context.Context, ffmpegPath string) Capabilities {
	if strings.TrimSpace(ffmpegPath) == "" {
		return Capabilities{Encoders: []string{"libx264"}}
	}
	capCacheMu.Lock()
	if cached, ok := capCache[ffmpegPath]; ok {
		capCacheMu.Unlock()
		return cached
	}
	capCacheMu.Unlock()

	caps := Capabilities{
		Drawtext:        probeDrawtext(ctx, ffmpegPath),
		SupportsFPSMode: probeFPSMode(ctx, ffmpegPath),
	}

	candidates := candidateEncoders(runtime.GOOS)
	listed := listEncoders(ctx, ffmpegPath)
	for _, enc := range candidates {
		if enc == "libx264" {
			continue
		}
		if len(listed) > 0 && !slices.Contains(listed, enc) {
			continue
		}
		if probeEncoderWorks(ctx, ffmpegPath, enc) {
			caps.Encoders = append(caps.Encoders, enc)
		}
	}
	caps.Encoders = append(caps.Encoders, "libx264")

	capCacheMu.Lock()
	capCache[ffmpegPath] = caps
	capCacheMu.Unlock()
	return caps
}

func candidateEncoders(goos string) []string {
	switch goos {
	case "darwin":
		return []string{"h264_videotoolbox", "libx264"}
	case "windows":
		return []string{"h264_nvenc", "h264_qsv", "h264_amf", "libx264"}
	default:
		return []string{"h264_nvenc", "h264_qsv", "h264_vaapi", "libx264"}
	}
}

func probeDrawtext(ctx context.Context, ffmpegPath string) bool {
	c, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, ffmpegPath, "-hide_banner", "-filters")
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return bytes.Contains(out, []byte("drawtext"))
}

func probeFPSMode(ctx context.Context, ffmpegPath string) bool {
	c, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, ffmpegPath,
		"-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "color=c=black:s=64x64:d=0.04:r=25",
		"-frames:v", "1",
		"-fps_mode", "vfr",
		"-f", "null", "-",
	)
	hideCmdWindow(cmd)
	return cmd.Run() == nil
}

func listEncoders(ctx context.Context, ffmpegPath string) []string {
	c, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, ffmpegPath, "-hide_banner", "-encoders")
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var res []string
	for line := range strings.SplitSeq(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.Contains(fields[1], "h264") {
			res = append(res, fields[1])
		}
	}
	return res
}

func probeEncoderWorks(ctx context.Context, ffmpegPath, enc string) bool {
	c, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	encArgs := encoderArgs(enc, 1080)
	args := make([]string, 0, 11+len(encArgs))
	args = append(args,
		"-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "color=c=black:s=128x128:d=0.04:r=25",
		"-frames:v", "1",
	)
	args = append(args, encArgs...)
	args = append(args, "-f", "null", "-")
	cmd := exec.CommandContext(c, ffmpegPath, args...)
	hideCmdWindow(cmd)
	return cmd.Run() == nil
}
