package ui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/i18n"
	"tiny-rtsp/internal/settings"
	"tiny-rtsp/internal/ui/components"
	"tiny-rtsp/internal/ui/theme"
)

func renderSettingsDialog(st *AppState) {
	components.Modal(st.SettingsOpen, components.ModalOptions{
		Title:      func() string { return st.T(i18n.KeySettingsTitle) },
		CloseLabel: func() string { return st.T(i18n.KeyClose) },
		MaxWidth:   theme.Spacing.ModalMaxWidth,
	}, func() {
		// Group 1: Appearance (exact tiny-cut ordering)
		renderSettingsSection(func() string { return st.T(i18n.KeySecAppearance) }, func() {
			renderSettingRow(func() string { return st.T(i18n.KeyTheme) }, func() {
				components.RadioGroup(st.ThemeMode, []components.RadioOption[settings.ThemeMode]{
					{Value: settings.ThemeSystem, Label: func() string { return st.T(i18n.KeyThemeSystem) }},
					{Value: settings.ThemeDark, Label: func() string { return st.T(i18n.KeyThemeDark) }},
					{Value: settings.ThemeLight, Label: func() string { return st.T(i18n.KeyThemeLight) }},
				}, func() string { return st.T(i18n.KeyTheme) }, func(settings.ThemeMode) {
					st.PersistSettings()
				})
			})

			renderSettingRow(func() string { return st.T(i18n.KeyLanguage) }, func() {
				components.RadioGroup(st.Lang, []components.RadioOption[settings.Language]{
					{Value: settings.LangZH, Label: func() string { return "简体中文" }},
					{Value: settings.LangEN, Label: func() string { return "English" }},
				}, func() string { return st.T(i18n.KeyLanguage) }, func(settings.Language) {
					st.PersistSettings()
				})
			})
		})

		// Group 2: Background & Memory
		renderSettingsSection(func() string { return st.T(i18n.KeySecPerformance) }, func() {
			renderSettingRow(func() string { return st.T(i18n.KeyCloseToTray) }, func() {
				components.Switch(st.CloseToTray, st.TPeek(i18n.KeyCloseToTray))
			})

			renderSettingRow(func() string { return st.T(i18n.KeyPausePreviewBg) }, func() {
				components.Switch(st.PausePreviewBg, st.TPeek(i18n.KeyPausePreviewBg))
			})

			renderSettingRow(func() string { return st.T(i18n.KeyPreviewRes) }, func() {
				components.RadioGroup(st.PreviewMaxHeight, []components.RadioOption[int]{
					{Value: 480, Label: func() string { return "480p" }},
					{Value: 720, Label: func() string { return "720p" }},
					{Value: 0, Label: func() string { return st.T(i18n.KeyPreviewNative) }},
				}, func() string { return st.T(i18n.KeyPreviewRes) }, func(int) {
					st.PersistSettings()
				})
			})
		})

		// Group 3: Recording & Timestamp
		renderSettingsSection(func() string { return st.T(i18n.KeySecRecording) }, func() {
			renderSettingRow(func() string { return st.T(i18n.KeyTimestampEnabled) }, func() {
				components.Switch(st.TimestampEnabled, st.TPeek(i18n.KeyTimestampEnabled))
			})

			renderSettingRow(func() string { return st.T(i18n.KeyTimestampMode) }, func() {
				components.RadioGroup(st.TimestampMode, []components.RadioOption[settings.TimestampMode]{
					{Value: settings.TimestampBurnIn, Label: func() string { return st.T(i18n.KeyModeBurnIn) }},
					{Value: settings.TimestampCopySRT, Label: func() string { return st.T(i18n.KeyModeCopySRT) }},
				}, func() string { return st.T(i18n.KeyTimestampMode) }, func(settings.TimestampMode) {
					st.PersistSettings()
				})
			})

			renderSettingRow(func() string { return st.T(i18n.KeyTimestampPos) }, func() {
				components.RadioGroup(st.TimestampPosition, []components.RadioOption[settings.TimestampPosition]{
					{Value: settings.PosTopLeft, Label: func() string { return st.T(i18n.KeyPosTopLeft) }},
					{Value: settings.PosTopRight, Label: func() string { return st.T(i18n.KeyPosTopRight) }},
					{Value: settings.PosBottomLeft, Label: func() string { return st.T(i18n.KeyPosBottomLeft) }},
					{Value: settings.PosBottomRight, Label: func() string { return st.T(i18n.KeyPosBottomRight) }},
				}, func() string { return st.T(i18n.KeyTimestampPos) }, func(settings.TimestampPosition) {
					st.PersistSettings()
				})
			})

			renderSettingRow(func() string { return st.T(i18n.KeyTimestampFmt) }, func() {
				components.RadioGroup(st.TimestampFormat, []components.RadioOption[string]{
					{Value: settings.SupportedFormats[0], Label: func() string { return "YYYY-MM-DD" }},
					{Value: settings.SupportedFormats[1], Label: func() string { return "YYYY/MM/DD" }},
					{Value: settings.SupportedFormats[2], Label: func() string { return "ISO" }},
				}, func() string { return st.T(i18n.KeyTimestampFmt) }, func(string) {
					st.ClockText.Set(FormatTimestampNow(st.TimestampFormat.Peek()))
					st.PersistSettings()
				})
			})

			renderSettingRow(func() string { return st.T(i18n.KeyTimestampSize) }, func() {
				components.RadioGroup(st.TimestampFontSize, []components.RadioOption[int]{
					{Value: 18, Label: func() string { return "18px" }},
					{Value: 24, Label: func() string { return "24px" }},
					{Value: 32, Label: func() string { return "32px" }},
				}, func() string { return st.T(i18n.KeyTimestampSize) }, func(int) {
					st.PersistSettings()
				})
			})

			renderSettingRow(func() string { return st.T(i18n.KeySegmentMin) }, func() {
				components.RadioGroup(st.SegmentMinutes, []components.RadioOption[int]{
					{Value: 0, Label: func() string { return st.T(i18n.KeySegmentOff) }},
					{Value: 15, Label: func() string { return "15m" }},
					{Value: 30, Label: func() string { return "30m" }},
					{Value: 60, Label: func() string { return "60m" }},
				}, func() string { return st.T(i18n.KeySegmentMin) }, func(int) {
					st.PersistSettings()
				})
			})

			renderSettingRow(func() string { return st.T(i18n.KeyContainer) }, func() {
				components.RadioGroup(st.Container, []components.RadioOption[settings.Container]{
					{Value: settings.ContainerMP4, Label: func() string { return "MP4" }},
					{Value: settings.ContainerMKV, Label: func() string { return "MKV" }},
				}, func() string { return st.T(i18n.KeyContainer) }, func(settings.Container) {
					st.PersistSettings()
				})
			})

			renderSettingRow(func() string { return st.T(i18n.KeyEncoder) }, func() {
				components.RadioGroup(st.Encoder, []components.RadioOption[settings.EncoderMode]{
					{Value: settings.EncoderAuto, Label: func() string { return st.T(i18n.KeyEncoderAuto) }},
					{Value: settings.EncoderLibx264, Label: func() string { return st.T(i18n.KeyEncoderCPU) }},
				}, func() string { return st.T(i18n.KeyEncoder) }, func(settings.EncoderMode) {
					st.PersistSettings()
				})
			})

			renderSettingRow(func() string { return st.T(i18n.KeyRecordAudio) }, func() {
				components.Switch(st.RecordAudio, st.TPeek(i18n.KeyRecordAudio))
			})

			renderSettingRow(func() string { return st.T(i18n.KeyMaxRetention) }, func() {
				components.RadioGroup(st.MaxRetentionFiles, []components.RadioOption[int]{
					{Value: 0, Label: func() string { return st.T(i18n.KeyRetentionUnlimited) }},
					{Value: 20, Label: func() string { return "20" }},
					{Value: 50, Label: func() string { return "50" }},
					{Value: 100, Label: func() string { return "100" }},
				}, func() string { return st.T(i18n.KeyMaxRetention) }, func(int) {
					st.PersistSettings()
				})
			})
		})

		// Group 4: Storage & Engine (exact tiny-cut section + path rows)
		renderSettingsSection(func() string { return st.T(i18n.KeySecStorageEngine) }, func() {
			renderSettingPathRow(
				func() string { return st.T(i18n.KeyOutputDir) },
				st.OutputDir,
				func() string { return st.T(i18n.KeyBrowse) },
				st.BrowseOutputFolder,
				func() string { return st.T(i18n.KeyOpen) },
				st.OpenOutputFolder,
			)

			renderDataDirRow(st)

			renderSettingRow(func() string { return st.T(i18n.KeyFFmpegStatus) }, func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Box().Style(
						s.Size(theme.Spacing.StatusDotSize, s.Px(theme.Spacing.StatusDotSize)),
						s.Radius(theme.Radius.Pill),
						s.Background(s.Palette.Danger),
						s.When(st.FFmpegReady.Get, s.Background(s.Palette.Success)),
					)
					ui.Text(func() string {
						if st.FFmpegReady.Get() {
							return st.T(i18n.KeyFFmpegReady)
						}
						return st.T(i18n.KeyFFmpegMissing)
					}).Style(
						s.FontSize(theme.Typography.SizeSM),
						s.FontWeight(theme.Typography.WeightMedium),
						s.TextColor(s.Palette.Danger),
						s.When(st.FFmpegReady.Get, s.TextColor(s.Palette.Success)),
					)
				})
			})

			renderSettingRow(func() string { return st.T(i18n.KeyActiveEncoder) }, func() {
				ui.Text(st.HWEncoder).Style(
					theme.MonoText,
					s.FontSize(theme.Typography.SizeSM),
					s.TextColor(s.Palette.TextMuted),
				)
			})

			renderSettingRow(func() string { return st.T(i18n.KeySettingsVersion) }, func() {
				ui.Text(func() string {
					return fmt.Sprintf("%s v%s", st.T(i18n.KeyAppTitle), st.AppVersion)
				}).Style(
					theme.MonoText,
					s.FontSize(theme.Typography.SizeSM),
					s.TextColor(s.Palette.TextMuted),
				)
			})
		})
	})
}

func renderSettingsSection(titleFn func() string, content func()) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Gap(theme.Spacing.SM),
		s.Padding(theme.Spacing.SM, 0, 0, 0),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border),
	).Children(func() {
		ui.Text(titleFn).Style(
			s.FontSize(theme.Typography.SizeSM),
			s.FontWeight(theme.Typography.WeightSemibold),
			s.TextColor(s.Palette.TextMuted),
		)
		content()
	})
}

func renderSettingRow(labelFn func() string, controls func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Gap(theme.Spacing.SM),
		s.Align(s.Center),
	).Children(func() {
		ui.Text(labelFn).Style(
			s.SingleLine(true),
			s.FontSize(theme.Typography.SizeBase),
			s.TextColor(s.Palette.Text),
			s.Grow(1),
			s.Shrink(0),
		)
		ui.Row().Style(s.Gap(theme.Spacing.XS), s.Align(s.Center), s.Shrink(0)).Children(controls)
	})
}

func renderSettingPathRow(
	labelFn func() string,
	pathSig *ui.Signal[string],
	browseLabel func() string,
	onBrowse func(),
	openLabel func() string,
	onOpen func(),
) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Gap(theme.Spacing.SM),
		s.Align(s.Center),
	).Children(func() {
		ui.Text(labelFn).Style(
			s.SingleLine(true),
			s.FontSize(theme.Typography.SizeBase),
			s.TextColor(s.Palette.Text),
			s.Shrink(0),
		)
		ui.Text(pathSig).TruncateMiddle().Style(
			s.SingleLine(true),
			theme.MonoText,
			s.FontSize(theme.Typography.SizeXS),
			s.TextColor(s.Palette.TextMuted),
			s.Grow(1),
			s.Shrink(1),
			s.MinWidth(0),
			s.TextAlign(s.End),
		)
		ui.Row().Style(s.Gap(theme.Spacing.XS), s.Shrink(0)).Children(func() {
			components.Button(browseLabel, components.ButtonOptions{
				Variant: components.ButtonDefault,
				Size:    components.ButtonSizeSM,
			}).OnClick(onBrowse)
			components.Button(openLabel, components.ButtonOptions{
				Variant: components.ButtonDefault,
				Size:    components.ButtonSizeSM,
			}).OnClick(onOpen)
		})
	})
}

func renderDataDirRow(st *AppState) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Gap(theme.Spacing.SM),
		s.Align(s.Center),
	).Children(func() {
		ui.Row().Style(s.Gap(theme.Spacing.XS), s.Align(s.Center), s.Shrink(0)).Children(func() {
			ui.Text(func() string { return st.T(i18n.KeyDataDir) }).Style(
				s.SingleLine(true),
				s.FontSize(theme.Typography.SizeBase),
				s.TextColor(s.Palette.Text),
			)
			ui.Box().Style(theme.BadgePill).Children(func() {
				ui.Text(func() string {
					if st.Portable {
						return st.T(i18n.KeyModePortable)
					}
					return st.T(i18n.KeyModeStandard)
				}).Style(s.NoWrap(true))
			})
		})
		ui.Text(st.DataDir).TruncateMiddle().Style(
			s.SingleLine(true),
			theme.MonoText,
			s.FontSize(theme.Typography.SizeXS),
			s.TextColor(s.Palette.TextMuted),
			s.Grow(1),
			s.Shrink(1),
			s.MinWidth(0),
			s.TextAlign(s.End),
		)
		components.Button(func() string { return st.T(i18n.KeyOpen) }, components.ButtonOptions{
			Variant: components.ButtonDefault,
			Size:    components.ButtonSizeSM,
		}).OnClick(st.OpenDataFolder)
	})
}
