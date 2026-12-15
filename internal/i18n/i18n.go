package i18n

import "tiny-rtsp/internal/settings"

type Key string

const (
	KeyAppTitle Key = "app_title"

	// Statuses
	KeyStatusIdle         Key = "status_idle"
	KeyStatusConnecting   Key = "status_connecting"
	KeyStatusLive         Key = "status_live"
	KeyStatusReconnecting Key = "status_reconnecting"
	KeyStatusError        Key = "status_error"
	KeyStatusRec          Key = "status_rec"
	KeyStatusPaused       Key = "status_paused"

	// Titlebar tooltips & controls
	KeyToggleSidebar Key = "toggle_sidebar"
	KeyToggleTheme   Key = "toggle_theme"
	KeyHideToTray    Key = "hide_to_tray"
	KeyOpenSettings  Key = "open_settings"
	KeyWinMinimize   Key = "win_minimize"
	KeyWinMaximize   Key = "win_maximize"
	KeyWinRestore    Key = "win_restore"
	KeyWinClose      Key = "win_close"

	// Sidebar & Modals
	KeyStreamsHeader        Key = "streams_header"
	KeyStreamsEmpty         Key = "streams_empty"
	KeyAddStream            Key = "add_stream"
	KeyEditStream           Key = "edit_stream"
	KeyEditStreamTitle      Key = "edit_stream_title"
	KeyDeleteStream         Key = "delete_stream"
	KeyDeleteConfirmTitle   Key = "delete_confirm_title"
	KeyDeleteConfirmBody    Key = "delete_confirm_body"
	KeyConfirmDelete        Key = "confirm_delete"
	KeyStreamTransport      Key = "stream_transport"
	KeyRecentHeader         Key = "recent_header"
	KeyRecentEmpty          Key = "recent_empty"
	KeyOpenFolder           Key = "open_folder"
	KeyStreamName           Key = "stream_name"
	KeyStreamURL            Key = "stream_url"
	KeyStreamURLEmpty       Key = "stream_url_empty"
	KeyStreamDuplicateName  Key = "stream_duplicate_name"
	KeyStreamDuplicateURL   Key = "stream_duplicate_url"
	KeyToggleStreamsSection Key = "toggle_streams_section"
	KeyToggleRecentSection  Key = "toggle_recent_section"
	KeySave                 Key = "save"
	KeyCancel               Key = "cancel"
	KeyClose                Key = "close"

	// Control Strip, Stage & Multi-Pane
	KeyURLPlaceholder     Key = "url_placeholder"
	KeyConnect            Key = "connect"
	KeyDisconnect         Key = "disconnect"
	KeyStageEmptyTitle    Key = "stage_empty_title"
	KeyStageEmptyHint     Key = "stage_empty_hint"
	KeyStageConnecting    Key = "stage_connecting"
	KeyStagePausedBg      Key = "stage_paused_bg"
	KeyStagePausedUser    Key = "stage_paused_user"
	KeyStageFFmpegMissing Key = "stage_ffmpeg_missing"
	KeyStageFFmpegHint    Key = "stage_ffmpeg_hint"
	KeyDropToPlay         Key = "drop_to_play"
	KeyDropSlotHint       Key = "drop_slot_hint"
	KeyMaxPanesReached    Key = "max_panes_reached"
	KeyClosePane          Key = "close_pane"
	KeyRecPane            Key = "rec_pane"
	KeyStopRecPane        Key = "stop_rec_pane"
	KeyRenameDirFailed    Key = "rename_dir_failed"
	KeyResetZoom          Key = "reset_zoom"

	// Transport & REC Deck
	KeyPlayPreview   Key = "play_preview"
	KeyPausePreview  Key = "pause_preview"
	KeyMute          Key = "mute"
	KeyUnmute        Key = "unmute"
	KeySnapshot      Key = "snapshot"
	KeyStartRec      Key = "start_rec"
	KeyStopRec       Key = "stop_rec"
	KeyRecAll        Key = "rec_all"
	KeyStopRecAll    Key = "stop_rec_all"
	KeySnapshotSaved Key = "snapshot_saved"

	// Settings Dialog
	KeySettingsTitle      Key = "settings_title"
	KeySecAppearance      Key = "sec_appearance"
	KeySecPerformance     Key = "sec_performance"
	KeySecRecording       Key = "sec_recording"
	KeySecStorageEngine   Key = "sec_storage_engine"
	KeyDataDir            Key = "data_dir"
	KeyModePortable       Key = "mode_portable"
	KeyModeStandard       Key = "mode_standard"
	KeyOutputDir          Key = "output_dir"
	KeyBrowse             Key = "browse"
	KeyOpen               Key = "open"
	KeyTimestampEnabled   Key = "timestamp_enabled"
	KeyTimestampMode      Key = "timestamp_mode"
	KeyModeBurnIn         Key = "mode_burnin"
	KeyModeCopySRT        Key = "mode_copysrt"
	KeyTimestampPos       Key = "timestamp_pos"
	KeyPosTopLeft         Key = "pos_top_left"
	KeyPosTopRight        Key = "pos_top_right"
	KeyPosBottomLeft      Key = "pos_bottom_left"
	KeyPosBottomRight     Key = "pos_bottom_right"
	KeyTimestampSize      Key = "timestamp_size"
	KeySegmentMin         Key = "segment_min"
	KeySegmentOff         Key = "segment_off"
	KeyContainer          Key = "container"
	KeyEncoder            Key = "encoder"
	KeyEncoderAuto        Key = "encoder_auto"
	KeyEncoderCPU         Key = "encoder_cpu"
	KeyRecordAudio        Key = "record_audio"
	KeyMaxRetention       Key = "max_retention"
	KeyRetentionUnlimited Key = "retention_unlimited"
	KeyPreviewRes         Key = "preview_res"
	KeyPreviewNative      Key = "preview_native"
	KeyCloseToTray        Key = "close_to_tray"
	KeyPausePreviewBg     Key = "pause_preview_bg"
	KeyTheme              Key = "theme"
	KeyThemeDark          Key = "theme_dark"
	KeyThemeLight         Key = "theme_light"
	KeyThemeSystem        Key = "theme_system"
	KeyLanguage           Key = "language"
	KeyFFmpegStatus       Key = "ffmpeg_status"
	KeyFFmpegReady        Key = "ffmpeg_ready"
	KeyFFmpegMissing      Key = "ffmpeg_missing"
	KeyActiveEncoder      Key = "active_encoder"
	KeySettingsVersion    Key = "settings_version"
	KeyRecoveryNotice     Key = "recovery_notice"

	// About & Self-Update
	KeySettingsAboutUpdates     Key = "settings_about_updates"
	KeySettingsOpenGitHub       Key = "settings_open_github"
	KeySettingsAutoCheckUpdates Key = "settings_auto_check_updates"
	KeyUpdateCheck              Key = "update_check"
	KeyUpdateChecking           Key = "update_checking"
	KeyUpdateUpToDate           Key = "update_up_to_date"
	KeyUpdateAvailable          Key = "update_available"
	KeyUpdateDownloadInstall    Key = "update_download_install"
	KeyUpdateViewRelease        Key = "update_view_release"
	KeyUpdateDownloadManual     Key = "update_download_manual"
	KeyUpdateCancel             Key = "update_cancel"
	KeyUpdateDownloading        Key = "update_downloading"
	KeyUpdateVerifying          Key = "update_verifying"
	KeyUpdateApplying           Key = "update_applying"
	KeyUpdateBannerAvailable    Key = "update_banner_available"
	KeyUpdateBannerAction       Key = "update_banner_action"
	KeyUpdateDismiss            Key = "update_dismiss"
	KeyUpdateErrNoRelease       Key = "update_err_no_release"
	KeyUpdateErrRateLimited     Key = "update_err_rate_limited"
	KeyUpdateErrPermission      Key = "update_err_permission"
	KeyUpdateErrVerify          Key = "update_err_verify"
	KeyUpdateErrRecordingActive Key = "update_err_recording_active"
	KeyUpdateErrGeneric         Key = "update_err_generic"

	// Day Replay
	KeyReplayMode         Key = "replay_mode"
	KeyLiveMode           Key = "live_mode"
	KeyReplayEmpty        Key = "replay_empty"
	KeyReplayEmptyHint    Key = "replay_empty_hint"
	KeyReplaySelectStream Key = "replay_select_stream"
	KeyReplaySelectDate   Key = "replay_select_date"
	KeyReplayRefresh      Key = "replay_refresh"
	KeyReplayPlay         Key = "replay_play"
	KeyReplayPause        Key = "replay_pause"
	KeyReplayPrevSeg      Key = "replay_prev_seg"
	KeyReplayNextSeg      Key = "replay_next_seg"
	KeyReplaySpeed        Key = "replay_speed"
	KeyReplayLoading      Key = "replay_loading"
	KeyReplayEndOfDay     Key = "replay_end_of_day"

	// Tray
	KeyTrayShowHide Key = "tray_show_hide"
	KeyTrayQuit     Key = "tray_quit"
)

var zh = map[Key]string{
	KeyAppTitle:                 "TinyRTSP",
	KeyStatusIdle:               "空闲",
	KeyStatusConnecting:         "连接中",
	KeyStatusLive:               "实时",
	KeyStatusReconnecting:       "重连中",
	KeyStatusError:              "异常",
	KeyStatusRec:                "录制中",
	KeyStatusPaused:             "已暂停",
	KeyToggleSidebar:            "切换侧边栏",
	KeyToggleTheme:              "切换深浅主题",
	KeyHideToTray:               "最小化到托盘",
	KeyOpenSettings:             "设置",
	KeyWinMinimize:              "最小化",
	KeyWinMaximize:              "最大化",
	KeyWinRestore:               "还原",
	KeyWinClose:                 "关闭",
	KeyStreamsHeader:            "流列表",
	KeyStreamsEmpty:             "暂无预设，点击 + 保存当前地址",
	KeyAddStream:                "添加 RTSP 流",
	KeyEditStream:               "编辑",
	KeyEditStreamTitle:          "编辑 RTSP 流",
	KeyDeleteStream:             "删除",
	KeyDeleteConfirmTitle:       "确认删除流",
	KeyDeleteConfirmBody:        "确定要删除流“%s”吗？已录制的视频文件不会被删除。",
	KeyConfirmDelete:            "确认删除",
	KeyStreamTransport:          "传输协议",
	KeyRecentHeader:             "最近录制",
	KeyRecentEmpty:              "暂无录制文件",
	KeyOpenFolder:               "打开目录",
	KeyStreamName:               "名称",
	KeyStreamURL:                "RTSP 地址",
	KeyStreamURLEmpty:           "请输入 RTSP 流地址",
	KeyStreamDuplicateName:      "流名称已存在，请使用其他名称",
	KeyStreamDuplicateURL:       "该 RTSP 链接已存在于流列表中",
	KeyToggleStreamsSection:     "展开 / 收起流列表",
	KeyToggleRecentSection:      "展开 / 收起最近录制",
	KeySave:                     "保存",
	KeyCancel:                   "取消",
	KeyClose:                    "关闭",
	KeyURLPlaceholder:           "输入 rtsp://user:pass@host:554/stream ...",
	KeyConnect:                  "连接",
	KeyDisconnect:               "断开",
	KeyStageEmptyTitle:          "输入 RTSP 流地址并连接，或拖拽左侧流到此区域",
	KeyStageEmptyHint:           "支持多画面同步预览与 24×7 低内存后台录制，实时叠加时间戳",
	KeyStageConnecting:          "正在建立 RTSP 流连接…",
	KeyStagePausedBg:            "窗口已最小化至后台，预览已自动释放内存",
	KeyStagePausedUser:          "实时预览已暂停（后台录制不受影响）",
	KeyStageFFmpegMissing:       "未检测到 FFmpeg",
	KeyStageFFmpegHint:          "请安装 ffmpeg 并加入 PATH 或置于程序同级 bin 目录",
	KeyDropToPlay:               "释放以加入多画面播放",
	KeyDropSlotHint:             "拖拽左侧流到此处添加",
	KeyMaxPanesReached:          "最多同时播放 4 路 RTSP 流",
	KeyClosePane:                "关闭此画面",
	KeyRecPane:                  "录制此画面",
	KeyStopRecPane:              "停止录制此画面",
	KeyRenameDirFailed:          "录制目录重命名失败",
	KeyResetZoom:                "重置缩放",
	KeyPlayPreview:              "恢复预览",
	KeyPausePreview:             "暂停预览",
	KeyMute:                     "静音",
	KeyUnmute:                   "取消静音",
	KeySnapshot:                 "截图",
	KeyStartRec:                 "录制 REC",
	KeyStopRec:                  "停止录制",
	KeyRecAll:                   "全部录制",
	KeyStopRecAll:               "全部停止",
	KeySnapshotSaved:            "已保存截图",
	KeySettingsTitle:            "设置",
	KeySecAppearance:            "外观",
	KeySecPerformance:           "后台与性能",
	KeySecRecording:             "录制与时间戳",
	KeySecStorageEngine:         "存储与引擎",
	KeyDataDir:                  "数据目录",
	KeyModePortable:             "便携版",
	KeyModeStandard:             "标准版",
	KeyOutputDir:                "录制目录",
	KeyBrowse:                   "浏览…",
	KeyOpen:                     "打开",
	KeyTimestampEnabled:         "画面时间戳",
	KeyTimestampMode:            "时间戳模式",
	KeyModeBurnIn:               "画面烧录",
	KeyModeCopySRT:              "无损 SRT",
	KeyTimestampPos:             "时间戳位置",
	KeyPosTopLeft:               "左上",
	KeyPosTopRight:              "右上",
	KeyPosBottomLeft:            "左下",
	KeyPosBottomRight:           "右下",
	KeyTimestampSize:            "字体大小",
	KeySegmentMin:               "分段时长",
	KeySegmentOff:               "不分段",
	KeyContainer:                "封装格式",
	KeyEncoder:                  "编码策略",
	KeyEncoderAuto:              "自动硬件",
	KeyEncoderCPU:               "软件 x264",
	KeyRecordAudio:              "录制音频轨",
	KeyMaxRetention:             "保留文件上限",
	KeyRetentionUnlimited:       "不限制",
	KeyPreviewRes:               "画质上限",
	KeyPreviewNative:            "原画",
	KeyCloseToTray:              "关闭窗口时隐藏到托盘",
	KeyPausePreviewBg:           "后台隐藏时暂停预览释放内存",
	KeyTheme:                    "主题",
	KeyThemeDark:                "深色",
	KeyThemeLight:               "浅色",
	KeyThemeSystem:              "跟随系统",
	KeyLanguage:                 "语言",
	KeyFFmpegStatus:             "FFmpeg 状态",
	KeyFFmpegReady:              "已就绪",
	KeyFFmpegMissing:            "未检测到",
	KeyActiveEncoder:            "视频编码器",
	KeySettingsVersion:          "版本",
	KeyRecoveryNotice:           "已恢复 %d 个异常退出时未保存的录像",
	KeySettingsAboutUpdates:     "关于与更新",
	KeySettingsOpenGitHub:       "GitHub",
	KeySettingsAutoCheckUpdates: "启动时自动检查更新",
	KeyUpdateCheck:              "检查更新",
	KeyUpdateChecking:           "正在检查更新…",
	KeyUpdateUpToDate:           "当前已是最新版本",
	KeyUpdateAvailable:          "发现新版本 v%s",
	KeyUpdateDownloadInstall:    "更新并重启",
	KeyUpdateViewRelease:        "查看发布页",
	KeyUpdateDownloadManual:     "手动下载",
	KeyUpdateCancel:             "取消",
	KeyUpdateDownloading:        "正在下载更新 %s",
	KeyUpdateVerifying:          "正在校验安装包…",
	KeyUpdateApplying:           "正在替换程序并重启…",
	KeyUpdateBannerAvailable:    "发现新版本 v%s，可一键更新并重启",
	KeyUpdateBannerAction:       "查看更新",
	KeyUpdateDismiss:            "忽略",
	KeyUpdateErrNoRelease:       "暂无已发布的正式版本",
	KeyUpdateErrRateLimited:     "GitHub 请求过于频繁，请稍后再试",
	KeyUpdateErrPermission:      "当前安装目录无写入权限，请点击手动下载",
	KeyUpdateErrVerify:          "更新包校验失败，已取消替换",
	KeyUpdateErrRecordingActive: "正在录制中，请先停止所有录像后再更新并重启",
	KeyUpdateErrGeneric:         "检查或下载更新失败：%s",
	KeyReplayMode:               "录像回放",
	KeyLiveMode:                 "返回实时",
	KeyReplayEmpty:              "暂无可回放录像",
	KeyReplayEmptyHint:          "完成录制后，录像会按流与日期自动归档，可在此选择日期连续播放",
	KeyReplaySelectStream:       "通道",
	KeyReplaySelectDate:         "日期",
	KeyReplayRefresh:            "刷新日期",
	KeyReplayPlay:               "播放",
	KeyReplayPause:              "暂停",
	KeyReplayPrevSeg:            "上一段",
	KeyReplayNextSeg:            "下一段",
	KeyReplaySpeed:              "倍速",
	KeyReplayLoading:            "正在加载分段时长…",
	KeyReplayEndOfDay:           "当日录像播放完毕",
	KeyTrayShowHide:             "显示 / 隐藏主窗口",
	KeyTrayQuit:                 "彻底退出 TinyRTSP",
}

var en = map[Key]string{
	KeyAppTitle:                 "TinyRTSP",
	KeyStatusIdle:               "IDLE",
	KeyStatusConnecting:         "CONNECTING",
	KeyStatusLive:               "LIVE",
	KeyStatusReconnecting:       "RECONNECTING",
	KeyStatusError:              "ERROR",
	KeyStatusRec:                "REC",
	KeyStatusPaused:             "PAUSED",
	KeyToggleSidebar:            "Toggle Sidebar",
	KeyToggleTheme:              "Switch Theme",
	KeyHideToTray:               "Hide to Tray",
	KeyOpenSettings:             "Settings",
	KeyWinMinimize:              "Minimize",
	KeyWinMaximize:              "Maximize",
	KeyWinRestore:               "Restore",
	KeyWinClose:                 "Close",
	KeyStreamsHeader:            "STREAMS",
	KeyStreamsEmpty:             "No presets yet. Click + to save.",
	KeyAddStream:                "Add RTSP Stream",
	KeyEditStream:               "Edit",
	KeyEditStreamTitle:          "Edit RTSP Stream",
	KeyDeleteStream:             "Delete",
	KeyDeleteConfirmTitle:       "Delete Stream",
	KeyDeleteConfirmBody:        "Delete stream \"%s\"? Existing recordings will not be deleted.",
	KeyConfirmDelete:            "Delete",
	KeyStreamTransport:          "Transport",
	KeyRecentHeader:             "RECENT RECORDINGS",
	KeyRecentEmpty:              "No recordings yet",
	KeyOpenFolder:               "Open Folder",
	KeyStreamName:               "Name",
	KeyStreamURL:                "RTSP URL",
	KeyStreamURLEmpty:           "Please enter an RTSP URL",
	KeyStreamDuplicateName:      "Stream name already exists",
	KeyStreamDuplicateURL:       "Stream URL already exists",
	KeyToggleStreamsSection:     "Collapse / Expand Streams",
	KeyToggleRecentSection:      "Collapse / Expand Recent Recordings",
	KeySave:                     "Save",
	KeyCancel:                   "Cancel",
	KeyClose:                    "Close",
	KeyURLPlaceholder:           "rtsp://user:pass@host:554/stream",
	KeyConnect:                  "Connect",
	KeyDisconnect:               "Disconnect",
	KeyStageEmptyTitle:          "Enter an RTSP URL or drag a stream here",
	KeyStageEmptyHint:           "Multi-view live preview & ultra-low-memory 24/7 background recording",
	KeyStageConnecting:          "Connecting to RTSP stream…",
	KeyStagePausedBg:            "Running in background tray — preview decoder released",
	KeyStagePausedUser:          "Preview paused (recording continues unaffected)",
	KeyStageFFmpegMissing:       "FFmpeg not found",
	KeyStageFFmpegHint:          "Install ffmpeg in PATH or place it in ./bin next to the binary",
	KeyDropToPlay:               "Drop to add stream to view",
	KeyDropSlotHint:             "Drag a stream here",
	KeyMaxPanesReached:          "Maximum 4 concurrent RTSP streams",
	KeyClosePane:                "Close view",
	KeyRecPane:                  "Record view",
	KeyStopRecPane:              "Stop recording view",
	KeyRenameDirFailed:          "Failed to rename recording folder",
	KeyResetZoom:                "Reset Zoom",
	KeyPlayPreview:              "Resume Preview",
	KeyPausePreview:             "Pause Preview",
	KeyMute:                     "Mute",
	KeyUnmute:                   "Unmute",
	KeySnapshot:                 "Snapshot",
	KeyStartRec:                 "REC",
	KeyStopRec:                  "STOP REC",
	KeyRecAll:                   "REC All",
	KeyStopRecAll:               "Stop All",
	KeySnapshotSaved:            "Snapshot saved",
	KeySettingsTitle:            "Settings",
	KeySecAppearance:            "Appearance",
	KeySecPerformance:           "Background & Memory",
	KeySecRecording:             "Recording & Timestamp",
	KeySecStorageEngine:         "Storage & Engine",
	KeyDataDir:                  "Data Directory",
	KeyModePortable:             "Portable",
	KeyModeStandard:             "Standard",
	KeyOutputDir:                "Output Directory",
	KeyBrowse:                   "Browse…",
	KeyOpen:                     "Open",
	KeyTimestampEnabled:         "Timestamp Overlay",
	KeyTimestampMode:            "Timestamp Mode",
	KeyModeBurnIn:               "Burn-in",
	KeyModeCopySRT:              "Copy + SRT",
	KeyTimestampPos:             "Position",
	KeyPosTopLeft:               "TL",
	KeyPosTopRight:              "TR",
	KeyPosBottomLeft:            "BL",
	KeyPosBottomRight:           "BR",
	KeyTimestampSize:            "Font Size",
	KeySegmentMin:               "Segment",
	KeySegmentOff:               "Off",
	KeyContainer:                "Container",
	KeyEncoder:                  "Encoder",
	KeyEncoderAuto:              "Auto HW",
	KeyEncoderCPU:               "x264",
	KeyRecordAudio:              "Record Audio",
	KeyMaxRetention:             "Retention Cap",
	KeyRetentionUnlimited:       "Unlimited",
	KeyPreviewRes:               "Quality Limit",
	KeyPreviewNative:            "Native",
	KeyCloseToTray:              "Close Window to Tray",
	KeyPausePreviewBg:           "Pause Preview in Background",
	KeyTheme:                    "Theme",
	KeyThemeDark:                "Dark",
	KeyThemeLight:               "Light",
	KeyThemeSystem:              "System",
	KeyLanguage:                 "Language",
	KeyFFmpegStatus:             "FFmpeg Status",
	KeyFFmpegReady:              "Ready",
	KeyFFmpegMissing:            "Missing",
	KeyActiveEncoder:            "Video Encoder",
	KeySettingsVersion:          "Version",
	KeyRecoveryNotice:           "Recovered %d interrupted recording(s)",
	KeySettingsAboutUpdates:     "About & Updates",
	KeySettingsOpenGitHub:       "GitHub",
	KeySettingsAutoCheckUpdates: "Check for updates on startup",
	KeyUpdateCheck:              "Check for Updates",
	KeyUpdateChecking:           "Checking for updates…",
	KeyUpdateUpToDate:           "You are up to date",
	KeyUpdateAvailable:          "Update available: v%s",
	KeyUpdateDownloadInstall:    "Update & Restart",
	KeyUpdateViewRelease:        "Release Page",
	KeyUpdateDownloadManual:     "Download Manually",
	KeyUpdateCancel:             "Cancel",
	KeyUpdateDownloading:        "Downloading update %s",
	KeyUpdateVerifying:          "Verifying package…",
	KeyUpdateApplying:           "Installing and restarting…",
	KeyUpdateBannerAvailable:    "New version v%s is available",
	KeyUpdateBannerAction:       "View Update",
	KeyUpdateDismiss:            "Dismiss",
	KeyUpdateErrNoRelease:       "No published release found yet",
	KeyUpdateErrRateLimited:     "GitHub API rate limit reached, try again later",
	KeyUpdateErrPermission:      "Install directory is not writable; use manual download",
	KeyUpdateErrVerify:          "Update verification failed; installation aborted",
	KeyUpdateErrRecordingActive: "Stop active recordings before applying an update",
	KeyUpdateErrGeneric:         "Update failed: %s",
	KeyReplayMode:               "Day Replay",
	KeyLiveMode:                 "Back to Live",
	KeyReplayEmpty:              "No recordings available",
	KeyReplayEmptyHint:          "Completed recordings are grouped by stream and date for continuous playback",
	KeyReplaySelectStream:       "Stream",
	KeyReplaySelectDate:         "Date",
	KeyReplayRefresh:            "Refresh",
	KeyReplayPlay:               "Play",
	KeyReplayPause:              "Pause",
	KeyReplayPrevSeg:            "Previous Segment",
	KeyReplayNextSeg:            "Next Segment",
	KeyReplaySpeed:              "Speed",
	KeyReplayLoading:            "Loading segment durations…",
	KeyReplayEndOfDay:           "End of day",
	KeyTrayShowHide:             "Show / Hide Window",
	KeyTrayQuit:                 "Quit TinyRTSP",
}

// T looks up a localized string for lang, falling back to English then key name.
func T(lang settings.Language, k Key) string {
	m := zh
	if lang == settings.LangEN {
		m = en
	}
	if v, ok := m[k]; ok {
		return v
	}
	if v, ok := en[k]; ok {
		return v
	}
	return string(k)
}
