package appui

import (
	"fmt"
	"strings"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
)

// navUser is one user question shown in the message navigator: its row in
// the transcript and a single-line summary.
type navUser struct {
	row   int
	id    string
	label string
}

// navUserSummary returns the question text for the navigator card: the first
// non-empty line, or a file/attachment marker when the turn only carried
// files.
func navUserSummary(m model.Message) string {
	text := strings.TrimSpace(model.StripToneBlocks(m.Text()))
	if text == "" {
		if len(messageFiles(m)) > 0 {
			return T("附件")
		}
		return ""
	}
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = strings.TrimSpace(text[:i])
	}
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return ""
	}
	return text
}

// userNavRows collects the user turns of the visible conversation in order.
func userNavRows(snap service.Snapshot) []navUser {
	var out []navUser
	for i, m := range snap.Messages {
		if m.Role != model.RoleUser {
			continue
		}
		label := navUserSummary(m)
		if label == "" {
			continue
		}
		out = append(out, navUser{row: i, id: m.ID, label: label})
	}
	return out
}

// currentNavRow picks the navigator entry that matches the transcript's
// visible region: the last user question at or above the last visible row,
// else the first one.
func (a *App) currentNavRow(items []navUser) int {
	if len(items) == 0 {
		return -1
	}
	_, last := a.list.Visible()
	if last < 0 {
		return len(items) - 1
	}
	cur := -1
	for i := range items {
		if items[i].row <= last {
			cur = i
		}
	}
	if cur < 0 {
		cur = 0
	}
	return cur
}

// messageNav draws the slim right-edge navigator: one tick per user
// question, the current one an elongated blue bar. Hovering the ticks slides
// out a summary card listing every question right-aligned with its tick;
// clicking any entry scrolls the transcript to that question. The card stays
// open while the pointer travels between the ticks and the card.
func (a *App) messageNav(c *ui.Context, p palette, snap service.Snapshot) {
	if a.panelOpen || a.settingsOpen || len(snap.Messages) == 0 {
		return
	}
	items := userNavRows(snap)
	if len(items) == 0 {
		return
	}
	cur := a.currentNavRow(items)

	// Tick density adapts so long conversations still fit comfortably.
	gap := float32(4)
	tickH := float32(7)
	curH := float32(18)
	if len(items) > 24 {
		gap, tickH, curH = 2.5, 4, 12
	}

	// Vertically center the navigator on the right edge of the window.
	winH := float32(800)
	if a.win != nil {
		if _, h := a.win.Size(); h > 0 {
			winH = float32(h)
		}
	}
	ticksH := float32(20) + curH + float32(len(items)-1)*(tickH+gap)
	ticksTop := winH/2 - ticksH/2

	// The ticks column is the hover target; a wide transparent padding makes
	// it easy to hit at the window edge.
	ticks := ui.Column(c).Key("msg-ticks").Absolute().Right(4).Top(ticksTop).
		AlignItems(ui.End).Gap(gap).Padding(10, 10, 10, 10).Radius(12).
		Cursor(ui.CursorPointer).Label(T("消息导航"))
	ticks.Children(func() {
		for i := range items {
			h := tickH
			col := p.faint
			if i == cur {
				h = curH
				col = p.accent
			} else if i < cur {
				col = p.borderStrong
			}
			ui.Box(c).Width(3.2).Height(h).Radius(1.6).Background(col)
		}
	})
	ticksHovered := ticks.Hovered()

	// Summary card, anchored immediately left of the ticks' hit area and
	// vertically centered with them.
	target := float32(0)
	if ticksHovered || a.navHover {
		target = 1
	}
	const navRowPitch = float32(35)
	const navScrollMaxH = float32(344)
	contentH := float32(len(items)) * navRowPitch
	scrollH := contentH
	if scrollH > navScrollMaxH {
		scrollH = navScrollMaxH
	}
	cardH := 16 + scrollH
	cardTop := winH/2 - cardH/2
	// Every time the card is summoned, open it centered on the question the
	// reader is currently at instead of at the very first message.
	if target == 0 {
		a.navWasOpen = false
	} else if !a.navWasOpen {
		y := float32(cur)*navRowPitch + navRowPitch/2 - scrollH/2
		if maxY := contentH - scrollH; y > maxY {
			y = maxY
		}
		if y < 0 {
			y = 0
		}
		a.navScroll.X, a.navScroll.Y = 0, y
		a.navWasOpen = true
	}
	card := ui.Box(c).Key("nav-card").Absolute().Right(24).Top(cardTop).
		Width(308).AlignItems(ui.End).IgnoreInput(true)
	anim := motionPanelIn
	if target == 0 {
		// Leave quickly and smoothly when the pointer moves away.
		anim = ui.Animation{Duration: 90 * time.Millisecond, Ease: ui.EaseOut}
	}
	t := card.AnimateTo("nav-open", target, anim)
	if t <= 0.002 {
		a.navHover = false
		return
	}
	// While visible the card participates in hover so the pointer can move
	// from the ticks onto the card without closing it.
	cardHovered := false
	if t > 0.5 && !ticksHovered {
		card.IgnoreInput(false)
		cardHovered = card.Hovered()
	} else if t > 0.5 {
		card.IgnoreInput(false)
	}
	a.navHover = ticksHovered || cardHovered

	card.Opacity(t).Translate((1-t)*10, 0)
	sc := 0.98 + 0.02*t
	card.Scale(sc, sc)
	card.Children(func() {
		panel := ui.Column(c).FillWidth().Background(p.surface).
			Radius(16).Padding(8, 2, 8, 8).Gap(1).Clip().
			Shadow(0, 18, 48, 0, shadowColor(p, 0.45*t))
		if p.paper {
			panel.Background(p.bg)
			handOutline(panel, p, 16, 0x0A7, handLineStrong)
		} else {
			panel.Border(1, p.borderStrong)
		}
		panel.OnClick(func() {})
		panel.Children(func() {
			ui.Scroll(c).Key("nav-scroll").FillWidth().MaxHeight(navScrollMaxH).
				TrackScroll(&a.navScroll).
				ScrollbarStyle(ui.ScrollbarStyle{
					ThumbWidth: 5, TrackWidth: 9, MinLength: 30, Flush: true,
					Thumb: p.scrollThumb, Hover: p.scrollThumbActive, Active: p.scrollThumbActive,
				}).Children(func() {
				ui.Column(c).FillWidth().Gap(1).Children(func() {
					for i, it := range items {
						a.navRow(c, p, i, it, i == cur)
					}
				})
			})
		})
	})
}

func (a *App) navRow(c *ui.Context, p palette, idx int, it navUser, active bool) {
	row := ui.Row(c).Key(fmt.Sprintf("nav-row:%d", idx)).FillWidth().Height(34).
		AlignItems(ui.Center).Gap(10).Padding(0, 14, 0, 8).Radius(9).
		Cursor(ui.CursorPointer).Label(it.label).
		OnClick(func() {
			a.closeUsage()
			a.list.ScrollTo(it.row, ui.Center)
			a.jumpPoseStage = 1
			a.redraw()
		})
	hovered, pressed := row.Hovered(), row.Pressed()
	bgTarget := ui.Transparent
	if active {
		bgTarget = p.surfaceHov
	}
	if hovered {
		bgTarget = p.surfaceHov
	}
	sc := row.AnimateTo("nav-press", pressScale(pressed), motionPress)
	row.Background(row.AnimateColor("nav-row-bg", bgTarget, motionHover)).Scale(sc, sc)
	row.Children(func() {
		col := p.muted
		weight := 500
		if active {
			col = p.accent
			weight = 600
		} else if hovered {
			col = p.text
		}
		ui.Text(c, it.label).FontSize(12.5).FontWeight(weight).MaxLines(1).
			TextAlign(ui.End).TextColor(col).Grow(1)
		tickH, tickW := float32(6), float32(2.6)
		if active {
			tickH, tickW = 14, 3.2
		}
		ui.Box(c).Width(tickW).Height(tickH).Radius(tickW / 2).Background(pick(active, p.accent, p.borderStrong))
	})
}
