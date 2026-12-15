package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/settings"
	"tiny-rtsp/internal/ui/theme"
)

// ShellView builds the complete TinyRTSP native MyGo 1.0 interface once,
// attaching reactive effects for theme switching, background visibility shedding,
// keyboard shortcuts, and clean teardown.
func ShellView(st *AppState) func() {
	darkTheme := theme.ToMyGoTheme(theme.DarkPalette)
	lightTheme := theme.ToMyGoTheme(theme.LightPalette)

	return func() {
		c := ui.Current()
		st.BindContext(c)
		ui.OnCleanup(func() {
			st.BindContext(nil)
		})

		// Sync explicit or system theme mode without tearing down UI elements.
		ui.Effect(func() {
			switch st.ThemeMode.Get() {
			case settings.ThemeDark:
				c.SetTheme(darkTheme)
			case settings.ThemeLight:
				c.SetTheme(lightTheme)
			default:
				c.SetThemes(lightTheme, darkTheme)
				c.SetTheme(nil)
			}
		})

		// Track effective dark/light polarity into SystemDark signal for icon toggling.
		ui.Watch(func() bool { return c.Theme().Dark }, func(dark, _ bool) {
			st.SystemDark.Set(dark)
		})

		// Persist switch changes automatically while settings dialog is open.
		ui.Watch(st.TimestampEnabled.Get, func(_, _ bool) { st.PersistSettings() })
		ui.Watch(st.RecordAudio.Get, func(_, _ bool) { st.PersistSettings() })
		ui.Watch(st.CloseToTray.Get, func(_, _ bool) { st.PersistSettings() })
		ui.Watch(st.PausePreviewBg.Get, func(_, _ bool) { st.PersistSettings() })
		ui.Watch(st.AutoCheckUpdates.Get, func(_, _ bool) { st.PersistSettings() })

		// Clear stream modal inline validation error when inputs change.
		ui.Watch(st.StreamModalName.Get, func(_, _ string) {
			if st.StreamModalError.Peek() != "" {
				st.StreamModalError.Set("")
			}
		})
		ui.Watch(st.StreamModalURL.Get, func(_, _ string) {
			if st.StreamModalError.Peek() != "" {
				st.StreamModalError.Set("")
			}
		})

		// Pause preview decoder & release GPU/CPU buffers whenever window is hidden/minimized.
		ui.Watch(func() bool { return c.WindowHidden().Get() }, func(hidden, _ bool) {
			st.WindowHidden.Set(hidden)
			if st.hooks.Controller != nil {
				st.hooks.Controller.SetWindowVisible(!hidden)
			}
		})

		// Keyboard shortcuts (ignored automatically when a TextInput has focus).
		ui.Shortcut(0, ui.KeySpace, func() {
			if st.ReplayOpen.Peek() {
				st.ReplayTogglePlayPause()
				return
			}
			if st.Connected.Peek() {
				st.TogglePreviewPause()
			}
		})
		ui.Shortcut(0, ui.KeyR, st.ToggleRecording)
		ui.Shortcut(0, ui.KeyM, func() {
			if st.Connected.Peek() {
				st.ToggleMute()
			}
		})
		ui.Shortcut(0, ui.KeyS, st.SaveSnapshot)
		ui.Shortcut(ui.Cmd, ui.KeyB, st.ToggleSidebar)
		ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
			st.SettingsOpen.Update(func(v bool) bool { return !v })
		})

		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(s.Palette.Background),
			s.Overflow(s.Clip),
		).Children(func() {
			renderTitleBar(st)
			renderUpdateBanner(st)
			ui.Row().Style(
				s.Width(s.Fill),
				s.Grow(1),
				s.MinHeight(0),
				s.Align(s.Stretch),
				s.Overflow(s.Clip),
			).Children(func() {
				renderSidebar(st)
				renderStageArea(st)
			})
		})

		renderSettingsDialog(st)
		renderStreamModal(st)
		renderDeleteConfirmDialog(st)
	}
}
