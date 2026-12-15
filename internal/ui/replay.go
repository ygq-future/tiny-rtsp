package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/i18n"
	"tiny-rtsp/internal/media"
	"tiny-rtsp/internal/ui/components"
	"tiny-rtsp/internal/ui/icons"
	"tiny-rtsp/internal/ui/theme"
)

func (st *AppState) initReplayPlayer() {
	var mailbox *media.FrameMailbox
	mailbox = media.NewFrameMailbox(func() {
		st.Post(func() {
			if img, ok := mailbox.ConsumeDisplay(); ok {
				if img.Width > 0 && img.Height > 0 {
					if st.ReplayResW.Peek() != img.Width {
						st.ReplayResW.Set(img.Width)
					}
					if st.ReplayResH.Peek() != img.Height {
						st.ReplayResH.Set(img.Height)
					}
				}
				st.ReplayBitmap.UpdateYUV(img)
				if !st.ReplayHasFrame.Peek() {
					st.ReplayHasFrame.Set(true)
				}
			}
		})
	})

	st.replayPlayer = media.NewDayPlayer(mailbox, nil, func(ps media.DayPlaybackState) {
		st.Post(func() {
			st.ReplayPlaying.Set(ps.Playing)
			st.ReplayPaused.Set(ps.Paused)
			st.ReplaySpeed.Set(ps.Speed)
			st.ReplaySegIdx.Set(ps.SegmentIndex)
			st.ReplayPos.Set(ps.GlobalPosition)
			st.ReplayDuration.Set(ps.TotalDuration)
			st.ReplayEndOfDay.Set(ps.EndOfDay)
			if ps.Width > 0 {
				st.ReplayResW.Set(ps.Width)
			}
			if ps.Height > 0 {
				st.ReplayResH.Set(ps.Height)
			}
		})
	})
}

func (st *AppState) replayBinaries() media.Binaries {
	if st.hooks.Controller != nil {
		return st.hooks.Controller.Binaries()
	}
	return media.DiscoverBinaries(media.DiscoverOptions{})
}

// ToggleReplayMode switches between live preview grid and in-app continuous day replay.
func (st *AppState) ToggleReplayMode() {
	next := !st.ReplayOpen.Peek()
	st.ReplayOpen.Set(next)
	if next {
		st.RefreshReplayIndex()
	} else {
		st.stopReplayPlayback()
	}
}

func (st *AppState) stopReplayPlayback() {
	if st.replayProbeCancel != nil {
		st.replayProbeCancel()
		st.replayProbeCancel = nil
	}
	if st.replayPlayer != nil {
		st.replayPlayer.Stop()
	}
}

// RefreshReplayIndex scans OutputDir for finalized recordings grouped by stream and date.
func (st *AppState) RefreshReplayIndex() {
	days := media.ScanRecordingIndex(st.OutputDir.Peek())
	st.replayIndex = days

	streamSet := make(map[string]struct{})
	var streams []string
	for _, d := range days {
		if _, ok := streamSet[d.StreamName]; !ok {
			streamSet[d.StreamName] = struct{}{}
			streams = append(streams, d.StreamName)
		}
	}
	slices.Sort(streams)
	st.ReplayStreams.Set(streams)

	if len(streams) == 0 {
		st.stopReplayPlayback()
		st.ReplaySelectedStream.Set("")
		st.ReplayDates.Set(nil)
		st.ReplaySelectedDate.Set("")
		st.ReplaySegments.Set(nil)
		st.ReplayHasFrame.Set(false)
		st.ReplayDuration.Set(0)
		st.ReplayPos.Set(0)
		return
	}

	selStream := st.ReplaySelectedStream.Peek()
	if !slices.Contains(streams, selStream) {
		selStream = streams[0]
	}
	st.SelectReplayStream(selStream)
}

// SelectReplayStream filters available dates for stream and auto-selects the newest date.
func (st *AppState) SelectReplayStream(stream string) {
	st.ReplaySelectedStream.Set(stream)
	var dates []media.RecordingDay
	for _, d := range st.replayIndex {
		if d.StreamName == stream {
			dates = append(dates, d)
		}
	}
	st.ReplayDates.Set(dates)
	if len(dates) == 0 {
		st.stopReplayPlayback()
		st.ReplaySelectedDate.Set("")
		st.ReplaySegments.Set(nil)
		st.ReplayHasFrame.Set(false)
		return
	}

	curDate := st.ReplaySelectedDate.Peek()
	found := false
	for _, d := range dates {
		if d.Date == curDate {
			found = true
			break
		}
	}
	if !found {
		curDate = dates[0].Date
	}
	st.SelectReplayDate(curDate)
}

// SelectReplayDate probes segment durations for date and starts continuous playback.
func (st *AppState) SelectReplayDate(date string) {
	st.ReplaySelectedDate.Set(date)
	stream := st.ReplaySelectedStream.Peek()

	var target *media.RecordingDay
	for i := range st.replayIndex {
		if st.replayIndex[i].StreamName == stream && st.replayIndex[i].Date == date {
			target = &st.replayIndex[i]
			break
		}
	}
	if target == nil || len(target.Segments) == 0 {
		st.stopReplayPlayback()
		st.ReplaySegments.Set(nil)
		st.ReplayHasFrame.Set(false)
		return
	}

	if st.replayProbeCancel != nil {
		st.replayProbeCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	st.replayProbeCancel = cancel

	segs := append([]media.RecordingSegment(nil), target.Segments...)
	st.ReplayLoading.Set(true)
	st.ReplayHasFrame.Set(false)
	st.ReplaySegments.Set(segs)

	bins := st.replayBinaries()
	go st.probeAndLoadDay(ctx, bins, date, segs)
}

func (st *AppState) probeAndLoadDay(ctx context.Context, bins media.Binaries, date string, segs []media.RecordingSegment) {
	probed := media.ProbeDayDurations(ctx, bins.FFprobe, segs, st.replayCache)
	if ctx.Err() != nil {
		return
	}
	st.Post(func() {
		if st.ReplaySelectedDate.Peek() != date || !st.ReplayOpen.Peek() {
			return
		}
		st.ReplayLoading.Set(false)
		st.ReplaySegments.Set(probed)
		if st.replayPlayer != nil {
			st.replayPlayer.LoadDay(context.WithoutCancel(ctx), bins.FFmpeg, probed, true)
		}
	})
}

func (st *AppState) ReplayTogglePlayPause() {
	if st.replayPlayer != nil {
		st.replayPlayer.TogglePlayPause()
	}
}

func (st *AppState) ReplaySeekRatio(ratio float64) {
	st.ReplayScrubRatio(ratio, true)
}

func (st *AppState) ReplayScrubRatio(ratio float64, final bool) {
	if st.replayPlayer == nil {
		return
	}
	total := st.ReplayDuration.Peek()
	if total <= 0 {
		return
	}
	ratio = min(max(ratio, 0), 1)
	target := time.Duration(ratio * float64(total))
	st.ReplayPos.Set(target)
	if final {
		st.replayPlayer.Seek(target)
	} else {
		st.replayPlayer.ScrubPreview(target)
	}
}

func (st *AppState) ReplaySelectSegment(idx int) {
	if st.replayPlayer != nil {
		st.replayPlayer.SelectSegment(idx)
	}
}

func (st *AppState) ReplayPrevSegment() {
	if st.replayPlayer != nil {
		st.replayPlayer.SelectSegment(st.ReplaySegIdx.Peek() - 1)
	}
}

func (st *AppState) ReplayNextSegment() {
	if st.replayPlayer != nil {
		st.replayPlayer.SelectSegment(st.ReplaySegIdx.Peek() + 1)
	}
}

func (st *AppState) ReplayCycleSpeed() {
	cur := st.ReplaySpeed.Peek()
	var next float64
	switch {
	case cur < 1.5:
		next = 2.0
	case cur < 3.0:
		next = 4.0
	default:
		next = 1.0
	}
	st.ReplaySpeed.Set(next)
	if st.replayPlayer != nil {
		st.replayPlayer.SetSpeed(next)
	}
}

func renderReplayStage(st *AppState) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		renderReplayTopBar(st)
		renderReplayCanvas(st)
		renderReplayTransport(st)
	})
}

func renderReplayTopBar(st *AppState) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Shrink(0),
		s.Padding(theme.Spacing.SM, theme.Spacing.MD),
		s.Gap(theme.Spacing.XS),
		s.Background(s.Palette.Background),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
		theme.ColorTransition,
	).Children(func() {
		// Row 1: Stream selector + Refresh + Back to Live
		ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Spacing.SM), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return st.T(i18n.KeyReplaySelectStream) }).Style(
				theme.SectionHeading,
				s.Shrink(0),
			)

			ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.Height(24)).Children(func() {
				ui.Row().Style(s.Height(s.Fill), s.Gap(theme.Spacing.XS), s.Align(s.Center)).Children(func() {
					ui.For(st.ReplayStreams, func(name string) string { return name }, func(name string) {
						components.Button(func() string { return name }, components.ButtonOptions{
							Variant: components.ButtonDefault,
							Size:    components.ButtonSizeXS,
							Active:  func() bool { return st.ReplaySelectedStream.Get() == name },
						}).OnClick(func() { st.SelectReplayStream(name) })
					})
				})
			})

			components.IconButton(icons.Refresh, 14, func() string { return st.T(i18n.KeyReplayRefresh) }, components.ButtonOptions{
				Variant: components.ButtonDefault,
				Size:    components.ButtonSizeXS,
				Tooltip: func() string { return st.T(i18n.KeyReplayRefresh) },
			}).OnClick(st.RefreshReplayIndex)

			components.Button(func() string { return st.T(i18n.KeyLiveMode) }, components.ButtonOptions{
				Variant: components.ButtonPrimary,
				Size:    components.ButtonSizeXS,
			}).OnClick(st.ToggleReplayMode)
		})

		// Row 2: Date selector pills
		ui.Show(func() bool { return len(st.ReplayDates.Get()) > 0 }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Spacing.SM), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return st.T(i18n.KeyReplaySelectDate) }).Style(
					theme.SectionHeading,
					s.Shrink(0),
				)
				ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.Height(24)).Children(func() {
					ui.Row().Style(s.Height(s.Fill), s.Gap(theme.Spacing.XS), s.Align(s.Center)).Children(func() {
						ui.For(st.ReplayDates, func(d media.RecordingDay) string { return d.Date }, func(d media.RecordingDay) {
							label := fmt.Sprintf("%s (%d)", d.Date, d.SegmentCount)
							components.Button(func() string { return label }, components.ButtonOptions{
								Variant: components.ButtonDefault,
								Size:    components.ButtonSizeXS,
								Active:  func() bool { return st.ReplaySelectedDate.Get() == d.Date },
								Style:   []s.Attr{theme.MonoText},
							}).OnClick(func() { st.SelectReplayDate(d.Date) })
						})
					})
				})
			})
		})
	})
}

func renderReplayCanvas(st *AppState) {
	canvas := ui.Box().
		Label("replay-canvas").
		Style(
			s.Width(s.Fill),
			s.Grow(1),
			s.MinHeight(0),
			s.Position(s.Relative),
			s.Overflow(s.Clip),
			s.Background(theme.ColorPreviewStageBg),
			s.Align(s.Center),
			s.Justify(s.Center),
		)

	canvas.Children(func() {
		ui.Show(func() bool { return len(st.ReplaySegments.Get()) == 0 }, func() {
			ui.Column().Style(s.Align(s.Center), s.Gap(theme.Spacing.SM), s.Padding(24)).Children(func() {
				ui.Icon(icons.Replay).Style(s.Size(28, 28), s.TextColor(s.Palette.TextMuted))
				ui.Text(func() string { return st.T(i18n.KeyReplayEmpty) }).Style(
					s.FontSize(theme.Typography.SizeMD),
					s.FontWeight(theme.Typography.WeightSemibold),
					s.TextColor(s.Palette.Text),
				)
				ui.Text(func() string { return st.T(i18n.KeyReplayEmptyHint) }).Style(
					s.FontSize(theme.Typography.SizeSM),
					s.TextColor(s.Palette.TextMuted),
				)
			})
		}, func() {
			imgStyle := s.Dynamic(func() s.Attr {
				sz := canvas.Size().Get()
				sw, sh := st.ReplayResW.Get(), st.ReplayResH.Get()
				x, y, rw, rh := computeContainRect(sz.Width, sz.Height, sw, sh)
				return s.Of(
					s.Position(s.Absolute),
					s.Left(x),
					s.Top(y),
					s.Width(rw),
					s.Height(rh),
				)
			})

			ui.Show(st.ReplayHasFrame, func() {
				ui.Image(st.ReplayBitmap).Fit(ui.FillBox).Style(imgStyle)
			}, func() {
				ui.Text(func() string {
					if st.ReplayLoading.Get() {
						return st.T(i18n.KeyReplayLoading)
					}
					if st.ReplayEndOfDay.Get() {
						return st.T(i18n.KeyReplayEndOfDay)
					}
					return ""
				}).Style(
					s.FontSize(theme.Typography.SizeSM),
					s.TextColor(s.Palette.TextMuted),
				)
			})

			// Top-left monochrome HUD overlay
			ui.Row().Style(
				s.Position(s.Absolute),
				s.Top(10),
				s.Left(10),
				s.Padding(4, 10),
				s.Radius(theme.Radius.Pill),
				s.Background(theme.ColorPreviewOverlayBg),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Align(s.Center),
				s.Gap(8),
			).Children(func() {
				ui.Text(func() string {
					stream := st.ReplaySelectedStream.Get()
					date := st.ReplaySelectedDate.Get()
					segs := st.ReplaySegments.Get()
					idx := st.ReplaySegIdx.Get()
					if idx >= 0 && idx < len(segs) {
						return fmt.Sprintf("%s · %s · %d/%d · %s", stream, date, idx+1, len(segs), segs[idx].Name)
					}
					return fmt.Sprintf("%s · %s", stream, date)
				}).Style(
					theme.MonoText,
					s.FontSize(theme.Typography.SizeXS),
					s.TextColor(s.Palette.Text),
					s.NoWrap(true),
				)
			})
		})
	})
}

func renderReplayTransport(st *AppState) {
	ui.Show(func() bool { return len(st.ReplaySegments.Get()) > 0 }, func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Shrink(0),
			s.Padding(theme.Spacing.SM, theme.Spacing.MD),
			s.Gap(theme.Spacing.SM),
			s.Background(s.Palette.Background),
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(s.Palette.Border),
			theme.ColorTransition,
		).Children(func() {
			// Continuous Day Timeline Scrubber with draggable indicator & live scrub preview
			const (
				scrubberHeight float32 = 20
				railHeight     float32 = 4
				thumbPad       float32 = 7
			)
			scrubbing := ui.NewSignal(false)
			var track ui.Element
			scrubAtLocalX := func(localX float32, final bool) {
				sz := track.Size().Peek()
				usable := sz.Width - 2*thumbPad
				if usable <= 0 {
					return
				}
				ratio := float64((localX - thumbPad) / usable)
				st.ReplayScrubRatio(ratio, final)
			}

			track = ui.Box().
				Label("replay-scrubber").
				Style(
					s.Width(s.Fill),
					s.Height(scrubberHeight),
					s.Cursor(s.CursorPointer),
					s.Position(s.Relative),
				).
				OnPointer(func(ev ui.PointerEvent) {
					switch ev.Kind {
					case ui.PointerPress:
						if ev.Button == 0 {
							scrubbing.Set(true)
							scrubAtLocalX(ev.X, false)
						}
					case ui.PointerMove:
						if scrubbing.Peek() {
							scrubAtLocalX(ev.X, false)
						}
					case ui.PointerRelease, ui.PointerCancel:
						if scrubbing.Peek() {
							scrubbing.Set(false)
							scrubAtLocalX(ev.X, true)
						}
					}
				})

			track.Children(func() {
				// Rail container centered vertically on scrubberHeight; IgnoreInput so pointer always hits track.
				rail := ui.Box().
					IgnoreInput(true).
					Style(
						s.Position(s.Absolute),
						s.Left(thumbPad),
						s.Right(thumbPad),
						s.Top((scrubberHeight-railHeight)/2),
						s.Height(railHeight),
						s.Radius(theme.Radius.Pill),
						s.Background(s.Palette.Border),
						s.Overflow(s.Clip),
					)
				rail.Children(func() {
					// Filled progress bar
					ui.Box().
						IgnoreInput(true).
						Style(
							s.Height(s.Fill),
							s.Background(s.Palette.Text),
							s.Dynamic(func() s.Attr {
								total := st.ReplayDuration.Get()
								pos := st.ReplayPos.Get()
								pct := float32(0)
								if total > 0 {
									pct = clampFloat32(float32(pos)/float32(total)*100, 0, 100)
								}
								return s.Width(s.Percent(pct))
							}),
						)
				})

				// Draggable circular indicator (thumb), reactively positioned via track.Size().Get().
				ui.Box().
					Label("replay-scrubber-thumb").
					IgnoreInput(true).
					Style(
						s.Position(s.Absolute),
						s.Radius(theme.Radius.Pill),
						s.Background(s.Palette.Text),
						s.BorderWidth(2),
						s.BorderColor(s.Palette.Background),
						s.Dynamic(func() s.Attr {
							sz := track.Size().Get()
							usable := sz.Width - 2*thumbPad
							if usable < 0 {
								usable = 0
							}
							total := st.ReplayDuration.Get()
							pos := st.ReplayPos.Get()
							frac := float32(0)
							if total > 0 {
								frac = clampFloat32(float32(pos)/float32(total), 0, 1)
							}
							var thumbSz float32 = 12
							if scrubbing.Get() {
								thumbSz = 14
							}
							cx := thumbPad + usable*frac
							return s.Of(
								s.Size(thumbSz, s.Px(thumbSz)),
								s.Left(cx-thumbSz/2),
								s.Top((scrubberHeight-thumbSz)/2),
							)
						}),
					)
			})

			// Transport Buttons + Time Readout + Segment Quick-Jump Strip
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Spacing.SM)).Children(func() {
				components.IconButton(icons.SkipPrev, 14, func() string { return st.T(i18n.KeyReplayPrevSeg) }, components.ButtonOptions{
					Variant:  components.ButtonDefault,
					Size:     components.ButtonSizeXS,
					Disabled: func() bool { return st.ReplaySegIdx.Get() <= 0 },
					Tooltip:  func() string { return st.T(i18n.KeyReplayPrevSeg) },
				}).OnClick(st.ReplayPrevSegment)

				components.IconButton(func() *ui.SVG {
					if st.ReplayPlaying.Get() && !st.ReplayPaused.Get() {
						return icons.Pause
					}
					return icons.Play
				}, 14, func() string {
					if st.ReplayPlaying.Get() && !st.ReplayPaused.Get() {
						return st.T(i18n.KeyReplayPause)
					}
					return st.T(i18n.KeyReplayPlay)
				}, components.ButtonOptions{
					Variant: components.ButtonPrimary,
					Size:    components.ButtonSizeXS,
				}).OnClick(st.ReplayTogglePlayPause)

				components.IconButton(icons.SkipNext, 14, func() string { return st.T(i18n.KeyReplayNextSeg) }, components.ButtonOptions{
					Variant: components.ButtonDefault,
					Size:    components.ButtonSizeXS,
					Disabled: func() bool {
						return st.ReplaySegIdx.Get() >= len(st.ReplaySegments.Get())-1
					},
					Tooltip: func() string { return st.T(i18n.KeyReplayNextSeg) },
				}).OnClick(st.ReplayNextSegment)

				components.Button(func() string {
					return fmt.Sprintf("%.0fx", st.ReplaySpeed.Get())
				}, components.ButtonOptions{
					Variant: components.ButtonDefault,
					Size:    components.ButtonSizeXS,
					Tooltip: func() string { return st.T(i18n.KeyReplaySpeed) },
					Style:   []s.Attr{theme.MonoText, s.Width(42)},
				}).OnClick(st.ReplayCycleSpeed)

				ui.Text(func() string {
					return fmt.Sprintf("%s / %s", FormatDuration(st.ReplayPos.Get()), FormatDuration(st.ReplayDuration.Get()))
				}).Style(
					theme.MonoText,
					s.FontSize(theme.Typography.SizeXS),
					s.TextColor(s.Palette.TextMuted),
					s.NoWrap(true),
					s.Shrink(0),
				)

				// Horizontal segment jump strip
				ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.Height(24)).Children(func() {
					ui.Row().Style(s.Height(s.Fill), s.Gap(theme.Spacing.XS), s.Align(s.Center)).Children(func() {
						ui.For(st.ReplaySegments, func(seg media.RecordingSegment) string { return seg.Path }, func(seg media.RecordingSegment) {
							label := seg.StartTime.Format("15:04")
							if strings.TrimSpace(label) == "" {
								label = seg.Name
							}
							components.Button(func() string { return label }, components.ButtonOptions{
								Variant: components.ButtonGhost,
								Size:    components.ButtonSizeXS,
								Active: func() bool {
									segs := st.ReplaySegments.Get()
									idx := st.ReplaySegIdx.Get()
									return idx >= 0 && idx < len(segs) && segs[idx].Path == seg.Path
								},
								Style: []s.Attr{theme.MonoText},
							}).OnClick(func() {
								for i, candidate := range st.ReplaySegments.Peek() {
									if candidate.Path == seg.Path {
										st.ReplaySelectSegment(i)
										break
									}
								}
							})
						})
					})
				})
			})
		})
	})
}
