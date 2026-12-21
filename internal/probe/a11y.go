package probe

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// A11yState is the accessibility probe: labelled controls, states,
// headings and a live announcement when settings are saved.
type A11yState struct {
	Name    string
	Notify  bool
	Volume  float64
	Saved   int
	LastAct string
}

func (s *A11yState) View(c *ui.Context) {
	tk := theme.TokensOf(c)
	if s.Volume == 0 {
		s.Volume = 60
		s.Notify = true
	}
	page(c, tk, "7 · 无障碍（VoiceOver）",
		"每个控件都有角色、名称、值与状态；保存后用 live announcement 通知屏幕阅读器。无头测试读取完整可访问性树。", func() {
			cardBox(c, tk, func() {
				ui.Text(c, "偏好设置").Role(ui.RoleHeading).FontSize(15).FontWeight(600).TextColor(tk.Text)
				ui.TextInput(c, &s.Name).Label("显示名称").Placeholder("你的名字")
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Switch(c, &s.Notify).Label("新消息通知")
					ui.Text(c, "新消息通知").FontSize(13).TextColor(tk.Text)
				})
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Slider(c, &s.Volume, 0, 100).Label("音量").Width(260)
					ui.Textf(c, "音量 %.0f", s.Volume).FontSize(12).TextColor(tk.TextSecondary)
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if action.Button(c, "保存设置", action.ButtonProps{Variant: action.Primary}).Clicked() {
						s.Saved++
						s.LastAct = fmt.Sprintf("设置已保存：%s，通知 %v，音量 %.0f", s.Name, s.Notify, s.Volume)
						c.Announce(s.LastAct)
					}
					ui.Text(c, "点击保存后向 VoiceOver 播报结果").FontSize(12).TextColor(tk.TextTertiary)
				})
			})

			ui.Column(c).AlignSelf(ui.Stretch).Padding(12, 14).Radius(10).Background(tk.FillTertiary).Children(func() {
				ui.Text(c, "最近状态").Role(ui.RoleStatus).Label("最近状态").FontSize(12).TextColor(tk.TextSecondary)
				last := s.LastAct
				if last == "" {
					last = "等待保存…"
				}
				ui.Text(c, last).FontSize(13).TextColor(tk.Text)
			})

			cardBox(c, tk, func() {
				sectionLabel(c, tk, "Markdown 语义")
				ui.Text(c, "标题、列表、表格、代码块（以语言命名并带复制按钮）与任务勾选框都会映射到对应的无障碍角色。").
					FontSize(12).LineHeight(1.5).TextColor(tk.TextSecondary)
			})

			ui.Text(c, "自动检查：无头测试用 Tester.AccessAll 核对角色/名称/状态，并用 Tester.UseScreenReader 验证播报文本。真实 VoiceOver 朗读与导航请人工开启一次确认。").
				FontSize(12).LineHeight(1.5).TextColor(tk.TextTertiary)
		})
}
