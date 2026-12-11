package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/ui/theme"
)

var tooltipAnim = ui.Animate(&ui.Transition{
	Animation: ui.Animation{Duration: theme.Motion.Fast, Ease: ui.EaseOut},
	Opacity:   true,
	Pose:      true,
	Flip:      true,
})

// AttachTooltip attaches a monochrome floating tooltip (with optional shortcut keycap)
// to anchor using MyGo 1.0's TooltipBase delay, warm-switch, and flip lifecycle.
func AttachTooltip(anchor ui.Element, textFn func() string, shortcut string) {
	if textFn == nil && shortcut == "" {
		return
	}
	accText := func() string {
		txt := ""
		if textFn != nil {
			txt = textFn()
		}
		if txt == "" {
			return shortcut
		}
		if shortcut != "" {
			return txt + " (" + shortcut + ")"
		}
		return txt
	}

	ui.TooltipBase(anchor, accText, func(tip ui.Element) {
		tip.Style(
			s.Direction(s.Horizontal),
			s.Align(s.Center),
			s.Gap(theme.Spacing.SM),
			s.Padding(theme.Spacing.TooltipPadY, theme.Spacing.TooltipPadX),
			s.Radius(theme.Radius.MD),
			s.Background(theme.ColorTooltipBg),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorTooltipBorder),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 16, Color: s.RGBA(0, 0, 0, 0.24)}),
			tooltipAnim,
			s.Enter(s.Opacity(0), s.Y(3)),
			s.Exit(s.Opacity(0), s.Y(3)),
		)
		if textFn != nil {
			ui.Text(textFn).Style(
				s.SingleLine(true),
				s.FontSize(theme.Typography.SizeXS),
				s.FontWeight(theme.Typography.WeightMedium),
				s.TextColor(theme.ColorTooltipText),
			)
		}
		if shortcut != "" {
			ui.Row().Style(
				s.Padding(theme.Spacing.KbdPadY, theme.Spacing.KbdPadX),
				s.Radius(theme.Radius.SM),
				s.Background(theme.ColorTooltipKbdBg),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorTooltipBorder),
			).Children(func() {
				ui.Text(shortcut).Style(
					s.SingleLine(true),
					s.Font(theme.Typography.MonoFamily),
					s.FontSize(theme.Typography.SizeXS),
					s.FontWeight(theme.Typography.WeightMedium),
					s.TextColor(theme.ColorTooltipKbdText),
				)
			})
		}
	})
}
