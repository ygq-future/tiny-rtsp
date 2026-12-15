package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/applog"
	"tiny-rtsp/internal/i18n"
	"tiny-rtsp/internal/settings"
	"tiny-rtsp/internal/ui/components"
	"tiny-rtsp/internal/ui/theme"
	"tiny-rtsp/internal/updater"
)

// UpdateStatus tracks the lifecycle of checking, downloading, verifying, and applying an app update.
type UpdateStatus uint8

const (
	UpdateIdle UpdateStatus = iota
	UpdateChecking
	UpdateUpToDate
	UpdateAvailable
	UpdateDownloading
	UpdateVerifying
	UpdateApplying
	UpdateError
)

type updateLocalizedMsg struct {
	key  i18n.Key
	args []any
}

func (m updateLocalizedMsg) format(lang settings.Language) string {
	if m.key == "" {
		return ""
	}
	tpl := i18n.T(lang, m.key)
	if len(m.args) == 0 {
		return tpl
	}
	return fmt.Sprintf(tpl, m.args...)
}

// UpdateConfig configures an UpdateState controller.
type UpdateConfig struct {
	CurrentVersion  string
	Logger          *applog.Logger
	CheckFunc       func(ctx context.Context) (updater.CheckResult, error)
	StageFunc       func(ctx context.Context, rel updater.ReleaseInfo, onProgress func(updater.DownloadProgress)) (string, error)
	ApplyFunc       func(stagedPath string) error
	CanApply        func() bool
	OnBeforeRestart func()
	OnRestartExit   func()
	OnChange        func(UpdateSnapshot)
}

// UpdateSnapshot is an immutable snapshot of UpdateState for UI rendering and tests.
type UpdateSnapshot struct {
	Status        UpdateStatus
	Release       updater.ReleaseInfo
	Progress      updater.DownloadProgress
	ErrMsg        updateLocalizedMsg
	BannerVisible bool
}

// UpdateState manages background update checks, staged downloads, and restart handoff.
type UpdateState struct {
	cfg        UpdateConfig
	rootCtx    context.Context
	rootCancel context.CancelFunc
	wg         sync.WaitGroup

	mu            sync.Mutex
	closed        bool
	status        UpdateStatus
	release       updater.ReleaseInfo
	progress      updater.DownloadProgress
	errMsg        updateLocalizedMsg
	bannerVisible bool
	dismissedTag  string
	installCancel context.CancelFunc
}

// NewUpdateState creates an UpdateState controller.
func NewUpdateState(cfg UpdateConfig) *UpdateState {
	rootCtx, rootCancel := context.WithCancel(context.Background())
	return &UpdateState{
		cfg:        cfg,
		rootCtx:    rootCtx,
		rootCancel: rootCancel,
	}
}

// SetOnChange registers or replaces the state change callback.
func (u *UpdateState) SetOnChange(fn func(UpdateSnapshot)) {
	if u == nil {
		return
	}
	u.mu.Lock()
	u.cfg.OnChange = fn
	u.mu.Unlock()
}

// Snapshot returns an immutable copy of the current update state.
func (u *UpdateState) Snapshot() UpdateSnapshot {
	if u == nil {
		return UpdateSnapshot{}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.snapshotLocked()
}

func (u *UpdateState) snapshotLocked() UpdateSnapshot {
	return UpdateSnapshot{
		Status:        u.status,
		Release:       u.release,
		Progress:      u.progress,
		ErrMsg:        u.errMsg,
		BannerVisible: u.bannerVisible,
	}
}

// HasAvailableUpdate reports whether a newer release has been discovered or is being installed.
func (u *UpdateState) HasAvailableUpdate() bool {
	if u == nil {
		return false
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	switch u.status {
	case UpdateAvailable, UpdateDownloading, UpdateVerifying, UpdateApplying:
		return true
	case UpdateError:
		return u.release.Version != ""
	default:
		return false
	}
}

// BannerVisible reports whether the non-intrusive top update notification banner should be displayed.
func (u *UpdateState) BannerVisible() bool {
	if u == nil {
		return false
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.bannerVisible
}

// DismissBanner hides the top update banner for the currently discovered release tag.
func (u *UpdateState) DismissBanner() {
	if u == nil {
		return
	}
	u.mu.Lock()
	u.bannerVisible = false
	if u.release.TagName != "" {
		u.dismissedTag = u.release.TagName
	}
	snap := u.snapshotLocked()
	cb := u.cfg.OnChange
	u.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
}

// CheckAsync triggers a GitHub Release check in the background.
// When manual is false (silent startup check), errors or missing releases stay silent (UpdateIdle).
func (u *UpdateState) CheckAsync(manual bool) {
	if u == nil || u.cfg.CheckFunc == nil {
		return
	}

	u.mu.Lock()
	if u.closed {
		u.mu.Unlock()
		return
	}
	switch u.status {
	case UpdateChecking, UpdateDownloading, UpdateVerifying, UpdateApplying:
		u.mu.Unlock()
		return
	}
	if manual {
		u.status = UpdateChecking
		u.errMsg = updateLocalizedMsg{}
	}
	snap := u.snapshotLocked()
	cb := u.cfg.OnChange
	u.wg.Add(1)
	u.mu.Unlock()

	if manual && cb != nil {
		cb(snap)
	}

	go func() {
		defer u.wg.Done()

		res, err := u.cfg.CheckFunc(u.rootCtx)
		if u.rootCtx.Err() != nil {
			return
		}

		u.mu.Lock()
		if u.closed {
			u.mu.Unlock()
			return
		}
		if err != nil {
			if manual {
				u.logWarn("manual update check failed: %v", err)
				u.status = UpdateError
				u.errMsg = classifyUpdateError(err)
			} else {
				u.logWarn("silent update check failed: %v", err)
				if u.status == UpdateChecking {
					u.status = UpdateIdle
				}
			}
			snap := u.snapshotLocked()
			cb := u.cfg.OnChange
			u.mu.Unlock()
			if manual && cb != nil {
				cb(snap)
			}
			return
		}

		if res.UpdateAvailable {
			u.logInfo("new update available: current=%s latest=%s asset=%s", u.cfg.CurrentVersion, res.LatestVersion, res.Release.AssetName)
			u.status = UpdateAvailable
			u.release = res.Release
			u.errMsg = updateLocalizedMsg{}
			if u.dismissedTag == "" || u.dismissedTag != res.Release.TagName {
				u.bannerVisible = true
			}
		} else {
			if manual {
				u.status = UpdateUpToDate
			} else {
				u.status = UpdateIdle
			}
			u.release = res.Release
			u.errMsg = updateLocalizedMsg{}
			u.bannerVisible = false
		}
		snap := u.snapshotLocked()
		cb := u.cfg.OnChange
		u.mu.Unlock()
		if cb != nil {
			cb(snap)
		}
	}()
}

// StartInstall downloads, verifies, and applies the currently available release, then requests restart exit.
func (u *UpdateState) StartInstall() {
	if u == nil || u.cfg.StageFunc == nil || u.cfg.ApplyFunc == nil {
		return
	}
	if u.cfg.CanApply != nil && !u.cfg.CanApply() {
		u.mu.Lock()
		u.status = UpdateError
		u.errMsg = updateLocalizedMsg{key: i18n.KeyUpdateErrRecordingActive}
		snap := u.snapshotLocked()
		cb := u.cfg.OnChange
		u.mu.Unlock()
		if cb != nil {
			cb(snap)
		}
		return
	}

	u.mu.Lock()
	if u.closed || u.release.AssetURL == "" {
		u.mu.Unlock()
		return
	}
	switch u.status {
	case UpdateDownloading, UpdateVerifying, UpdateApplying:
		u.mu.Unlock()
		return
	}
	rel := u.release
	ctx, cancel := context.WithCancel(u.rootCtx)
	u.installCancel = cancel
	u.status = UpdateDownloading
	u.errMsg = updateLocalizedMsg{}
	u.progress = updater.DownloadProgress{
		Stage: updater.StageDownloading,
		Total: rel.AssetSize,
	}
	snap := u.snapshotLocked()
	cb := u.cfg.OnChange
	u.wg.Add(1)
	u.mu.Unlock()

	if cb != nil {
		cb(snap)
	}

	go func() {
		defer u.wg.Done()
		defer cancel()

		u.logInfo("starting self-update download: version=%s asset=%s", rel.Version, rel.AssetName)
		stagedPath, err := u.cfg.StageFunc(ctx, rel, func(p updater.DownloadProgress) {
			u.mu.Lock()
			if !u.closed {
				u.progress = p
				if p.Stage == updater.StageVerifying {
					u.status = UpdateVerifying
				} else {
					u.status = UpdateDownloading
				}
			}
			snap := u.snapshotLocked()
			cb := u.cfg.OnChange
			u.mu.Unlock()
			if cb != nil {
				cb(snap)
			}
		})
		if err != nil {
			u.mu.Lock()
			u.installCancel = nil
			if errors.Is(err, context.Canceled) {
				u.logInfo("self-update download canceled")
				u.status = UpdateAvailable
				u.errMsg = updateLocalizedMsg{}
			} else {
				u.logWarn("self-update stage failed: version=%s err=%v", rel.Version, err)
				u.status = UpdateError
				u.errMsg = classifyUpdateError(err)
			}
			snap := u.snapshotLocked()
			cb := u.cfg.OnChange
			u.mu.Unlock()
			if cb != nil {
				cb(snap)
			}
			return
		}

		if u.cfg.CanApply != nil && !u.cfg.CanApply() {
			u.mu.Lock()
			u.installCancel = nil
			u.status = UpdateError
			u.errMsg = updateLocalizedMsg{key: i18n.KeyUpdateErrRecordingActive}
			snap := u.snapshotLocked()
			cb := u.cfg.OnChange
			u.mu.Unlock()
			if cb != nil {
				cb(snap)
			}
			return
		}

		u.mu.Lock()
		if u.closed {
			u.mu.Unlock()
			return
		}
		u.status = UpdateApplying
		u.progress = updater.DownloadProgress{Stage: updater.StageApplying}
		snap := u.snapshotLocked()
		cb := u.cfg.OnChange
		u.mu.Unlock()
		if cb != nil {
			cb(snap)
		}

		if u.cfg.OnBeforeRestart != nil {
			u.cfg.OnBeforeRestart()
		}

		if err := u.cfg.ApplyFunc(stagedPath); err != nil {
			u.logWarn("self-update apply failed: version=%s err=%v", rel.Version, err)
			u.mu.Lock()
			u.installCancel = nil
			u.status = UpdateError
			u.errMsg = classifyUpdateError(err)
			snap := u.snapshotLocked()
			cb := u.cfg.OnChange
			u.mu.Unlock()
			if cb != nil {
				cb(snap)
			}
			return
		}

		u.logInfo("self-update applied, exiting for relaunch: version=%s", rel.Version)

		u.mu.Lock()
		u.installCancel = nil
		u.mu.Unlock()

		if u.cfg.OnRestartExit != nil {
			u.cfg.OnRestartExit()
		}
	}()
}

// CancelInstall aborts an in-flight update download.
func (u *UpdateState) CancelInstall() {
	if u == nil {
		return
	}
	u.mu.Lock()
	cancel := u.installCancel
	u.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Close cancels any background check/download and waits for worker goroutines to exit.
func (u *UpdateState) Close() {
	if u == nil {
		return
	}
	u.mu.Lock()
	if u.closed {
		u.mu.Unlock()
		return
	}
	u.closed = true
	cancel := u.installCancel
	u.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	u.rootCancel()
	u.wg.Wait()
}

func (u *UpdateState) logInfo(format string, args ...any) {
	if u.cfg.Logger != nil {
		u.cfg.Logger.Infof(format, args...)
	}
}

func (u *UpdateState) logWarn(format string, args ...any) {
	if u.cfg.Logger != nil {
		u.cfg.Logger.Warnf(format, args...)
	}
}

func classifyUpdateError(err error) updateLocalizedMsg {
	switch {
	case errors.Is(err, updater.ErrNoRelease):
		return updateLocalizedMsg{key: i18n.KeyUpdateErrNoRelease}
	case errors.Is(err, updater.ErrRateLimited):
		return updateLocalizedMsg{key: i18n.KeyUpdateErrRateLimited}
	case errors.Is(err, updater.ErrPermissionDenied):
		return updateLocalizedMsg{key: i18n.KeyUpdateErrPermission}
	case errors.Is(err, updater.ErrChecksumMismatch), errors.Is(err, updater.ErrInvalidBinary), errors.Is(err, updater.ErrVersionMismatch):
		return updateLocalizedMsg{key: i18n.KeyUpdateErrVerify}
	default:
		return updateLocalizedMsg{key: i18n.KeyUpdateErrGeneric, args: []any{err.Error()}}
	}
}

func updateReleasePageURL(rel updater.ReleaseInfo, repoURL string) string {
	if strings.TrimSpace(rel.HTMLURL) != "" {
		return rel.HTMLURL
	}
	if strings.TrimSpace(repoURL) != "" {
		return strings.TrimRight(repoURL, "/") + "/releases"
	}
	return ""
}

func updateManualDownloadURL(rel updater.ReleaseInfo, repoURL string) string {
	if strings.TrimSpace(rel.AssetURL) != "" {
		return rel.AssetURL
	}
	return updateReleasePageURL(rel, repoURL)
}

func formatDownloadProgressSummary(p updater.DownloadProgress) string {
	if p.Total > 0 {
		pct := p.Percent()
		if p.BytesPerSec > 0 {
			return fmt.Sprintf("%.0f%% (%s / %s, %s/s)", pct, formatBytesCompact(p.Downloaded), formatBytesCompact(p.Total), formatBytesCompact(int64(p.BytesPerSec)))
		}
		return fmt.Sprintf("%.0f%% (%s / %s)", pct, formatBytesCompact(p.Downloaded), formatBytesCompact(p.Total))
	}
	if p.Downloaded > 0 {
		return formatBytesCompact(p.Downloaded)
	}
	return ""
}

func formatBytesCompact(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	const unit = 1024.0
	v := float64(n)
	for _, suffix := range []string{"KB", "MB", "GB"} {
		v /= unit
		if v < unit || suffix == "GB" {
			return fmt.Sprintf("%.1f %s", v, suffix)
		}
	}
	return fmt.Sprintf("%d B", n)
}

// renderUpdateBanner displays a compact non-intrusive bar below the title bar when a newer release is found.
func renderUpdateBanner(st *AppState) {
	ui.Show(func() bool {
		snap := st.UpdateSnap.Get()
		return snap.BannerVisible && snap.Release.Version != ""
	}, func() {
		ui.Row().
			Label("update-available-banner").
			Style(
				s.Width(s.Fill),
				s.Height(30),
				s.Padding(0, theme.Spacing.MD),
				s.Gap(theme.Spacing.SM),
				s.Align(s.Center),
				s.Background(s.Palette.Surface),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(s.Palette.Border),
				s.Shrink(0),
			).Children(func() {
			ui.Box().Style(
				s.Size(theme.Spacing.StatusDotSize, s.Px(theme.Spacing.StatusDotSize)),
				s.Radius(theme.Radius.Pill),
				s.Background(s.Palette.Success),
				s.Shrink(0),
			)
			ui.Text(func() string {
				snap := st.UpdateSnap.Get()
				return fmt.Sprintf(st.T(i18n.KeyUpdateBannerAvailable), snap.Release.Version)
			}).Style(
				s.SingleLine(true),
				s.FontSize(theme.Typography.SizeXS),
				s.FontWeight(theme.Typography.WeightMedium),
				s.TextColor(s.Palette.Text),
				s.Grow(1),
				s.MinWidth(0),
			)
			components.Button(func() string { return st.T(i18n.KeyUpdateBannerAction) }, components.ButtonOptions{
				Variant: components.ButtonDefault,
				Size:    components.ButtonSizeXS,
			}).OnClick(func() {
				st.SettingsOpen.Set(true)
			})
			components.Button(func() string { return st.T(i18n.KeyUpdateDismiss) }, components.ButtonOptions{
				Variant: components.ButtonGhost,
				Size:    components.ButtonSizeXS,
			}).OnClick(func() {
				if st.Updater != nil {
					st.Updater.DismissBanner()
				}
			})
		})
	})
}

// renderAboutUpdateSection renders the "About & Updates" group inside the Settings dialog.
func renderAboutUpdateSection(st *AppState) {
	renderSettingsSection(func() string { return st.T(i18n.KeySettingsAboutUpdates) }, func() {
		renderSettingRow(func() string { return st.T(i18n.KeySettingsAutoCheckUpdates) }, func() {
			components.Switch(st.AutoCheckUpdates, st.TPeek(i18n.KeySettingsAutoCheckUpdates))
		})

		renderSettingRow(func() string { return st.T(i18n.KeySettingsVersion) }, func() {
			ui.Text(func() string {
				return fmt.Sprintf("%s v%s", st.T(i18n.KeyAppTitle), strings.TrimPrefix(st.AppVersion, "v"))
			}).Style(
				theme.MonoText,
				s.FontSize(theme.Typography.SizeSM),
				s.TextColor(s.Palette.TextMuted),
			)
			if strings.TrimSpace(st.RepoURL) != "" {
				components.Button(func() string { return st.T(i18n.KeySettingsOpenGitHub) }, components.ButtonOptions{
					Variant: components.ButtonDefault,
					Size:    components.ButtonSizeSM,
				}).OnClick(func() {
					st.OpenExternalURL(st.RepoURL)
				})
			}
		})

		// Status & action row
		ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Spacing.XS)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Spacing.SM), s.Align(s.Center)).Children(func() {
				ui.Text(func() string {
					snap := st.UpdateSnap.Get()
					lang := st.Lang.Get()
					switch snap.Status {
					case UpdateChecking:
						return i18n.T(lang, i18n.KeyUpdateChecking)
					case UpdateUpToDate:
						return i18n.T(lang, i18n.KeyUpdateUpToDate)
					case UpdateAvailable:
						return fmt.Sprintf(i18n.T(lang, i18n.KeyUpdateAvailable), snap.Release.Version)
					case UpdateDownloading:
						return fmt.Sprintf(i18n.T(lang, i18n.KeyUpdateDownloading), formatDownloadProgressSummary(snap.Progress))
					case UpdateVerifying:
						return i18n.T(lang, i18n.KeyUpdateVerifying)
					case UpdateApplying:
						return i18n.T(lang, i18n.KeyUpdateApplying)
					case UpdateError:
						return snap.ErrMsg.format(lang)
					default:
						return ""
					}
				}).Style(
					s.SingleLine(true),
					s.FontSize(theme.Typography.SizeXS),
					s.Grow(1),
					s.MinWidth(0),
					s.Dynamic(func() s.Attr {
						snap := st.UpdateSnap.Get()
						switch snap.Status {
						case UpdateError:
							return s.TextColor(s.Palette.Danger)
						case UpdateAvailable, UpdateUpToDate:
							return s.TextColor(s.Palette.Success)
						default:
							return s.TextColor(s.Palette.TextMuted)
						}
					}),
				)

				ui.Row().Style(s.Gap(theme.Spacing.XS), s.Align(s.Center), s.Shrink(0)).Children(func() {
					// Idle / UpToDate / Error: "Check for Updates"
					ui.Show(func() bool {
						stVal := st.UpdateSnap.Get().Status
						return stVal == UpdateIdle || stVal == UpdateUpToDate || stVal == UpdateError
					}, func() {
						components.Button(func() string { return st.T(i18n.KeyUpdateCheck) }, components.ButtonOptions{
							Variant: components.ButtonDefault,
							Size:    components.ButtonSizeSM,
						}).OnClick(func() {
							if st.Updater != nil {
								st.Updater.CheckAsync(true)
							}
						})
					})

					// Available or Error-with-release: "Update & Restart" + "Release Page"
					ui.Show(func() bool {
						snap := st.UpdateSnap.Get()
						return snap.Status == UpdateAvailable || (snap.Status == UpdateError && snap.Release.AssetURL != "")
					}, func() {
						components.Button(func() string { return st.T(i18n.KeyUpdateDownloadInstall) }, components.ButtonOptions{
							Variant: components.ButtonPrimary,
							Size:    components.ButtonSizeSM,
						}).OnClick(func() {
							if st.Updater != nil {
								st.Updater.StartInstall()
							}
						})
						if page := updateReleasePageURL(st.UpdateSnap.Peek().Release, st.RepoURL); page != "" {
							components.Button(func() string { return st.T(i18n.KeyUpdateViewRelease) }, components.ButtonOptions{
								Variant: components.ButtonDefault,
								Size:    components.ButtonSizeSM,
							}).OnClick(func() {
								st.OpenExternalURL(updateReleasePageURL(st.UpdateSnap.Peek().Release, st.RepoURL))
							})
						}
					})

					// Permission error fallback: "Download Manually"
					ui.Show(func() bool {
						snap := st.UpdateSnap.Get()
						return snap.Status == UpdateError && snap.ErrMsg.key == i18n.KeyUpdateErrPermission
					}, func() {
						components.Button(func() string { return st.T(i18n.KeyUpdateDownloadManual) }, components.ButtonOptions{
							Variant: components.ButtonDefault,
							Size:    components.ButtonSizeSM,
						}).OnClick(func() {
							st.OpenExternalURL(updateManualDownloadURL(st.UpdateSnap.Peek().Release, st.RepoURL))
						})
					})

					// Downloading: "Cancel"
					ui.Show(func() bool {
						return st.UpdateSnap.Get().Status == UpdateDownloading
					}, func() {
						components.Button(func() string { return st.T(i18n.KeyUpdateCancel) }, components.ButtonOptions{
							Variant: components.ButtonDefault,
							Size:    components.ButtonSizeSM,
						}).OnClick(func() {
							if st.Updater != nil {
								st.Updater.CancelInstall()
							}
						})
					})
				})
			})

			// Download progress bar
			ui.Show(func() bool {
				stVal := st.UpdateSnap.Get().Status
				return stVal == UpdateDownloading || stVal == UpdateVerifying || stVal == UpdateApplying
			}, func() {
				ui.Box().Style(
					s.Width(s.Fill),
					s.Height(4),
					s.Radius(theme.Radius.Pill),
					s.Background(s.Palette.Border),
					s.Overflow(s.Clip),
				).Children(func() {
					ui.Box().Style(
						s.Height(s.Fill),
						s.Background(s.Palette.Text),
						s.Dynamic(func() s.Attr {
							snap := st.UpdateSnap.Get()
							pct := float32(100)
							if snap.Status == UpdateDownloading {
								p := snap.Progress.Percent()
								if p < 0 {
									pct = 30
								} else {
									pct = clampFloat32(float32(p), 0, 100)
								}
							}
							return s.Width(s.Percent(pct))
						}),
					)
				})
			})
		})
	})
}
