package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const appVersion = "1.0.0"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "ctl: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printUsage()
		return errors.New("missing subcommand")
	}

	root, err := findRepoRoot()
	if err != nil {
		return err
	}

	switch args[0] {
	case "icons":
		return cmdIcons(root)
	case "build":
		fs := flag.NewFlagSet("build", flag.ContinueOnError)
		goos := fs.String("os", runtime.GOOS, "target GOOS")
		goarch := fs.String("arch", runtime.GOARCH, "target GOARCH")
		out := fs.String("out", "", "output binary path")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return cmdBuild(root, *goos, *goarch, *out)
	default:
		printUsage()
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "Usage: go run ./scripts/ctl <icons|build> [flags]")
}

func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("could not locate repository root containing go.mod")
		}
		dir = parent
	}
}

func buildLDFlags(ver, goos string) string {
	base := fmt.Sprintf("-s -w -X tiny-rtsp/internal/app.Version=%s", ver)
	if goos == "windows" {
		return "-H=windowsgui " + base
	}
	return base
}

func cmdBuild(root, goos, goarch, outPath string) error {
	if outPath == "" {
		name := "tiny-rtsp"
		if goos == "windows" {
			name += ".exe"
		}
		outPath = filepath.Join(root, "out", name)
	} else if !filepath.IsAbs(outPath) {
		outPath = filepath.Join(root, outPath)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}

	// Ensure Windows .syso icon resource exists before building windows/amd64.
	if goos == "windows" && goarch == "amd64" {
		sysoPath := filepath.Join(root, "cmd", "tiny-rtsp", "rsrc_windows_amd64.syso")
		if _, err := os.Stat(sysoPath); err != nil {
			if err := cmdIcons(root); err != nil {
				return err
			}
		}
	}

	ldflags := buildLDFlags(appVersion, goos)
	cmd := exec.Command("go", "build", "-tags", "mygo_nowebview", "-ldflags", ldflags, "-o", outPath, "./cmd/tiny-rtsp")
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"CGO_ENABLED=0",
		"GOOS="+goos,
		"GOARCH="+goarch,
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	fmt.Printf("Built %s (%s/%s)\n", outPath, goos, goarch)
	return nil
}
