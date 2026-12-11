package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/ui/theme"
)

// ModalOptions configures a single-layer tiny-cut style monochrome Modal dialog.
type ModalOptions struct {
	Title           func() string
	CloseLabel      func() string
	MaxWidth        float32
	ScrollMaxHeight float32 // If <= 0, automatically computes reactive max height from window size.
	PreventDismiss  bool
}

// Modal renders a clean single-layer dialog with smooth enter/exit transitions
// (fade, subtle scale, and vertical lift) over a dimmed backdrop using ui.DialogBase.
func Modal(open *ui.Signal[bool], opts ModalOptions, content func()) {
	maxW := opts.MaxWidth
	if maxW <= 0 {
		maxW = theme.Spacing.ModalMaxWidth
	}

	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		c := ui.Current()

		backdrop.Style(
			s.Background(s.RGBA(0, 0, 0, 0.55)),
			s.Padding(theme.Spacing.LG),
		)

		panel.Style(
			s.Width(s.Fill),
			s.MaxWidth(maxW),
			s.Gap(theme.Spacing.MD),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Radius(theme.Radius.XL),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 32, Color: s.RGBA(0, 0, 0, 0.35)}),
			theme.ModalPanelTransition,
			s.Enter(s.Opacity(0), s.Scale(0.96), s.Y(8)),
			s.Exit(s.Opacity(0), s.Scale(0.96), s.Y(8)),
		)

		scrollMaxH := opts.ScrollMaxHeight
		scrollable := scrollMaxH >= 0
		if scrollable {
			panel.Style(s.Padding(theme.Spacing.LG, 0, 0, 0))
		} else {
			panel.Style(s.Padding(theme.Spacing.LG))
		}

		if opts.Title != nil || (opts.CloseLabel != nil && !opts.PreventDismiss) {
			header := ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Gap(theme.Spacing.SM),
			)
			if scrollable {
				header = header.Style(s.Padding(0, theme.Spacing.LG))
			}
			header.Children(func() {
				if opts.Title != nil {
					ui.Text(opts.Title).Style(
						s.FontSize(theme.Typography.SizeLG),
						s.FontWeight(theme.Typography.WeightSemibold),
						s.TextColor(s.Palette.Text),
						s.Grow(1),
					)
				}
				if opts.CloseLabel != nil && !opts.PreventDismiss {
					Button(opts.CloseLabel, ButtonOptions{
						Variant:  ButtonGhost,
						Size:     ButtonSizeXS,
						Tooltip:  opts.CloseLabel,
						Shortcut: "Esc",
					}).OnClick(func() {
						open.Set(false)
					})
				}
			})
		}

		if content != nil {
			if scrollable {
				maxBodyFn := func() s.Length {
					if scrollMaxH > 0 {
						return s.Px(scrollMaxH)
					}
					winH := c.Size().Get().Height
					return s.Px(max(winH-theme.Spacing.SettingsModalChromeReserve, theme.Spacing.SettingsModalMinBodyHeight))
				}
				ui.ScrollView().Style(
					s.Width(s.Fill),
					s.MaxHeight(maxBodyFn),
				).Children(func() {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Padding(0, theme.Spacing.LG, theme.Spacing.LG, theme.Spacing.LG),
						s.Gap(theme.Spacing.SM),
					).Children(content)
				})
			} else {
				content()
			}
		}
	})
}
