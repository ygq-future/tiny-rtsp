package media

import (
	"strings"
	"testing"

	"tiny-rtsp/internal/settings"
)

func TestEscapeDrawtextPath(t *testing.T) {
	got := EscapeDrawtextPath(`C:\Windows\Fonts\consola.ttf`)
	want := `C\:/Windows/Fonts/consola.ttf`
	if got != want {
		t.Fatalf("EscapeDrawtextPath = %q, want %q", got, want)
	}
}

func TestBuildDrawtextFilter(t *testing.T) {
	f := BuildDrawtextFilter(DrawtextOptions{
		FontFile: `C:\Windows\Fonts\consola.ttf`,
		Format:   "%Y-%m-%d %H:%M:%S",
		FontSize: 24,
		Position: settings.PosBottomRight,
	})
	if !strings.Contains(f, `fontfile='C\:/Windows/Fonts/consola.ttf'`) {
		t.Fatalf("missing escaped fontfile in %q", f)
	}
	if !strings.Contains(f, `text='%{localtime\:%Y-%m-%d %H\\\:%M\\\:%S}'`) {
		t.Fatalf("missing escaped localtime format in %q", f)
	}
	if !strings.Contains(f, "x=w-tw-20:y=h-th-20") {
		t.Fatalf("missing bottom-right corner coordinates in %q", f)
	}
}
