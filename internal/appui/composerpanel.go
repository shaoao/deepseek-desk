package appui

import (
	"context"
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
	// The token starts at the first '@' or '/' in the word whose preceding
	// character allows a trigger (start, whitespace, punctuation or CJK).
	for j := i; j < caret; j++ {
		if r[j] != '@' && r[j] != '/' {
			continue
		}
		valid := true
		if j > 0 {
			prev := r[j-1]
			if r[j] == '/' {
				valid = unicode.IsSpace(prev)
			} else if prev < 128 && (unicode.IsLetter(prev) || unicode.IsDigit(prev) || prev == '_' || prev == '@' || prev == '/') {
				// An ASCII word before '@' reads as an email address; after a
				// space, punctuation or Chinese text it opens the mention panel.
				valid = false
			}
		}
		if valid {
			return string(r[j:caret]), j, true
		}
	}
	return "", 0, false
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
		if a.triggerDismiss && start == a.triggerDismissStart {
			// The user dismissed this trigger (Esc or click outside). Keep it
			// closed while they keep editing the same token instead of
			// reopening on the very next frame and swallowing clicks.
			return false
		}
		a.triggerDismiss = false
		a.triggerDismissStart = -1
	} else {
		a.triggerDismiss = false
		a.triggerDismissStart = -1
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
				a.composerPanelScroll.Y = 0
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
				a.composerPanelScroll.Y = 0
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

// mentionItems lists every conversation that can be referenced with @,
// filtered by query. The panel scrolls, so all conversations are reachable.
func (a *App) mentionItems(snap service.Snapshot, query string) []model.Session {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]model.Session, 0, len(snap.Sessions))
	for _, s := range snap.Sessions {
		if s.Draft || s.ID == "" {
			continue
		}
		title := s.DisplayTitle()
		if q != "" && !strings.Contains(strings.ToLower(title), q) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// slashItems lists every / command matching query: name or title prefix
// matches first, then substring matches. With an empty query the four most
// recently used commands are pinned at the top, then the rest in saved order.
func (a *App) slashItems(snap service.Snapshot, query string) []model.Shortcut {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]model.Shortcut, 0, len(snap.Shortcuts))
	if q == "" {
		byName := make(map[string]model.Shortcut, len(snap.Shortcuts))
		for _, c := range snap.Shortcuts {
			byName[c.Name] = c
		}
		seen := make(map[string]bool, 4)
		for _, name := range snap.RecentShortcuts {
			if len(out) >= 4 {
				break
			}
			if c, ok := byName[name]; ok && !seen[c.Name] {
				out = append(out, c)
				seen[c.Name] = true
			}
		}
		for _, c := range snap.Shortcuts {
			if !seen[c.Name] {
				out = append(out, c)
			}
		}
		return out
	}
	var head, tail []model.Shortcut
	for _, c := range snap.Shortcuts {
		name, title := strings.ToLower(c.Name), strings.ToLower(c.Title)
		switch {
		case strings.HasPrefix(name, q) || strings.HasPrefix(title, q):
			head = append(head, c)
		case strings.Contains(name, q) || strings.Contains(title, q):
			tail = append(tail, c)
		}
	}
	out = append(head, tail...)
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

// composerTriggerRowH is the height of one panel row, used to keep the
// keyboard-highlighted row in view while scrolling long conversation lists.
const composerTriggerRowH = 38

// closeComposerTriggerPanel dismisses the @ / panel. The trigger at the
// caret is remembered so the next frame's sync does not immediately reopen
// the panel while the slash/@ text is still in the input.
func (a *App) closeComposerTriggerPanel() {
	if a.slashOpen {
		a.triggerDismiss = true
		a.triggerDismissStart = a.slashAnchor
	} else if a.mentionOpen {
		a.triggerDismiss = true
		a.triggerDismissStart = a.mentionAnchor
	}
	if a.mentionOpen || a.slashOpen {
		a.mentionOpen, a.slashOpen = false, false
		a.redraw()
	}
}

// ensureComposerSelectionVisible scrolls the panel so the highlighted row is
// in view as the user moves with the arrow keys.
func (a *App) ensureComposerSelectionVisible(idx int) {
	const visibleRows = 7.5
	y := a.composerPanelScroll.Y
	top := float32(idx) * composerTriggerRowH
	bottom := top + composerTriggerRowH
	if top < y {
		y = top
	}
	if bottom > y+visibleRows*composerTriggerRowH {
		y = bottom - visibleRows*composerTriggerRowH
	}
	if y < 0 {
		y = 0
	}
	if y != a.composerPanelScroll.Y {
		a.composerPanelScroll.ScrollTo(0, y, motionHover)
	}
}

// composerTriggerOverlay renders the @-mention or /-command list as a
// floating panel above the composer card. It never takes layout space from
// the transcript, so opening it cannot push the conversation upward; it rises
// into place with a spring and fades out in place.
func (a *App) composerTriggerOverlay(c *ui.Context, p palette, snap service.Snapshot) {
	kind := a.composerPanelKind
	if a.mentionOpen {
		kind = "mention"
	} else if a.slashOpen {
		kind = "slash"
	}
	if kind == "" {
		return
	}
	open := a.mentionOpen || a.slashOpen
	if open {
		a.composerPanelKind = kind
	}
	rect := a.composerCardRect
	if rect.W <= 1 || rect.H <= 0 {
		if !open {
			a.composerPanelKind = ""
		}
		return
	}
	target := float32(0)
	anim := motionModalOut
	if open {
		target = 1
		anim = motionModalIn
	}
	layer := ui.Box(c).Key("composer-trigger-layer").Absolute().Left(0).Top(0).Right(0).Bottom(0)
	layer.IgnoreInput(!open)
	if open {
		layer.OnClick(func() { a.closeComposerTriggerPanel() })
	}
	layer.Children(func() {
		wh := float32(0)
		if a.win != nil {
			if _, h := a.win.Size(); h > 0 {
				wh = float32(h)
			}
		}
		bottom := wh - rect.Y + 8
		if wh <= 0 || bottom < 0 {
			bottom = 96
		}
		panel := ui.Column(c).Key("composer-trigger-panel").Absolute().Left(rect.X).Width(rect.W).
			Bottom(bottom).Background(p.surface).Radius(16).
			Padding(6, 6, 6, 6).Gap(1).
			Shadow(0, 12, 34, 0, shadowColor(p, 0.34)).Clip()
		if p.paper {
			panel.Background(p.bg)
			handOutline(panel, p, 16, 0xC0A1, handLineStrong)
		} else {
			panel.Border(1, p.borderStrong)
		}
		t := panel.AnimateTo("ct-open", target, anim)
		panel.Opacity(clamp01(t)).Scale(0.97+0.03*t, 0.97+0.03*t).Translate(0, (1-t)*8).
			IgnoreInput(t < 0.5)
		if t <= 0.002 && !open {
			a.composerPanelKind = ""
			return
		}
		panel.OnClick(func() {})
		if kind == "mention" {
			a.mentionPanelContent(c, p, snap, panel)
		} else {
			a.slashPanelContent(c, p, snap, panel)
		}
	})
}

// mentionPanelContent fills the floating panel with matching conversations.
func (a *App) mentionPanelContent(c *ui.Context, p palette, snap service.Snapshot, panel ui.Element) {
	items := a.mentionItems(snap, a.mentionQuery)
	a.mentionIdx = clampIdx(a.mentionIdx, len(items))
	panel.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(5, 10, 5, 10).Children(func() {
			appIcon(c, iconChat, 12, p.faint)
			ui.Text(c, T("引用会话")).FontSize(11).FontWeight(600).TextColor(p.faint)
			if len(items) > 0 {
				ui.Text(c, strconvItoa(len(items))).FontSize(10.5).TextColor(p.faint)
			}
			ui.Spacer(c)
			ui.Text(c, T("↑↓ 选择 · Enter 确认 · Esc 取消")).FontSize(10.5).TextColor(p.faint)
		})
		if len(items) == 0 {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(3).Padding(16, 12).Children(func() {
				ui.Text(c, T("没有匹配的会话")).FontSize(12.5).TextColor(p.muted)
				if a.mentionQuery != "" {
					ui.Text(c, T("换个关键词，或清空 @ 后查看全部会话")).FontSize(11).TextColor(p.faint)
				}
			})
			return
		}
		ui.Scroll(c).Key("mention-scroll").FillWidth().MaxHeight(300).
			TrackScroll(&a.composerPanelScroll).
			ScrollbarStyle(ui.ScrollbarStyle{
				ThumbWidth: 5, TrackWidth: 9, MinLength: 30, Flush: true,
				Thumb: p.scrollThumb, Hover: p.scrollThumbActive, Active: p.scrollThumbActive,
			}).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for i, s := range items {
					i, s := i, s
					selected := i == a.mentionIdx
					row := ui.Row(c).Key("mention:"+s.ID).FillWidth().Height(composerTriggerRowH).
						AlignItems(ui.Center).Gap(10).Padding(0, 10).Radius(10).
						Cursor(ui.CursorPointer).Label(s.DisplayTitle()).
						OnClick(func() { a.acceptMention(s) })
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
						appIcon(c, iconChat, 14, fg)
						ui.Text(c, s.DisplayTitle()).FontSize(13).FontWeight(540).
							TextColor(pickColor(selected, p.accent, p.text)).Grow(1).MaxLines(1)
						if s.ID == snap.CurrentID {
							ui.Text(c, T("当前")).FontSize(10).FontWeight(560).TextColor(p.faint).
								Background(p.surfaceHov).Padding(1, 6).Radius(6)
						}
						ui.Text(c, shortTimeLabel(s.UpdatedAt)).FontSize(10.5).TextColor(p.faint)
					})
				}
			})
		})
	})
}

// slashPanelContent fills the floating panel with / shortcuts.
func (a *App) slashPanelContent(c *ui.Context, p palette, snap service.Snapshot, panel ui.Element) {
	items := a.slashItems(snap, a.slashQuery)
	a.slashIdx = clampIdx(a.slashIdx, len(items))
	panel.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(5, 10, 5, 10).Children(func() {
			appIcon(c, iconTerminal, 12, p.faint)
			ui.Text(c, T("指令")).FontSize(11).FontWeight(600).TextColor(p.faint).Grow(1)
			ui.Text(c, T("↑↓ 选择 · Enter 选择 · Esc 取消")).FontSize(10.5).TextColor(p.faint)
		})
		if len(items) == 0 {
			ui.Text(c, T("没有匹配的指令，可在 设置 → 指令 中添加")).FontSize(12.5).TextColor(p.muted).Padding(8, 10)
			return
		}
		ui.Scroll(c).Key("slash-scroll").FillWidth().MaxHeight(300).
			TrackScroll(&a.composerPanelScroll).
			ScrollbarStyle(ui.ScrollbarStyle{
				ThumbWidth: 5, TrackWidth: 9, MinLength: 30, Flush: true,
				Thumb: p.scrollThumb, Hover: p.scrollThumbActive, Active: p.scrollThumbActive,
			}).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for i, sc := range items {
					i, sc := i, sc
					selected := i == a.slashIdx
					row := ui.Row(c).Key("slash:"+sc.Name).FillWidth().MinHeight(composerTriggerRowH).
						AlignItems(ui.Center).Gap(10).Padding(5, 10).Radius(10).
						Cursor(ui.CursorPointer).Label("/" + sc.Name + " " + sc.Title).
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
						ui.Text(c, T(sc.Title)).FontSize(12.5).FontWeight(540).
							TextColor(pickColor(selected, p.accent, p.text))
						ui.Text(c, T(firstLine(sc.Body))).FontSize(11).TextColor(p.faint).Grow(1).MaxLines(1)
					})
				}
			})
		})
	})
}

// acceptMention turns the @-query token into a referenced-conversation chip
// inside the composer and keeps its excerpt for the next send. The chip shows
// at once; when the conversation is not cached locally its excerpt is fetched
// from the server in the background.
func (a *App) acceptMention(s model.Session) {
	title := s.DisplayTitle()
	a.mentionOpen = false
	a.triggerSuppress = ""
	a.triggerDismiss = false
	a.triggerDismissStart = -1
	if ref, ok := a.svc.SessionRef(s.ID); ok {
		ref.Title = title
		a.upsertMentionRef(ref)
	} else {
		a.upsertMentionRef(model.RefSession{Title: title})
		go a.resolveMentionRefAsync(s, title)
	}
	// Drop the "@query" token from the input text; the chip represents it.
	a.queueComposerEdit(a.mentionAnchor, a.mentionCaret, "")
}

// upsertMentionRef adds or refreshes a referenced conversation chip.
func (a *App) upsertMentionRef(ref model.RefSession) {
	for i := range a.mentionRefs {
		if a.mentionRefs[i].Title == ref.Title {
			a.mentionRefs[i] = ref
			return
		}
	}
	a.mentionRefs = append(a.mentionRefs, ref)
}

// hasMentionRef reports whether a chip for title is still in the composer.
func (a *App) hasMentionRef(title string) bool {
	for i := range a.mentionRefs {
		if a.mentionRefs[i].Title == title {
			return true
		}
	}
	return false
}

// removeMentionRef drops one referenced-conversation chip by index.
func (a *App) removeMentionRef(i int) {
	if i < 0 || i >= len(a.mentionRefs) {
		return
	}
	a.mentionRefs = append(a.mentionRefs[:i], a.mentionRefs[i+1:]...)
	a.redraw()
}

// dropMentionRef drops the chip with the given title (used when its excerpt
// cannot be read from the server).
func (a *App) dropMentionRef(title string) {
	for i := range a.mentionRefs {
		if a.mentionRefs[i].Title == title {
			a.mentionRefs = append(a.mentionRefs[:i], a.mentionRefs[i+1:]...)
			return
		}
	}
}

// resolveMentionRefAsync fetches a referenced conversation's excerpt from the
// server when it is not in the local cache yet.
func (a *App) resolveMentionRefAsync(s model.Session, title string) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	ref, ok := a.svc.FetchSessionRef(ctx, s.ID)
	win := a.win
	if win == nil || win.IsDestroyed() {
		return
	}
	win.Update(func() {
		if !a.hasMentionRef(title) {
			return
		}
		if !ok {
			a.dropMentionRef(title)
			a.showToast(T("无法读取该会话的内容，请先打开它一次"))
			a.redraw()
			return
		}
		ref.Title = title
		a.upsertMentionRef(ref)
		a.redraw()
	})
}

// composerChip is a /-command chosen into the composer: it sits inside the
// input card as a compact icon + title token, and its instruction text is
// prepended to the message only when the message is sent.
type composerChip struct {
	Name  string
	Title string
	Body  string
	Icon  *iconDef
}

// shortcutIcon picks a quiet icon for a shortcut from its name or title, so
// each chip reads at a glance without any configuration.
func shortcutIcon(sc model.Shortcut) *iconDef {
	key := strings.ToLower(sc.Name + " " + sc.Title)
	switch {
	case strings.Contains(key, "trans"), strings.Contains(key, "译"):
		return iconGlobe
	case strings.Contains(key, "summary"), strings.Contains(key, "总结"), strings.Contains(key, "摘要"):
		return iconSliders
	case strings.Contains(key, "explain"), strings.Contains(key, "解释"), strings.Contains(key, "code"):
		return iconCode
	case strings.Contains(key, "polish"), strings.Contains(key, "润色"), strings.Contains(key, "改写"):
		return iconPencil
	case strings.Contains(key, "plan"), strings.Contains(key, "计划"), strings.Contains(key, "拆解"):
		return iconSpark
	case strings.Contains(key, "search"), strings.Contains(key, "搜索"):
		return iconSearch
	}
	return iconTerminal
}

// acceptShortcut removes the /command token being typed and adds the
// shortcut as a chip inside the composer instead of inserting its body.
func (a *App) acceptShortcut(sc model.Shortcut) {
	a.slashOpen = false
	a.triggerSuppress = ""
	a.triggerDismiss = false
	a.triggerDismissStart = -1
	if a.svc != nil {
		a.svc.MarkShortcutUsed(sc.Name)
	}
	title := strings.TrimSpace(sc.Title)
	if title == "" {
		title = sc.Name
	}
	chip := composerChip{Name: sc.Name, Title: title, Body: sc.Body, Icon: shortcutIcon(sc)}
	found := false
	for i := range a.composerChips {
		if a.composerChips[i].Name == sc.Name {
			a.composerChips[i] = chip
			found = true
			break
		}
	}
	if !found {
		a.composerChips = append(a.composerChips, chip)
	}
	// Drop the "/query" token from the input text; the chip represents it.
	a.queueComposerEdit(a.slashAnchor, a.slashCaret, "")
}

// removeComposerChip drops one chip by index.
func (a *App) removeComposerChip(i int) {
	if i < 0 || i >= len(a.composerChips) {
		return
	}
	a.composerChips = append(a.composerChips[:i], a.composerChips[i+1:]...)
	a.redraw()
}

// composerChipPrompt returns the instructions of the active chips joined in
// order, ready to prepend to the outgoing message.
func (a *App) composerChipPrompt() string {
	if len(a.composerChips) == 0 {
		return ""
	}
	parts := make([]string, 0, len(a.composerChips))
	for _, ch := range a.composerChips {
		if b := strings.TrimSpace(ch.Body); b != "" {
			parts = append(parts, b)
		}
	}
	return strings.Join(parts, "\n\n")
}

// composerChipsRow renders the chosen shortcut chips and referenced-session
// chips inside the composer card, above the text input. The two kinds share
// one wrapped row but differ in shape and colour: shortcuts are accent-tinted
// pills with an icon, references are neutral rounded tags led by "@".
func (a *App) composerChipsRow(c *ui.Context, p palette) {
	if len(a.composerChips) == 0 && len(a.mentionRefs) == 0 {
		return
	}
	ui.Row(c).Key("composer-chips").Wrap().Gap(6).FillWidth().Padding(4, 6, 2, 2).Children(func() {
		for i, ch := range a.composerChips {
			i, ch := i, ch
			chip := ui.Row(c).Key("chip:"+ch.Name).Height(26).Padding(0, 4, 0, 9).Radius(13).
				Gap(5).AlignItems(ui.Center).Background(p.accent.Alpha(0.10)).
				Label(T("指令：") + T(ch.Title))
			chip.Children(func() {
				appIcon(c, ch.Icon, 12, p.accent)
				ui.Text(c, T(ch.Title)).FontSize(11.5).FontWeight(540).TextColor(p.text).MaxLines(1)
				x := ui.Box(c).Size(18, 18).Radius(9).Center().Cursor(ui.CursorPointer).
					Label(T("移除指令 ") + T(ch.Title)).OnClick(func() { a.removeComposerChip(i) })
				xbg := ui.Transparent
				if x.Hovered() {
					xbg = p.surfaceHov
				}
				x.Background(x.AnimateColor("chip-x-bg", xbg, motionHover)).Children(func() {
					appIcon(c, iconX, 9, p.muted)
				})
			})
		}
		for i, ref := range a.mentionRefs {
			i, ref := i, ref
			pending := strings.TrimSpace(ref.Text) == ""
			chip := ui.Row(c).Key("mchip:"+ref.Title).Height(26).Padding(0, 6, 0, 9).Radius(8).
				Gap(5).AlignItems(ui.Center).Background(p.surface).
				Label(T("引用会话：") + ref.Title)
			if p.paper {
				handOutline(chip, p, 8, handSeed("mchip:"+ref.Title), handLineNormal)
			} else {
				chip.Border(1, p.border)
			}
			chip.Children(func() {
				ui.Text(c, "@").Font(cardCodeFont(p)).FontSize(12).FontWeight(600).
					TextColor(p.accent).LineHeight(1)
				ui.Text(c, ref.Title).FontSize(11.5).FontWeight(540).TextColor(p.text).MaxLines(1)
				if pending {
					ui.Text(c, T("读取中…")).FontSize(10).TextColor(p.faint).MaxLines(1)
				}
				x := ui.Box(c).Size(18, 18).Radius(9).Center().Cursor(ui.CursorPointer).
					Label(T("移除引用 ") + ref.Title).OnClick(func() { a.removeMentionRef(i) })
				xbg := ui.Transparent
				if x.Hovered() {
					xbg = p.surfaceHov
				}
				x.Background(x.AnimateColor("mchip-x-bg", xbg, motionHover)).Children(func() {
					appIcon(c, iconX, 9, p.muted)
				})
			})
		}
	})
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

// activeMentionRefs returns the referenced conversations selected as chips in
// the composer, de-duplicated by title, ready to attach as a hidden block.
func (a *App) activeMentionRefs() []model.RefSession {
	if len(a.mentionRefs) == 0 {
		return nil
	}
	var out []model.RefSession
	seen := map[string]bool{}
	for _, ref := range a.mentionRefs {
		if seen[ref.Title] || strings.TrimSpace(ref.Text) == "" {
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
		return T("昨天")
	case y1 == y2:
		return t.Format("01-02")
	default:
		return t.Format("2006-01-02")
	}
}
