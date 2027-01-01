package appui

import (
	"strings"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
)

// answerIssueText turns the message's server hint or finish reason into one
// clear sentence shown under the answer, so a cut-off reply never looks like
// a finished one.
func answerIssueText(m model.Message) string {
	if s := strings.TrimSpace(m.Issue); s != "" {
		return s
	}
	switch strings.ToLower(strings.TrimSpace(m.FinishReason)) {
	case "length", "max_tokens", "max_output_tokens", "token_limit":
		return T("回答达到长度上限，内容还没有写完。")
	case "insufficient_system_resource", "server_busy", "busy", "overloaded":
		return T("服务器繁忙，本次回答被中断，内容可能不完整。")
	case "interrupted", "cancelled", "canceled", "aborted":
		return T("生成被中断，内容可能不完整。")
	case "content_filter", "sensitive", "safety":
		return T("内容被安全策略过滤，未能完整生成。")
	case "timeout":
		return T("生成超时，内容可能不完整。")
	case "network":
		return T("网络异常，回答被中断。")
	}
	switch m.Status {
	case model.StatusError:
		if s := strings.TrimSpace(m.Error); s != "" {
			return s
		}
		return T("回答生成失败，请重试。")
	case model.StatusStopped:
		return T("已停止生成。")
	case model.StatusTimeout:
		return T("生成超时，内容可能不完整。")
	case model.StatusFiltered:
		return T("内容被安全策略过滤。")
	}
	if !m.Completed && model.AnswerLooksTruncated(model.VisibleAssistantText(m.Text(), false)) {
		return T("回答似乎没有写完，内容可能不完整。")
	}
	return ""
}

// renderAnswerIssue draws the problem banner under an unfinished answer: the
// server's own hint (or a friendly reason), a warning glyph and a primary
// 继续生成 action. It is intentionally loud enough to notice at a glance.
func (a *App) renderAnswerIssue(c *ui.Context, p palette, snap service.Snapshot, m model.Message, live bool) {
	if live || m.Role != model.RoleAssistant {
		return
	}
	if !m.NeedsContinue() && m.Status != model.StatusFiltered {
		return
	}
	text := answerIssueText(m)
	if text == "" {
		return
	}
	danger := m.Status == model.StatusError || m.Status == model.StatusFiltered
	accent := p.warn
	if danger {
		accent = p.danger
	}
	hasBody := hasVisibleText(model.VisibleAssistantText(m.Text(), false)) || m.Thinking() != ""
	canAct := m.ID != "" && !isLocalMessage(m.ID) && !snap.Streaming
	// A refused continue cannot succeed on retry; offer regenerate instead.
	canContinue := hasBody && m.IssueKind != "cannot_continue"
	row := ui.Row(c).Key("issue:"+m.ID).FillWidth().Padding(10, 12, 10, 12).Radius(12).
		Gap(9).AlignItems(ui.Center).Background(accent.Alpha(0.10))
	// Blur in once when the turn just ended this way; history is crisp.
	a.revealLine(c, row, "issue:"+m.ID+":"+text, recentStreamEnd(snap, m))
	if p.paper {
		handOutline(row, p, 12, handSeed("issue:"+m.ID), handLineAccent)
	} else {
		row.Border(1, accent.Alpha(0.28))
	}
	row.Children(func() {
		appIcon(c, iconAlert, 16, accent)
		ui.Text(c, text).FontSize(12.5).LineHeight(1.5).TextColor(p.text).Grow(1).Selectable()
		if canAct && canContinue {
			a.issueActionButton(c, p, "issue-continue", T("继续生成"), T("从被中断处继续生成"), func() {
				if a.svc.ContinueGeneration(snap.CurrentID, m.ID) {
					a.afterMessageChanged()
				}
			})
		} else if canAct && (m.Status == model.StatusError || m.IssueKind == "cannot_continue") {
			a.issueActionButton(c, p, "issue-retry", T("重新生成"), T("重新生成这条回答"), func() {
				if a.svc.Regenerate(snap.CurrentID, m.ID) {
					a.afterMessageChanged()
				}
			})
		}
	})
}

func (a *App) issueActionButton(c *ui.Context, p palette, key, label, tip string, onClick func()) {
	btn := ui.Row(c).Key(key).Height(28).Padding(0, 11).Radius(8).Gap(5).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label).Tooltip(tip).OnClick(onClick)
	bgT := p.accent
	if btn.Hovered() {
		bgT = p.accentHover
	}
	bg := btn.AnimateColor("issue-btn-bg", bgT, motionHover)
	fg := btn.AnimateColor("issue-btn-fg", p.accentInk, motionHover)
	sc := btn.AnimateTo("issue-btn-press", pressScale(btn.Pressed()), motionPress)
	btn.Background(bg).Scale(sc, sc)
	btn.Children(func() {
		appIcon(c, iconPlay, 11, fg)
		ui.Text(c, label).FontSize(12).FontWeight(580).TextColor(fg)
	})
}
