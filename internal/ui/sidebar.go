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

type draggedStreamPreset struct {
	preset settings.StreamPreset
}

func renderSidebar(st *AppState) {
	ui.Box().
		Label("sidebar-container").
		IgnoreInput(func() bool { return !st.SidebarOpen.Get() }).
		AccessHidden(func() bool { return !st.SidebarOpen.Get() }).
		Style(
			s.Width(theme.Spacing.SidebarWidth),
			s.Height(s.Fill),
			s.Shrink(0),
			s.Overflow(s.Clip),
			s.Opacity(1),
			s.When(func() bool { return !st.SidebarOpen.Get() }, s.Width(0), s.Opacity(0)),
			theme.SidebarTransition,
		).
		Children(func() {
			ui.Column().Style(
				s.Width(theme.Spacing.SidebarWidth),
				s.Height(s.Fill),
				s.Shrink(0),
				s.Background(s.Palette.Surface),
				s.BorderWidth(0, 1, 0, 0),
				s.BorderColor(s.Palette.Border),
				theme.ColorTransition,
			).Children(func() {
				// Streams Section (docks at top when collapsed)
				ui.Column().
					Label("streams-section").
					Style(
						s.Width(s.Fill),
						s.Grow(1),
						s.MinHeight(0),
						s.Padding(10, 10),
						s.When(func() bool { return !st.StreamsExpanded.Get() }, s.Grow(0), s.Shrink(0)),
						theme.SectionCollapseTransition,
					).
					Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Spacing.XS)).Children(func() {
							toggleBtn := ui.ButtonBase().
								Label(func() string { return st.T(i18n.KeyToggleStreamsSection) }).
								Style(
									s.Grow(1),
									s.MinWidth(0),
									s.Align(s.Center),
									s.Gap(4),
									s.Padding(2, 4),
									s.Radius(theme.Radius.SM),
									s.Cursor(s.CursorPointer),
									theme.ColorTransition,
									s.Hover(s.Background(s.Palette.SurfaceHover)),
								).
								OnClick(st.ToggleStreamsSection).
								Children(func() {
									ui.Icon(icons.ChevronDown).Style(
										s.Size(12, 12),
										s.TextColor(s.Palette.TextMuted),
										theme.SectionCollapseTransition,
										s.When(func() bool { return !st.StreamsExpanded.Get() }, s.Rotate(-90)),
									)
									ui.Text(func() string { return st.T(i18n.KeyStreamsHeader) }).Style(theme.SectionHeading, s.NoWrap(true))
								})
							components.AttachTooltip(toggleBtn, func() string { return st.T(i18n.KeyToggleStreamsSection) }, "")

							components.IconButton(icons.Plus, 14, func() string { return st.T(i18n.KeyAddStream) }, components.ButtonOptions{
								Variant: components.ButtonTitleBar,
								Size:    components.ButtonSizeXS,
								Tooltip: func() string { return st.T(i18n.KeyAddStream) },
							}).OnClick(st.OpenAddStreamModal)
						})

						ui.Box().
							Label("streams-section-body").
							IgnoreInput(func() bool { return !st.StreamsExpanded.Get() }).
							AccessHidden(func() bool { return !st.StreamsExpanded.Get() }).
							Style(
								s.Width(s.Fill),
								s.Grow(1),
								s.MinHeight(0),
								s.Overflow(s.Clip),
								s.Opacity(1),
								s.Margin(theme.Spacing.SM, 0, 0, 0),
								s.When(func() bool { return !st.StreamsExpanded.Get() }, s.Grow(0), s.Height(0), s.Opacity(0), s.Margin(0)),
								theme.SectionCollapseTransition,
							).
							Children(func() {
								ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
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
					})

				ui.Divider()

				// Recent Recordings Section (docks cleanly to bottom when collapsed)
				ui.Column().
					Label("recent-section").
					Style(
						s.Width(s.Fill),
						s.Grow(1),
						s.MinHeight(0),
						s.Padding(10, 10),
						s.When(func() bool { return !st.RecentExpanded.Get() }, s.Grow(0), s.Shrink(0)),
						theme.SectionCollapseTransition,
					).
					Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Spacing.XS)).Children(func() {
							toggleBtn := ui.ButtonBase().
								Label(func() string { return st.T(i18n.KeyToggleRecentSection) }).
								Style(
									s.Grow(1),
									s.MinWidth(0),
									s.Align(s.Center),
									s.Gap(4),
									s.Padding(2, 4),
									s.Radius(theme.Radius.SM),
									s.Cursor(s.CursorPointer),
									theme.ColorTransition,
									s.Hover(s.Background(s.Palette.SurfaceHover)),
								).
								OnClick(st.ToggleRecentSection).
								Children(func() {
									ui.Icon(icons.ChevronDown).Style(
										s.Size(12, 12),
										s.TextColor(s.Palette.TextMuted),
										theme.SectionCollapseTransition,
										s.When(func() bool { return !st.RecentExpanded.Get() }, s.Rotate(-90)),
									)
									ui.Text(func() string { return st.T(i18n.KeyRecentHeader) }).Style(theme.SectionHeading, s.NoWrap(true))
								})
							components.AttachTooltip(toggleBtn, func() string { return st.T(i18n.KeyToggleRecentSection) }, "")

							components.IconButton(icons.Folder, 14, func() string { return st.T(i18n.KeyOpenFolder) }, components.ButtonOptions{
								Variant: components.ButtonTitleBar,
								Size:    components.ButtonSizeXS,
								Tooltip: func() string { return st.T(i18n.KeyOpenFolder) },
							}).OnClick(st.OpenOutputFolder)
						})

						ui.Box().
							Label("recent-section-body").
							IgnoreInput(func() bool { return !st.RecentExpanded.Get() }).
							AccessHidden(func() bool { return !st.RecentExpanded.Get() }).
							Style(
								s.Width(s.Fill),
								s.Grow(1),
								s.MinHeight(0),
								s.Overflow(s.Clip),
								s.Opacity(1),
								s.Margin(theme.Spacing.SM, 0, 0, 0),
								s.When(func() bool { return !st.RecentExpanded.Get() }, s.Grow(0), s.Height(0), s.Opacity(0), s.Margin(0)),
								theme.SectionCollapseTransition,
							).
							Children(func() {
								ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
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
		})
}

func renderStreamItem(st *AppState, p settings.StreamPreset) {
	isPlaying := func() bool {
		playing, _ := st.PresetStatus(p)
		return playing
	}
	isRecording := func() bool {
		_, rec := st.PresetStatus(p)
		return rec
	}
	masked := settings.MaskRTSPURL(p.URL)

	ui.Row().
		Drag(draggedStreamPreset{preset: p}).
		Style(
			s.Width(s.Fill),
			s.Padding(7, 8),
			s.Radius(theme.Radius.MD),
			s.Align(s.Center),
			s.Gap(4),
			s.BorderWidth(1),
			s.BorderColor(s.Transparent),
			theme.ColorTransition,
			s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.Border)),
			s.When(isPlaying, s.Background(theme.ColorSurfaceElevated), s.BorderColor(theme.ColorBorderHover)),
		).
		Children(func() {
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
							s.When(isPlaying, s.Background(s.Palette.Success)),
							s.When(isRecording, s.Background(s.Palette.Danger)),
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

			editBtn := ui.ButtonBase().
				Label(func() string { return fmt.Sprintf("%s %s", st.T(i18n.KeyEditStream), p.Name) }).
				Style(
					s.Size(22, 22),
					s.Radius(theme.Radius.SM),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Shrink(0),
					s.TextColor(s.Palette.TextMuted),
					s.Cursor(s.CursorPointer),
					theme.ColorTransition,
					s.Hover(s.Background(theme.ColorControlHover), s.TextColor(s.Palette.Text)),
				).
				OnClick(func() { st.OpenEditStreamModal(p) }).
				Children(func() {
					ui.Icon(icons.Edit).Style(s.Size(12, 12))
				})
			components.AttachTooltip(editBtn, func() string { return st.T(i18n.KeyEditStream) }, "")

			delBtn := ui.ButtonBase().
				Label(func() string { return fmt.Sprintf("%s %s", st.T(i18n.KeyDeleteStream), p.Name) }).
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
				OnClick(func() { st.RequestDeleteStream(p) }).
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

func renderStreamModal(st *AppState) {
	titleFn := func() string {
		if strings.TrimSpace(st.StreamModalEditID.Get()) != "" {
			return st.T(i18n.KeyEditStreamTitle)
		}
		return st.T(i18n.KeyAddStream)
	}

	components.Modal(st.StreamModalOpen, components.ModalOptions{
		Title:           titleFn,
		CloseLabel:      func() string { return st.T(i18n.KeyClose) },
		MaxWidth:        420,
		ScrollMaxHeight: -1,
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(func() string { return st.T(i18n.KeyStreamName) }).Style(
				s.FontSize(theme.Typography.SizeSM),
				s.TextColor(s.Palette.TextMuted),
			)
			ui.TextInput(st.StreamModalName).
				Placeholder("Front Gate Camera").
				Label(st.TPeek(i18n.KeyStreamName)).
				Style(s.Width(s.Fill))
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(func() string { return st.T(i18n.KeyStreamURL) }).Style(
				s.FontSize(theme.Typography.SizeSM),
				s.TextColor(s.Palette.TextMuted),
			)
			ui.TextInput(st.StreamModalURL).
				Placeholder("rtsp://user:pass@192.168.1.50:554/stream1").
				OnSubmit(st.CommitStreamModal).
				Label(st.TPeek(i18n.KeyStreamURL)).
				AutoFocus().
				Style(s.Width(s.Fill), theme.MonoText)
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(func() string { return st.T(i18n.KeyStreamTransport) }).Style(
				s.FontSize(theme.Typography.SizeSM),
				s.TextColor(s.Palette.TextMuted),
			)
			components.RadioGroup(st.StreamModalTransport, []components.RadioOption[settings.Transport]{
				{Value: settings.TransportTCP, Label: func() string { return "TCP" }},
				{Value: settings.TransportUDP, Label: func() string { return "UDP" }},
			}, func() string { return st.T(i18n.KeyStreamTransport) }, nil)
		})

		ui.Show(func() bool { return strings.TrimSpace(st.StreamModalError.Get()) != "" }, func() {
			ui.Text(st.StreamModalError).Style(
				s.Width(s.Fill),
				s.FontSize(theme.Typography.SizeSM),
				s.TextColor(s.Palette.Danger),
			)
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(theme.Spacing.SM)).Children(func() {
			components.Button(func() string { return st.T(i18n.KeyCancel) }, components.ButtonOptions{
				Variant: components.ButtonDefault,
				Size:    components.ButtonSizeSM,
			}).OnClick(func() { st.StreamModalOpen.Set(false) })

			components.Button(func() string { return st.T(i18n.KeySave) }, components.ButtonOptions{
				Variant: components.ButtonPrimary,
				Size:    components.ButtonSizeSM,
			}).OnClick(st.CommitStreamModal)
		})
	})
}

func renderDeleteConfirmDialog(st *AppState) {
	components.Modal(st.DeleteConfirmOpen, components.ModalOptions{
		Title:           func() string { return st.T(i18n.KeyDeleteConfirmTitle) },
		CloseLabel:      func() string { return st.T(i18n.KeyClose) },
		MaxWidth:        400,
		ScrollMaxHeight: -1,
	}, func() {
		ui.Text(func() string {
			name := st.DeleteTarget.Get().Name
			return fmt.Sprintf(st.T(i18n.KeyDeleteConfirmBody), name)
		}).Style(
			s.Width(s.Fill),
			s.FontSize(theme.Typography.SizeBase),
			s.TextColor(s.Palette.TextMuted),
		)

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(theme.Spacing.SM)).Children(func() {
			components.Button(func() string { return st.T(i18n.KeyCancel) }, components.ButtonOptions{
				Variant: components.ButtonDefault,
				Size:    components.ButtonSizeSM,
			}).OnClick(st.CancelDeleteStream)

			components.Button(func() string { return st.T(i18n.KeyConfirmDelete) }, components.ButtonOptions{
				Variant: components.ButtonDanger,
				Size:    components.ButtonSizeSM,
			}).OnClick(st.ConfirmDeleteStream)
		})
	})
}
