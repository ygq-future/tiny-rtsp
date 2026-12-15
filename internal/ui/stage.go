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
		ui.Show(st.ReplayOpen, func() {
			renderReplayStage(st)
		}, func() {
			renderControlStrip(st)
			renderLivePreviewStage(st)
			renderTransportDeck(st)
		})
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
				Style:   []s.Attr{s.Width(theme.Spacing.ConnectBtnWidth)},
			}).OnClick(st.ToggleConnect)
		}, func() {
			components.Button(func() string { return st.T(i18n.KeyConnect) }, components.ButtonOptions{
				Variant:  components.ButtonPrimary,
				Size:     components.ButtonSizeSM,
				Disabled: func() bool { return !st.FFmpegReady.Get() || strings.TrimSpace(st.URLInput.Get()) == "" },
				Style:    []s.Attr{s.Width(theme.Spacing.ConnectBtnWidth)},
			}).OnClick(st.ToggleConnect)
		})
	})
}

func renderLivePreviewStage(st *AppState) {
	stageBox := ui.Box().
		Label("preview-stage").
		Style(
			s.Width(s.Fill),
			s.Grow(1),
			s.MinHeight(0),
			s.Position(s.Relative),
			s.Overflow(s.Clip),
			s.Background(theme.ColorPreviewStageBg),
			s.Align(s.Center),
			s.Justify(s.Center),
			theme.ColorTransition,
		).
		OnDragOver(func(_ draggedStreamPreset, over bool) {
			st.StageDragOver.Set(over)
		}).
		OnDrop(func(v draggedStreamPreset, _ ui.Point) {
			st.DropPresetToStage(v.preset)
		})

	stageBox.Children(func() {
		ui.Show(func() bool { return len(st.Panes.Get()) > 0 }, func() {
			gridStyle := s.Dynamic(func() s.Attr {
				n := len(st.Panes.Get())
				cols := 1
				rows := 1
				if n == 2 {
					cols = 2
					rows = 1
				} else if n >= 3 {
					cols = 2
					rows = 2
				}
				return s.Of(
					s.Columns(s.Repeat(cols, s.Fr(1))),
					s.Rows(s.Repeat(rows, s.Fr(1))),
				)
			})
			ui.Box().
				Label("pane-grid").
				Style(
					s.Width(s.Fill),
					s.Height(s.Fill),
					s.Padding(theme.Spacing.PaneGridGap),
					s.Gap(theme.Spacing.PaneGridGap),
					gridStyle,
				).
				Children(func() {
					ui.For(st.Panes, func(p *PaneState) string { return p.ID }, func(p *PaneState) {
						renderStreamPane(st, p)
					})
					ui.Show(func() bool { return len(st.Panes.Get()) == 3 }, func() {
						renderDropSlotHint(st)
					})
				})
		}, func() {
			renderStagePlaceholder(st)
		})

		// Drag-over visual drop indicator overlay
		ui.Show(st.StageDragOver, func() {
			ui.Box().
				IgnoreInput(true).
				Label("stage-drop-overlay").
				Style(
					s.Position(s.Absolute),
					s.Top(theme.Spacing.MD),
					s.Right(theme.Spacing.MD),
					s.Bottom(theme.Spacing.MD),
					s.Left(theme.Spacing.MD),
					s.Radius(theme.Radius.LG),
					s.BorderWidth(2),
					s.BorderColor(theme.ColorDropBorder),
					s.Background(theme.ColorDropOverlayBg),
					s.Align(s.Center),
					s.Justify(s.Center),
					theme.DropZoneTransition,
					s.Enter(s.Opacity(0), s.Scale(0.98)),
					s.Exit(s.Opacity(0), s.Scale(0.98)),
				).
				Children(func() {
					ui.Column().Style(s.Align(s.Center), s.Gap(theme.Spacing.SM)).Children(func() {
						ui.Icon(icons.Stream).Style(s.Size(24, 24), s.TextColor(s.Palette.Text))
						ui.Text(func() string { return st.T(i18n.KeyDropToPlay) }).Style(
							s.FontSize(theme.Typography.SizeMD),
							s.FontWeight(theme.Typography.WeightMedium),
							s.TextColor(s.Palette.Text),
						)
					})
				})
		})
	})
}

func renderDropSlotHint(st *AppState) {
	ui.Box().
		Label("drop-slot-hint").
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Radius(theme.Radius.MD),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Background(s.Palette.Surface),
			s.Align(s.Center),
			s.Justify(s.Center),
			theme.GridPaneTransition,
			s.Enter(s.Opacity(0), s.Scale(0.96)),
			s.Exit(s.Opacity(0), s.Scale(0.96)),
		).
		Children(func() {
			ui.Column().Style(s.Align(s.Center), s.Gap(theme.Spacing.XS)).Children(func() {
				ui.Icon(icons.Plus).Style(s.Size(18, 18), s.TextColor(s.Palette.TextMuted))
				ui.Text(func() string { return st.T(i18n.KeyDropSlotHint) }).Style(
					s.FontSize(theme.Typography.SizeXS),
					s.TextColor(s.Palette.TextMuted),
				)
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
	activePaneRec := func() bool {
		if p := st.ActivePane(); p != nil {
			return p.Recording.Get()
		}
		return st.Recording.Get()
	}
	activePanePaused := func() bool {
		if p := st.ActivePane(); p != nil {
			return p.PreviewPaused.Get()
		}
		return st.PreviewPaused.Get()
	}
	activePaneMuted := func() bool {
		if p := st.ActivePane(); p != nil {
			return p.Muted.Get()
		}
		return st.Muted.Get()
	}
	activePaneConnected := func() bool {
		if p := st.ActivePane(); p != nil {
			return p.Connected.Get()
		}
		return st.Connected.Get()
	}
	activePaneHasFrame := func() bool {
		if p := st.ActivePane(); p != nil {
			return p.HasFrame.Get()
		}
		return st.HasFrame.Get()
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(theme.Spacing.TransportDeckHeight),
		s.Shrink(0),
		s.Padding(0, theme.Spacing.MD),
		s.Gap(theme.Spacing.SM),
		s.Align(s.Center),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border),
		theme.ColorTransition,
	).Children(func() {
		// Left zone (balanced flex basis=0): Pause/Play Preview, Mute/Unmute, Snapshot
		ui.Row().Label("deck-left").Style(
			s.Grow(1),
			s.Basis(0),
			s.MinWidth(0),
			s.Gap(theme.Spacing.XS),
			s.Align(s.Center),
			s.Justify(s.Start),
		).Children(func() {
			playTip := func() string {
				if activePanePaused() {
					return st.T(i18n.KeyPlayPreview)
				}
				return st.T(i18n.KeyPausePreview)
			}
			components.IconButton(func() *ui.SVG {
				if activePanePaused() {
					return icons.Play
				}
				return icons.Pause
			}, 14, playTip, components.ButtonOptions{
				Variant:  components.ButtonDefault,
				Size:     components.ButtonSizeSM,
				Disabled: func() bool { return !activePaneConnected() },
				Tooltip:  playTip,
				Shortcut: "Space",
			}).OnClick(st.TogglePreviewPause)

			muteTip := func() string {
				if activePaneMuted() {
					return st.T(i18n.KeyUnmute)
				}
				return st.T(i18n.KeyMute)
			}
			components.IconButton(func() *ui.SVG {
				if activePaneMuted() {
					return icons.VolumeOff
				}
				return icons.VolumeOn
			}, 14, muteTip, components.ButtonOptions{
				Variant:  components.ButtonDefault,
				Size:     components.ButtonSizeSM,
				Disabled: func() bool { return !activePaneConnected() },
				Tooltip:  muteTip,
				Shortcut: "M",
			}).OnClick(st.ToggleMute)

			components.IconButton(icons.Camera, 14, func() string { return st.T(i18n.KeySnapshot) }, components.ButtonOptions{
				Variant:  components.ButtonDefault,
				Size:     components.ButtonSizeSM,
				Disabled: func() bool { return !activePaneHasFrame() },
				Tooltip:  func() string { return st.T(i18n.KeySnapshot) },
				Shortcut: "S",
			}).OnClick(st.SaveSnapshot)
		})

		// Center zone (fixed widths): REC/STOP + tabular duration & accurate size + optional REC ALL
		ui.Row().Label("deck-center").Style(
			s.Shrink(0),
			s.Gap(10),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Show(activePaneRec, func() {
				btn := components.Button(func() string { return "" }, components.ButtonOptions{
					Variant:  components.ButtonDanger,
					Size:     components.ButtonSizeMD,
					Tooltip:  func() string { return st.T(i18n.KeyStopRec) },
					Shortcut: "R",
					Style:    []s.Attr{s.Width(theme.Spacing.TransportRecBtnWidth), s.Gap(7)},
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
						return !st.FFmpegReady.Get() || (!activePaneConnected() && strings.TrimSpace(st.URLInput.Get()) == "")
					},
					Tooltip:  func() string { return st.T(i18n.KeyStartRec) },
					Shortcut: "R",
					Style:    []s.Attr{s.Width(theme.Spacing.TransportRecBtnWidth), s.Gap(7)},
				}).OnClick(st.ToggleRecording)
				btn.Label(func() string { return st.T(i18n.KeyStartRec) }).Children(func() {
					ui.Box().Style(s.Size(8, 8), s.Radius(theme.Radius.Pill), s.Background(s.Palette.Danger))
					ui.Text(func() string { return st.T(i18n.KeyStartRec) }).Style(s.NoWrap(true))
				})
			})

			ui.Text(func() string {
				if p := st.ActivePane(); p != nil && p.Recording.Get() {
					return fmt.Sprintf("%s  ·  %s", FormatDuration(p.RecordDuration.Get()), FormatBytes(p.RecordBytes.Get()))
				}
				if st.Recording.Get() {
					return fmt.Sprintf("%s  ·  %s", FormatDuration(st.RecordDuration.Get()), FormatBytes(st.RecordBytes.Get()))
				}
				return "00:00:00  ·  0 B"
			}).Style(
				theme.MonoText,
				s.Width(theme.Spacing.TransportTimerWidth),
				s.TextAlign(s.Center),
				s.FontSize(theme.Typography.SizeSM),
				s.TextColor(s.Palette.TextMuted),
				s.When(st.Recording, s.TextColor(s.Palette.Text)),
				s.NoWrap(true),
			)

			ui.Show(func() bool { return len(st.Panes.Get()) > 1 }, func() {
				ui.Show(func() bool { return st.RecordingCount.Get() > 0 }, func() {
					components.Button(func() string { return st.T(i18n.KeyStopRecAll) }, components.ButtonOptions{
						Variant: components.ButtonDefault,
						Size:    components.ButtonSizeSM,
						Style:   []s.Attr{s.Width(theme.Spacing.TransportMultiRecBtnWidth)},
					}).OnClick(st.ToggleRecordingAll)
				}, func() {
					components.Button(func() string { return st.T(i18n.KeyRecAll) }, components.ButtonOptions{
						Variant:  components.ButtonDefault,
						Size:     components.ButtonSizeSM,
						Disabled: func() bool { return !st.FFmpegReady.Get() },
						Style:    []s.Attr{s.Width(theme.Spacing.TransportMultiRecBtnWidth)},
					}).OnClick(st.ToggleRecordingAll)
				})
			})
		})

		// Right zone (balanced flex basis=0 + fixed numeric slots): RAM + Bitrate + Open Folder
		ui.Row().Label("deck-right").Style(
			s.Grow(1),
			s.Basis(0),
			s.MinWidth(0),
			s.Gap(theme.Spacing.SM),
			s.Align(s.Center),
			s.Justify(s.End),
		).Children(func() {
			ui.Text(func() string {
				rssMB := float64(st.RSSBytes.Get()) / (1 << 20)
				if rssMB == 0 {
					return "RAM -- MB"
				}
				return fmt.Sprintf("RAM %.1f MB", rssMB)
			}).Style(
				theme.MonoText,
				s.Width(theme.Spacing.TransportRAMWidth),
				s.TextAlign(s.End),
				s.FontSize(theme.Typography.SizeXS),
				s.TextColor(s.Palette.TextMuted),
				s.NoWrap(true),
			)

			ui.Text(func() string {
				kbps := float64(st.BitrateBps.Get()) / 1024
				if kbps <= 0 {
					return "-- KB/s"
				}
				return fmt.Sprintf("%.0f KB/s", kbps)
			}).Style(
				theme.MonoText,
				s.Width(theme.Spacing.TransportBitrateWidth),
				s.TextAlign(s.End),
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
