package media

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// RecoverInterruptedRecordings salvages recordings that were still being written when
// the previous process died (crash, power loss, forced kill).
//
// Every MP4 session streams into a crash-safe "<stem>.recording.mkv" and that staging
// file is only remuxed away by a clean stop, so any staging file found at startup is by
// definition an interrupted recording. The staging file already holds every cluster
// FFmpeg flushed to disk, which makes it the progress record itself: no separate
// per-second journal is needed to know the footage and its time range (the stem carries
// the start time, the file mtime the last written frame).
//
// Each survivor is remuxed into its faststart MP4; when FFmpeg is unavailable or the
// remux fails the raw Matroska is kept playable under the final ".mkv" name instead of
// leaving an invisible staging file behind.
//
// It must only run at startup, before any new recording targets the same directory.
func RecoverInterruptedRecordings(root, ffmpegPath string) []RecordingFile {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil
	}

	var staging []RecordingFile
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr == nil && d != nil && !d.IsDir() {
			name := d.Name()
			if !strings.HasPrefix(name, ".") && strings.HasSuffix(strings.ToLower(name), stagingMKVSuffix) {
				if info, infoErr := d.Info(); infoErr == nil {
					staging = append(staging, RecordingFile{Name: name, Path: path, Size: info.Size(), ModTime: info.ModTime()})
				}
			}
		}
		return nil
	})
	if len(staging) == 0 {
		return nil
	}
	sort.Slice(staging, func(i, j int) bool { return staging[i].ModTime.Before(staging[j].ModTime) })

	ctx := context.Background()
	recovered := make([]RecordingFile, 0, len(staging))
	for _, item := range staging {
		finalMP4 := strings.TrimSuffix(item.Path, stagingMKVSuffix) + ".mp4"
		if info, err := os.Stat(finalMP4); err == nil && info.Size() > 0 {
			// The remux finished before the crash; only the staging file was left behind.
			_ = os.Remove(item.Path)
			recovered = append(recovered, RecordingFile{Name: filepath.Base(finalMP4), Path: finalMP4, Size: info.Size(), ModTime: info.ModTime()})
			continue
		}
		if item.Size == 0 {
			_ = os.Remove(item.Path)
			continue
		}
		if ffmpegPath != "" {
			if err := remuxMKVToFaststartMP4(ctx, ffmpegPath, item.Path, finalMP4); err == nil {
				if info, statErr := os.Stat(finalMP4); statErr == nil && info.Size() > 0 {
					recovered = append(recovered, RecordingFile{Name: filepath.Base(finalMP4), Path: finalMP4, Size: info.Size(), ModTime: info.ModTime()})
					continue
				}
			}
		}
		finalMKV := strings.TrimSuffix(item.Path, stagingMKVSuffix) + ".mkv"
		if err := os.Rename(item.Path, finalMKV); err == nil {
			if info, statErr := os.Stat(finalMKV); statErr == nil {
				recovered = append(recovered, RecordingFile{Name: filepath.Base(finalMKV), Path: finalMKV, Size: info.Size(), ModTime: info.ModTime()})
			}
		}
	}
	return recovered
}
