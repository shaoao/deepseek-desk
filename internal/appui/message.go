package appui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// renderMessage draws one user or assistant turn. rowKey is its index in the
// transcript; element keys are derived from it so streaming rekeys
// (local id → server id) never restart row enter animations.
func (a *App) renderMessage(c *ui.Context, p palette, snap service.Snapshot, m model.Message, rowKey int) {
	if m.Role == model.RoleUser {
		a.renderUser(c, p, snap, m, rowKey)
		return
	}
	a.renderAssistant(c, p, snap, m, rowKey)
}

func (a *App) renderUser(c *ui.Context, p palette, snap service.Snapshot, m model.Message, rowKey int) {
	if a.editID == m.ID && m.ID != "" {
		a.renderUserEditor(c, p, snap, m, rowKey)
		return
	}
	text := m.Text()
	files := messageFiles(m)
	if text == "" && len(files) == 0 {
		return
	}
	ui.Column(c).Key(fmt.Sprintf("u-%d", rowKey)).FillWidth().AlignItems(ui.End).Gap(2).Children(func() {
		row := ui.Row(c).Key(fmt.Sprintf("urow-%d", rowKey)).Transition(ui.ElementTransition{
			Animation: &motionSend,
			Enter:     &ui.Motion{Y: 10, Opacity: 0},
			Position:  true,
		}).FillWidth().Justify(ui.End)
		row.Children(func() {
			bubble := ui.Column(c).MaxWidth(560).Background(p.userBubble).Radius(18).
				Padding(10, 14).Gap(8)
			bubble.Children(func() {
				if len(files) > 0 {
					a.renderFiles(c, p, m)
				}
				if text != "" {
					st := snap.Settings
					ui.Text(c, text).FontSize(float32(st.FontSize)).LineHeight(float32(st.LineHeight)).
						LetterSpacing(float32(st.LetterSpacing)).TextColor(p.text).Selectable()
				}
			})
		})
		// Quiet actions under the user bubble: copy and edit.
		ui.Row(c).Gap(1).AlignItems(ui.Center).Padding(0, 4, 2, 0).Children(func() {
			copied := a.copiedID == m.ID && m.ID != ""
			a.actionButton(c, p, actionOpts{
				key: fmt.Sprintf("ucopy-%d", rowKey), icon: pickIcon(copied, iconCheck, iconCopy),
				active: copied, tip: pickText(copied, "已复制", "复制"),
				onClick: func() { a.copyMessage(m) },
			})
			canEdit := m.ID != "" && !isLocalMessage(m.ID) && !m.BanEdit && !snap.Streaming
			a.actionButton(c, p, actionOpts{
				key:      fmt.Sprintf("uedit-%d", rowKey),
				icon:     iconPencil,
				tip:      "编辑消息",
				disabled: !canEdit,
				onClick:  func() { a.startEdit(m) },
			})
		})
	})
}

// renderUserEditor shows the inline edit box for a user message: a bordered
// card with the original text, cancel and send buttons. Enter sends,
// Shift+Enter inserts a newline, Esc cancels.
func (a *App) renderUserEditor(c *ui.Context, p palette, snap service.Snapshot, m model.Message, rowKey int) {
	box := ui.Column(c).Key(fmt.Sprintf("ueditor-%d", rowKey)).MaxWidth(680).FillWidth().
		Background(p.surface).Border(1, p.accent).Radius(18).
		Padding(8, 10, 8, 10).Gap(2)
	box.Children(func() {
		a.attachmentsRow(c, p)
		ta := ui.TextArea(c, &a.editText).
			Label("编辑消息").
			FontSize(float32(snap.Settings.FontSize)).LineHeight(float32(snap.Settings.LineHeight)).Lines(1, 10).
			Background(ui.Transparent).Border(0, p.border).
			Padding(6, 6, 2, 6).
			OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEnter {
					if k.Mods == ui.Shift {
						return false // newline
					}
					if k.Mods == 0 || k.Mods == ui.Cmd {
						a.submitEditText(snap, m, strings.TrimSpace(k.Text()))
						return true
					}
				}
				if k.Key == ui.KeyEscape {
					a.cancelEdit()
					return true
				}
				return false
			})
		if a.editFocus {
			ta.AutoFocus()
			a.editFocus = false
		}
		ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(0, 2, 0, 2).Children(func() {
			ui.Spacer(c)
			a.attachButton(c, p)
			pillGhostButton(c, p, "取消", func() { a.cancelEdit() })
			primaryButton(c, p, "发送", func() {
				a.submitEditText(snap, m, strings.TrimSpace(a.editText))
			})
		})
	})
}

func (a *App) submitEditText(snap service.Snapshot, m model.Message, text string) {
	if text == "" && len(a.attachments) == 0 {
		return
	}
	if snap.Streaming {
		a.showToast("正在生成回复，请稍候再编辑")
		return
	}
	atts, ok := a.readyAttachments()
	if !ok {
		a.showToast("附件仍在上传或上传失败，请稍候再发送")
		return
	}
	if !a.svc.EditMessage(snap.CurrentID, m.ID, text, atts) {
		a.showToast("发送编辑失败，请稍后重试")
		return
	}
	if len(atts) > 0 {
		for _, att := range a.attachments {
			if att.Preview != nil && att.FileID != "" {
				a.previews[att.FileID] = att.Preview
			}
		}
		a.attachments = nil
	}
	a.editID = ""
	a.editText = ""
	a.editFocus = false
	a.redraw()
}

func (a *App) renderAssistant(c *ui.Context, p palette, snap service.Snapshot, m model.Message, rowKey int) {
	trace := hasTrace(m)
	raw := m.Text()
	hasText := hasVisibleText(raw)
	live := m.Status == model.StatusStream
	ls := float32(snap.Settings.LetterSpacing)

	ui.Row(c).Key(fmt.Sprintf("arow-%d", rowKey)).FillWidth().Justify(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MaxWidth(760).Gap(9).Children(func() {
			// Quiet identity row + top-right copy action.
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				badge := ui.Box(c).Size(20, 20).Radius(10).Background(p.surfaceHov).Center()
				badge.Children(func() {
					ui.Icon(c, iconSpark).Size(11, 11).TextColor(p.muted)
				})
				ui.Text(c, "DeepSeek").FontSize(12).FontWeight(600).LetterSpacing(0.1).TextColor(p.muted)
				ui.Spacer(c)
				if hasText || trace {
					copied := a.copiedID == m.ID && m.ID != ""
					a.actionButton(c, p, actionOpts{
						key: fmt.Sprintf("acopy-%d", rowKey), icon: pickIcon(copied, iconCheck, iconCopy),
						active: copied, tip: pickText(copied, "已复制", "复制回答"),
						onClick: func() { a.copyMessage(m) },
					})
				}
			})

			if trace {
				a.renderTrace(c, p, m, live, hasText)
			}
			if hasText {
				a.mdRefMsg = m
				a.mdCtx = c
				if live {
					src := trimPartialRef(streamingSafeSource(raw))
					md := markdown.Stream(c, a.refSource(m.ID, src), &a.md)
					if ls != 0 {
						md.LetterSpacing(ls)
					}
				} else if a.isSpeaking(m.ID) || (a.readDemoMsg == m.ID && !a.readDemoAt.IsZero()) {
					a.renderReadingAnswer(c, p, m, ls)
				} else {
					md := markdown.View(c, a.refSource(m.ID, raw), &a.md)
					if ls != 0 {
						md.LetterSpacing(ls)
					}
				}
			} else if live {
				ui.Row(c).Key("waiting").Transition(ui.ElementTransition{
					Duration: 180 * time.Millisecond, Ease: ui.EaseOut,
					Enter: &ui.Motion{Opacity: 0},
					Exit:  &ui.Motion{Opacity: 0},
				}).Gap(9).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						for i := 0; i < 3; i++ {
							breathingDot(c, p, 5, 5, time.Duration(i)*150*time.Millisecond, p.muted)
						}
					})
					label := "正在思考"
					if trace {
						label = "正在组织回答"
					}
					ui.Text(c, label).FontSize(12.5).LetterSpacing(0.1).TextColor(p.muted)
				})
			}
			if live && hasText {
				// Caret under the streaming answer; no animated size so the
				// list never reflows back and forth while tokens arrive.
				ui.Row(c).Height(12).AlignItems(ui.Center).Children(func() {
					breathingDot(c, p, 2.5, 12, 0, p.text)
				})
			}

			switch m.Status {
			case model.StatusError:
				if m.Error != "" {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconAlert).Size(14, 14).TextColor(p.danger)
						ui.Text(c, m.Error).FontSize(12.5).LineHeight(1.5).TextColor(p.danger).Selectable()
					})
				}
			case model.StatusStopped:
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconStop).Size(10, 10).TextColor(p.faint)
					ui.Text(c, "已停止生成").FontSize(12).TextColor(p.muted)
				})
			case model.StatusTimeout:
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconAlert).Size(13, 13).TextColor(p.warn)
					ui.Text(c, "生成超时，请重试").FontSize(12).TextColor(p.warn)
				})
			case model.StatusFiltered:
				ui.Text(c, "内容被安全策略过滤").FontSize(12).TextColor(p.muted)
			}

			if snap.Settings.ShowStats && (live || hasText || trace) {
				a.renderStats(c, p, snap, m, live)
			}
			if !live && (hasText || trace || m.Status == model.StatusError) {
				a.renderActions(c, p, snap, m)
			}
		})
	})
}

type statAnimState struct {
	tokens  float32
	speed   float32
	elapsed float32
	hasRate bool
	last    time.Time

	// rateWindow holds recent (time, token) samples so output speed is the
	// measured token delta over a short, recent window instead of a lifetime
	// average that decays as a reply grows. Keeping the final measured rate
	// (finalSpeed) makes the number stay put once generation completes.
	rateWindow []statSample
	finalSpeed float64
	rateEMA    float64
	live       bool
	saved      bool // final numbers already written to the 15-day local store
}

type statSample struct {
	at     time.Time
	tokens float64
}

const statRateWindow = 2 * time.Second

// measureTokenRate returns tokens per second over the last statRateWindow,
// using the newest sample so brief server stalls do not create spikes.
func measureTokenRate(samples []statSample, now time.Time) float64 {
	if len(samples) < 2 {
		return 0
	}
	cutoff := now.Add(-statRateWindow)
	first := samples[0]
	for i, s := range samples {
		if s.at.After(cutoff) {
			first = s
			break
		}
		if i == len(samples)-1 {
			first = s
		}
	}
	last := samples[len(samples)-1]
	dt := last.at.Sub(first.at).Seconds()
	if dt <= 0.15 {
		return 0
	}
	delta := last.tokens - first.tokens
	if delta <= 0 {
		return 0
	}
	return delta / dt
}

// approxTokens estimates the token count of streamed text when the server has
// not yet reported the final accumulated_token_usage. CJK characters count as
// ~0.7 token and ASCII runs as ~4 characters per token.
func approxTokens(s string) float64 {
	var total float64
	ascii := 0
	flush := func() {
		if ascii > 0 {
			total += math.Ceil(float64(ascii) / 4)
			ascii = 0
		}
	}
	for _, r := range s {
		if r < utf8.RuneSelf {
			if unicode.IsSpace(r) {
				flush()
			} else {
				ascii++
			}
		} else {
			flush()
			total += 0.7
		}
	}
	flush()
	return total
}

// renderStats draws the optional live generation statistics row: output speed,
// token count and elapsed time. Numbers ease toward their targets so counting
// feels animated rather than jumping.
func (a *App) renderStats(c *ui.Context, p palette, snap service.Snapshot, m model.Message, live bool) {
	now := time.Now()
	if live && a.statStart[m.ID].IsZero() {
		a.statStart[m.ID] = now
	}
	st := a.statAnim[m.ID]
	if st == nil {
		st = &statAnimState{}
		a.statAnim[m.ID] = st
	}
	est := approxTokens(m.Text() + m.Thinking())
	targetTokens := float64(m.AccumulatedTokenUsage)
	if targetTokens < est {
		targetTokens = est
	}
	// Once a usage breakdown exists, the total token count is the sum of its
	// line items (input cache hit + input cache miss + output), matching the
	// usage modal exactly.
	if u := usageBreakdownFor(m, snap); u != nil {
		if total := usageTokenTotal(u); total > 0 {
			targetTokens = float64(total)
		}
	}
	if targetTokens <= 0 && !live {
		return
	}
	targetElapsed := float64(0)
	targetSpeed := float64(0)
	if live {
		if start := a.statStart[m.ID]; !start.IsZero() {
			targetElapsed = now.Sub(start).Seconds()
			if targetElapsed < 0.1 {
				targetElapsed = 0.1
			}
		}
		// Record a token sample only when the count actually changes, plus a
		// trailing sample so a stall ages old samples out of the window.
		n := len(st.rateWindow)
		if n == 0 || targetTokens > st.rateWindow[n-1].tokens || now.Sub(st.rateWindow[n-1].at) > 250*time.Millisecond {
			st.rateWindow = append(st.rateWindow, statSample{at: now, tokens: targetTokens})
			cutoff := now.Add(-statRateWindow - 500*time.Millisecond)
			drop := 0
			for drop < len(st.rateWindow)-2 && st.rateWindow[drop].at.Before(cutoff) {
				drop++
			}
			if drop > 0 {
				st.rateWindow = append(st.rateWindow[:0], st.rateWindow[drop:]...)
			}
		}
		// Primary: output speed over a short recent window, which reflects
		// the current generation rate instead of a lifetime average that
		// decays as the answer grows.
		targetSpeed = measureTokenRate(st.rateWindow, now)
		if targetSpeed <= 0 && targetElapsed > 0.2 && targetTokens > 0 {
			// Fallback until the window has two differing samples: use the
			// cumulative output tokens / elapsed time so a real number is on
			// screen from the first moments of streaming, never a placeholder.
			targetSpeed = targetTokens / targetElapsed
		}
		if targetSpeed > 0 {
			// Smooth the measurement so the live number is both precise and
			// stable, then keep it after generation ends.
			if st.rateEMA <= 0 {
				st.rateEMA = targetSpeed
			} else {
				st.rateEMA = st.rateEMA*0.55 + targetSpeed*0.45
			}
			targetSpeed = st.rateEMA
			st.finalSpeed = targetSpeed
			st.hasRate = true
		}
		st.live = true
	} else {
		// Preserve the last measured rate once generation ends: the number
		// stays cached with the message instead of recomputing from a total
		// that keeps growing as usage details arrive.
		if st.live {
			st.live = false
			st.rateWindow = nil
			if st.finalSpeed > 0 {
				st.speed = float32(st.finalSpeed)
			}
		}
		if st.finalSpeed > 0 {
			targetSpeed = st.finalSpeed
			st.hasRate = true
		}
		if start := a.statStart[m.ID]; !start.IsZero() {
			targetElapsed = now.Sub(start).Seconds()
		}
		// Persist the final three numbers once. They survive restarts for
		// 15 days and are pruned by the store on every open.
		if !st.saved && !a.statStart[m.ID].IsZero() && m.ID != "" && !isLocalMessage(m.ID) && a.store != nil {
			created := m.CreatedAt
			if created <= 0 {
				created = model.NowMillis()
			}
			_ = a.store.UpsertGenerationStat(model.GenerationStat{
				MessageID: m.ID, SessionID: snap.CurrentID, CreatedAt: created,
				Speed: st.finalSpeed, Tokens: int64(math.Round(targetTokens)), Elapsed: targetElapsed,
			})
			st.saved = true
		}
	}
	dt := 0.016
	if !st.last.IsZero() {
		dt = now.Sub(st.last).Seconds()
		if dt > 0.25 {
			dt = 0.25
		}
	}
	st.last = now
	k := float32(1 - math.Exp(-dt/0.16))
	approach := func(cur float32, target float64) float32 {
		t := float32(target)
		d := t - cur
		if math.Abs(float64(d)) < 0.35 {
			return t
		}
		return cur + d*k
	}
	prevTokens, prevSpeed, prevElapsed := st.tokens, st.speed, st.elapsed
	st.tokens = approach(st.tokens, targetTokens)
	if live {
		st.speed = approach(st.speed, targetSpeed)
		st.elapsed = approach(st.elapsed, targetElapsed)
	}
	animating := st.tokens != prevTokens || st.speed != prevSpeed || st.elapsed != prevElapsed
	if live && time.Since(a.statsTickAt) > 32*time.Millisecond {
		a.statsTickAt = now
		time.AfterFunc(40*time.Millisecond, a.redraw)
	} else if animating && !live {
		time.AfterFunc(40*time.Millisecond, a.redraw)
	}
	if !live && !st.hasRate && m.AccumulatedTokenUsage <= 0 {
		return
	}

	ui.Row(c).Key("stats:" + m.ID).AlignItems(ui.Center).Gap(6).Height(18).Children(func() {
		ui.Icon(c, iconSpark).Size(11, 11).TextColor(p.muted)
		first := true
		sep := func() {
			if !first {
				ui.Text(c, "·").FontSize(11.5).TextColor(p.faint)
			}
			first = false
		}
		// Speed is on screen from the first streamed tokens: the fallback
		// average guarantees a measurement even before the sliding window
		// has two differing samples, so no "measuring" placeholder is ever
		// shown. Keep one decimal extra of precision while live.
		if live && targetElapsed > 0.2 && targetTokens > 0 {
			sep()
			speed := targetSpeed
			if speed <= 0 {
				speed = targetTokens / targetElapsed
			}
			ui.Text(c, strconv.FormatFloat(speed, 'f', 1, 64)+" tok/s").
				FontSize(11.5).FontWeight(560).TextColor(p.muted)
		} else if st.hasRate && st.speed > 0.05 {
			sep()
			ui.Text(c, strconv.FormatFloat(float64(st.speed), 'f', 2, 64)+" tok/s").
				FontSize(11.5).FontWeight(560).TextColor(p.muted)
		}
		// The total is shown only once generation finishes; during streaming
		// an estimate would jump around and read as a final number.
		if !live && targetTokens > 0 {
			sep()
			ui.Text(c, formatUsageThousands(int64(math.Round(targetTokens)))+".00 tokens").
				FontSize(11.5).TextColor(p.muted)
		}
		if (st.hasRate || live) && (st.elapsed > 0.05 || live) {
			sep()
			ui.Text(c, strconv.FormatFloat(float64(st.elapsed), 'f', 2, 64)+" 秒").
				FontSize(11.5).TextColor(p.muted)
		}
	})
}

// copyButton is kept as the compact text-copy helper for code blocks and
// banners; answers use actionButton in renderActions above.
func (a *App) copyButton(c *ui.Context, p palette, m model.Message) {
	id := m.ID
	copied := a.copiedID == id && id != ""
	btn := ui.Row(c).Height(26).Padding(0, 7).Radius(7).Gap(4).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("复制回答（含 Markdown / TeX 源码）").
		Label("复制回答")
	hovered := btn.Hovered()
	bgTarget := ui.Transparent
	fgTarget := p.faint
	if hovered {
		bgTarget = p.surfaceHov
		fgTarget = p.text
	}
	if copied {
		fgTarget = p.text
	}
	bg := btn.AnimateColor("copy-bg", bgTarget, motionHover)
	fg := btn.AnimateColor("copy-fg", fgTarget, motionHover)
	btn.Background(bg)
	btn.Children(func() {
		icon := iconCopy
		if copied {
			icon = iconCheck
		}
		ui.Icon(c, icon).Size(14, 14).TextColor(fg)
		if copied {
			ui.Text(c, "已复制").FontSize(11.5).FontWeight(540).TextColor(fg)
		}
	})
	if btn.Clicked() {
		c.WriteClipboard(m.Text())
		a.copiedID = id
		win := a.win
		time.AfterFunc(1400*time.Millisecond, func() {
			if win != nil && !win.IsDestroyed() {
				win.Update(func() {
					if a.copiedID == id {
						a.copiedID = ""
					}
				})
			}
		})
	}
}

var _ = fmt.Sprintf
