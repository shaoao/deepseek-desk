package appui

import (
	"fmt"
	"strings"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
)

type chatFindMatch struct {
	MsgID  string
	Role   model.Role
	Index  int // index in snap.Messages
	Before string
	Match  string
	After  string
	Count  int
}

// findInMessages searches user and visible assistant text in the current
// transcript, returning one result per matching message with a context snippet.
func findInMessages(msgs []model.Message, query string) []chatFindMatch {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	var out []chatFindMatch
	for i, m := range msgs {
		var text string
		switch m.Role {
		case model.RoleUser:
			text = model.StripToneBlocks(m.Text())
		case model.RoleAssistant:
			text = model.VisibleAssistantText(m.Text(), m.Status == model.StatusStream)
		default:
			continue
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		// Collapse whitespace so snippets stay on one readable line.
		collapsed := strings.Join(strings.Fields(text), " ")
		rs := []rune(collapsed)
		qr := []rune(q)
		if len(qr) == 0 || len(rs) == 0 {
			continue
		}
		count := 0
		first := -1
		for pos := 0; pos+len(qr) <= len(rs); {
			if strings.EqualFold(string(rs[pos:pos+len(qr)]), q) {
				if first < 0 {
					first = pos
				}
				count++
				pos += len(qr)
				continue
			}
			pos++
		}
		if first < 0 {
			continue
		}
		const preN, postN = 34, 58
		start := first - preN
		if start < 0 {
			start = 0
		}
		end := first + len(qr) + postN
		if end > len(rs) {
			end = len(rs)
		}
		before := string(rs[start:first])
		match := string(rs[first : first+len(qr)])
		after := string(rs[first+len(qr) : end])
		if start > 0 {
			before = "…" + before
		}
		if end < len(rs) {
			after += "…"
		}
		out = append(out, chatFindMatch{
			MsgID: m.ID, Role: m.Role, Index: i,
			Before: before, Match: match, After: after, Count: count,
		})
		if len(out) >= 120 {
			break
		}
	}
	return out
}

func (a *App) openFind() {
	if a.settingsOpen {
		a.closeSettings()
	}
	a.closeSearchPanel()
	a.closeUsage()
	a.closeShortcutOverview()
	a.batchExportOpen = false
	a.findOpen = true
	a.findFocus = true
	a.findListHidden = false
	a.findLast = "\x00" // force recompute and jump to first match
	a.redraw()
}

func (a *App) closeFind() {
	if !a.findOpen && a.findQuery == "" {
		return
	}
	a.findOpen = false
	a.findFocus = false
	a.findListHidden = false
	a.findMatches = nil
	a.redraw()
}

// resetFindState clears the in-conversation find session on conversation switches.
func (a *App) resetFindState() {
	a.findOpen = false
	a.findFocus = false
	a.findQuery = ""
	a.findLast = ""
	a.findLastSession = ""
	a.findLastCount = 0
	a.findMatches = nil
	a.findIdx = 0
	a.findListHidden = false
	a.findScroll = ui.ScrollState{}
}

// jumpToMessage scrolls the transcript to a message and flashes it briefly.
func (a *App) jumpToMessage(msgID string) {
	if msgID == "" {
		return
	}
	a.pendingJumpMsg = msgID
	a.flashMsgID = msgID
	a.list.FollowEnd = false
	a.flashToken++
	tok := a.flashToken
	a.redraw()
	time.AfterFunc(1900*time.Millisecond, func() {
		w := a.win
		if w == nil || w.IsDestroyed() {
			return
		}
		w.Update(func() {
			if a.flashToken == tok && a.flashMsgID == msgID {
				a.flashMsgID = ""
				a.redraw()
			}
		})
	})
}

func (a *App) selectFindMatch(idx int) {
	if len(a.findMatches) == 0 {
		return
	}
	if idx < 0 {
		idx = len(a.findMatches) - 1
	}
	if idx >= len(a.findMatches) {
		idx = 0
	}
	a.findIdx = idx
	a.findListHidden = true
	a.jumpToMessage(a.findMatches[idx].MsgID)
}

func (a *App) stepFind(delta int) {
	if len(a.findMatches) == 0 {
		return
	}
	next := a.findIdx + delta
	if next < 0 {
		next = len(a.findMatches) - 1
	}
	if next >= len(a.findMatches) {
		next = 0
	}
	a.selectFindMatch(next)
}

// ensureFindMatches recomputes matches when the query, conversation or last
// message changes. It returns true when the query changed (so the first
// result should be jumped to).
func (a *App) ensureFindMatches(snap service.Snapshot) bool {
	textLen := 0
	if n := len(snap.Messages); n > 0 {
		textLen = len(snap.Messages[n-1].Text())
	}
	sig := len(snap.Messages)*1_000_003 + textLen
	changed := a.findLast != a.findQuery || a.findLastSession != snap.CurrentID || a.findLastCount != sig
	if !changed {
		return false
	}
	queryChanged := a.findLast != a.findQuery || a.findLastSession != snap.CurrentID
	a.findLast = a.findQuery
	a.findLastSession = snap.CurrentID
	a.findLastCount = sig
	a.findMatches = findInMessages(snap.Messages, a.findQuery)
	a.findScroll = ui.ScrollState{}
	if queryChanged {
		a.findIdx = 0
		a.findListHidden = false
		if len(a.findMatches) > 0 {
			a.pendingJumpMsg = a.findMatches[0].MsgID
			a.flashMsgID = a.findMatches[0].MsgID
			a.list.FollowEnd = false
		}
	} else if a.findIdx >= len(a.findMatches) {
		a.findIdx = max(0, len(a.findMatches)-1)
	}
	return queryChanged
}

// renderMessageHighlighted wraps a transcript row with the brief accent
// highlight used after jumping from search or in-chat find.
func (a *App) renderMessageHighlighted(c *ui.Context, p palette, snap service.Snapshot, m model.Message, rowKey int) {
	if a.flashMsgID != m.ID || m.ID == "" {
		a.renderMessageSafe(c, p, snap, m, rowKey)
		return
	}
	wrap := ui.Column(c).FillWidth()
	wrap.Children(func() {
		hl := ui.Box(c).Key(fmt.Sprintf("mflash:%d", rowKey)).Absolute().
			Left(-12).Right(-12).Top(-10).Bottom(-10).Radius(18).
			Background(p.accent.Alpha(0.10)).Border(1, p.accent.Alpha(0.30)).IgnoreInput(true)
		v := float32(1)
		if !rendererReduceMotion(c) {
			v = hl.AnimateTo("in", 1, motionFade)
		}
		hl.Opacity(v)
		a.renderMessageSafe(c, p, snap, m, rowKey)
	})
}

// findOverlay draws the floating ⌘F find bar and result list at the top-right
// of the conversation pane.
func (a *App) findOverlay(c *ui.Context, p palette, snap service.Snapshot) {
	if !a.findOpen {
		return
	}
	if a.shouldShowLogin(snap) || a.settingsOpen || a.searchOpen || a.verifyOpenState() {
		return
	}
	a.ensureFindMatches(snap)
	count := len(a.findMatches)
	cur := 0
	if count > 0 {
		if a.findIdx < 0 || a.findIdx >= count {
			a.findIdx = 0
		}
		cur = a.findIdx + 1
	}
	layer := ui.Column(c).Key("find-layer").Absolute().Right(18).Top(52).Width(440).MaxWidthPercent(86).AlignItems(ui.End)
	layer.Children(func() {
		// Floating macOS find field.
		barWrap := ui.Box(c).Key("find-bar-wrap").FillWidth()
		barWrap.Children(func() {
			bar := ui.Row(c).Key("find-bar").FillWidth().Height(42).Padding(0, 8, 0, 11).Radius(14).
				Background(p.surface).Border(1, p.borderStrong).
				Shadow(0, 10, 28, 0, shadowColor(p, 0.28)).AlignItems(ui.Center).Gap(5)
			if p.paper {
				handOutline(bar, p, 13, 0xF1D, handLineNormal)
			}
			bar.Children(func() {
				appIcon(c, iconSearch, 14, p.accent).Shrink(0)
				inp := ui.TextInputBase(c.Key("find-input"), &a.findQuery).Grow(1).Height(30).
					FontSize(13).TextColor(p.text).Placeholder(T("在对话中查找…")).
					PlaceholderColor(p.faint).CaretWidth(1.5).CaretColor(p.accent).
					Label(T("在对话中查找"))
				if a.findFocus {
					inp.AutoFocus()
					a.findFocus = false
				}
				inp.OnTextKey(func(k ui.TextKey) bool {
					switch k.Key {
					case ui.KeyEscape:
						a.closeFind()
						return true
					case ui.KeyEnter:
						if len(a.findMatches) > 0 {
							if k.Mods&ui.Shift != 0 {
								a.stepFind(-1)
							} else {
								a.stepFind(1)
							}
						}
						return true
					}
					a.findListHidden = false
					return false
				})
				ui.Text(c, fmt.Sprintf("%d / %d", cur, count)).FontSize(11.5).FontWeight(560).
					TextColor(pick(count > 0, p.muted, p.faint)).Shrink(0).MaxLines(1)
				prevIcon := iconArrowUp
				nextIcon := iconArrowDown
				a.findNavButton(c, p, "find-prev", prevIcon, T("上一个结果"), count == 0, func() { a.stepFind(-1) })
				a.findNavButton(c, p, "find-next", nextIcon, T("下一个结果"), count == 0, func() { a.stepFind(1) })
				if strings.TrimSpace(a.findQuery) != "" && count > 0 {
					toggleIcon := iconChevronD
					tip := T("展开结果列表")
					if !a.findListHidden {
						toggleIcon = iconX
						tip = T("收起结果列表")
					}
					a.findNavButton(c, p, "find-list-toggle", toggleIcon, tip, false, func() {
						a.findListHidden = !a.findListHidden
						a.redraw()
					})
				}
				a.findNavButton(c, p, "find-close", iconX, T("关闭查找"), false, func() { a.closeFind() })
			})
		})
		// Result list card.
		if strings.TrimSpace(a.findQuery) != "" && !a.findListHidden {
			ui.Box(c).Height(8)
			card := ui.Column(c).Key("find-results").FillWidth().MaxHeight(310).
				Background(p.surface).Border(1, p.borderStrong).Radius(14).
				Shadow(0, 14, 36, 0, shadowColor(p, 0.26)).Clip()
			if p.paper {
				handOutline(card, p, 13, 0xF1E, handLineNormal)
			}
			card.Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Padding(9, 12, 7, 12).Children(func() {
					ui.Text(c, T("匹配结果")).FontSize(10.5).FontWeight(650).LetterSpacing(0.3).TextColor(p.faint)
					ui.Text(c, fmt.Sprintf(T("%d 条消息"), count)).FontSize(10.5).TextColor(p.faint)
					ui.Spacer(c)
					if count > 0 {
						ui.Text(c, T("点击定位到消息")).FontSize(10.5).TextColor(p.faint)
					}
				})
				if count == 0 {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Padding(12, 14, 14, 14).Children(func() {
						appIcon(c, iconSearch, 13, p.faint)
						ui.Text(c, T("当前对话中没有找到匹配内容")).FontSize(12).TextColor(p.muted)
					})
				} else {
					ui.Scroll(c).Key("find-scroll").FillWidth().MaxHeight(268).TrackScroll(&a.findScroll).Children(func() {
						ui.Column(c).FillWidth().Padding(4, 6, 8, 6).Gap(1).Children(func() {
							for i, m := range a.findMatches {
								i, m := i, m
								selected := i == a.findIdx
								row := ui.Row(c).Key(fmt.Sprintf("find-hit:%d", i)).FillWidth().
									AlignItems(ui.Start).Gap(9).Padding(8, 8, 8, 8).Radius(9).
									Cursor(ui.CursorPointer).Label(T("定位到这条消息")).
									OnClick(func() { a.selectFindMatch(i) })
								bgT := ui.Transparent
								if selected {
									bgT = p.accent.Alpha(0.11)
								} else if row.Hovered() {
									bgT = p.surfaceHov
								}
								row.Background(row.AnimateColor("find-hit-bg", bgT, motionHover))
								row.Children(func() {
									role := T("你")
									badgeBg := p.surfaceHov
									badgeFg := p.muted
									if m.Role == model.RoleAssistant {
										role = "DeepSeek"
										badgeBg = p.accent.Alpha(0.13)
										badgeFg = p.accent
									}
									badge := ui.Row(c).Height(19).Padding(0, 7).Radius(9).Background(badgeBg).
										AlignItems(ui.Center).Shrink(0).Margin(1, 0, 0, 0)
									badge.Children(func() {
										ui.Text(c, role).FontSize(9.5).FontWeight(620).TextColor(badgeFg).MaxLines(1)
									})
									ui.Column(c).Grow(1).Gap(3).Clip().Children(func() {
										snippet := ui.RichText(c,
											ui.Span{Text: m.Before, Size: 12, Weight: 450, Color: p.muted},
											ui.Span{Text: m.Match, Size: 12, Weight: 650, Color: p.text,
												Background: p.accent.Alpha(0.22), Radius: 3, PaddingX: 2},
											ui.Span{Text: m.After, Size: 12, Weight: 450, Color: p.muted},
										).LineHeight(1.45)
										_ = snippet
										if m.Count > 1 {
											ui.Text(c, fmt.Sprintf(T("此消息出现 %d 次"), m.Count)).FontSize(10).TextColor(p.faint)
										}
									})
									appIcon(c, iconChevron, 11, p.faint).Shrink(0).Margin(4, 0, 0, 0)
								})
							}
						})
					})
				}
			})
		}
	})
}

func (a *App) findNavButton(c *ui.Context, p palette, key string, icon *iconDef, tip string, disabled bool, onClick func()) {
	btn := ui.Box(c).Key(key).Size(28, 28).Radius(8).Center().Shrink(0).
		Cursor(ui.CursorPointer).Label(tip).Tooltip(tip).OnClick(onClick)
	if btn.Hovered() && !disabled {
		btn.Background(p.surfaceHov)
	}
	btn.Children(func() {
		fg := p.muted
		if disabled {
			fg = p.border
		}
		appIcon(c, icon, 12, fg)
	})
}
