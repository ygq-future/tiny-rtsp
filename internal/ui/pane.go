package ui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/i18n"
	"tiny-rtsp/internal/media"
	"tiny-rtsp/internal/settings"
	"tiny-rtsp/internal/ui/components"
	"tiny-rtsp/internal/ui/icons"
	"tiny-rtsp/internal/ui/theme"
)

// computeContainRect returns the centered letterbox rectangle (x, y, w, h) occupied by
// a srcW×srcH video fitted with ui.Contain inside a boxW×boxH container.
func computeContainRect(boxW, boxH float32, srcW, srcH int) (x, y, w, h float32) {
	if boxW <= 0 || boxH <= 0 {
		return 0, 0, 0, 0
	}
	if srcW <= 0 || srcH <= 0 {
		return 0, 0, boxW, boxH
	}
	scaleX := boxW / float32(srcW)
	scaleY := boxH / float32(srcH)
	scale := min(scaleX, scaleY)
	w = float32(srcW) * scale
	h = float32(srcH) * scale
	x = (boxW - w) / 2
	y = (boxH - h) / 2
	return x, y, w, h
}

// scaledTimestampFontSize scales the configured OSD font size (18/24/32) to the live
// preview display height so on-screen preview matches recorded burn-in proportions.
func scaledTimestampFontSize(cfgSize int, videoDisplayH float32, srcH int) float32 {
	base := float32(cfgSize)
	if base <= 0 {
		base = 24
	}
	if srcH > 0 && videoDisplayH > 0 {
		base *= videoDisplayH / float32(srcH)
	}
	if base < 10 {
		return 10
	}
	if base > 36 {
		return 36
	}
	return base
}

func renderStreamPane(st *AppState, pane *PaneState) {
	isFocusedMulti := func() bool {
		return len(st.Panes.Get()) > 1 && st.ActivePaneID.Get() == pane.ID
	}

	paneBox := ui.Box().
		Label(func() string {
			if name := strings.TrimSpace(pane.StreamName.Get()); name != "" {
				return name
			}
			return pane.ID
		}).
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Position(s.Relative),
			s.Overflow(s.Clip),
			s.Background(theme.ColorPreviewStageBg),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorPaneBorder),
			s.When(isFocusedMulti, s.BorderColor(theme.ColorPaneActiveBorder)),
			s.Radius(theme.Radius.MD),
			theme.GridPaneTransition,
			s.Enter(s.Opacity(0), s.Scale(0.96)),
			s.Exit(s.Opacity(0), s.Scale(0.96)),
		).
		OnClick(func() { st.FocusPane(pane.ID) })

	paneBox.Children(func() {
		videoWrap := ui.Box().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Position(s.Relative),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Overflow(s.Clip),
		)

		videoWrap.Children(func() {
			ui.Show(pane.HasFrame, func() {
				ui.Image(pane.Bitmap).Fit(ui.Contain).Style(
					s.Width(s.Fill),
					s.Height(s.Fill),
				)
			}, func() {
				renderPanePlaceholder(st, pane)
			})

			// Live Timestamp OSD Preview Overlay rendered inside exact contained video rect.
			ui.Show(func() bool {
				return pane.HasFrame.Get() && st.TimestampEnabled.Get()
			}, func() {
				rectStyle := s.Dynamic(func() s.Attr {
					sz := videoWrap.Size().Get()
					sw, sh := pane.ResW.Get(), pane.ResH.Get()
					rx, ry, rw, rh := computeContainRect(sz.Width, sz.Height, sw, sh)
					pad := max(float32(6), rh*0.025)
					var justAttr, alignAttr s.Attr
					switch st.TimestampPosition.Get() {
					case settings.PosTopLeft:
						justAttr = s.Justify(s.Start)
						alignAttr = s.Align(s.Start)
					case settings.PosTopRight:
						justAttr = s.Justify(s.Start)
						alignAttr = s.Align(s.End)
					case settings.PosBottomRight:
						justAttr = s.Justify(s.End)
						alignAttr = s.Align(s.End)
					default:
						justAttr = s.Justify(s.End)
						alignAttr = s.Align(s.Start)
					}
					return s.Of(
						s.Left(rx),
						s.Top(ry),
						s.Width(rw),
						s.Height(rh),
						s.Padding(pad),
						justAttr,
						alignAttr,
					)
				})

				fontStyle := s.Dynamic(func() s.Attr {
					sz := videoWrap.Size().Get()
					sw, sh := pane.ResW.Get(), pane.ResH.Get()
					_, _, _, rh := computeContainRect(sz.Width, sz.Height, sw, sh)
					return s.FontSize(scaledTimestampFontSize(st.TimestampFontSize.Get(), rh, sh))
				})

				ui.Box().
					IgnoreInput(true).
					Style(
						s.Position(s.Absolute),
						s.Direction(s.Vertical),
						rectStyle,
					).
					Children(func() {
						ui.Box().
							Label("live-timestamp-osd").
							Style(
								s.Padding(3, 7),
								s.Radius(theme.Radius.SM),
								s.Background(theme.ColorTimestampBg),
								theme.OverlayPillTransition,
								s.Enter(s.Opacity(0)),
								s.Exit(s.Opacity(0)),
							).
							Children(func() {
								ui.Text(st.ClockText).Style(
									theme.MonoText,
									fontStyle,
									s.FontWeight(theme.Typography.WeightMedium),
									s.TextColor(theme.ColorTimestampText),
									s.NoWrap(true),
								)
							})
					})
			})
		})

		// Top-left Live telemetry HUD pill
		ui.Show(pane.Connected, func() {
			ui.Row().Style(
				theme.StageOverlayPill,
				s.Position(s.Absolute),
				s.Top(theme.Spacing.SM),
				s.Left(theme.Spacing.SM),
				s.Gap(6),
				s.Enter(s.Opacity(0), s.Y(-4)),
				s.Exit(s.Opacity(0), s.Y(-4)),
			).Children(func() {
				ui.Box().Style(
					s.Size(theme.Spacing.StatusDotSize, s.Px(theme.Spacing.StatusDotSize)),
					s.Radius(theme.Radius.Pill),
					s.Background(s.Palette.Success),
					theme.ColorTransition,
					s.When(func() bool {
						return pane.PreviewPaused.Get() || pane.ConnState.Get() == media.StateConnecting || pane.ConnState.Get() == media.StateReconnecting
					}, s.Background(s.Palette.Warning)),
					s.When(func() bool { return pane.ConnState.Get() == media.StateError }, s.Background(s.Palette.Danger)),
				)
				ui.Show(func() bool { return len(st.Panes.Get()) > 1 && strings.TrimSpace(pane.StreamName.Get()) != "" }, func() {
					ui.Text(pane.StreamName).Style(
						s.FontSize(theme.Typography.SizeXS),
						s.FontWeight(theme.Typography.WeightMedium),
						s.MaxWidth(110),
						s.SingleLine(true),
					)
				})
				ui.Text(func() string {
					w, h := pane.ResW.Get(), pane.ResH.Get()
					fps := pane.FPS.Get()
					if w > 0 && h > 0 {
						return fmt.Sprintf("LIVE · %d×%d · %.1f fps", w, h, fps)
					}
					return st.T(i18n.KeyStatusConnecting)
				}).Style(theme.MonoText, s.FontSize(theme.Typography.SizeXS), s.NoWrap(true))
			})
		})

		// Top-right Recording Red Dot badge + Per-pane Record & Close controls
		ui.Row().Style(
			s.Position(s.Absolute),
			s.Top(theme.Spacing.SM),
			s.Right(theme.Spacing.SM),
			s.Gap(theme.Spacing.XS),
			s.Align(s.Center),
		).Children(func() {
			ui.Show(pane.Recording, func() {
				ui.Row().
					Label("pane-rec-indicator").
					Style(
						theme.StageOverlayPill,
						s.Gap(6),
						s.Enter(s.Opacity(0), s.Y(-4)),
						s.Exit(s.Opacity(0), s.Y(-4)),
					).
					Children(func() {
						ui.Box().Style(
							s.Size(7, 7),
							s.Radius(theme.Radius.Pill),
							s.Background(s.Palette.Danger),
						)
						ui.Text(func() string {
							return fmt.Sprintf("REC %s", FormatDuration(pane.RecordDuration.Get()))
						}).Style(theme.MonoText, s.FontSize(theme.Typography.SizeXS), s.FontWeight(theme.Typography.WeightSemibold), s.NoWrap(true))
					})
			})

			recTip := func() string {
				if pane.Recording.Get() {
					return st.T(i18n.KeyStopRecPane)
				}
				return st.T(i18n.KeyRecPane)
			}
			recBtn := ui.ButtonBase().
				Label(recTip).
				Disabled(func() bool { return !st.FFmpegReady.Get() || !pane.Connected.Get() }).
				Style(
					s.Size(24, 24),
					s.Radius(theme.Radius.MD),
					s.Background(theme.ColorPreviewOverlayBg),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorPreviewOverlayBdr),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					theme.ColorTransition,
					s.Hover(s.Background(theme.ColorControlHover), s.BorderColor(theme.ColorBorderHover)),
					s.When(pane.Recording.Get, s.BorderColor(s.Palette.Danger)),
				).
				OnClick(func() { st.ToggleRecordingPane(pane.ID) }).
				Children(func() {
					ui.Box().Style(
						s.Size(8, 8),
						s.Radius(theme.Radius.Pill),
						s.Background(s.Palette.Danger),
						s.When(pane.Recording.Get, s.Radius(1.5)),
					)
				})
			components.AttachTooltip(recBtn, recTip, "")

			components.IconButton(icons.Close, 12, func() string { return st.T(i18n.KeyClosePane) }, components.ButtonOptions{
				Variant: components.ButtonDefault,
				Size:    components.ButtonSizeXS,
				Tooltip: func() string { return st.T(i18n.KeyClosePane) },
				Style: []s.Attr{
					s.Size(24, 24),
					s.Background(theme.ColorPreviewOverlayBg),
					s.BorderColor(theme.ColorPreviewOverlayBdr),
				},
			}).OnClick(func() { st.ClosePane(pane.ID) })
		})

		// Bottom error pill if an error occurred on this pane
		ui.Show(func() bool { return strings.TrimSpace(pane.LastError.Get()) != "" }, func() {
			ui.Row().Style(
				theme.StageOverlayPill,
				s.Position(s.Absolute),
				s.Bottom(theme.Spacing.SM),
				s.Left(theme.Spacing.SM),
				s.BorderColor(s.Palette.Danger),
				s.MaxWidth(420),
				s.Gap(theme.Spacing.SM),
				s.Enter(s.Opacity(0), s.Y(4)),
				s.Exit(s.Opacity(0), s.Y(4)),
			).Children(func() {
				ui.Box().Style(s.Size(theme.Spacing.StatusDotSize, s.Px(theme.Spacing.StatusDotSize)), s.Radius(theme.Radius.Pill), s.Background(s.Palette.Danger), s.Shrink(0))
				ui.Text(pane.LastError).Style(theme.MonoText, s.FontSize(theme.Typography.SizeXS), s.TextColor(s.Palette.Danger), s.SingleLine(true))
			})
		})
	})
}

func renderPanePlaceholder(st *AppState, pane *PaneState) {
	titleFn := func() string {
		if !st.FFmpegReady.Get() {
			return st.T(i18n.KeyStageFFmpegMissing)
		}
		if pane.Connected.Get() {
			if pane.BackgroundShed.Get() || (st.WindowHidden.Get() && st.PausePreviewBg.Get()) {
				return st.T(i18n.KeyStagePausedBg)
			}
			if pane.PreviewPaused.Get() {
				return st.T(i18n.KeyStagePausedUser)
			}
			return st.T(i18n.KeyStageConnecting)
		}
		return st.T(i18n.KeyStageEmptyTitle)
	}

	ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(theme.Spacing.LG)).Children(func() {
		ui.Box().Style(
			s.Size(36, 36),
			s.Radius(theme.Radius.Pill),
			s.Background(theme.ColorSurfaceElevated),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Align(s.Center),
			s.Justify(s.Center),
			theme.ColorTransition,
		).Children(func() {
			ui.Icon(icons.Stream).Style(s.Size(18, 18), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(titleFn).Style(
			s.FontSize(theme.Typography.SizeSM),
			s.FontWeight(theme.Typography.WeightMedium),
			s.TextColor(s.Palette.Text),
		)
	})
}
