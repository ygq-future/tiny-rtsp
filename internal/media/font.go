package media

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"tiny-rtsp/internal/settings"
)

type DrawtextOptions struct {
	FontFile string
	Format   string
	FontSize int
	Position settings.TimestampPosition
}

// FindMonospaceFont returns an existing monospace TTF/TTC font path for the current OS,
// or empty string to let fontconfig pick a default.
func FindMonospaceFont() string {
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		winDir := os.Getenv("WINDIR")
		if winDir == "" {
			winDir = `C:\Windows`
		}
		candidates = []string{
			winDir + `\Fonts\consola.ttf`,
			winDir + `\Fonts\lucon.ttf`,
			winDir + `\Fonts\segoeui.ttf`,
		}
	case "darwin":
		candidates = []string{
			"/System/Library/Fonts/Menlo.ttc",
			"/System/Library/Fonts/Monaco.ttf",
			"/System/Library/Fonts/SFNSMono.ttf",
			"/Library/Fonts/Menlo.ttc",
		}
	default:
		candidates = []string{
			"/usr/share/fonts/truetype/dejavu/DejaVuSansMono-Bold.ttf",
			"/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
			"/usr/share/fonts/truetype/liberation/LiberationMono-Regular.ttf",
			"/usr/share/fonts/truetype/freefont/FreeMonoBold.ttf",
			"/usr/share/fonts/TTF/DejaVuSansMono.ttf",
		}
	}
	for _, p := range candidates {
		if isRegularFile(p) {
			return p
		}
	}
	return ""
}

// EscapeDrawtextPath formats a filesystem path for FFmpeg's filtergraph option syntax.
// Backslashes are normalized to forward slashes, and ':' and single quotes are escaped.
func EscapeDrawtextPath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), `\`, "/")
	var b strings.Builder
	b.Grow(len(p) + 8)
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case ':':
			b.WriteString(`\:`)
		case '\'':
			b.WriteString(`\'`)
		default:
			b.WriteByte(p[i])
		}
	}
	return b.String()
}

// EscapeDrawtextTimeFormat escapes ':' in strftime tokens for %{localtime\:<fmt>}
// inside single-quoted drawtext text='...' expressions (where drawtext strips one
// escaping layer before expanding %{localtime:...} on ':').
func EscapeDrawtextTimeFormat(fmtStr string) string {
	if strings.TrimSpace(fmtStr) == "" {
		fmtStr = settings.DefaultTimestampFormat
	}
	return strings.ReplaceAll(fmtStr, ":", `\\\:`)
}

// BuildDrawtextFilter constructs an FFmpeg drawtext filter string rendering live wall-clock
// timestamps with a dark high-contrast badge box.
func BuildDrawtextFilter(opts DrawtextOptions) string {
	fontSize := opts.FontSize
	if fontSize <= 0 {
		fontSize = 24
	}
	fontPart := ""
	if strings.TrimSpace(opts.FontFile) != "" {
		fontPart = fmt.Sprintf("fontfile='%s':", EscapeDrawtextPath(opts.FontFile))
	}

	xExpr, yExpr := drawtextCorner(opts.Position)
	timeExpr := EscapeDrawtextTimeFormat(opts.Format)

	return fmt.Sprintf(
		"drawtext=%stext='%%{localtime\\:%s}':fontsize=%d:fontcolor=white@0.95:box=1:boxcolor=black@0.60:boxborderw=8:x=%s:y=%s",
		fontPart,
		timeExpr,
		fontSize,
		xExpr,
		yExpr,
	)
}

func drawtextCorner(pos settings.TimestampPosition) (xExpr, yExpr string) {
	switch pos {
	case settings.PosTopLeft:
		return "20", "20"
	case settings.PosTopRight:
		return "w-tw-20", "20"
	case settings.PosBottomRight:
		return "w-tw-20", "h-th-20"
	default: // PosBottomLeft
		return "20", "h-th-20"
	}
}
