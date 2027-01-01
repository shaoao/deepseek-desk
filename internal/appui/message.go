package appui

import (
	"fmt"
	"log"
	"math"
	"runtime/debug"
	"sort"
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
					bubbleRad := float32(18)
					if p.paper {
						bubbleRad = 11
					}
					seed := uint32(0xB00 + rowKey*13)
					bubble.Draw(func(pt *ui.Painter, r ui.Rect) {
						if sendAnimFromComposer(style) && r.W > 2 && r.H > 2 {
							// Remember the bubble's full laid-out box (a tall bubble
							// may extend above the scrolled viewport) so the
							// overlay can land exactly on it.
							a.sendBubbleRect = r
						}
						sendAnimBackground(pt, r, p, style, t0, dur, bubbleRad)
					}).DrawOver(func(pt *ui.Painter, r ui.Rect) {
						if p.paper {
							// Paint the hand-drawn note treatment throughout the
							// send animation, fading in with the fill, so the
							// fresh bubble is hand-drawn from its first frame
							// instead of turning into pen and ink ~1s later.
							handPaintBubble(pt, p, r, 11, seed, handLineNormal, sendAnimHandAlpha(style, t0, dur))
						}
						sendAnimForeground(pt, r, p, style, t0, dur, text)
					})
				} else if p.paper {
					bubble.Background(p.userBubble).Radius(11)
					seed := uint32(0xB00 + rowKey*13)
					handOutlineHatch(bubble, p, 11, seed, handLineNormal)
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
	a.preservePreviousStats(m)
	trace := hasTrace(m)
	raw := model.VisibleAssistantText(m.Text(), m.Status == model.StatusStream)
	hasText := hasVisibleText(raw)
	live := m.Status == model.StatusStream && snap.Streaming
	ls := float32(snap.Settings.LetterSpacing)

	// Every regenerated answer stays reachable through the version pager at
	// the left of the action bar. Versions are chronological (oldest first),
	// and the server-selected current answer may be any of them when the
	// current_message_id points at an older branch. While streaming, the live
	// answer is always the one shown.
	vers := answerVersions(m)
	curIdx := answerVersionCurrentIdx(vers, m.ID)
	sel := curIdx
	if !live && len(vers) > 1 {
		sel = a.answerVersionSel(m.ID, len(vers), curIdx)
	} else if live && len(vers) > 1 {
		// While a (re)generated answer streams, the live answer is shown;
		// record that choice so the pager stays on it once the stream
		// finishes instead of snapping to something else.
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
	// Sequential version fade: while the outgoing page is still fading out,
	// keep drawing it; the new version replaces it only once it is gone.
	fadeOut := false
	dispSel := sel
	if !live && len(vers) > 1 {
		if st := a.verFades[m.ID]; st != nil && st.phase == 1 && st.from >= 0 && st.from < len(vers) {
			dispSel = st.from
			fadeOut = true
		}
	}
	view := vers[dispSel]
	latest := dispSel == curIdx

	ui.Row(c).Key(fmt.Sprintf("arow-%d", rowKey)).FillWidth().Justify(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MaxWidth(760).Gap(9).Children(func() {
			// The status capsule is intentionally omitted for a calmer,
			// minimal transcript. The copy action stays on the 已思考 line
			// when there is a trace, and on a slim right-aligned row when the
			// answer has no thinking block.
			if latest && !trace && hasText {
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

			renderBody := func() {
				if trace {
					a.renderTrace(c, p, snap, m, live, hasText, rowKey)
				}
				if hasText {
					a.mdRefMsg = m
					a.mdCtx = c
					if live {
						src := trimPartialRef(streamingSafeSource(raw))
						full := a.refSource(m.ID, src)
						cfg := outputReveal(snap.Settings)
						var rs *markdown.RevealState
						if outputAnimEnabled(snap.Settings) {
							// Keep the frontier per generation/row on the App so a
							// virtualized remount never replays revealed words,
							// while every other turn's queue is dropped.
							rs = a.revealSessionFor(revealKey(snap, rowKey), full)
						} else {
							a.revealDropAll()
						}
						a.md.Reveal = cfg
						a.md.RevealState = rs
						md := markdown.Stream(c, full, &a.md)
						a.md.RevealState = nil
						if ls != 0 {
							md.LetterSpacing(ls)
						}
					} else if a.isSpeaking(m.ID) || (a.readDemoMsg == m.ID && !a.readDemoAt.IsZero()) {
						a.md.RevealState = nil
						a.renderReadingAnswer(c, p, m, ls)
					} else {
						full := a.refSource(m.ID, raw)
						key := revealKey(snap, rowKey)
						// A normally finished answer lets the tail queued at the
						// end of the stream drain over View, within about a
						// second. Stopped, failed or rewritten answers drop
						// their queue: everything shown turns crisp at once.
						rs := a.revealResume(key, full, m.Status, snap.Settings)
						a.md.Reveal = outputReveal(snap.Settings)
						a.md.RevealState = rs
						md := markdown.View(c, full, &a.md)
						a.md.RevealState = nil
						if rs != nil && markdown.Revealed(md) {
							a.revealDrop(key)
						}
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
					a.renderActionsFor(c, p, snap, m, m, sel, len(vers))
					if latest && hasText && snap.Settings.FollowUps {
						if sugs := model.ParseFollowups(m.Text()); len(sugs) > 0 {
							a.renderFollowups(c, p, snap, m.ID, sugs, rowKey)
						}
					}
				}
			}
			// renderPrevBody shows an earlier version with the same action
			// bar as the live answer (pager, copy, like/dislike, read aloud,
			// share, usage, sources). Only actions that need a server message
			// id are disabled for locally synthesised history snapshots.
			renderPrevBody := func() {
				src := model.VisibleAssistantText(view.Text(), false)
				hasPrevText := hasVisibleText(src)
				if hasTrace(*view) {
					a.renderTrace(c, p, snap, *view, false, hasPrevText, rowKey)
				}
				if hasPrevText {
					a.mdRefMsg = *view
					a.mdCtx = c
					if a.isSpeaking(view.ID) || (a.readDemoMsg == view.ID && !a.readDemoAt.IsZero()) {
						a.md.RevealState = nil
						a.renderReadingAnswer(c, p, *view, ls)
					} else {
						a.md.RevealState = nil
						md := markdown.View(c, a.refSource(view.ID, src), &a.md)
						if ls != 0 {
							md.LetterSpacing(ls)
						}
					}
				} else {
					ui.Text(c, T("（此回答没有正文内容）")).FontSize(12).TextColor(p.faint)
				}
				if snap.Settings.ShowStats && (hasPrevText || hasTrace(*view)) {
					a.renderStats(c, p, snap, *view, false)
				}
				a.renderActionsFor(c, p, snap, m, *view, sel, len(vers))
			}
			if len(vers) <= 1 {
				renderBody()
				return
			}
			// The outer container keeps one identity across versions so the
			// answer's top edge never moves. The page node keeps a stable key
			// too: its opacity fades the old content out completely first, and
			// only then is the new version swapped in and faded back up, so the
			// two answers never overlap on screen.
			ui.Column(c).Key("ansv:" + m.ID).FillWidth().Gap(9).Children(func() {
				page := ui.Column(c).Key("ansv-page:" + m.ID).FillWidth().Gap(9)
				target := float32(1)
				anim := motionCrossfadeIn
				if fadeOut {
					target = 0
					anim = motionCrossfadeOut
				}
				page.Opacity(page.AnimateTo("ver-fade", target, anim))
				page.Children(func() {
					if latest {
						renderBody()
					} else {
						renderPrevBody()
					}
				})
			})
		})
	})
}

// answerVersions lists a message's regenerated answers oldest first,
// including the live message at its chronological position. Previous holds
// the other branches from the server (or local snapshots); AltAnswer keeps
// old cached transcripts (written before version history existed) readable.
func answerVersions(m model.Message) []*model.Message {
	cur := m
	cur.AltAnswer = nil
	cur.Previous = nil
	var out []*model.Message
	if len(m.Previous) > 0 {
		out = make([]*model.Message, 0, len(m.Previous)+1)
		for _, p := range m.Previous {
			if p != nil {
				out = append(out, p)
			}
		}
		if len(out) == 0 {
			return []*model.Message{&cur}
		}
		out = append(out, &cur)
	} else if m.AltAnswer != nil {
		out = []*model.Message{m.AltAnswer, &cur}
	} else {
		return []*model.Message{&cur}
	}
	// Server siblings carry their real creation times. Local snapshots and
	// legacy AltAnswer messages often share a timestamp (or have none), so a
	// stable sort preserves their original order.
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt < out[j].CreatedAt
	})
	return out
}

// answerVersionCurrentIdx finds the live message's index in the chronological
// version list. It is the server-selected answer, which is not necessarily
// the newest one when current_message_id points at an older branch.
func answerVersionCurrentIdx(vers []*model.Message, liveID string) int {
	for i, v := range vers {
		if v != nil && v.ID == liveID {
			return i
		}
	}
	if len(vers) == 0 {
		return 0
	}
	return len(vers) - 1
}

// preservePreviousStats carries the finished generation sample (speed,
// tokens, elapsed) of the live answer onto its newest archived version
// snapshot as soon as a regeneration starts. The live id's sample is
// overwritten when the new answer finishes, so without this copy paging back
// to an earlier version would lose its token stats. Snapshots created by
// collapsing server branches keep their own server ids (no ":vN" suffix);
// they already carry their usage breakdown and are left alone here.
func (a *App) preservePreviousStats(m model.Message) {
	if m.Status != model.StatusStream || len(m.Previous) == 0 {
		return
	}
	snap := m.Previous[len(m.Previous)-1]
	if snap == nil || snap.ID == "" {
		return
	}
	if !strings.HasSuffix(snap.ID, fmt.Sprintf(":v%d", len(m.Previous))) {
		return
	}
	if _, ok := a.genStats[snap.ID]; ok {
		return
	}
	g, ok := a.genStats[m.ID]
	if !ok || g.Speed <= 0 || g.Elapsed <= 0 {
		return
	}
	g.MessageID = snap.ID
	if a.genStats == nil {
		a.genStats = map[string]model.GenerationStat{}
	}
	a.genStats[snap.ID] = g
	if a.store != nil {
		_ = a.store.UpsertGenerationStat(g)
	}
}

// answerVersionSel returns the version index shown for a message. current is
// the index of the live/server-selected answer; a changed version count (a
// fresh regeneration appended or finished) snaps back to the current answer,
// otherwise the user's last choice sticks.
func (a *App) answerVersionSel(id string, total, current int) int {
	if a.answerVer == nil {
		a.answerVer = map[string]int{}
	}
	if a.answerVerTotal == nil {
		a.answerVerTotal = map[string]int{}
	}
	if current < 0 {
		current = 0
	}
	if current >= total {
		current = total - 1
	}
	sel, ok := a.answerVer[id]
	if !ok || a.answerVerTotal[id] != total {
		sel = current
		a.answerVer[id] = sel
		a.answerVerTotal[id] = total
		if a.verFades != nil {
			delete(a.verFades, id)
		}
	}
	if sel < 0 {
		sel = 0
	}
	if sel >= total {
		sel = total - 1
		a.answerVer[id] = sel
	}
	return sel
}

// answerSwitchDir reports which way the pager last moved for a message:
// +1 forward (toward newer answers), -1 back, 0 when never moved.
func (a *App) answerSwitchDir(id string) int {
	if a.answerVerDir == nil {
		return 0
	}
	return a.answerVerDir[id]
}

// versionFade tracks one sequential version switch: phase 1 renders the
// outgoing version (from) while its opacity animates down to zero; once that
// finishes phase 2 swaps to the new version (to) and fades it in.
type versionFade struct {
	from, to int
	phase    int
	token    int
	session  string
}

// cancelVersionFades invalidates every pending fade callback. Call it when
// the visible conversation changes (or the mini reader opens) so a timer
// started in one session can never hold or scroll another session's list.
func (a *App) cancelVersionFades() {
	if len(a.verFades) > 0 {
		a.verFades = map[string]*versionFade{}
	}
	a.verFadeSeq++
}

// setAnswerVersion switches a message to another answer version. The switch
// runs a sequential fade: the current page fades out in place, then the
// chosen version fades in. Viewing an earlier version never scrolls the chat
// list: it holds the exact place it was at.
func (a *App) setAnswerVersion(id string, idx, dir int) {
	if a.answerVer == nil {
		a.answerVer = map[string]int{}
	}
	if a.answerVerDir == nil {
		a.answerVerDir = map[string]int{}
	}
	from := a.answerVer[id]
	if st := a.verFades[id]; st != nil {
		if st.phase == 1 {
			from = st.from
		} else {
			from = st.to
		}
	}
	a.answerVer[id] = idx
	a.answerVerDir[id] = dir
	if from != idx {
		// Switching pages while a voice answer is playing would leave audio
		// running behind a page that no longer shows its stop control.
		a.stopRead()
	}
	if a.miniMode {
		// The mini reader renders its own list; switching versions there must
		// not freeze or touch the main transcript behind it.
		if a.verFades != nil {
			delete(a.verFades, id)
		}
		a.redraw()
		return
	}
	if from != idx {
		a.beginVersionFade(id, from, idx)
	} else if a.verFades != nil {
		// Back on the version already on screen: cancel any pending fade.
		delete(a.verFades, id)
	}
	// Switching versions — in either direction — freezes the transcript in
	// place: no follow-the-end and no bottom re-alignment, so the pager never
	// moves the content. Following resumes on sending, streaming, or 回到底部.
	a.listNoGlideUntil = time.Now().Add(motionCrossfadeOut.Duration + motionCrossfadeIn.Duration + 60*time.Millisecond)
	a.list.FollowAnimation = nil
	a.holdTranscriptVersion(id)
	a.redraw()
}

// holdTranscriptVersion freezes the transcript where it is while the user
// browses answer versions: FollowEnd off so it never re-pins the bottom,
// and HoldTail so a shorter version leaves blank space below instead of
// shifting the rows down.
func (a *App) holdTranscriptVersion(id string) {
	a.verHoldMsg = id
	a.list.FollowEnd = false
	a.list.HoldTail = true
	a.list.HoldPlace()
}

// beginVersionFade starts the fade-out phase for id and schedules the swap to
// the incoming version once the outgoing page has fully faded out.
func (a *App) beginVersionFade(id string, from, to int) {
	if a.verFades == nil {
		a.verFades = map[string]*versionFade{}
	}
	a.verFadeSeq++
	st := &versionFade{from: from, to: to, phase: 1, token: a.verFadeSeq, session: a.listSession}
	a.verFades[id] = st
	tok := st.token
	time.AfterFunc(motionCrossfadeOut.Duration, func() { a.versionFadeSwapIn(id, tok) })
}

// versionFadeSwapIn runs on the UI thread when the fade-out finished: it
// swaps the page to the target version, holds the list in place for earlier
// versions (or pins it to the end for the newest one), and starts fade-in.
func (a *App) versionFadeSwapIn(id string, token int) {
	a.runOnUI(func() { a.applyVersionFadeSwap(id, token) })
}

// applyVersionFadeSwap is the UI-thread half of versionFadeSwapIn.
func (a *App) applyVersionFadeSwap(id string, token int) {
	st := a.verFades[id]
	if st == nil || st.token != token || st.phase != 1 {
		return
	}
	if a.miniMode || st.session != a.listSession {
		delete(a.verFades, id)
		return
	}
	st.phase = 2
	a.listNoGlideUntil = time.Now().Add(motionCrossfadeIn.Duration + 60*time.Millisecond)
	a.list.FollowAnimation = nil
	a.holdTranscriptVersion(id)
	a.redraw()
	time.AfterFunc(motionCrossfadeIn.Duration, func() {
		a.runOnUI(func() {
			if cur := a.verFades[id]; cur != nil && cur.token == token && cur.phase == 2 {
				delete(a.verFades, id)
			}
		})
	})
}

// answerPager draws the compact "‹ 2 / 2 ›" version pager that sits at the
// far left of the action bar whenever an answer has earlier regenerations.
func (a *App) answerPager(c *ui.Context, p palette, id string, sel, total int) {
	if total < 2 {
		return
	}
	ui.Row(c).Key("anspager:" + id).Height(26).Shrink(0).AlignItems(ui.Center).Gap(0).Children(func() {
		a.versionArrow(c, p, "ver-prev:"+id, true, sel <= 0, func() {
			a.setAnswerVersion(id, sel-1, -1)
		})
		ui.Text(c, fmt.Sprintf("%d / %d", sel+1, total)).FontSize(12).FontWeight(540).
			LineHeight(1).TextColor(p.muted).MaxLines(1).Padding(0, 7)
		a.versionArrow(c, p, "ver-next:"+id, false, sel >= total-1, func() {
			a.setAnswerVersion(id, sel+1, 1)
		})
		ui.Box(c).Width(4)
	})
}

// versionArrow is the small chevron button flanking the version counter.
func (a *App) versionArrow(c *ui.Context, p palette, key string, left, disabled bool, onClick func()) ui.Element {
	tip := T("下一个回答")
	if left {
		tip = T("上一个回答")
	}
	btn := ui.Box(c).Key(key).Size(22, 24).Radius(6).Center().
		Cursor(ui.CursorPointer).Label(tip)
	if disabled {
		btn.Disabled(true)
	} else {
		btn.Tooltip(tip).OnClick(onClick)
	}
	hovered, pressed := btn.Hovered(), btn.Pressed()
	bgT := ui.Transparent
	fgT := p.muted
	if disabled {
		fgT = p.faint
	} else if hovered {
		bgT = p.surfaceHov
		fgT = p.text
	}
	bg := btn.AnimateColor("vbg", bgT, motionHover)
	fg := btn.AnimateColor("vfg", fgT, motionHover)
	sc := btn.AnimateTo("vpress", pressScale(pressed && !disabled), motionPress)
	btn.Background(bg).Scale(sc, sc).Opacity(pickF(disabled, 0.42, 1))
	if p.paper && hovered && !disabled {
		handOutline(btn, p, 8, handSeed(key), handLineSoft)
	}
	btn.Children(func() {
		ic := appIcon(c, iconChevron, 14, fg)
		if left {
			ic.Rotate(180)
		}
	})
	return btn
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

	// idleContentLen records the answer's content length while idle so a
	// later change (server history healing a stale partial, or a fresh
	// version being selected) discards measurements from other content.
	idleContentLen int
	idleContentSet bool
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
		// Rehydrate a persisted sample (kept on disk for 15 days) so switching
		// conversations or restarting still shows the original speed, tokens
		// and elapsed time for that answer.
		// Samples written by older builds used a UI frame clock that
		// under-counted elapsed time (showing 500-3000 tok/s); ignore those
		// impossible speeds instead of resurrecting them.
		if g, ok := a.genStats[m.ID]; ok && g.Speed > 0 && g.Elapsed > 0 && g.Speed <= 250 &&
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
	contentLen := 0
	for _, f := range m.Fragments {
		switch f.Type {
		case model.FragThink, model.FragRequest, model.FragResponse, model.FragTemplate:
			contentLen += len(f.Content)
		}
	}
	if !live && st.idleContentSet && st.idleContentLen != contentLen {
		// The answer changed while sitting idle (a stale partial answer was
		// healed from server history): drop the previous stream's speed and
		// elapsed instead of showing them over different content.
		st.tokens, st.speed, st.elapsed = 0, 0, 0
		st.hasRate, st.live, st.saved = false, false, false
		st.finalSpeed, st.finalElapsed, st.finalExact = 0, 0, false
		st.rateWindow, st.rateEMA = nil, 0
	}
	if live {
		st.idleContentSet = false
	} else {
		st.idleContentLen, st.idleContentSet = contentLen, true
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
	streamEndedHere := snap.StreamEndID != "" && snap.StreamEndID == m.ID
	if live {
		if !st.live && st.saved {
			// Regenerating streams the new answer into the same message id:
			// drop the replaced answer's saved sample so the fresh stream is
			// measured and persisted under that id instead of inheriting it.
			// preservePreviousStats already copied the old sample to the
			// archived version snapshot earlier in this frame.
			st.tokens, st.speed, st.elapsed = 0, 0, 0
			st.hasRate, st.saved = false, false
			st.finalSpeed, st.finalElapsed, st.finalExact = 0, 0, false
			st.rateWindow, st.rateEMA = nil, 0
		}
		// Elapsed time is the real wall-clock duration of the stream, the
		// same basis the server used, instead of a sum of UI frame gaps
		// (which collapsed long replies into a fraction of their time and
		// produced bogus 1,000+ tok/s speeds).
		start := snap.StreamStartedAt
		if start.IsZero() {
			if s0 := a.statStart[m.ID]; !s0.IsZero() {
				start = s0
			} else {
				a.statStart[m.ID] = now
				start = now
			}
		}
		targetElapsed = now.Sub(start).Seconds()
		if targetElapsed < 0.1 {
			targetElapsed = 0.1
		}
		// Honest average output rate: output tokens over true elapsed time.
		// The final exact usage count replaces the streaming estimate when
		// the usage breakdown lands.
		if outTokens > 0 {
			targetSpeed = outTokens / targetElapsed
		}
		st.finalElapsed = targetElapsed
		if targetSpeed > 0 {
			st.finalSpeed = targetSpeed
			st.finalExact = exactOut > 0
			st.hasRate = true
		}
		st.live = true
	} else {
		if st.live {
			st.live = false
			st.rateWindow = nil
			elapsed := st.finalElapsed
			if streamEndedHere && !snap.StreamEndedAt.IsZero() && !snap.StreamEndStarted.IsZero() {
				if d := snap.StreamEndedAt.Sub(snap.StreamEndStarted).Seconds(); d > 0.05 {
					elapsed = d
				}
			} else if s0 := a.statStart[m.ID]; !s0.IsZero() {
				if d := now.Sub(s0).Seconds(); d > 0.05 {
					elapsed = d
				}
			}
			st.finalElapsed = elapsed
			if elapsed > 0.15 && outTokens > 0 {
				st.finalSpeed = outTokens / elapsed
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
		if st.finalSpeed > 0 {
			targetSpeed = st.finalSpeed
			st.hasRate = true
		}
		targetElapsed = st.finalElapsed
		if !st.saved && st.finalSpeed > 0 && (streamEndedHere || !a.statStart[m.ID].IsZero()) &&
			m.ID != "" && !isLocalMessage(m.ID) && a.store != nil {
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
		appIcon(c, iconPencil, 11, p.muted)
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
			speed := float64(st.speed)
			if speed <= 0 {
				speed = targetSpeed
			}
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

// renderFollowups draws up to three clickable next-step chips under a
// completed answer. Chips wrap into rows based on an estimated text width,
// enter with a short stagger, and on click flash into an accent state for a
// beat before sending so the tap has visible, interruptible feedback.
func (a *App) renderFollowups(c *ui.Context, p palette, snap service.Snapshot, msgID string, sugs []string, rowKey int) {
	if len(sugs) == 0 {
		return
	}
	avail := a.contentPaneW - 80
	if avail <= 0 || avail > 720 {
		avail = 720
	}
	if avail < 280 {
		avail = 280
	}
	ui.Column(c).Key(fmt.Sprintf("followups:%s:%d", msgID, rowKey)).FillWidth().Gap(8).
		Margin(6, 0, 2, 0).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			appIcon(c, iconSpark, 12, p.accent)
			ui.Text(c, T("继续追问")).FontSize(11.5).FontWeight(580).LetterSpacing(0.2).TextColor(p.muted)
		})
		var cur []string
		curIdx := []int{}
		curW := float32(0)
		flush := func() {
			if len(cur) == 0 {
				return
			}
			row := cur
			idxs := curIdx
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				for j := range row {
					a.renderFollowupChip(c, p, snap, msgID, row[j], idxs[j], rowKey)
				}
			})
			cur = nil
			curIdx = nil
			curW = 0
		}
		for i, s := range sugs {
			w := float32(len([]rune(s)))*15 + 58
			if w > avail {
				w = avail
			}
			if len(cur) > 0 && curW+8+w > avail {
				flush()
			}
			cur = append(cur, s)
			curIdx = append(curIdx, i)
			if len(cur) > 1 {
				curW += 8
			}
			curW += w
		}
		flush()
	})
}

func (a *App) renderFollowupChip(c *ui.Context, p palette, snap service.Snapshot, msgID, text string, idx, rowKey int) {
	key := fmt.Sprintf("followup:%d:%s:%d:%s", rowKey, msgID, idx, text)
	delay := time.Duration(idx) * 55 * time.Millisecond
	if delay > 165*time.Millisecond {
		delay = 165 * time.Millisecond
	}
	picked := a.followupPick == key
	chip := ui.Row(c).Key("fup-chip:"+key).Height(36).Padding(0, 14).Radius(18).
		AlignItems(ui.Center).Gap(7).Cursor(ui.CursorPointer).Label(T("追问：") + text).
		Transition(ui.ElementTransition{
			Animation: &ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut, Delay: delay},
			Enter:     &ui.Motion{Y: 8, Opacity: 0, Scale: 0.96},
			Position:  true,
		})
	hovered, pressed := chip.Hovered(), chip.Pressed()
	bgT := p.surface
	borderT := p.border
	fgT := p.text
	if hovered {
		bgT = p.surfaceHov
		borderT = p.accent.Alpha(0.42)
	}
	if pressed || picked {
		bgT = p.accent.Alpha(0.13)
		borderT = p.accent.Alpha(0.72)
		fgT = p.accent
	}
	bg := chip.AnimateColor("fup-bg", bgT, motionHover)
	sc := chip.AnimateTo("fup-press", pressScale(pressed || picked), motionPress)
	chip.Background(bg).Scale(sc, sc)
	if p.paper {
		handOutline(chip, p, 18, handSeed("fup:"+key), handLineSoft)
	} else {
		chip.Border(1, borderT)
	}
	chip.OnClick(func() {
		if a.followupPick != "" && a.followupPick != key {
			return
		}
		a.followupPick = key
		a.followupPickAt = time.Now()
		a.redraw()
		win := a.win
		sess := snap.CurrentID
		time.AfterFunc(130*time.Millisecond, func() {
			if win == nil || win.IsDestroyed() {
				return
			}
			win.Update(func() {
				if a.followupPick != key {
					return
				}
				a.followupPick = ""
				a.followupPickAt = time.Time{}
				st := a.svc.Snapshot()
				if st.CurrentID == sess && !st.Streaming {
					a.submit(text)
				}
				a.redraw()
			})
		})
	})
	chip.Children(func() {
		appIcon(c, iconSpark, 13, pick(picked || hovered, p.accent, p.muted))
		ui.Text(c, text).FontSize(13).FontWeight(540).TextColor(fgT).MaxLines(1)
	})
}
