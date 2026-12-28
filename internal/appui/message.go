package appui

import (
	"fmt"
	"log"
	"math"
	"runtime/debug"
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
// renderMessageSafe isolates one malformed message or renderer edge case so
// a single conversation can never crash the whole window.
func (a *App) renderMessageSafe(c *ui.Context, p palette, snap service.Snapshot, m model.Message, rowKey int) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[ui] recovered message render panic (index %d): %v\n%s", rowKey, r, debug.Stack())
			ui.Text(c, T("这条消息暂时无法显示")).FontSize(12).TextColor(p.faint)
		}
	}()
	a.renderMessage(c, p, snap, m, rowKey)
}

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
	text := model.StripToneBlocks(m.Text())
	files := messageFiles(m)
	if text == "" && len(files) == 0 {
		return
	}
	style := a.sendAnimKind
	if style == "" {
		style = normalizeSendAnim(snap.Settings.SendAnim)
	}
	style = normalizeSendAnim(style)
	if style == randomSendAnimID {
		// Random is resolved once when the send starts; if it ever reaches
		// the row unrolled (e.g. a preview without a send), fall back quietly.
		style = defaultSendAnimID
	}
	// Only the bubble the user just sent plays the chosen send animation;
	// history rows stay still.
	freshSend := a.sendAnimRow == rowKey && !a.sendAnimAt.IsZero() &&
		time.Since(a.sendAnimAt) < sendAnimFreshWindow &&
		(a.sendAnimSession == snap.CurrentID || a.sendAnimDraft)
	plainSend := style == noneSendAnimID
	reduce := rendererReduceMotion(c)
	animateSend := freshSend && !plainSend && !reduce
	enteredFresh := freshSend && !reduce
	ui.Column(c).Key(fmt.Sprintf("u-%d", rowKey)).FillWidth().AlignItems(ui.End).Gap(2).Children(func() {
		// The bubble and its quiet copy/edit strip share one hover area that
		// hugs the message (right-aligned, content width). The actions stay
		// hidden until the pointer is over the bubble, keeping the transcript
		// clean; hovering down onto them keeps them open so clicks never miss.
		wrap := ui.Column(c).Key(fmt.Sprintf("uhover-%d", rowKey)).AlignItems(ui.End).Gap(2)
		wrap.Children(func() {
			row := ui.Row(c).Key(fmt.Sprintf("urow-%d", rowKey)).Justify(ui.End)
			var bubble, content, actions ui.Element
			firstSend := false
			row.Children(func() {
				bubble = ui.Column(c).Key(fmt.Sprintf("ububble-%d", rowKey)).MaxWidth(560).
					Radius(18).Padding(10, 14).TransformOrigin(1, 1)
				if enteredFresh {
					marker := fmt.Sprintf("sa-entered:%d:%d", rowKey, a.sendAnimAt.UnixNano())
					entered := ui.Local(bubble, marker, func() bool { return false })
					firstSend = !*entered
					*entered = true
				}
				if animateSend {
					// The bubble's fill and particles are painted by one Draw pass
					// per frame (paint-only). Transform and text fade use pose
					// springs so no frame rebuilds the full transcript view.
					t0 := a.sendAnimAt
					dur := sendAnimDuration(style)
					bubble.Draw(func(pt *ui.Painter, r ui.Rect) {
						if sendAnimFromComposer(style) && r.W > 2 && r.H > 2 {
							// Remember the bubble's full laid-out box (a tall bubble
							// may extend above the scrolled viewport) so the
							// overlay can land exactly on it.
							a.sendBubbleRect = r
						}
						sendAnimBackground(pt, r, p, style, t0, dur, 18)
					}).DrawOver(func(pt *ui.Painter, r ui.Rect) {
						sendAnimForeground(pt, r, p, style, t0, dur, text)
					})
				} else if p.paper {
					bubble.Background(p.userBubble).Radius(11)
					seed := uint32(0xB00 + rowKey*13)
					handOutline(bubble, p, 10, seed, handLineNormal)
					handHatch(bubble, p, seed)
				} else {
					bubble.Background(p.userBubble)
				}
				bubble.Children(func() {
					content = ui.Column(c).Key(fmt.Sprintf("ucontent-%d", rowKey)).FillWidth().Gap(8)
					content.Children(func() {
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
			})
			// Quiet actions under the user bubble: copy and edit. Only shown
			// while hovering the bubble / action strip; right after a custom
			// send animation they still ease in on the animation clock.
			actions = ui.Row(c).Key(fmt.Sprintf("uact-%d", rowKey)).Gap(1).AlignItems(ui.Center).Padding(0, 4, 2, 0)
			if !animateSend {
				hoverTarget := float32(0)
				if wrap.Hovered() {
					hoverTarget = 1
				}
				show := actions.AnimateTo("uhover", hoverTarget, motionHover)
				actions.Opacity(show)
			}
			if enteredFresh {
				if animateSend {
					applySendAnimPose(bubble, content, actions, style, firstSend, c)
				} else {
					applySendAnimPose(bubble, ui.Element{}, ui.Element{}, noneSendAnimID, firstSend, c)
				}
			}
			actions.Children(func() {
				copied := a.copiedID == m.ID && m.ID != ""
				a.actionButton(c, p, actionOpts{
					key: fmt.Sprintf("ucopy-%d", rowKey), icon: pickIcon(copied, iconCheck, iconCopy),
					active: copied, tip: pickText(copied, T("已复制"), T("复制")),
					onClick: func() { a.copyMessage(m) },
				})
				canEdit := m.ID != "" && !isLocalMessage(m.ID) && !m.BanEdit && !snap.Streaming
				a.actionButton(c, p, actionOpts{
					key:      fmt.Sprintf("uedit-%d", rowKey),
					icon:     iconPencil,
					tip:      T("编辑消息"),
					disabled: !canEdit,
					onClick:  func() { a.startEdit(m) },
				})
			})
		})
	})
}

// renderUserEditor shows the inline edit box for a user message: a bordered
// card with the original text, cancel and send buttons. Enter sends,
// Shift+Enter inserts a newline, Esc cancels.
func (a *App) renderUserEditor(c *ui.Context, p palette, snap service.Snapshot, m model.Message, rowKey int) {
	box := ui.Column(c).Key(fmt.Sprintf("ueditor-%d", rowKey)).MaxWidth(680).FillWidth().
		Background(p.surface).Radius(18).
		Padding(8, 10, 8, 10).Gap(2)
	if p.paper {
		box.Background(p.bg)
		handOutline(box, p, 18, 0xAA72, handLineAccent)
	} else {
		box.Border(1, p.accent)
	}
	box.Children(func() {
		a.attachmentsRow(c, p)
		ta := ui.TextArea(c, &a.editText).
			Label(T("编辑消息")).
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
			pillGhostButton(c, p, T("取消"), func() { a.cancelEdit() })
			primaryButton(c, p, T("发送"), func() {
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
		a.showToast(T("正在生成回复，请稍候再编辑"))
		return
	}
	atts, ok := a.readyAttachments()
	if !ok {
		a.showToast(T("附件仍在上传或上传失败，请稍候再发送"))
		return
	}
	if !a.svc.EditMessage(snap.CurrentID, m.ID, text, atts) {
		a.showToast(T("发送编辑失败，请稍后重试"))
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
	raw := model.VisibleAssistantText(m.Text(), m.Status == model.StatusStream)
	hasText := hasVisibleText(raw)
	live := m.Status == model.StatusStream && snap.Streaming
	ls := float32(snap.Settings.LetterSpacing)

	compareMode := 0
	if m.AltAnswer != nil && !live {
		compareMode = a.compareMode[m.ID]
	}
	maxW := float32(760)
	if compareMode == 2 {
		maxW = 1080
	}
	ui.Row(c).Key(fmt.Sprintf("arow-%d", rowKey)).FillWidth().Justify(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MaxWidth(maxW).Gap(9).Children(func() {
			// The status capsule is intentionally omitted for a calmer,
			// minimal transcript. The copy action stays on the 已思考 line
			// when there is a trace, and on a slim right-aligned row when the
			// answer has no thinking block.
			if !trace && (hasText || trace) {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Spacer(c)
					copied := a.copiedID == m.ID && m.ID != ""
					a.actionButton(c, p, actionOpts{
						key: fmt.Sprintf("acopy-%d", rowKey), icon: pickIcon(copied, iconCheck, iconCopy),
						active: copied, tip: pickText(copied, T("已复制"), T("复制回答")),
						onClick: func() { a.copyMessage(m) },
					})
				})
			}

			if m.AltAnswer != nil && !live {
				a.renderCompareBar(c, p, snap, m)
				if mode := a.compareMode[m.ID]; mode == 1 {
					a.renderAltAnswer(c, p, snap, m, m.AltAnswer, 0)
					return
				} else if mode == 2 {
					ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Start).Children(func() {
						a.renderComparePane(c, p, snap, m, false)
						a.renderComparePane(c, p, snap, m, true)
					})
					return
				}
			}
			if trace {
				a.renderTrace(c, p, snap, m, live, hasText, rowKey)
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
			}
			if live && !a.isSpeaking(m.ID) {
				a.organizingLine(c, p, snap, m, hasText, trace, true)
			} else if !live && !snap.Streaming && latestAssistantID(snap) == m.ID &&
				(snap.MemoryActivity == "writing" || hasMemoryNotice(snap)) {
				a.organizingLine(c, p, snap, m, hasText, trace, false)
			}
			a.renderAnswerIssue(c, p, snap, m, live)

			if snap.Settings.ShowStats && (live || hasText || trace) {
				a.renderStats(c, p, snap, m, live)
			}
			if !live && (hasText || trace || m.Status == model.StatusError) {
				a.renderActions(c, p, snap, m)
			}
		})
	})
}

// latestAssistantID returns the id of the newest assistant message in snap.
func latestAssistantID(snap service.Snapshot) string {
	for i := len(snap.Messages) - 1; i >= 0; i-- {
		if snap.Messages[i].Role == model.RoleAssistant {
			return snap.Messages[i].ID
		}
	}
	return ""
}

// memoryNoticeLabel builds the short bottom status line for memory changes
// made by the last answer, e.g. "已记住 1 条 · 已忘掉 1 条".
func memoryNoticeLabel(snap service.Snapshot) string {
	var parts []string
	if snap.MemoryRemembered > 0 {
		parts = append(parts, T("已记住 ")+strconvItoa(snap.MemoryRemembered)+T(" 条"))
	}
	if snap.MemoryUpdated > 0 {
		parts = append(parts, T("已更新 ")+strconvItoa(snap.MemoryUpdated)+T(" 条"))
	}
	if snap.MemoryForgotten > 0 {
		parts = append(parts, T("已忘掉 ")+strconvItoa(snap.MemoryForgotten)+T(" 条"))
	}
	return strings.Join(parts, " · ")
}

func hasMemoryNotice(snap service.Snapshot) bool {
	return snap.MemoryRemembered > 0 || snap.MemoryUpdated > 0 || snap.MemoryForgotten > 0
}

// memoryTraceLabel returns the inline memory status hosted by the thinking
// trace: reading/writing while memory work is active, then a brief "已记住 N
// 条" (and update/forget counts) for the newest answer. The status belongs to
// the newest assistant message of the open conversation.
func (a *App) memoryTraceLabel(snap service.Snapshot, m model.Message, live bool) (string, bool) {
	latest := latestAssistantID(snap)
	if live && snap.MemoryActivity == "reading" {
		return T("正在读取记忆"), true
	}
	if snap.MemoryActivity == "writing" && (live || (latest != "" && m.ID == latest)) {
		return T("正在整理记忆"), true
	}
	if !live && hasMemoryNotice(snap) && latest != "" && m.ID == latest {
		return memoryNoticeLabel(snap), false
	}
	return "", false
}

// organizingLabel picks the inline status wording for a phase. Memory work
// cycles through a few natural variants; every other phase reads the single
// quiet phrase 「正在梳理回答」 so the line stays calm and easy to scan.
func organizingLabel(state string, snap service.Snapshot, bucket int) (string, bool) {
	var variants []string
	working := true
	switch state {
	case "reading":
		variants = []string{T("正在读取记忆"), T("正在回忆相关记忆")}
	case "writing":
		variants = []string{T("正在整理记忆"), T("正在归纳长期记忆"), T("正在更新记忆库")}
	case "remembered":
		if label := memoryNoticeLabel(snap); label != "" {
			return label, false
		}
		return "", false
	case "thinking", "default":
		return T("正在梳理回答"), true
	default:
		return "", false
	}
	if bucket < 0 {
		bucket = -bucket
	}
	return variants[bucket%len(variants)], working
}

// organizingState classifies what the inline status line should say for a
// message right now. live means the turn is still streaming.
func organizingState(snap service.Snapshot, live, hasText, trace bool) string {
	switch {
	case snap.MemoryActivity == "reading":
		return "reading"
	case snap.MemoryActivity == "writing":
		return "writing"
	case hasMemoryNotice(snap):
		return "remembered"
	case !live:
		return ""
	case trace && !hasText:
		return "thinking"
	default:
		return "default"
	}
}

// organizingLine is the small inline status line under an answer: wave dots
// (or a memory glyph) plus softly breathing text. It carries the whole memory
// lifecycle — 正在读取记忆 / 正在整理记忆 / 已记住 N 条 — and otherwise reads
// 正在梳理回答, so no separate toast or notice row is needed.
func (a *App) organizingLine(c *ui.Context, p palette, snap service.Snapshot, m model.Message, hasText, trace, live bool) {
	if !live && trace {
		// The thinking trace already hosts the memory status.
		return
	}
	state := organizingState(snap, live, hasText, trace)
	if state == "" {
		return
	}
	bucket := int(c.Now().UnixMilli() / 2600)
	label, working := organizingLabel(state, snap, bucket)
	if label == "" {
		return
	}
	memory := state == "reading" || state == "writing" || state == "remembered"
	reduce := rendererReduceMotion(c)
	row := ui.Row(c).Key("org:" + m.ID).AlignItems(ui.Center).Gap(6).Height(22).IgnoreInput(true)
	if working && !reduce {
		// Only active memory work breathes; the final "已记住 N 条" notice
		// stays still. A forever Keyframes here rebuilt the entire window
		// every frame for the whole notice TTL, stuttering unrelated motion
		// such as the sidebar selection pill.
		v := row.Keyframes("org-pulse", breathingFrames, ui.KeyframeOptions{
			Repeat: ui.RepeatForever, NonMotion: true,
		})
		row.Opacity(0.78 + 0.22*v)
	} else {
		row.Opacity(0.92)
	}
	row.Children(func() {
		if memory {
			if p.paper && state == "remembered" {
				// A little circled tick stamp for "已记住".
				handStampCheck(c, p, 14)
			} else {
				appIcon(c, iconMemory, 12, p.accent.Alpha(0.9))
			}
			if working {
				breathingDot(c, p, 4, 4, 0, p.accent)
			}
		} else if p.paper {
			// Tiny pencil scribbling a line — the hand-drawn "thinking" state.
			handThinkingDoodle(c, p, 24, reduce)
		} else {
			// Dotted thinking orb (thinking-orbs "solving" state) replaces the
			// three breathing dots as the leading animation.
			thinkingOrb(c, p, 20, reduce)
		}
		if !memory && !reduce {
			shimmeringStatusText(c, p, label)
		} else {
			ui.Text(c, label).FontSize(11.5).FontWeight(520).LetterSpacing(0.2).
				LineHeight(1).TextColor(p.muted).MaxLines(1)
		}
	})
	// Re-render periodically so the wording cycles while waiting.
	if live {
		c.After(2600 * time.Millisecond)
	}
}

// shimmerFrames sweeps a soft highlight left→right in 2 s, then rests for a
// beat before repeating, so the status line feels alive without demanding
// attention.
var shimmerFrames = func() []ui.Keyframe {
	frames := make([]ui.Keyframe, 0, 13)
	for i := 0; i <= 10; i++ {
		frames = append(frames, ui.Keyframe{
			At:    time.Duration(i) * 190 * time.Millisecond,
			Value: float32(i) / 10,
		})
	}
	frames = append(frames, ui.Keyframe{At: 2800 * time.Millisecond, Value: 1})
	return frames
}()

// shimmeringStatusText draws the quiet "正在梳理回答" label with a subtle
// light band travelling across the glyphs. The base text stays muted; a second
// copy in the primary ink colour is revealed only through a moving gradient
// mask, so the sweep reads as a glint on the same text and never changes the
// baseline or width.
func shimmeringStatusText(c *ui.Context, p palette, label string) {
	// "正在梳理回答" is always six full-width glyphs at 11.5 pt + 0.2 tracking.
	const boxW, boxH = float32(73), float32(14)
	box := ui.Box(c).Key("org-status-shimmer").Width(boxW).Height(boxH).Clip().IgnoreInput(true)
	box.Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(520).LetterSpacing(0.2).
			LineHeight(1).TextColor(p.muted).MaxLines(1)
		shine := ui.Box(c).Key("org-status-shine").Absolute().Left(0).Top(0).
			Width(boxW).Height(boxH).IgnoreInput(true)
		v := shine.Keyframes("org-status-sweep", shimmerFrames, ui.KeyframeOptions{
			Repeat: ui.RepeatForever,
		})
		center := -0.24 + 1.48*v
		a := clamp01(center - 0.17)
		b := clamp01(center)
		d := clamp01(center + 0.17)
		shine.MaskLinearGradient(ui.LinearGradient{
			Angle: 90,
			Stops: []ui.GradientStop{
				{Color: ui.RGBA(0, 0, 0, 0), At: 0},
				{Color: ui.RGBA(0, 0, 0, 0), At: a},
				{Color: ui.RGBA(0, 0, 0, 0.62), At: b},
				{Color: ui.RGBA(0, 0, 0, 0), At: d},
				{Color: ui.RGBA(0, 0, 0, 0), At: 1},
			},
		})
		shine.Children(func() {
			ui.Text(c, label).FontSize(11.5).FontWeight(520).LetterSpacing(0.2).
				LineHeight(1).TextColor(p.text).MaxLines(1)
		})
	})
}

// renderCompareBar shows the 新回答 / 旧回答 / 并排 switch above a
// regenerated answer when "重新生成时保留对比" preserved the previous answer.
func (a *App) renderCompareBar(c *ui.Context, p palette, snap service.Snapshot, m model.Message) {
	mode := a.compareMode[m.ID]
	ui.Row(c).Key("cmp-bar:" + m.ID).AlignItems(ui.Center).Gap(8).Height(26).Children(func() {
		ui.Row(c).Height(24).Padding(0, 8).Radius(7).Background(p.surfaceHov).
			AlignItems(ui.Center).Justify(ui.Center).Gap(4).Children(func() {
			appIcon(c, iconSpark, 11, p.accent)
			ui.Text(c, T("重新生成对比")).FontSize(11.5).FontWeight(560).
				LineHeight(1).TextColor(p.muted).MaxLines(1)
		})
		labels := []string{T("新回答"), T("旧回答"), T("并排")}
		for i, label := range labels {
			idx := i
			active := mode == idx
			// Row (not Box) keeps the label on one line, vertically centered
			// inside the 24pt pill and clipped to the same height as 并排.
			btn := ui.Row(c).Key(fmt.Sprintf("cmp-%s-%d", m.ID, idx)).Height(24).
				Padding(0, 10).Radius(7).AlignItems(ui.Center).Justify(ui.Center).
				Cursor(ui.CursorPointer).Label(label).OnClick(func() {
				if a.compareMode == nil {
					a.compareMode = map[string]int{}
				}
				a.compareMode[m.ID] = idx
				a.redraw()
			})
			bgT := ui.Transparent
			fgT := p.muted
			if active {
				bgT = p.accent
				fgT = ui.Hex("#ffffff")
			} else if btn.Hovered() {
				bgT = p.surfaceHov
				fgT = p.text
			}
			btn.Background(btn.AnimateColor("cmp-bg", bgT, motionHover))
			fg := btn.AnimateColor("cmp-fg", fgT, motionHover)
			btn.Children(func() {
				ui.Text(c, label).FontSize(11.5).FontWeight(540).LineHeight(1).
					TextColor(fg).MaxLines(1)
			})
		}
		ui.Spacer(c)
		ui.Text(c, T("旧回答为只读快照，可随时切回新回答继续操作")).FontSize(10.5).
			LineHeight(1).TextColor(p.faint).MaxLines(1)
	})
}

func (a *App) renderAltAnswer(c *ui.Context, p palette, snap service.Snapshot, m model.Message, alt *model.Message, rowKey int) {
	if alt == nil {
		return
	}
	ui.Column(c).Key(fmt.Sprintf("alt-%s", m.ID)).FillWidth().Gap(6).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, T("旧回答")).FontSize(11.5).FontWeight(600).TextColor(p.muted)
			ui.Spacer(c)
			copied := a.copiedID == alt.ID && alt.ID != ""
			a.actionButton(c, p, actionOpts{
				key: fmt.Sprintf("alt-copy-%d", rowKey), icon: pickIcon(copied, iconCheck, iconCopy),
				active: copied, tip: pickText(copied, T("已复制旧回答"), T("复制旧回答")),
				onClick: func() {
					ac := alt.Clone()
					if ac.ID == "" {
						ac.ID = m.ID + ":old"
					}
					a.copyMessage(ac)
				},
			})
		})
		a.mdRefMsg = *alt
		a.mdCtx = c
		md := markdown.View(c, a.refSource(m.ID+":alt", model.VisibleAssistantText(alt.Text(), false)), &a.md)
		md.LetterSpacing(float32(snap.Settings.LetterSpacing))
	})
}

func (a *App) renderComparePane(c *ui.Context, p palette, snap service.Snapshot, m model.Message, old bool) {
	ui.Column(c).Grow(1).Gap(8).Children(func() {
		tag := T("新回答")
		body := m
		key := m.ID
		source := model.VisibleAssistantText(m.Text(), false)
		if old && m.AltAnswer != nil {
			tag = T("旧回答")
			body = *m.AltAnswer
			key = m.ID + ":old"
			source = model.VisibleAssistantText(m.AltAnswer.Text(), false)
		}
		ui.Row(c).AlignItems(ui.Center).Height(18).Gap(6).Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(pick(old, p.faint, p.accent))
			ui.Text(c, tag).FontSize(12).FontWeight(620).LineHeight(1).
				TextColor(pick(old, p.muted, p.text)).MaxLines(1)
			ui.Spacer(c)
		})
		box := ui.Column(c).FillWidth().Background(p.bg).Radius(12).
			Padding(10, 12).Gap(6)
		if p.paper {
			handOutline(box, p, 12, 0xAA71, handLineSoft)
		} else {
			box.Border(1, p.hairline)
		}
		box.Children(func() {
			if source == "" {
				ui.Text(c, T("（此回答没有正文内容）")).FontSize(12).TextColor(p.faint)
				return
			}
			a.mdRefMsg = body
			a.mdCtx = c
			md := markdown.View(c, a.refSource(key, source), &a.md)
			md.LetterSpacing(float32(snap.Settings.LetterSpacing))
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
	rateWindow   []statSample
	finalSpeed   float64
	finalElapsed float64
	finalExact   bool // finalSpeed already derived from exact server output tokens
	rateEMA      float64
	live         bool
	saved        bool // final numbers already written to the 7-day local store

	// clock accumulates only active generation time. Wall-clock gaps from
	// macOS sleep or the app being suspended are ignored, so a short reply
	// can never come back showing 1362 seconds.
	clock   float64
	clockAt time.Time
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

// usageOutputTokens extracts only the output item ("输出") from a server
// usage breakdown, ignoring input cache hit/miss lines.
func usageOutputTokens(u *model.UsageBreakdown) int64 {
	if u == nil {
		return 0
	}
	var out int64
	for _, sec := range u.Sections {
		for _, it := range sec.Items {
			title := strings.ToLower(strings.TrimSpace(it.Title))
			if strings.Contains(title, T("输出")) || strings.Contains(title, "output") {
				if n := model.ParseUsageQuantity(it.Quantity); n > 0 {
					out += n
				}
			}
		}
	}
	return out
}

// formatStatSeconds keeps short answers readable in seconds and switches to
// minutes once the duration passes a minute, instead of showing "1362.04 秒".
func formatStatSeconds(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	if sec < 60 {
		return strconv.FormatFloat(sec, 'f', 2, 64) + T(" 秒")
	}
	m := int(sec) / 60
	rest := sec - float64(m*60)
	return fmt.Sprintf(T("%d 分 %04.1f 秒"), m, rest)
}

// renderStats draws the optional live generation statistics row: output speed,
// token count and elapsed time. Numbers ease toward their targets so counting
// feels animated rather than jumping.
// statTokenCache remembers the token math for a transcript message so a
// streaming repaint only recomputes the one live answer instead of walking
// every other message (and re-concatenating its markdown) on each frame.
type statTokenCache struct {
	textLen, thinkLen, usageLen int
	status                      model.Status
	estOut                      float64
	exactOut, exactTotal        int64
}

func (a *App) messageTokenStat(m model.Message, snap service.Snapshot) (estOut float64, exactOut, exactTotal int64) {
	var textLen, thinkLen int
	for _, f := range m.Fragments {
		switch f.Type {
		case model.FragThink:
			thinkLen += len(f.Content)
		case model.FragRequest, model.FragResponse, model.FragTemplate:
			textLen += len(f.Content)
		}
	}
	var c statTokenCache
	if a.statTokens != nil {
		c = a.statTokens[m.ID]
	}
	if c.usageLen == len(m.UsageBreakdown) && c.textLen == textLen && c.thinkLen == thinkLen && c.status == m.Status {
		return c.estOut, c.exactOut, c.exactTotal
	}
	estOut = approxTokens(m.Text() + m.Thinking())
	if su := model.ParseUsageBreakdown(m.UsageBreakdown); su != nil {
		exactOut = usageOutputTokens(su)
	}
	exactTotal = usageTokenTotal(usageBreakdownFor(m, snap))
	if a.statTokens == nil {
		a.statTokens = map[string]statTokenCache{}
	}
	a.statTokens[m.ID] = statTokenCache{
		textLen: textLen, thinkLen: thinkLen, usageLen: len(m.UsageBreakdown), status: m.Status,
		estOut: estOut, exactOut: exactOut, exactTotal: exactTotal,
	}
	return estOut, exactOut, exactTotal
}

func (a *App) renderStats(c *ui.Context, p palette, snap service.Snapshot, m model.Message, live bool) {
	now := time.Now()
	if live && a.statStart[m.ID].IsZero() {
		a.statStart[m.ID] = now
	}
	st := a.statAnim[m.ID]
	if st == nil {
		// Rehydrate a persisted sample (kept on disk for 7 days) so switching
		// conversations or restarting still shows the original speed, tokens
		// and elapsed time for that answer.
		if g, ok := a.genStats[m.ID]; ok && g.Speed > 0 && g.Elapsed > 0 &&
			time.Since(time.UnixMilli(g.CreatedAt)) <= model.GenerationStatDays*24*time.Hour {
			st = &statAnimState{
				tokens: float32(g.Tokens), speed: float32(g.Speed), elapsed: float32(g.Elapsed),
				hasRate: true, finalSpeed: g.Speed, finalElapsed: g.Elapsed, rateEMA: g.Speed, saved: true,
			}
		} else {
			st = &statAnimState{}
		}
		a.statAnim[m.ID] = st
	}
	// Speed is measured from OUTPUT tokens only: the server's
	// accumulated_token_usage and usage total include the prompt (tens of
	// thousands of tokens), which previously produced absurd speeds like
	// 10,000 tok/s. While streaming we estimate output tokens from the text
	// that has actually arrived; the final usage breakdown's 输出 line is
	// exact and replaces the estimate when it lands.
	//
	// The token count shown in the stats row, however, is the SAME total as
	// "本轮消耗额度" (all sections summed) and the local usage ledger, so the
	// three places always agree.
	estOut, exactOut, exactTotal := a.messageTokenStat(m, snap)
	outTokens := estOut
	if exactOut > 0 {
		outTokens = float64(exactOut)
	}
	totalTokens := outTokens
	if exactTotal > 0 {
		totalTokens = float64(exactTotal)
	}
	targetTokens := totalTokens
	if totalTokens <= 0 && !live {
		return
	}
	saveStat := func(tokens int64) {
		if m.ID == "" || isLocalMessage(m.ID) || a.store == nil {
			return
		}
		created := m.CreatedAt
		if created <= 0 {
			created = model.NowMillis()
		}
		g := model.GenerationStat{
			MessageID: m.ID, SessionID: snap.CurrentID, CreatedAt: created,
			Speed: st.finalSpeed, Tokens: tokens, Elapsed: st.finalElapsed,
		}
		if a.genStats != nil {
			a.genStats[m.ID] = g
		}
		_ = a.store.UpsertGenerationStat(g)
	}
	targetElapsed := float64(0)
	targetSpeed := float64(0)
	if live {
		if !st.live {
			st.clock = 0
			st.clockAt = time.Time{}
		}
		if st.clockAt.IsZero() {
			st.clockAt = now
		} else if dtc := now.Sub(st.clockAt).Seconds(); dtc > 0 {
			st.clockAt = now
			// Normal frames are milliseconds apart; a multi-second gap is a
			// sleep/suspend. Count only a small tick for it so the timer stays
			// an honest measure of active generation time.
			if dtc > 3 {
				dtc = 0.25
			}
			st.clock += dtc
		}
		targetElapsed = st.clock
		if targetElapsed < 0.1 {
			targetElapsed = 0.1
		}
		// Record a token sample only when the count actually changes, plus a
		// trailing sample so a stall ages old samples out of the window.
		n := len(st.rateWindow)
		if n == 0 || outTokens > st.rateWindow[n-1].tokens || now.Sub(st.rateWindow[n-1].at) > 250*time.Millisecond {
			st.rateWindow = append(st.rateWindow, statSample{at: now, tokens: outTokens})
			cutoff := now.Add(-statRateWindow - 500*time.Millisecond)
			drop := 0
			for drop < len(st.rateWindow)-2 && st.rateWindow[drop].at.Before(cutoff) {
				drop++
			}
			if drop > 0 {
				st.rateWindow = append(st.rateWindow[:0], st.rateWindow[drop:]...)
			}
		}
		targetSpeed = measureTokenRate(st.rateWindow, now)
		if targetSpeed <= 0 && targetElapsed > 0.2 && outTokens > 0 {
			targetSpeed = outTokens / targetElapsed
		}
		if targetSpeed > 0 {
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
		if st.live {
			st.live = false
			st.rateWindow = nil
			// Freeze the active elapsed time and report a consistent average:
			// exact output tokens divided by the measured generation time.
			st.clockAt = time.Time{}
			if st.clock > 0.05 {
				st.finalElapsed = st.clock
			} else if start := a.statStart[m.ID]; !start.IsZero() {
				st.finalElapsed = now.Sub(start).Seconds()
			} else if st.elapsed > 0 {
				st.finalElapsed = float64(st.elapsed)
			}
			if st.finalElapsed > 0.15 && outTokens > 0 {
				st.finalSpeed = outTokens / st.finalElapsed
				st.finalExact = exactOut > 0
			}
		}
		// The usage breakdown can arrive a frame or two after the stream ends.
		// When the exact output count lands, refresh the frozen average once so
		// the persisted numbers are accurate rather than an approximation.
		if exactOut > 0 && st.finalElapsed > 0.15 && !st.finalExact {
			st.finalSpeed = float64(exactOut) / st.finalElapsed
			st.finalExact = true
			if st.saved {
				saveStat(int64(math.Round(targetTokens)))
			}
		}
		if st.finalSpeed > 0.1 && outTokens > 0 {
			// A previously persisted sample from an older build could contain
			// wall-clock time inflated by sleep/stale streaming. An elapsed time
			// far beyond output-tokens ÷ speed cannot be real; clamp it back to
			// the plausible active duration.
			plausible := outTokens / st.finalSpeed
			if plausible > 0.15 && st.finalElapsed > plausible*1.7+3 {
				st.finalElapsed = plausible
				st.elapsed = float32(plausible)
				if st.saved && !a.statStart[m.ID].IsZero() {
					st.saved = false
				}
			}
		}
		if st.finalSpeed > 0 {
			targetSpeed = st.finalSpeed
			st.hasRate = true
		}
		targetElapsed = st.finalElapsed
		if !st.saved && !a.statStart[m.ID].IsZero() && m.ID != "" && !isLocalMessage(m.ID) && a.store != nil {
			saveStat(int64(math.Round(targetTokens)))
			st.saved = true
		}
		// Older builds persisted only the output token count; migrate loaded
		// samples once so this row matches the usage modal and ledger.
		if st.saved && a.statStart[m.ID].IsZero() && totalTokens > 0 &&
			math.Abs(float64(st.tokens)-totalTokens) > 0.5 {
			st.tokens = float32(totalTokens)
			if st.finalElapsed > 0 {
				saveStat(int64(math.Round(totalTokens)))
			}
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
	if live || targetSpeed > 0 || st.hasRate {
		st.speed = approach(st.speed, targetSpeed)
	}
	if live || targetElapsed > 0 {
		st.elapsed = approach(st.elapsed, targetElapsed)
	}
	animating := st.tokens != prevTokens || st.speed != prevSpeed || st.elapsed != prevElapsed
	if live && time.Since(a.statsTickAt) > 32*time.Millisecond {
		a.statsTickAt = now
		time.AfterFunc(40*time.Millisecond, a.redraw)
	} else if animating && !live {
		time.AfterFunc(40*time.Millisecond, a.redraw)
	}
	if !live && !st.hasRate && totalTokens <= 0 {
		return
	}

	ui.Row(c).Key("stats:" + m.ID).AlignItems(ui.Center).Gap(6).Height(18).Children(func() {
		appIcon(c, iconSpark, 11, p.muted)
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
		if live && targetElapsed > 0.2 && outTokens > 0 {
			sep()
			speed := targetSpeed
			if speed <= 0 {
				speed = outTokens / targetElapsed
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
		if !live && totalTokens > 0 {
			sep()
			ui.Text(c, formatUsageThousands(int64(math.Round(totalTokens)))+".00 tokens").
				FontSize(11.5).TextColor(p.muted)
		}
		if (st.hasRate || live) && (st.elapsed > 0.05 || live) {
			sep()
			ui.Text(c, formatStatSeconds(float64(st.elapsed))).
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
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip(T("复制回答（含 Markdown / TeX 源码）")).
		Label(T("复制回答"))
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
		appIcon(c, icon, 14, fg)
		if copied {
			ui.Text(c, T("已复制")).FontSize(11.5).FontWeight(540).TextColor(fg)
		}
	})
	if btn.Clicked() {
		c.WriteClipboard(model.VisibleAssistantText(m.Text(), false))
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
