// Package app orchestrates the TinyRTSP desktop lifecycle, tray integration,
// single-instance lock, and self-update handoff.
package app

import (
	"context"
	"fmt"
	"log"
	"os"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/applog"
	"tiny-rtsp/internal/i18n"
	"tiny-rtsp/internal/media"
	"tiny-rtsp/internal/settings"
	appUI "tiny-rtsp/internal/ui"
	"tiny-rtsp/internal/ui/assets"
	"tiny-rtsp/internal/ui/theme"
	"tiny-rtsp/internal/updater"
)

// Application identity metadata. Version may be overridden via -ldflags.
const (
	Name        = "tiny-rtsp"
	DisplayName = "TinyRTSP"
	RepoOwner   = "ygq-future"
	RepoName    = "tiny-rtsp"
	RepoURL     = "https://github.com/" + RepoOwner + "/" + RepoName
)

var Version = "1.0.0"

// Run initializes identity, single-instance lock, configuration, logging,
// media engine, system tray daemon lifecycle, and the MyGo 1.0 native window loop.
func Run() {
	// Configure app name/version BEFORE RequestSingleInstanceLock so the per-user
	// single-instance socket & lock file derive cleanly from Name ("tiny-rtsp").
	mygo.App.SetName(Name)
	mygo.App.SetVersion(Version)

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	paths := ResolvePaths()
	rotWriter, err := applog.NewRotatingWriter(paths.LogFile, applog.DefaultMaxBytes, applog.DefaultMaxBackups)
	var logger *applog.Logger
	if err == nil {
		logger = applog.NewLogger(rotWriter)
	} else {
		logger = applog.NewLogger(os.Stderr)
	}

	cfg, err := settings.Load(paths.SettingsFile, paths.Recordings)
	if err != nil {
		logger.Warnf("settings load fallback: %v", err)
	}
	_ = os.MkdirAll(cfg.OutputDir, 0o755)

	bins := media.DiscoverBinaries(media.DiscoverOptions{
		ExeDir:        paths.ExeDir,
		AppDataBinDir: paths.BinDir,
	})
	logger.Infof("startup version=%s portable=%v ffmpeg=%q ffprobe=%q", Version, paths.Portable, bins.FFmpeg, bins.FFprobe)

	// Keep running in the tray even when the main window is closed/hidden.
	mygo.App.OnWindowAllClosed(func() {})

	var (
		win          *mygo.Window
		tray         *mygo.Tray
		trayMenu     *mygo.Menu
		itemToggle   *mygo.MenuItem
		itemRec      *mygo.MenuItem
		itemOpenDir  *mygo.MenuItem
		itemQuit     *mygo.MenuItem
		state        *appUI.AppState
		controller   *media.StreamController
		quitting     atomic.Bool
		lastTrayRec  atomic.Bool
		lastTrayLang settings.Language
	)

	isMaximized := ui.NewSignal(false)

	presentWindow := func() {
		if win == nil {
			return
		}
		if win.IsMinimized() {
			win.Restore()
		}
		win.Show()
		win.Focus()
		if controller != nil {
			controller.SetWindowVisible(true)
		}
	}

	hideMainWindow := func() {
		if win == nil {
			return
		}
		win.Hide()
		if controller != nil {
			controller.SetWindowVisible(false)
		}
	}

	idleTrayPNG := assets.TrayIconPNG
	if len(idleTrayPNG) == 0 {
		idleTrayPNG = trayIconPNG(false)
	}

	syncTray := func() {
		if tray == nil || state == nil || controller == nil {
			return
		}
		rec := controller.IsRecording()
		lang := state.Lang.Peek()
		if lastTrayRec.Swap(rec) != rec {
			if rec {
				_ = tray.SetIcon(trayIconPNG(true), false)
			} else {
				_ = tray.SetIcon(idleTrayPNG, runtime.GOOS == "darwin")
			}
		}
		if rec {
			tray.SetToolTip(fmt.Sprintf("%s — %s", DisplayName, i18n.T(lang, i18n.KeyStatusRec)))
		} else {
			tray.SetToolTip(DisplayName)
		}
		if itemRec != nil {
			if rec {
				itemRec.SetLabel(i18n.T(lang, i18n.KeyStopRec))
			} else {
				itemRec.SetLabel(i18n.T(lang, i18n.KeyStartRec))
			}
		}
		if lastTrayLang != lang {
			lastTrayLang = lang
			if itemToggle != nil {
				itemToggle.SetLabel(i18n.T(lang, i18n.KeyTrayShowHide))
			}
			if itemOpenDir != nil {
				itemOpenDir.SetLabel(i18n.T(lang, i18n.KeyOpenFolder))
			}
			if itemQuit != nil {
				itemQuit.SetLabel(i18n.T(lang, i18n.KeyTrayQuit))
			}
		}
	}

	controller = media.NewStreamController(
		bins,
		cfg,
		logger,
		nil,
		func(tel media.Telemetry) {
			if state != nil {
				state.ApplyTelemetry(tel)
			}
		},
	)

	currentExe, _ := os.Executable()
	updaterState := appUI.NewUpdateState(appUI.UpdateConfig{
		CurrentVersion: Version,
		Logger:         logger,
		CheckFunc: func(ctx context.Context) (updater.CheckResult, error) {
			return updater.CheckLatest(ctx, updater.CheckOptions{
				Owner:          RepoOwner,
				Repo:           RepoName,
				CurrentVersion: Version,
			})
		},
		StageFunc: func(ctx context.Context, rel updater.ReleaseInfo, onProgress func(updater.DownloadProgress)) (string, error) {
			return updater.StageUpdate(ctx, updater.StageOptions{
				Release:       rel,
				TargetExePath: currentExe,
				OnProgress:    onProgress,
			})
		},
		ApplyFunc: func(stagedPath string) error {
			return updater.ApplyAndRelaunch(currentExe, stagedPath, updater.ApplyOptions{
				CurrentPID: os.Getpid(),
			})
		},
		CanApply: func() bool {
			return controller == nil || !controller.IsRecording()
		},
		OnBeforeRestart: func() {
			if state != nil {
				_ = settings.Save(paths.SettingsFile, state.SnapshotSettings(), paths.Recordings)
			}
			if controller != nil {
				controller.Shutdown(5 * time.Second)
			}
		},
		OnRestartExit: func() {
			quitting.Store(true)
			mygo.RunOnMain(func() {
				mygo.App.Quit()
			})
		},
	})

	state = appUI.NewAppState(cfg, Version, bins.Ready(), appUI.AppHooks{
		Controller: controller,
		Updater:    updaterState,
		RepoURL:    RepoURL,
		DataDir:    paths.DataDir,
		Portable:   paths.Portable,
		SaveSettings: func(s settings.Settings) {
			if err := settings.Save(paths.SettingsFile, s, paths.Recordings); err != nil {
				logger.Warnf("save settings failed: %v", err)
			}
		},
		OpenFolder: func(path string) {
			go openPathInExplorer(path)
		},
		OpenExternalURL: func(rawURL string) {
			go func() {
				_ = mygo.Shell.OpenExternal(rawURL)
			}()
		},
		BrowseDir: func(current string) string {
			picked, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:            win,
				Title:             "Select Recording Directory",
				DefaultPath:       current,
				Directory:         true,
				CreateDirectories: true,
			})
			if err != nil || len(picked) == 0 {
				return ""
			}
			return picked[0]
		},
		Window: appUI.WindowControls{
			IsMaximized: isMaximized,
			OnMinimize: func() {
				if win != nil {
					win.Minimize()
				}
			},
			OnToggleMax: func() {
				if win != nil {
					win.ToggleMaximize()
				}
			},
			OnHideTray: hideMainWindow,
			OnClose: func() {
				if win != nil {
					win.Close()
				}
			},
		},
		OnTraySync: func() {
			mygo.RunOnMain(syncTray)
		},
	})
	controller.SetPaneFrameNotify(state.NotifyPaneFrame)

	// Salvage recording files left unfinished by a crash or forced kill. Runs off the
	// startup path; it only touches staging files from the previous process.
	go func() {
		recovered := media.RecoverInterruptedRecordings(cfg.OutputDir, bins.FFmpeg)
		for _, f := range recovered {
			logger.Warnf("recovered interrupted recording: %s (%d bytes)", f.Path, f.Size)
		}
		if len(recovered) == 0 {
			return
		}
		mygo.RunOnMain(func() {
			state.NotifyRecoveredRecordings(recovered)
		})
	}()

	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		presentWindow()
	})

	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			presentWindow()
		}
	})

	mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) {
		quitting.Store(true)
	})

	bgHex := "#09090b"
	if cfg.Theme == settings.ThemeLight {
		bgHex = "#ffffff"
	}

	mygo.App.WhenReady(func() {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:             DisplayName,
			Width:             1080,
			Height:            680,
			MinWidth:          780,
			MinHeight:         500,
			TitleBarStyle:     mygo.TitleBarHidden,
			TitleBarHeight:    int(theme.Spacing.TitleBarHeight),
			HideWindowButtons: true,
			BackgroundColor:   bgHex,
			StateKey:          "main",
			Content:           ui.View(appUI.ShellView(state)),
		})
		if len(assets.WindowIconPNG) > 0 {
			_ = win.SetIcon(assets.WindowIconPNG)
		} else {
			_ = win.SetIcon(trayIconPNG(false))
		}
		applyProcessWindowIcons()

		win.OnMaximize(func() {
			win.Update(func() { isMaximized.Set(true) })
		})
		win.OnUnmaximize(func() {
			win.Update(func() { isMaximized.Set(false) })
		})
		win.OnMinimize(func() {
			controller.SetWindowVisible(false)
		})
		win.OnRestore(func() {
			controller.SetWindowVisible(true)
		})
		win.OnHide(func() {
			controller.SetWindowVisible(false)
		})
		win.OnShow(func() {
			controller.SetWindowVisible(true)
		})
		win.OnClose(func(e *mygo.CloseEvent) {
			if quitting.Load() {
				return
			}
			// Always keep running in tray if CloseToTray is enabled or a recording is active.
			if state.CloseToTray.Peek() || controller.IsRecording() {
				e.PreventDefault()
				hideMainWindow()
			}
		})

		lang := state.Lang.Peek()
		lastTrayLang = lang
		itemToggle = &mygo.MenuItem{
			ID:    "toggle-window",
			Label: i18n.T(lang, i18n.KeyTrayShowHide),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if win.IsVisible() && !win.IsMinimized() {
					hideMainWindow()
				} else {
					presentWindow()
				}
			},
		}
		itemRec = &mygo.MenuItem{
			ID:    "toggle-rec",
			Label: i18n.T(lang, i18n.KeyStartRec),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				win.Update(func() {
					state.ToggleRecording()
				})
				syncTray()
			},
		}
		itemOpenDir = &mygo.MenuItem{
			ID:    "open-dir",
			Label: i18n.T(lang, i18n.KeyOpenFolder),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				state.OpenOutputFolder()
			},
		}
		itemQuit = &mygo.MenuItem{
			ID:    "quit",
			Label: i18n.T(lang, i18n.KeyTrayQuit),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				quitting.Store(true)
				mygo.App.Quit()
			},
		}

		trayMenu = mygo.NewMenu([]*mygo.MenuItem{
			itemToggle,
			itemRec,
			itemOpenDir,
			mygo.Separator(),
			itemQuit,
		})

		t, trayErr := mygo.NewTray(mygo.TrayOptions{
			ID:             "tiny-rtsp-tray",
			Icon:           idleTrayPNG,
			IconIsTemplate: runtime.GOOS == "darwin",
			ToolTip:        DisplayName,
		})
		if cfg.AutoCheckUpdates {
			updaterState.CheckAsync(false)
		}

		if trayErr != nil {
			logger.Warnf("tray unavailable: %v", trayErr)
		} else {
			tray = t
			if runtime.GOOS == "linux" {
				tray.SetMenu(trayMenu)
				tray.OnClick(func() {
					if win.IsVisible() {
						hideMainWindow()
					} else {
						presentWindow()
					}
				})
			} else {
				tray.OnClick(func() {
					if win.IsVisible() && !win.IsMinimized() {
						hideMainWindow()
					} else {
						presentWindow()
					}
				})
				tray.OnRightClick(func() {
					tray.SetMenu(trayMenu)
					defer tray.SetMenu(nil)
					tray.PopUpMenu()
				})
			}
		}
	})

	mygo.App.OnWillQuit(func(_ *mygo.QuitEvent) {
		quitting.Store(true)
		updaterState.Close()
		if controller != nil {
			controller.Shutdown(5 * time.Second)
		}
		if state != nil {
			_ = settings.Save(paths.SettingsFile, state.SnapshotSettings(), paths.Recordings)
		}
		if tray != nil {
			tray.Destroy()
			tray = nil
		}
		if rotWriter != nil {
			_ = rotWriter.Close()
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
