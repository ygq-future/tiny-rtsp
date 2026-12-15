package ui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/i18n"
	"tiny-rtsp/internal/media"
	"tiny-rtsp/internal/ui/assets"
	"tiny-rtsp/internal/ui/components"
	"tiny-rtsp/internal/ui/icons"
	"tiny-rtsp/internal/ui/theme"
)

func renderTitleBar(st *AppState) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(theme.Spacing.TitleBarHeight),
		s.Shrink(0),
		s.Padding(0, 10, 0, 12),
		s.Gap(theme.Spacing.SM),
		s.Align(s.Center),
		s.Background(theme.ColorTitleBarBg),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
		theme.ColorTransition,
	).Children(func() {
		// Left: Brand SVG mark + Title + Live Status Pill
		ui.Row().Style(s.Gap(theme.Spacing.SM), s.Align(s.Center), s.Shrink(0)).Children(func() {
			brandSVG := assets.MarkSVG
			if brandSVG == nil {
				brandSVG = icons.Brand
			}
			ui.Icon(brandSVG).Style(s.Size(16, 16), s.TextColor(s.Palette.Text))
			ui.Text(func() string { return st.T(i18n.KeyAppTitle) }).Style(
				s.FontSize(theme.Typography.SizeBase),
				s.FontWeight(theme.Typography.WeightSemibold),
				s.TextColor(s.Palette.Text),
				s.NoWrap(true),
			)
			renderTitleStatusPill(st)
		})

		// Center: Draggable titlebar spacer
		ui.Box().DragWindow().Style(s.Grow(1), s.Height(s.Fill))

		// Right: Animated toolbar icons + Embedded WindowControls
		ui.Row().Style(s.Gap(theme.Spacing.XS), s.Align(s.Center), s.Shrink(0)).Children(func() {
			components.IconButton(icons.Replay, 15, func() string { return st.T(i18n.KeyReplayMode) }, components.ButtonOptions{
				Variant: components.ButtonTitleBar,
				Size:    components.ButtonSizeXS,
				Active:  st.ReplayOpen,
				Tooltip: func() string { return st.T(i18n.KeyReplayMode) },
			}).OnClick(st.ToggleReplayMode)

			components.IconButton(icons.Sidebar, 15, func() string { return st.T(i18n.KeyToggleSidebar) }, components.ButtonOptions{
				Variant:  components.ButtonTitleBar,
				Size:     components.ButtonSizeXS,
				Active:   st.SidebarOpen,
				Tooltip:  func() string { return st.T(i18n.KeyToggleSidebar) },
				Shortcut: "Ctrl+B",
			}).OnClick(st.ToggleSidebar)

			components.IconButton(func() *ui.SVG {
				if st.SystemDark.Get() {
					return icons.Sun
				}
				return icons.Moon
			}, 15, func() string { return st.T(i18n.KeyToggleTheme) }, components.ButtonOptions{
				Variant: components.ButtonTitleBar,
				Size:    components.ButtonSizeXS,
				Tooltip: func() string { return st.T(i18n.KeyToggleTheme) },
			}).OnClick(func() {
				next := theme.ToggleDarkLight(st.ThemeMode.Peek(), st.SystemDark.Peek())
				st.ThemeMode.Set(next)
				st.PersistSettings()
			})

			if st.hooks.Window.OnHideTray != nil {
				components.IconButton(icons.Tray, 15, func() string { return st.T(i18n.KeyHideToTray) }, components.ButtonOptions{
					Variant: components.ButtonTitleBar,
					Size:    components.ButtonSizeXS,
					Tooltip: func() string { return st.T(i18n.KeyHideToTray) },
				}).OnClick(st.hooks.Window.OnHideTray)
			}

			components.IconButton(icons.Settings, 15, func() string { return st.T(i18n.KeyOpenSettings) }, components.ButtonOptions{
				Variant:  components.ButtonTitleBar,
				Size:     components.ButtonSizeXS,
				Active:   st.SettingsOpen,
				Tooltip:  func() string { return st.T(i18n.KeyOpenSettings) },
				Shortcut: "Ctrl+,",
			}).OnClick(func() {
				st.SettingsOpen.Update(func(v bool) bool { return !v })
			})

			w := st.hooks.Window
			if w.OnMinimize != nil || w.OnToggleMax != nil || w.OnClose != nil {
				ui.Box().Style(
					s.Size(1, 14),
					s.Margin(0, theme.Spacing.XS),
					s.Background(s.Palette.Border),
				)
				components.WindowControls(components.WindowControlsConfig{
					MinimizeLabel: func() string { return st.T(i18n.KeyWinMinimize) },
					MaximizeLabel: func() string { return st.T(i18n.KeyWinMaximize) },
					RestoreLabel:  func() string { return st.T(i18n.KeyWinRestore) },
					CloseLabel:    func() string { return st.T(i18n.KeyWinClose) },
					IsMaximized:   w.IsMaximized,
					OnMinimize:    w.OnMinimize,
					OnMaximize:    w.OnToggleMax,
					OnClose:       w.OnClose,
				})
			}
		})
	})
}

func renderTitleStatusPill(st *AppState) {
	dotColor := func() s.Color {
		if st.Recording.Get() {
			return s.Palette.Danger
		}
		switch st.ConnState.Get() {
		case media.StateLive:
			return s.Palette.Success
		case media.StateConnecting, media.StateReconnecting:
			return s.Palette.Warning
		case media.StateError:
			return s.Palette.Danger
		default:
			return s.Palette.TextMuted
		}
	}

	labelText := func() string {
		if st.Recording.Get() {
			if cnt := st.RecordingCount.Get(); cnt > 1 {
				return fmt.Sprintf("%s %d · %s", st.T(i18n.KeyStatusRec), cnt, FormatDuration(st.RecordDuration.Get()))
			}
			return fmt.Sprintf("%s %s", st.T(i18n.KeyStatusRec), FormatDuration(st.RecordDuration.Get()))
		}
		switch st.ConnState.Get() {
		case media.StateLive:
			if st.PreviewPaused.Get() {
				return st.T(i18n.KeyStatusPaused)
			}
			return st.T(i18n.KeyStatusLive)
		case media.StateConnecting:
			return st.T(i18n.KeyStatusConnecting)
		case media.StateReconnecting:
			return st.T(i18n.KeyStatusReconnecting)
		case media.StateError:
			return st.T(i18n.KeyStatusError)
		default:
			return st.T(i18n.KeyStatusIdle)
		}
	}

	ui.Row().Style(theme.BadgePill, s.Gap(6), s.Margin(0, 0, 0, 4)).Children(func() {
		ui.Box().Style(
			s.Size(theme.Spacing.StatusDotSize, s.Px(theme.Spacing.StatusDotSize)),
			s.Radius(theme.Radius.Pill),
			s.Background(dotColor),
			theme.ColorTransition,
			s.Shrink(0),
		)
		ui.Text(labelText).Style(
			theme.MonoText,
			s.FontSize(theme.Typography.SizeXS),
			s.FontWeight(theme.Typography.WeightMedium),
			s.NoWrap(true),
		)
	})
}
