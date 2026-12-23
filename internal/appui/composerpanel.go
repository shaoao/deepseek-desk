package appui

import (
	"strings"
	"time"
	"unicode"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
)

// composerEdit is a text replacement queued from a click or key handler and
// applied to the composer's TextArea at the start of the next frame, through
// its undo-aware ReplaceText so the caret lands right after the insertion.
type composerEdit struct {
	set    bool
	start  int
	end    int
	insert string
}

// queueComposerEdit schedules a replacement of runes [start,end) with insert.
func (a *App) queueComposerEdit(start, end int, insert string) {
	a.pendingEdit = composerEdit{set: true, start: start, end: end, insert: insert}
	a.redraw()
}

// composerTokenBeforeCaret returns the whitespace-delimited token ending at
// caret and where it starts, when it begins with '@' or '/' at the start of
// the input or after whitespace.
func composerTokenBeforeCaret(input string, caret int) (token string, start int, ok bool) {
	r := []rune(input)
	if caret > len(r) {
		caret = len(r)
	}
	if caret <= 0 {
		return "", 0, false
	}
	i := caret
	for i > 0 && !unicode.IsSpace(r[i-1]) {
		i--
	}
	if i == caret {
		return "", 0, false
	}
	if r[i] != '@' && r[i] != '/' {
		return "", 0, false
	}
	if i > 0 && !unicode.IsSpace(r[i-1]) {
		return "", 0, false
	}
	return string(r[i:caret]), i, true
}

// syncComposerTriggers inspects what is being typed before the caret and
// opens, updates or closes the @-mention and /-command panels. It returns
// true when the panel state changed, so the caller can request another frame.
func (a *App) syncComposerTriggers(input string, caret int) bool {
	tok, start, ok := composerTokenBeforeCaret(input, caret)
	if ok && a.triggerSuppress != "" && tok == a.triggerSuppress {
		// The token was just inserted by an accepted command; keep it quiet
		// until the user types something else.
		return false
	}
	if ok {
		a.triggerSuppress = ""
	}
	changed := false
	if ok && strings.HasPrefix(tok, "@") {
		q := tok[1:]
		if !a.mentionOpen || a.mentionQuery != q || a.mentionAnchor != start {
			changed = !a.mentionOpen || a.mentionQuery != q
			a.mentionOpen = true
			a.mentionQuery = q
			a.mentionAnchor = start
			a.mentionCaret = caret
			if changed {
				a.mentionIdx = 0
			}
		}
		if a.slashOpen {
			a.slashOpen = false
			changed = true
		}
		return changed
	}
	if ok && strings.HasPrefix(tok, "/") {
		q := tok[1:]
		if !a.slashOpen || a.slashQuery != q || a.slashAnchor != start {
			changed = !a.slashOpen || a.slashQuery != q
			a.slashOpen = true
			a.slashQuery = q
			a.slashAnchor = start
			a.slashCaret = caret
			if changed {
				a.slashIdx = 0
			}
		}
		if a.mentionOpen {
			a.mentionOpen = false
			changed = true
		}
		return changed
	}
	if a.mentionOpen || a.slashOpen {
		a.mentionOpen, a.slashOpen = false, false
		return true
	}
	return false
}

// mentionItems lists the conversations that can be referenced with @,
// filtered by query and capped to the rows the panel shows.
func (a *App) mentionItems(snap service.Snapshot, query string) []model.Session {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]model.Session, 0, 8)
	for _, s := range snap.Sessions {
		if s.Draft || s.ID == "" || s.ID == snap.CurrentID {
			continue
		}
		title := s.DisplayTitle()
		if q != "" && !strings.Contains(strings.ToLower(title), q) {
			continue
		}
		out = append(out, s)
		if len(out) >= 8 {
			break
		}
	}
	return out
}

// slashItems lists the / commands matching query: name or title prefix
// matches first, then substring matches.
func (a *App) slashItems(snap service.Snapshot, query string) []model.Shortcut {
	q := strings.ToLower(strings.TrimSpace(query))
	var head, tail []model.Shortcut
	for _, c := range snap.Shortcuts {
		if q == "" {
			head = append(head, c)
			continue
		}
		name, title := strings.ToLower(c.Name), strings.ToLower(c.Title)
		switch {
		case strings.HasPrefix(name, q) || strings.HasPrefix(title, q):
			head = append(head, c)
		case strings.Contains(name, q) || strings.Contains(title, q):
			tail = append(tail, c)
		}
	}
	out := append(head, tail...)
	if len(out) > 8 {
		out = out[:8]
	}
	return out
}

func clampIdx(i, n int) int {
	if n <= 0 {
		return 0
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

// composerTriggerPanel renders the @-mention or /-command list above the
// composer card.
func (a *App) composerTriggerPanel(c *ui.Context, p palette, snap service.Snapshot) {
	if a.mentionOpen {
		items := a.mentionItems(snap, a.mentionQuery)
		a.mentionIdx = clampIdx(a.mentionIdx, len(items))
		panel := ui.Column(c).Key("mention-panel").FillWidth().Background(p.surface).
			Border(1, p.borderStrong).Radius(16).Padding(6, 6, 6, 6).Gap(1).
			Shadow(0, 12, 34, 0, shadowColor(p, 0.34)).Clip()
		panel.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(5, 10, 5, 10).Children(func() {
				ui.Icon(c, iconChat).Size(12, 12).TextColor(p.faint)
				ui.Text(c, "引用其他会话").FontSize(11).FontWeight(600).TextColor(p.faint).Grow(1)
				ui.Text(c, "↑↓ 选择 · Enter 确认 · Esc 取消").FontSize(10.5).TextColor(p.faint)
			})
			if len(items) == 0 {
				ui.Text(c, "没有匹配的会话").FontSize(12.5).TextColor(p.muted).Padding(8, 10)
				return
			}
			for i, s := range items {
				i, s := i, s
				selected := i == a.mentionIdx
				row := ui.Row(c).Key("mention:"+s.ID).FillWidth().Height(38).AlignItems(ui.Center).Gap(10).
					Padding(0, 10).Radius(10).Cursor(ui.CursorPointer).Label(s.DisplayTitle()).
					OnClick(func() {
						a.acceptMention(s)
					})
				bg := ui.Transparent
				if selected {
					bg = p.accent.Alpha(0.14)
				} else if row.Hovered() {
					bg = p.surfaceHov
				}
				row.Background(row.AnimateColor("mention-bg", bg, motionHover))
				row.Children(func() {
					fg := p.muted
					if selected {
						fg = p.accent
					}
					ui.Icon(c, iconChat).Size(14, 14).TextColor(fg)
					ui.Text(c, s.DisplayTitle()).FontSize(13).FontWeight(540).
						TextColor(pickColor(selected, p.accent, p.text)).Grow(1).MaxLines(1)
					ui.Text(c, shortTimeLabel(s.UpdatedAt)).FontSize(10.5).TextColor(p.faint)
				})
			}
		})
		return
	}
	if a.slashOpen {
		items := a.slashItems(snap, a.slashQuery)
		a.slashIdx = clampIdx(a.slashIdx, len(items))
		panel := ui.Column(c).Key("slash-panel").FillWidth().Background(p.surface).
			Border(1, p.borderStrong).Radius(16).Padding(6, 6, 6, 6).Gap(1).
			Shadow(0, 12, 34, 0, shadowColor(p, 0.34)).Clip()
		panel.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(5, 10, 5, 10).Children(func() {
				ui.Icon(c, iconTerminal).Size(12, 12).TextColor(p.faint)
				ui.Text(c, "快捷指令").FontSize(11).FontWeight(600).TextColor(p.faint).Grow(1)
				ui.Text(c, "↑↓ 选择 · Enter 插入 · Esc 取消").FontSize(10.5).TextColor(p.faint)
			})
			if len(items) == 0 {
				ui.Text(c, "没有匹配的快捷指令，可在 设置 → 快捷指令 中添加").FontSize(12.5).TextColor(p.muted).Padding(8, 10)
				return
			}
			for i, sc := range items {
				i, sc := i, sc
				selected := i == a.slashIdx
				row := ui.Row(c).Key("slash:"+sc.Name).FillWidth().MinHeight(38).AlignItems(ui.Center).Gap(10).
					Padding(5, 10).Radius(10).Cursor(ui.CursorPointer).Label("/" + sc.Name + " " + sc.Title).
					OnClick(func() { a.acceptShortcut(sc) })
				bg := ui.Transparent
				if selected {
					bg = p.accent.Alpha(0.14)
				} else if row.Hovered() {
					bg = p.surfaceHov
				}
				row.Background(row.AnimateColor("slash-bg", bg, motionHover))
				row.Children(func() {
					fg := p.muted
					if selected {
						fg = p.accent
					}
					ui.Text(c, "/"+sc.Name).Font(cardCodeFont(p)).FontSize(12.5).FontWeight(560).TextColor(fg)
					ui.Text(c, sc.Title).FontSize(12.5).FontWeight(540).
						TextColor(pickColor(selected, p.accent, p.text))
					ui.Text(c, firstLine(sc.Body)).FontSize(11).TextColor(p.faint).Grow(1).MaxLines(1)
				})
			}
		})
	}
}

// acceptMention queues the insertion of an @-mention for session s and keeps
// its excerpt for the next send.
func (a *App) acceptMention(s model.Session) {
	ref, ok := a.svc.SessionRef(s.ID)
	if !ok {
		a.showToast("该会话没有可引用的内容")
		return
	}
	title := s.DisplayTitle()
	insert := "@" + title + " "
	a.mentionOpen = false
	a.triggerSuppress = "@" + title
	dup := false
	for i := range a.mentionRefs {
		if a.mentionRefs[i].Title == ref.Title {
			a.mentionRefs[i] = ref
			dup = true
			break
		}
	}
	if !dup {
		a.mentionRefs = append(a.mentionRefs, ref)
	}
	a.queueComposerEdit(a.mentionAnchor, a.mentionCaret, insert)
}

// acceptShortcut queues the insertion of a shortcut's body in place of the
// /command token being typed.
func (a *App) acceptShortcut(sc model.Shortcut) {
	a.slashOpen = false
	a.triggerSuppress = "/" + sc.Name
	a.queueComposerEdit(a.slashAnchor, a.slashCaret, sc.Body)
}

// acceptComposerTrigger applies the highlighted panel item from the keyboard
// (Enter / Tab). It returns false when there is nothing to accept.
func (a *App) acceptComposerTrigger(k ui.TextKey, snap service.Snapshot) bool {
	if a.mentionOpen {
		items := a.mentionItems(snap, a.mentionQuery)
		if len(items) == 0 {
			a.mentionOpen = false
			return false
		}
		a.acceptMention(items[clampIdx(a.mentionIdx, len(items))])
		return true
	}
	if a.slashOpen {
		items := a.slashItems(snap, a.slashQuery)
		if len(items) == 0 {
			a.slashOpen = false
			return false
		}
		a.acceptShortcut(items[clampIdx(a.slashIdx, len(items))])
		return true
	}
	return false
}

// activeMentionRefs returns the referenced conversations whose @title token
// still appears in the text about to be sent.
func (a *App) activeMentionRefs(visible string) []model.RefSession {
	if len(a.mentionRefs) == 0 {
		return nil
	}
	var out []model.RefSession
	seen := map[string]bool{}
	for _, ref := range a.mentionRefs {
		if seen[ref.Title] || !strings.Contains(visible, "@"+ref.Title) {
			continue
		}
		seen[ref.Title] = true
		out = append(out, ref)
	}
	return out
}

// firstLine returns the first non-empty line of s, trimmed for a one-line
// preview.
func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			if r := []rune(t); len(r) > 46 {
				return string(r[:46]) + "…"
			}
			return t
		}
	}
	return ""
}

// shortTimeLabel formats a millisecond timestamp for compact lists.
func shortTimeLabel(ms int64) string {
	if ms <= 0 {
		return ""
	}
	t := time.UnixMilli(ms)
	now := time.Now()
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	today := time.Date(y2, m2, d2, 0, 0, 0, 0, now.Location())
	day := time.Date(y1, m1, d1, 0, 0, 0, 0, now.Location())
	switch {
	case day.Equal(today):
		return t.Format("15:04")
	case day.Equal(today.AddDate(0, 0, -1)):
		return "昨天"
	case y1 == y2:
		return t.Format("01-02")
	default:
		return t.Format("2006-01-02")
	}
}
