package appui

import (
	"context"
	"fmt"
	"log"
	"math"
	"runtime/debug"
	"strings"
	"time"

	"deepmac/internal/i18n"
	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// sidebarWidth is the open sidebar's width in DIPs. Keep the original 258:
// session rows gain width from their own symmetric inset, not from a wider
// sidebar that steals space from the conversation.
const sidebarWidth = float32(258)

var suggestions = []string{
	"用一句话解释递归",
	"证明勾股定理，带公式",
	"用表格对比 TCP 和 UDP",
}

// view is the single native frame builder for the main window.
func (a *App) view(c *ui.Context) {
	// A rendering bug in one frame must never take the whole app down: log it
	// and schedule one throttled repaint so the window recovers by itself.
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[ui] recovered render panic: %v\n%s", r, debug.Stack())
			a.scheduleRecoveredRedraw()
		}
	}()
	if rec := a.perfRec; rec != nil {
		start := time.Now()
		rec.begin(start)
		// Capture rec and read time.Now() inside the closure: the harness
		// clears a.perfRec when it finishes, and evaluating time.Now() as a
		// defer argument made the recorded build time almost always zero.
		defer func() { rec.end(time.Now(), start) }()
	}
	if a.rend != nil {
		a.rend.frame++
		a.pruneInlineHTMLViews()
	}
	if a.bootFrame {
		a.bootFrame = false
		a.bootPaint = true
		defer func() { a.bootPaint = false }()
	}
	sysDark := c.Theme() != nil && c.Theme().Dark
	a.mdCtx = c
	a.svcs = c.Services()
	a.bootDataTab()
	snap := a.svc.Snapshot()
	p, di := a.activePalette(sysDark, snap.Settings)
	c.SetTheme(a.themes[di])
	a.syncMarkdownThemes(p, snap.Settings)
	a.syncAvatar(snap.User)
	if snap.Auth.Status == model.AuthAuthenticated && !a.shouldShowLogin(snap) && !(a.rend != nil && a.rend.demoOpen) {
		a.maybeAutoOpenVerify(snap, p)
	}

	// A stable stage parent lets the login pane and the native shell animate
	// out and in as siblings (fade + rise / slight scale) instead of snapping.
	if a.miniMode {
		if a.miniTransition {
			a.miniTransitionView(c, p, snap)
			return
		}
		a.miniView(c)
		return
	}
	stage := ui.Column(c).Key("stage").Fill()
	if !p.paper {
		stage.Background(p.bg)
	}
	stage.Children(func() {
		if p.paper {
			a.paperBackdrop(c, p)
		}
		if a.shouldShowLogin(snap) {
			a.loginPane(c, p, snap)
			return
		}
		if a.verifyOpenState() {
			a.verifyPane(c, p, snap)
			return
		}
		a.appShell(c, p, snap)
	})
	a.findOverlay(c, p, snap)
	a.exportSheetOverlay(c, p, snap)
	a.shortcutOverviewOverlay(c, p)
	a.lightboxOverlay(c, p)
	a.captchaOverlay(c, p)
}

// Responsive breakpoints with hysteresis so resizing near the threshold never
// flaps the sidebar. They are applied from the real window content width.
const (
	sidebarCollapseWidth float32 = 950
	sidebarExpandWidth   float32 = 1030
)

// nextResponsiveSidebar computes the next narrow/open/autoHidden state for a
// window width. Kept pure so the breakpoint behaviour is unit-tested without
// a real window.
func nextResponsiveSidebar(winW float32, narrow, open, autoHidden bool) (bool, bool, bool) {
	if winW <= 0 {
		return narrow, open, autoHidden
	}
	if !narrow && winW < sidebarCollapseWidth {
		narrow = true
		if open {
			open = false
			autoHidden = true
		}
	} else if narrow && winW > sidebarExpandWidth {
		narrow = false
		if autoHidden {
			open = true
			autoHidden = false
		}
	}
	return narrow, open, autoHidden
}

// nextContentPaneWidth returns the conversation-pane width for the current
// sidebar animation frame. Both opening and closing follow the real pane width
// (winW minus the sliding sidebar): the reading column briefly stays at its
// old width, then narrows or widens with the pane frame by frame once the pane
// is narrower than the reading column, so text never snaps all at once and the
// first frame of the slide never has to reflow the whole transcript.
func nextContentPaneWidth(winW, sidebarAnimW float32, open bool) float32 {
	winW = maxF(winW, 1)
	anim := clampFloat(sidebarAnimW, 0, sidebarWidth)
	return maxF(winW-anim, 1)
}

func maxF(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func minF(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

// contentColumnMax is the widest the reading column (and composer) can get
// in the current conversation. It decides whether the sidebar can push the
// conversation aside without squeezing it; when it cannot, the sidebar
// becomes an overlay drawer instead.
func (a *App) contentColumnMax(snap service.Snapshot) float32 {
	colMax := float32(780)
	if snap.Settings.ContentWidth >= 640 && snap.Settings.ContentWidth <= 1040 {
		colMax = float32(snap.Settings.ContentWidth)
	}
	return colMax
}

// updateResponsiveLayout adapts the shell to the current window width. A
// sidebar the user opened/closed manually is never overridden by resizing;
// only an automatic collapse is undone once the window widens again.
func (a *App) updateResponsiveLayout() {
	winW := float32(0)
	if a.win != nil {
		if wi, _ := a.win.ContentSize(); wi > 0 {
			winW = float32(wi)
		}
	}
	if winW <= 0 {
		return
	}
	a.narrowLayout, a.sidebarOpen, a.sidebarAutoHidden = nextResponsiveSidebar(
		winW, a.narrowLayout, a.sidebarOpen, a.sidebarAutoHidden)
}

// appShell is the native chat page: sidebar + conversation + floating
// controls. It enters with a fade and subtle scale after login.
func (a *App) appShell(c *ui.Context, p palette, snap service.Snapshot) {
	a.updateResponsiveLayout()
	root := ui.Column(c).Key("app-ui").Fill()
	if !p.paper {
		root.Background(p.bg)
	}
	if !a.bootPaint {
		root.Transition(ui.ElementTransition{
			Animation: &motionPage, Enter: &ui.Motion{Opacity: 0, Scale: 0.985},
			Exit: &ui.Motion{Opacity: 0}, ExitDuration: motionPageOut.Duration,
			Position: true, Size: true,
		})
	}
	if a.rend != nil && a.rend.demoOpen {
		// The offline renderer demo replaces the chat shell so background
		// conversations never compete for WebViews or rendering budget. HTML
		// preview still splits the page side by side.
		if a.rend.previewOpen {
			a.updatePreviewAnimWidth(c)
			winW, winH := float32(1000), float32(700)
			if wi, hi := a.win.ContentSize(); wi > 0 && hi > 0 {
				winW, winH = float32(wi), float32(hi)
			}
			lw := winW - clampFloat(a.rend.previewAnimW, 0, winW)
			if lw < 1 {
				lw = 1
			}
			ui.Row(c).Width(winW).Height(winH).Children(func() {
				ui.Column(c).Width(lw).FillHeight().Children(func() { a.rendererDemoOverlay(c, p) })
				a.htmlPreviewPane(c, p)
			})
			a.htmlPreviewOverlay(c, p)
		} else {
			winW, winH := float32(1000), float32(700)
			if wi, hi := a.win.ContentSize(); wi > 0 && hi > 0 {
				winW, winH = float32(wi), float32(hi)
			}
			ui.Column(c).Width(winW).Height(winH).Children(func() { a.rendererDemoOverlay(c, p) })
		}
		a.toastLayer(c, p)
		return
	}
	root.Children(func() {
		if a.rend != nil && a.rend.previewOpen {
			// Size all three columns explicitly while the split preview is open:
			// the message pane otherwise keeps its full intrinsic width and pushes
			// the preview pane past the window edge.
			a.updatePreviewAnimWidth(c)
			winW, winH := float32(1000), float32(700)
			if wi, hi := a.win.ContentSize(); wi > 0 && hi > 0 {
				winW, winH = float32(wi), float32(hi)
			}
			pw := clampFloat(a.rend.previewAnimW, 0, winW)
			ui.Row(c).Width(winW).Height(winH).Children(func() {
				a.sidebar(c, p, snap)
				mw := winW - clampFloat(a.sidebarAnimW, 0, sidebarWidth) - pw
				if mw < 1 {
					mw = 1
				}
				a.mainSized(c, p, snap, mw)
				a.htmlPreviewPane(c, p)
			})
		} else {
			ui.Row(c).Grow(1).FillWidth().Children(func() {
				a.sidebar(c, p, snap)
				a.main(c, p, snap)
			})
		}
	})
	// The split divider and close control belong to the panes, so they sit
	// below every floating panel and modal (settings, search, confirmation).
	a.htmlPreviewOverlay(c, p)
	// Floating controls anchored to the window, above the panes.
	a.sidebarRevealButton(c, p)
	a.messageNav(c, p, snap)
	a.searchPanel(c, p)
	a.sessionMenuOverlay(c, p, snap)
	a.composerTriggerOverlay(c, p, snap)
	a.usageOverlay(c, p, snap)
	a.settingsOverlay(c, p, snap)
	a.shareDeleteConfirmOverlay(c, p)
	a.deviceRevokeConfirmOverlay(c, p)
	a.deleteConfirmOverlay(c, p)
	a.searchOverlay(c, p, snap)
	a.sendAnimOverlay(c, p, snap, 0)
	a.toastLayer(c, p)
	a.rendererOverlays(c, p)
	a.rendererMermaidViewOverlay(c, p)
}

func statusInfo(snap service.Snapshot) (label string, dot func(p palette) ui.Color) {
	switch snap.Auth.Status {
	case model.AuthAuthenticated:
		if snap.Syncing {
			return T("同步中…"), func(p palette) ui.Color { return p.muted }
		}
		return T("已连接"), func(p palette) ui.Color { return p.ok }
	case model.AuthUnauthenticated:
		return T("未登录"), func(p palette) ui.Color { return p.warn }
	case model.AuthOffline:
		return T("离线 · 本地缓存"), func(p palette) ui.Color { return p.faint }
	default:
		return T("检查中…"), func(p palette) ui.Color { return p.faint }
	}
}

// sidebar builds the collapsible, translucent sidebar. Its width is a spring
// so content reflows continuously while it opens or closes.
func (a *App) sidebar(c *ui.Context, p palette, snap service.Snapshot) {
	target := float32(0)
	if a.sidebarOpen {
		target = sidebarWidth
	}
	col := ui.Column(c).Key("sidebar").FillHeight().Clip()
	w := clampFloat(col.AnimateTo("width", target, motionSidebar), 0, sidebarWidth)
	a.sidebarAnimW = w
	col.Width(w)
	if w < 0.5 {
		a.sidebarAnimW = 0
		a.sideHidden = true
		a.sideScrolling = false
		return
	}
	// Live glass blur re-rasterizes a full-height layer every time its width
	// changes. While the sidebar is sliding, use the matching solid tint so
	// the 120 Hz width animation stays cheap, then restore frosted glass the
	// instant it lands.
	moving := math.Abs(float64(w-target)) > 0.01
	a.sidebarMoving = moving
	innerBG := p.sidebar
	if p.paper {
		// Matte paper sidebar: the translucent warm tint lets the grain of the
		// backdrop show through with a single alpha blend — no live blur at all.
		col.Background(p.sidebar)
		innerBG = ui.Transparent
	} else if moving {
		col.Background(p.sidebarSolid)
		innerBG = ui.Transparent
	} else {
		// Frosted material with a translucent tint on top: only the sidebar,
		// floating layers and the composer use glass.
		col.Material(glass.Blur{Radius: 26})
	}
	col.Children(func() {
		inner := ui.Column(c).Width(sidebarWidth).FillHeight().Background(innerBG).
			BorderWidth(0, 1, 0, 0).BorderColor(p.border)
		if p.paper {
			// Sketchbook margin: a slightly wobbly graphite rule instead of a
			// perfectly straight hairline.
			inner.BorderWidth(0)
			inner.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				if r.W < 4 || r.H < 10 {
					return
				}
				handStrokeV(pt, r.X+r.W-1, r.Y+3, r.Y+r.H-3, 1.15, p.ink.Alpha(0.28), 0.85, 0xB0A2)
			})
		}
		if moving {
			// The sidebar content keeps its fixed 258 pt layout for the whole
			// slide; caching it as one layer lets each frame just clip that
			// bitmap at the animated width instead of re-painting every row.
			inner.Cache()
		}
		inner.Children(func() {
			selTarget := float32(0)
			if a.selectMode {
				selTarget = 1
			}
			selT := inner.AnimateTo("select-mode", selTarget, motionSelect)
			if rendererReduceMotion(c) {
				selT = selTarget
			}
			// Native traffic lights sit over the left part of this strip.
			ui.Row(c).Height(44).FillWidth().DragWindow().AlignItems(ui.Center).
				Padding(0, 12, 0, 12).Gap(2).Children(func() {
				ui.Spacer(c)
				searchBtn := iconButton(c, p, iconSearch, 26, a.shortcutTip(T("搜索对话"), "search_all"), func() { a.openSearch() })
				searchBtn.Opacity(clamp01(1 - selT*1.6)).IgnoreInput(selT > 0.2)
				sideBtn := iconButton(c, p, iconSidebar, 26, a.shortcutTip(T("收起侧边栏"), "toggle_sidebar"), func() { a.toggleSidebar() })
				sideBtn.Opacity(clamp01(1 - selT*1.6)).IgnoreInput(selT > 0.2)
			})

			// The list column itself has no horizontal inset: the scroll view
			// spans the full sidebar width so its overlay thumb sits on the
			// sidebar's right edge, as in the reference. Row content keeps its
			// own inset instead.
			ui.Column(c).Grow(1).Padding(0, 0, 6, 0).Gap(8).Children(func() {
				ui.Column(c).Padding(2, 10, 0, 10).Children(func() {
					// Brand and the selection title cross-fade on the same
					// clock: brand lifts up and fades while 「选择对话」rises
					// into its place, so entering and leaving feel like one
					// continuous motion rather than a hard swap.
					ui.Box(c).Key("side-head").FillWidth().Height(42).Children(func() {
						brand := ui.Column(c).Key("side-brand").Absolute().Left(0).Top(0).Right(0).Bottom(0).
							Opacity(clamp01(1-selT*1.9)).Translate(0, -10*selT).IgnoreInput(selT > 0.4)
						brand.Children(func() { a.brandHeader(c, p) })
						head := ui.Row(c).Key("side-select-head").Absolute().Left(0).Top(0).Right(0).Bottom(0).
							AlignItems(ui.Center).Gap(8).Padding(0, 4, 0, 4).
							Opacity(clamp01((selT-0.35)/0.65)).Translate(0, 10*(1-selT)).IgnoreInput(selT < 0.6)
						head.Children(func() {
							ui.Text(c, T("选择对话")).FontSize(15).FontWeight(660).LetterSpacing(0.2).
								TextColor(p.text)
							ui.Spacer(c)
							closeBtn := ui.Box(c).Key("select-close").Size(26, 26).Radius(13).Center().
								Cursor(ui.CursorPointer).Label(T("退出多选")).OnClick(func() { a.exitSelectMode() })
							closeHover := closeBtn.Hovered()
							bgT := ui.Transparent
							if closeHover {
								bgT = p.surfaceHov
							}
							closeBtn.Background(closeBtn.AnimateColor("close-bg", bgT, motionHover))
							closeBtn.Children(func() {
								appIcon(c, iconX, 13, pick(closeHover, p.text, p.muted))
							})
						})
					})
				})

				// Session list: dated sections, infinite lazy loading (no button),
				// and a soft frosted fade where rows meet the footer.
				listWrap := ui.Box(c).Key("sess-list").Grow(1).FillWidth().Clip()
				listWrap.Children(func() {
					scroll := ui.Scroll(c).Key("sess-scroll").Fill().TrackScroll(&a.sessScroll).
						ScrollbarStyle(ui.ScrollbarStyle{
							ThumbWidth: 5, TrackWidth: 9, MinLength: 30,
							Flush: true,
							// The thumb is invisible at rest and fades in only while
							// the pointer is over the list or dragging it.
							Thumb:  ui.Transparent,
							Hover:  p.scrollThumb,
							Active: p.scrollThumbActive,
						})
					scroll.Children(func() {
						// Symmetric 10pt insets (CSS order: top, right,
						// bottom, left) so a selected row's highlight has
						// equal breathing room on both sides; the 10pt on
						// the right also clears the 5pt overlay scrollbar.
						listCol := ui.Column(c).Key("sess-list-col").Gap(1).Padding(0, 10, 12, 10)
						listPrev := listCol.Bounds()
						if h := listWrap.Bounds().H; h > 0 {
							a.sideListH = h
						}
						// A frame in which the scroll position moved: rows that
						// enter the window now were always in the list, so they
						// must not replay their enter motion, and rows leaving it
						// are offscreen so they skip their exit copy.
						a.sideScrolling = a.sessScroll.Y != a.sessScrollPrevY
						a.sessScrollPrevY = a.sessScroll.Y
						if a.sideSeenNext == nil {
							a.sideSeenNext = make(map[string]struct{}, len(snap.Sessions))
						}
						clear(a.sideSeenNext)
						for i := range snap.Sessions {
							a.sideSeenNext[sideRowKey(snap.Sessions[i])] = struct{}{}
						}
						a.sessSelPrev = ui.Rect{}
						// The draft row paints its own solid accent fill; hide
						// the translucent selection pill underneath it so no
						// tinted edge peeks out around the button.
						// The selection pill stays visible throughout the exit
						// (fading back in) and follows the selected row each
						// frame instead of appearing only after the list has
						// settled, so returning from multi-select never reads
						// as a sudden pop or a second bounce.
						indVisible := !a.selectMode && snap.CurrentID != ""
						listCol.Children(func() {
							if a.sessIndValid {
								a.sidebarIndicatorDraw(c, p, indVisible)
							}
							a.sessIndSnap = false
							entries := a.buildSideEntries(snap, selT)
							first, last, total, topPad, botPad := sideWindow(entries, a.sessScroll.Y, a.sideListH)
							switch {
							case total <= 0:
							case last <= first:
								// Scroll position beyond a just-shortened list: hold
								// the height with one spacer until the scroll clamps.
								ui.Box(c).Key("side-pad-top").Height(total)
							default:
								if first > 0 {
									ui.Box(c).Key("side-pad-top").Height(topPad)
								}
								for i := first; i < last; i++ {
									e := &entries[i]
									switch e.kind {
									case sideEntryDraft:
										// The 新对话 button folds away in selection mode.
										// Keep the slot mounted for the whole transition so
										// its row never replays an enter animation on exit;
										// only its height/opacity animate on the shared clock.
										slot := ui.Box(c).Key("draft-slot:" + e.key).FillWidth().
											Height(e.h).Clip().
											Opacity(clamp01(1 - selT*1.6)).IgnoreInput(selT > 0.25)
										slot.Children(func() {
											a.sessionRow(c, p, snap, *e.sess, selT)
										})
									case sideEntryHeader:
										ui.Row(c).Key(e.key).FillWidth().Height(sideHeaderH).
											AlignItems(ui.Center).Gap(4).
											Padding(10, 4, 3, 8).Children(func() {
											if e.pinned {
												appIcon(c, iconPin, 10, p.accent)
											}
											ui.Text(c, sessionGroupDisplay(e.label)).FontSize(11).FontWeight(600).LetterSpacing(0.4).
												TextColor(p.faint)
											if e.label == "今天" {
												ui.Spacer(c)
												a.sidebarSelectButton(c, p, clamp01(1-selT*1.6))
											}
										})
									case sideEntrySession:
										a.sessionRow(c, p, snap, *e.sess, selT)
									case sideEntryMore:
										ui.Row(c).Key("side-more").Height(sideMoreH).FillWidth().Center().Gap(5).Children(func() {
											for i := 0; i < 3; i++ {
												breathingDot(c, p, 4, 4, time.Duration(i)*150*time.Millisecond, p.faint)
											}
										})
									}
								}
								if last < len(entries) {
									ui.Box(c).Key("side-pad-bot").Height(botPad)
								}
							}
						})
						a.sideSeen, a.sideSeenNext = a.sideSeenNext, a.sideSeen
						a.sideHidden = false
						if a.sessSelPrev.H > 0 && listPrev.H > 0 {
							oldY, oldValid := a.sessIndY, a.sessIndValid
							newY := a.sessSelPrev.Y - listPrev.Y
							a.sessIndY = newY
							a.sessIndH = a.sessSelPrev.H
							a.sessIndValid = true
							now := time.Now()
							if !oldValid || !a.sessIndInit {
								a.sessIndCur = newY
								a.sessIndVel = 0
								a.sessIndInit = true
								if indVisible {
									a.sessIndAlpha = 1
								} else {
									a.sessIndAlpha = 0
								}
								a.sessIndAt = now
							} else if newY != oldY {
								// Draw's spring advances from here in paint-only
								// frames; resetting the clock keeps the first step
								// at a frame's length instead of jumping ahead.
								a.sessIndAt = now
							}
							if !oldValid {
								// The pill mounts next frame (sessIndValid was false
								// while children were built), with its measured Y.
								c.After(time.Millisecond)
							}
						} else {
							a.sessIndValid = false
						}
					})

					// Soft frosted fade at the junction with the 新对话 button and
					// the footer: rows dissolve into the sidebar surface instead of
					// clipping at a hard edge. The gradient is the visible layer (a
					// bare Blur material would paint a hard-edged rectangle); keeping
					// it gradient-only also means the fade costs nothing per frame
					// while the sidebar slides.
					topTarget := float32(0)
					if a.sessScroll.Y > 4 {
						topTarget = 1
					}
					topFade := ui.Box(c).Key("sess-fade-top").Absolute().Left(0).Right(0).Top(0).
						Height(30).IgnoreInput(true)
					tt := topFade.AnimateTo("fade", topTarget, motionFade)
					topFade.Opacity(tt).LinearGradient(ui.LinearGradient{
						Angle: 180,
						Stops: []ui.GradientStop{
							{Color: p.sidebarSolid, At: 0},
							{Color: ui.Transparent, At: 1},
						},
					})

					fadeTarget := float32(0)
					if snap.HasMore || (a.sessScroll.MaxY > 0 && a.sessScroll.Y < a.sessScroll.MaxY-4) {
						fadeTarget = 1
					}
					fade := ui.Box(c).Key("sess-fade").Absolute().Left(0).Right(0).Bottom(0).
						Height(34).IgnoreInput(true)
					ft := fade.AnimateTo("fade", fadeTarget, motionFade)
					fade.Opacity(ft).LinearGradient(ui.LinearGradient{
						Angle: 180,
						Stops: []ui.GradientStop{
							{Color: ui.Transparent, At: 0},
							{Color: p.sidebarSolid, At: 0.92},
						},
					})
				})

				// Infinite scroll: request the next page as the bottom nears.
				if snap.HasMore && !snap.LoadingMore && a.sessScroll.MaxY > 0 &&
					a.sessScroll.Y >= a.sessScroll.MaxY-140 &&
					time.Since(a.sessMoreAt) > 2*time.Second {
					a.sessMoreAt = time.Now()
					go a.svc.LoadMoreSessions()
				}

				// Footer swap: profile row on the left, batch actions on the
				// right; the two panels cross-fade and slide together with
				// the same selection clock used by the header and rows.
				ui.Box(c).Key("foot-swap").FillWidth().Height(50).Children(func() {
					foot := ui.Column(c).Key("foot-normal").Absolute().Left(0).Top(0).Right(0).Bottom(0).
						Padding(0, 10, 4, 10).Opacity(clamp01(1-selT*1.9)).Translate(0, 8*selT).IgnoreInput(selT > 0.4)
					foot.Children(func() {
						row := ui.Row(c).FillWidth().Height(46).Radius(12).
							AlignItems(ui.Center).Gap(9).Padding(0, 8, 0, 6)
						label, dot := statusInfo(snap)
						user := snap.User
						name := strings.TrimSpace(user.Name)
						authed := snap.Auth.Status == model.AuthAuthenticated
						if name == "" {
							if authed {
								name = T("DeepSeek 账号")
							} else {
								name = T("未登录")
							}
						}
						rowBg := ui.Transparent
						if row.Hovered() && snap.Auth.Status == model.AuthUnauthenticated {
							rowBg = p.hoverRow
						}
						row.Background(row.AnimateColor("foot-bg", rowBg, motionHover))
						row.Children(func() {
							profile := ui.Row(c).Grow(1).AlignItems(ui.Center).Gap(9).Clip().
								Label(T("账号：") + name + "，" + label)
							if snap.Auth.Status == model.AuthUnauthenticated {
								profile.Cursor(ui.CursorPointer).Label(T("登录")).OnClick(func() { a.OpenLogin() })
							}
							profile.Children(func() {
								avatar := ui.Box(c).Size(30, 30).Radius(15).Clip().
									Background(p.surfaceHov).Center()
								if p.paper {
									handOutline(avatar, p, 15, 0xA7A1, handLineNormal)
								} else {
									avatar.Border(1, p.border)
								}
								avatar.Children(func() {
									if src := a.avatarSource(user.AvatarURL); src != nil {
										ui.Image(c, src).Size(28, 28).Fit(ui.Cover)
									} else {
										appIcon(c, iconUser, 14, p.muted)
									}
								})
								ui.Column(c).Grow(1).Gap(2).Clip().Children(func() {
									nameColor := p.text
									if !authed {
										nameColor = p.muted
									}
									ui.Text(c, name).FontSize(13).FontWeight(580).
										TextColor(nameColor).MaxLines(1)
									ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
										ui.Box(c).Size(6, 6).Radius(3).Background(dot(p))
										ui.Text(c, label).FontSize(11).TextColor(p.muted).MaxLines(1)
									})
								})
							})
							iconButton(c, p, iconGear, 30, a.shortcutTip(T("设置"), "open_settings"), func() {
								if a.settingsOpen {
									a.closeSettings()
								} else {
									a.openSettings()
								}
							})
						})

					})
					act := ui.Row(c).Key("foot-actions").Absolute().Left(0).Top(0).Right(0).Bottom(0).
						AlignItems(ui.Center).Padding(0, 10, 6, 10).
						Opacity(clamp01((selT-0.35)/0.65)).Translate(0, 10*(1-selT)).IgnoreInput(selT < 0.6 || !a.selectMode)
					act.Children(func() {
						a.selectActionBar(c, p, snap)
					})
				})
			})
		})
	})
}

// sidebarSelectButton is the quiet multi-select affordance on the 今天 group
// header. It fades out on the shared selection clock as the sidebar switches.
func (a *App) sidebarSelectButton(c *ui.Context, p palette, opacity float32) {
	// Same 24×24 footprint and right inset as the row's "..." button, so the
	// two icons line up on the same vertical center line.
	btn := ui.Box(c).Key("today-multi").Size(24, 24).Radius(7).Center().
		Cursor(ui.CursorPointer).Label(T("多选对话")).OnClick(func() { a.enterSelectMode("") })
	if opacity <= 0.02 {
		btn.Opacity(0).IgnoreInput(true)
	} else {
		btn.Opacity(clamp01(opacity)).IgnoreInput(opacity < 0.5)
	}
	hovered := btn.Hovered()
	bgTarget := ui.Transparent
	if hovered && opacity >= 0.5 {
		bgTarget = p.surfaceHov
	}
	btn.Background(btn.AnimateColor("multi-bg", bgTarget, motionHover))
	btn.Children(func() {
		appIcon(c, iconMultiSelect, 14, pick(hovered && opacity >= 0.5, p.text, p.muted))
	})
}

// enterSelectMode switches the sidebar into multi-select. seed preselects a
// session (used by the row menu's 多选 entry).
func (a *App) enterSelectMode(seed string) {
	if a.selectMode && seed == "" {
		return
	}
	a.closeSessionMenu()
	a.renameID = ""
	a.confirmDelete = ""
	a.shareConfirm = ""
	a.selectMode = true
	a.selectIDs = map[string]bool{}
	if seed != "" {
		a.selectIDs[seed] = true
	}
	a.redraw()
}

// exitSelectMode leaves multi-select and returns the sidebar to normal.
func (a *App) exitSelectMode() {
	if !a.selectMode && len(a.selectIDs) == 0 {
		return
	}
	a.selectMode = false
	a.selectIDs = nil
	a.deleteBatch = nil
	a.redraw()
}

func (a *App) toggleSelectID(id string) {
	if id == "" || !a.selectMode {
		return
	}
	if a.selectIDs == nil {
		a.selectIDs = map[string]bool{}
	}
	if a.selectIDs[id] {
		delete(a.selectIDs, id)
	} else {
		a.selectIDs[id] = true
	}
	a.redraw()
}

// selectedSessionIDs returns selected non-draft sessions in list order.
func (a *App) selectedSessionIDs(snap service.Snapshot) []string {
	if !a.selectMode || len(a.selectIDs) == 0 {
		return nil
	}
	var ids []string
	for i := range snap.Sessions {
		s := snap.Sessions[i]
		if !s.Draft && a.selectIDs[s.ID] {
			ids = append(ids, s.ID)
		}
	}
	return ids
}

// selectActionBar is the bottom batch bar: 置顶 on the left, 删除 on the
// right, separated by a hairline. Both stay dimmed until at least one
// conversation is checked.
func (a *App) selectActionBar(c *ui.Context, p palette, snap service.Snapshot) {
	ids := a.selectedSessionIDs(snap)
	enabled := len(ids) > 0
	allPinned := enabled
	for i := range snap.Sessions {
		s := snap.Sessions[i]
		if a.selectIDs[s.ID] && !s.Pinned {
			allPinned = false
			break
		}
	}
	pinLabel := T("置顶")
	if allPinned {
		pinLabel = T("取消置顶")
	}
	a.selectActionButton(c, p, "sel-pin", iconPin, pinLabel, pinLabel, enabled, false, func() {
		if !enabled || !a.selectMode {
			return
		}
		a.batchPinSessions(append([]string(nil), ids...), !allPinned)
	})
	ui.Box(c).Width(1).Height(20).Background(p.hairline).Margin(0, 12, 0, 12)
	a.selectActionButton(c, p, "sel-export", iconDownload, T("导出"), a.shortcutTip(T("导出"), "export_chats"), enabled, false, func() {
		if !enabled || !a.selectMode {
			return
		}
		a.openExportSheet(append([]string(nil), ids...))
	})
	ui.Box(c).Width(1).Height(20).Background(p.hairline).Margin(0, 12, 0, 12)
	a.selectActionButton(c, p, "sel-del", iconTrash, T("删除"), T("删除"), enabled, true, func() {
		if !enabled || !a.selectMode {
			return
		}
		a.deleteTarget = ""
		a.deleteBatch = append([]string(nil), ids...)
		a.redraw()
	})
}

func (a *App) selectActionButton(c *ui.Context, p palette, key string, icon *iconDef, label, tip string, enabled, danger bool, onClick func()) {
	row := ui.Row(c).Key(key).Grow(1).Height(36).Radius(10).AlignItems(ui.Center).
		Justify(ui.Center).Gap(6).Label(label).Tooltip(tip)
	if enabled {
		row.Cursor(ui.CursorPointer).OnClick(onClick)
	}
	hovered := enabled && row.Hovered()
	bgTarget := ui.Transparent
	if hovered {
		if danger {
			bgTarget = p.danger.Alpha(0.10)
		} else {
			bgTarget = p.surfaceHov
		}
	}
	row.Background(row.AnimateColor("act-bg", bgTarget, motionHover))
	row.Children(func() {
		fg := p.faint
		if enabled {
			if danger {
				fg = p.danger
			} else {
				fg = p.text
			}
		}
		appIcon(c, icon, 14, fg)
		ui.Text(c, label).FontSize(12.5).FontWeight(560).TextColor(fg)
	})
}

// batchPinSessions pins or unpins every selected conversation, then exits
// selection mode immediately so the sidebar feels responsive while requests
// finish in the background.
func (a *App) batchPinSessions(ids []string, pinned bool) {
	if len(ids) == 0 {
		return
	}
	a.exitSelectMode()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 24*time.Second)
		defer cancel()
		failed := 0
		for _, id := range ids {
			c2, cancel2 := context.WithTimeout(ctx, 10*time.Second)
			err := a.svc.SetPinned(c2, id, pinned)
			cancel2()
			if err != nil {
				failed++
			}
		}
		win := a.win
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() {
			if failed > 0 {
				a.showToast(fmt.Sprintf(T("有 %d 个对话操作失败，请稍后重试"), failed))
				return
			}
			if pinned {
				a.showToast(fmt.Sprintf(T("已置顶 %d 个对话"), len(ids)))
			} else {
				a.showToast(fmt.Sprintf(T("已取消置顶 %d 个对话"), len(ids)))
			}
		})
	}()
}

// brandHeader carries the app identity above the session list. The icon and
// wordmark stay still (no floating, sheen or breathing dot) so the sidebar
// reads calm and smooth while switching conversations.
func (a *App) brandHeader(c *ui.Context, p palette) {
	row := ui.Row(c).Height(42).FillWidth().AlignItems(ui.Center).Gap(10).Padding(0, 2, 0, 4)
	row.Children(func() {
		mark := ui.Box(c).Key("brand-mark").Size(30, 30).Radius(9).Clip().
			Shadow(0, 4, 12, 0, p.accent.Alpha(0.30))
		mark.Children(func() {
			if src := appIconSource(); src != nil {
				ui.Image(c, src).Size(30, 30).Fit(ui.Cover)
			} else {
				ui.Box(c).Size(30, 30).Background(p.accent)
			}
		})
		name := ui.Text(c, "DeepMac").FontSize(15).FontWeight(660).LetterSpacing(0.2).TextColor(p.text)
		handUnderline(name, p, 1, 0xB4A7, p.highlighter.Alpha(0.72))
	})
}

// slidingIndicator paints the shared selection pill behind list rows. Its
// position and height spring toward the measured bounds of the active row,
// so changing selection glides the block across the list instead of
// cross-fading each row's background in place.
// sidebarIndicator paints the sidebar selection pill with a fixed 34pt box
// anchored at the top of the list content and moves it vertically with
// AnimatePose. Unlike AnimateTo on Top/Height, a pose spring runs in
// paint-only frames (Core Animation/WAAPI) without rebuilding the Go view for
// every frame, so selecting a conversation stays smooth even on long lists.
// sidebarIndicatorDraw paints the selection pill in a single Draw callback
// using a spring integrated on the paint clock. It lives in the sidebar's
// scroll content so it moves and clips with the list, and its motion frames
// only repaint the window (Painter.AnimationFrame) — never rebuilding the Go
// view, which is what made the old AnimateTo/pose pill stutter.
func (a *App) sidebarIndicatorDraw(c *ui.Context, p palette, visible bool) {
	ind := ui.Box(c).Key("sess-indicator").Absolute().Left(10).Right(10).Top(0).Bottom(0).IgnoreInput(true)
	ind.Draw(func(pt *ui.Painter, r ui.Rect) {
		y, alpha, moving := a.stepSidebarIndicator(visible, time.Now())
		if alpha > 0.002 && r.W > 2 {
			if p.paper {
				handHighlighterSwash(pt, p, ui.Rect{X: r.X + 1, Y: r.Y + y, W: r.W - 2, H: 34}, alpha, 0x5E1)
			} else {
				pt.Fill(ui.Rect{X: r.X, Y: r.Y + y, W: r.W, H: 34}, p.accent.Alpha(0.14*alpha), 9)
			}
		}
		if moving {
			pt.AnimationFrame()
		}
	})
}

func (a *App) stepSidebarIndicator(visible bool, now time.Time) (y, alpha float32, moving bool) {
	if !a.sessIndInit {
		a.sessIndCur = a.sessIndY
		a.sessIndVel = 0
		a.sessIndInit = true
		a.sessIndAt = now
	}
	dt := float32(now.Sub(a.sessIndAt).Seconds())
	if dt < 0 {
		dt = 0
	}
	if dt > 0.05 {
		dt = 0.05
	}
	a.sessIndAt = now
	target := a.sessIndY
	// Under-damped spring matching the 380 ms / bounce .10 feel.
	const k, damp = 320.0, 27.0
	const maxStep = 1.0 / 240.0
	for rem := dt; rem > 0; {
		h := rem
		if h > maxStep {
			h = maxStep
		}
		acc := k*(target-a.sessIndCur) - damp*a.sessIndVel
		a.sessIndVel += acc * h
		a.sessIndCur += a.sessIndVel * h
		rem -= h
	}
	if math.Abs(float64(target-a.sessIndCur)) < 0.06 && math.Abs(float64(a.sessIndVel)) < 1.2 {
		a.sessIndCur = target
		a.sessIndVel = 0
	}
	alphaTarget := float32(0)
	if visible {
		alphaTarget = 1
	}
	if dt > 0 {
		a.sessIndAlpha += (alphaTarget - a.sessIndAlpha) * (1 - float32(math.Exp(float64(-dt*16))))
	}
	if math.Abs(float64(alphaTarget-a.sessIndAlpha)) < 0.003 {
		a.sessIndAlpha = alphaTarget
	}
	moving = a.sessIndCur != target || a.sessIndVel != 0 || a.sessIndAlpha != alphaTarget
	return a.sessIndCur, a.sessIndAlpha, moving
}

func (a *App) slidingIndicator(c *ui.Context, p palette, key string, top, height float32, visible, snap, track bool, insetL, insetR float32) {
	ind := ui.Box(c).Key(key).Absolute().Left(insetL).Right(insetR).Radius(9).
		Background(p.accent.Alpha(0.14)).IgnoreInput(true)
	alpha := float32(0)
	if visible {
		alpha = 1
	}
	var y, h, al float32
	if snap {
		// First valid placement jumps straight to the row, so opening the
		// page never animates the pill in from a stale position.
		y = ind.Jump("ind-y", top)
		h = ind.Jump("ind-h", height)
		al = ind.Jump("ind-a", alpha)
	} else if track {
		// During the multi-select exit the pill is glued to the row's live
		// position (measured last frame) while its opacity eases in, so it
		// rides down with the expanding 新对话 slot instead of lagging or
		// popping into place at the end.
		y = ind.Jump("ind-y", top)
		h = ind.Jump("ind-h", height)
		al = ind.AnimateTo("ind-a", alpha, motionHover)
	} else {
		y = ind.AnimateTo("ind-y", top, motionIndicator)
		h = ind.AnimateTo("ind-h", height, motionIndicator)
		al = ind.AnimateTo("ind-a", alpha, motionHover)
	}
	// Restored 0.6.48 motion: move and resize the pill directly. The spring
	// token above supplies the feel; no extra composited offset layer.
	ind.Top(y).Height(h).Opacity(al)
}

// activeSession reports whether s is the session currently generating an
// answer. A brand-new draft carries the empty session id, so it matches the
// active id "" while the draft row is shown.
func activeSession(snap service.Snapshot, s model.Session) bool {
	if !snap.Generating {
		return false
	}
	if s.Draft {
		return snap.ActiveID == "" && snap.CurrentID == ""
	}
	return snap.ActiveID != "" && snap.ActiveID == s.ID
}

func (a *App) sessionRow(c *ui.Context, p palette, snap service.Snapshot, s model.Session, selT float32) {
	selected := (s.Draft && snap.CurrentID == "") || (!s.Draft && snap.CurrentID == s.ID)
	key := s.ID
	if key == "" {
		key = "draft"
	}
	rowH, rowPad := float32(34), float32(4)
	if s.Draft {
		rowH, rowPad = 36, 10
	}
	// While the multi-select clock is running (entering or exiting), rows
	// follow the collapsing checkbox / draft-slot directly instead of each
	// chasing a moving target with its own 250 ms position transition. That
	// double smoothing was what made exiting selection feel like it stuttered
	// into place; normal list reorders keep the transition.
	positionAnim := !a.selectMode && selT <= 0.001
	tr := ui.ElementTransition{
		Duration: 250 * time.Millisecond, Ease: ui.EaseOut,
		Position: positionAnim, Size: positionAnim,
	}
	if !a.sideScrolling {
		// Rows leaving the virtual window while scrolling sit outside the
		// viewport anyway; skipping their exit copy keeps a fast scroll from
		// animating rows nobody can see.
		tr.Exit = &ui.Motion{Collapse: true, Opacity: 0}
	}
	if _, seen := a.sideSeen[key]; !seen && !a.sideHidden && !a.sideScrolling {
		// Only genuinely new rows (a fresh draft or a just-created session)
		// arrive with the motion; rows coming into the window because the
		// list scrolled were always there.
		tr.Enter = &ui.Motion{Collapse: true, Opacity: 0}
	}
	row := ui.Row(c).Key(key).Transition(tr).FillWidth().Height(rowH).Radius(10).AlignItems(ui.Center).Padding(0, rowPad, 0, rowPad)
	hovered := row.Hovered()
	checked := !s.Draft && a.selectMode && a.selectIDs != nil && a.selectIDs[s.ID]
	bgTarget := ui.Transparent
	fg := p.muted
	if selected {
		fg = p.text
	}
	if s.Draft {
		// Restore the previous accent-filled "新对话" button: solid theme
		// color, readable ink, hover lift and a quiet press spring.
		bgTarget = p.accent
		if hovered {
			bgTarget = p.accentHover
		}
		fg = p.accentInk
	} else if a.selectMode {
		// Selection mode: checked rows share the accent tint; unchecked
		// rows only respond to hover. Titles stay full contrast so scanning
		// a mixed list is easy.
		fg = p.text
		if checked {
			bgTarget = p.accent.Alpha(0.12)
		} else if hovered {
			bgTarget = p.hoverRow
		}
	} else if hovered && !selected {
		bgTarget = p.hoverRow
	}
	// The selected row is painted by the sliding pill behind the list, so its
	// own fill stays transparent without a second colour tween. That removes
	// the brief hover-fade underneath the pill when switching conversations.
	if selected && !s.Draft {
		row.Background(ui.Transparent)
	} else {
		row.Background(row.AnimateColor("row-bg", bgTarget, motionHover))
	}
	if s.Draft {
		ps := row.AnimateTo("draft-press", pressScale(row.Pressed()), motionPress)
		row.Scale(ps, ps)
		if p.paper {
			handOutline(row, p, 10, 0xD4A7, handLineStrong)
		}
	}
	row.Children(func() {
		if !s.Draft && !a.selectMode && a.renameID == s.ID {
			a.sessionRenameInput(c, p, s)
			return
		}
		// Main click area: icon + title. In selection mode the whole row
		// toggles the check circle instead of switching conversations.
		main := ui.Row(c).Grow(1).FillHeight().AlignItems(ui.Center).Gap(7).
			Padding(0, 2, 0, 2).Cursor(ui.CursorPointer)
		main.OnClick(func() {
			if a.selectMode && !s.Draft {
				a.toggleSelectID(s.ID)
				return
			}
			a.confirmDelete = ""
			a.menuSession = ""
			a.renameID = ""
			if s.Draft {
				if snap.CurrentID != "" {
					a.newChat()
				}
			} else if snap.CurrentID != s.ID {
				a.closeHTMLPreviewPanel()
				a.resetTransient()
				a.clearLightbox()
				a.pendingJumpMsg = ""
				a.flashMsgID = ""
				a.svc.SelectSession(s.ID)
				a.resetInputFocus()
				a.redraw()
			}
		})
		main.Children(func() {
			if s.Draft {
				appIcon(c, iconCompose, 15, fg)
			}
			if !s.Draft && selT > 0.003 {
				// Restored 0.6.48 checkbox layout: only mounted while the
				// selection clock is actually running, so normal frames carry
				// no hidden checkbox nodes for every row.
				cbWrap := ui.Box(c).Key("cb:" + key).Width(23 * selT).Height(22).
					Opacity(clamp01(selT)).Clip().IgnoreInput(selT < 0.6)
				cbWrap.Children(func() {
					circleBg := ui.Transparent
					circleBorder := p.borderStrong
					if checked {
						circleBg = p.accent
						circleBorder = p.accent
					}
					circle := ui.Box(c).Key("circle:"+key).Size(18, 18).Radius(9).
						Background(circleBg).Border(1.5, circleBorder).Center()
					circle.Children(func() {
						if checked {
							appIcon(c, iconCheck, 11, p.accentInk)
						}
					})
				})
			}
			title := s.DisplayTitle()
			if s.Draft {
				title = T("新对话")
			} else {
				title = chatTitleDisplay(title)
			}
			colTarget := p.text
			if !selected {
				colTarget = p.muted
			}
			if s.Draft {
				colTarget = fg
			}
			if a.selectMode && !s.Draft {
				colTarget = p.text
			}
			// Keep the title color static during the selection transition:
			// re-rasterizing every row's glyphs each frame on a color animation
			// was the other source of exit jank. The checkbox slide, row colors
			// and footer swap already carry the motion.
			col := ui.Color(colTarget)
			ui.Text(c, title).FontSize(13).FontWeight(500).TextColor(col).MaxLines(1).Grow(1)
			if s.Draft {
				ui.Text(c, "⌘N").FontSize(11).FontWeight(500).TextColor(col).Opacity(0.55)
			}
			if activeSession(snap, s) {
				a.sessionActivity(c, p, snap.ActiveKind, snap.ActiveLang)
			}
			if !s.Draft && s.Pinned && selT < 0.4 {
				appIcon(c, iconPin, 11, p.accent)
			}
		})
		// While the row is showing the live activity orb it owns the right
		// edge: the "..." menu stays hidden so only one indicator shows.
		if !s.Draft && !a.selectMode && !activeSession(snap, s) && (selected || hovered || a.menuSession == s.ID) {
			a.sessionMoreButton(c, p, s)
		}
	})
	if selected && !s.Draft {
		// Track the active row every frame, including while multi-select is
		// open and during its exit, so the selection pill finds the row at
		// its live position instead of a stale pre-collapse coordinate.
		a.sessSelPrev = row.Bounds()
	}
}

// sessionRenameInput replaces the row title with an inline text field while
// renaming. Enter commits, Esc or a click anywhere outside cancels.
func (a *App) sessionRenameInput(c *ui.Context, p palette, s model.Session) {
	row := ui.Row(c).Key("rename-row").Grow(1).FillHeight().AlignItems(ui.Center).Padding(0, 4, 0, 5)
	row.Children(func() {
		ti := ui.TextInputBase(c, &a.renameText).Grow(1).Height(26).
			FontSize(13).TextColor(p.text).Padding(0, 6).
			Background(p.surface).Radius(7)
		if p.paper {
			handOutline(ti, p, 7, 0xA7A2, handLineAccent)
		} else {
			ti.Border(1, p.accent)
		}
		if a.renameFocus {
			ti.AutoFocus()
			a.renameFocus = false
		}
		ti.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEnter {
				a.commitRename()
				return true
			}
			if k.Key == ui.KeyEscape {
				a.cancelRename()
				return true
			}
			return false
		})
		// A press anywhere outside the rename field cancels the edit without
		// touching the title. Checked while the row is built so the press
		// frame itself carries the state change.
		if row.PressedOutside() {
			a.cancelRename()
		}
	})
}

// cancelRename leaves inline rename mode and restores the original title.
func (a *App) cancelRename() {
	if a.renameID == "" && !a.renameFocus {
		return
	}
	a.renameID = ""
	a.renameText = ""
	a.renameFocus = false
	a.redraw()
}

func (a *App) commitRename() {
	id := a.renameID
	title := strings.TrimSpace(a.renameText)
	a.renameID = ""
	a.renameText = ""
	a.renameFocus = false
	if id == "" || title == "" {
		a.redraw()
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		if err := a.svc.RenameSession(ctx, id, title); err != nil {
			win := a.win
			if win != nil && !win.IsDestroyed() {
				win.Update(func() { a.showToast(T("重命名失败：") + shortErr(err)) })
			}
		}
	}()
	a.redraw()
}

// sessionMoreButton is the "..." affordance on a session row; it opens the
// rename / pin / share / delete menu.
func (a *App) sessionMoreButton(c *ui.Context, p palette, s model.Session) {
	btn := ui.Box(c).Key("more:"+s.ID).Size(24, 24).Radius(7).Center().
		Cursor(ui.CursorPointer).Label(T("对话操作"))
	btn.OnClick(func() {
		a.menuSession = s.ID
		a.menuAnimSession = s.ID
		a.menuRect = btn.Bounds()
		a.renameID = ""
		a.confirmDelete = ""
		a.redraw()
	})
	hovered := btn.Hovered()
	bgTarget := ui.Transparent
	if hovered || a.menuSession == s.ID {
		bgTarget = p.surfaceHov
	}
	bg := btn.AnimateColor("more-bg", bgTarget, motionHover)
	fg := btn.AnimateColor("more-fg", pick(hovered || a.menuSession == s.ID, p.text, p.muted), motionHover)
	btn.Background(bg)
	btn.Children(func() {
		appIcon(c, iconMore, 14, fg)
	})
}

// sessionDelete is the two-step delete affordance on a session row.
func (a *App) sessionDelete(c *ui.Context, p palette, s model.Session) {
	if a.confirmDelete == s.ID {
		confirming := ui.Row(c).Height(24).Padding(0, 7).Radius(7).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).Label(T("确认删除")).OnClick(func() {
			a.confirmDelete = ""
			a.svc.DeleteSession(s.ID)
			a.forgetListSession(s.ID)
		})
		bg := confirming.AnimateColor("del-bg", p.danger, motionHover)
		confirming.Background(bg)
		confirming.Children(func() {
			ui.Text(c, T("确认删除")).FontSize(11).FontWeight(600).TextColor(p.inverseBg)
		})
		return
	}
	btn := ui.Box(c).Size(24, 24).Radius(7).Center().Cursor(ui.CursorPointer).
		Label(T("删除对话")).OnClick(func() { a.confirmDelete = s.ID })
	hovered := btn.Hovered()
	bgTarget := ui.Transparent
	if hovered {
		bgTarget = p.surfaceHov
	}
	bg := btn.AnimateColor("del-bg", bgTarget, motionHover)
	fg := btn.AnimateColor("del-fg", pick(hovered, p.danger, p.faint), motionHover)
	btn.Background(bg)
	btn.Children(func() {
		appIcon(c, iconTrash, 13, fg)
	})
}

func pick(cond bool, a, b ui.Color) ui.Color {
	if cond {
		return a
	}
	return b
}

func (a *App) newChat() {
	a.closeHTMLPreviewPanel()
	a.resetTransient()
	a.pendingJumpMsg = ""
	a.flashMsgID = ""
	a.svc.NewChat()
	a.confirmDelete = ""
	a.resetInputFocus()
}

// syncListSession puts every conversation at its latest message while keeping
// the virtual list's measured row heights per conversation. Dropping that
// height cache made the first layout of each switch estimate every row at 8pt
// and build dozens of off-screen rows, then relayout and redraw once heights
// were known — the visible "content appears, then refreshes" stutter.
func (a *App) syncListSession(sessionID string) {
	if a.listSession == sessionID {
		return
	}
	if a.listStates == nil {
		a.listStates = map[string]ui.ListState{}
	}
	a.listStates[a.listSession] = a.list
	// Decoded Markdown images belong to the conversation that was open; drop
	// them (and their pixels) when switching so long sessions stay lean.
	a.md.ClearImageCache()
	a.mdThink.ClearImageCache()
	a.listSession = sessionID
	a.verHoldMsg = ""
	a.cancelVersionFades()
	a.list.HoldTail = false
	// Keep the citation-source and generation-stat caches across switches:
	// re-running them for every message was part of the switching stutter,
	// and the 7-day persisted stats must stay visible right away. Heavy
	// per-message caches are still bounded by pruneMemory.
	a.thinkH = map[string]float32{}
	a.readSegCache = map[string]readSegCacheEntry{}
	if st, ok := a.listStates[sessionID]; ok {
		a.list = st
	} else {
		a.list = ui.ListState{}
	}
	a.list.FollowEnd = a.pendingJumpMsg == ""
	a.list.ScrollToEnd()
	a.listScroll = ui.ScrollState{}
	a.listNoGlideUntil = time.Now().Add(80 * time.Millisecond)
}

// forgetListSession drops a deleted conversation's saved list state.
func (a *App) forgetListSession(sessionID string) {
	if a.listStates != nil {
		delete(a.listStates, sessionID)
	}
	if a.listSession == sessionID {
		a.list = ui.ListState{}
		a.listSession = "\x00"
	}
}

func (a *App) toggleSidebar() {
	a.sidebarOpen = !a.sidebarOpen
	// A manual choice wins over the automatic narrow-width collapse.
	a.sidebarAutoHidden = false
	a.redraw()
}

// sidebarRevealButton floats beside the traffic lights while the sidebar is
// collapsed: reveal the sidebar, and a new-chat shortcut right beside it so
// starting a conversation never needs the sidebar back.
func (a *App) sidebarRevealButton(c *ui.Context, p palette) {
	target := float32(0)
	if !a.sidebarOpen {
		target = 1
	}
	reveal := ui.Box(c).Key("reveal-sidebar").Absolute().Left(78).Top(8).
		Size(28, 28).Radius(8).Center().Cursor(ui.CursorPointer).
		Label(T("展开侧边栏")).OnClick(func() {
		if !a.sidebarOpen {
			a.sidebarOpen = true
			a.sidebarAutoHidden = false
			a.redraw()
		}
	})
	search := ui.Box(c).Key("reveal-search").Absolute().Left(110).Top(8).
		Size(28, 28).Radius(8).Center().Cursor(ui.CursorPointer).
		Label(T("搜索对话（⌘K）")).OnClick(func() {
		if !a.sidebarOpen {
			a.openSearch()
		}
	})
	newChat := ui.Box(c).Key("reveal-new-chat").Absolute().Left(142).Top(8).
		Size(28, 28).Radius(8).Center().Cursor(ui.CursorPointer).
		Label(T("新对话")).OnClick(func() {
		if !a.sidebarOpen {
			a.newChat()
		}
	})
	for i, item := range []struct {
		btn  ui.Element
		icon *iconDef
	}{
		{reveal, iconSidebar},
		{search, iconSearch},
		{newChat, iconCompose},
	} {
		t := item.btn.AnimateTo("show", target, motionFade)
		hovered := item.btn.Hovered()
		bgTarget := ui.Transparent
		if hovered && t > 0.5 {
			bgTarget = p.surfaceHov
		}
		key := "rev-bg:" + string(rune('0'+i))
		bg := item.btn.AnimateColor(key, bgTarget, motionHover)
		item.btn.Opacity(t).Scale(0.9+0.1*t, 0.9+0.1*t).Background(bg)
		item.btn.IgnoreInput(t <= 0.05)
		item.btn.Disabled(t <= 0.5)
		item.btn.Children(func() {
			appIcon(c, item.icon, 16, p.muted)
		})
	}
}

func (a *App) main(c *ui.Context, p palette, snap service.Snapshot) {
	a.syncDraftSession(snap.CurrentID)
	a.syncListSession(snap.CurrentID)
	a.pruneMemory(snap)
	winW := float32(1120)
	if a.win != nil {
		if wi, _ := a.win.ContentSize(); wi > 0 {
			winW = float32(wi)
		}
	}
	a.contentPaneW = nextContentPaneWidth(winW, a.sidebarAnimW, a.sidebarOpen)
	a.mainW = a.contentPaneW
	mainCol := ui.Column(c).Grow(1).FillHeight()
	if !p.paper {
		mainCol.Background(p.bg)
	}
	mainCol.Children(func() {
		a.chatHeader(c, p, snap)

		if kind, text, action := a.bannerFor(snap); text != "" {
			a.banner(c, p, kind, text, action)
		}

		if len(snap.Messages) == 0 {
			a.welcome(c, p, snap)
		} else {
			a.transcript(c, p, snap)
		}

		a.composer(c, p, snap)
		a.scrollToEndButton(c, p, snap)
	})
}

// mainSized is main constrained to an exact width (used beside the split
// HTML preview so flex layout can never push the preview off-window).
func (a *App) mainSized(c *ui.Context, p palette, snap service.Snapshot, width float32) {
	a.mainW = width
	a.contentPaneW = width
	a.syncDraftSession(snap.CurrentID)
	a.syncListSession(snap.CurrentID)
	a.pruneMemory(snap)
	mainCol := ui.Column(c).Width(width).FillHeight()
	if !p.paper {
		mainCol.Background(p.bg)
	}
	mainCol.Children(func() {
		a.chatHeader(c, p, snap)
		if kind, text, action := a.bannerFor(snap); text != "" {
			a.banner(c, p, kind, text, action)
		}
		if len(snap.Messages) == 0 {
			a.welcome(c, p, snap)
		} else {
			a.transcript(c, p, snap)
		}
		a.composer(c, p, snap)
		a.scrollToEndButton(c, p, snap)
	})
}

// chatHeader is the drag strip of the conversation pane: centered title plus
// a compact button on the right that morphs into the always-on-top mini reader.
func (a *App) chatHeader(c *ui.Context, p palette, snap service.Snapshot) {
	ui.Box(c).Key("chat-header").Height(44).FillWidth().DragWindow().Children(func() {
		title := T("新对话")
		for _, s := range snap.Sessions {
			if s.ID == snap.CurrentID && !s.Draft && strings.TrimSpace(s.Title) != "" {
				title = s.DisplayTitle()
				break
			}
		}
		titleMax := float32(72)
		if !a.sidebarOpen {
			titleMax = 60
		}
		ui.Row(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Padding(0, 72, 0, 16).IgnoreInput(true).
			Children(func() {
				t := ui.Text(c, title).FontSize(13).FontWeight(560).TextColor(p.text).
					MaxLines(1).MaxWidthPercent(titleMax)
				handUnderline(t, p, 1, 0xC4A7, p.highlighter.Alpha(0.62))
			})
		btn := ui.Box(c).Key("mini-toggle").Absolute().Right(14).Top(9).Size(26, 26).Radius(8).
			Center().Cursor(ui.CursorPointer).Label(a.shortcutTip(T("迷你阅读窗"), "toggle_mini")).
			Tooltip(a.shortcutTip(T("迷你阅读窗"), "toggle_mini")).OnClick(func() { a.enterMiniMode() })
		bgT := ui.Transparent
		if btn.Hovered() {
			bgT = p.surfaceHov
		}
		btn.Background(btn.AnimateColor("mini-toggle-bg", bgT, motionHover))
		btn.Children(func() {
			fg := p.faint
			if btn.Hovered() {
				fg = p.text
			}
			appIcon(c, iconMini, 15, fg)
		})
	})
}

func (a *App) transcript(c *ui.Context, p palette, snap service.Snapshot) {
	a.syncListSession(snap.CurrentID)
	if snap.Streaming {
		// A new answer is streaming: follow it again even if an older
		// version of a message was being read.
		a.verHoldMsg = ""
	}
	a.list.HoldTail = a.verHoldMsg != ""
	jumped := false
	jumpSameSession := false
	if a.pendingJumpMsg != "" && a.listSession == snap.CurrentID {
		for i := range snap.Messages {
			if snap.Messages[i].ID == a.pendingJumpMsg {
				a.list.FollowEnd = false
				a.list.ScrollTo(i, ui.Center)
				a.pendingJumpMsg = ""
				jumped = true
				jumpSameSession = true
				break
			}
		}
	}
	// While reading an answer the transcript stays put so the reading card is
	// never dragged off-screen; the card scrolls the spoken block internally.
	// Viewing an older answer version also keeps the list exactly where it is.
	if !jumped && a.readDemoMsg == "" && !a.readingLocked() && a.verHoldMsg == "" {
		a.list.FollowEnd = true
	}
	if time.Now().Before(a.listNoGlideUntil) || snap.Streaming {
		// A freshly switched transcript lands at its reading position on the
		// first layout, and a streaming answer (especially a growing code
		// block) stays pinned to the bottom without a spring lag: letting
		// followLag retarget on every token made the code bounce up and down.
		a.list.FollowAnimation = nil
	} else {
		a.list.FollowAnimation = &ui.Smooth
	}
	// Session switch: a critically-damped spring rises the transcript 10 pt
	// into place while fading in. Only opacity and position animate; the old
	// view is dropped immediately so two full transcripts never mount at once.
	wrap := ui.Box(c).Key("transcript-wrap").Grow(1).FillWidth().Clip()
	wrap.Children(func() {
		viewCol := ui.Column(c).Key("view:" + snap.CurrentID).Fill().AlignItems(ui.Center)
		if a.bootPaint {
			a.transcriptPoseID = snap.CurrentID
			a.transcriptPoseArmed = false
		}
		if !a.bootPaint && snap.CurrentID != a.transcriptPoseID {
			// First build of a switched transcript: place it at the enter
			// offset/fade and ask for one more build. That second build
			// retargets the pose home and the spring then runs in paint-only
			// frames, so switching never rebuilds the whole transcript (or the
			// sidebar behind it) on every animation frame.
			a.transcriptPoseID = snap.CurrentID
			a.transcriptPoseArmed = true
			viewCol.AnimatePose(ui.Pose{Y: 4, Fade: 1}, ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut})
			c.Invalidate()
		} else if a.transcriptPoseArmed && !a.bootPaint {
			a.transcriptPoseArmed = false
			viewCol.AnimatePose(ui.Pose{}, ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut})
		}
		if jumpSameSession && !a.bootPaint {
			a.jumpPoseStage = 1
		}
		switch a.jumpPoseStage {
		case 1:
			// First frame after the jump: land invisibly on the target and ask
			// for one more build, then let the spring rise/fade in paint-only
			// frames. No hard visual cut hits the eye.
			a.jumpPoseStage = 2
			viewCol.AnimatePose(ui.Pose{Y: 8, Fade: 1}, ui.Animation{Duration: time.Millisecond, Ease: ui.Linear})
			c.Invalidate()
		case 2:
			a.jumpPoseStage = 0
			viewCol.AnimatePose(ui.Pose{}, motionJump)
		}
		viewCol.Children(func() {
			listMax := a.contentColumnMax(snap)
			// The scroll container spans the whole conversation pane so its
			// thin scrollbar sits flush against the window's right edge;
			// each message stays in a centered reading column.
			ui.List(c, &a.list, len(snap.Messages), func(i int) {
				ui.Row(c).Key(fmt.Sprintf("mrow:%d", i)).WidthPercent(100).Justify(ui.Center).Children(func() {
					xpad := float32(28)
					if a.mainW > 0 && a.mainW < 700 {
						xpad = 16
					}
					// Fixed width from the stable pane measurement so a
					// sidebar slide only recenters the column instead of
					// reflowing every paragraph at each animation frame.
					colW := listMax
					if a.contentPaneW > 0 && a.contentPaneW < colW {
						colW = a.contentPaneW
					}
					ui.Column(c).Width(colW).Padding(0, xpad, 0, xpad).Children(func() {
						a.renderMessageHighlighted(c, p, snap, snap.Messages[i], i)
					})
				})
			}).Grow(1).WidthPercent(100).Padding(6, 0, 22, 0).Gap(28).
				ScrollbarStyle(ui.ScrollbarStyle{
					TrackWidth: 10, ThumbWidth: 4, Radius: 2, MinLength: 32,
					Thumb: p.borderStrong, Hover: p.muted, Active: p.muted,
				}).ScrollbarInsets(6, 0, 6, 0).
				TrackScroll(&a.listScroll)
		})
		// Top blur fade where scrolled content meets the window chrome.
		first, _ := a.list.Visible()
		fadeTarget := float32(0)
		if first > 0 {
			fadeTarget = 1
		}
		fade := ui.Box(c).Key("transcript-top-fade").Absolute().Left(0).Right(0).Top(0).
			Height(transcriptTopFadeH).IgnoreInput(true)
		ft := fade.AnimateTo("fade", fadeTarget, motionFade)
		if ft > 0.002 {
			if !p.paper {
				fade.Material(glass.Blur{Radius: 12})
			}
			fade.Opacity(ft).LinearGradient(ui.LinearGradient{
				Angle: 180,
				Stops: []ui.GradientStop{
					{Color: p.bg, At: 0},
					{Color: p.bg, At: 0.25},
					{Color: ui.Transparent, At: 1},
				},
			})
		}
	})
}

// transcriptTopFadeH is the height of the top blur scrim; sticky code block
// headers pin just below it so they stay fully readable.
const transcriptTopFadeH float32 = 20

// bannerFor chooses the single top toast from auth state and transient
// notices.
func (a *App) bannerFor(snap service.Snapshot) (kind, text, action string) {
	if snap.Auth.Status == model.AuthUnauthenticated {
		return "auth", T("登录状态已失效或尚未登录。本地缓存仍保留。"), T("登录")
	}
	if snap.Auth.Status == model.AuthOffline {
		return "warn", T("网络不可用，正在显示本地缓存；登录状态未受影响。"), T("重试")
	}
	if snap.VerifyRequired || snap.NoticeKind == "verify" {
		text := snap.Notice
		if text == "" {
			text = T("服务端拒绝了本次请求（业务码 1），需要完成安全验证。验证页已自动打开，验证完成后重新发送即可。")
		}
		return "verify", text, T("去验证")
	}
	if snap.Notice != "" {
		switch snap.NoticeKind {
		case "auth":
			return "auth", snap.Notice, T("登录")
		case "error":
			return "error", snap.Notice, T("关闭")
		case "warn":
			return "warn", snap.Notice, T("关闭")
		default:
			return "info", snap.Notice, T("关闭")
		}
	}
	return "", "", ""
}

// banner is a compact floating toast at the top of the conversation pane.
func (a *App) banner(c *ui.Context, p palette, kind, text, action string) {
	icon := iconAlert
	tone := p.muted
	switch kind {
	case "auth":
		tone = p.warn
	case "verify":
		tone = p.warn
	case "error":
		tone = p.danger
	case "warn":
		tone = p.warn
	}
	ui.Column(c).Key("banner-wrap").FillWidth().Padding(2, 20, 0, 20).AlignItems(ui.Center).Children(func() {
		row := ui.Row(c).Key("banner:"+kind+":"+text).Transition(ui.ElementTransition{
			Duration: 220 * time.Millisecond, Ease: ui.EaseOut,
			Enter:        &ui.Motion{Y: -10, Opacity: 0},
			Exit:         &ui.Motion{Y: -8, Opacity: 0},
			ExitDuration: 130 * time.Millisecond,
			Position:     true, Size: true,
		}).MaxWidth(620).Radius(14).Padding(8, 10, 8, 13).Gap(9).AlignItems(ui.Center)
		if p.paper {
			// A torn sticky note with a strip of washi tape — notices should
			// feel like a note someone stuck on the page, not an alert bar.
			note := p.noteButter
			switch kind {
			case "error":
				note = p.notePeach
			case "info", "verify":
				note = p.noteSage
			}
			row.Background(note)
			handOutlineHatch(row, p, 12, 0xBA7, handLineStrong)
		} else {
			row.Background(p.surface).Border(1, p.borderStrong)
		}
		row.Children(func() {
			if p.paper {
				handTape(c, p, 38, -3).Absolute().Left(18).Top(-5)
			}
			iconCol := p.muted
			if p.paper {
				iconCol = tone
			}
			appIcon(c, icon, 15, iconCol)
			ui.Text(c, text).FontSize(12.5).LineHeight(1.45).TextColor(p.text).Grow(1)
			if action != "" {
				inverse := action == "登录" || action == "去验证"
				act := action
				softButton(c, p, action, inverse, func() {
					switch act {
					case "登录":
						a.OpenLogin()
					case "去验证":
						a.openVerificationFlow(p)
					case "重试":
						a.svc.SyncNow()
					default:
						a.svc.ClearNotice()
					}
				})
			}
		})
	})
}

// welcomeGreeting returns a short, poetic greeting chosen from the local time
// of day. It stays brief (晚霞落窗，小奥 / 入夜了，小奥) and rotates through a
// handful of witty lines each day; some lines include the user's name, some
// do not. The pick is deterministic for the current hour so repaints never
// shuffle it.
type welcomeLine struct {
	withName bool
	text     string
}

var welcomeLines = [][]welcomeLine{
	{ // 5–8 清晨
		{true, "晨光落窗，%s"},
		{true, "早呀，%s"},
		{true, "%s，天亮了"},
		{true, "清晨好，%s"},
		{false, "新的一天，慢慢来"},
		{false, "先伸个懒腰吧"},
		{false, "早安，今天也发光"},
		{false, "风刚睡醒，你呢"},
	},
	{ // 8–11 上午
		{true, "日光正好，%s"},
		{true, "上午好，%s"},
		{true, "%s，元气满格"},
		{true, "上午的茶，%s"},
		{false, "风很轻，慢慢想"},
		{false, "先喝口水再继续"},
		{false, "今天也慢慢来"},
		{false, "阳光正好，别着急"},
	},
	{ // 11–13 午间
		{true, "%s，午饭吃了吗"},
		{true, "午安，%s"},
		{true, "%s，记得吃饭"},
		{true, "午间小憩，%s"},
		{false, "歇一会儿再出发"},
		{false, "先吃饭，天大的事"},
		{false, "午安，做个好梦"},
		{false, "填饱肚子再说"},
	},
	{ // 13–17 下午
		{true, "午后微光，%s"},
		{true, "下午好，%s"},
		{true, "%s，来杯茶吗"},
		{true, "晒晒太阳，%s"},
		{false, "茶还温着，慢慢聊"},
		{false, "下午容易犯困呀"},
		{false, "伸个懒腰，继续"},
		{false, "窗外有风，慢慢说"},
	},
	{ // 17–19 傍晚
		{true, "晚霞落窗，%s"},
		{true, "傍晚好，%s"},
		{true, "%s，下班了吗"},
		{true, "暮色里，%s"},
		{false, "暮色正温柔"},
		{false, "今天辛苦了"},
		{false, "晚霞替你收个尾"},
		{false, "风把黄昏吹来了"},
	},
	{ // 19–23 晚上
		{true, "入夜了，%s"},
		{true, "晚上好，%s"},
		{true, "%s，星星出来了"},
		{true, "灯下，%s"},
		{false, "灯火可亲，慢慢问"},
		{false, "今晚想聊点什么"},
		{false, "夜色正好，慢慢说"},
		{false, "月亮今晚值班"},
	},
	{ // 23–5 深夜
		{true, "夜深了，%s"},
		{true, "晚安，%s，早点睡"},
		{true, "%s，别熬太晚"},
		{true, "夜猫子%s"},
		{false, "星河作伴，慢慢来"},
		{false, "快去睡吧，明天见"},
		{false, "月亮都打哈欠了"},
		{false, "夜很静，早点休息"},
	},
}

func welcomeHourSlot(h int) int {
	switch {
	case h >= 5 && h < 8:
		return 0
	case h >= 8 && h < 11:
		return 1
	case h >= 11 && h < 13:
		return 2
	case h >= 13 && h < 17:
		return 3
	case h >= 17 && h < 19:
		return 4
	case h >= 19 && h < 23:
		return 5
	default:
		return 6
	}
}

func welcomeGreeting(now time.Time, rawName string) string {
	name := strings.TrimSpace(rawName)
	rs := []rune(name)
	if len(rs) > 6 {
		name = string(rs[:6]) + "…"
	}
	slot := welcomeHourSlot(now.Hour())
	lines := welcomeLines[slot]
	if name == "" {
		// Logged out / no name: rotate through the lines that read well on
		// their own instead of pinning one fixed sentence per time slot.
		plain := make([]welcomeLine, 0, len(lines))
		for _, l := range lines {
			if !l.withName {
				plain = append(plain, l)
			}
		}
		if len(plain) == 0 {
			return T("今天想聊点什么？")
		}
		return T(plain[(now.YearDay()+slot)%len(plain)].text)
	}
	idx := (now.YearDay() + slot*3) % len(lines)
	line := lines[idx]
	if line.withName {
		return fmt.Sprintf(T(line.text), name)
	}
	return T(line.text)
}

// chatTitleDisplay translates built-in placeholder titles without touching
// user-authored chat titles.
func chatTitleDisplay(title string) string {
	switch strings.TrimSpace(title) {
	case "", "新对话", "对话", "未命名会话":
		return T("新对话")
	}
	return title
}

// sessionGroupDisplay translates a canonical sidebar group label for display.
// Dated groups keep a machine-readable Chinese pattern internally so they can
// be recognized regardless of the active interface language.
func sessionGroupDisplay(label string) string {
	if i18n.English() {
		if t, err := time.Parse("2006年1月2日", label); err == nil {
			return t.Format("Jan 2, 2006")
		}
	}
	return T(label)
}

func (a *App) welcome(c *ui.Context, p palette, snap service.Snapshot) {
	col := ui.Column(c).Key("welcome").Grow(1).FillWidth().Center().Padding(0, 24)
	if !a.bootPaint {
		col.Transition(ui.ElementTransition{
			Animation: &motionPage, Enter: &ui.Motion{Y: 8, Opacity: 0},
			Exit: &ui.Motion{Opacity: 0, Y: -6}, ExitDuration: motionPageOut.Duration,
			Position: true, Size: true,
		})
	}
	col.Children(func() {
		ui.Column(c).AlignItems(ui.Center).Gap(10).MaxWidth(700).Children(func() {
			badge := ui.Column(c).Size(64, 64).Radius(15).Clip().
				Shadow(0, 8, 22, 0, p.accent.Alpha(0.20)).Center().Margin(0, 0, 4, 0)
			badge.Children(func() {
				if src := appIconSource(); src != nil {
					ui.Image(c, src).Size(64, 64).Fit(ui.Cover)
				} else {
					ui.Box(c).Size(64, 64).Background(p.accent)
				}
			})
			if p.paper {
				handOutline(badge, p, 15, 0xB4D6, handLineStrong)
				handDoodleWelcome(c, p)
			}
			greeting := welcomeGreeting(time.Now(), snap.User.Name)
			fontSize := float32(30)
			if len([]rune(greeting)) > 20 {
				fontSize = 27
			}
			g := ui.Text(c, greeting).FontSize(fontSize).FontWeight(650).
				LetterSpacing(-0.5).TextColor(p.text).MaxWidth(700).TextAlign(ui.Center)
			handUnderline(g, p, 1, 0x6C3, p.highlighter.Alpha(0.78))
			ui.Text(c, T("原生 macOS 客户端 · 公式与代码原生排版")).
				FontSize(13.5).LetterSpacing(0.1).TextColor(p.muted)

			if a.mainW > 0 && a.mainW < 720 {
				// Narrow conversation pane: stack the prompt cards so three
				// fixed-width cards can never overflow the window. The stack
				// needs an explicit width: inside the centered column a bare
				// FillWidth() collapses to the text and loses the card face.
				stackW := float32(420)
				if a.contentPaneW > 0 {
					stackW = minF(420, maxF(a.contentPaneW-48, 240))
				}
				ui.Column(c).Gap(8).Margin(14, 0, 0, 0).Width(stackW).Children(func() {
					for i, q := range suggestions {
						a.suggestionCard(c, p, T(q), i, true)
					}
				})
			} else {
				ui.Row(c).Gap(10).Margin(18, 0, 0, 0).AlignItems(ui.Stretch).Children(func() {
					for i, q := range suggestions {
						a.suggestionCard(c, p, T(q), i, false)
					}
				})
			}
		})
	})
}

func (a *App) suggestionCard(c *ui.Context, p palette, q string, idx int, fullWidth bool) {
	card := ui.Column(c).Key(idx)
	if !a.bootPaint {
		card.Transition(ui.ElementTransition{
			Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.12},
				Delay: time.Duration(idx) * 55 * time.Millisecond},
			Enter:    &ui.Motion{Y: 12, Opacity: 0},
			Position: true, Size: true, Colors: true,
		})
	}
	if fullWidth {
		card.FillWidth().Height(72).Padding(14, 14, 12, 14).Radius(16).Gap(6)
	} else {
		card.Width(204).Height(96).Padding(14).Radius(16).Gap(6)
	}
	card.Cursor(ui.CursorPointer).Label(q).OnClick(func() {
		a.input = q
		a.resetInputFocus()
	})
	hovered, pressed := card.Hovered(), card.Pressed()
	notes := []ui.Color{p.noteButter, p.noteSage, p.notePeach}
	if p.paper {
		seed := uint32(0xCA00 + idx*37)
		base := notes[idx%len(notes)]
		bgTarget := base
		if hovered {
			bgTarget = base.Mix(p.highlighter, 0.18)
		}
		bg := card.AnimateColor("card-bg", bgTarget, motionHover)
		dy := card.AnimateTo("card-dy", pickF(hovered && !pressed, -2.5, 0), motionHover)
		sc := card.AnimateTo("card-sc", pressScale(pressed), motionPress)
		card.Background(bg).Translate(0, dy).Scale(sc, sc)
		handOutlineHatch(card, p, 13, seed, handLineNormal)
	} else {
		bgTarget := p.surface
		borderTarget := p.border
		if hovered {
			bgTarget = p.surfaceHov
			borderTarget = p.borderStrong
		}
		bg := card.AnimateColor("card-bg", bgTarget, motionHover)
		bd := card.AnimateColor("card-bd", borderTarget, motionHover)
		dy := card.AnimateTo("card-dy", pickF(hovered && !pressed, -2, 0), motionHover)
		sc := card.AnimateTo("card-sc", pressScale(pressed), motionPress)
		card.Background(bg).BorderColor(bd).Translate(0, dy).Scale(sc, sc)
	}
	card.Children(func() {
		if p.paper {
			// washi tape + a little dog-ear cursor at the top-right
			handTape(c, p, 42, -4+float32(idx%2)*7).Absolute().Left(18).Top(-6)
			corner := ui.Box(c).Absolute().Right(0).Top(0).Size(16, 16).IgnoreInput(true)
			corner.Draw(func(pt *ui.Painter, r ui.Rect) {
				pt.Line(r.X+2, r.Y+1, r.X+r.W-1, r.Y+r.H-2, 1.0, p.ink.Alpha(0.36))
				pt.Line(r.X+2, r.Y+1, r.X+r.W*0.48, r.Y+1.5, 1.0, p.ink.Alpha(0.30))
				pt.Fill(ui.Rect{X: r.X + 2, Y: r.Y + 1, W: r.W * 0.45, H: r.H * 0.42}, p.surfacePress.Alpha(0.75), 1)
			})
		}
		ui.Text(c, q).FontSize(13.5).FontWeight(540).LineHeight(1.42).
			TextColor(p.text).Grow(1).MaxLines(2)
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("试试这样问")).FontSize(11).LetterSpacing(0.1).TextColor(p.faint).Grow(1)
			arrow := ui.Box(c).Size(22, 22).Radius(11).Background(p.surfaceHov).Center()
			if p.paper {
				arrow.Background(ui.Transparent)
				handOutline(arrow, p, 11, 0xA77+uint32(idx)*11, handLineAccent)
			}
			arrow.Children(func() {
				appIcon(c, iconArrowUp, 12, pickColor(p.paper, p.accent, p.muted)).Rotate(45)
			})
		})
	})
}

func pickF(cond bool, a, b float32) float32 {
	if cond {
		return a
	}
	return b
}

// composer is the floating glass input card. It stays anchored to the bottom
// of the conversation pane in both welcome and transcript states.
func (a *App) composer(c *ui.Context, p palette, snap service.Snapshot) {
	sidePad := float32(24)
	if a.mainW > 0 && a.mainW < 700 {
		sidePad = 12
	}
	ui.Column(c).Key("composer").FillWidth().AlignItems(ui.Center).
		Padding(0, sidePad, 12, sidePad).Children(func() {
		composerMax := float32(780)
		if snap.Settings.ContentWidth >= 640 && snap.Settings.ContentWidth <= 1040 {
			composerMax = float32(snap.Settings.ContentWidth)
		}
		composerColW := composerMax
		if a.contentPaneW > 0 {
			if avail := a.contentPaneW - sidePad*2; avail < composerColW {
				composerColW = maxF(avail, 1)
			}
		}
		ui.Column(c).Key("composer-col").Width(composerColW).Gap(8).Children(func() {
			card := ui.Column(c).Key("composer-card").FillWidth().Radius(22)
			if p.paper {
				card.Background(p.surface)
				handOutline(card, p, 20, 0xC04, handLineStrong)
			} else {
				card.Border(1, p.borderStrong).Material(glass.Blur{Radius: 24})
			}
			a.composerCardRect = card.Bounds()
			card.Children(func() {
				if p.paper {
					// A strip of washi tape holding the writing sheet down.
					handTape(c, p, 48, -4).Absolute().Left(24).Top(-6)
				}
				tint := p.glassTint
				if p.paper {
					tint = p.surface
				} else if !p.dark {
					tint = ui.RGBA(255, 255, 255, 0.84)
				} else {
					tint = ui.RGBA(23, 23, 26, 0.84)
				}
				inner := ui.Column(c).Key("composer-inner").FillWidth().Radius(21).
					Padding(6, 6, 6, 8).Gap(2)
				inner.Children(func() {
					a.attachmentsRow(c, p)
					a.composerChipsRow(c, p)
					ta := ui.TextArea(c.Key("composer-input:"+snap.CurrentID), &a.input).
						Label(T("消息")).
						Placeholder(T("给 DeepSeek 发送消息…")).
						PlaceholderColor(p.faint).
						FontSize(float32(snap.Settings.FontSize)).
						LineHeight(float32(snap.Settings.LineHeight)).
						LetterSpacing(float32(snap.Settings.LetterSpacing)).
						Lines(1, 8).
						Background(ui.Transparent).Border(0, p.border).
						Padding(9, 9, 2, 9).
						CaretWidth(2).CaretColor(p.accent).
						OnPaste(a.handlePaste(c)).
						OnTextKey(func(k ui.TextKey) bool {
							if a.mentionOpen || a.slashOpen {
								switch k.Key {
								case ui.KeyUp, ui.KeyDown:
									if k.Mods == 0 {
										step := -1
										if k.Key == ui.KeyDown {
											step = 1
										}
										if a.mentionOpen {
											if n := len(a.mentionItems(snap, a.mentionQuery)); n > 0 {
												a.mentionIdx = (clampIdx(a.mentionIdx, n) + step + n) % n
												a.ensureComposerSelectionVisible(a.mentionIdx)
											}
										} else if n := len(a.slashItems(snap, a.slashQuery)); n > 0 {
											a.slashIdx = (clampIdx(a.slashIdx, n) + step + n) % n
											a.ensureComposerSelectionVisible(a.slashIdx)
										}
										a.redraw()
										return true
									}
								case ui.KeyEnter, ui.KeyTab:
									if k.Mods == 0 && a.acceptComposerTrigger(k, snap) {
										return true
									}
								case ui.KeyEscape:
									a.closeComposerTriggerPanel()
									return true
								}
							}
							if k.Key == ui.KeyEnter {
								if k.Mods == ui.Shift {
									return false // Shift+Enter breaks the line
								}
								if k.Mods == 0 || k.Mods == ui.Cmd {
									text := strings.TrimSpace(k.Text())
									if strings.TrimSpace(model.StripToneBlocks(text)) == "" && len(a.attachments) == 0 && len(a.composerChips) == 0 && len(a.mentionRefs) == 0 {
										return true
									}
									// While a reply is streaming, a non-empty input
									// sends the next question immediately (the old
									// answer is interrupted and remains continuable),
									// matching the official client's preempt flow.
									if a.submit(text) {
										k.SetText("")
										a.input = ""
									}
									return true
								}
							}
							if k.Key == ui.KeyEscape && a.svc.Streaming() {
								a.svc.Stop()
								return true
							}
							// Backspace in an empty input pops the last chip: a
							// referenced-session tag first, then a shortcut chip.
							if k.Key == ui.KeyBackspace && k.Mods == 0 && strings.TrimSpace(k.Text()) == "" &&
								(len(a.composerChips) > 0 || len(a.mentionRefs) > 0) {
								if n := len(a.mentionRefs); n > 0 {
									a.mentionRefs = a.mentionRefs[:n-1]
								} else {
									a.composerChips = a.composerChips[:len(a.composerChips)-1]
								}
								a.redraw()
								return true
							}
							if k.Mods == 0 && (k.Key == ui.KeyUp || k.Key == ui.KeyDown) {
								if a.browseHistory(k, snap) {
									return true
								}
							}
							a.inputKickAt = time.Now()
							return false
						})
					// A queued @-mention or /-command insertion is applied through
					// the editor so it lands on the undo stack with the caret after it.
					if a.pendingEdit.set {
						pe := a.pendingEdit
						a.pendingEdit.set = false
						ta.ReplaceText(pe.start, pe.end, pe.insert)
						caret := pe.start + runeLen(pe.insert)
						ta.SetTextSelection(caret, caret)
					}
					// Read the editor's live text (it may be a frame ahead of the
					// bound string) so "@" and "/" always open their panels.
					liveText := ta.TextContent()
					if liveText == "" && a.input != "" {
						liveText = a.input
					}
					if liveText != a.input {
						a.input = liveText
					}
					if _, caret := ta.TextSelection(); a.syncComposerTriggers(liveText, caret) {
						c.After(time.Millisecond)
					}
					// Focus and keystroke springs drive a border-only glow, never
					// a scale/translate transform on the text layer (transforms
					// re-rasterize glyphs and make the whole editor look blurry).
					focusT := float32(0)
					if ta.Focused() {
						focusT = 1
					}
					fb := card.AnimateTo("composer-focus", focusT, motionInputFocus)
					kickT := float32(0)
					if !a.inputKickAt.IsZero() {
						if age := time.Since(a.inputKickAt); age >= 0 && age < 105*time.Millisecond {
							kickT = 1
							c.After(110 * time.Millisecond)
						} else {
							a.inputKickAt = time.Time{}
						}
					}
					kb := card.AnimateTo("composer-kick", kickT, motionInputKick)
					if rendererReduceMotion(c) {
						fb, kb = focusT, 0
					}
					// The tint and border are colour-only springs, so glyphs stay
					// pixel-crisp while every focus and keystroke still lands with
					// an immediate, physical response.
					tintCol := tint
					if fb > 0.001 || kb > 0.001 {
						tintCol = tint.Mix(p.accent, clamp01(fb*0.045+kb*0.025))
					}
					inner.Background(inner.AnimateColor("composer-tint", tintCol, motionInputFocus))
					borderTarget := p.borderStrong
					if card.Hovered() || ta.Focused() {
						borderTarget = p.accent.Alpha(clamp01(0.28 + 0.16*fb + 0.10*kb))
					}
					card.BorderColor(card.AnimateColor("composer-border", borderTarget, motionInputFocus))
					ringT := clamp01(fb*0.75 + kb*0.45)
					if ringT > 0.005 {
						ring := ui.Box(c).Key("composer-ring").Absolute().Left(0).Top(0).Right(0).Bottom(0).
							Radius(21).IgnoreInput(true)
						if p.paper {
							ring.Draw(func(pt *ui.Painter, r ui.Rect) {
								handStrokeFrame(pt, r, 20, 0.85, 0xC05, 1.3, 1.5, p.accent.Alpha(0.55), false)
							})
						} else {
							ring.Border(1.5, p.accent.Alpha(0.24*ringT))
						}
						ring.Opacity(ringT)
					}
					if a.focusInput {
						ta.AutoFocus()
						a.focusInput = false
					}
					ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(0, 4, 0, 4).Children(func() {
						toggleChip(c, p, iconSpark, T("深度思考"), a.shortcutTip(T("深度思考"), "toggle_thinking"), snap.Settings.Thinking, func() { a.svc.ToggleThinking() })
						toggleChip(c, p, iconGlobe, T("联网搜索"), a.shortcutTip(T("联网搜索"), "toggle_web"), snap.Settings.Search, func() { a.svc.ToggleSearch() })
						ui.Spacer(c)
						a.attachButton(c, p)
						a.sendControl(c, p, snap, kb)
					})
				})
			})
			ui.Text(c, T("内容由 AI 生成，请仔细甄别")).
				FontSize(11.5).LetterSpacing(0.1).TextColor(p.faint).AlignSelf(ui.Center)
		})
	})
}

// browseHistory handles Up/Down in the composer: Up from an empty input
// recalls the last user question, repeated Up walks older, Down walks back
// toward the draft. Editing a recalled question ends history browsing so the
// arrows move the caret normally again.
func (a *App) browseHistory(k ui.TextKey, snap service.Snapshot) bool {
	if a.histSession != snap.CurrentID {
		a.histSession = snap.CurrentID
		a.histIndex = -1
		a.histDraft = ""
	}
	var history []string
	for _, m := range snap.Messages {
		if m.Role != model.RoleUser {
			continue
		}
		if txt := strings.TrimSpace(model.StripToneBlocks(m.Text())); txt != "" {
			history = append(history, txt)
		}
	}
	if len(history) == 0 {
		return false
	}
	current := strings.TrimSpace(k.Text())
	if k.Key == ui.KeyUp {
		if a.histIndex < 0 {
			if current != "" {
				return false
			}
			a.histDraft = k.Text()
			a.histIndex = len(history) - 1
		} else {
			if current != history[a.histIndex] {
				// User edited the recalled text: leave it alone.
				a.histIndex = -1
				return false
			}
			if a.histIndex <= 0 {
				return true
			}
			a.histIndex--
		}
		t := history[a.histIndex]
		k.SetText(t)
		a.input = t
		a.redraw()
		return true
	}
	// Down
	if a.histIndex < 0 {
		return false
	}
	if current != history[a.histIndex] {
		a.histIndex = -1
		return false
	}
	if a.histIndex < len(history)-1 {
		a.histIndex++
		t := history[a.histIndex]
		k.SetText(t)
		a.input = t
		a.redraw()
		return true
	}
	t := a.histDraft
	a.histIndex = -1
	a.histDraft = ""
	k.SetText(t)
	a.input = t
	a.focusInput = true
	a.redraw()
	return true
}

// sendControl is one circular button whose icon morphs between the send
// arrow and the stop square (180 ms) as generation starts and stops.
func (a *App) sendControl(c *ui.Context, p palette, snap service.Snapshot, kick float32) {
	empty := strings.TrimSpace(a.input) == "" && len(a.attachments) == 0 && len(a.composerChips) == 0 && len(a.mentionRefs) == 0
	streaming := snap.Streaming
	// While streaming with an empty input the button is Stop. As soon as the
	// user types the next question it becomes an enabled Send arrow again;
	// clicking sends right away and preempts the in-flight answer.
	stopMode := streaming && empty
	enabled := !empty || stopMode

	sendTip := T("发送（Enter）")
	if stopMode {
		sendTip = a.shortcutTip(T("停止生成"), "stop_generation")
	}
	btn := ui.Box(c).Key("send-btn").Size(32, 32).Radius(16).Center().
		Cursor(ui.CursorPointer).Label(pickText(stopMode, T("停止生成"), T("发送"))).
		Tooltip(sendTip).
		OnClick(func() {
			if stopMode {
				a.svc.Stop()
				return
			}
			if a.submit(a.input) {
				a.input = ""
				a.histIndex = -1
				a.histDraft = ""
				a.histSession = ""
			}
		})
	hovered, pressed := btn.Hovered(), btn.Pressed()
	bgTarget := p.accent
	fgTarget := ui.Hex("#ffffff")
	if stopMode {
		bgTarget = p.surfaceHov
		fgTarget = p.text
		if hovered {
			bgTarget = p.surfacePress
		}
	} else if empty {
		bgTarget = p.surfaceHov
		fgTarget = p.faint
	} else if hovered {
		bgTarget = p.accentHover
	}
	bg := btn.AnimateColor("send-bg", bgTarget, motionHover)
	fg := btn.AnimateColor("send-fg", fgTarget, motionHover)
	sc := btn.AnimateTo("send-sc", pressScale(pressed && enabled), motionPress)
	if enabled {
		// A tiny spring pop on the button only (never on the text layer) gives
		// each keystroke a tactile landing without blurring the editor.
		sc *= 1 + 0.055*clamp01(kick)
	}
	morphTarget := float32(0)
	if stopMode {
		morphTarget = 1
	}
	m := btn.AnimateTo("send-morph", morphTarget, motionMorph)
	btn.Background(bg).Scale(sc, sc).Disabled(!enabled)
	a.sendBtnRect = btn.Bounds()

	btn.Children(func() {
		// The two icons cross-morph: the arrow turns out while the stop
		// square scales in, driven by the same 0..1 progress.
		arrow := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center()
		arrow.Opacity(clamp01(1-m*1.5)).Rotate(m*90).Scale(1-0.35*m, 1-0.35*m)
		arrow.Children(func() {
			appIcon(c, iconArrowUp, 17, fg)
		})
		stop := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center()
		stop.Opacity(clamp01(m*1.5-0.25)).Rotate((1-m)*-90).Scale(0.6+0.4*m, 0.6+0.4*m)
		stop.Children(func() {
			appIcon(c, iconStop, 16, fg)
		})
	})
	if p.paper {
		handOutline(btn, p, 16, 0x5D0, handLineNormal)
	}
}

func pickText(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

// scrollToEndButton floats above the composer while the transcript is
// scrolled away from its end; clicking it glides back and resumes following.
func (a *App) scrollToEndButton(c *ui.Context, p palette, snap service.Snapshot) {
	show := false
	if len(snap.Messages) > 0 && a.listSession == snap.CurrentID {
		if _, last := a.list.Visible(); last >= 0 && !a.list.AtEnd() {
			show = true
		}
	}
	btn := ui.Box(c).Key("to-end").Absolute().Right(28).Bottom(148).Size(34, 34).
		Radius(17).Center().Cursor(ui.CursorPointer).Label(T("回到底部")).
		OnClick(func() {
			if show {
				// Glide back to the bottom through the list's own follow glide
				// and resume following new content.
				a.verHoldMsg = ""
				a.list.HoldTail = false
				a.list.FollowEnd = true
				a.list.ScrollToEndAnimated()
				a.redraw()
			}
		})
	t := btn.AnimateTo("show", pickF(show, 1, 0), motionFade)
	hovered := btn.Hovered()
	bgTarget := p.surface
	if hovered {
		bgTarget = p.surfaceHov
	}
	bg := btn.AnimateColor("end-bg", bgTarget, motionHover)
	bd := btn.Border(1, p.borderStrong)
	_ = bd
	if p.paper {
		btn.Background(p.surface)
		handOutline(btn, p, 17, 0xE0D, handLineNormal)
	} else {
		btn.Material(glass.Blur{Radius: 20})
	}
	btn.Opacity(t).Scale(0.86+0.14*t, 0.86+0.14*t).Translate(0, (1-t)*6)
	btn.Disabled(t < 0.5)
	streaming := show && snap.Streaming
	btn.Children(func() {
		inner := ui.Column(c).Fill().Background(bg).Radius(17).Center()
		if streaming {
			inner.Draw(func(pt *ui.Painter, r ui.Rect) {
				// While the answer is still streaming and the reader has
				// scrolled away from the bottom, a restrained accent arc
				// orbits the button until the turn finishes (or they jump
				// back to the bottom). AnimationFrame redraws only while the
				// arc is actually painted: no timer or layout work.
				phase := 0.12
				if !rendererReduceMotion(c) {
					pt.AnimationFrame()
					phase = math.Mod(time.Since(scrollRingClock).Seconds()/1.15, 1)
					if phase < 0 {
						phase += 1
					}
				}
				rad := minFloat32(r.W, r.H)/2 - 1.6
				cx, cy := r.X+r.W/2, r.Y+r.H/2
				const span = 0.62
				steps := 28
				a0 := phase*2*math.Pi - math.Pi/2
				a1 := a0 + span*2*math.Pi
				var arc ui.Path
				arc.MoveTo(cx+float32(math.Cos(a0))*rad, cy+float32(math.Sin(a0))*rad)
				for i := 1; i <= steps; i++ {
					a := a0 + (a1-a0)*float64(i)/float64(steps)
					arc.LineTo(cx+float32(math.Cos(a))*rad, cy+float32(math.Sin(a))*rad)
				}
				pt.StrokePath(&arc, 2.0, p.accent)
			})
		}
		inner.Children(func() {
			appIcon(c, iconArrowDown, 16, p.text)
		})
	})
}

// scrollRingClock anchors the orbiting progress arc on the scroll-to-end
// button so phase stays smooth across frames and repaints.
var scrollRingClock = time.Now()

// fmtTime is a tiny helper kept for diagnostics formatting.
func fmtTime(d time.Duration) string { return fmt.Sprintf("%.1fms", float64(d.Microseconds())/1000) }
