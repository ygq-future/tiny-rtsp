package app

import (
	"net/url"
	"strings"
)

// fileURLToWindowsPath converts an Explorer LocationURL (e.g. "file:///C:/Users/..." or
// "file://server/share/dir") into a Windows filesystem path.
func fileURLToWindowsPath(rawURL string) (string, bool) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", false
	}
	u, err := url.Parse(trimmed)
	if err != nil || !strings.EqualFold(u.Scheme, "file") {
		return "", false
	}
	decodedPath, err := url.PathUnescape(u.Path)
	if err != nil {
		decodedPath = u.Path
	}

	// UNC path: file://server/share/folder
	if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		winPath := `\\` + u.Host + strings.ReplaceAll(decodedPath, "/", `\`)
		return strings.TrimRight(winPath, `\`), true
	}

	// Local drive path: file:///C:/Users/... -> /C:/Users/...
	if len(decodedPath) >= 3 && decodedPath[0] == '/' && decodedPath[2] == ':' {
		decodedPath = decodedPath[1:]
	}
	winPath := strings.ReplaceAll(decodedPath, "/", `\`)
	return winPath, winPath != ""
}

// normalizeWinPath normalizes a Windows path for case-insensitive folder matching.
func normalizeWinPath(p string) string {
	s := strings.TrimSpace(p)
	if rest, ok := strings.CutPrefix(s, `\\?\UNC\`); ok {
		s = `\\` + rest
	} else {
		s = strings.TrimPrefix(s, `\\?\`)
	}
	s = strings.ReplaceAll(s, "/", `\`)
	// Preserve drive root trailing backslash (e.g. "c:\"), strip others.
	if len(s) > 3 || (len(s) == 3 && s[1] != ':') {
		s = strings.TrimRight(s, `\`)
	}
	return strings.ToLower(s)
}
