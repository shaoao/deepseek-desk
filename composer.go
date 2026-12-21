package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *app) composer(c *ui.Context, t *ui.Theme, p palette, conv *Conversation) {
	streaming := a.activeRun() != nil
	ready := strings.TrimSpace(a.input) != ""

	ui.Column(c).Shrink(0).Children(func() {
		ui.Row(c).Justify(ui.Center).Padding(4, 24, 6, 24).Children(func() {
			card := ui.Column(c).Key("composer").Grow(1).MaxWidth(760).Radius(24).
				Background(p.card).Border(1, p.hairline).Shadow(0, 8, 28, 0, p.shadowSoft)
			card.Transition(ui.ElementTransition{Colors: true, Shadows: true, Duration: 180 * time.Millisecond})

			var in ui.Element
			card.Children(func() {
				in = ui.TextArea(c, &a.input).Placeholder("给 DeepSeek 发送消息").Label("消息").
					Grow(1).MinWidth(0).AutoFocus().Lines(1, 8).FontSize(15).LineHeight(1.5).
					Background(ui.Transparent).Border(0, ui.Transparent).Padding(14, 16, 4, 16).
					OnTextKey(func(k ui.TextKey) bool {
						switch {
						case k.Key == ui.KeyEnter && k.Mods == 0:
							if streaming {
								return true // 生成中忽略回车
							}
							text := k.Text()
							if strings.TrimSpace(text) == "" {
								return true
							}
							k.SetText("")
							a.input = ""
							a.send(text)
							return true
						case k.Key == ui.KeyEnter && k.Mods == ui.Shift:
							return false // 换行
						case k.Key == ui.KeyUp && k.Mods == 0 && k.Text() == "" && a.lastSent != "":
							k.SetText(a.lastSent)
							return true
						case k.Key == ui.KeyEscape && streaming:
							a.stop()
							return true
						}
						return false
					})
				if a.focusComposer {
					a.focusComposer = false
					in.Focus()
				}

				ui.Row(c).AlignItems(ui.Center).Gap(4).Padding(4, 10, 8, 12).Children(func() {
					thinking := a.currentThinking()
					search := a.currentWebSearch()
					tip := "让模型先推理再回答"
					if thinking {
						tip = "已开启深度思考 · 强度：" + effortLabel(a.currentEffort())
					}
					toggleChip(c, p, "brain.head.profile", "深度思考", thinking, tip, a.toggleThinking)
					toggleChip(c, p, "globe", "联网搜索", search, "使用 DeepSeek 官方服务端搜索与网页读取", a.toggleWebSearch)
					ui.Spacer(c)
					if n := len([]rune(a.input)); n >= 2000 {
						ui.Text(c, fmt.Sprintf("%d 字", n)).FontSize(11).TextColor(p.muted)
					}
					a.sendButton(c, p, streaming, ready)
				})
			})

			focused := in.Focused()
			switch {
			case streaming:
				card.Border(1, p.accentLine).Shadow(0, 10, 36, 0, p.accent.Alpha(0.18))
			case focused:
				card.Border(1, p.accent.Alpha(0.55)).Shadow(0, 8, 28, 0, p.shadowSoft)
			}
		})
		ui.Text(c, "内容由 AI 生成，请仔细甄别 · Enter 发送，Shift+Enter 换行").
			FontSize(11).TextColor(p.muted).AlignSelf(ui.Center).Margin(0, 0, 10, 0)
	})
}

func (a *app) sendButton(c *ui.Context, p palette, streaming, ready bool) {
	enabled := streaming || ready
	bg := p.cardHover
	fg := p.muted
	if enabled {
		bg, fg = p.accent, ui.Hex("#FFFFFF")
	}
	label := "发送消息"
	if streaming {
		label = "停止生成"
	}
	btn := ui.Row(c).Key("send-btn").Size(32, 32).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Radius(16).
		Background(bg).Label(label)
	if enabled {
		btn.Cursor(ui.CursorPointer)
	}
	if btn.Hovered() && enabled {
		btn.Background(p.accentHover)
	}
	btn.Transition(ui.ElementTransition{Colors: true, Duration: 150 * time.Millisecond})

	lift := ui.Pose{}
	if btn.Hovered() && enabled {
		lift = ui.Pose{Scale: 1.08}
	}
	btn.AnimatePose(lift, motionSnap)

	icon, size := "arrow.up", float32(15)
	if streaming {
		icon, size = "stop.fill", 11
	}
	btn.Children(func() {
		sym(c, icon, size, fg, sfsymbolsBold).ContentTransition(ui.ContentTransition{})
	})
	if btn.Clicked() {
		if streaming {
			a.stop()
		} else if ready {
			a.send(a.input)
		}
	}
}
