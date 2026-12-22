package appui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// settingsAbout is the About tab: a compact, human-written overview of what
// makes the app pleasant to use, plus a short quick-start guide. Blocks key
// in with a small staggered rise and respond to hover without moving text,
// so everything stays crisp.
func (a *App) settingsAbout(c *ui.Context, p palette) {
	reveal := func(key string, delayMs int, fn func()) {
		ui.Column(c).Key(key).FillWidth().Transition(ui.ElementTransition{
			Animation: &ui.Animation{
				Duration: 240 * time.Millisecond,
				Ease:     ui.EaseOut,
				Delay:    time.Duration(delayMs) * time.Millisecond,
			},
			Enter:        &ui.Motion{Y: 8, Opacity: 0},
			ExitDuration: -1,
		}).Children(fn)
	}

	// Hero: app mark, name, one-line pitch, version pill.
	reveal("about-hero", 0, func() {
		hero := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Padding(13, 14, 13, 14).
			Radius(15).Border(1, p.accent.Alpha(0.16)).Background(p.accent.Alpha(0.07))
		hero.LinearGradient(ui.LinearGradient{Angle: 150, Stops: []ui.GradientStop{
			{Color: p.accent.Alpha(0.13), At: 0},
			{Color: ui.Transparent, At: 0.78},
		}})
		hero.Children(func() {
			mark := ui.Box(c).Size(40, 40).Radius(11).Center().Background(p.accent).
				Shadow(0, 4, 14, 0, p.accent.Alpha(0.28))
			mark.Children(func() {
				ui.Icon(c, iconSpark).Size(20, 20).TextColor(ui.Hex("#ffffff"))
			})
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, "DeepMac").FontSize(17).FontWeight(680).LetterSpacing(-0.2).TextColor(p.text)
				ui.Text(c, "为 macOS 打造的 DeepSeek 原生客户端").FontSize(11.5).LineHeight(1.4).TextColor(p.muted)
			})
			ui.Row(c).Height(24).Padding(0, 9).Radius(12).Background(p.surface).
				Border(1, p.hairline).AlignItems(ui.Center).Gap(6).Children(func() {
				breathingDot(c, p, 5, 5, 0, p.ok)
				ui.Text(c, "v"+Version).FontSize(11).FontWeight(560).TextColor(p.muted)
			})
		})
	})

	section := func(key string, delay int, title string, rows []aboutRow, numbered bool) {
		reveal(key, delay, func() {
			ui.Text(c, title).FontSize(12).FontWeight(620).LetterSpacing(0.3).TextColor(p.muted).
				Margin(2, 2, 0, 0)
			box := ui.Column(c).FillWidth().Radius(14).Border(1, p.hairline).Background(p.surface).
				Padding(3, 3, 3, 3).Gap(1)
			box.Children(func() {
				for i, it := range rows {
					i, it := i, it
					row := ui.Row(c).Key(key+":"+string(rune('0'+i))).FillWidth().
						AlignItems(ui.Center).Gap(10).Padding(7, 9, 7, 9).Radius(10).Cursor(ui.CursorPointer)
					t := row.AnimateTo("hover", pickF(row.Hovered(), 1, 0), motionHover)
					row.Background(row.AnimateColor("bg", pickColor(t > 0.01, p.surfaceHov, ui.Transparent), motionHover))
					row.Children(func() {
						if numbered {
							num := ui.Box(c).Size(24, 24).Radius(7).Center().
								Background(row.AnimateColor("num-bg", pickColor(t > 0.01, p.accent.Alpha(0.16), p.accent.Alpha(0.09)), motionHover))
							num.Children(func() {
								ui.Text(c, string(rune('1'+i))).FontSize(11.5).FontWeight(650).
									LineHeight(1).TextColor(row.AnimateColor("num-fg", pickColor(t > 0.01, p.accent, p.accent.Alpha(0.9)), motionHover))
							})
						} else {
							tile := ui.Box(c).Size(26, 26).Radius(8).Center().
								Background(row.AnimateColor("tile", pickColor(t > 0.01, p.accent.Alpha(0.15), p.surfaceHov), motionHover))
							tile.Children(func() {
								ui.Icon(c, it.icon).Size(14, 14).
									TextColor(row.AnimateColor("fg", pickColor(t > 0.01, p.accent, p.muted), motionHover))
							})
						}
						ui.Text(c, it.title).FontSize(12.5).FontWeight(590).TextColor(p.text).
							Width(78).MaxLines(1)
						ui.Text(c, it.desc).FontSize(11.5).LineHeight(1.45).TextColor(p.muted).Grow(1)
					})
				}
			})
		})
	}

	section("about-why", 40, "好用在哪", []aboutRow{
		{iconSpark, "原生手感", "滚动、输入、窗口切换都按 macOS 手感重做，不是套壳网页。"},
		{iconPanel, "内容直接呈现", "图表、卡片、Mermaid 直接显示；HTML 点「运行」右侧分栏预览。"},
		{iconClock, "长文也不乱", "长文本粘贴自动收成附件；每个对话存草稿，按 ↑ 找回上一句。"},
		{iconUser, "数据留在本机", "登录态、缓存和偏好都存在本机，预览页拿不到应用接口。"},
	}, false)

	section("about-start", 80, "快速上手", []aboutRow{
		{title: "直接开聊", desc: "Enter 发送，Shift+Enter 换行。"},
		{title: "改上一句", desc: "输入框空时按 ↑ 调出上一条提问，改完回车重发。"},
		{title: "看渲染结果", desc: "HTML 代码点「运行」，右侧滑出分栏预览，拖动中间线调宽。"},
		{title: "按习惯调整", desc: "主题、字号、语气、朗读在设置里；生成中可直接输入打断。"},
	}, true)

	reveal("about-foot", 120, func() {
		ui.Text(c, "DeepMac "+Version+" · 本地原生客户端 · 内容由 AI 生成，重要信息请自行核实").
			FontSize(11).LineHeight(1.5).TextColor(p.faint).AlignSelf(ui.Center).Margin(2, 0, 4, 0)
	})
}

type aboutRow struct {
	icon  *ui.SVG
	title string
	desc  string
}
