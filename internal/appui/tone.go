package appui

import (
	"deepmac/internal/model"

	"github.com/egoist/mygo/ui"
)

// settingsTonePicker is a single compact row: label on the left, dropdown on
// the right. The selected value lives on App (a.toneSel) because SelectBase
// writes through a pointer; a stack local would lose the click on rebuild.
func (a *App) settingsTonePicker(c *ui.Context, p palette, s model.Settings) {
	ui.Row(c).FillWidth().Height(36).AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Text(c, T("回答语气")).FontSize(13.5).FontWeight(500).TextColor(p.text).Grow(1)
		sel := ui.SelectBase(c.Key("tone-select"), &a.toneSel)
		sel.Trigger.Width(132).Height(30).Padding(0, 11).Radius(9).
			Cursor(ui.CursorPointer).
			Label(T("回答语气：") + model.ToneOptionByID(a.toneSel).Name)
		if !p.paper {
			sel.Trigger.Border(1, p.border)
		}
		bgT := p.surface
		if sel.Open() || sel.Trigger.Hovered() || sel.Trigger.Focused() {
			bgT = p.surfaceHov
		}
		sel.Trigger.Background(sel.Trigger.AnimateColor("tone-select-bg", bgT, motionHover))
		if p.paper {
			style := handLineNormal
			if sel.Open() || sel.Trigger.Hovered() || sel.Trigger.Focused() {
				style = handLineStrong
			}
			handOutline(sel.Trigger, p, 9, 0x701A, style)
		}
		sel.Trigger.Children(func() {
			ui.Text(c, T(model.ToneOptionByID(a.toneSel).Name)).FontSize(12.5).FontWeight(540).
				LineHeight(1).TextColor(p.text).MaxLines(1).Grow(1)
			appIcon(c, iconChevronD, 12, p.faint)
		})
		sel.Popup(func(panel ui.Element) {
			panel.Padding(4).Gap(1).Radius(12).MinWidth(144).
				Background(p.surface).Border(1, p.borderStrong).Shadow(0, 12, 32, 0, rendererShadow(p)).
				Transition(ui.ElementTransition{Animation: &motionPopIn, Ease: ui.EaseOut,
					Enter: &ui.Motion{Y: -5, Scale: 0.97, Opacity: 0}})
			if p.paper {
				handOutline(panel, p, 12, 0x701B, handLineStrong)
			}
			for _, opt := range model.ToneOptions {
				opt := opt
				active := opt.ID == a.toneSel
				it := sel.Item(opt.ID).Height(34).Padding(0, 10).Gap(8).
					AlignItems(ui.Center).Radius(8).Cursor(ui.CursorPointer)
				itBg := ui.Transparent
				if it.Highlighted() {
					itBg = p.surfaceHov
				}
				if active {
					itBg = p.accent.Alpha(0.12)
				}
				it.Background(it.AnimateColor("tone-item-bg", itBg, motionHover))
				if p.paper && active {
					handOutline(it, p, 8, handSeed("tone:"+opt.ID), handLineAccent)
				}
				it.Children(func() {
					ui.Text(c, T(opt.Name)).FontSize(12.5).FontWeight(540).
						LineHeight(1).TextColor(pickColor(active, p.accent, p.text)).Grow(1)
					if active {
						appIcon(c, iconCheck, 12, p.accent)
					}
				})
			}
		})
	})
	if a.toneSel != s.Tone {
		id := a.toneSel
		a.svc.PatchSettings(func(st *model.Settings) { st.Tone = id })
		a.redraw()
	}
}
