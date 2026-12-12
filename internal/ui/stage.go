package ui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/i18n"
	"tiny-rtsp/internal/settings"
	"tiny-rtsp/internal/ui/components"
	"tiny-rtsp/internal/ui/icons"
	"tiny-rtsp/internal/ui/theme"
)

func renderStageArea(st *AppState) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		renderControlStrip(st)
		renderLivePreviewStage(st)
		renderTransportDeck(st)
	})
}

func renderControlStrip(st *AppState) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(theme.Spacing.ControlStripHeight),
		s.Shrink(0),
		s.Padding(0, theme.Spacing.MD),
		s.Gap(theme.Spacing.SM),
		s.Align(s.Center),
		s.Background(s.Palette.Background),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
		theme.ColorTransition,
	).Children(func() {
		ui.TextInput(st.URLInput).
			Placeholder(func() string { return st.T(i18n.KeyURLPlaceholder) }).
			OnSubmit(func() {
				if !st.Connected.Peek() {
					st.ToggleConnect()
				}
			}).
			Label("RTSP URL").
			Style(
				s.Grow(1),
				s.MinWidth(0),
				s.Height(28),
				s.Background(theme.ColorSurfaceElevated),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Radius(theme.Radius.MD),
				theme.MonoText,
				s.FontSize(theme.Typography.SizeSM),
				theme.ColorTransition,
				s.Hover(s.BorderColor(theme.ColorBorderHover)),
				s.Focused(s.BorderColor(s.Palette.Focus)),
			)

		// TCP / UDP toggle pill
		components.Button(func() string {
			return strings.ToUpper(string(st.Transport.Get()))
		}, components.ButtonOptions{
			Variant: components.ButtonDefault,
			Size:    components.ButtonSizeSM,
			Tooltip: func() string { return "RTSP Transport (TCP / UDP)" },
			Style:   []s.Attr{s.Width(54), theme.MonoText, s.FontSize(theme.Typography.SizeXS)},
		}).OnClick(func() {
			if st.Transport.Peek() == settings.TransportTCP {
				st.Transport.Set(settings.TransportUDP)
			} else {
				st.Transport.Set(settings.TransportTCP)
			}
			st.PersistSettings()
		})

		ui.Show(st.Connected, func() {
			components.Button(func() string { return st.T(i18n.KeyDisconnect) }, components.ButtonOptions{
				Variant: components.ButtonDefault,
				Size:    components.ButtonSizeSM,
				Style:   []s.Attr{s.MinWidth(84)},
			}).OnClick(st.ToggleConnect)
		}, func() {
			components.Button(func() string { return st.T(i18n.KeyConnect) }, components.ButtonOptions{
				Variant:  components.ButtonPrimary,
				Size:     components.ButtonSizeSM,
				Disabled: func() bool { return !st.FFmpegReady.Get() || strings.TrimSpace(st.URLInput.Get()) == "" },
				Style:    []s.Attr{s.MinWidth(84)},
			}).OnClick(st.ToggleConnect)
		})
	})
}

func renderLivePreviewStage(st *AppState) {
	ui.Box().Style(
		s.Width(s.Fill),
		s.Grow(1),
		s.MinHeight(0),
		s.Position(s.Relative),
		s.Overflow(s.Clip),
		s.Background(theme.ColorPreviewStageBg),
		s.Align(s.Center),
		s.Justify(s.Center),
		theme.ColorTransition,
	).Children(func() {
		ui.Show(st.HasFrame, func() {
			ui.Image(st.Bitmap).Fit(ui.Contain).Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
			)
		}, func() {
			renderStagePlaceholder(st)
		})

		// Top-left Live telemetry HUD pill
		ui.Show(st.Connected, func() {
			ui.Row().Style(
				theme.StageOverlayPill,
				s.Position(s.Absolute),
				s.Top(theme.Spacing.MD),
				s.Left(theme.Spacing.MD),
				s.Gap(6),
				s.Enter(s.Opacity(0), s.Y(-4)),
				s.Exit(s.Opacity(0), s.Y(-4)),
			).Children(func() {
				ui.Box().Style(
					s.Size(theme.Spacing.StatusDotSize, s.Px(theme.Spacing.StatusDotSize)),
					s.Radius(theme.Radius.Pill),
					s.Background(s.Palette.Success),
					theme.ColorTransition,
					s.When(st.PreviewPaused.Get, s.Background(s.Palette.Warning)),
				)
				ui.Text(func() string {
					w, h := st.ResW.Get(), st.ResH.Get()
					fps := st.FPS.Get()
					if w > 0 && h > 0 {
						return fmt.Sprintf("LIVE · %d×%d · %.1f fps", w, h, fps)
					}
					return st.T(i18n.KeyStatusConnecting)
				}).Style(theme.MonoText, s.FontSize(theme.Typography.SizeXS), s.NoWrap(true))
			})
		})

		// Top-right Recording HUD pill
		ui.Show(st.Recording, func() {
			ui.Row().Style(
				theme.StageOverlayPill,
				s.Position(s.Absolute),
				s.Top(theme.Spacing.MD),
				s.Right(theme.Spacing.MD),
				s.Gap(6),
				s.Enter(s.Opacity(0), s.Y(-4)),
				s.Exit(s.Opacity(0), s.Y(-4)),
			).Children(func() {
				ui.Box().Style(
					s.Size(7, 7),
					s.Radius(theme.Radius.Pill),
					s.Background(s.Palette.Danger),
				)
				ui.Text(func() string {
					return fmt.Sprintf("REC %s", FormatDuration(st.RecordDuration.Get()))
				}).Style(theme.MonoText, s.FontSize(theme.Typography.SizeXS), s.FontWeight(theme.Typography.WeightSemibold), s.NoWrap(true))
			})
		})

		// Live Timestamp OSD Preview Badge (mirrors selected corner)
		ui.Show(func() bool {
			return st.HasFrame.Get() && st.TimestampEnabled.Get()
		}, func() {
			posStyle := s.Dynamic(func() s.Attr {
				switch st.TimestampPosition.Get() {
				case settings.PosTopLeft:
					return s.Of(s.Top(44), s.Left(theme.Spacing.MD))
				case settings.PosTopRight:
					return s.Of(s.Top(44), s.Right(theme.Spacing.MD))
				case settings.PosBottomRight:
					return s.Of(s.Bottom(theme.Spacing.MD), s.Right(theme.Spacing.MD))
				default:
					return s.Of(s.Bottom(theme.Spacing.MD), s.Left(theme.Spacing.MD))
				}
			})
			ui.Box().Style(
				s.Position(s.Absolute),
				posStyle,
				s.Padding(4, 8),
				s.Radius(theme.Radius.SM),
				s.Background(s.RGBA(0, 0, 0, 0.62)),
				theme.OverlayPillTransition,
				s.Enter(s.Opacity(0)),
				s.Exit(s.Opacity(0)),
			).Children(func() {
				ui.Text(st.ClockText).Style(
					theme.MonoText,
					s.FontSize(theme.Typography.SizeSM),
					s.FontWeight(theme.Typography.WeightMedium),
					s.TextColor(s.Hex("#fafafa")),
					s.NoWrap(true),
				)
			})
		})

		// Bottom error pill if an error occurred
		ui.Show(func() bool { return strings.TrimSpace(st.LastError.Get()) != "" }, func() {
			ui.Row().Style(
				theme.StageOverlayPill,
				s.Position(s.Absolute),
				s.Bottom(theme.Spacing.MD),
				s.BorderColor(s.Palette.Danger),
				s.MaxWidth(520),
				s.Gap(theme.Spacing.SM),
				s.Enter(s.Opacity(0), s.Y(4)),
				s.Exit(s.Opacity(0), s.Y(4)),
			).Children(func() {
				ui.Box().Style(s.Size(theme.Spacing.StatusDotSize, s.Px(theme.Spacing.StatusDotSize)), s.Radius(theme.Radius.Pill), s.Background(s.Palette.Danger), s.Shrink(0))
				ui.Text(st.LastError).Style(theme.MonoText, s.FontSize(theme.Typography.SizeXS), s.TextColor(s.Palette.Danger), s.SingleLine(true))
			})
		})
	})
}

func renderStagePlaceholder(st *AppState) {
	titleFn := func() string {
		if !st.FFmpegReady.Get() {
			return st.T(i18n.KeyStageFFmpegMissing)
		}
		if st.Connected.Get() {
			if st.WindowHidden.Get() && st.PausePreviewBg.Get() {
				return st.T(i18n.KeyStagePausedBg)
			}
			if st.PreviewPaused.Get() {
				return st.T(i18n.KeyStagePausedUser)
			}
			return st.T(i18n.KeyStageConnecting)
		}
		return st.T(i18n.KeyStageEmptyTitle)
	}

	hintFn := func() string {
		if !st.FFmpegReady.Get() {
			return st.T(i18n.KeyStageFFmpegHint)
		}
		return st.T(i18n.KeyStageEmptyHint)
	}

	ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(theme.Spacing.XL)).Children(func() {
		ui.Box().Style(
			s.Size(44, 44),
			s.Radius(theme.Radius.Pill),
			s.Background(theme.ColorSurfaceElevated),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Align(s.Center),
			s.Justify(s.Center),
			theme.ColorTransition,
		).Children(func() {
			ui.Icon(icons.Stream).Style(s.Size(20, 20), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(titleFn).Style(
			s.FontSize(theme.Typography.SizeMD),
			s.FontWeight(theme.Typography.WeightMedium),
			s.TextColor(s.Palette.Text),
		)
		ui.Text(hintFn).Style(
			s.FontSize(theme.Typography.SizeSM),
			s.TextColor(s.Palette.TextMuted),
		)
	})
}

func renderTransportDeck(st *AppState) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(theme.Spacing.TransportDeckHeight),
		s.Shrink(0),
		s.Padding(0, theme.Spacing.MD),
		s.Gap(10),
		s.Align(s.Center),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border),
		theme.ColorTransition,
	).Children(func() {
		// Left controls: Pause/Play Preview, Mute/Unmute, Snapshot
		ui.Row().Style(s.Gap(theme.Spacing.XS), s.Align(s.Center), s.Shrink(0)).Children(func() {
			playTip := func() string {
				if st.PreviewPaused.Get() {
					return st.T(i18n.KeyPlayPreview)
				}
				return st.T(i18n.KeyPausePreview)
			}
			components.IconButton(func() *ui.SVG {
				if st.PreviewPaused.Get() {
					return icons.Play
				}
				return icons.Pause
			}, 14, playTip, components.ButtonOptions{
				Variant:  components.ButtonDefault,
				Size:     components.ButtonSizeSM,
				Disabled: func() bool { return !st.Connected.Get() },
				Tooltip:  playTip,
				Shortcut: "Space",
			}).OnClick(st.TogglePreviewPause)

			muteTip := func() string {
				if st.Muted.Get() {
					return st.T(i18n.KeyUnmute)
				}
				return st.T(i18n.KeyMute)
			}
			components.IconButton(func() *ui.SVG {
				if st.Muted.Get() {
					return icons.VolumeOff
				}
				return icons.VolumeOn
			}, 14, muteTip, components.ButtonOptions{
				Variant:  components.ButtonDefault,
				Size:     components.ButtonSizeSM,
				Disabled: func() bool { return !st.Connected.Get() },
				Tooltip:  muteTip,
				Shortcut: "M",
			}).OnClick(st.ToggleMute)

			components.IconButton(icons.Camera, 14, func() string { return st.T(i18n.KeySnapshot) }, components.ButtonOptions{
				Variant:  components.ButtonDefault,
				Size:     components.ButtonSizeSM,
				Disabled: func() bool { return !st.HasFrame.Get() },
				Tooltip:  func() string { return st.T(i18n.KeySnapshot) },
				Shortcut: "S",
			}).OnClick(st.SaveSnapshot)
		})

		ui.Spacer()

		// Center controls: Prominent REC / STOP button + elapsed + file size
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Shrink(0)).Children(func() {
			ui.Show(st.Recording, func() {
				btn := components.Button(func() string { return "" }, components.ButtonOptions{
					Variant:  components.ButtonDanger,
					Size:     components.ButtonSizeMD,
					Tooltip:  func() string { return st.T(i18n.KeyStopRec) },
					Shortcut: "R",
					Style:    []s.Attr{s.Gap(7)},
				}).OnClick(st.ToggleRecording)
				btn.Label(func() string { return st.T(i18n.KeyStopRec) }).Children(func() {
					ui.Box().Style(s.Size(8, 8), s.Radius(1.5), s.Background(theme.ColorRecText))
					ui.Text(func() string { return st.T(i18n.KeyStopRec) }).Style(s.NoWrap(true))
				})
			}, func() {
				btn := components.Button(func() string { return "" }, components.ButtonOptions{
					Variant: components.ButtonPrimary,
					Size:    components.ButtonSizeMD,
					Disabled: func() bool {
						return !st.FFmpegReady.Get() || (!st.Connected.Get() && strings.TrimSpace(st.URLInput.Get()) == "")
					},
					Tooltip:  func() string { return st.T(i18n.KeyStartRec) },
					Shortcut: "R",
					Style:    []s.Attr{s.Gap(7)},
				}).OnClick(st.ToggleRecording)
				btn.Label(func() string { return st.T(i18n.KeyStartRec) }).Children(func() {
					ui.Box().Style(s.Size(8, 8), s.Radius(theme.Radius.Pill), s.Background(s.Palette.Danger))
					ui.Text(func() string { return st.T(i18n.KeyStartRec) }).Style(s.NoWrap(true))
				})
			})

			ui.Text(func() string {
				if st.Recording.Get() {
					return fmt.Sprintf("%s  ·  %s", FormatDuration(st.RecordDuration.Get()), FormatBytes(st.RecordBytes.Get()))
				}
				return "00:00:00  ·  0 B"
			}).Style(
				theme.MonoText,
				s.FontSize(theme.Typography.SizeSM),
				s.TextColor(s.Palette.TextMuted),
				s.When(st.Recording, s.TextColor(s.Palette.Text)),
				s.NoWrap(true),
			)
		})

		ui.Spacer()

		// Right controls: Low-memory RAM + Bitrate telemetry + Open Folder
		ui.Row().Style(s.Gap(theme.Spacing.SM), s.Align(s.Center), s.Shrink(0)).Children(func() {
			ui.Text(func() string {
				rssMB := float64(st.RSSBytes.Get()) / (1 << 20)
				kbps := float64(st.BitrateBps.Get()) / 1024
				if rssMB == 0 {
					return "RAM -- MB"
				}
				if kbps > 0 {
					return fmt.Sprintf("RAM %.1f MB · %.0f KB/s", rssMB, kbps)
				}
				return fmt.Sprintf("RAM %.1f MB", rssMB)
			}).Style(
				theme.MonoText,
				s.FontSize(theme.Typography.SizeXS),
				s.TextColor(s.Palette.TextMuted),
				s.NoWrap(true),
			)

			components.IconButton(icons.Folder, 14, func() string { return st.T(i18n.KeyOpenFolder) }, components.ButtonOptions{
				Variant: components.ButtonDefault,
				Size:    components.ButtonSizeSM,
				Tooltip: func() string { return st.T(i18n.KeyOpenFolder) },
			}).OnClick(st.OpenOutputFolder)
		})
	})
}
