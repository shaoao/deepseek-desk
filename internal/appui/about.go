package appui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type aboutCapability struct {
	icon  *ui.SVG
	title string
	desc  string
}

var aboutCapabilities = []aboutCapability{
	{iconSpark, "原生渲染引擎", "mygo 直接绘制界面与组件，不套 Electron；启动快、滚动跟手、动画满帧。"},
	{iconPanel, "独立 HTML 沙箱", "随机端口本地隔离运行，可联网、可交互、支持本地存储，关闭即回收。"},
	{iconCode, "原生内容组件", "图表、Mermaid 与十余种交互卡片直接成图，流式输出边到边显。"},
	{iconUsage, "本地优先与低内存", "会话、草稿与字体偏好只存本机；缓存限额，空闲资源自动释放。"},
}

// settingsAbout is the About tab: what the app is and what it does well,
// without filler. A staggered rise and hover tints carry the motion; text
// never scales so it stays sharp.
func (a *App) settingsAbout(c *ui.Context, p palette) {
	enter := func(delay int) *ui.ElementTransition {
		return &ui.ElementTransition{
			Animation:    &ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut, Delay: time.Duration(delay) * time.Millisecond},
			Enter:        &ui.Motion{Y: 8, Opacity: 0},
			ExitDuration: -1,
		}
	}

	// Hero ────────────────────────────────────────────────────────────────
	ui.Column(c).Key("about-hero").FillWidth().Transition(*enter(0)).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(13).Padding(14, 16, 14, 16).Radius(16).
			Border(1, p.accent.Alpha(0.18)).Children(func() {
			ui.Column(c).FillWidth().Grow(1).Gap(7).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
					ui.Box(c).Size(42, 42).Radius(12).Center().Background(p.accent).
						Shadow(0, 5, 16, 0, p.accent.Alpha(0.28)).Children(func() {
						ui.Icon(c, iconSpark).Size(22, 22).TextColor(p.accentInk)
					})
					ui.Column(c).Gap(2).Children(func() {
						ui.Text(c, "DeepMac").FontSize(18).FontWeight(700).LetterSpacing(-0.2).TextColor(p.text)
						ui.Text(c, "原生 mygo 渲染 · 本地优先的 DeepSeek 桌面客户端").
							FontSize(11.5).LineHeight(1.4).TextColor(p.muted)
					})
				})
			})
			ui.Column(c).AlignItems(ui.End).Gap(7).Children(func() {
				ui.Row(c).Height(20).Padding(0, 8).Radius(10).Background(p.accent.Alpha(0.11)).
					AlignItems(ui.Center).Children(func() {
					ui.Text(c, "v"+Version).FontSize(10.5).FontWeight(620).TextColor(p.accent)
				})
				btn := ui.Row(c).Height(30).Padding(0, 12).Radius(9).AlignItems(ui.Center).Gap(5).
					Cursor(ui.CursorPointer).Label("查看更新")
				bgT := p.accent
				if btn.Hovered() {
					bgT = p.accentHover
				}
				btn.Background(btn.AnimateColor("upd-bg", bgT, motionHover))
				sc := btn.AnimateTo("upd-sc", pressScale(btn.Pressed()), motionPress)
				btn.Scale(sc, sc)
				btn.OnClick(func() {
					a.updatesOpen = true
					a.updatesRange = "all"
					a.updatesScroll = ui.ScrollState{}
					a.accentPopOpen = false
					a.fontMenuOpen = ""
					a.voiceMenuOpen = false
					a.redraw()
				})
				btn.Children(func() {
					ui.Icon(c, iconRefresh).Size(12, 12).TextColor(p.accentInk)
					ui.Text(c, "查看更新").FontSize(12).FontWeight(600).TextColor(p.accentInk)
				})
			})
		})
	})

	// Core capabilities ───────────────────────────────────────────────────
	ui.Text(c, "核心能力").FontSize(12).FontWeight(620).LetterSpacing(0.3).TextColor(p.muted).
		Margin(2, 2, 0, 0)
	for row := 0; row < 2; row++ {
		row := row
		ui.Row(c).Key("about-cap-row:" + string(rune('0'+row))).FillWidth().Gap(10).
			Transition(*enter(45 + row*35)).Children(func() {
			for col := 0; col < 2; col++ {
				cp := aboutCapabilities[row*2+col]
				idx := row*2 + col
				card := ui.Column(c).Key("about-cap:"+string(rune('0'+idx))).
					Basis(0).Grow(1).Height(86).Background(p.bg).Border(1, p.hairline).Radius(13).
					Padding(11, 12).Gap(6)
				hoverT := card.AnimateTo("hov", pickF(card.Hovered(), 1, 0), motionHover)
				if rendererReduceMotion(c) {
					hoverT = pickF(card.Hovered(), 1, 0)
				}
				card.Background(card.AnimateColor("cap-bg", p.bg.Mix(p.accent, 0.055*hoverT), motionHover))
				card.BorderColor(card.AnimateColor("cap-bd", p.hairline.Mix(p.accent, 0.30*hoverT), motionHover))
				card.Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						tile := ui.Box(c).Size(26, 26).Radius(8).Center().
							Background(card.AnimateColor("cap-tile", p.accent.Alpha(0.10+0.10*hoverT), motionHover))
						tile.Children(func() {
							ui.Icon(c, cp.icon).Size(14, 14).
								TextColor(card.AnimateColor("cap-fg", p.accent.Alpha(0.82+0.18*hoverT), motionHover))
						})
						ui.Text(c, cp.title).FontSize(12.5).FontWeight(620).TextColor(p.text).Grow(1)
					})
					ui.Text(c, cp.desc).FontSize(11.5).LineHeight(1.55).TextColor(p.muted)
				})
			}
		})
	}

	// Quick start ─────────────────────────────────────────────────────────
	ui.Text(c, "快速上手").FontSize(12).FontWeight(620).LetterSpacing(0.3).TextColor(p.muted).
		Margin(4, 2, 0, 0)
	steps := []struct{ title, desc string }{
		{"直接开聊", "Enter 发送，Shift+Enter 换行；输入框空时按 ↑ 改上一条提问。"},
		{"看渲染结果", "HTML 代码点「运行」从右侧分栏预览，拖中间线可调宽度。"},
		{"按习惯调整", "主题、字体、语气与朗读都在设置里，改完即时生效。"},
	}
	for i, st := range steps {
		row := ui.Row(c).Key("about-step:"+string(rune('0'+i))).FillWidth().Height(30).
			AlignItems(ui.Center).Gap(9).Padding(0, 10).Radius(9).
			Transition(*enter(115 + i*25))
		ht := row.AnimateTo("hov", pickF(row.Hovered(), 1, 0), motionHover)
		if rendererReduceMotion(c) {
			ht = pickF(row.Hovered(), 1, 0)
		}
		row.Background(row.AnimateColor("step-bg", p.bg.Mix(p.accent, 0.045*ht), motionHover))
		row.Children(func() {
			num := ui.Box(c).Size(20, 20).Radius(6).Center().
				Background(row.AnimateColor("num-bg", p.accent.Alpha(0.10+0.08*ht), motionHover))
			num.Children(func() {
				ui.Text(c, string(rune('1'+i))).FontSize(10.5).FontWeight(650).LineHeight(1).
					TextColor(row.AnimateColor("num-fg", p.accent, motionHover))
			})
			ui.Text(c, st.title).FontSize(12).FontWeight(590).TextColor(p.text).Width(66).MaxLines(1)
			ui.Text(c, st.desc).FontSize(11.5).LineHeight(1.4).TextColor(p.muted).Grow(1).MaxLines(1)
		})
	}

}
