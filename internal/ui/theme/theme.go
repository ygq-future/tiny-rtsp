package theme

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/settings"
)

// Palette holds concrete monochrome colors matching ygq-future/tiny-cut.
type Palette struct {
	Dark               bool
	Background         s.Color
	Surface            s.Color
	SurfaceElevated    s.Color
	SurfaceHover       s.Color
	SurfacePressed     s.Color
	ControlHover       s.Color
	ControlPressed     s.Color
	Border             s.Color
	BorderHover        s.Color
	Text               s.Color
	TextMuted          s.Color
	Accent             s.Color
	AccentHover        s.Color
	AccentPressed      s.Color
	AccentText         s.Color
	Focus              s.Color
	Selection          s.Color
	Danger             s.Color
	Warning            s.Color
	Success            s.Color
	BadgeBg            s.Color
	BadgeText          s.Color
	TitleBarBg         s.Color
	TitleBarButtonText s.Color
	PreviewStageBg     s.Color
	PreviewOverlayBg   s.Color
	TooltipBg          s.Color
	TooltipBorder      s.Color
	TooltipText        s.Color
	TooltipKbdBg       s.Color
	TooltipKbdText     s.Color
}

var DarkPalette = Palette{
	Dark:               true,
	Background:         s.Hex("#09090b"),
	Surface:            s.Hex("#111113"),
	SurfaceElevated:    s.Hex("#18181b"),
	SurfaceHover:       s.Hex("#202024"),
	SurfacePressed:     s.Hex("#2e2e34"),
	ControlHover:       s.Hex("#323238"),
	ControlPressed:     s.Hex("#3f3f46"),
	Border:             s.Hex("#27272a"),
	BorderHover:        s.Hex("#52525b"),
	Text:               s.Hex("#fafafa"),
	TextMuted:          s.Hex("#a1a1aa"),
	Accent:             s.Hex("#fafafa"),
	AccentHover:        s.Hex("#e4e4e7"),
	AccentPressed:      s.Hex("#d4d4d8"),
	AccentText:         s.Hex("#09090b"),
	Focus:              s.Hex("#d4d4d8"),
	Selection:          s.Hex("#27272a"),
	Danger:             s.Hex("#ef4444"),
	Warning:            s.Hex("#f59e0b"),
	Success:            s.Hex("#22c55e"),
	BadgeBg:            s.Hex("#2a2a30"),
	BadgeText:          s.Hex("#e4e4e7"),
	TitleBarBg:         s.Hex("#09090b"),
	TitleBarButtonText: s.Hex("#d4d4d8"),
	PreviewStageBg:     s.Hex("#070709"),
	PreviewOverlayBg:   s.RGBA(9, 9, 11, 0.78),
	TooltipBg:          s.Hex("#1c1c20"),
	TooltipBorder:      s.Hex("#3a3a42"),
	TooltipText:        s.Hex("#fafafa"),
	TooltipKbdBg:       s.Hex("#2a2a30"),
	TooltipKbdText:     s.Hex("#d4d4d8"),
}

var LightPalette = Palette{
	Dark:               false,
	Background:         s.Hex("#ffffff"),
	Surface:            s.Hex("#ffffff"),
	SurfaceElevated:    s.Hex("#f4f4f5"),
	SurfaceHover:       s.Hex("#ececef"),
	SurfacePressed:     s.Hex("#e0e0e5"),
	ControlHover:       s.Hex("#dcdce0"),
	ControlPressed:     s.Hex("#d0d0d6"),
	Border:             s.Hex("#e4e4e7"),
	BorderHover:        s.Hex("#a1a1aa"),
	Text:               s.Hex("#09090b"),
	TextMuted:          s.Hex("#71717a"),
	Accent:             s.Hex("#18181b"),
	AccentHover:        s.Hex("#27272a"),
	AccentPressed:      s.Hex("#3f3f46"),
	AccentText:         s.Hex("#fafafa"),
	Focus:              s.Hex("#18181b"),
	Selection:          s.Hex("#e4e4e7"),
	Danger:             s.Hex("#dc2626"),
	Warning:            s.Hex("#d97706"),
	Success:            s.Hex("#16a34a"),
	BadgeBg:            s.Hex("#e4e4e7"),
	BadgeText:          s.Hex("#27272a"),
	TitleBarBg:         s.Hex("#fafafa"),
	TitleBarButtonText: s.Hex("#3f3f46"),
	PreviewStageBg:     s.Hex("#f4f4f5"),
	PreviewOverlayBg:   s.RGBA(255, 255, 255, 0.88),
	TooltipBg:          s.Hex("#18181b"),
	TooltipBorder:      s.Hex("#27272a"),
	TooltipText:        s.Hex("#fafafa"),
	TooltipKbdBg:       s.Hex("#2e2e34"),
	TooltipKbdText:     s.Hex("#e4e4e7"),
}

// Typography defines centralized font families, sizes, and weights matching tiny-cut.
var Typography = struct {
	SansFamily     string
	MonoFamily     string
	TabularNums    string
	SizeXS         float32
	SizeSM         float32
	SizeBase       float32
	SizeMD         float32
	SizeLG         float32
	SizeXL         float32
	WeightNormal   s.Weight
	WeightMedium   s.Weight
	WeightSemibold s.Weight
}{
	SansFamily:     "",
	MonoFamily:     "monospace",
	TabularNums:    "tnum",
	SizeXS:         11,
	SizeSM:         12,
	SizeBase:       13,
	SizeMD:         14,
	SizeLG:         16,
	SizeXL:         18,
	WeightNormal:   s.Regular,
	WeightMedium:   s.Medium,
	WeightSemibold: s.Semibold,
}

// Spacing defines centralized layout spacing and chrome dimensions in DIPs matching tiny-cut.
var Spacing = struct {
	XS                         float32
	SM                         float32
	MD                         float32
	LG                         float32
	XL                         float32
	TitleBarHeight             float32
	TooltipOffset              float32
	TooltipPadY                float32
	TooltipPadX                float32
	KbdPadY                    float32
	KbdPadX                    float32
	ModalMaxWidth              float32
	SidebarWidth               float32
	ControlStripHeight         float32
	TransportDeckHeight        float32
	StatusDotSize              float32
	SettingsModalChromeReserve float32
	SettingsModalMinBodyHeight float32
	PaneGridGap                float32
	ConnectBtnWidth            float32
	TransportRecBtnWidth       float32
	TransportMultiRecBtnWidth  float32
	TransportTimerWidth        float32
	TransportRAMWidth          float32
	TransportBitrateWidth      float32
}{
	XS:                         4,
	SM:                         8,
	MD:                         12,
	LG:                         16,
	XL:                         24,
	TitleBarHeight:             36,
	TooltipOffset:              6,
	TooltipPadY:                4,
	TooltipPadX:                8,
	KbdPadY:                    1,
	KbdPadX:                    5,
	ModalMaxWidth:              540,
	SidebarWidth:               236,
	ControlStripHeight:         46,
	TransportDeckHeight:        52,
	StatusDotSize:              6,
	SettingsModalChromeReserve: 96,
	SettingsModalMinBodyHeight: 240,
	PaneGridGap:                4,
	ConnectBtnWidth:            88,
	TransportRecBtnWidth:       112,
	TransportMultiRecBtnWidth:  88,
	TransportTimerWidth:        164,
	TransportRAMWidth:          86,
	TransportBitrateWidth:      78,
}

// Radius defines centralized corner radii in DIPs matching tiny-cut.
var Radius = struct {
	SM   float32
	MD   float32
	LG   float32
	XL   float32
	Pill float32
}{
	SM:   4,
	MD:   6,
	LG:   8,
	XL:   12,
	Pill: 999,
}

// Motion defines centralized UI animation durations (120–200ms) matching tiny-cut.
var Motion = struct {
	Fast         time.Duration
	Standard     time.Duration
	Smooth       time.Duration
	Sidebar      time.Duration
	Hover        time.Duration
	Press        time.Duration
	TooltipDelay time.Duration
}{
	Fast:         120 * time.Millisecond,
	Standard:     150 * time.Millisecond,
	Smooth:       180 * time.Millisecond,
	Sidebar:      200 * time.Millisecond,
	Hover:        120 * time.Millisecond,
	Press:        60 * time.Millisecond,
	TooltipDelay: 420 * time.Millisecond,
}

// Adaptive colors automatically track the active window theme (Light vs Dark).
var (
	ColorSurfaceElevated   = s.LightDark(LightPalette.SurfaceElevated, DarkPalette.SurfaceElevated)
	ColorControlHover      = s.LightDark(LightPalette.ControlHover, DarkPalette.ControlHover)
	ColorControlPressed    = s.LightDark(LightPalette.ControlPressed, DarkPalette.ControlPressed)
	ColorBorderHover       = s.LightDark(LightPalette.BorderHover, DarkPalette.BorderHover)
	ColorBadgeBg           = s.LightDark(LightPalette.BadgeBg, DarkPalette.BadgeBg)
	ColorBadgeText         = s.LightDark(LightPalette.BadgeText, DarkPalette.BadgeText)
	ColorTitleBarBg        = s.LightDark(LightPalette.TitleBarBg, DarkPalette.TitleBarBg)
	ColorTitleBarBtnText   = s.LightDark(LightPalette.TitleBarButtonText, DarkPalette.TitleBarButtonText)
	ColorPreviewStageBg    = s.LightDark(LightPalette.PreviewStageBg, DarkPalette.PreviewStageBg)
	ColorPreviewOverlayBg  = s.LightDark(LightPalette.PreviewOverlayBg, DarkPalette.PreviewOverlayBg)
	ColorPreviewOverlayBdr = s.LightDark(s.RGBA(24, 24, 27, 0.14), s.RGBA(250, 250, 250, 0.14))
	ColorTimestampBg       = s.RGBA(0, 0, 0, 0.62)
	ColorTimestampText     = s.Hex("#fafafa")
	ColorDropOverlayBg     = s.LightDark(s.RGBA(255, 255, 255, 0.84), s.RGBA(9, 9, 11, 0.82))
	ColorDropBorder        = s.LightDark(LightPalette.Accent, DarkPalette.Accent)
	ColorPaneBorder        = s.LightDark(LightPalette.Border, DarkPalette.Border)
	ColorPaneActiveBorder  = s.LightDark(LightPalette.Accent, DarkPalette.AccentHover)
	ColorTooltipBg         = s.LightDark(LightPalette.TooltipBg, DarkPalette.TooltipBg)
	ColorTooltipBorder     = s.LightDark(LightPalette.TooltipBorder, DarkPalette.TooltipBorder)
	ColorTooltipText       = s.LightDark(LightPalette.TooltipText, DarkPalette.TooltipText)
	ColorTooltipKbdBg      = s.LightDark(LightPalette.TooltipKbdBg, DarkPalette.TooltipKbdBg)
	ColorTooltipKbdText    = s.LightDark(LightPalette.TooltipKbdText, DarkPalette.TooltipKbdText)
	ColorSwitchOffKnob     = s.LightDark(LightPalette.Background, DarkPalette.Text)
	ColorRecBg             = s.LightDark(s.Hex("#dc2626"), s.Hex("#ef4444"))
	ColorRecHover          = s.LightDark(s.Hex("#b91c1c"), s.Hex("#dc2626"))
	ColorRecPressed        = s.LightDark(s.Hex("#991b1b"), s.Hex("#b91c1c"))
	ColorRecText           = s.Hex("#ffffff")
	ColorScrollbar         = s.LightDark(s.RGBA(9, 9, 11, 0.22), s.RGBA(250, 250, 250, 0.24))
	ColorZoomBoxBorder     = s.RGBA(250, 250, 250, 0.92)
	ColorZoomBoxFill       = s.RGBA(250, 250, 250, 0.14)
)

// Reusable MyGo 1.0 transition attributes mirroring tiny-cut's fluid 120–200ms motion.
var (
	ColorTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: Motion.Hover, Ease: ui.EaseOut},
		Colors:    true,
	})

	ModalPanelTransition = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: Motion.Standard, Ease: ui.EaseOut},
		ExitDuration: Motion.Fast,
		ExitEase:     ui.EaseIn,
		Opacity:      true,
		Pose:         true,
		Shadow:       true,
		Colors:       true,
	})

	SidebarTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: Motion.Sidebar, Ease: ui.EaseOut},
		Width:     true,
		Opacity:   true,
		Colors:    true,
	})

	SectionCollapseTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: Motion.Sidebar, Ease: ui.EaseOut},
		Height:    true,
		Opacity:   true,
		Pose:      true,
		Colors:    true,
	})

	GridPaneTransition = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: Motion.Sidebar, Ease: ui.EaseOut},
		ExitDuration: Motion.Fast,
		ExitEase:     ui.EaseIn,
		Position:     true,
		Size:         true,
		Opacity:      true,
		Pose:         true,
		Colors:       true,
	})

	DropZoneTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: Motion.Standard, Ease: ui.EaseOut},
		Opacity:   true,
		Pose:      true,
		Colors:    true,
	})

	OverlayPillTransition = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: Motion.Fast, Ease: ui.EaseOut},
		Opacity:   true,
		Pose:      true,
		Colors:    true,
	})
)

// Reusable text & surface bundles.
var (
	MonoText = s.Of(
		s.Font(Typography.MonoFamily),
		s.FontFeatures(Typography.TabularNums),
	)

	SectionHeading = s.Of(
		s.FontSize(Typography.SizeXS),
		s.FontWeight(Typography.WeightSemibold),
		s.LetterSpacing(0.6),
		s.TextColor(s.Palette.TextMuted),
	)

	BadgePill = s.Of(
		s.Padding(2, 8),
		s.Radius(Radius.Pill),
		s.Background(ColorBadgeBg),
		s.TextColor(ColorBadgeText),
		s.FontSize(Typography.SizeXS),
		s.FontWeight(Typography.WeightMedium),
		s.Align(s.Center),
		ColorTransition,
	)

	StageOverlayPill = s.Of(
		s.Padding(4, 10),
		s.Radius(Radius.MD),
		s.Background(ColorPreviewOverlayBg),
		s.BorderWidth(1),
		s.BorderColor(ColorPreviewOverlayBdr),
		s.TextColor(s.Palette.Text),
		s.FontSize(Typography.SizeXS),
		s.Align(s.Center),
		OverlayPillTransition,
	)
)

// ResolvePalette returns the concrete Dark or Light palette for mode + system appearance.
func ResolvePalette(mode settings.ThemeMode, systemDark bool) Palette {
	switch mode {
	case settings.ThemeLight:
		return LightPalette
	case settings.ThemeDark:
		return DarkPalette
	default:
		if systemDark {
			return DarkPalette
		}
		return LightPalette
	}
}

// ToggleDarkLight flips between explicit Dark and Light based on the current resolved state.
func ToggleDarkLight(mode settings.ThemeMode, systemDark bool) settings.ThemeMode {
	if ResolvePalette(mode, systemDark).Dark {
		return settings.ThemeLight
	}
	return settings.ThemeDark
}

// ToMyGoTheme converts a Palette into a configured *ui.Theme for MyGo 1.0.
func ToMyGoTheme(p Palette) *ui.Theme {
	var base *ui.Theme
	if p.Dark {
		base = ui.DarkTheme()
	} else {
		base = ui.LightTheme()
	}
	t := *base
	t.Dark = p.Dark
	t.Background = p.Background
	t.Surface = p.Surface
	t.SurfaceHover = p.SurfaceHover
	t.SurfacePressed = p.SurfacePressed
	t.Border = p.Border
	t.BorderStrong = p.BorderHover
	t.Text = p.Text
	t.TextMuted = p.TextMuted
	t.Accent = p.Accent
	t.AccentHover = p.AccentHover
	t.AccentPressed = p.AccentPressed
	t.AccentText = p.AccentText
	t.InactiveAccent = p.SurfacePressed
	t.Focus = p.Focus
	t.Selection = p.Selection
	t.Danger = p.Danger
	t.Warning = p.Warning
	t.Success = p.Success
	t.Inverse = p.TooltipBg
	t.InverseText = p.TooltipText
	t.Scrollbar = ColorScrollbar
	t.ScrollbarWidth = 6
	t.Radius = Radius.MD
	t.Spacing = Spacing.XS
	t.FontSize = Typography.SizeBase
	t.TooltipDelay = Motion.TooltipDelay
	return &t
}
