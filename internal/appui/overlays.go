package appui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"
	"deepmac/internal/transport"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// ---- session "..." menu -----------------------------------------------------

func (a *App) closeSessionMenu() {
	if a.menuSession != "" {
		a.menuSession = ""
		a.redraw()
	}
}

func (a *App) sessionMenuOverlay(c *ui.Context, p palette, snap service.Snapshot) {
	// The layer stays mounted while the menu animates out, so its rows keep
	// their layout instead of vanishing on the frame the menu is dismissed.
	if a.menuAnimSession == "" {
		return
	}
	var sess *model.Session
	for i := range snap.Sessions {
		if snap.Sessions[i].ID == a.menuAnimSession && !snap.Sessions[i].Draft {
			s := snap.Sessions[i]
			sess = &s
			break
		}
	}
	open := a.menuSession != ""
	target := float32(0)
	anim := motionModalOut
	if open && sess != nil {
		target = 1
		anim = motionModalIn
	}
	layer := ui.Box(c).Key("sess-menu-layer").Absolute().Left(0).Top(0).Right(0).Bottom(0)
	layer.IgnoreInput(!open)
	if open {
		layer.OnClick(func() { a.closeSessionMenu() })
	}
	layer.Children(func() {
		top := a.menuRect.Y + a.menuRect.H + 6
		if a.win != nil {
			if _, wh := a.win.Size(); wh > 0 && top+216 > float32(wh) {
				top = float32(wh) - 222
			}
		}
		if top < 8 {
			top = 8
		}
		left := a.menuRect.X + a.menuRect.W - 172
		if left < 8 {
			left = 8
		}
		menu := ui.Column(c).Key("sess-menu").Absolute().Left(left).Top(top).
			Width(172).Background(p.surface).Border(1, p.borderStrong).Radius(12).
			Padding(4, 4, 4, 4).Gap(1).
			Shadow(0, 16, 40, 0, shadowColor(p, 0.45))
		if p.paper {
			handOutline(menu, p, 11, 0x5E55, handLineNormal)
		}
		t := menu.AnimateTo("sess-menu-open", target, anim)
		menu.Opacity(clamp01(t)).Scale(0.93+0.07*t, 0.93+0.07*t).
			Translate(0, (1-t)*-7).IgnoreInput(t < 0.5)
		if t <= 0.002 {
			a.menuAnimSession = ""
			return
		}
		menu.OnClick(func() {})
		if sess == nil {
			return
		}
		menu.Children(func() {
			a.menuRow(c, p, "rename", iconPencil, T("重命名"), false, func() {
				a.closeSessionMenu()
				a.renameID = sess.ID
				a.renameText = sess.Title
				a.renameFocus = true
				a.confirmDelete = ""
				a.redraw()
			})
			pinLabel := T("置顶")
			if sess.Pinned {
				pinLabel = T("取消置顶")
			}
			a.menuRow(c, p, "pin", iconPin, pinLabel, false, func() {
				id, pinned := sess.ID, !sess.Pinned
				a.closeSessionMenu()
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
					defer cancel()
					err := a.svc.SetPinned(ctx, id, pinned)
					win := a.win
					if win == nil || win.IsDestroyed() {
						return
					}
					win.Update(func() {
						if err != nil {
							a.showToast(T("置顶失败：") + shortErr(err))
						} else if pinned {
							a.showToast(T("已置顶对话"))
						} else {
							a.showToast(T("已取消置顶"))
						}
					})
				}()
			})
			a.menuRow(c, p, "share", iconShare, T("分享"), false, func() {
				id := sess.ID
				a.closeSessionMenu()
				a.shareSession(id)
			})
			a.menuRow(c, p, "export", iconDownload, T("导出"), false, func() {
				id := sess.ID
				a.closeSessionMenu()
				a.openExportSheet([]string{id})
			})
			a.menuRow(c, p, "multi", iconMultiSelect, T("多选"), false, func() {
				id := sess.ID
				a.closeSessionMenu()
				a.enterSelectMode(id)
			})
			a.menuRow(c, p, "delete", iconTrash, T("删除"), true, func() {
				a.closeSessionMenu()
				a.deleteTarget = sess.ID
				a.deleteTitle = sess.DisplayTitle()
				a.redraw()
			})
		})
	})
}

func (a *App) menuRow(c *ui.Context, p palette, key string, icon *iconDef, label string, danger bool, onClick func()) {
	row := ui.Row(c).Key("sess-menu-"+key).Height(34).FillWidth().Radius(8).
		AlignItems(ui.Center).Gap(9).Padding(0, 10).
		Cursor(ui.CursorPointer).Label(label).OnClick(onClick)
	hovered := row.Hovered()
	bgTarget := ui.Transparent
	if hovered {
		bgTarget = p.surfaceHov
	}
	bg := row.AnimateColor("mbg", bgTarget, motionHover)
	row.Background(bg)
	row.Children(func() {
		fg := p.text
		if danger {
			fg = p.danger
		} else if !hovered {
			fg = p.muted
		}
		appIcon(c, icon, 14, fg)
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(fg).Grow(1)
	})
}

func (a *App) shareSession(sessionID string) {
	a.showToast(T("正在生成分享链接…"))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		id, err := a.svc.ShareSession(ctx, sessionID)
		win := a.win
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() {
			if err != nil {
				a.showToast(T("分享失败：") + shortErr(err))
				return
			}
			link := "https://chat.deepseek.com/share/" + id
			mygo.Clipboard.WriteText(link)
			a.showToast(T("分享链接已复制到剪贴板"))
		})
	}()
}

// ---- delete confirmation ----------------------------------------------------

func (a *App) deleteConfirmOverlay(c *ui.Context, p palette) {
	batch := len(a.deleteBatch) > 0
	if a.deleteTarget == "" && !batch {
		return
	}
	clear := func() {
		a.deleteTarget = ""
		a.deleteBatch = nil
		a.redraw()
	}
	title := T("删除对话？")
	body := T("将永久删除“") + a.deleteTitle + T("”，该对话生成的分享链接也会失效，此操作不可恢复。")
	confirmLabel := T("删除")
	if batch {
		n := len(a.deleteBatch)
		title = fmt.Sprintf(T("删除 %d 个对话？"), n)
		body = fmt.Sprintf(T("将永久删除选中的 %d 个对话，相关分享链接也会失效，此操作不可恢复。"), n)
		confirmLabel = fmt.Sprintf(T("删除 %d 个"), n)
	}
	layer := ui.Box(c).Key("delete-layer").Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Modal().Center()
	if !p.paper {
		layer.Material(glass.Blur{Radius: 26})
	}
	layer.Background(scrimColorA(p, p.scrimA)).OnClick(clear)
	layer.Children(func() {
		card := ui.Column(c).Key("delete-card").Width(380).MaxWidthPercent(90).
			Background(p.surface).Border(1, p.borderStrong).Radius(18).
			Padding(20, 20, 16, 20).Gap(12).
			Shadow(0, 24, 64, 0, shadowColor(p, 0.45))
		if p.paper {
			handOutlineHatch(card, p, 17, 0xDE1, handLineStrong)
		}
		card.OnClick(func() {})
		card.Children(func() {
			ui.Text(c, title).FontSize(16).FontWeight(640).TextColor(p.text)
			ui.Text(c, body).FontSize(12.5).LineHeight(1.6).TextColor(p.muted)
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Spacer(c)
				pillGhostButton(c, p, T("取消"), clear)
				btn := ui.Row(c).Height(32).Padding(0, 15).Radius(16).Center().
					Cursor(ui.CursorPointer).Label(confirmLabel).OnClick(func() {
					if batch {
						ids := append([]string(nil), a.deleteBatch...)
						a.deleteBatch = nil
						a.deleteTarget = ""
						a.confirmDelete = ""
						for _, id := range ids {
							a.svc.DeleteSession(id)
							a.forgetListSession(id)
						}
						a.exitSelectMode()
						a.redraw()
						return
					}
					id := a.deleteTarget
					a.deleteTarget = ""
					a.confirmDelete = ""
					a.svc.DeleteSession(id)
					a.forgetListSession(id)
					a.redraw()
				})
				bg := btn.AnimateColor("del-confirm-bg", p.danger, motionHover)
				btn.Background(bg)
				btn.Children(func() {
					ui.Text(c, confirmLabel).FontSize(12.5).FontWeight(600).TextColor(ui.Hex("#ffffff"))
				})
			})
		})
	})
}

// ---- full-text search modal -------------------------------------------------

func (a *App) openSearch() {
	a.closeFind()
	a.closeSearchPanel()
	a.closeUsage()
	if a.settingsOpen {
		a.settingsOpen = false
	}
	a.menuSession = ""
	a.renameID = ""
	// Reopening keeps the previous query, results and scroll position.
	a.searchOpen = true
	a.searchFocus = true
	if a.searchQuery != "" && a.searchLast == "" {
		a.searchLast = a.searchQuery
	}
	if a.searchQuery != "" && len(a.searchResults) == 0 && a.searchError == "" && !a.searchLoading {
		// A search that was canceled by closing the modal is re-run on reopen.
		a.searchLast = ""
	}
	a.redraw()
}

func (a *App) closeSearch() {
	if a.searchOpen {
		a.searchOpen = false
		a.searchSeq++
		a.searchLoading = false
		a.searchFocus = false
		a.redraw()
	}
}

func (a *App) beginSearch(q string) {
	a.searchSeq++
	seq := a.searchSeq
	q = strings.TrimSpace(q)
	if q == "" {
		a.searchLoading = false
		a.searchError = ""
		a.searchResults = nil
		return
	}
	a.searchLoading = true
	a.searchError = ""
	time.AfterFunc(1*time.Millisecond, a.redraw)
	time.AfterFunc(180*time.Millisecond, func() {
		a.runSearch(seq, q)
	})
}

func (a *App) runSearch(seq int, q string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	resp, err := a.svc.Search(ctx, q, "")
	win := a.win
	if win == nil || win.IsDestroyed() {
		return
	}
	win.Update(func() {
		if a.searchSeq != seq {
			return
		}
		a.searchLoading = false
		if err != nil {
			a.searchResults = nil
			a.searchError = shortErr(err)
			return
		}
		a.searchError = ""
		a.searchResults = resp.Items
	})
}

func (a *App) openSearchResult(item transport.SearchItem) {
	a.searchOpen = false
	a.searchSeq++
	a.searchFocus = false
	if item.SessionID == "" {
		a.redraw()
		return
	}
	if item.MessageID != "" {
		a.pendingJumpMsg = item.MessageID
		a.flashMsgID = item.MessageID
	}
	snap := a.svc.Snapshot()
	if snap.CurrentID != item.SessionID {
		a.closeHTMLPreviewPanel()
		a.resetTransient()
		a.svc.SelectSession(item.SessionID)
		a.resetInputFocus()
	}
	if item.MessageID != "" {
		msgID := item.MessageID
		time.AfterFunc(1600*time.Millisecond, func() {
			w := a.win
			if w == nil || w.IsDestroyed() {
				return
			}
			w.Update(func() {
				if a.flashMsgID == msgID {
					a.flashMsgID = ""
				}
			})
		})
	}
	a.redraw()
}

func searchPartsForDisplay(parts transport.SearchParts, maxRunes int) transport.SearchParts {
	if maxRunes <= 0 {
		return parts
	}
	total := 0
	out := transport.SearchParts{IsBegin: parts.IsBegin, IsEnd: parts.IsEnd}
	for _, p := range parts.Parts {
		if total >= maxRunes {
			break
		}
		runes := []rune(p.Text)
		if total+len(runes) > maxRunes {
			runes = runes[:maxRunes-total]
		}
		total += len(runes)
		out.Parts = append(out.Parts, transport.SearchPart{Text: string(runes), Highlight: p.Highlight})
	}
	return out
}

func searchSpans(parts transport.SearchParts, base, hi ui.Color, size float32, weight int, maxRunes int) []ui.Span {
	parts = searchPartsForDisplay(parts, maxRunes)
	spans := make([]ui.Span, 0, len(parts.Parts))
	for _, p := range parts.Parts {
		if p.Text == "" {
			continue
		}
		col := base
		w := weight
		if p.Highlight {
			col = hi
			w = 640
		}
		spans = append(spans, ui.Span{Text: p.Text, Size: size, Weight: w, Color: col})
	}
	if len(spans) == 0 {
		spans = append(spans, ui.Span{Text: T("（无文本内容）"), Size: size, Weight: weight, Color: base})
	}
	return spans
}

func formatSearchTime(ts float64) string {
	if ts <= 0 {
		return ""
	}
	if ts > 1e11 {
		ts /= 1000
	}
	t := time.Unix(int64(ts), 0)
	now := time.Now()
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return t.Format("15:04")
	}
	yesterday := now.AddDate(0, 0, -1)
	yy, ym, yd := yesterday.Date()
	if y1 == yy && m1 == ym && d1 == yd {
		return T("昨天")
	}
	if y1 == y2 {
		return t.Format("01-02")
	}
	return t.Format("2006-01-02")
}

func (a *App) searchOverlay(c *ui.Context, p palette, snap service.Snapshot) {
	layer := ui.Box(c).Key("search-overlay").Absolute().Left(0).Top(0).Right(0).Bottom(0)
	target := float32(0)
	anim := motionModalOut
	if a.searchOpen {
		target = 1
		anim = motionModalIn
	}
	t := layer.AnimateTo("search-modal", target, anim)
	layer.IgnoreInput(!a.searchOpen)
	if t <= 0.002 {
		return
	}
	layer.Modal().Center()
	if !p.paper {
		layer.Material(glass.Blur{Radius: 28})
	}
	layer.Background(scrimColorA(p, p.scrimA*t)).
		OnClick(func() {
			if a.searchOpen {
				a.closeSearch()
			}
		})
	layer.Children(func() {
		rows := len(a.searchResults)
		h := float32(118)
		if rows > 0 {
			h += float32(rows) * 68
		}
		if h < 200 {
			h = 200
		}
		if h > 584 {
			h = 584
		}
		panel := ui.Column(c).Key("search-card").Width(680).MaxWidthPercent(92).
			Height(h).MaxHeightPercent(84).Background(p.surface).
			Radius(14).Clip().
			Shadow(0, 24, 64, 0, shadowColor(p, 0.45*t)).
			Opacity(clamp01((t - 0.12) / 0.88))
		if p.paper {
			handOutline(panel, p, 14, 0x5EA0, handLineStrong)
		} else {
			panel.Border(1, p.borderStrong)
		}
		sc := 0.97 + 0.03*t
		panel.Scale(sc, sc)
		panel.OnClick(func() {})
		panel.Children(func() {
			// Search input header: the field spans the same width as the
			// results below (equal 12pt insets on both sides).
			ui.Row(c).Height(58).FillWidth().AlignItems(ui.Center).
				Padding(0, 12, 0, 12).Children(func() {
				field := ui.Row(c).Key("search-field").Grow(1).Height(38).
					AlignItems(ui.Center).Gap(8).Padding(0, 10, 0, 10).
					Radius(10)
				if p.paper {
					handOutline(field, p, 10, 0x5EA1, handLineSoft)
				} else {
					field.Border(1, p.border)
				}
				field.Children(func() {
					appIcon(c, iconSearch, 16, p.muted).Shrink(0)
					input := ui.TextInputBase(c, &a.searchQuery).Grow(1).Height(26).
						FontSize(15.5).TextColor(p.text).Placeholder(T("搜索全部对话")).
						PlaceholderColor(p.faint).CaretWidth(2).CaretColor(p.accent)
					if a.searchFocus {
						input.AutoFocus()
						a.searchFocus = false
					}
					input.OnTextKey(func(k ui.TextKey) bool {
						if k.Key == ui.KeyEscape {
							a.closeSearch()
							return true
						}
						if k.Key == ui.KeyEnter && len(a.searchResults) > 0 {
							a.openSearchResult(a.searchResults[0])
							return true
						}
						a.searchKickAt = time.Now()
						return false
					})
					if a.searchQuery != "" {
						clr := ui.Row(c).Height(22).Padding(0, 7).Radius(6).AlignItems(ui.Center).
							Cursor(ui.CursorPointer).Label(T("清除搜索")).OnClick(func() {
							a.searchQuery = ""
							a.searchLast = ""
							a.searchKickAt = time.Now()
							a.beginSearch("")
							a.redraw()
						})
						bg := clr.AnimateColor("clr-bg", pick(clr.Hovered(), p.surfaceHov, ui.Transparent), motionHover)
						clr.Background(bg)
						clr.Children(func() {
							ui.Text(c, T("清除")).FontSize(11.5).TextColor(p.muted)
						})
					}
					// No focus highlight or ring here: the field only carries
					// the same quiet keystroke spring as the composer, so
					// typing gets identical feedback without a second glow.
					kickT := float32(0)
					if !a.searchKickAt.IsZero() {
						if age := time.Since(a.searchKickAt); age >= 0 && age < 105*time.Millisecond {
							kickT = 1
							c.After(110 * time.Millisecond)
						} else {
							a.searchKickAt = time.Time{}
						}
					}
					kb := field.AnimateTo("search-kick", kickT, motionInputKick)
					if rendererReduceMotion(c) {
						kb = 0
					}
					tintCol := p.bg
					if kb > 0.001 {
						tintCol = p.bg.Mix(p.accent, clamp01(kb*0.025))
					}
					field.Background(field.AnimateColor("search-tint", tintCol, motionInputFocus))
					if !p.paper {
						borderTarget := p.border
						if field.Hovered() || kb > 0.001 {
							borderTarget = p.accent.Alpha(clamp01(0.28 + 0.10*kb))
						}
						field.BorderColor(field.AnimateColor("search-border", borderTarget, motionInputFocus))
					}
					iconButton(c, p, iconX, 26, T("关闭搜索"), func() { a.closeSearch() })
				})
			})
			if p.paper {
				handRule(c, p, 0x5EA2)
			} else {
				ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			}
			// Trigger a debounced query when the input text changes.
			if a.searchOpen && a.searchQuery != a.searchLast {
				a.searchLast = a.searchQuery
				a.beginSearch(a.searchQuery)
			}
			if a.searchLoading {
				ui.Row(c).Grow(1).FillWidth().Center().Gap(8).Children(func() {
					spinner(c, p, 15)
					ui.Text(c, T("正在搜索全部对话…")).FontSize(12.5).TextColor(p.muted)
				})
				return
			}
			if a.searchError != "" {
				ui.Column(c).Grow(1).FillWidth().Center().Gap(6).Children(func() {
					ui.Text(c, T("搜索失败")).FontSize(13).FontWeight(560).TextColor(p.text)
					ui.Text(c, a.searchError).FontSize(12).TextColor(p.muted)
				})
				return
			}
			if strings.TrimSpace(a.searchQuery) == "" {
				ui.Column(c).Grow(1).FillWidth().Center().Gap(5).Children(func() {
					ui.Text(c, T("搜索全部对话")).FontSize(13).FontWeight(560).TextColor(p.muted)
					ui.Text(c, T("输入关键词查找对话标题与消息内容，支持实时高亮")).FontSize(11.5).TextColor(p.faint)
				})
				return
			}
			if len(a.searchResults) == 0 {
				ui.Column(c).Grow(1).FillWidth().Center().Gap(5).Children(func() {
					ui.Text(c, T("未找到相关内容")).FontSize(13).FontWeight(560).TextColor(p.text)
					ui.Text(c, T("换个关键词试试，支持搜索全部历史消息")).FontSize(11.5).TextColor(p.faint)
				})
				return
			}
			ui.Scroll(c).Key("search-results-scroll").Grow(1).FillWidth().
				TrackScroll(&a.searchScroll).Children(func() {
				ui.Column(c).FillWidth().Padding(6, 12, 12, 12).Gap(2).Children(func() {
					for i := range a.searchResults {
						a.searchResultRow(c, p, snap, i, a.searchResults[i])
					}
				})
			})
		})
	})
}

func (a *App) searchResultRow(c *ui.Context, p palette, snap service.Snapshot, idx int, item transport.SearchItem) {
	delay := time.Duration(idx) * 22 * time.Millisecond
	if idx > 8 {
		delay = 8 * 22 * time.Millisecond
	}
	row := ui.Column(c).Key(fmt.Sprintf("search-row-%d-%s", idx, item.ID)).FillWidth().
		Transition(ui.ElementTransition{
			Animation: &ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.EaseOut, Delay: delay},
			Enter:     &ui.Motion{Y: 10, Opacity: 0, Scale: 0.985},
			Position:  true,
		}).
		Padding(10, 10, 10, 10).Radius(12).Gap(3).
		Cursor(ui.CursorPointer).Label(T("打开搜索结果")).OnClick(func() {
		a.openSearchResult(item)
	})
	hovered := row.Hovered()
	bgTarget := ui.Transparent
	if hovered {
		bgTarget = p.hoverRow
	}
	bg := row.AnimateColor("srow-bg", bgTarget, motionHover)
	row.Background(bg)
	row.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			icon := iconChat
			if item.Type == "message" && item.MessageRole == "USER" {
				icon = iconUser
			}
			circle := ui.Box(c).Size(34, 34).Radius(17).Center().Background(p.surfaceHov)
			circle.Children(func() {
				appIcon(c, icon, 16, p.muted)
				if item.Type == "message" && item.MessageRole == "USER" {
					badge := ui.Box(c).Absolute().Right(-3).Bottom(-3).Size(17, 17).
						Radius(8.5).Background(p.surface).Center().Clip()
					badge.Children(func() {
						if src := a.avatarSource(snap.User.AvatarURL); src != nil {
							ui.Image(c, src).Size(15, 15).Fit(ui.Cover).Radius(7.5)
						} else {
							ui.Box(c).Size(15, 15).Radius(7.5).Background(p.accent).Center().Children(func() {
								appIcon(c, iconUser, 9, ui.Hex("#ffffff"))
							})
						}
					})
				}
			})
			ui.Column(c).Grow(1).Gap(3).Clip().Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					titleSpans := searchSpans(item.SessionTitle, p.text, p.accent, 14, 600, 120)
					ui.RichText(c, titleSpans...).Grow(1).MaxLines(1)
					if ts := formatSearchTime(item.Timestamp); ts != "" {
						ui.Text(c, ts).FontSize(11.5).TextColor(p.faint)
					}
				})
				subtitle := ""
				if item.Type == "sessionTitle" {
					subtitle = T("对话标题匹配")
				} else if len(item.Files) > 0 && item.Content.Text() == "" {
					names := make([]string, 0, len(item.Files))
					for _, f := range item.Files {
						if n := strings.TrimSpace(f.FileName.Text()); n != "" {
							names = append(names, n)
						}
					}
					if len(names) > 0 {
						subtitle = T("附件：") + strings.Join(names, "、")
					}
				}
				if subtitle != "" {
					ui.Text(c, subtitle).FontSize(12).TextColor(p.muted).MaxLines(1)
				} else if len(item.Content.Parts) > 0 {
					spans := searchSpans(item.Content, p.muted, p.accent, 12.5, 450, 300)
					if item.IsThink {
						spans = append([]ui.Span{{Text: T("思考："), Size: 12.5, Weight: 520, Color: p.faint}}, spans...)
					}
					ui.RichText(c, spans...).MaxLines(2).LineHeight(1.5)
				}
			})
		})
	})
}

// OpenSearchPreviewDev fills the search modal with representative results for
// offline UI previews.
func (a *App) OpenSearchPreviewDev() {
	now := float64(time.Now().Unix())
	a.searchOpen = true
	a.searchQuery = T("英语")
	a.searchLast = T("英语")
	a.searchResults = []transport.SearchItem{
		{
			Type: "message", ID: "s1-m1", SessionID: "s-math", MessageID: "m1",
			MessageRole: "USER", Timestamp: now - 120,
			SessionTitle: transport.SearchParts{Parts: []transport.SearchPart{{Text: T("英语语法口诀与学习计划")}}},
			Content: transport.SearchParts{Parts: []transport.SearchPart{
				{Text: T("有没有好记的")}, {Text: T("英语"), Highlight: true}, {Text: T("语法口诀？比如时态和从句的口诀。")},
			}},
		},
		{
			Type: "message", ID: "s2-m3", SessionID: "s-search", MessageID: "q2",
			MessageRole: "ASSISTANT", Timestamp: now - 3600,
			SessionTitle: transport.SearchParts{Parts: []transport.SearchPart{{Text: T("今天的学习笔记")}}},
			Content: transport.SearchParts{Parts: []transport.SearchPart{
				{Text: T("可以按场景整理")}, {Text: T("英语"), Highlight: true}, {Text: T("常用表达，并配合每天十分钟的听力练习。")},
			}},
		},
		{
			Type: "sessionTitle", ID: "session-title-s3", SessionID: "s-code", Timestamp: now - 90000,
			SessionTitle: transport.SearchParts{Parts: []transport.SearchPart{{Text: T("用 ")}, {Text: T("英语"), Highlight: true}, {Text: T("注释写一个 LRU 缓存")}}},
		},
		{
			Type: "message", ID: "s4-m8", SessionID: "s-long", MessageID: "m8",
			MessageRole: "USER", Timestamp: now - 86400*2,
			SessionTitle: transport.SearchParts{Parts: []transport.SearchPart{{Text: T("旅行计划")}}},
			Content: transport.SearchParts{Parts: []transport.SearchPart{
				{Text: T("去英国旅行需要准备哪些")}, {Text: T("英语"), Highlight: true}, {Text: T("常用句子？")},
			}},
		},
	}
}
