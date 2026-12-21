package appui

import (
	"time"

	"deepmac/internal/model"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// renderMessage draws one user or assistant turn. rowKey keeps the element
// identity stable across streaming rekeys (local id → server id).
func (a *App) renderMessage(c *ui.Context, p palette, m model.Message, streaming bool, rowKey int) {
	if m.Role == model.RoleUser {
		a.renderUser(c, p, m, rowKey)
		return
	}
	a.renderAssistant(c, p, m, streaming, rowKey)
}

func (a *App) renderUser(c *ui.Context, p palette, m model.Message, rowKey int) {
	text := m.Text()
	if text == "" {
		return
	}
	ui.Row(c).Key(rowKey).Transition(ui.ElementTransition{
		Animation: &motionSend,
		Enter:     &ui.Motion{Y: 10, Opacity: 0},
		Position:  true,
		Size:      true,
	}).FillWidth().Justify(ui.End).Children(func() {
		ui.Column(c).MaxWidth(540).Background(p.userBubble).Radius(18).
			Padding(10, 14).Children(func() {
			ui.Text(c, text).FontSize(15).LineHeight(1.56).TextColor(p.text).Selectable()
		})
	})
}

func (a *App) renderAssistant(c *ui.Context, p palette, m model.Message, streaming bool, rowKey int) {
	think := m.Thinking()
	text := m.Text()
	live := m.Status == model.StatusStream

	ui.Row(c).Key(rowKey).Transition(ui.ElementTransition{
		Duration: 260 * time.Millisecond, Ease: ui.EaseOut,
		Enter:    &ui.Motion{Y: 8, Opacity: 0},
		Position: true, Size: true,
	}).FillWidth().Justify(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MaxWidth(760).Gap(9).Children(func() {
			// Quiet identity row + copy action.
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				badge := ui.Box(c).Size(20, 20).Radius(10).Background(p.surfaceHov).Center()
				badge.Children(func() {
					ui.Icon(c, iconSpark).Size(11, 11).TextColor(p.muted)
				})
				ui.Text(c, "DeepSeek").FontSize(12).FontWeight(600).LetterSpacing(0.1).TextColor(p.muted)
				ui.Spacer(c)
				if text != "" || think != "" {
					a.copyButton(c, p, m)
				}
			})

			if think != "" {
				a.renderThinking(c, p, m, think, live && text == "")
			}
			if text != "" {
				if live {
					markdown.Stream(c, streamingSafeSource(text), &a.md)
				} else {
					markdown.View(c, text, &a.md)
				}
			} else if live {
				ui.Row(c).Key("waiting").Transition(ui.ElementTransition{
					Duration: 180 * time.Millisecond, Ease: ui.EaseOut,
					Enter: &ui.Motion{Opacity: 0},
					Exit:  &ui.Motion{Opacity: 0},
				}).Gap(9).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						for i := 0; i < 3; i++ {
							breathingDot(c, p, 5, 5, time.Duration(i)*150*time.Millisecond, p.muted)
						}
					})
					label := "正在思考"
					if think != "" {
						label = "正在组织回答"
					}
					ui.Text(c, label).FontSize(12.5).LetterSpacing(0.1).TextColor(p.muted)
				})
			}
			if live && text != "" {
				// Caret under the streaming answer: the markdown view fades words
				// in; this breathing bar marks the live edge without reflowing
				// the last paragraph.
				ui.Row(c).Height(14).AlignItems(ui.Center).Children(func() {
					breathingDot(c, p, 2.5, 14, 0, p.text)
				})
			}

			switch m.Status {
			case model.StatusError:
				if m.Error != "" {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconAlert).Size(14, 14).TextColor(p.danger)
						ui.Text(c, m.Error).FontSize(12.5).LineHeight(1.5).TextColor(p.danger).Selectable()
					})
				}
			case model.StatusStopped:
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconStop).Size(10, 10).TextColor(p.faint)
					ui.Text(c, "已停止生成").FontSize(12).TextColor(p.muted)
				})
			case model.StatusTimeout:
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconAlert).Size(13, 13).TextColor(p.warn)
					ui.Text(c, "生成超时，请重试").FontSize(12).TextColor(p.warn)
				})
			case model.StatusFiltered:
				ui.Text(c, "内容被安全策略过滤").FontSize(12).TextColor(p.muted)
			}
		})
	})
}

// renderThinking draws the collapsible trace: chevron rotates 280 ms while
// the body collapses its height and opacity together.
func (a *App) renderThinking(c *ui.Context, p palette, m model.Message, think string, thinking bool) {
	open, ok := a.thinkOpen[m.ID]
	if !ok {
		if m.Status == model.StatusStream {
			open = a.settingsShowThink()
		} else {
			open = false
		}
	}
	id := m.ID
	ui.Column(c).Gap(7).Children(func() {
		hdr := ui.Row(c).Gap(5).AlignItems(ui.Center).Cursor(ui.CursorPointer).
			Label("思考过程").OnClick(func() {
			a.thinkOpen[id] = !open
		})
		hdr.Children(func() {
			chev := ui.Icon(c, iconChevron)
			rotTarget := float32(0)
			if open {
				rotTarget = 90
			}
			rot := chev.AnimateTo("rot", rotTarget, motionThink)
			chev.Size(12, 12).TextColor(p.muted).Rotate(rot)
			ui.Text(c, "思考过程").FontSize(12.5).FontWeight(540).TextColor(p.muted)
			if thinking {
				breathingDot(c, p, 4, 4, 0, p.muted)
			}
		})
		if open {
			ui.Column(c).Key("think-body").Transition(ui.ElementTransition{
				Duration: 280 * time.Millisecond, Ease: ui.EaseInOut,
				ExitDuration: 280 * time.Millisecond,
				Enter:        &ui.Motion{Collapse: true, Opacity: 0},
				Exit:         &ui.Motion{Collapse: true, Opacity: 0},
				Size:         true,
			}).Children(func() {
				ui.Column(c).Padding(1, 0, 2, 13).BorderWidth(0, 0, 0, 2).
					BorderColor(p.borderStrong).Children(func() {
					ui.Text(c, think).FontSize(13.5).LineHeight(1.62).
						TextColor(p.muted).Selectable()
				})
			})
		}
	})
}

// copyButton copies the raw Markdown/TeX source of the answer and morphs into
// a check mark for a moment.
func (a *App) copyButton(c *ui.Context, p palette, m model.Message) {
	id := m.ID
	copied := a.copiedID == id && id != ""
	btn := ui.Row(c).Height(26).Padding(0, 7).Radius(7).Gap(4).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("复制回答（含 Markdown / TeX 源码）").
		Label("复制回答")
	hovered := btn.Hovered()
	bgTarget := ui.Transparent
	fgTarget := p.faint
	if hovered {
		bgTarget = p.surfaceHov
		fgTarget = p.text
	}
	if copied {
		fgTarget = p.text
	}
	bg := btn.AnimateColor("copy-bg", bgTarget, motionHover)
	fg := btn.AnimateColor("copy-fg", fgTarget, motionHover)
	btn.Background(bg)
	btn.Children(func() {
		icon := iconCopy
		if copied {
			icon = iconCheck
		}
		ui.Icon(c, icon).Size(14, 14).TextColor(fg)
		if copied {
			ui.Text(c, "已复制").FontSize(11.5).FontWeight(540).TextColor(fg)
		}
	})
	if btn.Clicked() {
		c.WriteClipboard(m.Text())
		a.copiedID = id
		win := a.win
		time.AfterFunc(1400*time.Millisecond, func() {
			if win != nil && !win.IsDestroyed() {
				win.Update(func() {
					if a.copiedID == id {
						a.copiedID = ""
					}
				})
			}
		})
	}
}
