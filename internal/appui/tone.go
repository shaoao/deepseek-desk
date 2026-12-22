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
		ui.Row(c).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
			for _, opt := range model.ToneOptions {
				opt := opt
				active := s.Tone == opt.ID || (s.Tone == "" && opt.ID == "")
				chip := ui.Row(c).Key("tone-opt:"+opt.ID).Height(28).Padding(0, 11).Radius(14).
					AlignItems(ui.Center).Gap(4).Cursor(ui.CursorPointer).
					Label("回答语气：" + opt.Name).OnClick(func() {
					a.svc.PatchSettings(func(st *model.Settings) { st.Tone = opt.ID })
					a.redraw()
				})
				bgT := p.surfaceHov
				fgT := p.muted
				if active {
					bgT = p.accent.Alpha(0.16)
					fgT = p.accent
				} else if chip.Hovered() {
					bgT = p.surfaceHov
					fgT = p.text
				}
				bg := chip.AnimateColor("tone-setting-bg", bgT, motionHover)
				fg := chip.AnimateColor("tone-setting-fg", fgT, motionHover)
				chip.Background(bg)
				chip.Children(func() {
					if active {
						ui.Icon(c, iconCheck).Size(11, 11).TextColor(fg)
					}
					ui.Text(c, opt.Name).FontSize(12).FontWeight(540).LineHeight(1).
						MaxLines(1).TextColor(fg)
				})
			}
		})
		if cur := model.ToneOptionByID(s.Tone); cur.Summary != "" {
			ui.Text(c, cur.Summary).FontSize(11.5).LineHeight(1.5).TextColor(p.faint)
		}
	})
}
