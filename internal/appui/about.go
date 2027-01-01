package appui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type aboutCapability struct {
	icon  *iconDef
	title string
	desc  string
}

var aboutCapabilities = []aboutCapability{
	{iconSpark, "原生渲染引擎", "mygo 直接绘制，启动快、滚动跟手、动画顺滑。"},
	{iconPanel, "独立 HTML 预览", "点「运行」即在默认浏览器打开，可联网、可交互。"},
	{iconCode, "原生内容组件", "图表、Mermaid 与交互卡片边生成边呈现。"},
	{iconUsage, "本地优先与低内存", "数据与偏好只存本机，缓存限额，空闲自动释放。"},
}

// settingsAbout is the About tab, laid out like a macOS settings pane:
// centered app hero on top, then one grouped card for capabilities and a
// compact shortcuts card. Text never scales so it stays sharp.
func (a *App) settingsAbout(c *ui.Context, p palette) {
	openUpdates := func() {
		a.updatesOpen = true
		a.updatesRange = "all"
		a.updatesRangeIdx = 0
		a.resetUpdatesSheet()
		a.accentPopOpen = false
		a.accentPopKey = ""
		a.fontMenuOpen = ""
		a.fontMenuKey = ""
		a.voiceMenuOpen = false
		a.voiceMenuKey = ""
		a.redraw()
	}
	if a.settingsSearching() {
		a.settingsItem(c, p, T("检查更新"), func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, T("检查更新")).FontSize(13.5).FontWeight(500).TextColor(p.text)
					ui.Text(c, T("当前版本 DeepMac ")+Version+T("，查看近期更新内容")).FontSize(11.5).TextColor(p.muted)
				})
				btn := ui.Row(c).Height(28).Padding(0, 12).Radius(14).AlignItems(ui.Center).Gap(5).
					Cursor(ui.CursorPointer).Label(T("检查更新")).OnClick(func() {
					if a.updateReady {
						a.restartIntoUpdate()
					} else if a.updateRelease != nil {
						a.openUpdateNotes()
					} else {
						a.checkUpdates(true)
					}
				})
				bgT := p.accent
				if btn.Hovered() {
					bgT = p.accentHover
				}
				btn.Background(btn.AnimateColor("upd-search-bg", bgT, motionHover))
				btn.Children(func() {
					appIcon(c, iconRefresh, 11, p.accentInk)
					ui.Text(c, T("检查更新")).FontSize(11.5).FontWeight(600).TextColor(p.accentInk)
				})
			})
		})
		return
	}
	enter := func(delay int) *ui.ElementTransition {
		return &ui.ElementTransition{
			Animation:    &ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut, Delay: time.Duration(delay) * time.Millisecond},
			Enter:        &ui.Motion{Y: 7, Opacity: 0},
			ExitDuration: -1,
		}
	}

	// Hero ────────────────────────────────────────────────────────────────
	ui.Column(c).Key("about-hero").FillWidth().AlignItems(ui.Center).Gap(8).
		Padding(6, 0, 2, 0).Transition(*enter(0)).Children(func() {
		ui.Box(c).Size(54, 54).Radius(15).Center().Background(p.accent).
			Shadow(0, 8, 22, 0, p.accent.Alpha(0.28)).Children(func() {
			appIcon(c, iconSpark, 27, p.accentInk)
		})
		ui.Text(c, "DeepMac").FontSize(22).FontWeight(700).LetterSpacing(-0.4).TextColor(p.text)
		ui.Text(c, T("原生渲染 · 本地优先 · 轻快干净")).FontSize(12).TextColor(p.muted)

		ui.Row(c).AlignItems(ui.Center).Gap(9).Margin(2, 0, 0, 0).Children(func() {
			ui.Row(c).Height(28).Padding(0, 11).Radius(14).Background(p.bg).
				Border(1, p.hairline).AlignItems(ui.Center).Children(func() {
				ui.Text(c, T("版本 ")+Version).FontSize(11.5).FontWeight(560).TextColor(p.muted)
			})
			a.checkUpdateButton(c, p)
			softButton(c, p, T("更新内容"), false, func() {
				if a.updateRelease != nil {
					a.openUpdateNotes()
				} else {
					openUpdates()
				}
			})
		})
	})

	// Update status ───────────────────────────────────────────────────────
	if a.updateChecking || a.updateRelease != nil || a.updateErr != "" || a.updateCurrent {
		ui.Column(c).Key("about-update-status").FillWidth().Transition(*enter(30)).Children(func() {
			a.updateStatusCard(c, p)
		})
	}

	// Capabilities: one grouped card with hairline separators.
	group := ui.Column(c).Key("about-caps").FillWidth().Background(p.bg).
		Border(1, p.hairline).Radius(14).Clip().Transition(*enter(45))
	group.Children(func() {
		for i, cp := range aboutCapabilities {
			cp := cp
			idx := i
			row := ui.Row(c).Key("about-cap:"+string(rune('0'+idx))).FillWidth().Height(52).
				AlignItems(ui.Center).Gap(11).Padding(0, 13)
			ht := row.AnimateTo("hov", pickF(row.Hovered(), 1, 0), motionHover)
			if rendererReduceMotion(c) {
				ht = pickF(row.Hovered(), 1, 0)
			}
			row.Background(row.AnimateColor("cap-bg", p.bg.Mix(p.accent, 0.05*ht), motionHover))
			row.Children(func() {
				tile := ui.Box(c).Size(28, 28).Radius(8).Center().
					Background(row.AnimateColor("cap-tile", p.accent.Alpha(0.11), motionHover))
				tile.Children(func() {
					appIcon(c, cp.icon, 15, p.accent)
				})
				ui.Column(c).Grow(1).Gap(1).Children(func() {
					ui.Text(c, T(cp.title)).FontSize(12.5).FontWeight(600).TextColor(p.text)
					ui.Text(c, T(cp.desc)).FontSize(11.5).LineHeight(1.4).TextColor(p.muted).MaxLines(1)
				})
			})
			if i < len(aboutCapabilities)-1 {
				ui.Box(c).Height(1).FillWidth().Background(p.hairline).Margin(0, 52, 0, 0)
			}
		}
	})

	// Quick tips in a single quiet card.
	tips := ui.Column(c).Key("about-tips").FillWidth().Background(p.bg).
		Border(1, p.hairline).Radius(14).Padding(10, 14).Gap(6).
		Transition(*enter(90))
	tips.Children(func() {
		for _, tip := range []string{
			T("Enter 发送，Shift+Enter 换行；输入框为空时按 ↑ 回看上一条提问。"),
			T("HTML 代码块点「运行」，在默认浏览器中打开预览。"),
			T("主题、字体、排版与朗读都在设置里，改完即时生效。"),
		} {
			ui.Row(c).AlignItems(ui.Start).Gap(8).Children(func() {
				ui.Box(c).Size(4, 4).Radius(2).Background(p.accent.Alpha(0.75)).Margin(6, 0, 0, 0)
				ui.Text(c, tip).FontSize(11.5).LineHeight(1.5).TextColor(p.muted).Grow(1)
			})
		}
	})
}
