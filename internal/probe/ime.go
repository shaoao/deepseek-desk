package probe

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// IMEState is the Chinese input probe: a multi-line composer whose Enter
// sends only when no input method composition is active.
type IMEState struct {
	Draft     string
	Sent      []string
	Submits   int
	Composing bool
	// KeysBlocked counts Enter presses that arrived while composing and
	// therefore reached no send handler (observed by OnTextKey).
	KeysSeen int
}

// Submit sends text as if the user pressed Enter with no composition.
func (s *IMEState) SubmitText(text string) {
	t := strings.TrimSpace(text)
	if t == "" {
		return
	}
	s.Sent = append(s.Sent, t)
	s.Submits++
}

func (s *IMEState) View(c *ui.Context) {
	tk := theme.TokensOf(c)
	page(c, tk, "1 · 中文输入法",
		"组字（marked text）、候选窗锚点与多行编辑。组字期间按 Enter 只确认候选词，绝不触发发送。", func() {
			cardBox(c, tk, func() {
				area := ui.TextArea(c, &s.Draft).
					Lines(1, 6).
					Label("消息草稿").
					Placeholder("输入中文试试：nihao 选词后 Enter 发送；Shift+Enter 换行").
					AutoFocus().
					OnTextKey(func(k ui.TextKey) bool {
						if k.Key == ui.KeyEnter && k.Mods == 0 {
							s.KeysSeen++
							s.SubmitText(k.Text())
							k.SetText("")
							s.Draft = ""
							return true
						}
						return false
					})
				s.Composing = area.Composing()
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if action.Button(c, "发送", action.ButtonProps{Variant: action.Primary}).Clicked() {
						s.SubmitText(s.Draft)
						s.Draft = ""
					}
					if action.Button(c, "清空草稿", action.ButtonProps{}).Clicked() {
						s.Draft = ""
					}
					ui.Text(c, "Enter 发送 · Shift+Enter 换行").FontSize(11).TextColor(tk.TextTertiary)
				})
			})

			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				comp := "否"
				if s.Composing {
					comp = "是"
				}
				chip(c, tk, "组字中", comp)
				chip(c, tk, "已发送", fmt.Sprintf("%d 条", len(s.Sent)))
				chip(c, tk, "草稿长度", fmt.Sprintf("%d 字符", utf8.RuneCountInString(s.Draft)))
				chip(c, tk, "Enter 已到达发送键", fmt.Sprintf("%d 次", s.KeysSeen))
			})

			cardBox(c, tk, func() {
				sectionLabel(c, tk, "已发送消息")
				if len(s.Sent) == 0 {
					ui.Text(c, "还没有消息。").FontSize(13).TextColor(tk.TextTertiary)
					return
				}
				for i, m := range s.Sent {
					row := ui.Row(c).AlignSelf(ui.Stretch).Gap(8).Padding(8, 10).Radius(8).Background(tk.FillTertiary)
					row.Children(func() {
						ui.Text(c, fmt.Sprintf("%d", i+1)).FontSize(11).TextColor(tk.TextTertiary)
						ui.Text(c, m).FontSize(13).TextColor(tk.Text)
					})
				}
			})

			ui.Text(c, "说明：真实候选窗由 macOS 输入法进程绘制在光标位置；无头测试用 Tester.Compose 模拟组字并读取 TextCaret 锚点，实机 Pinyin 候选窗位置需人工确认一次。").
				FontSize(12).LineHeight(1.5).TextColor(tk.TextTertiary)
		})
}
