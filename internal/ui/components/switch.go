package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/ui/theme"
)

const (
	switchWidth  float32 = 36
	switchHeight float32 = 20
	switchInset  float32 = 2
)

// Switch renders an exact tiny-cut style monochrome toggle switch built on ui.SwitchBase.
// When enabled, the track uses Accent (white in dark mode, black in light mode)
// and the knob dot uses AccentText (black in dark mode, white in light mode)
// so contrast is always crisp and unambiguous, with smooth 150ms knob & color interpolation.
func Switch(on *ui.Signal[bool], label string) ui.Element {
	pos := ui.AnimateTo(func() float32 {
		if on.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: theme.Motion.Standard, Ease: ui.EaseOut})

	sw := ui.SwitchBase(on).
		Style(
			s.Size(switchWidth, s.Px(switchHeight)),
			s.Radius(switchHeight/2),
			s.Cursor(s.CursorPointer),
			s.Shrink(0),
		)
	if label != "" {
		sw = sw.Label(label)
	}

	ui.Effect(func() {
		_ = pos.Get()
		sw.Repaint()
	})

	sw.Draw(func(p *ui.Painter, r ui.Rect) {
		t := p.Theme()
		v := pos.Peek()

		offTrack := t.Resolve(s.Palette.SurfaceHover)
		onTrack := t.Resolve(s.Palette.Accent)
		trackColor := offTrack.Mix(onTrack, v)
		p.Fill(r, trackColor, r.H/2)

		if v < 0.5 {
			borderColor := t.Resolve(s.Palette.Border).Alpha(1 - v*2)
			p.Border(r, borderColor, 1, r.H/2)
		}

		offKnob := t.Resolve(theme.ColorSwitchOffKnob)
		onKnob := t.Resolve(s.Palette.AccentText)
		knobColor := offKnob.Mix(onKnob, v)

		diameter := r.H - 2*switchInset
		knob := ui.Rect{
			X: r.X + switchInset + v*(r.W-r.H),
			Y: r.Y + switchInset,
			W: diameter,
			H: diameter,
		}
		p.Fill(knob, knobColor, diameter/2)
	})

	return sw
}
