package appui

import (
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
)

// toneChip is the composer toolbar dropdown showing the active tone preset.
func (a *App) toneChip(c *ui.Context, p palette, snap service.Snapshot) {
	var btn ui.Element
	btn = ui.Row(c).Key("tone-chip").Height(28).Padding(0, 10).Radius(14).Gap(5).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("选择语气").
		OnClick(func() {
			a.toneMenuOpen = !a.toneMenuOpen
			if a.toneMenuOpen {
				a.toneMenuVis = true
				a.toneMenuRect = btn.Bounds()
			}
			a.redraw()
		})
	id := snap.Settings.Tone
	active := id != ""
	hovered := btn.Hovered()
	bgTarget := ui.Transparent
	fgTarget := p.muted
	if active {
		bgTarget = p.accent.Alpha(0.13)
		fgTarget = p.accent
	}
	if hovered || a.toneMenuOpen {
		if active {
			bgTarget = p.accent.Alpha(0.20)
		} else {
			bgTarget = p.surfaceHov
			fgTarget = p.text
		}
	}
	bg := btn.AnimateColor("tone-bg", bgTarget, motionHover)
	fg := btn.AnimateColor("tone-fg", fgTarget, motionHover)
	btn.Background(bg)
	btn.Children(func() {
		ui.Icon(c, iconChat).Size(13, 13).TextColor(fg)
		ui.Text(c, "语气："+model.ToneName(id)).FontSize(12.5).FontWeight(520).
			LineHeight(1).MaxLines(1).TextColor(fg)
		ui.Icon(c, iconChevronD).Size(10, 10).TextColor(fg)
	})
}

// closeToneMenu dismisses the tone popover.
func (a *App) closeToneMenu() {
	if a.toneMenuOpen {
		a.toneMenuOpen = false
		a.redraw()
	}
}

// toneMenuOverlay renders the tone choices above the composer toolbar.
func (a *App) toneMenuOverlay(c *ui.Context, p palette, snap service.Snapshot) {
	if !a.toneMenuOpen && !a.toneMenuVis {
		return
	}
	if a.toneMenuOpen {
		a.toneMenuVis = true
	}
	target := float32(0)
	if a.toneMenuOpen {
		target = 1
	}
	layer := ui.Box(c).Key("tone-menu-layer").Absolute().Left(0).Top(0).Right(0).Bottom(0)
	layer.IgnoreInput(!a.toneMenuOpen)
	if a.toneMenuOpen {
		layer.OnClick(func() { a.closeToneMenu() })
	}
	t := layer.AnimateTo("tone-layer", target, ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut})
	if t <= 0.002 {
		if !a.toneMenuOpen {
			a.toneMenuVis = false
		}
		return
	}
	layer.Children(func() {
		winW := float32(1000)
		if a.win != nil {
			if w, _ := a.win.Size(); w > 0 {
				winW = float32(w)
			}
		}
		const menuW = float32(240)
		const rowH = float32(45)
		const headerH = float32(28)
		const pad = float32(6)
		menuH := headerH + float32(len(model.ToneOptions))*rowH + pad*2
		r := a.toneMenuRect
		left := r.X
		if left+menuW > winW-8 {
			left = winW - menuW - 8
		}
		if left < 8 {
			left = 8
		}
		top := r.Y - menuH - 8
		if top < 8 {
			top = r.Y + r.H + 8
		}
		menu := ui.Column(c).Key("tone-menu").Absolute().Left(left).Top(top).Width(menuW).
			Background(p.surface).Border(1, p.borderStrong).Radius(14).
			Padding(pad).Gap(1).Shadow(0, 14, 36, 0, shadowColor(p, 0.40)).Clip().
			Opacity(t).Translate(0, (1-t)*6)
		menu.OnClick(func() {})
		menu.Children(func() {
			ui.Row(c).Height(headerH).Padding(0, 8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "对话语气").FontSize(10.5).FontWeight(600).LetterSpacing(0.2).TextColor(p.faint)
				ui.Spacer(c)
				ui.Text(c, "隐藏注入").FontSize(10).TextColor(p.faint)
			})
			for _, opt := range model.ToneOptions {
				opt := opt
				active := snap.Settings.Tone == opt.ID
				row := ui.Row(c).Key("tone-opt:"+opt.ID).Height(rowH).FillWidth().
					AlignItems(ui.Center).Gap(9).Padding(0, 9).Radius(9).
					Cursor(ui.CursorPointer).Label(opt.Name).OnClick(func() {
					a.svc.PatchSettings(func(st *model.Settings) { st.Tone = opt.ID })
					a.closeToneMenu()
				})
				bgT := ui.Transparent
				if active {
					bgT = p.accent.Alpha(0.11)
				} else if row.Hovered() {
					bgT = p.surfaceHov
				}
				row.Background(row.AnimateColor("tone-opt-bg", bgT, motionHover))
				row.Children(func() {
					ui.Column(c).Grow(1).Gap(1).Children(func() {
						nameCol := p.text
						if active {
							nameCol = p.accent
						}
						ui.Text(c, opt.Name).FontSize(12.5).FontWeight(540).
							LineHeight(1.15).TextColor(nameCol).MaxLines(1)
						ui.Text(c, opt.Summary).FontSize(10.5).LineHeight(1.15).
							TextColor(p.faint).MaxLines(1)
					})
					if active {
						ui.Icon(c, iconCheck).Size(13, 13).TextColor(p.accent)
					}
				})
			}
		})
	})
}
