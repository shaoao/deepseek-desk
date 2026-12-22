package appui

import (
	"deepmac/internal/model"

	"github.com/egoist/mygo/ui"
)

// settingsTonePicker renders the answer-tone preset selector inside
// Settings → 对话. The choice is persisted in settings and only affects the
// hidden prompt injected into outgoing messages; nothing is shown in the
// composer.
func (a *App) settingsTonePicker(c *ui.Context, p palette, s model.Settings) {
	ui.Column(c).FillWidth().Background(p.bg).Border(1, p.border).Radius(12).
		Padding(13, 14).Gap(10).Children(func() {
		ui.Column(c).Gap(3).Children(func() {
			ui.Text(c, "回答语气").FontSize(13.5).FontWeight(500).TextColor(p.text)
			ui.Text(c, "默认不注入任何设定；选择后会在新对话第一条消息前隐藏注入“通用底座 + 语气”提示词。对话中途切换会在下一条消息前注明替换之前的语气，网页端查看历史时会看到这段隐藏文字，属正常现象。").
				FontSize(11.5).LineHeight(1.55).TextColor(p.muted)
		})
		// Dropdown with a fixed 28pt trigger so the section keeps exactly
		// the same height as the previous chip row.
		ui.Row(c).Height(28).AlignItems(ui.Center).Children(func() {
			curID := s.Tone
			sel := ui.SelectBase(c.Key("tone-select"), &curID)
			sel.Trigger.Height(28).Padding(0, 10).Radius(9).
				Border(1, p.border).Cursor(ui.CursorPointer).
				Label("回答语气：" + model.ToneOptionByID(s.Tone).Name)
			bgT := p.surface
			if sel.Open() || sel.Trigger.Hovered() || sel.Trigger.Focused() {
				bgT = p.surfaceHov
			}
			sel.Trigger.Background(sel.Trigger.AnimateColor("tone-select-bg", bgT, motionHover))
			sel.Trigger.Children(func() {
				ui.Text(c, model.ToneOptionByID(s.Tone).Name).FontSize(12.5).FontWeight(540).
					LineHeight(1).TextColor(p.text).MaxLines(1)
				ui.Icon(c, iconChevronD).Size(12, 12).TextColor(p.faint)
			})
			sel.Popup(func(panel ui.Element) {
				panel.Padding(4).Gap(1).Radius(12).
					Background(p.surface).Border(1, p.border).Shadow(0, 12, 32, 0, rendererShadow(p)).
					Transition(ui.ElementTransition{Duration: motionFade.Duration, Ease: ui.EaseOut,
						Enter: &ui.Motion{Y: -4, Opacity: 0}})
				for _, opt := range model.ToneOptions {
					opt := opt
					active := opt.ID == s.Tone || (s.Tone == "" && opt.ID == "")
					it := sel.Item(opt.ID).Key("tone-item:"+opt.ID).Height(32).Padding(0, 10).Gap(8).
						AlignItems(ui.Center).Radius(8)
					itBg := ui.Transparent
					if it.Highlighted() {
						itBg = p.surfaceHov
					}
					if active {
						itBg = p.accent.Alpha(0.12)
					}
					it.Background(it.AnimateColor("tone-item-bg", itBg, motionHover)).Children(func() {
						ui.Text(c, opt.Name).FontSize(12.5).FontWeight(540).
							LineHeight(1).TextColor(pickColor(active, p.accent, p.text)).Grow(1)
						if active {
							ui.Icon(c, iconCheck).Size(12, 12).TextColor(p.accent)
						}
					})
				}
			})
			if curID != s.Tone {
				a.svc.PatchSettings(func(st *model.Settings) { st.Tone = curID })
				a.redraw()
			}
		})
		if cur := model.ToneOptionByID(s.Tone); cur.Summary != "" {
			ui.Text(c, cur.Summary).FontSize(11.5).LineHeight(1.5).TextColor(p.faint)
		}
	})
}
