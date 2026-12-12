package ui

import (
	"fmt"
	"math"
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

const maxPaneZoom float32 = 8.0

// computeContainRect returns the centered letterbox rectangle (x, y, w, h) occupied by
// a srcW×srcH video fitted with ui.Contain inside a boxW×boxH container.
func computeContainRect(boxW, boxH float32, srcW, srcH int) (x, y, w, h float32) {
	if boxW <= 0 || boxH <= 0 {
		return 0, 0, 0, 0
	}
	if srcW <= 0 || srcH <= 0 {
		return 0, 0, boxW, boxH
	}
	scaleX := boxW / float32(srcW)
	scaleY := boxH / float32(srcH)
	scale := min(scaleX, scaleY)
	w = float32(srcW) * scale
	h = float32(srcH) * scale
	x = (boxW - w) / 2
	y = (boxH - h) / 2
	return x, y, w, h
}

// scaledTimestampFontSize scales the configured OSD font size (14/18/24/32) to the live
// preview display height so on-screen preview matches recorded burn-in proportions.
func scaledTimestampFontSize(cfgSize int, videoDisplayH float32, srcH int) float32 {
	base := float32(cfgSize)
	if base <= 0 {
		base = 24
	}
	if srcH > 0 && videoDisplayH > 0 {
		base *= videoDisplayH / float32(srcH)
	}
	if base < 10 {
		return 10
	}
	if base > 36 {
		return 36
	}
	return base
}

func clampFloat32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampPanePan(zoom, cx, cy float32) (float32, float32) {
	if zoom <= 1.0 {
		return 0.5, 0.5
	}
	half := 0.5 / zoom
	return clampFloat32(cx, half, 1-half), clampFloat32(cy, half, 1-half)
}

// zoomPaneAt adjusts preview magnification anchored under (cursorX, cursorY) within the video viewport.
// Per MyGo ScrollEvent convention, dy < 0 zooms in and dy > 0 zooms out.
func zoomPaneAt(
	curZoom, curX, curY float32,
	dy, cursorX, cursorY float32,
	rx, ry, rw, rh float32,
) (newZoom, newX, newY float32) {
	if curZoom < 1 {
		curZoom = 1
	}
	curX, curY = clampPanePan(curZoom, curX, curY)
	if dy == 0 {
		return curZoom, curX, curY
	}
	steps := clampFloat32(-dy/40.0, -3, 3)
	factor := float32(math.Pow(1.25, float64(steps)))
	nextZoom := curZoom * factor
	if nextZoom <= 1.02 {
		return 1.0, 0.5, 0.5
	}
	if nextZoom > maxPaneZoom {
		nextZoom = maxPaneZoom
	}
	fx := float32(0.5)
	fy := float32(0.5)
	if rw > 0 && rh > 0 {
		fx = clampFloat32((cursorX-rx)/rw, 0, 1)
		fy = clampFloat32((cursorY-ry)/rh, 0, 1)
	}
	anchorX := curX + (fx-0.5)/curZoom
	anchorY := curY + (fy-0.5)/curZoom
	nx := anchorX - (fx-0.5)/nextZoom
	ny := anchorY - (fy-0.5)/nextZoom
	cx, cy := clampPanePan(nextZoom, nx, ny)
	return nextZoom, cx, cy
}

func computeMinimapSize(srcW, srcH int) (mapW, mapH float32) {
	mapW = 144
	mapH = 81
	if srcW > 0 && srcH > 0 {
		mapH = mapW * float32(srcH) / float32(srcW)
	}
	mapH = clampFloat32(mapH, 64, 112)
	return mapW, mapH
}

func computeMinimapViewportRect(mapW, mapH, zoom, cx, cy float32) (x, y, w, h float32) {
	if zoom < 1 {
		zoom = 1
	}
	cx, cy = clampPanePan(zoom, cx, cy)
	w = mapW / zoom
	h = mapH / zoom
	x = clampFloat32(cx*mapW-w/2, 0, max(0, mapW-w))
	y = clampFloat32(cy*mapH-h/2, 0, max(0, mapH-h))
	return x, y, w, h
}

func renderStreamPane(st *AppState, pane *PaneState) {
	isFocusedMulti := func() bool {
		return len(st.Panes.Get()) > 1 && st.ActivePaneID.Get() == pane.ID
	}

	var videoDrag struct {
		active bool
		lastX  float32
		lastY  float32
	}
	var mapDrag struct {
		active  bool
		offsetX float32
		offsetY float32
	}

	paneBox := ui.Box().
		Label(func() string {
			if name := strings.TrimSpace(pane.StreamName.Get()); name != "" {
				return name
			}
			return pane.ID
		}).
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Position(s.Relative),
			s.Overflow(s.Clip),
			s.Background(theme.ColorPreviewStageBg),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorPaneBorder),
			s.When(isFocusedMulti, s.BorderColor(theme.ColorPaneActiveBorder)),
			s.Radius(theme.Radius.MD),
			theme.GridPaneTransition,
			s.Enter(s.Opacity(0), s.Scale(0.96)),
			s.Exit(s.Opacity(0), s.Scale(0.96)),
		).
		OnClick(func() { st.FocusPane(pane.ID) })

	paneBox.Children(func() {
		var videoWrap ui.Element
		videoWrap = ui.Box().
			Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Position(s.Relative),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Overflow(s.Clip),
				s.When(func() bool { return pane.HasFrame.Get() && pane.Zoom.Get() > 1.01 }, s.Cursor(s.CursorGrab)),
			).
			OnScroll(func(ev ui.ScrollEvent) bool {
				if !pane.HasFrame.Peek() {
					return false
				}
				st.FocusPane(pane.ID)
				sz := videoWrap.Size().Peek()
				sw, sh := pane.ResW.Peek(), pane.ResH.Peek()
				rx, ry, rw, rh := computeContainRect(sz.Width, sz.Height, sw, sh)
				if rw <= 0 || rh <= 0 {
					return false
				}
				nz, nx, ny := zoomPaneAt(
					pane.Zoom.Peek(), pane.PanX.Peek(), pane.PanY.Peek(),
					ev.DY, ev.X, ev.Y, rx, ry, rw, rh,
				)
				pane.Zoom.Set(nz)
				pane.PanX.Set(nx)
				pane.PanY.Set(ny)
				return true
			}).
			OnPointer(func(ev ui.PointerEvent) {
				if !pane.HasFrame.Peek() {
					return
				}
				z := pane.Zoom.Peek()
				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button != 0 {
						return
					}
					if ev.Clicks >= 2 && z > 1.01 {
						videoDrag.active = false
						pane.ResetZoom()
						return
					}
					if z > 1.01 {
						videoDrag.active = true
						videoDrag.lastX = ev.X
						videoDrag.lastY = ev.Y
					}
				case ui.PointerMove:
					if !videoDrag.active || z <= 1.01 {
						return
					}
					sz := videoWrap.Size().Peek()
					sw, sh := pane.ResW.Peek(), pane.ResH.Peek()
					_, _, rw, rh := computeContainRect(sz.Width, sz.Height, sw, sh)
					if rw > 0 && rh > 0 {
						dx := ev.X - videoDrag.lastX
						dy := ev.Y - videoDrag.lastY
						videoDrag.lastX = ev.X
						videoDrag.lastY = ev.Y
						nx, ny := clampPanePan(z, pane.PanX.Peek()-dx/(rw*z), pane.PanY.Peek()-dy/(rh*z))
						pane.PanX.Set(nx)
						pane.PanY.Set(ny)
					}
				case ui.PointerRelease, ui.PointerCancel:
					videoDrag.active = false
				}
			})

		videoWrap.Children(func() {
			ui.Show(pane.HasFrame, func() {
				viewportStyle := s.Dynamic(func() s.Attr {
					sz := videoWrap.Size().Get()
					sw, sh := pane.ResW.Get(), pane.ResH.Get()
					rx, ry, rw, rh := computeContainRect(sz.Width, sz.Height, sw, sh)
					return s.Of(
						s.Position(s.Absolute),
						s.Left(rx),
						s.Top(ry),
						s.Width(rw),
						s.Height(rh),
						s.Overflow(s.Clip),
					)
				})
				imgStyle := s.Dynamic(func() s.Attr {
					sz := videoWrap.Size().Get()
					sw, sh := pane.ResW.Get(), pane.ResH.Get()
					_, _, rw, rh := computeContainRect(sz.Width, sz.Height, sw, sh)
					z := pane.Zoom.Get()
					if z < 1 {
						z = 1
					}
					cx, cy := clampPanePan(z, pane.PanX.Get(), pane.PanY.Get())
					return s.Of(
						s.Position(s.Absolute),
						s.Left(-(cx*z-0.5)*rw),
						s.Top(-(cy*z-0.5)*rh),
						s.Width(rw*z),
						s.Height(rh*z),
					)
				})

				ui.Box().
					Label("video-frame-viewport").
					Style(viewportStyle).
					Children(func() {
						ui.Image(pane.Bitmap).Fit(ui.FillBox).Style(imgStyle)
					})
			}, func() {
				renderPanePlaceholder(st, pane)
			})

			// Live Timestamp OSD Preview Overlay rendered inside exact contained video rect.
			ui.Show(func() bool {
				return pane.HasFrame.Get() && st.TimestampEnabled.Get()
			}, func() {
				rectStyle := s.Dynamic(func() s.Attr {
					sz := videoWrap.Size().Get()
					sw, sh := pane.ResW.Get(), pane.ResH.Get()
					rx, ry, rw, rh := computeContainRect(sz.Width, sz.Height, sw, sh)
					pad := max(float32(6), rh*0.025)
					var justAttr, alignAttr s.Attr
					switch st.TimestampPosition.Get() {
					case settings.PosTopLeft:
						justAttr = s.Justify(s.Start)
						alignAttr = s.Align(s.Start)
					case settings.PosTopRight:
						justAttr = s.Justify(s.Start)
						alignAttr = s.Align(s.End)
					case settings.PosBottomRight:
						justAttr = s.Justify(s.End)
						alignAttr = s.Align(s.End)
					default:
						justAttr = s.Justify(s.End)
						alignAttr = s.Align(s.Start)
					}
					return s.Of(
						s.Left(rx),
						s.Top(ry),
						s.Width(rw),
						s.Height(rh),
						s.Padding(pad),
						justAttr,
						alignAttr,
					)
				})

				fontStyle := s.Dynamic(func() s.Attr {
					sz := videoWrap.Size().Get()
					sw, sh := pane.ResW.Get(), pane.ResH.Get()
					_, _, _, rh := computeContainRect(sz.Width, sz.Height, sw, sh)
					return s.FontSize(scaledTimestampFontSize(st.TimestampFontSize.Get(), rh, sh))
				})

				ui.Box().
					IgnoreInput(true).
					Style(
						s.Position(s.Absolute),
						s.Direction(s.Vertical),
						rectStyle,
					).
					Children(func() {
						ui.Box().
							Label("live-timestamp-osd").
							Style(
								s.Padding(3, 7),
								s.Radius(theme.Radius.SM),
								s.Background(theme.ColorTimestampBg),
								theme.OverlayPillTransition,
								s.Enter(s.Opacity(0)),
								s.Exit(s.Opacity(0)),
							).
							Children(func() {
								ui.Text(st.ClockText).Style(
									theme.MonoText,
									fontStyle,
									s.FontWeight(theme.Typography.WeightMedium),
									s.TextColor(theme.ColorTimestampText),
									s.NoWrap(true),
								)
							})
					})
			})
		})

		// Magnifier Minimap overlay (visible at bottom-right while zoomed in)
		ui.Show(func() bool {
			return pane.HasFrame.Get() && pane.Zoom.Get() > 1.01
		}, func() {
			ui.Column().
				Label("zoom-minimap").
				Style(
					s.Position(s.Absolute),
					s.Bottom(theme.Spacing.SM),
					s.Right(theme.Spacing.SM),
					s.Padding(6),
					s.Gap(5),
					s.Radius(theme.Radius.MD),
					s.Background(theme.ColorPreviewOverlayBg),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorPreviewOverlayBdr),
					theme.OverlayPillTransition,
					s.Enter(s.Opacity(0), s.Scale(0.94)),
					s.Exit(s.Opacity(0), s.Scale(0.94)),
				).
				Children(func() {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Gap(theme.Spacing.XS),
					).Children(func() {
						ui.Text(func() string {
							return fmt.Sprintf("%.1f×", pane.Zoom.Get())
						}).Style(
							theme.MonoText,
							s.FontSize(theme.Typography.SizeXS),
							s.FontWeight(theme.Typography.WeightSemibold),
							s.TextColor(s.Palette.Text),
							s.NoWrap(true),
						)
						components.Button(func() string { return "1:1" }, components.ButtonOptions{
							Variant: components.ButtonDefault,
							Size:    components.ButtonSizeXS,
							Tooltip: func() string { return st.T(i18n.KeyResetZoom) },
							Style:   []s.Attr{theme.MonoText, s.Padding(1, 6), s.Height(20), s.FontSize(10)},
						}).OnClick(pane.ResetZoom)
					})

					canvasSizeStyle := s.Dynamic(func() s.Attr {
						mw, mh := computeMinimapSize(pane.ResW.Get(), pane.ResH.Get())
						return s.Of(s.Width(mw), s.Height(mh))
					})

					viewportBoxStyle := s.Dynamic(func() s.Attr {
						mw, mh := computeMinimapSize(pane.ResW.Get(), pane.ResH.Get())
						bx, by, bw, bh := computeMinimapViewportRect(mw, mh, pane.Zoom.Get(), pane.PanX.Get(), pane.PanY.Get())
						return s.Of(
							s.Left(bx),
							s.Top(by),
							s.Width(bw),
							s.Height(bh),
						)
					})

					ui.Box().
						Label("zoom-minimap-canvas").
						Style(
							s.Position(s.Relative),
							s.Overflow(s.Clip),
							s.Radius(theme.Radius.SM),
							s.BorderWidth(1),
							s.BorderColor(s.Palette.Border),
							s.Background(theme.ColorPreviewStageBg),
							s.Cursor(s.CursorGrab),
							canvasSizeStyle,
						).
						OnPointer(func(ev ui.PointerEvent) {
							mw, mh := computeMinimapSize(pane.ResW.Peek(), pane.ResH.Peek())
							z := pane.Zoom.Peek()
							if mw <= 0 || mh <= 0 || z <= 1.01 {
								return
							}
							switch ev.Kind {
							case ui.PointerPress:
								if ev.Button != 0 {
									return
								}
								st.FocusPane(pane.ID)
								mapDrag.active = true
								bx, by, bw, bh := computeMinimapViewportRect(mw, mh, z, pane.PanX.Peek(), pane.PanY.Peek())
								if ev.X >= bx && ev.X <= bx+bw && ev.Y >= by && ev.Y <= by+bh {
									mapDrag.offsetX = ev.X - (bx + bw/2)
									mapDrag.offsetY = ev.Y - (by + bh/2)
								} else {
									mapDrag.offsetX = 0
									mapDrag.offsetY = 0
									cx, cy := clampPanePan(z, ev.X/mw, ev.Y/mh)
									pane.PanX.Set(cx)
									pane.PanY.Set(cy)
								}
							case ui.PointerMove:
								if !mapDrag.active {
									return
								}
								cx, cy := clampPanePan(z, (ev.X-mapDrag.offsetX)/mw, (ev.Y-mapDrag.offsetY)/mh)
								pane.PanX.Set(cx)
								pane.PanY.Set(cy)
							case ui.PointerRelease, ui.PointerCancel:
								mapDrag.active = false
							}
						}).
						Children(func() {
							ui.Image(pane.Bitmap).Fit(ui.FillBox).Style(
								s.Width(s.Fill),
								s.Height(s.Fill),
							)
							ui.Box().
								Label("zoom-minimap-box").
								IgnoreInput(true).
								Style(
									s.Position(s.Absolute),
									s.BorderWidth(1.5),
									s.BorderColor(theme.ColorZoomBoxBorder),
									s.Background(theme.ColorZoomBoxFill),
									s.Radius(2),
									viewportBoxStyle,
								)
						})
				})
		})

		// Top-left Live telemetry HUD pill
		ui.Show(pane.Connected, func() {
			ui.Row().Style(
				theme.StageOverlayPill,
				s.Position(s.Absolute),
				s.Top(theme.Spacing.SM),
				s.Left(theme.Spacing.SM),
				s.Gap(6),
				s.Enter(s.Opacity(0), s.Y(-4)),
				s.Exit(s.Opacity(0), s.Y(-4)),
			).Children(func() {
				ui.Box().Style(
					s.Size(theme.Spacing.StatusDotSize, s.Px(theme.Spacing.StatusDotSize)),
					s.Radius(theme.Radius.Pill),
					s.Background(s.Palette.Success),
					theme.ColorTransition,
					s.When(func() bool {
						return pane.PreviewPaused.Get() || pane.ConnState.Get() == media.StateConnecting || pane.ConnState.Get() == media.StateReconnecting
					}, s.Background(s.Palette.Warning)),
					s.When(func() bool { return pane.ConnState.Get() == media.StateError }, s.Background(s.Palette.Danger)),
				)
				ui.Show(func() bool { return len(st.Panes.Get()) > 1 && strings.TrimSpace(pane.StreamName.Get()) != "" }, func() {
					ui.Text(pane.StreamName).Style(
						s.FontSize(theme.Typography.SizeXS),
						s.FontWeight(theme.Typography.WeightMedium),
						s.MaxWidth(110),
						s.SingleLine(true),
					)
				})
				ui.Text(func() string {
					w, h := pane.ResW.Get(), pane.ResH.Get()
					fps := pane.FPS.Get()
					if w > 0 && h > 0 {
						return fmt.Sprintf("LIVE · %d×%d · %.1f fps", w, h, fps)
					}
					return st.T(i18n.KeyStatusConnecting)
				}).Style(theme.MonoText, s.FontSize(theme.Typography.SizeXS), s.NoWrap(true))
			})
		})

		// Top-right Recording Red Dot badge + Per-pane Record & Close controls
		ui.Row().Style(
			s.Position(s.Absolute),
			s.Top(theme.Spacing.SM),
			s.Right(theme.Spacing.SM),
			s.Gap(theme.Spacing.XS),
			s.Align(s.Center),
		).Children(func() {
			ui.Show(pane.Recording, func() {
				ui.Row().
					Label("pane-rec-indicator").
					Style(
						theme.StageOverlayPill,
						s.Gap(6),
						s.Enter(s.Opacity(0), s.Y(-4)),
						s.Exit(s.Opacity(0), s.Y(-4)),
					).
					Children(func() {
						ui.Box().Style(
							s.Size(7, 7),
							s.Radius(theme.Radius.Pill),
							s.Background(s.Palette.Danger),
						)
						ui.Text(func() string {
							return fmt.Sprintf("REC %s", FormatDuration(pane.RecordDuration.Get()))
						}).Style(theme.MonoText, s.FontSize(theme.Typography.SizeXS), s.FontWeight(theme.Typography.WeightSemibold), s.NoWrap(true))
					})
			})

			recTip := func() string {
				if pane.Recording.Get() {
					return st.T(i18n.KeyStopRecPane)
				}
				return st.T(i18n.KeyRecPane)
			}
			recBtn := ui.ButtonBase().
				Label(recTip).
				Disabled(func() bool { return !st.FFmpegReady.Get() || !pane.Connected.Get() }).
				Style(
					s.Size(24, 24),
					s.Radius(theme.Radius.MD),
					s.Background(theme.ColorPreviewOverlayBg),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorPreviewOverlayBdr),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					theme.ColorTransition,
					s.Hover(s.Background(theme.ColorControlHover), s.BorderColor(theme.ColorBorderHover)),
					s.When(pane.Recording.Get, s.BorderColor(s.Palette.Danger)),
				).
				OnClick(func() { st.ToggleRecordingPane(pane.ID) }).
				Children(func() {
					ui.Box().Style(
						s.Size(8, 8),
						s.Radius(theme.Radius.Pill),
						s.Background(s.Palette.Danger),
						s.When(pane.Recording.Get, s.Radius(1.5)),
					)
				})
			components.AttachTooltip(recBtn, recTip, "")

			components.IconButton(icons.Close, 12, func() string { return st.T(i18n.KeyClosePane) }, components.ButtonOptions{
				Variant:  components.ButtonDefault,
				Size:     components.ButtonSizeXS,
				Disabled: func() bool { return !pane.HasFrame.Get() },
				Tooltip:  func() string { return st.T(i18n.KeyClosePane) },
				Style: []s.Attr{
					s.Size(24, 24),
					s.Background(theme.ColorPreviewOverlayBg),
					s.BorderColor(theme.ColorPreviewOverlayBdr),
				},
			}).OnClick(func() { st.ClosePane(pane.ID) })
		})

		// Bottom error pill if an error occurred on this pane
		ui.Show(func() bool { return strings.TrimSpace(pane.LastError.Get()) != "" }, func() {
			ui.Row().Style(
				theme.StageOverlayPill,
				s.Position(s.Absolute),
				s.Bottom(theme.Spacing.SM),
				s.Left(theme.Spacing.SM),
				s.BorderColor(s.Palette.Danger),
				s.MaxWidth(420),
				s.Gap(theme.Spacing.SM),
				s.Enter(s.Opacity(0), s.Y(4)),
				s.Exit(s.Opacity(0), s.Y(4)),
			).Children(func() {
				ui.Box().Style(s.Size(theme.Spacing.StatusDotSize, s.Px(theme.Spacing.StatusDotSize)), s.Radius(theme.Radius.Pill), s.Background(s.Palette.Danger), s.Shrink(0))
				ui.Text(pane.LastError).Style(theme.MonoText, s.FontSize(theme.Typography.SizeXS), s.TextColor(s.Palette.Danger), s.SingleLine(true))
			})
		})
	})
}

func renderPanePlaceholder(st *AppState, pane *PaneState) {
	titleFn := func() string {
		if !st.FFmpegReady.Get() {
			return st.T(i18n.KeyStageFFmpegMissing)
		}
		if pane.Connected.Get() {
			if pane.BackgroundShed.Get() || (st.WindowHidden.Get() && st.PausePreviewBg.Get()) {
				return st.T(i18n.KeyStagePausedBg)
			}
			if pane.PreviewPaused.Get() {
				return st.T(i18n.KeyStagePausedUser)
			}
			return st.T(i18n.KeyStageConnecting)
		}
		return st.T(i18n.KeyStageEmptyTitle)
	}

	ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(theme.Spacing.LG)).Children(func() {
		ui.Box().Style(
			s.Size(36, 36),
			s.Radius(theme.Radius.Pill),
			s.Background(theme.ColorSurfaceElevated),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Align(s.Center),
			s.Justify(s.Center),
			theme.ColorTransition,
		).Children(func() {
			ui.Icon(icons.Stream).Style(s.Size(18, 18), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(titleFn).Style(
			s.FontSize(theme.Typography.SizeSM),
			s.FontWeight(theme.Typography.WeightMedium),
			s.TextColor(s.Palette.Text),
		)
	})
}
