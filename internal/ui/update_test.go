package ui

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/i18n"
	"tiny-rtsp/internal/settings"
	"tiny-rtsp/internal/updater"
)

func waitUntil(t *testing.T, timeout time.Duration, pred func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if pred() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

func TestUpdateStateManualAndSilentChecks(t *testing.T) {
	// Silent check error stays idle and does not show banner.
	silent := NewUpdateState(UpdateConfig{
		CurrentVersion: "1.0.0",
		CheckFunc: func(context.Context) (updater.CheckResult, error) {
			return updater.CheckResult{}, errors.New("network offline")
		},
	})
	defer silent.Close()
	silent.CheckAsync(false)
	time.Sleep(40 * time.Millisecond)
	if snap := silent.Snapshot(); snap.Status != UpdateIdle || snap.BannerVisible {
		t.Fatalf("silent failure should remain idle, got %+v", snap)
	}

	// Manual check with newer release shows UpdateAvailable and BannerVisible.
	upd := NewUpdateState(UpdateConfig{
		CurrentVersion: "1.0.0",
		CheckFunc: func(context.Context) (updater.CheckResult, error) {
			return updater.CheckResult{
				CurrentVersion:  "1.0.0",
				LatestVersion:   "1.1.0",
				UpdateAvailable: true,
				Release: updater.ReleaseInfo{
					TagName:  "v1.1.0",
					Version:  "1.1.0",
					AssetURL: "https://example.test/TinyRTSP.exe",
				},
			}, nil
		},
	})
	defer upd.Close()
	upd.CheckAsync(true)
	waitUntil(t, time.Second, func() bool {
		return upd.HasAvailableUpdate() && upd.BannerVisible()
	})

	upd.DismissBanner()
	if upd.BannerVisible() {
		t.Fatal("expected banner hidden after DismissBanner")
	}
}

func TestUpdateStateBlocksApplyWhileRecording(t *testing.T) {
	var stageCalled atomic.Bool
	upd := NewUpdateState(UpdateConfig{
		CurrentVersion: "1.0.0",
		CheckFunc: func(context.Context) (updater.CheckResult, error) {
			return updater.CheckResult{
				CurrentVersion:  "1.0.0",
				LatestVersion:   "1.2.0",
				UpdateAvailable: true,
				Release: updater.ReleaseInfo{
					TagName:  "v1.2.0",
					Version:  "1.2.0",
					AssetURL: "https://example.test/TinyRTSP.exe",
				},
			}, nil
		},
		StageFunc: func(context.Context, updater.ReleaseInfo, func(updater.DownloadProgress)) (string, error) {
			stageCalled.Store(true)
			return "/tmp/staged", nil
		},
		ApplyFunc: func(string) error { return nil },
		CanApply:  func() bool { return false },
	})
	defer upd.Close()

	upd.CheckAsync(true)
	waitUntil(t, time.Second, upd.HasAvailableUpdate)

	upd.StartInstall()
	snap := upd.Snapshot()
	if snap.Status != UpdateError || snap.ErrMsg.key != i18n.KeyUpdateErrRecordingActive {
		t.Fatalf("expected recording-active guard error, got %+v", snap)
	}
	if stageCalled.Load() {
		t.Fatal("StageFunc should not run when CanApply returns false")
	}
}

func TestShellRendersUpdateBannerAndAboutSection(t *testing.T) {
	upd := NewUpdateState(UpdateConfig{
		CurrentVersion: "1.0.0",
		CheckFunc: func(context.Context) (updater.CheckResult, error) {
			return updater.CheckResult{
				CurrentVersion:  "1.0.0",
				LatestVersion:   "1.3.0",
				UpdateAvailable: true,
				Release: updater.ReleaseInfo{
					TagName:  "v1.3.0",
					Version:  "1.3.0",
					HTMLURL:  "https://github.com/ygq-future/tiny-rtsp/releases/tag/v1.3.0",
					AssetURL: "https://example.test/TinyRTSP.exe",
				},
			}, nil
		},
	})
	defer upd.Close()

	cfg := settings.Default(t.TempDir())
	st := NewAppState(cfg, "1.0.0", false, AppHooks{
		Updater: upd,
		RepoURL: "https://github.com/ygq-future/tiny-rtsp",
	})
	defer st.stopReplayPlayback()

	upd.CheckAsync(true)
	waitUntil(t, time.Second, func() bool {
		return st.UpdateSnap.Peek().BannerVisible
	})

	tt := ui.NewTester(ShellView(st), 1000, 680)
	defer tt.Close()
	tt.Advance(50 * time.Millisecond)

	if _, ok := tt.Find("update-available-banner"); !ok {
		t.Fatal("expected update-available-banner to be visible")
	}

	st.SettingsOpen.Set(true)
	tt.Advance(50 * time.Millisecond)
	if _, ok := tt.Find(i18n.T(cfg.Language, i18n.KeySettingsAboutUpdates)); !ok {
		t.Fatal("expected About & Updates section in settings dialog")
	}
}
