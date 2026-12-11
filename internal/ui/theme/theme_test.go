package theme

import (
	"testing"

	"tiny-rtsp/internal/settings"
)

func TestPaletteResolveAndMyGoTheme(t *testing.T) {
	dark := ResolvePalette(settings.ThemeDark, false)
	if !dark.Dark {
		t.Fatalf("expected dark palette")
	}
	light := ResolvePalette(settings.ThemeLight, true)
	if light.Dark {
		t.Fatalf("expected light palette")
	}
	sysDark := ResolvePalette(settings.ThemeSystem, true)
	if !sysDark.Dark {
		t.Fatalf("expected system dark palette")
	}
	if ToggleDarkLight(settings.ThemeDark, false) != settings.ThemeLight {
		t.Fatalf("expected toggle from dark to light")
	}
	if ToggleDarkLight(settings.ThemeSystem, false) != settings.ThemeDark {
		t.Fatalf("expected toggle from system-light to dark")
	}

	mt := ToMyGoTheme(dark)
	if !mt.Dark || mt.Radius != Radius.MD || mt.FontSize != Typography.SizeBase {
		t.Fatalf("unexpected MyGo theme config: %+v", mt)
	}
}
