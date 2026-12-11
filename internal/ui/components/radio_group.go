package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/ui/theme"
)

// RadioOption describes a single selectable item in a RadioGroup.
type RadioOption[T comparable] struct {
	Value T
	Label func() string
}

// RadioGroup renders a compact tiny-cut style monochrome segmented radio group
// with a smoothly sliding 150ms active pill indicator built on ui.RadioGroup + ui.RadioBase.
func RadioGroup[T comparable](
	selected *ui.Signal[T],
	options []RadioOption[T],
	groupLabel func() string,
	onChange func(T),
) ui.Element {
	animX := ui.NewAnimated(-1, ui.Animation{Duration: theme.Motion.Standard, Ease: ui.EaseOut})
	animW := ui.NewAnimated(-1, ui.Animation{Duration: theme.Motion.Standard, Ease: ui.EaseOut})
	items := make([]ui.Element, 0, len(options))

	group := ui.RadioGroup(func() {
		for _, opt := range options {
			o := opt
			item := ui.RadioBase(selected, o.Value).
				Label(o.Label).
				Style(
					s.Height(24),
					s.Padding(0, 10),
					s.Radius(theme.Radius.SM),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.TextColor(s.Palette.TextMuted),
					theme.ColorTransition,
					s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
					s.Checked(s.Background(s.Transparent), s.TextColor(s.Palette.AccentText)),
				)
			item.Children(func() {
				ui.Text(o.Label).Style(
					s.SingleLine(true),
					s.FontSize(theme.Typography.SizeSM),
					s.FontWeight(theme.Typography.WeightMedium),
				)
			})
			items = append(items, item)
		}
	}).Style(
		s.Direction(s.Horizontal),
		s.Gap(2),
		s.Padding(2),
		s.Background(theme.ColorSurfaceElevated),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(theme.Radius.MD),
		s.Shrink(0),
	)

	if groupLabel != nil {
		group = group.Label(groupLabel)
	}

	ui.Watch(selected.Get, func(val, _ T) {
		if onChange != nil {
			onChange(val)
		}
		gb := group.LayoutBounds()
		for i, opt := range options {
			if opt.Value == val && i < len(items) {
				ib := items[i].LayoutBounds()
				if gb.W > 0 && ib.W > 0 {
					tx, tw := ib.X-gb.X, ib.W
					if animX.Peek() < 0 {
						animX.Jump(tx)
						animW.Jump(tw)
					} else {
						animX.Set(tx)
						animW.Set(tw)
					}
				}
				break
			}
		}
		group.Repaint()
	})

	ui.Effect(func() {
		_ = animX.Get()
		_ = animW.Get()
		group.Repaint()
	})

	group.Draw(func(p *ui.Painter, r ui.Rect) {
		cur := selected.Peek()
		for i, opt := range options {
			if opt.Value == cur && i < len(items) {
				gb := group.LayoutBounds()
				ib := items[i].LayoutBounds()
				if gb.W > 0 && ib.W > 0 {
					tx, ty, tw, th := ib.X-gb.X, ib.Y-gb.Y, ib.W, ib.H
					px := animX.Peek()
					pw := animW.Peek()
					if px < 0 || pw <= 0 {
						animX.Jump(tx)
						animW.Jump(tw)
						px, pw = tx, tw
					} else if animX.Settled() && animW.Settled() && (px != tx || pw != tw) {
						animX.Jump(tx)
						animW.Jump(tw)
						px, pw = tx, tw
					}
					pill := ui.Rect{
						X: r.X + px,
						Y: r.Y + ty,
						W: pw,
						H: th,
					}
					p.Fill(pill, s.Palette.Accent, theme.Radius.SM)
				}
				break
			}
		}
	})

	return group
}
