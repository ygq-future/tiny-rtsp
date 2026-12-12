package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	appName    = "tiny-rtsp"
	binaryName = "TinyRTSP"
)

var (
	semverRe             = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
	conventionalHeaderRe = regexp.MustCompile(`^(feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert)(\([a-z0-9][a-z0-9._/-]*\))?(!)?: .+$`)
)

type stageFunc func(root string, verbose bool) error

type stage struct {
	name string
	run  stageFunc
}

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
	case "build":
		return cmdBuild(root, false)
	case "test":
		return cmdTest(root, false)
	case "quality":
		return cmdQuality(root, args[1:])
	case "pack":
		return cmdPack(root)
	case "icons":
		return cmdIcons(root)
	case "commit-msg":
		if len(args) < 2 {
			return errors.New("usage: go run ./scripts/ctl commit-msg <msg-file>")
		}
		return cmdCommitMsg(args[1])
	case "commit-range":
		if len(args) < 2 {
			return errors.New("usage: go run ./scripts/ctl commit-range <base..head>")
		}
		return cmdCommitRange(root, args[1])
	default:
		printUsage()
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "Usage: go run ./scripts/ctl <build|test|quality|pack|icons|commit-msg|commit-range> [flags]")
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

func readVersion(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		return "", fmt.Errorf("read VERSION: %w", err)
	}
	ver := strings.TrimSpace(string(raw))
	if err := validateSemVer(ver); err != nil {
		return "", err
	}
	return ver, nil
}

func validateSemVer(ver string) error {
	if !semverRe.MatchString(ver) {
		return fmt.Errorf("invalid semantic version %q in VERSION", ver)
	}
	return nil
}

func validateVersionParity(canonical, releaseTag string) error {
	if err := validateSemVer(canonical); err != nil {
		return err
	}
	if releaseTag != "" {
		expected := "v" + canonical
		if releaseTag != expected {
			return fmt.Errorf("RELEASE_TAG %q does not match VERSION %q (expected %q)", releaseTag, canonical, expected)
		}
	}
	return nil
}

func binaryPath(root string) string {
	name := binaryName
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(root, "out", "bin", name)
}

func collectGoFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "out" || name == "vendor" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".go") {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, errors.New("no Go source files discovered")
	}
	return files, nil
}

func execCaptured(root string, name string, args ...string) (string, error) {
	return execCapturedWithEnv(root, nil, name, args...)
}

func execCapturedWithEnv(root string, extraEnv []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = root
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.String(), err
}

func requireTool(name string) error {
	if _, err := exec.LookPath(name); err != nil {
		return fmt.Errorf("required tool %q not found in PATH", name)
	}
	return nil
}

func cmdQuality(root string, args []string) error {
	fsFlags := flag.NewFlagSet("quality", flag.ContinueOnError)
	stageName := fsFlags.String("stage", "", "run only a single quality stage")
	verbose := fsFlags.Bool("verbose", false, "print child command output even on success")
	if err := fsFlags.Parse(args); err != nil {
		return err
	}

	stages := []stage{
		{name: "format", run: stageFormat},
		{name: "mod", run: stageMod},
		{name: "vet", run: stageVet},
		{name: "lsp", run: stageLSP},
		{name: "lint", run: stageLint},
		{name: "test", run: cmdTest},
		{name: "build", run: cmdBuild},
		{name: "version", run: stageVersion},
	}

	var selected []stage
	if *stageName == "" {
		selected = stages
	} else {
		for _, s := range stages {
			if s.name == *stageName {
				selected = append(selected, s)
				break
			}
		}
		if len(selected) == 0 {
			return fmt.Errorf("unknown stage %q", *stageName)
		}
	}

	startAll := time.Now()
	for _, s := range selected {
		start := time.Now()
		if err := s.run(root, *verbose); err != nil {
			fmt.Fprintf(os.Stderr, "[FAIL] %s (%s)\n", s.name, time.Since(start).Round(time.Millisecond))
			return fmt.Errorf("stage %s failed: %w", s.name, err)
		}
		fmt.Printf("[PASS] %s (%s)\n", s.name, time.Since(start).Round(time.Millisecond))
	}
	fmt.Printf("Quality Gate passed (%d stage(s), %s)\n", len(selected), time.Since(startAll).Round(time.Millisecond))
	return nil
}

func stageFormat(root string, verbose bool) error {
	if err := requireTool("gofmt"); err != nil {
		return err
	}
	files, err := collectGoFiles(root)
	if err != nil {
		return err
	}
	args := append([]string{"-l"}, files...)
	out, err := execCaptured(root, "gofmt", args...)
	if err != nil {
		if out != "" {
			fmt.Fprint(os.Stderr, out)
		}
		return err
	}
	trimmed := strings.TrimSpace(out)
	if trimmed != "" {
		fmt.Fprintf(os.Stderr, "unformatted Go files (run gofmt -w):\n%s\n", trimmed)
		return errors.New("gofmt check failed")
	}
	if verbose {
		fmt.Printf("gofmt checked %d file(s)\n", len(files))
	}
	return nil
}

func stageMod(root string, verbose bool) error {
	out, err := execCaptured(root, "go", "mod", "verify")
	if err != nil {
		fmt.Fprint(os.Stderr, out)
		return err
	}
	if verbose && out != "" {
		fmt.Print(out)
	}
	cmd := exec.Command("go", "mod", "tidy", "-diff")
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if stderr.Len() > 0 {
			fmt.Fprint(os.Stderr, stderr.String())
		}
		if stdout.Len() > 0 {
			fmt.Fprint(os.Stderr, stdout.String())
		}
		return errors.New("go.mod / go.sum are not tidy (run go mod tidy)")
	}
	if strings.TrimSpace(stdout.String()) != "" {
		fmt.Fprint(os.Stderr, stdout.String())
		return errors.New("go.mod / go.sum diff detected (run go mod tidy)")
	}
	return nil
}

func stageVet(root string, verbose bool) error {
	out, err := execCaptured(root, "go", "vet", "./...")
	if err != nil {
		fmt.Fprint(os.Stderr, out)
		return err
	}
	if verbose && out != "" {
		fmt.Print(out)
	}
	return nil
}

func stageLSP(root string, verbose bool) error {
	if err := requireTool("gopls"); err != nil {
		return err
	}
	files, err := collectGoFiles(root)
	if err != nil {
		return err
	}
	args := append([]string{"check", "-severity=hint"}, files...)
	out, err := execCaptured(root, "gopls", args...)
	if err != nil {
		if out != "" {
			fmt.Fprint(os.Stderr, out)
		}
		return err
	}
	if strings.TrimSpace(out) != "" {
		fmt.Fprint(os.Stderr, out)
		return errors.New("gopls check reported diagnostics")
	}
	if verbose {
		fmt.Printf("gopls check analyzed %d file(s) with 0 diagnostics\n", len(files))
	}
	return nil
}

func stageLint(root string, verbose bool) error {
	if err := requireTool("golangci-lint"); err != nil {
		return err
	}
	out, err := execCaptured(root, "golangci-lint", "run", "./...")
	if err != nil {
		fmt.Fprint(os.Stderr, out)
		return err
	}
	if verbose && out != "" {
		fmt.Print(out)
	}
	return nil
}

func cmdTest(root string, verbose bool) error {
	covDir := filepath.Join(root, "out", "coverage")
	if err := os.MkdirAll(covDir, 0o755); err != nil {
		return err
	}
	covFile := filepath.Join(covDir, "coverage.out")
	out, err := execCaptured(root, "go", "test", "-count=1", "-coverprofile="+covFile, "./...")
	if err != nil {
		fmt.Fprint(os.Stderr, out)
		return err
	}
	if verbose && out != "" {
		fmt.Print(out)
	}
	return nil
}

func buildLDFlags(ver, goos, buildMode string) string {
	mode := strings.TrimSpace(buildMode)
	if mode == "" {
		mode = "standard"
	}
	base := fmt.Sprintf("-s -w -X tiny-rtsp/internal/app.Version=%s -X tiny-rtsp/internal/app.BuildMode=%s", ver, mode)
	if goos == "windows" {
		return "-H=windowsgui " + base
	}
	return base
}

func targetOSArch() (goos, goarch string) {
	goos = strings.TrimSpace(os.Getenv("TARGET_GOOS"))
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch = strings.TrimSpace(os.Getenv("TARGET_GOARCH"))
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	return goos, goarch
}

func buildBinaryFor(root, ver, goos, goarch, buildMode, outPath string, verbose bool) error {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	// Ensure the Windows .syso icon resource exists before building windows/amd64.
	if goos == "windows" && goarch == "amd64" {
		sysoPath := filepath.Join(root, "cmd", appName, "rsrc_windows_amd64.syso")
		if _, err := os.Stat(sysoPath); err != nil {
			if err := cmdIcons(root); err != nil {
				return err
			}
		}
	}
	ldflags := buildLDFlags(ver, goos, buildMode)
	extraEnv := []string{
		"GOOS=" + goos,
		"GOARCH=" + goarch,
		"CGO_ENABLED=0",
	}
	out, err := execCapturedWithEnv(root, extraEnv, "go", "build", "-tags", "mygo_nowebview", "-ldflags", ldflags, "-o", outPath, "./cmd/"+appName)
	if err != nil {
		fmt.Fprint(os.Stderr, out)
		return err
	}
	if verbose && out != "" {
		fmt.Print(out)
	}
	if _, err := os.Stat(outPath); err != nil {
		return fmt.Errorf("expected build artifact missing: %w", err)
	}
	return nil
}

func cmdBuild(root string, verbose bool) error {
	ver, err := readVersion(root)
	if err != nil {
		return err
	}
	return buildBinaryFor(root, ver, runtime.GOOS, runtime.GOARCH, "standard", binaryPath(root), verbose)
}

func stageVersion(root string, verbose bool) error {
	ver, err := readVersion(root)
	if err != nil {
		return err
	}
	if err := validateVersionParity(ver, os.Getenv("RELEASE_TAG")); err != nil {
		return err
	}
	binOut := binaryPath(root)
	if _, err := os.Stat(binOut); err != nil {
		if err := cmdBuild(root, false); err != nil {
			return err
		}
	}
	out, err := execCaptured(root, binOut, "--version")
	if err != nil {
		fmt.Fprint(os.Stderr, out)
		return fmt.Errorf("run %s --version: %w", binOut, err)
	}
	got := strings.TrimSpace(out)
	expected := fmt.Sprintf("%s v%s", appName, ver)
	if got != expected {
		return fmt.Errorf("binary --version output %q does not match %q", got, expected)
	}
	if verbose {
		fmt.Printf("version parity verified: %s\n", got)
	}
	return nil
}

func cmdPack(root string) error {
	ver, err := readVersion(root)
	if err != nil {
		return err
	}
	goos, goarch := targetOSArch()
	distDir := filepath.Join(root, "out", "dist")
	// Releases upload every file in out/dist, so start from a clean directory.
	if err := os.RemoveAll(distDir); err != nil {
		return err
	}
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		return err
	}

	binDir := filepath.Join(root, "out", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return err
	}
	stagingDir, err := os.MkdirTemp(binDir, ".pack-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stagingDir) }()

	sumsPath := filepath.Join(distDir, "SHA256SUMS.txt")

	// POSIX targets ship a single tar.gz built from a staging copy, so the
	// executable bit survives the download and no raw binary lands in dist.
	if goos != "windows" {
		binOut := filepath.Join(stagingDir, binaryName)
		if err := buildBinaryFor(root, ver, goos, goarch, "standard", binOut, false); err != nil {
			return err
		}
		if goos == runtime.GOOS && goarch == runtime.GOARCH {
			if err := copyFile(binOut, binaryPath(root)); err != nil {
				return err
			}
		}
		archiveName := fmt.Sprintf("%s-v%s-%s-%s.tar.gz", binaryName, ver, goos, goarch)
		archivePath := filepath.Join(distDir, archiveName)
		if err := writePOSIXArchive(archivePath, binOut); err != nil {
			return err
		}
		if err := writeSHA256Sums(sumsPath, archivePath); err != nil {
			return err
		}
		fmt.Printf("Packaged %s\nPackaged %s\n", archivePath, sumsPath)
		return nil
	}

	ext := ".exe"
	standaloneName := fmt.Sprintf("%s-v%s-%s-%s%s", binaryName, ver, goos, goarch, ext)
	standalonePath := filepath.Join(distDir, standaloneName)
	if err := buildBinaryFor(root, ver, goos, goarch, "standard", standalonePath, false); err != nil {
		return err
	}
	if goos == runtime.GOOS && goarch == runtime.GOARCH {
		if err := copyFile(standalonePath, binaryPath(root)); err != nil {
			return err
		}
	}

	portableBinPath := filepath.Join(stagingDir, binaryName+ext)
	if err := buildBinaryFor(root, ver, goos, goarch, "portable", portableBinPath, false); err != nil {
		return err
	}

	portableName := fmt.Sprintf("%s-v%s-%s-%s-portable.zip", binaryName, ver, goos, goarch)
	portablePath := filepath.Join(distDir, portableName)
	if err := writePortableZip(portablePath, portableBinPath); err != nil {
		return err
	}

	if err := writeSHA256Sums(sumsPath, standalonePath, portablePath); err != nil {
		return err
	}

	fmt.Printf("Packaged %s\nPackaged %s\nPackaged %s\n", standalonePath, portablePath, sumsPath)
	return nil
}

// writePOSIXArchive stores the built executable as ./TinyRTSP inside a tar.gz,
// keeping mode 0755 so the extracted file is directly runnable.
func writePOSIXArchive(archivePath, srcBinPath string) error {
	src, err := os.Open(srcBinPath)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	info, err := src.Stat()
	if err != nil {
		return err
	}

	out, err := os.Create(archivePath)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{
		Name:    binaryName,
		Mode:    0o755,
		Size:    info.Size(),
		ModTime: info.ModTime(),
		Format:  tar.FormatPAX,
	}); err != nil {
		_ = out.Close()
		return err
	}
	if _, err := io.Copy(tw, src); err != nil {
		_ = out.Close()
		return err
	}
	if err := tw.Close(); err != nil {
		_ = out.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func writeSHA256Sums(destPath string, files ...string) error {
	var b strings.Builder
	for _, f := range files {
		sum, err := fileSHA256Hex(f)
		if err != nil {
			return fmt.Errorf("hash %q: %w", f, err)
		}
		fmt.Fprintf(&b, "%s  %s\n", sum, filepath.Base(f))
	}
	return os.WriteFile(destPath, []byte(b.String()), 0o644)
}

func fileSHA256Hex(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = f.Close()
	}()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() {
		_ = in.Close()
	}()

	mode := os.FileMode(0o644)
	if info, err := in.Stat(); err == nil {
		mode = info.Mode().Perm()
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func writePortableZip(archivePath, srcBinPath string) error {
	zipFile, err := os.Create(archivePath)
	if err != nil {
		return err
	}
	defer func() {
		_ = zipFile.Close()
	}()

	zw := zip.NewWriter(zipFile)

	srcFile, err := os.Open(srcBinPath)
	if err != nil {
		_ = zw.Close()
		return err
	}
	defer func() {
		_ = srcFile.Close()
	}()

	binHeader := &zip.FileHeader{
		Name:   filepath.Base(srcBinPath),
		Method: zip.Deflate,
	}
	binHeader.SetMode(0o755)
	binEntry, err := zw.CreateHeader(binHeader)
	if err != nil {
		_ = zw.Close()
		return err
	}
	if _, err := io.Copy(binEntry, srcFile); err != nil {
		_ = zw.Close()
		return err
	}

	markerEntry, err := zw.Create("portable")
	if err != nil {
		_ = zw.Close()
		return err
	}
	if _, err := io.WriteString(markerEntry, "portable mode enabled: runtime data is stored in ./data\n"); err != nil {
		_ = zw.Close()
		return err
	}

	return zw.Close()
}

func cmdCommitMsg(msgFile string) error {
	raw, err := os.ReadFile(msgFile)
	if err != nil {
		return fmt.Errorf("read commit message %q: %w", msgFile, err)
	}
	return validateCommitMessage(string(raw))
}

func cmdCommitRange(root, revRange string) error {
	out, err := execCaptured(root, "git", "log", "--format=%H", revRange)
	if err != nil {
		fmt.Fprint(os.Stderr, out)
		return err
	}
	hashes := strings.Fields(out)
	for _, h := range hashes {
		msg, err := execCaptured(root, "git", "show", "-s", "--format=%B", h)
		if err != nil {
			return err
		}
		if err := validateCommitMessage(msg); err != nil {
			return fmt.Errorf("commit %s: %w", h[:min(8, len(h))], err)
		}
	}
	fmt.Printf("[PASS] commit-range validated %d commit(s)\n", len(hashes))
	return nil
}

func validateCommitMessage(raw string) error {
	var lines []string
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		lines = append(lines, line)
	}
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	if len(lines) == 0 {
		return errors.New("commit message is empty")
	}
	header := strings.TrimSpace(lines[0])
	if strings.HasPrefix(header, "Merge ") || strings.HasPrefix(header, "Revert ") {
		return nil
	}
	if !conventionalHeaderRe.MatchString(header) {
		return fmt.Errorf("commit header %q must follow Conventional Commits (<type>[optional scope][!]: <description>)", header)
	}
	if len(lines) > 1 && strings.TrimSpace(lines[1]) != "" {
		return errors.New("second line of commit message must be blank")
	}
	return nil
}
