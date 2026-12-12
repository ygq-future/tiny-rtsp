package app

import "testing"

func TestFileURLToWindowsPathAndNormalize(t *testing.T) {
	urlCases := []struct {
		raw  string
		want string
		ok   bool
	}{
		{"file:///C:/Users/Test%20Dir/%E7%9B%91%E6%8E%A7", `C:\Users\Test Dir\监控`, true},
		{"file:///D:/Videos/TinyRTSP/", `D:\Videos\TinyRTSP\`, true},
		{"file://fileserver/share/cam01", `\\fileserver\share\cam01`, true},
		{"https://example.com/path", "", false},
		{"", "", false},
	}
	for _, tc := range urlCases {
		got, ok := fileURLToWindowsPath(tc.raw)
		if ok != tc.ok || got != tc.want {
			t.Errorf("fileURLToWindowsPath(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.ok)
		}
	}

	normCases := []struct {
		a string
		b string
	}{
		{`C:\Users\Test\Videos\`, `c:/users/test/videos`},
		{`\\?\D:\Recordings\Cam1\`, `D:\recordings\cam1`},
		{`\\?\UNC\Server\Share\Cam\`, `\\server\share\cam`},
		{`C:\`, `c:/`},
	}
	for _, tc := range normCases {
		if na, nb := normalizeWinPath(tc.a), normalizeWinPath(tc.b); na != nb {
			t.Errorf("normalizeWinPath(%q)=%q != normalizeWinPath(%q)=%q", tc.a, na, tc.b, nb)
		}
	}
}
