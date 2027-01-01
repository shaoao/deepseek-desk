package appui

import (
	"fmt"
	"log"
	"math"
	"runtime/debug"
	"strings"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func miniSessionTitle(snap service.Snapshot) string {
	for _, s := range snap.Sessions {
		if s.ID == snap.CurrentID && strings.TrimSpace(s.Title) != "" {
			return s.Title
		}
	}
	if snap.CurrentID == "" {
		return T("新对话")
	}
	return T("未命名对话")
}

// toggleMiniMode morphs the main window into the always-on-top mini reader
// and back again.
func (a *App) toggleMiniMode() {
	mygo.RunOnMain(func() {
		if a.miniMode {
			a.restoreMainFromMini()
		} else {
			a.enterMiniMode()
		}
	})
}

// enterMiniMode saves the current window frame, switches to the compact
// reader layout, pins the window on top and smoothly shrinks the window into
// a 420×620 card anchored near the top-right of where the main window sat.
func (a *App) enterMiniMode() {
	w := a.win
	if w == nil || w.IsDestroyed() || a.miniMode {
		return
	}
	from := w.Bounds()
	if from.Width < 200 || from.Height < 200 {
		return
	}
	a.mainWinBounds = from
	target := miniTargetBounds(from)
	a.closeSessionMenu()
	a.resetFindState()
	a.batchExportOpen = false
	a.lightboxOpen = false
	a.closeHTMLPreviewPanel()
	a.cancelVersionFades()
	a.verHoldMsg = ""
	a.list.HoldTail = false
	a.miniMode = true
	a.miniPinned = true
	// While the frame animates, build only the lightweight mini shell (title
	// bar + composer placeholder). Rendering the full transcript/markdown at
	// every intermediate window size was what made switching to mini stall
	// on long conversations; the real reader mounts once at the final 420pt
	// width and fades in over the compositor-driven shell.
	a.miniTransition = true
	a.miniList = ui.ListState{FollowEnd: true}
	a.miniListSession = ""
	a.miniNotice = ""
	a.miniFocus = true
	a.usageOpenID = ""
	w.SetMinimumSize(340, 430)
	w.SetAlwaysOnTop(true)
	a.redraw()
	a.morphWindowBounds(from, target, 300*time.Millisecond, func() {
		w.SetMinimumSize(340, 430)
		w.SetAlwaysOnTop(a.miniPinned)
		a.miniTransition = false
		a.redraw()
	})
}

// restoreMainFromMini grows the reader back into the saved main window frame
// and restores the full three-pane layout, keeping the window on-screen.
func (a *App) restoreMainFromMini() {
	w := a.win
	if w == nil || w.IsDestroyed() || !a.miniMode {
		return
	}
	from := w.Bounds()
	target := a.mainWinBounds
	if target.Width < 780 || target.Height < 560 {
		target = mygo.Rectangle{X: from.X - 300, Y: from.Y - 80, Width: 1120, Height: 780}
		if d := mygo.Screen.DisplayMatching(target); d.WorkArea.Width > 0 {
			wa := d.WorkArea
			if target.Width > wa.Width {
				target.Width = wa.Width
			}
			if target.Height > wa.Height {
				target.Height = wa.Height
			}
			if target.X < wa.X {
				target.X = wa.X
			}
			if target.Y < wa.Y {
				target.Y = wa.Y
			}
			if target.X+target.Width > wa.X+wa.Width {
				target.X = wa.X + wa.Width - target.Width
			}
			if target.Y+target.Height > wa.Y+wa.Height {
				target.Y = wa.Y + wa.Height - target.Height
			}
		}
	}
	// Restore in one native resize instead of reflowing the full multi-pane
	// shell at dozens of intermediate sizes. The shell mounts once at its
	// final size and plays its fade/scale entrance in paint-only frames.
	a.miniMorphGen.Add(1)
	a.morphing.Store(false)
	// Clear every transient mini state before the full shell mounts: a
	// half-open drawer, TTS session or stale mini list after restoring used to
	// leave the next conversation switch in an inconsistent state.
	a.stopRead()
	a.cancelVersionFades()
	a.verHoldMsg = ""
	a.clearLightbox()
	a.panelOpen = false
	a.panelItems = nil
	a.usageOpenID = ""
	a.miniFocus = false
	a.miniNotice = ""
	a.miniList = ui.ListState{FollowEnd: true}
	a.miniListSession = ""
	a.miniTransition = false
	a.miniMode = false
	a.miniPinned = false
	a.pendingJumpMsg = ""
	w.SetAlwaysOnTop(false)
	w.SetMinimumSize(780, 560)
	w.SetBounds(target)
	a.redraw()
}

func miniTargetBounds(from mygo.Rectangle) mygo.Rectangle {
	const mw, mh = 420, 620
	t := mygo.Rectangle{
		X:      from.X + from.Width - mw - 28,
		Y:      from.Y + 44,
		Width:  mw,
		Height: mh,
	}
	if d := mygo.Screen.DisplayMatching(from); d.WorkArea.Width > 0 {
		wa := d.WorkArea
		if t.Width > wa.Width {
			t.Width = wa.Width
		}
		if t.Height > wa.Height {
			t.Height = wa.Height
		}
		if t.X < wa.X {
			t.X = wa.X
		}
		if t.Y < wa.Y {
			t.Y = wa.Y
		}
		if t.X+t.Width > wa.X+wa.Width {
			t.X = wa.X + wa.Width - t.Width
		}
		if t.Y+t.Height > wa.Y+wa.Height {
			t.Y = wa.Y + wa.Height - t.Height
		}
	}
	return t
}

// morphWindowBounds animates the window frame with an ease-out quartic curve
// on a 120 Hz cadence (8.33 ms). A generation counter lets a newer morph
// cancel an in-flight one cleanly, and stream-driven redraws are suppressed
// for the duration so the native resize frames never compete with token bursts.
func (a *App) morphWindowBounds(from, to mygo.Rectangle, duration time.Duration, done func()) {
	gen := a.miniMorphGen.Add(1)
	a.morphing.Store(true)
	if duration <= 0 {
		mygo.RunOnMain(func() {
			if a.miniMorphGen.Load() != gen {
				return
			}
			if w := a.win; w != nil && !w.IsDestroyed() {
				w.SetBounds(to)
			}
			a.morphing.Store(false)
			if done != nil {
				done()
			}
		})
		return
	}
	start := time.Now()
	go func() {
		last := from
		ticker := time.NewTicker(8333 * time.Microsecond)
		defer ticker.Stop()
		for range ticker.C {
			t := float64(time.Since(start)) / float64(duration)
			if t > 1 {
				t = 1
			}
			// easeOutQuart: snappy departure, soft landing.
			e := 1 - math.Pow(1-t, 4)
			r := mygo.Rectangle{
				X:      from.X + int(math.Round(float64(to.X-from.X)*e)),
				Y:      from.Y + int(math.Round(float64(to.Y-from.Y)*e)),
				Width:  from.Width + int(math.Round(float64(to.Width-from.Width)*e)),
				Height: from.Height + int(math.Round(float64(to.Height-from.Height)*e)),
			}
			finish := t >= 1
			if finish {
				r = to
			}
			if r == last && !finish {
				continue
			}
			last = r
			mygo.RunOnMain(func() {
				if a.miniMorphGen.Load() != gen {
					return
				}
				if w := a.win; w != nil && !w.IsDestroyed() {
					w.SetBounds(r)
				}
				if finish {
					a.morphing.Store(false)
					if done != nil {
						done()
					}
				}
			})
			if finish {
				return
			}
		}
	}()
}

// closeMiniWindow (Esc inside the reader) restores the full window.
func (a *App) closeMiniWindow() {
	a.restoreMainFromMini()
}

// focusMainFromMini is the expand button: it restores the main window with
// the same spring-free ease-out morph.
func (a *App) focusMainFromMini() {
	a.restoreMainFromMini()
}

func (a *App) submitMini() {
	text := strings.TrimSpace(a.input)
	visible := strings.TrimSpace(model.StripToneBlocks(text))
	if visible == "" && len(a.attachments) == 0 && len(a.composerChips) == 0 {
		return
	}
	if _, ok := a.readyAttachments(); !ok {
		if a.hasUploadingAttachment() {
			a.pendingMiniSend = true
			a.pendingSend = false
			return
		}
		a.miniNotice = T("附件仍在上传或上传失败，请稍候再发送")
		a.redraw()
		return
	}
	if !a.submit(a.input) {
		a.miniNotice = T("发送失败，请先在主窗口登录并确认连接正常")
		a.redraw()
		return
	}
	a.miniNotice = ""
	a.miniFocus = true
	a.miniList.FollowEnd = true
	a.miniList.ScrollToEndAnimated()
	a.redraw()
}

// miniTransitionView paints the compact reader's shell during the window
// frame morph. It deliberately contains no transcript or markdown so each
// 120 Hz resize frame stays a tiny layout; once the frame lands, miniView
// mounts at its final size and its enter transition fades the answer in.
func (a *App) miniTransitionView(c *ui.Context, p palette, snap service.Snapshot) {
	root := ui.Column(c).Key("mini-morph").Fill()
	if !p.paper {
		root.Background(p.bg)
	}
	root.Children(func() {
		if p.paper {
			a.paperBackdrop(c, p)
		}
		header := ui.Column(c).FillWidth().DragWindow().
			Padding(7, 10, 6, 12).Gap(7)
		if !p.paper {
			header.Background(p.bg)
		}
		header.Children(func() {
			ui.Row(c).FillWidth().Height(30).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Box(c).Width(64).Shrink(0)
				ui.Column(c).Grow(1).Children(func() {
					t := ui.Text(c, miniSessionTitle(snap)).FontSize(13).FontWeight(650).LetterSpacing(-0.15).
						TextColor(p.text).MaxLines(1)
					handUnderline(t, p, 1, 0x319, p.highlighter.Alpha(0.66))
				})
				pin := ui.Box(c).Size(28, 28).Center()
				pin.Children(func() {
					ic := iconPin
					if a.miniPinned {
						ic = iconPinFill
					}
					appIcon(c, ic, 14, pick(a.miniPinned, p.accent, p.muted))
				})
				expand := ui.Box(c).Size(28, 28).Center()
				expand.Children(func() { appIcon(c, iconExpand, 12, p.muted) })
			})
		})
		ui.Box(c).Grow(1).FillWidth()
		footer := ui.Column(c).FillWidth().Padding(9, 12, 10, 12)
		if !p.paper {
			footer.Background(p.bg)
		}
		footer.Children(func() {
			card := ui.Box(c).FillWidth().Height(42).Radius(18).Background(p.surface).Border(1, p.borderStrong)
			card.Children(func() {
				ui.Row(c).FillWidth().Height(42).AlignItems(ui.Center).Padding(0, 12, 0, 14).Gap(8).Children(func() {
					ui.Text(c, T("继续提问…")).FontSize(12.5).TextColor(p.faint).Grow(1)
					ui.Box(c).Size(26, 26).Radius(13).Background(p.surfaceHov).Center().Children(func() {
						appIcon(c, iconArrowUp, 13, p.faint)
					})
				})
			})
		})
	})
}

// miniView is the native content of the 420pt always-on-top reading window:
// a calm transcript focused on the current conversation, plus a compact
// composer so you can keep the thread going without leaving the small window.
func (a *App) miniView(c *ui.Context) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[ui] recovered mini render panic: %v\n%s", r, debug.Stack())
		}
	}()
	a.mdCtx = c
	a.svcs = c.Services()
	snap := a.svc.Snapshot()
	a.syncDraftSession(snap.CurrentID)
	sysDark := c.Theme() != nil && c.Theme().Dark
	p, di := a.activePalette(sysDark, snap.Settings)
	c.SetTheme(a.themes[di])
	a.syncMarkdownThemes(p, snap.Settings)

	if a.miniListSession != snap.CurrentID {
		a.miniListSession = snap.CurrentID
		a.miniList = ui.ListState{FollowEnd: true}
		a.miniNotice = ""
	}
	a.miniList.FollowEnd = true
	a.miniList.FollowAnimation = &ui.Smooth

	// Filter to visible turns for a clean reading view, keeping each row's
	// original index so send animations can match the message that was just
	// sent (markSendAnimation records the snap.Messages index).
	type miniRow struct {
		idx int
		m   model.Message
	}
	var rows []miniRow
	for i, m := range snap.Messages {
		switch m.Role {
		case model.RoleUser:
			if strings.TrimSpace(model.StripToneBlocks(m.Text())) != "" || len(messageFiles(m)) > 0 {
				rows = append(rows, miniRow{idx: i, m: m})
			}
		case model.RoleAssistant:
			hasAnswer := strings.TrimSpace(model.VisibleAssistantText(m.Text(), m.Status == model.StatusStream)) != ""
			if hasAnswer || hasTrace(m) {
				rows = append(rows, miniRow{idx: i, m: m})
			}
		}
	}

	root := ui.Column(c).Key("mini-root").Fill()
	if !p.paper {
		root.Background(p.bg)
	}
	if !a.bootPaint {
		root.Transition(ui.ElementTransition{
			Animation:    &motionMini,
			Enter:        &ui.Motion{Opacity: 0.06, Blur: blurSigma},
			ExitDuration: -1,
		})
	}
	var bodyTop float32
	root.Children(func() {
		if p.paper {
			a.paperBackdrop(c, p)
		}
		// Header: custom drag strip with room for the traffic lights, title,
		// and three quiet actions on the right.
		// The header shares the content surface (no tonal band) and its 30pt
		// row is centered at y=22 — the same vertical center as the system
		// traffic lights and the main window chrome.
		header := ui.Column(c).Key("mini-head").FillWidth().DragWindow().
			Padding(7, 10, 6, 12).Gap(7)
		if !p.paper {
			header.Background(p.bg)
		}
		header.Children(func() {
			ui.Row(c).FillWidth().Height(30).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Box(c).Width(64).Shrink(0)
				ui.Column(c).Grow(1).Gap(1).Clip().Children(func() {
					t := ui.Text(c, miniSessionTitle(snap)).FontSize(13).FontWeight(650).LetterSpacing(-0.15).
						TextColor(p.text).MaxLines(1)
					handUnderline(t, p, 1, 0x319, p.highlighter.Alpha(0.66))
				})
				// Pin toggle: neutral tile with an accent glyph when pinned.
				pin := ui.Box(c).Key("mini-pin").Size(28, 28).Radius(9).Center().
					Cursor(ui.CursorPointer).Tooltip(pickText(a.miniPinned, T("取消置顶"), T("窗口置顶"))).
					Label(pickText(a.miniPinned, T("取消置顶"), T("窗口置顶"))).OnClick(func() {
					a.miniPinned = !a.miniPinned
					if w := a.win; w != nil && !w.IsDestroyed() {
						w.SetAlwaysOnTop(a.miniPinned)
					}
					a.redraw()
				})
				pin.Background(pin.AnimateColor("mini-pin-bg", ui.Transparent, motionHover))
				pin.Children(func() {
					ic := iconPin
					if a.miniPinned {
						ic = iconPinFill
					}
					appIcon(c, ic, 14, pick(a.miniPinned, p.accent, p.muted))
				})
				expand := ui.Box(c).Key("mini-expand").Size(28, 28).Radius(9).Center().
					Cursor(ui.CursorPointer).Tooltip(T("恢复主窗口（Esc）")).Label(T("恢复主窗口（Esc）")).
					OnClick(func() { a.focusMainFromMini() })
				if expand.Hovered() {
					expand.Background(p.surfaceHov)
				}
				expand.Children(func() {
					appIcon(c, iconExpand, 12, p.muted)
				})
			})
			// Only a live generation indicator belongs under the title; the
			// session name is already shown above and must not repeat.
			if snap.Streaming {
				genRow := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Padding(0, 2)
				a.revealLine(c, genRow, fmt.Sprintf("mini-gen:%s:%d", snap.CurrentID, snap.StreamStartedAt.UnixNano()), true)
				genRow.Children(func() {
					staticDot(c, 5, p.accent)
					ui.Text(c, T("正在生成…")).FontSize(10.5).FontWeight(520).TextColor(p.accent)
				})
			}
		})
		body := ui.Column(c).Key("mini-body").FillWidth().Grow(1).Clip()
		bodyTop = body.Bounds().Y
		body.Children(func() {
			if len(rows) == 0 {
				a.miniEmptyState(c, p, snap)
			} else {
				ui.List(c, &a.miniList, len(rows), func(i int) {
					r := rows[i]
					m := r.m
					rowIdx := r.idx
					ui.Column(c).Key("mini-row:"+m.ID).WidthPercent(100).
						Padding(0, 16).Children(func() {
						if m.Role == model.RoleUser {
							style := a.sendAnimKind
							if style == "" {
								style = normalizeSendAnim(snap.Settings.SendAnim)
							}
							style = normalizeSendAnim(style)
							if style == randomSendAnimID {
								style = defaultSendAnimID
							}
							freshSend := a.sendAnimRow == rowIdx && !a.sendAnimAt.IsZero() &&
								time.Since(a.sendAnimAt) < sendAnimFreshWindow &&
								(a.sendAnimSession == snap.CurrentID || a.sendAnimDraft)
							plainSend := style == noneSendAnimID
							reduce := rendererReduceMotion(c)
							animateSend := freshSend && !plainSend && !reduce
							enteredFresh := freshSend && !reduce
							text := model.StripToneBlocks(m.Text())
							ui.Row(c).Key(fmt.Sprintf("mini-urow:%d", rowIdx)).FillWidth().
								Justify(ui.End).Children(func() {
								bubble := ui.Column(c).Key(fmt.Sprintf("mini-ububble:%d", rowIdx)).
									MaxWidthPercent(84).Padding(8, 11, 8, 11).
									Radius(14).TransformOrigin(1, 1)
								firstSend := false
								if enteredFresh {
									marker := fmt.Sprintf("sa-entered:%d:%d", rowIdx, a.sendAnimAt.UnixNano())
									entered := ui.Local(bubble, marker, func() bool { return false })
									firstSend = !*entered
									*entered = true
								}
								if animateSend {
									t0 := a.sendAnimAt
									dur := sendAnimDuration(style)
									bubbleRad := float32(14)
									if p.paper {
										bubbleRad = 10
									}
									seed := uint32(0xB50 + rowIdx*13)
									bubble.Draw(func(pt *ui.Painter, r ui.Rect) {
										if sendAnimFromComposer(style) && r.W > 2 && r.H > 2 {
											// Remember the bubble's full laid-out box (it
											// may extend above the scrolled viewport)
											// so the overlay can land exactly on it.
											a.sendBubbleRect = r
										}
										sendAnimBackground(pt, r, p, style, t0, dur, bubbleRad)
									}).DrawOver(func(pt *ui.Painter, r ui.Rect) {
										if p.paper {
											handPaintBubble(pt, p, r, 10, seed, handLineNormal, sendAnimHandAlpha(style, t0, dur))
										}
										sendAnimForeground(pt, r, p, style, t0, dur, text)
									})
								} else if p.paper {
									bubble.Background(p.userBubble).Radius(10)
									seed := uint32(0xB50 + rowIdx*13)
									handOutlineHatch(bubble, p, 10, seed, handLineNormal)
								} else {
									bubble.Background(p.userBubble)
								}
								var content ui.Element
								bubble.Children(func() {
									content = ui.Column(c).Key(fmt.Sprintf("mini-ucontent:%d", rowIdx)).FillWidth()
									content.Children(func() {
										if len(messageFiles(m)) > 0 {
											a.renderFiles(c, p, m)
										}
										if text != "" {
											ui.Text(c, text).FontSize(12.5).LineHeight(1.55).TextColor(p.text)
										}
									})
								})
								if enteredFresh {
									if animateSend {
										applySendAnimPose(bubble, content, ui.Element{}, style, firstSend, c)
									} else {
										applySendAnimPose(bubble, ui.Element{}, ui.Element{}, noneSendAnimID, firstSend, c)
									}
								}
							})
						} else {
							ui.Column(c).FillWidth().Gap(7).Children(func() {
								live := m.Status == model.StatusStream && snap.Streaming
								vers := answerVersions(m)
								curIdx := answerVersionCurrentIdx(vers, m.ID)
								vsel := curIdx
								if len(vers) > 1 {
									if !live {
										vsel = a.answerVersionSel(m.ID, len(vers), curIdx)
									} else {
										if a.answerVer == nil {
											a.answerVer = map[string]int{}
										}
										if a.answerVerTotal == nil {
											a.answerVerTotal = map[string]int{}
										}
										a.answerVer[m.ID] = curIdx
										a.answerVerTotal[m.ID] = len(vers)
										if a.verFades != nil {
											delete(a.verFades, m.ID)
										}
									}
								}
								view := vers[vsel]
								latest := vsel == curIdx
								raw := model.VisibleAssistantText(view.Text(), live && latest)
								hasAns := strings.TrimSpace(raw) != ""
								hasTr := hasTrace(*view)
								// The mini reader reuses the main transcript's full
								// reasoning trace: collapsible header, left rail,
								// search/open-page steps, memory status and copy
								// action, without any heavy card background.
								if hasTr {
									a.renderTrace(c, p, snap, *view, live && latest, hasAns, rowIdx, "mini")
								}
								if hasAns {
									ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
										ui.Box(c).Size(5, 5).Radius(2.5).Background(p.accent)
										ui.Text(c, T("DeepSeek")).FontSize(10.5).FontWeight(620).TextColor(p.muted)
										if live && latest {
											ui.Text(c, T("生成中")).FontSize(10).TextColor(p.accent)
										}
									})
									a.mdRefMsg = *view
									a.mdCtx = c
									ls := float32(snap.Settings.LetterSpacing)
									if a.isSpeaking(view.ID) || (a.readDemoMsg == view.ID && !a.readDemoAt.IsZero()) {
										a.md.RevealState = nil
										a.renderReadingAnswerSized(c, p, *view, ls, 300)
									} else if live && latest {
										// Same streaming frontier as the main window, on the
										// mini window's own session so neither window advances
										// or replays the other's queue.
										src := trimPartialRef(streamingSafeSource(raw))
										full := a.refSource(view.ID, src)
										cfg := outputReveal(snap.Settings)
										a.md.Reveal = cfg
										if outputAnimEnabled(snap.Settings) {
											a.md.RevealState = a.revealSessionFor(miniRevealKey(snap, rowIdx), full)
										} else {
											a.revealDrop(miniRevealKey(snap, rowIdx))
											a.md.RevealState = nil
										}
										md := markdown.Stream(c, full, &a.md)
										a.md.RevealState = nil
										if ls != 0 {
											md.LetterSpacing(ls)
										}
									} else {
										full := a.refSource(view.ID, raw)
										if latest {
											a.md.Reveal = outputReveal(snap.Settings)
											a.md.RevealState = a.revealResume(miniRevealKey(snap, rowIdx), full, view.Status, snap.Settings)
										} else {
											a.md.RevealState = nil
										}
										md := markdown.View(c, full, &a.md)
										if a.md.RevealState != nil && markdown.Revealed(md) {
											a.revealDrop(miniRevealKey(snap, rowIdx))
										}
										a.md.RevealState = nil
										if ls != 0 {
											md.LetterSpacing(ls)
										}
									}
								}
								if live && latest {
									a.organizingLine(c, p, snap, m, hasAns, hasTr, true)
								}
								if latest {
									a.renderAnswerIssue(c, p, snap, m, live)
								}
								if snap.Settings.ShowStats && (live || hasAns || hasTr) {
									a.renderStats(c, p, snap, *view, live && latest)
								}
								if !live && (hasAns || hasTr || view.Status == model.StatusError) {
									a.renderActionsFor(c, p, snap, m, *view, vsel, len(vers))
								}
							})
						}
					})
				}).FillWidth().Grow(1).Gap(16).Padding(16, 0, 18, 0).
					ScrollbarStyle(ui.ScrollbarStyle{
						TrackWidth: 8, ThumbWidth: 3, Radius: 1.5, MinLength: 28,
						Thumb: p.borderStrong, Hover: p.muted, Active: p.muted,
					}).ScrollbarInsets(6, 0, 6, 0)
			}
			// Soft blur fades at both clipped edges: content dissolves into
			// the window surface instead of cutting off at a hard line.
			if len(rows) > 0 {
				top := ui.Box(c).Key("mini-fade-top").Absolute().Left(0).Right(0).Top(0).
					Height(26).IgnoreInput(true)
				if !p.paper {
					top.Material(glass.Blur{Radius: 10})
				}
				top.LinearGradient(ui.LinearGradient{
					Angle: 180,
					Stops: []ui.GradientStop{
						{Color: p.bg, At: 0},
						{Color: p.bg, At: 0.32},
						{Color: ui.Transparent, At: 1},
					},
				})
				bottom := ui.Box(c).Key("mini-fade-bottom").Absolute().Left(0).Right(0).Bottom(0).
					Height(28).IgnoreInput(true)
				if !p.paper {
					bottom.Material(glass.Blur{Radius: 10})
				}
				bottom.LinearGradient(ui.LinearGradient{
					Angle: 180,
					Stops: []ui.GradientStop{
						{Color: ui.Transparent, At: 0},
						{Color: p.bg, At: 0.68},
						{Color: p.bg, At: 1},
					},
				})
			}
		})
		// Composer footer shares the same surface as the transcript.
		footer := ui.Column(c).Key("mini-foot").FillWidth().Padding(9, 12, 10, 12).Gap(6)
		if !p.paper {
			footer.Background(p.bg)
		}
		footer.Children(func() {
			if len(a.attachments) > 0 {
				a.miniAttachmentsRow(c, p)
			}
			if a.miniNotice != "" {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Padding(0, 2).Children(func() {
					appIcon(c, iconAlert, 11, p.danger).Shrink(0)
					ui.Text(c, a.miniNotice).FontSize(10.5).LineHeight(1.35).TextColor(p.danger).Grow(1)
				})
			}
			// The mini composer mirrors the main composer's physical input
			// feel: a focus spring and a gentle keystroke kick that brighten
			// the tint, border and halo while glyphs stay pixel-crisp.
			card := ui.Column(c).Key("mini-composer-card").FillWidth().Radius(17).
				Background(p.surface)
			if p.paper {
				handOutline(card, p, 16, 0xC0D, handLineNormal)
			} else {
				card.Border(1, p.borderStrong)
			}
			var inputEl ui.Element
			var send ui.Element
			var canSend bool
			var sendBgAnim ui.Color
			card.Children(func() {
				if p.paper {
					handTape(c, p, 34, -4).Absolute().Left(16).Top(-5)
				}
				inner := ui.Column(c).Key("mini-composer-inner").FillWidth().Radius(17).
					Padding(3, 6, 3, 10)
				inner.Children(func() {
					row := ui.Row(c).FillWidth().MinHeight(28).AlignItems(ui.Center).Gap(6)
					row.Children(func() {
						inp := ui.TextInputBase(c.Key("mini-input:"+snap.CurrentID), &a.input).Grow(1).
							Height(28).FontSize(12.5).TextColor(p.text).
							Placeholder(T("继续提问…")).PlaceholderColor(p.faint).
							CaretWidth(1.4).CaretColor(p.accent)
						inputEl = inp
						paste := a.handlePaste(c)
						inp.OnPaste(func(t string) bool {
							ok := paste(t)
							if ok {
								a.miniFocus = true
								a.redraw()
							}
							return ok
						})
						if a.miniFocus {
							inp.AutoFocus()
							a.miniFocus = false
						}
						inp.OnTextKey(func(k ui.TextKey) bool {
							if k.Key == ui.KeyEnter && k.Mods == 0 {
								a.submitMini()
								return true
							}
							if k.Key == ui.KeyEscape {
								a.closeMiniWindow()
								return true
							}
							a.inputKickAt = time.Now()
							return false
						})
						canSend = strings.TrimSpace(a.input) != "" || len(a.attachments) > 0
						send = ui.Box(c).Key("mini-send").Size(26, 26).Radius(13).Center().Shrink(0).
							Cursor(ui.CursorPointer).Label(T("发送")).Tooltip(T("发送")).OnClick(func() { a.submitMini() })
						sendBg := p.surfaceHov
						fg := p.faint
						if canSend {
							sendBg = p.accent
							fg = p.accentInk
						}
						if canSend && send.Hovered() {
							sendBg = p.accentHover
						}
						sendBgAnim = sendBg
						a.sendBtnRect = send.Bounds()
						send.Children(func() {
							appIcon(c, iconArrowUp, 13, fg)
						})
						if p.paper {
							handOutline(send, p, 13, 0x5D1, handLineNormal)
						}
					})
				})
				tint := p.surface
				focusT := float32(0)
				if inputEl != (ui.Element{}) && inputEl.Focused() {
					focusT = 1
				}
				fb := card.AnimateTo("mini-focus", focusT, motionInputFocus)
				kickT := float32(0)
				if !a.inputKickAt.IsZero() {
					if age := time.Since(a.inputKickAt); age >= 0 && age < 105*time.Millisecond {
						kickT = 1
						c.After(110 * time.Millisecond)
					} else {
						a.inputKickAt = time.Time{}
					}
				}
				kb := card.AnimateTo("mini-kick", kickT, motionInputKick)
				if rendererReduceMotion(c) {
					fb, kb = focusT, 0
				}
				if send != (ui.Element{}) {
					// Same tactile send-button pop as the main composer: each
					// keystroke gives the circular arrow a tiny spring landing
					// while the text layer stays crisp.
					sc := send.AnimateTo("mini-send-sc", pressScale(send.Pressed()), motionPress)
					if canSend && !rendererReduceMotion(c) {
						sc *= 1 + 0.055*clamp01(kb)
					}
					send.Background(send.AnimateColor("mini-send-bg", sendBgAnim, motionHover)).Scale(sc, sc)
				}
				tintCol := tint
				if fb > 0.001 || kb > 0.001 {
					tintCol = tint.Mix(p.accent, clamp01(fb*0.045+kb*0.025))
				}
				inner.Background(inner.AnimateColor("mini-tint", tintCol, motionInputFocus))
				borderTarget := p.hairline
				if card.Hovered() || (inputEl != (ui.Element{}) && inputEl.Focused()) {
					borderTarget = p.accent.Alpha(clamp01(0.28 + 0.16*fb + 0.10*kb))
				}
				card.BorderColor(card.AnimateColor("mini-border", borderTarget, motionInputFocus))
				ringT := clamp01(fb*0.75 + kb*0.45)
				if ringT > 0.005 {
					ring := ui.Box(c).Key("mini-ring").Absolute().Left(0).Top(0).Right(0).Bottom(0).
						Radius(16).IgnoreInput(true)
					if p.paper {
						ring.Draw(func(pt *ui.Painter, r ui.Rect) {
							handStrokeFrame(pt, r, 16, 0.7, 0xC0E, 1.2, 1.4, p.accent.Alpha(0.55), false)
						})
					} else {
						ring.Border(1.5, p.accent.Alpha(0.24*ringT))
					}
					ring.Opacity(ringT)
				}
			})
		})
		// Keep the flight layer out of the header: a tall scrolled bubble's
		// landing rect can reach above the viewport, and painting it unclipped
		// would briefly cover the title bar.
		if bodyTop <= 0 {
			bodyTop = 43
		}
		a.sendAnimOverlay(c, p, snap, bodyTop)
	})
	// The compact window keeps the same overlays as the full shell so every
	// action below an answer works here too: usage breakdown, image viewer,
	// web-source drawer and toast feedback.
	a.usageOverlay(c, p, snap)
	a.lightboxOverlay(c, p)
	a.searchPanel(c, p)
	a.toastLayer(c, p)
}

// miniAttachmentsRow shows pending pasted images/files as tiny 38pt thumbnails
// just above the mini composer.
func (a *App) miniAttachmentsRow(c *ui.Context, p palette) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
		for _, att := range a.attachments {
			att := att
			key := "matt:" + att.Key
			chip := ui.Box(c).Key(key).Size(42, 46).Radius(10).Clip().
				Background(p.surface).Border(1, pickColor(att.Err != "", p.danger, p.hairline))
			if p.paper {
				handOutline(chip, p, 9, handSeed(key), handLineNormal)
			}
			if !(att.IsImage && att.Preview != nil) {
				chip = chip.Tooltip(docTypeLabel(fileDocStyle(att.Name, att.Mime).kind, att.Name) + " · " + att.Name)
			}
			chip.Children(func() {
				if att.IsImage && att.Preview != nil {
					ui.Image(c, att.Preview).Size(42, 46).Fit(ui.Cover)
				} else {
					ui.Column(c).Fill().Center().Children(func() {
						docIcon(c, att.Name, att.Mime, 23, 27)
					})
				}
				// Image previews show instantly with no spinner or dim veil;
				// only non-image files show three calm static dots while
				// they upload (no per-frame redraw).
				if att.Uploading && !(att.IsImage && att.Preview != nil) {
					ov := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().
						Background(ui.RGBA(0, 0, 0, 0.28))
					ov.Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(2).Children(func() {
							for i := 0; i < 3; i++ {
								ui.Box(c).Size(2.5, 2.5).Radius(1.25).Background(ui.RGBA(255, 255, 255, 0.86))
							}
						})
					})
				}
				if att.Err != "" {
					ov := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().
						Background(ui.RGBA(0, 0, 0, 0.46))
					ov.Children(func() { appIcon(c, iconAlert, 13, ui.Hex("#ff7b72")) })
				}
				rm := ui.Box(c).Size(16, 16).Radius(8).Center().Absolute().Right(1).Top(1).
					Cursor(ui.CursorPointer).Label(T("移除附件 ") + att.Name).
					Background(ui.RGBA(0, 0, 0, 0.62)).OnClick(func() { a.removeAttachment(att.Key) })
				rm.Children(func() { appIcon(c, iconX, 8, ui.Hex("#ffffff")) })
			})
		}
	})
}

func (a *App) miniEmptyState(c *ui.Context, p palette, snap service.Snapshot) {
	ui.Column(c).Fill().Center().Gap(10).Padding(28, 24).Children(func() {
		if p.paper {
			handDoodlePlane(c, p)
		}
		tile := ui.Box(c).Size(48, 48).Radius(15).Background(p.accent.Alpha(0.12)).Center()
		if p.paper {
			tile.Radius(14).Background(p.noteButter)
			handOutline(tile, p, 14, 0xE11, handLineNormal)
		}
		tile.Children(func() { appIcon(c, iconMini, 22, p.accent) })
		title := ui.Text(c, T("迷你阅读")).FontSize(15).FontWeight(650).TextColor(p.text)
		handUnderline(title, p, 1, 0xE12, p.highlighter.Alpha(0.68))
		ui.Text(c, T("这里会实时显示当前对话的回答，边看资料边提问，窗口始终置顶。")).
			FontSize(11.5).LineHeight(1.55).TextColor(p.muted).TextAlign(ui.Center)
		if snap.Auth.Status != model.AuthAuthenticated {
			ui.Text(c, T("登录后即可在这里继续对话")).FontSize(11).TextColor(p.faint)
		}
	})
}
