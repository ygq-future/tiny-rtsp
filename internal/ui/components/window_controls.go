package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/ui/theme"
)

// WindowControlsConfig wires embedded rounded titlebar window control buttons.
type WindowControlsConfig struct {
	MinimizeLabel func() string
	MaximizeLabel func() string
	RestoreLabel  func() string
	CloseLabel    func() string
	IsMaximized   *ui.Signal[bool]
	OnMinimize    func()
	OnMaximize    func()
	OnClose       func()
}

// WindowControls renders embedded monochrome minimize, maximize/restore,
// and close buttons matching tiny-cut's compact rounded title bar chrome with smooth color transitions.
func WindowControls(cfg WindowControlsConfig) {
	ui.Row().Style(s.Gap(theme.Spacing.XS), s.Align(s.Center)).Children(func() {
		if cfg.OnMinimize != nil {
			btn := winCtrlBtn(cfg.MinimizeLabel, false).OnClick(cfg.OnMinimize)
			btn.Draw(func(p *ui.Painter, r ui.Rect) {
				fg := titleCtrlColor(p, false)
				y := r.Y + r.H/2
				p.Line(r.X+7, y, r.X+r.W-7, y, 1.25, fg)
			})
		}

		if cfg.OnMaximize != nil {
			maxLabel := func() string {
				if cfg.IsMaximized != nil && cfg.IsMaximized.Get() && cfg.RestoreLabel != nil {
					return cfg.RestoreLabel()
				}
				if cfg.MaximizeLabel != nil {
					return cfg.MaximizeLabel()
				}
				return ""
			}
			btn := winCtrlBtn(maxLabel, false).MaximizeButton().OnClick(cfg.OnMaximize)
			if cfg.IsMaximized != nil {
				ui.Effect(func() {
					_ = cfg.IsMaximized.Get()
					btn.Repaint()
				})
			}
			btn.Draw(func(p *ui.Painter, r ui.Rect) {
				fg := titleCtrlColor(p, false)
				if cfg.IsMaximized != nil && cfg.IsMaximized.Peek() {
					back := ui.Rect{X: r.X + 8.5, Y: r.Y + 6.5, W: 7.5, H: 7.5}
					front := ui.Rect{X: r.X + 6.5, Y: r.Y + 8.5, W: 7.5, H: 7.5}
					p.Border(back, fg, 1.1, 1.5)
					p.Fill(front, theme.ColorTitleBarBg, 1.5)
					p.Border(front, fg, 1.1, 1.5)
					return
				}
				box := ui.Rect{X: r.X + 7, Y: r.Y + 7, W: r.W - 14, H: r.H - 14}
				p.Border(box, fg, 1.2, 1.5)
			})
		}

		if cfg.OnClose != nil {
			btn := winCtrlBtn(cfg.CloseLabel, true).OnClick(cfg.OnClose)
			btn.Draw(func(p *ui.Painter, r ui.Rect) {
				fg := titleCtrlColor(p, true)
				pad := float32(7.5)
				var path ui.Path
				path.MoveTo(r.X+pad, r.Y+pad).LineTo(r.X+r.W-pad, r.Y+r.H-pad)
				path.MoveTo(r.X+r.W-pad, r.Y+pad).LineTo(r.X+pad, r.Y+r.H-pad)
				p.StrokePath(&path, 1.25, fg)
			})
		}
	})
}

func winCtrlBtn(labelFn func() string, isClose bool) ui.Element {
	hoverStyle := s.Hover(s.Background(theme.ColorControlHover), s.TextColor(s.Palette.Text))
	pressStyle := s.Pressed(s.Background(theme.ColorControlPressed), s.TextColor(s.Palette.Text))
	if isClose {
		hoverStyle = s.Hover(s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff")))
		pressStyle = s.Pressed(s.Background(theme.ColorRecPressed), s.TextColor(s.Hex("#ffffff")))
	}
	btn := ui.ButtonBase().
		Label(labelFn).
		Style(
			s.Size(24, 24),
			s.Radius(theme.Radius.MD),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
			s.Background(s.Transparent),
			s.TextColor(theme.ColorTitleBarBtnText),
			theme.ColorTransition,
			hoverStyle,
			pressStyle,
		)
	if labelFn != nil {
		AttachTooltip(btn, labelFn, "")
	}
	return btn
}

func titleCtrlColor(p *ui.Painter, isClose bool) s.Color {
	if isClose && (p.Hovered() || p.Pressed()) {
		return s.Hex("#ffffff")
	}
	if p.Hovered() || p.Pressed() {
		return s.Palette.Text
	}
	return theme.ColorTitleBarBtnText
}
