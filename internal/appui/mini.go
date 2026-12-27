package appui

import (
	"log"
	"math"
	"runtime/debug"
	"strings"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo"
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
	a.miniMode = true
	a.miniPinned = true
	a.miniList = ui.ListState{FollowEnd: true}
	a.miniListSession = ""
	a.miniNotice = ""
	a.miniFocus = true
	// A soft fade in the window background while the frame morphs keeps the
	// content swap from feeling abrupt.
	w.SetMinimumSize(340, 430)
	w.SetAlwaysOnTop(true)
	a.redraw()
	a.morphWindowBounds(from, target, 300*time.Millisecond, func() {
		w.SetMinimumSize(340, 430)
		w.SetAlwaysOnTop(a.miniPinned)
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
	a.miniMode = false
	a.miniPinned = false
	w.SetAlwaysOnTop(false)
	a.redraw()
	a.morphWindowBounds(from, target, 320*time.Millisecond, func() {
		w.SetMinimumSize(780, 560)
		w.SetAlwaysOnTop(false)
		a.redraw()
	})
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

// morphWindowBounds animates the window frame with an ease-out cubic curve at
// ~144 Hz, updating only bounds on the main thread. A generation counter makes
// a new morph (e.g. restoring mid-shrink) cancel the previous one cleanly.
func (a *App) morphWindowBounds(from, to mygo.Rectangle, duration time.Duration, done func()) {
	gen := a.miniMorphGen.Add(1)
	if duration <= 0 {
		mygo.RunOnMain(func() {
			if a.miniMorphGen.Load() != gen {
				return
			}
			if w := a.win; w != nil && !w.IsDestroyed() {
				w.SetBounds(to)
			}
			if done != nil {
				done()
			}
		})
		return
	}
	start := time.Now()
	go func() {
		ticker := time.NewTicker(7 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			t := float64(time.Since(start)) / float64(duration)
			if t > 1 {
				t = 1
			}
			e := 1 - math.Pow(1-t, 3)
			r := mygo.Rectangle{
				X:      from.X + int(math.Round(float64(to.X-from.X)*e)),
				Y:      from.Y + int(math.Round(float64(to.Y-from.Y)*e)),
				Width:  from.Width + int(math.Round(float64(to.Width-from.Width)*e)),
				Height: from.Height + int(math.Round(float64(to.Height-from.Height)*e)),
			}
			last := t >= 1
			mygo.RunOnMain(func() {
				if a.miniMorphGen.Load() != gen {
					return
				}
				if w := a.win; w != nil && !w.IsDestroyed() {
					if last {
						w.SetBounds(to)
					} else {
						w.SetBounds(r)
					}
				}
				if last && done != nil {
					done()
				}
			})
			if last {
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
	text := strings.TrimSpace(a.miniInput)
	if text == "" {
		return
	}
	if !a.svc.Send(text) {
		a.miniNotice = T("发送失败，请先在主窗口登录并确认连接正常")
		a.redraw()
		return
	}
	a.miniInput = ""
	a.miniNotice = ""
	a.miniFocus = true
	a.miniList.FollowEnd = true
	a.redraw()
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
	sysDark := c.Theme() != nil && c.Theme().Dark
	dark := sysDark
	switch snap.Settings.Theme {
	case model.ThemeDark:
		dark = true
	case model.ThemeLight:
		dark = false
	}
	di := 0
	if dark {
		di = 1
	}
	a.themes[di].Font = snap.Settings.FontFamily
	c.SetTheme(a.themes[di])
	a.syncMarkdownThemes(dark, snap.Settings)
	p := a.pals[di]
	p.uiFont = snap.Settings.FontFamily
	p.codeFont = snap.Settings.CodeFont
	p.accent = accentFor(snap.Settings.Accent, dark)
	p.accentHover = accentHoverFor(snap.Settings.Accent, dark)
	p.accentInk = accentInkFor(p.accent)
	p.userBubble = p.accent.Alpha(0.15)

	if a.miniListSession != snap.CurrentID {
		a.miniListSession = snap.CurrentID
		a.miniList = ui.ListState{FollowEnd: true}
		a.miniNotice = ""
	}
	a.miniList.FollowEnd = true

	// Filter to visible turns for a clean reading view.
	var rows []model.Message
	for _, m := range snap.Messages {
		switch m.Role {
		case model.RoleUser:
			if strings.TrimSpace(model.StripToneBlocks(m.Text())) != "" {
				rows = append(rows, m)
			}
		case model.RoleAssistant:
			if strings.TrimSpace(model.VisibleAssistantText(m.Text(), m.Status == model.StatusStream)) != "" {
				rows = append(rows, m)
			}
		}
	}

	root := ui.Column(c).Key("mini-root").Fill().Background(p.bg)
	if !a.bootPaint {
		root.Transition(ui.ElementTransition{
			Animation:    &motionMini,
			Enter:        &ui.Motion{Opacity: 0},
			ExitDuration: -1,
		})
	}
	root.Children(func() {
		// Header: custom drag strip with room for the traffic lights, title,
		// and three quiet actions on the right.
		header := ui.Column(c).Key("mini-head").FillWidth().DragWindow().
			Padding(10, 10, 8, 12).Gap(7).Background(p.sidebarSolid)
		header.Children(func() {
			ui.Row(c).FillWidth().Height(30).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Box(c).Width(64).Shrink(0)
				ui.Column(c).Grow(1).Gap(1).Clip().Children(func() {
					ui.Text(c, miniSessionTitle(snap)).FontSize(13).FontWeight(650).LetterSpacing(-0.15).
						TextColor(p.text).MaxLines(1)
					subTitle := T("迷你阅读")
					if a.miniPinned {
						subTitle += " · " + T("置顶")
					}
					ui.Text(c, subTitle).FontSize(10).FontWeight(500).
						TextColor(p.faint).MaxLines(1)
				})
				// Pin toggle: drop shadow-free accent tile when pinned.
				pin := ui.Box(c).Key("mini-pin").Size(28, 28).Radius(9).Center().
					Border(1, p.hairline).
					Cursor(ui.CursorPointer).Tooltip(pickText(a.miniPinned, T("取消置顶"), T("窗口置顶"))).
					Label(pickText(a.miniPinned, T("取消置顶"), T("窗口置顶"))).OnClick(func() {
					a.miniPinned = !a.miniPinned
					if w := a.win; w != nil && !w.IsDestroyed() {
						w.SetAlwaysOnTop(a.miniPinned)
					}
					a.redraw()
				})
				pinBg := p.surface
				if a.miniPinned {
					pinBg = p.accent.Alpha(0.14)
				} else if pin.Hovered() {
					pinBg = p.surfaceHov
				}
				pin.Background(pin.AnimateColor("mini-pin-bg", pinBg, motionHover))
				if a.miniPinned {
					pin.BorderColor(p.accent.Alpha(0.28))
				} else if pin.Hovered() {
					pin.BorderColor(p.borderStrong)
				}
				pin.Children(func() {
					ic := iconPin
					if a.miniPinned {
						ic = iconPinFill
					}
					ui.Icon(c, ic).Size(14, 14).TextColor(pick(a.miniPinned, p.accent, p.muted))
				})
				expand := ui.Box(c).Key("mini-expand").Size(28, 28).Radius(9).Center().
					Cursor(ui.CursorPointer).Tooltip(T("恢复主窗口（Esc）")).Label(T("恢复主窗口（Esc）")).
					OnClick(func() { a.focusMainFromMini() })
				if expand.Hovered() {
					expand.Background(p.surfaceHov)
				}
				expand.Children(func() {
					ui.Icon(c, iconExpand).Size(12, 12).TextColor(p.muted)
				})
			})
			// Subtle streaming/status line.
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Padding(0, 2).Children(func() {
				if snap.Streaming {
					ui.Box(c).Size(5, 5).Radius(2.5).Background(p.accent)
					ui.Text(c, T("正在生成…")).FontSize(10.5).FontWeight(520).TextColor(p.accent)
				} else {
					ui.Text(c, miniSessionTitle(snap)).FontSize(10.5).TextColor(p.faint).MaxLines(1)
				}
			})
		})
		ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		body := ui.Column(c).Key("mini-body").FillWidth().Grow(1).Clip()
		body.Children(func() {
			if len(rows) == 0 {
				a.miniEmptyState(c, p, snap)
			} else {
				ui.List(c, &a.miniList, len(rows), func(i int) {
					m := rows[i]
					ui.Column(c).Key("mini-row:"+m.ID).WidthPercent(100).
						Padding(0, 16).Children(func() {
						if m.Role == model.RoleUser {
							ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
								ui.Column(c).MaxWidthPercent(84).Padding(8, 11, 8, 11).
									Radius(14).Background(p.userBubble).Children(func() {
									ui.Text(c, model.StripToneBlocks(m.Text())).FontSize(12.5).LineHeight(1.55).
										TextColor(p.text)
								})
							})
						} else {
							ui.Column(c).FillWidth().Gap(6).Children(func() {
								ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
									ui.Box(c).Size(5, 5).Radius(2.5).Background(p.accent)
									ui.Text(c, T("DeepSeek")).FontSize(10.5).FontWeight(620).TextColor(p.muted)
									if m.Status == model.StatusStream {
										ui.Text(c, T("生成中")).FontSize(10).TextColor(p.accent)
									}
								})
								raw := model.VisibleAssistantText(m.Text(), m.Status == model.StatusStream)
								a.mdRefMsg = m
								a.mdCtx = c
								md := markdown.View(c, a.refSource(m.ID, raw), &a.md)
								if ls := float32(snap.Settings.LetterSpacing); ls != 0 {
									md.LetterSpacing(ls)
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
		})
		// Composer footer.
		ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		footer := ui.Column(c).Key("mini-foot").FillWidth().Padding(9, 12, 10, 12).Gap(6).
			Background(p.bg)
		footer.Children(func() {
			if a.miniNotice != "" {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Padding(0, 2).Children(func() {
					ui.Icon(c, iconAlert).Size(11, 11).TextColor(p.danger).Shrink(0)
					ui.Text(c, a.miniNotice).FontSize(10.5).LineHeight(1.35).TextColor(p.danger).Grow(1)
				})
			}
			box := ui.Row(c).FillWidth().MinHeight(36).Padding(0, 6, 0, 11).Radius(18).
				Background(p.surface).Border(1, p.hairline).AlignItems(ui.Center).Gap(6)
			box.Children(func() {
				inp := ui.TextInputBase(c.Key("mini-input:"+snap.CurrentID), &a.miniInput).Grow(1).
					Height(28).FontSize(12.5).TextColor(p.text).
					Placeholder(T("继续提问…")).PlaceholderColor(p.faint).
					CaretWidth(1.4).CaretColor(p.accent)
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
					return false
				})
				canSend := strings.TrimSpace(a.miniInput) != ""
				send := ui.Box(c).Key("mini-send").Size(26, 26).Radius(13).Center().Shrink(0).
					Cursor(ui.CursorPointer).Label(T("发送")).Tooltip(T("发送")).OnClick(func() { a.submitMini() })
				sendBg := p.surfaceHov
				if canSend {
					sendBg = p.accent
				}
				send.Background(send.AnimateColor("mini-send-bg", sendBg, motionHover))
				send.Children(func() {
					fg := p.faint
					if canSend {
						fg = p.accentInk
					}
					ui.Icon(c, iconArrowUp).Size(13, 13).TextColor(fg)
				})
			})
		})
	})
}

func (a *App) miniEmptyState(c *ui.Context, p palette, snap service.Snapshot) {
	ui.Column(c).Fill().Center().Gap(10).Padding(28, 24).Children(func() {
		tile := ui.Box(c).Size(48, 48).Radius(15).Background(p.accent.Alpha(0.12)).Center()
		tile.Children(func() { ui.Icon(c, iconMini).Size(22, 22).TextColor(p.accent) })
		ui.Text(c, T("迷你阅读")).FontSize(15).FontWeight(650).TextColor(p.text)
		ui.Text(c, T("这里会实时显示当前对话的回答，边看资料边提问，窗口始终置顶。")).
			FontSize(11.5).LineHeight(1.55).TextColor(p.muted).TextAlign(ui.Center)
		if snap.Auth.Status != model.AuthAuthenticated {
			ui.Text(c, T("登录后即可在这里继续对话")).FontSize(11).TextColor(p.faint)
		}
	})
}
