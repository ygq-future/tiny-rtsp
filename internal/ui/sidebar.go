package ui

import (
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

func renderSidebar(st *AppState) {
	ui.Show(st.SidebarOpen, func() {
		ui.Column().Style(
			s.Width(theme.Spacing.SidebarWidth),
			s.Height(s.Fill),
			s.Shrink(0),
			s.Background(s.Palette.Surface),
			s.BorderWidth(0, 1, 0, 0),
			s.BorderColor(s.Palette.Border),
			s.Overflow(s.Clip),
			theme.SidebarTransition,
			s.Enter(s.Width(0), s.Opacity(0)),
			s.Exit(s.Width(0), s.Opacity(0)),
		).Children(func() {
			// Streams Section
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(10, 10)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Margin(0, 0, theme.Spacing.SM, 0)).Children(func() {
					ui.Text(func() string { return st.T(i18n.KeyStreamsHeader) }).Style(theme.SectionHeading, s.Grow(1))
					components.IconButton(icons.Plus, 14, func() string { return st.T(i18n.KeyAddStream) }, components.ButtonOptions{
						Variant: components.ButtonTitleBar,
						Size:    components.ButtonSizeXS,
						Tooltip: func() string { return st.T(i18n.KeyAddStream) },
					}).OnClick(st.OpenAddStreamModal)
				})

				ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Show(func() bool { return len(st.Streams.Get()) == 0 }, func() {
						ui.Text(func() string { return st.T(i18n.KeyStreamsEmpty) }).Style(
							s.FontSize(theme.Typography.SizeSM),
							s.TextColor(s.Palette.TextMuted),
							s.Padding(12, 4),
						)
					}, func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Spacing.XS)).Children(func() {
							ui.For(st.Streams, func(p settings.StreamPreset) string { return p.ID }, func(p settings.StreamPreset) {
								renderStreamItem(st, p)
							})
						})
					})
				})
			})

			ui.Divider()

			// Recent Recordings Section
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(10, 10)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Margin(0, 0, theme.Spacing.SM, 0)).Children(func() {
					ui.Text(func() string { return st.T(i18n.KeyRecentHeader) }).Style(theme.SectionHeading, s.Grow(1))
					components.IconButton(icons.Folder, 14, func() string { return st.T(i18n.KeyOpenFolder) }, components.ButtonOptions{
						Variant: components.ButtonTitleBar,
						Size:    components.ButtonSizeXS,
						Tooltip: func() string { return st.T(i18n.KeyOpenFolder) },
					}).OnClick(st.OpenOutputFolder)
				})

				ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Show(func() bool { return len(st.RecentFiles.Get()) == 0 }, func() {
						ui.Text(func() string { return st.T(i18n.KeyRecentEmpty) }).Style(
							s.FontSize(theme.Typography.SizeSM),
							s.TextColor(s.Palette.TextMuted),
							s.Padding(12, 4),
						)
					}, func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Spacing.XS)).Children(func() {
							ui.For(st.RecentFiles, func(f media.RecordingFile) string { return f.Path }, func(f media.RecordingFile) {
								renderRecordingItem(st, f)
							})
						})
					})
				})
			})
		})
	})
}

func renderStreamItem(st *AppState, p settings.StreamPreset) {
	isActive := func() bool {
		return st.Connected.Get() && strings.TrimSpace(st.URLInput.Get()) == strings.TrimSpace(p.URL)
	}
	masked := settings.MaskRTSPURL(p.URL)

	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(7, 8),
		s.Radius(theme.Radius.MD),
		s.Align(s.Center),
		s.Gap(6),
		s.BorderWidth(1),
		s.BorderColor(s.Transparent),
		theme.ColorTransition,
		s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.Border)),
		s.When(isActive, s.Background(theme.ColorSurfaceElevated), s.BorderColor(theme.ColorBorderHover)),
	).Children(func() {
		ui.ButtonBase().
			Label(p.Name).
			Style(
				s.Grow(1),
				s.MinWidth(0),
				s.Direction(s.Vertical),
				s.Align(s.Start),
				s.Gap(2),
				s.Cursor(s.CursorPointer),
			).
			OnClick(func() { st.ConnectPreset(p) }).
			Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Box().Style(
						s.Size(theme.Spacing.StatusDotSize, s.Px(theme.Spacing.StatusDotSize)),
						s.Radius(theme.Radius.Pill),
						s.Background(s.Palette.TextMuted),
						theme.ColorTransition,
						s.When(isActive, s.Background(s.Palette.Success)),
						s.Shrink(0),
					)
					ui.Text(p.Name).Style(
						s.FontSize(theme.Typography.SizeSM),
						s.FontWeight(theme.Typography.WeightMedium),
						s.TextColor(s.Palette.Text),
						s.SingleLine(true),
					)
				})
				ui.Text(masked).Style(
					theme.MonoText,
					s.FontSize(10),
					s.TextColor(s.Palette.TextMuted),
					s.SingleLine(true),
				)
			})

		delBtn := ui.ButtonBase().
			Label(func() string { return st.T(i18n.KeyDeleteStream) }).
			Style(
				s.Size(22, 22),
				s.Radius(theme.Radius.SM),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Shrink(0),
				s.TextColor(s.Palette.TextMuted),
				s.Cursor(s.CursorPointer),
				theme.ColorTransition,
				s.Hover(s.Background(theme.ColorControlHover), s.TextColor(s.Palette.Danger)),
			).
			OnClick(func() { st.DeleteStream(p.ID) }).
			Children(func() {
				ui.Icon(icons.Trash).Style(s.Size(12, 12))
			})
		components.AttachTooltip(delBtn, func() string { return st.T(i18n.KeyDeleteStream) }, "")
	})
}

func renderRecordingItem(st *AppState, f media.RecordingFile) {
	item := ui.ButtonBase().
		Label(f.Name).
		Style(
			s.Width(s.Fill),
			s.Padding(6, 8),
			s.Radius(theme.Radius.MD),
			s.Direction(s.Vertical),
			s.Align(s.Start),
			s.Gap(2),
			s.Cursor(s.CursorPointer),
			theme.ColorTransition,
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
		).
		OnClick(func() {
			if st.hooks.OpenFolder != nil {
				st.hooks.OpenFolder(f.Path)
			}
		}).
		Children(func() {
			ui.Text(f.Name).Style(
				theme.MonoText,
				s.FontSize(theme.Typography.SizeXS),
				s.FontWeight(theme.Typography.WeightMedium),
				s.TextColor(s.Palette.Text),
				s.SingleLine(true),
			)
			ui.Text(FormatBytes(f.Size)).Style(
				theme.MonoText,
				s.FontSize(10),
				s.TextColor(s.Palette.TextMuted),
				s.SingleLine(true),
			)
		})
	components.AttachTooltip(item, func() string { return f.Path }, "")
}

func renderAddStreamDialog(st *AppState) {
	components.Modal(st.AddStreamOpen, components.ModalOptions{
		Title:           func() string { return st.T(i18n.KeyAddStream) },
		CloseLabel:      func() string { return st.T(i18n.KeyClose) },
		MaxWidth:        420,
		ScrollMaxHeight: -1,
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(func() string { return st.T(i18n.KeyStreamName) }).Style(
				s.FontSize(theme.Typography.SizeSM),
				s.TextColor(s.Palette.TextMuted),
			)
			ui.TextInput(st.AddStreamName).
				Placeholder("Front Gate Camera").
				Label(st.TPeek(i18n.KeyStreamName)).
				Style(s.Width(s.Fill))
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(func() string { return st.T(i18n.KeyStreamURL) }).Style(
				s.FontSize(theme.Typography.SizeSM),
				s.TextColor(s.Palette.TextMuted),
			)
			ui.TextInput(st.AddStreamURL).
				Placeholder("rtsp://user:pass@192.168.1.50:554/stream1").
				OnSubmit(st.CommitAddStream).
				Label(st.TPeek(i18n.KeyStreamURL)).
				AutoFocus().
				Style(s.Width(s.Fill), theme.MonoText)
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(theme.Spacing.SM)).Children(func() {
			components.Button(func() string { return st.T(i18n.KeyCancel) }, components.ButtonOptions{
				Variant: components.ButtonDefault,
				Size:    components.ButtonSizeSM,
			}).OnClick(func() { st.AddStreamOpen.Set(false) })

			components.Button(func() string { return st.T(i18n.KeySave) }, components.ButtonOptions{
				Variant: components.ButtonPrimary,
				Size:    components.ButtonSizeSM,
			}).OnClick(st.CommitAddStream)
		})
	})
}
