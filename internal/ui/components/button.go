package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/ui/theme"
)

type ButtonVariant uint8

const (
	ButtonDefault ButtonVariant = iota
	ButtonPrimary
	ButtonGhost
	ButtonTitleBar
	ButtonDanger
)

type ButtonSize uint8

const (
	ButtonSizeSM ButtonSize = iota
	ButtonSizeXS
	ButtonSizeMD
)

type ButtonOptions struct {
	Variant  ButtonVariant
	Size     ButtonSize
	Disabled any // bool or func() bool or *ui.Signal[bool]
	Active   any // bool or func() bool or *ui.Signal[bool]
	Tooltip  func() string
	Shortcut string
	Style    []s.Attr
}

func baseButtonStyle(opts ButtonOptions) []s.Attr {
	var height, padX, fontSize float32
	switch opts.Size {
	case ButtonSizeXS:
		height = 24
		padX = 8
		fontSize = theme.Typography.SizeSM
	case ButtonSizeMD:
		height = 32
		padX = 14
		fontSize = theme.Typography.SizeBase
	default:
		height = 28
		padX = 10
		fontSize = theme.Typography.SizeSM
	}

	attrs := []s.Attr{
		s.Height(height),
		s.Padding(0, padX),
		s.Radius(theme.Radius.MD),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.FontSize(fontSize),
		s.FontWeight(theme.Typography.WeightMedium),
		s.Cursor(s.CursorPointer),
		s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorDefault)),
		theme.ColorTransition,
	}

	switch opts.Variant {
	case ButtonPrimary:
		attrs = append(attrs,
			s.Background(s.Palette.Accent),
			s.TextColor(s.Palette.AccentText),
			s.Hover(s.Background(s.Palette.AccentHover)),
			s.Pressed(s.Background(s.Palette.AccentPressed)),
		)
	case ButtonDanger:
		attrs = append(attrs,
			s.Background(theme.ColorRecBg),
			s.TextColor(theme.ColorRecText),
			s.Hover(s.Background(theme.ColorRecHover)),
			s.Pressed(s.Background(theme.ColorRecPressed)),
		)
	case ButtonGhost:
		attrs = append(attrs,
			s.Background(s.Transparent),
			s.TextColor(s.Palette.TextMuted),
			s.Hover(s.Background(theme.ColorControlHover), s.TextColor(s.Palette.Text)),
			s.Pressed(s.Background(theme.ColorControlPressed), s.TextColor(s.Palette.Text)),
		)
	case ButtonTitleBar:
		attrs = append(attrs,
			s.Background(s.Transparent),
			s.TextColor(theme.ColorTitleBarBtnText),
			s.Hover(s.Background(theme.ColorControlHover), s.TextColor(s.Palette.Text)),
			s.Pressed(s.Background(theme.ColorControlPressed), s.TextColor(s.Palette.Text)),
		)
	default:
		attrs = append(attrs,
			s.Background(theme.ColorSurfaceElevated),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.TextColor(s.Palette.Text),
			s.Hover(s.Background(theme.ColorControlHover), s.BorderColor(theme.ColorBorderHover)),
			s.Pressed(s.Background(theme.ColorControlPressed), s.BorderColor(theme.ColorBorderHover)),
		)
	}

	if opts.Active != nil {
		var activeAttr s.Attr
		switch opts.Variant {
		case ButtonTitleBar, ButtonGhost:
			activeAttr = s.When(boolVal(opts.Active), s.Background(theme.ColorBadgeBg), s.TextColor(s.Palette.Text))
		default:
			activeAttr = s.When(boolVal(opts.Active), s.Background(theme.ColorBadgeBg), s.BorderColor(theme.ColorBorderHover))
		}
		attrs = append(attrs, activeAttr)
	}

	if len(opts.Style) > 0 {
		attrs = append(attrs, opts.Style...)
	}
	return attrs
}

// Button renders an animated tiny-cut style monochrome button built on ui.ButtonBase.
func Button(labelFn func() string, opts ButtonOptions) ui.Element {
	btn := ui.ButtonBase().
		Label(labelFn).
		Style(baseButtonStyle(opts)...)

	if opts.Disabled != nil {
		btn = btn.Disabled(boolVal(opts.Disabled))
	}
	if opts.Tooltip != nil || opts.Shortcut != "" {
		tip := opts.Tooltip
		if tip == nil {
			tip = labelFn
		}
		AttachTooltip(btn, tip, opts.Shortcut)
	}

	btn.Children(func() {
		ui.Text(labelFn).Style(s.SingleLine(true))
	})
	return btn
}

// IconButton renders a square monochrome icon button with animated colors,
// smooth icon ContentTransition, and an optional shortcut tooltip.
func IconButton[V ui.SVGValue](svg V, iconSize float32, labelFn func() string, opts ButtonOptions) ui.Element {
	if iconSize <= 0 {
		iconSize = 15
	}
	attrs := baseButtonStyle(opts)
	if opts.Size == ButtonSizeXS {
		attrs = append(attrs, s.Size(26, 24), s.Padding(0))
	} else if opts.Size == ButtonSizeMD {
		attrs = append(attrs, s.Size(32, 32), s.Padding(0))
	} else {
		attrs = append(attrs, s.Size(30, 28), s.Padding(0))
	}

	btn := ui.ButtonBase().
		Label(labelFn).
		Style(attrs...)

	if opts.Disabled != nil {
		btn = btn.Disabled(boolVal(opts.Disabled))
	}
	if opts.Tooltip != nil || opts.Shortcut != "" {
		tip := opts.Tooltip
		if tip == nil {
			tip = labelFn
		}
		AttachTooltip(btn, tip, opts.Shortcut)
	}

	btn.Children(func() {
		ui.Icon(svg).
			ContentTransition(ui.ContentTransition{Animation: ui.Animation{Duration: theme.Motion.Fast, Ease: ui.EaseOut}}).
			Style(s.Size(iconSize, s.Px(iconSize)))
	})
	return btn
}

func boolVal(v any) func() bool {
	switch x := v.(type) {
	case bool:
		return func() bool { return x }
	case func() bool:
		return x
	case *ui.Signal[bool]:
		return x.Get
	case *ui.Memo[bool]:
		return x.Get
	default:
		return func() bool { return false }
	}
}
