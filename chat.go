package main

import (
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func (a *app) conversation(c *ui.Context, t *ui.Theme, p palette, conv *Conversation) {
	rs := a.runs[conv.ID]
	a.list.Key = func(i int) any { return conv.Messages[i].ID }
	a.list.FollowEnd = true
	a.list.FollowAnimation = &ui.Smooth

	ui.Box(c).Fill().Children(func() {
		ui.List(c, &a.list, len(conv.Messages), func(i int) {
			a.messageRow(c, t, p, conv, conv.Messages[i], rs)
		}).Grow(1).Padding(8, 24, 8, 24).Gap(24).Justify(ui.End)

		// 回到底部按钮：只在用户向上滚动时出现
		ui.Row(c).Key("scroll-bottom").Absolute().Bottom(10).Left(0).Right(0).Justify(ui.Center).PassThrough().Children(func() {
			if a.list.AtEnd() {
				return
			}
			btn := ui.Row(c).Key("scroll-bottom-btn").Size(34, 34).AlignItems(ui.Center).Justify(ui.Center).Radius(17).
				Background(p.card).Border(1, p.line).Shadow(0, 4, 16, 0, p.shadow).
				Cursor(ui.CursorPointer).Label("回到底部").Tooltip("回到底部")
			btn.Transition(ui.ElementTransition{
				Animation: &motionSnap,
				Enter:     &ui.Motion{Scale: 0.7, Y: 8},
				Exit:      &ui.Motion{Scale: 0.7, Y: 8},
			})
			btn.Children(func() {
				sym(c, "arrow.down", 14, p.text, sfsymbolsSemibold)
			})
			if btn.Clicked() {
				a.list.ScrollToEnd()
			}
		})
	})
}

func (a *app) messageRow(c *ui.Context, t *ui.Theme, p palette, conv *Conversation, m *Message, rs *runState) {
	streaming := rs != nil && rs.msgID == m.ID
	ui.Row(c).Justify(ui.Center).Children(func() {
		col := ui.Column(c).Key(m.ID).Grow(1).MaxWidth(760)
		pose := ui.Pose{}
		if !a.entered[m.ID] {
			a.entered[m.ID] = true
			pose = ui.Pose{Y: 14, Fade: 1}
			c.Invalidate()
		}
		col.AnimatePose(pose, motionSnap)
		col.Children(func() {
			if m.isUser() {
				a.userMessage(c, p, m)
			} else {
				a.assistantMessage(c, t, p, conv, m, rs, streaming)
			}
		})
	})
}

func (a *app) userMessage(c *ui.Context, p palette, m *Message) {
	ui.Row(c).Children(func() {
		ui.Spacer(c)
		ui.Column(c).MaxWidth(560).Children(func() {
			bubble := ui.Column(c).Padding(10, 16).Radius(20).Background(p.userBubble)
			bubble.Transition(ui.ElementTransition{Colors: true, Duration: 200 * time.Millisecond})
			bubble.Children(func() {
				ui.Text(c, m.Content).FontSize(15).LineHeight(1.55).TextColor(p.userText).Selectable()
			})
		})
	})
}

func (a *app) assistantMessage(c *ui.Context, t *ui.Theme, p palette, conv *Conversation, m *Message, rs *runState, streaming bool) {
	ui.Row(c).AlignItems(ui.Start).Gap(12).Children(func() {
		// 头像
		ui.Row(c).Margin(1, 0, 0, 0).Shrink(0).Children(func() {
			brandMark(c, p, 26, streaming)
		})

		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			// 名称与状态
			ui.Row(c).Height(26).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "DeepSeek").FontSize(13).FontWeight(600).TextColor(p.text)
				modelName := a.modelByID(m.Model).displayName()
				if m.Model != "" {
					ui.Text(c, modelName).FontSize(11.5).TextColor(p.muted)
				}
				if streaming {
					ui.Text(c, "生成中").FontSize(11.5).TextColor(p.muted)
				} else if a.speakingID == m.ID {
					ui.Text(c, "朗读中").FontSize(11.5).TextColor(p.accent)
					if a.speakLoading {
						ui.Spinner(c)
					} else {
						waveBars(c, p.accent, 18, 12)
					}
				}
			})

			// 实时搜索状态
			if streaming && rs != nil && rs.searching != "" {
				a.searchingPill(c, p, rs.searching)
			}

			// 深度思考
			if m.Reasoning != "" {
				a.reasoningBlock(c, t, p, m, streaming)
			}

			// 联网搜索来源
			if len(m.SearchQueries) > 0 || len(m.Sources) > 0 {
				a.sourcesBlock(c, p, m)
			}

			// 正文
			if m.Content != "" {
				var md ui.Element
				if streaming {
					md = markdown.Stream(c, m.Content, &a.md)
				} else {
					md = markdown.View(c, m.Content, &a.md)
				}
				if !streaming && markdown.Revealed(md) {
					a.messageActions(c, p, conv, m)
				}
			} else if streaming {
				switch {
				case m.Reasoning == "" && (rs == nil || rs.searching == ""):
					a.thinkingPlaceholder(c, p, "正在思考")
				case m.Reasoning != "" && m.ThinkingMs == 0:
					// 仍在思考，思考块本身已显示内容，无需占位
				}
			}

			// 错误
			if m.Error != "" {
				if m.Content == "" {
					a.errorCard(c, p, m, streaming)
				} else {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Margin(2, 0, 0, 0).Children(func() {
						sym(c, "exclamationmark.triangle.fill", 11, p.danger, sfsymbolsMedium)
						ui.Text(c, m.Error).FontSize(12).TextColor(p.danger).Selectable()
					})
				}
			}

			if m.Stopped && !streaming && m.Error == "" {
				ui.Text(c, "已停止生成").FontSize(12).TextColor(p.muted)
			}
		})
	})
}

func (a *app) searchingPill(c *ui.Context, p palette, query string) {
	pill := ui.Row(c).Height(28).AlignItems(ui.Center).Gap(7).Padding(0, 11).Radius(999).
		Background(p.accentSoft).Border(1, p.accentLine).AlignSelf(ui.Start).Label("正在搜索")
	pill.Children(func() {
		ui.Spinner(c)
		ui.Text(c, "正在搜索："+truncateRunes(query, 36)).FontSize(12).TextColor(p.accent)
	})
}

func (a *app) thinkingPlaceholder(c *ui.Context, p palette, label string) {
	row := ui.Row(c).AlignItems(ui.Center).Gap(5).Height(22)
	phase := row.Loop("dots", 1200*time.Millisecond, ui.Linear)
	row.Children(func() {
		ui.Text(c, label).FontSize(13.5).TextColor(p.muted)
		for i := 0; i < 3; i++ {
			x := float64(phase)*3 - float64(i)*0.7
			v := math.Max(0, math.Sin(x*math.Pi))
			ui.Box(c).Size(4, 4).Radius(2).Background(p.muted).Opacity(0.25 + 0.75*float32(v))
		}
	})
}

func (a *app) reasoningBlock(c *ui.Context, t *ui.Theme, p palette, m *Message, streaming bool) {
	touched := a.reasoningTouched[m.ID]
	open := a.reasoningOpen[m.ID]
	if !touched {
		// 思考阶段自动展开；正文开始输出后自动收起
		open = streaming && m.Content == ""
	}
	label := "已深度思考"
	if m.ThinkingMs > 0 {
		label = fmt.Sprintf("已深度思考（用时 %.1f 秒）", float64(m.ThinkingMs)/1000)
	}
	if streaming && m.Content == "" {
		label = "正在深度思考…"
	}

	box := ui.Column(c).Key("think:" + m.ID).Gap(0)
	box.Children(func() {
		head := ui.Row(c).Height(28).AlignItems(ui.Center).Gap(6).Padding(0, 8).Radius(8).
			Cursor(ui.CursorPointer).Label(label).AlignSelf(ui.Start)
		if head.Hovered() {
			head.Background(p.cardHover)
		}
		head.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
		head.Children(func() {
			chevronIcon(c, p, open, 12, "chev:"+m.ID)
			ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.muted)
		})
		if head.Clicked() {
			a.reasoningTouched[m.ID] = true
			a.reasoningOpen[m.ID] = !open
		}

		body := ui.Column(c).Key("think-body:" + m.ID).Clip().
			Transition(ui.ElementTransition{Height: true, Animation: &motionSoft})
		body.Children(func() {
			if !open {
				return
			}
			ui.Column(c).Padding(2, 6, 6, 12).BorderWidth(0, 0, 0, 2).BorderColor(p.accentLine).Children(func() {
				ui.Text(c, m.Reasoning).FontSize(13.5).LineHeight(1.65).TextColor(p.muted).Selectable()
			})
		})
	})
}

func (a *app) sourcesBlock(c *ui.Context, p palette, m *Message) {
	count := len(m.Sources)
	open := a.sourcesOpen[m.ID]
	summary := "已联网搜索"
	if len(m.SearchQueries) > 0 {
		summary = "已搜索：" + truncateRunes(strings.Join(m.SearchQueries, "、"), 32)
	}
	if count > 0 {
		summary = fmt.Sprintf("已联网搜索 · %d 个来源", count)
	}
	chip := ui.Row(c).Height(28).AlignItems(ui.Center).Gap(6).Padding(0, 10).Radius(999).
		Border(1, p.hairline).Background(p.card).Cursor(ui.CursorPointer).Label(summary).AlignSelf(ui.Start)
	if chip.Hovered() {
		chip.Background(p.cardHover)
	}
	chip.Transition(ui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond})
	chip.Children(func() {
		sym(c, "globe", 12, p.accent, sfsymbolsSemibold)
		ui.Text(c, summary).FontSize(12).TextColor(p.muted)
		if count > 0 {
			chevronIcon(c, p, open, 11, "src-chev:"+m.ID)
		}
	})
	if chip.Clicked() && count > 0 {
		a.sourcesOpen[m.ID] = !open
	}

	if count > 0 {
		panel := ui.Column(c).Key("src-panel:" + m.ID).Clip().
			Transition(ui.ElementTransition{Height: true, Animation: &motionSoft})
		panel.Children(func() {
			if !open {
				return
			}
			ui.Column(c).Gap(6).Padding(4, 0, 2, 0).Children(func() {
				for i, s := range m.Sources {
					if i >= 8 {
						break
					}
					a.sourceRow(c, p, i+1, s)
				}
			})
		})
	}
}

func (a *app) sourceRow(c *ui.Context, p palette, n int, s Source) {
	title := strings.TrimSpace(s.Title)
	if title == "" {
		title = s.URL
	}
	row := ui.Row(c).AlignItems(ui.Center).Gap(10).Padding(8, 10).Radius(10).
		Background(p.card).Border(1, p.hairline).Cursor(ui.CursorPointer).Label(title)
	if row.Hovered() {
		row.Background(p.cardHover)
	}
	row.Transition(ui.ElementTransition{Colors: true, Duration: 130 * time.Millisecond})
	row.Children(func() {
		ui.Row(c).Size(22, 22).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Radius(6).Background(p.accentSoft).Children(func() {
			ui.Text(c, fmt.Sprint(n)).FontSize(11).FontWeight(600).TextColor(p.accent)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, title).FontSize(12.5).FontWeight(500).TextColor(p.text).SingleLine()
			sub := strings.TrimSpace(s.SiteName)
			if sub == "" {
				sub = hostOf(s.URL)
			}
			if sn := strings.TrimSpace(s.Snippet); sn != "" {
				if sub != "" {
					sub += " · "
				}
				sub += sn
			}
			if sub != "" {
				ui.Text(c, sub).FontSize(11.5).TextColor(p.muted).SingleLine()
			}
		})
		sym(c, "arrow.up.right", 10, p.muted, sfsymbolsMedium)
	})
	if row.Clicked() {
		a.openURL(s.URL)
	}
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Host, "www.")
}

func (a *app) messageActions(c *ui.Context, p palette, conv *Conversation, m *Message) {
	row := ui.Row(c).AlignItems(ui.Center).Gap(2).Margin(2, 0, 0, -6)
	row.Transition(ui.ElementTransition{
		Animation: &motionQuick,
		Enter:     &ui.Motion{Y: 4},
		Exit:      &ui.Motion{},
	})
	row.Children(func() {
		// 复制：图标在复制成功后变为对勾
		copied := a.copiedID == m.ID
		copyIcon, copyCol := "doc.on.doc", p.muted
		if copied {
			copyIcon, copyCol = "checkmark", p.success
		}
		cb := ui.Row(c).Size(28, 28).AlignItems(ui.Center).Justify(ui.Center).Radius(8).
			Cursor(ui.CursorPointer).Label("复制").Tooltip("复制回答")
		if cb.Hovered() {
			cb.Background(p.cardHover)
			if !copied {
				copyCol = p.text
			}
		}
		cb.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
		cb.Children(func() {
			sym(c, copyIcon, 14, copyCol, sfsymbolsMedium).ContentTransition(ui.ContentTransition{})
		})
		if cb.Clicked() {
			a.copyText(m.Content, m.ID)
		}

		// 朗读 / 停止朗读
		speaking := a.speakingID == m.ID
		spIcon, spCol, spTip := "speaker.wave.2", p.muted, "朗读回答"
		if speaking {
			spIcon, spCol, spTip = "stop.fill", p.accent, "停止朗读"
		}
		sb := ui.Row(c).Size(28, 28).AlignItems(ui.Center).Justify(ui.Center).Radius(8).
			Cursor(ui.CursorPointer).Label(spTip).Tooltip(spTip)
		if sb.Hovered() {
			sb.Background(p.cardHover)
			if !speaking {
				spCol = p.text
			}
		}
		sb.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
		sb.Children(func() {
			if speaking && a.speakLoading {
				ui.Spinner(c)
			} else {
				sym(c, spIcon, 13, spCol, sfsymbolsMedium).ContentTransition(ui.ContentTransition{})
			}
		})
		if sb.Clicked() && conv != nil {
			a.speak(conv.ID, m)
		}

		// 重新生成
		rb := iconButton(c, p, "arrow.clockwise", "重新生成", 13, func() {
			a.regenerate(m.ID)
		})
		rb.Label("重新生成").Tooltip("重新生成")
	})
}

func (a *app) errorCard(c *ui.Context, p palette, m *Message, streaming bool) {
	card := ui.Column(c).Key("err:"+m.ID).Padding(12, 14).Radius(14).
		Background(p.dangerSoft).Border(1, p.danger.Alpha(0.28)).Gap(10).MaxWidth(560).AlignSelf(ui.Start)
	card.Transition(ui.ElementTransition{
		Animation: &motionSnap,
		Enter:     &ui.Motion{Y: 8, Scale: 0.98},
		Exit:      &ui.Motion{},
	})
	card.Children(func() {
		ui.Row(c).AlignItems(ui.Start).Gap(8).Children(func() {
			ui.Row(c).Margin(1, 0, 0, 0).Children(func() {
				sym(c, "exclamationmark.triangle.fill", 13, p.danger, sfsymbolsMedium)
			})
			ui.Text(c, m.Error).FontSize(13).LineHeight(1.5).TextColor(p.text).Selectable().Grow(1)
		})
		ui.Row(c).Gap(8).Children(func() {
			retry := ui.Row(c).Height(28).AlignItems(ui.Center).Gap(5).Padding(0, 12).Radius(999).
				Background(p.danger).Cursor(ui.CursorPointer).Label("重试")
			if retry.Hovered() {
				retry.Opacity(0.9)
			}
			retry.Children(func() {
				sym(c, "arrow.clockwise", 11, ui.Hex("#FFFFFF"), sfsymbolsBold)
				ui.Text(c, "重试").FontSize(12).FontWeight(600).TextColor(ui.Hex("#FFFFFF"))
			})
			if retry.Clicked() && !streaming {
				a.regenerate(m.ID)
			}

			if strings.Contains(m.Error, "尚未登录") || strings.Contains(m.Error, "登录") || strings.Contains(m.Error, "鉴权") {
				open := ui.Row(c).Height(28).AlignItems(ui.Center).Padding(0, 12).Radius(999).
					Border(1, p.line).Cursor(ui.CursorPointer).Label("打开设置")
				if open.Hovered() {
					open.Background(p.cardHover)
				}
				open.Children(func() {
					ui.Text(c, "打开设置").FontSize(12).FontWeight(500).TextColor(p.text)
				})
				if open.Clicked() {
					a.openSettings(0)
				}
			}
		})
	})
}
