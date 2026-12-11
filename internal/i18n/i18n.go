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

	// Sidebar
	KeyStreamsHeader Key = "streams_header"
	KeyStreamsEmpty  Key = "streams_empty"
	KeyAddStream     Key = "add_stream"
	KeyDeleteStream  Key = "delete_stream"
	KeyRecentHeader  Key = "recent_header"
	KeyRecentEmpty   Key = "recent_empty"
	KeyOpenFolder    Key = "open_folder"
	KeyStreamName    Key = "stream_name"
	KeyStreamURL     Key = "stream_url"
	KeySave          Key = "save"
	KeyCancel        Key = "cancel"
	KeyClose         Key = "close"

	// Control Strip & Stage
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

	// Transport & REC Deck
	KeyPlayPreview   Key = "play_preview"
	KeyPausePreview  Key = "pause_preview"
	KeyMute          Key = "mute"
	KeyUnmute        Key = "unmute"
	KeySnapshot      Key = "snapshot"
	KeyStartRec      Key = "start_rec"
	KeyStopRec       Key = "stop_rec"
	KeySnapshotSaved Key = "snapshot_saved"

	// Settings Dialog
	KeySettingsTitle      Key = "settings_title"
	KeySecAppearance      Key = "sec_appearance"
	KeySecPerformance     Key = "sec_performance"
	KeySecRecording       Key = "sec_recording"
	KeySecStorageEngine   Key = "sec_storage_engine"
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
	KeyTimestampFmt       Key = "timestamp_fmt"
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

	// Tray
	KeyTrayShowHide Key = "tray_show_hide"
	KeyTrayQuit     Key = "tray_quit"
)

var zh = map[Key]string{
	KeyAppTitle:           "TinyRTSP",
	KeyStatusIdle:         "空闲",
	KeyStatusConnecting:   "连接中",
	KeyStatusLive:         "实时",
	KeyStatusReconnecting: "重连中",
	KeyStatusError:        "异常",
	KeyStatusRec:          "录制中",
	KeyStatusPaused:       "已暂停",
	KeyToggleSidebar:      "切换侧边栏",
	KeyToggleTheme:        "切换深浅主题",
	KeyHideToTray:         "最小化到托盘",
	KeyOpenSettings:       "设置",
	KeyWinMinimize:        "最小化",
	KeyWinMaximize:        "最大化",
	KeyWinRestore:         "还原",
	KeyWinClose:           "关闭",
	KeyStreamsHeader:      "流列表",
	KeyStreamsEmpty:       "暂无预设，点击 + 保存当前地址",
	KeyAddStream:          "添加 RTSP 流",
	KeyDeleteStream:       "删除",
	KeyRecentHeader:       "最近录制",
	KeyRecentEmpty:        "暂无录制文件",
	KeyOpenFolder:         "打开目录",
	KeyStreamName:         "名称",
	KeyStreamURL:          "RTSP 地址",
	KeySave:               "保存",
	KeyCancel:             "取消",
	KeyClose:              "关闭",
	KeyURLPlaceholder:     "输入 rtsp://user:pass@host:554/stream ...",
	KeyConnect:            "连接",
	KeyDisconnect:         "断开",
	KeyStageEmptyTitle:    "输入 RTSP 流地址并连接",
	KeyStageEmptyHint:     "支持 24×7 低内存后台录制，支持画面实时叠加时间戳",
	KeyStageConnecting:    "正在建立 RTSP 流连接…",
	KeyStagePausedBg:      "窗口已最小化至后台，预览已自动释放内存",
	KeyStagePausedUser:    "实时预览已暂停（后台录制不受影响）",
	KeyStageFFmpegMissing: "未检测到 FFmpeg",
	KeyStageFFmpegHint:    "请安装 ffmpeg 并加入 PATH 或置于程序同级 bin 目录",
	KeyPlayPreview:        "恢复预览",
	KeyPausePreview:       "暂停预览",
	KeyMute:               "静音",
	KeyUnmute:             "取消静音",
	KeySnapshot:           "截图",
	KeyStartRec:           "录制 REC",
	KeyStopRec:            "停止录制",
	KeySnapshotSaved:      "已保存截图",
	KeySettingsTitle:      "设置",
	KeySecAppearance:      "外观",
	KeySecPerformance:     "后台与性能",
	KeySecRecording:       "录制与时间戳",
	KeySecStorageEngine:   "存储与引擎",
	KeyOutputDir:          "录制目录",
	KeyBrowse:             "浏览…",
	KeyOpen:               "打开",
	KeyTimestampEnabled:   "录制带时间戳",
	KeyTimestampMode:      "时间戳模式",
	KeyModeBurnIn:         "画面烧录",
	KeyModeCopySRT:        "无损 SRT",
	KeyTimestampPos:       "时间戳位置",
	KeyPosTopLeft:         "左上",
	KeyPosTopRight:        "右上",
	KeyPosBottomLeft:      "左下",
	KeyPosBottomRight:     "右下",
	KeyTimestampFmt:       "时间格式",
	KeyTimestampSize:      "字体大小",
	KeySegmentMin:         "分段时长",
	KeySegmentOff:         "不分段",
	KeyContainer:          "封装格式",
	KeyEncoder:            "编码策略",
	KeyEncoderAuto:        "自动硬件",
	KeyEncoderCPU:         "软件 x264",
	KeyRecordAudio:        "录制音频轨",
	KeyMaxRetention:       "保留文件上限",
	KeyRetentionUnlimited: "不限制",
	KeyPreviewRes:         "预览画质上限",
	KeyPreviewNative:      "原始",
	KeyCloseToTray:        "关闭窗口时隐藏到托盘",
	KeyPausePreviewBg:     "后台隐藏时暂停预览释放内存",
	KeyTheme:              "主题",
	KeyThemeDark:          "深色",
	KeyThemeLight:         "浅色",
	KeyThemeSystem:        "跟随系统",
	KeyLanguage:           "语言",
	KeyFFmpegStatus:       "FFmpeg 状态",
	KeyFFmpegReady:        "已就绪",
	KeyFFmpegMissing:      "未检测到",
	KeyActiveEncoder:      "视频编码器",
	KeySettingsVersion:    "版本",
	KeyTrayShowHide:       "显示 / 隐藏主窗口",
	KeyTrayQuit:           "彻底退出 TinyRTSP",
}

var en = map[Key]string{
	KeyAppTitle:           "TinyRTSP",
	KeyStatusIdle:         "IDLE",
	KeyStatusConnecting:   "CONNECTING",
	KeyStatusLive:         "LIVE",
	KeyStatusReconnecting: "RECONNECTING",
	KeyStatusError:        "ERROR",
	KeyStatusRec:          "REC",
	KeyStatusPaused:       "PAUSED",
	KeyToggleSidebar:      "Toggle Sidebar",
	KeyToggleTheme:        "Switch Theme",
	KeyHideToTray:         "Hide to Tray",
	KeyOpenSettings:       "Settings",
	KeyWinMinimize:        "Minimize",
	KeyWinMaximize:        "Maximize",
	KeyWinRestore:         "Restore",
	KeyWinClose:           "Close",
	KeyStreamsHeader:      "STREAMS",
	KeyStreamsEmpty:       "No presets yet. Click + to save.",
	KeyAddStream:          "Add RTSP Stream",
	KeyDeleteStream:       "Delete",
	KeyRecentHeader:       "RECENT RECORDINGS",
	KeyRecentEmpty:        "No recordings yet",
	KeyOpenFolder:         "Open Folder",
	KeyStreamName:         "Name",
	KeyStreamURL:          "RTSP URL",
	KeySave:               "Save",
	KeyCancel:             "Cancel",
	KeyClose:              "Close",
	KeyURLPlaceholder:     "rtsp://user:pass@host:554/stream",
	KeyConnect:            "Connect",
	KeyDisconnect:         "Disconnect",
	KeyStageEmptyTitle:    "Enter an RTSP URL to begin",
	KeyStageEmptyHint:     "Ultra-low-memory 24/7 background recording with timestamp overlay",
	KeyStageConnecting:    "Connecting to RTSP stream…",
	KeyStagePausedBg:      "Running in background tray — preview decoder released",
	KeyStagePausedUser:    "Preview paused (recording continues unaffected)",
	KeyStageFFmpegMissing: "FFmpeg not found",
	KeyStageFFmpegHint:    "Install ffmpeg in PATH or place it in ./bin next to the binary",
	KeyPlayPreview:        "Resume Preview",
	KeyPausePreview:       "Pause Preview",
	KeyMute:               "Mute",
	KeyUnmute:             "Unmute",
	KeySnapshot:           "Snapshot",
	KeyStartRec:           "REC",
	KeyStopRec:            "STOP REC",
	KeySnapshotSaved:      "Snapshot saved",
	KeySettingsTitle:      "Settings",
	KeySecAppearance:      "Appearance",
	KeySecPerformance:     "Background & Memory",
	KeySecRecording:       "Recording & Timestamp",
	KeySecStorageEngine:   "Storage & Engine",
	KeyOutputDir:          "Output Directory",
	KeyBrowse:             "Browse…",
	KeyOpen:               "Open",
	KeyTimestampEnabled:   "Timestamp Overlay",
	KeyTimestampMode:      "Timestamp Mode",
	KeyModeBurnIn:         "Burn-in",
	KeyModeCopySRT:        "Copy + SRT",
	KeyTimestampPos:       "Position",
	KeyPosTopLeft:         "TL",
	KeyPosTopRight:        "TR",
	KeyPosBottomLeft:      "BL",
	KeyPosBottomRight:     "BR",
	KeyTimestampFmt:       "Format",
	KeyTimestampSize:      "Font Size",
	KeySegmentMin:         "Segment",
	KeySegmentOff:         "Off",
	KeyContainer:          "Container",
	KeyEncoder:            "Encoder",
	KeyEncoderAuto:        "Auto HW",
	KeyEncoderCPU:         "x264",
	KeyRecordAudio:        "Record Audio",
	KeyMaxRetention:       "Retention Cap",
	KeyRetentionUnlimited: "Unlimited",
	KeyPreviewRes:         "Preview Cap",
	KeyPreviewNative:      "Native",
	KeyCloseToTray:        "Close Window to Tray",
	KeyPausePreviewBg:     "Pause Preview in Background",
	KeyTheme:              "Theme",
	KeyThemeDark:          "Dark",
	KeyThemeLight:         "Light",
	KeyThemeSystem:        "System",
	KeyLanguage:           "Language",
	KeyFFmpegStatus:       "FFmpeg Status",
	KeyFFmpegReady:        "Ready",
	KeyFFmpegMissing:      "Missing",
	KeyActiveEncoder:      "Video Encoder",
	KeySettingsVersion:    "Version",
	KeyTrayShowHide:       "Show / Hide Window",
	KeyTrayQuit:           "Quit TinyRTSP",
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
