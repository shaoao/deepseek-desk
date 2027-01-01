package appui

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"deepmac/internal/i18n"
	"deepmac/internal/model"
	"deepmac/internal/service"
	"deepmac/internal/transport"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

var (
	linePresets  = []float64{1.45, 1.66, 1.85}
	spacePresets = []float64{0, 0.3, 0.6}
	speedPresets = []float64{0.75, 1, 1.25, 1.5, 2}
)

func nearestIdx(v float64, list []float64) int {
	best := 0
	bestD := math.Abs(v - list[0])
	for i := 1; i < len(list); i++ {
		if d := math.Abs(v - list[i]); d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// syncSettingsIndices aligns segmented controls with persisted settings.
var widthPresets = []float64{720, 780, 920}

func (a *App) syncSettingsIndices(s model.Settings) {
	if s.Language == "en" {
		a.settingsLang = 1
	} else {
		a.settingsLang = 0
	}
	a.settingsLineIdx = nearestIdx(s.LineHeight, linePresets)
	a.settingsSpaceIdx = nearestIdx(s.LetterSpacing, spacePresets)
	a.settingsSpeedIdx = nearestIdx(s.ReadSpeed, speedPresets)
	a.settingsWidthIdx = nearestIdx(s.ContentWidth, widthPresets)
	a.settingsSendAnimIdx = sendAnimIndex(s.SendAnim)
	a.settingsOutputAnimIdx = outputAnimIndex(s.OutputAnim)
	if s.StartupPage == model.StartupPageLast {
		a.settingsStartup = 1
	} else {
		a.settingsStartup = 0
	}
}

func (a *App) openSettings() {
	a.markUpdateDotDismissed()
	a.confirmLogout = false
	a.closeUsage()
	a.closeSearchPanel()
	a.closeFind()
	set := a.svc.Settings()
	a.syncSettingsIndices(set)
	a.toneSel = set.Tone
	a.settingsOpen = true
	a.settingsSearchFocus = false
	if a.settingsTab == "reading" {
		a.settingsTab = "appearance"
	}
	a.voiceMenuOpen = false
	a.voiceMenuKey = ""
	a.accentPopOpen = false
	a.accentPopKey = ""
	a.fontMenuOpen = ""
	a.fontMenuKey = ""
	a.updatesOpen = false
	a.settingsScroll = ui.ScrollState{}
	a.settingsRight = ui.ScrollState{}
	a.closeSharedLinks()
	a.closeLoginDevices()
	a.loadVoices()
	a.promptDraft = a.readRendererPromptDraft()
	a.loadUsageLedger()
	if a.settingsTab == "data" {
		a.dataNeedInit = true
		a.bootDataTab()
	}
	a.redraw()
}

func (a *App) closeSettings() {
	a.settingsOpen = false
	a.settingsQuery = ""
	a.settingsSearchFocus = false
	a.settingsHighlight = ""
	a.confirmLogout = false
	a.voiceMenuOpen = false
	a.voiceMenuKey = ""
	a.accentPopOpen = false
	a.accentPopKey = ""
	a.fontMenuOpen = ""
	a.fontMenuKey = ""
	a.updatesOpen = false
	a.updateNotesOpen = false
	a.closeSharedLinks()
	a.closeLoginDevices()
	a.redraw()
}

type settingsTabDef struct {
	id    string
	label string
	icon  *iconDef
}

var settingsTabs = []settingsTabDef{
	{"account", "账号管理", iconUser},
	{"appearance", "外观", iconGear},
	{"chat", "通用", iconSpark},
	{"memory", "记忆", iconMemory},
	{"shortcuts", "指令", iconSliders},
	{"keys", "快捷键", iconKeyboard},
	{"voice", "朗读", iconVolume},
	{"data", "数据管理", iconUsage},
	{"about", "关于", iconInfo},
}

func (a *App) settingsTabLabel() string {
	for _, t := range settingsTabs {
		if t.id == a.settingsTab {
			return T(t.label)
		}
	}
	return T("设置")
}

// settingsPanelRect returns the fixed centered panel rectangle for the current
// window, clamped to 94% width / 88% height so it fits smaller displays.
func (a *App) settingsPanelRect() (float32, float32, float32, float32) {
	winW, winH := float32(1120), float32(780)
	if a.win != nil {
		if w, h := a.win.ContentSize(); w > 0 && h > 0 {
			winW, winH = float32(w), float32(h)
		}
	}
	pw, ph := float32(780), float32(580)
	if maxW := winW * 0.94; pw > maxW {
		pw = maxW
	}
	if maxH := winH * 0.88; ph > maxH {
		ph = maxH
	}
	return (winW - pw) / 2, (winH - ph) / 2, pw, ph
}

// settingsOverlay is a centered two-pane settings dialog over a blurred
// backdrop, matching the reference layout: section list on the left and the
// active section's controls on the right.
func (a *App) settingsOverlay(c *ui.Context, p palette, snap service.Snapshot) {
	overlay := ui.Box(c).Key("settings-overlay").
		Absolute().Left(0).Top(0).Right(0).Bottom(0)
	target := float32(0)
	anim := motionModalOut
	if a.settingsOpen {
		target = 1
		anim = motionModalIn
	}
	t := overlay.AnimateTo("modal", target, anim)
	// A closed overlay must never take pointer events from the UI beneath it.
	overlay.IgnoreInput(!a.settingsOpen)
	if t <= 0.002 {
		return
	}
	overlay.Modal()
	if !p.paper {
		overlay.Material(glass.Blur{Radius: 28})
	}
	overlay.
		Background(scrimColorA(p, p.scrimA*t)).
		OnClick(func() {
			if a.settingsOpen {
				a.closeSettings()
			}
		})
	overlay.Children(func() {
		shadowA := float32(0.5)
		if !p.dark {
			shadowA = 0.18
		}
		// Fixed rectangle derived from the window size: opening popovers or
		// changing tab content can never move or resize the panel.
		px, py, pw, ph := a.settingsPanelRect()
		// The panel itself is the modal's first focus stop, so opening
		// settings never throws the caret into the search field; the field
		// only takes focus when the user clicks it.
		panelBG := p.surface
		if p.paper {
			panelBG = p.bg
		}
		panel := ui.Row(c).Key("settings-panel").Focusable().
			Absolute().Left(px).Top(py).Width(pw).Height(ph).
			Background(panelBG).Radius(20).
			Shadow(0, 24, 64, 0, ui.RGBA(0, 0, 0, shadowA*t)).
			Opacity(clamp01((t - 0.12) / 0.88)).Clip()
		if p.paper {
			handOutline(panel, p, 20, 0x5E77, handLineStrong)
		} else {
			panel.Border(1, p.borderStrong)
		}
		// Absorb clicks inside the panel so only the scrim dismisses.
		panel.OnClick(func() {})
		panel.Children(func() {
			a.settingsSidebar(c, p)
			if p.paper {
				// Hand-ruled gutter between the settings index and the page.
				sep := ui.Box(c).Width(7).FillHeight().IgnoreInput(true)
				sep.Draw(func(pt *ui.Painter, r ui.Rect) {
					if r.H < 12 {
						return
					}
					handStrokeV(pt, r.X+3.5, r.Y+4, r.Y+r.H-4, 1.15, p.ink.Alpha(0.26), 0.8, 0x5E71)
				})
			} else {
				ui.Box(c).Width(1).FillHeight().Background(p.hairline)
			}
			a.settingsMain(c, p, snap)
			a.sharedLinksPage(c, p)
			a.loginDevicesPage(c, p)
		})
		if p.paper {
			// A strip of washi tape over the cover corner of the settings notebook.
			handTape(c, p, 74, -5).Absolute().Left(px + 34).Top(py - 6).
				Opacity(clamp01((t - 0.12) / 0.88))
		}
		if a.voiceMenuOpen {
			ui.Box(c).Key("voice-menu-scrim").Absolute().Left(0).Top(0).Right(0).Bottom(0).
				Cursor(ui.CursorPointer).OnClick(func() {
				a.voiceMenuOpen = false
				a.redraw()
			})
		}
		if a.accentPopOpen || a.fontMenuOpen != "" {
			ui.Box(c).Key("appearance-pop-scrim").Absolute().Left(0).Top(0).Right(0).Bottom(0).
				OnClick(func() {
					a.accentPopOpen = false
					a.fontMenuOpen = ""
					a.redraw()
				})
		}
		a.voiceMenuOverlay(c, p)
		a.accentPickerOverlay(c, p, snap.Settings)
		a.fontMenuOverlay(c, p, snap.Settings)
		a.updatesModalOverlay(c, p)
		a.updateNotesOverlay(c, p)
	})
}

type settingsSearchItem struct {
	Tab      string
	Title    string
	Keywords string
}

// settingsSearchIndex mirrors the real setting controls rendered in each
// section: Title must match the title passed to settingsItem/toggleRow so a
// search hit renders that exact original control, ready to use immediately.
var settingsSearchIndex = []settingsSearchItem{
	{"account", "账号与登录", "账号 登录 退出 账户 个人 手机号 头像 account login"},
	{"account", "登录设备管理", "登录 设备 管理 退出 其他设备 device devices login sessions manage"},
	{"account", "用量与额度", "用量 额度 次数 剩余 账单 消耗 套餐 usage quota"},
	{"account", "退出登录", "退出登录 登出 清除缓存 注销 logout signout"},
	{"appearance", "界面语言", "界面 语言 中文 English 英文 language interface chinese"},
	{"appearance", "主题模式", "深色 浅色 暗色 夜间 手绘 手账 手写 涂鸦 素描 便签 胶带 暖纸 跟随系统 外观 hand sketch doodle paper dark light theme mode"},
	{"appearance", "主题色", "主题色 强调色 颜色 蓝色 紫色 绿色 橙色 朱砂 red accent color"},
	{"appearance", "字体大小", "字体 字号 大小 文字大小 font size text"},
	{"appearance", "字体样式", "字体 苹方 宋体 黑体 无衬线 衬线 font family"},
	{"appearance", "行间距", "行距 行间距 间距 排版 line height spacing"},
	{"appearance", "字间距", "字距 字间距 字符间距 letter spacing tracking"},
	{"appearance", "内容宽度", "宽度 边距 对话宽度 页面宽度 content width padding"},
	{"chat", "启动页面", "启动 打开 首页 默认 页面 新对话 上次 恢复 startup launch open start page last new chat"},
	{"chat", "回答语气", "语气 风格 吐槽 专业 幽默 温柔 tone style"},
	{"chat", "内容渲染器", "渲染 卡片 图表 流程图 mermaid chart card 代码块 可视化 renderer"},
	{"chat", "渲染器演示", "演示 示例 预览 renderer demo preview"},
	{"chat", "卡片收藏夹", "收藏 收藏夹 书签 卡片 图表 流程图 复用 favorites bookmark"},
	{"chat", "追问建议", "追问 建议 推荐问题 关联问题 接下来 follow up suggestions"},
	{"chat", "流式时展开思考过程", "思考 推理 深度思考 展开 思维 think reasoning expand"},
	{"chat", "回答结束后自动折叠思考", "思考 折叠 自动收起 收起思考 collapse think"},
	{"chat", "默认开启深度思考", "深度思考 思考 推理 默认 think reasoning default"},
	{"chat", "默认开启联网搜索", "联网 搜索 上网 网页 搜索网络 web search online"},
	{"chat", "显示生成统计", "速度 token 统计 生成速度 用时 耗时 tokens speed stats"},
	{"chat", "输出动画", "输出 流式 回答 动画 模糊 模糊前沿 淡入 文字 清晰 关闭 streaming output animation blur fade"},
	{"chat", "发送动画", "发送 动画 消息 气泡 升起 流光 丝带 羽毛 礼花 默认 随机 send animation"},
	{"chat", "重新生成时保留对比", "重新生成 对比 保留 旧回答 并排 regenerate compare"},
	{"memory", "启用长期记忆", "记忆 长期记忆 开启 关闭 memory enable"},
	{"memory", "自动整理记忆", "记忆 长期记忆 自动整理 自动记忆 memory auto"},
	{"memory", "记忆库管理", "记忆库 管理 添加 编辑 删除 清空 memory library manage"},
	{"memory", "导出记忆库", "记忆 导出 备份 memory export backup"},
	{"memory", "导入记忆库", "记忆 导入 恢复 memory import restore"},
	{"memory", "清空全部记忆", "记忆 清空 删除全部 memory clear"},
	{"keys", "快捷键总览与自定义", "快捷键 键盘 自定义 全局 组合键 录制 shortcut keyboard hotkey global custom"},
	{"shortcuts", "快捷指令", "快捷指令 指令 斜杠 命令 模板 提示词 slash command prompt shortcut"},
	{"voice", "朗读音色", "音色 声音 语音 朗读 配音 voice tts sound"},
	{"voice", "朗读倍速", "倍速 语速 朗读速度 快慢 speed rate"},
	{"data", "数据用于优化体验", "数据 优化体验 隐私 分享 开关 privacy optimization"},
	{"data", "我共享的链接", "共享 分享 链接 公开 管理 share shared links"},
	{"data", "导出所有历史对话", "导出 备份 下载 聊天记录 对话 数据 export backup download"},
	{"data", "本地缓存", "缓存 清理 存储 占用 清除 cache storage clear"},
	{"about", "检查更新", "更新 版本 升级 检查更新 新版本 关于 update version release"},
}

func settingsSearchMatch(query string) []settingsSearchItem {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	var exact, partial []settingsSearchItem
	for _, it := range settingsSearchIndex {
		title := strings.ToLower(T(it.Title))
		blob := strings.ToLower(it.Title + " " + T(it.Title) + " " + it.Keywords)
		for _, t := range settingsTabs {
			if t.id == it.Tab {
				blob += " " + strings.ToLower(t.label+" "+T(t.label))
			}
		}
		if title == q || strings.HasPrefix(title, q) {
			exact = append(exact, it)
		} else if strings.Contains(blob, q) {
			partial = append(partial, it)
		}
	}
	return append(exact, partial...)
}

func (a *App) settingsSearching() bool {
	return strings.TrimSpace(a.settingsQuery) != ""
}

func (a *App) settingsHit(title string) bool {
	if !a.settingsSearching() {
		return true
	}
	for _, it := range settingsSearchMatch(a.settingsQuery) {
		if it.Title == title || T(it.Title) == title {
			return true
		}
	}
	return false
}

// settingsItem renders one real setting control. In normal mode it renders
// in place without changing the existing layout. During search only matching
// controls are drawn, each in a clean uniform card so it can be operated on
// immediately without an extra click-through step.
func (a *App) settingsItem(c *ui.Context, p palette, title string, render func()) {
	if !a.settingsHit(title) {
		return
	}
	if !a.settingsSearching() {
		render()
		return
	}
	box := ui.Column(c).Key("setting-hit:"+title).FillWidth().
		Padding(12, 14, 12, 14).Radius(12).
		Background(p.surface)
	if p.paper {
		handOutline(box, p, 11, handSeed("hit:"+title), handLineSoft)
	} else {
		box.Border(1, p.hairline)
	}
	box.Children(render)
}

// settingsGroup wraps closely related settings in a quiet Apple-style card
// with a small section heading. While searching it renders children directly
// so each hit keeps its own uniform search-result card.
func (a *App) settingsGroup(c *ui.Context, p palette, title string, render func()) {
	if a.settingsSearching() {
		render()
		return
	}
	ui.Column(c).Key("settings-group:" + title).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Padding(0, 3).Children(func() {
			ui.Box(c).Size(5, 5).Radius(2.5).Background(p.accent.Alpha(0.85)).Shrink(0)
			ui.Text(c, T(title)).FontSize(12).FontWeight(600).LetterSpacing(0.2).TextColor(p.muted)
		})
		card := ui.Column(c).Key("settings-group-card:"+title).FillWidth().
			Padding(13, 15, 13, 15).Gap(12).Radius(14).Background(p.surface)
		if p.paper {
			handOutline(card, p, 14, handSeed("settings-group:"+title), handLineSoft)
		} else {
			card.Border(1, p.hairline)
		}
		card.Children(render)
	})
}

func (a *App) settingsDivider(c *ui.Context, p palette) {
	if a.settingsSearching() {
		return
	}
	if p.paper {
		// A lightly ruled pencil line, with its own little wobble per tab.
		handRule(c, p, handSeed("divider:"+a.settingsTab))
		return
	}
	ui.Box(c).Height(1).FillWidth().Background(p.hairline)
}

func (a *App) selectSettingsTab(tabID, highlight string, fromSearch bool) {
	if tabID == "about" {
		a.markUpdateDotDismissed()
	}
	a.settingsTab = tabID
	a.settingsRight = ui.ScrollState{}
	a.voiceMenuOpen = false
	a.voiceMenuKey = ""
	a.accentPopOpen = false
	a.accentPopKey = ""
	a.fontMenuOpen = ""
	a.fontMenuKey = ""
	a.updatesOpen = false
	if highlight != "" {
		a.settingsHighlight = highlight
	} else {
		a.settingsHighlight = ""
	}
	if fromSearch {
		a.settingsQuery = ""
	}
	if tabID == "account" || tabID == "data" {
		a.loadUsageLedger()
	}
	if tabID == "data" {
		a.enterDataTab()
	}
	a.redraw()
}

func (a *App) settingsSidebar(c *ui.Context, p palette) {
	side := ui.Column(c).Key("settings-side").Width(188).FillHeight().Background(p.sidebarSolid).
		Padding(14, 8, 12, 8).Gap(2)
	sidePrev := side.Bounds()
	side.Children(func() {
		if strings.TrimSpace(a.settingsQuery) == "" {
			a.slidingIndicator(c, p, "settings-indicator",
				a.settingsIndY, a.settingsIndH, a.settingsValid, a.settingsSnap, false, 8, 8)
			a.settingsSnap = false
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(4, 10, 10, 10).Children(func() {
			appIcon(c, iconGear, 15, p.muted)
			t := ui.Text(c, T("设置")).FontSize(14.5).FontWeight(620).TextColor(p.text)
			handUnderline(t, p, 1, 0x5E7A, p.highlighter.Alpha(0.72))
		})

		// Apple-style search field above 账号管理, flush with the category rows.
		searchWrap := ui.Row(c).Height(30).FillWidth().Margin(0, 0, 8, 0).Padding(0, 8).Radius(8).
			AlignItems(ui.Center).Gap(6).
			Background(p.surface)
		if !p.paper {
			searchWrap.Border(1, p.hairline)
		}
		searchWrap.Children(func() {
			appIcon(c, iconSearch, 13, p.faint).Shrink(0)
			inp := ui.TextInputBase(c.Key("settings-search-input"), &a.settingsQuery).Grow(1).Height(26).
				FontSize(12.5).TextColor(p.text).Placeholder(T("搜索设置")).PlaceholderColor(p.faint).
				CaretWidth(1.5).CaretColor(p.accent).Label(T("搜索设置"))
			if strings.TrimSpace(a.settingsQuery) != "" || a.settingsSearchFocus {
				inp.Focus(ui.FocusOptions{PreventScroll: true})
			}
			inp.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape {
					a.settingsQuery = ""
					a.settingsSearchFocus = false
					a.settingsRight = ui.ScrollState{}
					a.redraw()
					return true
				}
				a.settingsSearchFocus = true
				a.settingsRight = ui.ScrollState{}
				return false
			})
			if strings.TrimSpace(a.settingsQuery) != "" {
				clearBtn := ui.Box(c).Size(18, 18).Radius(9).Center().Shrink(0).
					Cursor(ui.CursorPointer).Label(T("清空搜索")).Tooltip(T("清空")).OnClick(func() {
					a.settingsQuery = ""
					a.settingsSearchFocus = true
					a.redraw()
				})
				clearBtn.Background(pick(clearBtn.Hovered(), p.borderStrong, p.border))
				clearBtn.Children(func() {
					appIcon(c, iconX, 10, p.muted)
				})
			}
		})
		if p.paper {
			handOutline(searchWrap, p, 8, 0x5EA, handLineSoft)
			ui.Box(c).Height(4).FillWidth().Margin(0, 2, 6, 2).Children(func() {
				handRule(c, p, 0x5EB)
			})
		}

		// Search results render in the right pane by section; the left pane
		// always keeps the full category list so navigation never jumps.
		a.settingsPrev = ui.Rect{}
		for _, tab := range settingsTabs {
			tab := tab
			active := !a.settingsSearching() && a.settingsTab == tab.id
			row := ui.Row(c).Key("settings-tab:"+tab.id).Height(36).FillWidth().
				AlignItems(ui.Center).Gap(10).Padding(0, 10).Radius(9).
				Cursor(ui.CursorPointer).Label(T(tab.label)).OnClick(func() {
				a.selectSettingsTab(tab.id, "", false)
			})
			bgT := ui.Transparent
			if !active && row.Hovered() {
				bgT = p.surfaceHov
			}
			bg := row.AnimateColor("tab-bg", bgT, motionHover)
			row.Background(bg)
			row.Children(func() {
				fg := p.muted
				if active {
					fg = p.accent
				}
				appIcon(c, tab.icon, 16, fg)
				ui.Text(c, T(tab.label)).FontSize(13).TextColor(fg).Grow(1)
				if tab.id == "about" && a.updateDotVisible() {
					ui.Box(c).Key("settings-about-dot").Size(5, 5).Radius(2.5).
						Background(p.accent).Shrink(0).Margin(0, 2, 0, 0)
				}
			})
			if active {
				a.settingsPrev = row.Bounds()
			}
		}
		if a.settingsPrev.H > 0 && sidePrev.H > 0 {
			if !a.settingsValid {
				a.settingsSnap = true
			}
			a.settingsIndY = a.settingsPrev.Y - sidePrev.Y
			a.settingsIndH = a.settingsPrev.H
			a.settingsValid = true
		} else {
			a.settingsValid = false
		}
	})
}

func (a *App) settingsMain(c *ui.Context, p palette, snap service.Snapshot) {
	q := strings.TrimSpace(a.settingsQuery)
	title := a.settingsTabLabel()
	if q != "" {
		title = T("搜索设置")
	}
	ui.Column(c).Key("settings-main").Grow(1).FillHeight().Children(func() {
		ui.Row(c).FillWidth().Padding(20, 20, 12, 20).AlignItems(ui.Center).Children(func() {
			t := ui.Text(c, title).FontSize(17).FontWeight(640).TextColor(p.text).Grow(1)
			handUnderline(t, p, 1, 0x5E7C, p.highlighter.Alpha(0.66))
			iconButton(c, p, iconX, 28, T("关闭设置"), func() { a.closeSettings() })
		})
		if p.paper {
			handRule(c, p, 0x5E7D)
		} else {
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		}
		ui.Scroll(c).Key("settings-main-scroll").FillWidth().Grow(1).
			TrackScroll(&a.settingsRight).Children(func() {
			gap := float32(14)
			if q != "" {
				gap = 18
			}
			ui.Column(c).FillWidth().Padding(18, 12, 20, 20).Gap(gap).Children(func() {
				if q != "" {
					a.settingsSearchResults(c, p, snap)
				} else {
					a.settingsBody(c, p, snap)
				}
			})
		})
	})
}

// settingsSearchResults renders every matching setting as its real control,
// grouped under its section heading, so the user can operate it immediately.
func (a *App) settingsSearchResults(c *ui.Context, p palette, snap service.Snapshot) {
	results := settingsSearchMatch(a.settingsQuery)
	if len(results) == 0 {
		ui.Column(c).FillWidth().Center().Gap(5).Padding(60, 20).Children(func() {
			ui.Text(c, T("无匹配设置")).FontSize(13.5).FontWeight(560).TextColor(p.muted)
			ui.Text(c, T("试试其他关键词")).FontSize(11.5).TextColor(p.faint)
		})
		return
	}
	ui.Column(c).FillWidth().Gap(18).Children(func() {
		for _, tab := range settingsTabs {
			count := 0
			for _, it := range results {
				if it.Tab == tab.id {
					count++
				}
			}
			if count == 0 {
				continue
			}
			ui.Column(c).Key("settings-hit-section:" + tab.id).FillWidth().Gap(9).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Padding(0, 2).Children(func() {
					appIcon(c, tab.icon, 14, p.accent)
					ui.Text(c, T(tab.label)).FontSize(12.5).FontWeight(600).TextColor(p.muted)
					ui.Text(c, strconv.Itoa(count)+T(" 项")).FontSize(11).TextColor(p.faint)
				})
				a.settingsBodyTab(c, p, snap, tab.id)
			})
		}
	})
}

func (a *App) settingsBody(c *ui.Context, p palette, snap service.Snapshot) {
	a.settingsBodyTab(c, p, snap, a.settingsTab)
}

func (a *App) settingsBodyTab(c *ui.Context, p palette, snap service.Snapshot, tabID string) {
	s := snap.Settings
	switch tabID {
	case "chat":
		a.settingsGroup(c, p, "启动与首页", func() {
			a.settingsItem(c, p, T("启动页面"), func() {
				ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, T("启动页面")).FontSize(13.5).FontWeight(500).TextColor(p.text)
						ui.Text(c, T("打开 DeepMac 时进入新对话，或回到上次关闭前所在的页面")).FontSize(11.5).LineHeight(1.4).TextColor(p.muted)
					})
					handSegmented(c, p, &a.settingsStartup, "startup", []string{T("新对话"), T("上次页面")}, func() {
						page := model.StartupPageNew
						if a.settingsStartup == 1 {
							page = model.StartupPageLast
						}
						a.svc.PatchSettings(func(st *model.Settings) { st.StartupPage = page })
					})
				})
			})
		})
		a.settingsGroup(c, p, "对话与内容", func() {
			a.settingsItem(c, p, T("回答语气"), func() { a.settingsTonePicker(c, p, s) })
			a.settingsDivider(c, p)
			a.toggleRow(c, p, T("内容渲染器"), T("开启后将 mermaid / chart / card 代码块直接渲染为图表与交互卡片；html 代码块不受此开关影响，始终显示代码并可在点击「运行」后于默认浏览器打开预览（可联网、可交互）。"),
				s.ContentRenderers, func(v bool) {
					a.svc.PatchSettings(func(st *model.Settings) {
						st.ContentRenderers = v
						st.DisableRendererPrompt = false
					})
				})
			a.settingsDivider(c, p)
			a.settingsItem(c, p, T("渲染器演示"), func() {
				ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Text(c, T("渲染器演示")).FontSize(13.5).FontWeight(500).TextColor(p.text)
						ui.Text(c, T("离线展示全部类型与异常、流式占位状态，不消耗对话请求")).FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
					})
					softButton(c, p, T("打开演示"), false, func() {
						a.closeSettings()
						a.openRendererDemo()
					})
				})
			})
			a.settingsDivider(c, p)
			a.toggleRow(c, p, T("卡片收藏夹"), T("开启后可在卡片右上角点书签收藏，并从侧栏书签进入收藏夹页面；关闭后隐藏入口与收藏按钮，已收藏的卡片仍会保留"),
				!s.DisableCardFavorites, func(v bool) {
					a.svc.PatchSettings(func(st *model.Settings) { st.DisableCardFavorites = !v })
					if !v {
						a.closeFavorites()
					}
				})
			a.settingsDivider(c, p)
			a.toggleRow(c, p, T("追问建议"), T("默认关闭：回答结束后在下方显示 3 个可点击的追问标签，点击会带着过渡动画直接发送；开启后新回复生效"),
				s.FollowUps, func(v bool) {
					a.svc.PatchSettings(func(st *model.Settings) { st.FollowUps = v })
				})
		})
		a.settingsGroup(c, p, "思考与联网", func() {
			a.toggleRow(c, p, T("流式时展开思考过程"), T("深度思考的回复在生成中自动展开思考内容"),
				s.ShowThink, func(v bool) {
					a.svc.PatchSettings(func(st *model.Settings) { st.ShowThink = v })
				})
			a.settingsDivider(c, p)
			a.toggleRow(c, p, T("回答结束后自动折叠思考"), T("默认关闭：回答完成时保留思考内容展开，避免答案区跳动；开启后才在回答结束时自动折叠"),
				s.AutoCollapseThink, func(v bool) {
					a.svc.PatchSettings(func(st *model.Settings) { st.AutoCollapseThink = v })
				})
			a.settingsDivider(c, p)
			a.toggleRow(c, p, T("默认开启深度思考"), T("新消息默认打开输入框下方的“深度思考”"),
				s.Thinking, func(v bool) {
					a.svc.PatchSettings(func(st *model.Settings) { st.Thinking = v })
				})
			a.settingsDivider(c, p)
			a.toggleRow(c, p, T("默认开启联网搜索"), T("新消息默认打开“联网搜索”"),
				s.Search, func(v bool) {
					a.svc.PatchSettings(func(st *model.Settings) { st.Search = v })
				})
		})
		a.settingsGroup(c, p, "回答显示", func() {
			a.toggleRow(c, p, T("显示生成统计"), T("在回答下方显示输出速度、Token 用量与用时，数字变化带平滑动画"),
				s.ShowStats, func(v bool) {
					a.svc.PatchSettings(func(st *model.Settings) { st.ShowStats = v })
				})
			a.settingsDivider(c, p)
			a.settingsItem(c, p, T("发送动画"), func() {
				a.settingsSendAnimPicker(c, p)
			})
			a.settingsDivider(c, p)
			a.settingsItem(c, p, T("输出动画"), func() {
				a.settingsOutputAnimPicker(c, p)
			})
		})
	case "voice":
		a.settingsVoice(c, p, s)
	case "memory":
		a.settingsMemory(c, p, snap)
	case "shortcuts":
		a.settingsShortcuts(c, p, snap)
	case "keys":
		a.settingsKeys(c, p, snap)
	case "account":
		a.settingsAccount(c, p, snap)
	case "about":
		a.settingsAbout(c, p)
	case "data":
		a.settingsData(c, p, snap)
	default:
		a.settingsAppearance(c, p, s)
	}
}

func (a *App) settingsAppearance(c *ui.Context, p palette, s model.Settings) {
	a.settingsItem(c, p, T("界面语言"), func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, T("界面语言")).FontSize(13.5).FontWeight(500).TextColor(p.text)
				ui.Text(c, T("仅切换界面文字与菜单，不影响对话内容与功能")).FontSize(11.5).LineHeight(1.4).TextColor(p.muted)
			})
			handSegmented(c, p, &a.settingsLang, "lang", []string{T("中文"), "English"}, func() {
				en := a.settingsLang == 1
				a.svc.PatchSettings(func(st *model.Settings) {
					if en {
						st.Language = "en"
					} else {
						st.Language = ""
					}
				})
				a.applyUILanguage(a.svc.Settings())
			})
		})
	})
	a.settingsItem(c, p, T("主题模式"), func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, T("主题模式")).FontSize(13.5).FontWeight(500).TextColor(p.text)
				sub := T("跟随系统随 macOS 外观自动切换")
				if s.Theme == model.ThemeHand {
					sub = T("手绘手账：暖纸格子、手描墨线、便签胶带与固定朱砂红配色，哑光无模糊")
				}
				ui.Text(c, sub).FontSize(11.5).LineHeight(1.4).TextColor(p.muted)
			})
			handSegmented(c, p, &a.settingsTheme, "theme", []string{T("跟随系统"), T("浅色"), T("深色"), T("手绘")}, func() {
				mode := model.ThemeSystem
				switch a.settingsTheme {
				case 1:
					mode = model.ThemeLight
				case 2:
					mode = model.ThemeDark
				case 3:
					mode = model.ThemeHand
				}
				a.svc.PatchSettings(func(st *model.Settings) { st.Theme = mode })
			})
		})
	})
	a.settingsItem(c, p, T("主题色"), func() {
		if s.Theme == model.ThemeHand {
			// The hand-drawn theme uses a fixed, hand-picked palette; keep the
			// swatches for the other themes untouched.
			ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, T("手绘主题色")).FontSize(13.5).FontWeight(500).TextColor(p.text)
					ui.Text(c, T("固定配色：朱砂红 C9553D · 芥末黄 E8B94F · 暖纸墨色 4A3D2D；切回浅色/深色后仍使用你选择的主题色")).FontSize(11.5).LineHeight(1.45).TextColor(p.muted)
				})
				for i, col := range []ui.Color{p.accent, p.highlighter, p.ink, p.noteButter} {
					sw := ui.Box(c).Size(20, 20).Radius(10).Background(col)
					if p.paper {
						handOutline(sw, p, 10, uint32(0x7700+i*17), handLineNormal)
					}
				}
			})
		} else {
			a.settingsAccentPicker(c, p, s)
		}
	})
	a.settingsDivider(c, p)

	// Fonts: label + family/weight selectors + a live preview line, no card box.
	a.settingsItem(c, p, T("字体样式"), func() {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			a.settingsFontRow(c, p, s, false)
			if p.paper {
				handRule(c, p, 0x5E91)
			} else {
				ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			}
			a.settingsFontRow(c, p, s, true)
		})
	})
	a.settingsDivider(c, p)

	// Reading typography merged from the former 阅读样式 tab.
	ui.Column(c).FillWidth().Gap(7).Children(func() {
		if !a.settingsSearching() {
			ui.Text(c, T("阅读排版")).FontSize(11.5).FontWeight(600).TextColor(p.faint)
		}
		a.settingsItem(c, p, T("字体大小"), func() {
			ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Text(c, T("字体大小")).FontSize(13.5).FontWeight(500).TextColor(p.text).Grow(1)
				cur := float64(int(math.Round(s.FontSize)))
				a.settingsStepper(c, p, "font-size", int(cur), 12, 22, func(v int) {
					a.svc.PatchSettings(func(st *model.Settings) { st.FontSize = float64(v) })
				})
			})
		})
		a.settingsItem(c, p, T("行间距"), func() {
			ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Text(c, T("行间距")).FontSize(13.5).FontWeight(500).TextColor(p.text).Grow(1)
				handSegmented(c, p, &a.settingsLineIdx, "line", []string{T("紧凑"), T("标准"), T("宽松")}, func() {
					v := linePresets[a.settingsLineIdx]
					a.svc.PatchSettings(func(st *model.Settings) { st.LineHeight = v })
				})
			})
		})
		a.settingsItem(c, p, T("字间距"), func() {
			ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Text(c, T("字间距")).FontSize(13.5).FontWeight(500).TextColor(p.text).Grow(1)
				handSegmented(c, p, &a.settingsSpaceIdx, "space", []string{T("标准"), T("微宽"), T("宽松")}, func() {
					v := spacePresets[a.settingsSpaceIdx]
					a.svc.PatchSettings(func(st *model.Settings) { st.LetterSpacing = v })
				})
			})
		})
		a.settingsItem(c, p, T("内容宽度"), func() {
			ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Text(c, T("内容宽度")).FontSize(13.5).FontWeight(500).TextColor(p.text).Grow(1)
				handSegmented(c, p, &a.settingsWidthIdx, "width", []string{T("标准"), T("默认"), T("宽屏")}, func() {
					v := widthPresets[a.settingsWidthIdx]
					a.svc.PatchSettings(func(st *model.Settings) { st.ContentWidth = v })
					a.redraw()
				})
			})
		})
		if !a.settingsSearching() {
			ui.Row(c).AlignItems(ui.Center).Padding(2, 0, 0, 0).Children(func() {
				ui.Text(c, T("调整正文、思考过程与输入框的排版，改动即时生效")).FontSize(11.5).TextColor(p.faint).Grow(1)
				btn := ui.Row(c).Height(26).Padding(0, 10).Radius(8).
					Cursor(ui.CursorPointer).Label(T("恢复默认排版")).OnClick(func() {
					a.svc.PatchSettings(func(st *model.Settings) {
						st.FontSize = model.DefaultFontSize
						st.LineHeight = model.DefaultLineHeight
						st.LetterSpacing = model.DefaultLetterSpacing
					})
					a.syncSettingsIndices(a.svc.Settings())
					a.redraw()
				})
				bg := btn.AnimateColor("reset-type-bg", pick(btn.Hovered(), p.surfaceHov, ui.Transparent), motionHover)
				btn.Background(bg)
				btn.Children(func() {
					ui.Text(c, T("恢复默认")).FontSize(12).TextColor(p.muted)
				})
			})
		}
	})
}

// settingsSendAnimPicker lets the user choose the plain default, one of five
// bespoke send-message animations, or random; the description under the
// segmented control updates live.
func (a *App) settingsSendAnimPicker(c *ui.Context, p palette) {
	labels := make([]string, len(sendAnimStyles))
	for i, st := range sendAnimStyles {
		labels[i] = T(st.Name)
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, T("发送动画")).FontSize(13.5).FontWeight(500).TextColor(p.text)
				ui.Text(c, T("每次发出消息时新气泡的入场动画，可选无、五种连贯动画或随机；默认气泡升起")).FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
			})
		})
		if i18n.English() {
			// Seven English labels are wider than the settings column, so use
			// a wrapping segmented track: options flow onto a second line
			// instead of clipping off the right edge, while keeping the same
			// raised-pill grammar as the native control.
			track := ui.Row(c).Key("send-anim-seg").FillWidth().Wrap().AlignItems(ui.Center).Gap(4).
				Padding(4).Radius(10).Background(p.surface)
			if !p.paper {
				track.Border(1, p.border)
			} else {
				handOutline(track, p, 10, 0x5EA9, handLineSoft)
			}
			track.Children(func() {
				for i, label := range labels {
					idx := i
					active := a.settingsSendAnimIdx == i
					opt := ui.Row(c).Key(fmt.Sprintf("send-anim-opt-%d", i)).Height(28).
						Padding(0, 12).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					opt.OnClick(func() {
						a.settingsSendAnimIdx = idx
						id := sendAnimStyles[idx].ID
						a.svc.PatchSettings(func(st *model.Settings) { st.SendAnim = id })
						a.redraw()
					})
					if active {
						opt.Background(p.bg).Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.12))
					} else if opt.Hovered() {
						opt.Background(p.surfaceHov)
					}
					opt.Children(func() {
						ui.Text(c, label).FontSize(12.5).FontWeight(500).
							TextColor(pick(active, p.text, p.muted))
					})
				}
			})
		} else {
			handSegmented(c, p, &a.settingsSendAnimIdx, "send-anim", labels, func() {
				idx := a.settingsSendAnimIdx
				if idx < 0 {
					idx = 0
				}
				if idx >= len(sendAnimStyles) {
					idx = len(sendAnimStyles) - 1
				}
				id := sendAnimStyles[idx].ID
				a.svc.PatchSettings(func(st *model.Settings) { st.SendAnim = id })
			})
		}
		cur := sendAnimStyles[0]
		if a.settingsSendAnimIdx >= 0 && a.settingsSendAnimIdx < len(sendAnimStyles) {
			cur = sendAnimStyles[a.settingsSendAnimIdx]
		}
		ui.Text(c, T(cur.Desc)).FontSize(11.5).LineHeight(1.5).TextColor(p.muted).FillWidth()
	})
}

// settingsOutputAnimPicker lets the user choose how streamed reply text
// enters: the moving blur frontier, the original word fade, or no animation.
func (a *App) settingsOutputAnimPicker(c *ui.Context, p palette) {
	labels := make([]string, len(outputAnimStyles))
	for i, st := range outputAnimStyles {
		labels[i] = T(st.Name)
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, T("输出动画")).FontSize(13.5).FontWeight(500).TextColor(p.text)
			ui.Text(c, T("回复输出时文字出现的动画方式，可保留经典淡入或关闭动画")).FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
		})
		if i18n.English() {
			track := ui.Row(c).Key("output-anim-seg").FillWidth().Wrap().AlignItems(ui.Center).Gap(4).
				Padding(4).Radius(10).Background(p.surface)
			if !p.paper {
				track.Border(1, p.border)
			} else {
				handOutline(track, p, 10, 0x5EAF, handLineSoft)
			}
			track.Children(func() {
				for i, label := range labels {
					idx := i
					active := a.settingsOutputAnimIdx == i
					opt := ui.Row(c).Key(fmt.Sprintf("output-anim-opt-%d", i)).Height(28).
						Padding(0, 12).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					opt.OnClick(func() {
						a.settingsOutputAnimIdx = idx
						id := outputAnimStyles[idx].ID
						a.svc.PatchSettings(func(st *model.Settings) { st.OutputAnim = id })
						a.redraw()
					})
					if active {
						opt.Background(p.bg).Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.12))
					} else if opt.Hovered() {
						opt.Background(p.surfaceHov)
					}
					opt.Children(func() {
						ui.Text(c, label).FontSize(12.5).FontWeight(500).
							TextColor(pick(active, p.text, p.muted))
					})
				}
			})
		} else {
			handSegmented(c, p, &a.settingsOutputAnimIdx, "output-anim", labels, func() {
				idx := a.settingsOutputAnimIdx
				if idx < 0 {
					idx = 0
				}
				if idx >= len(outputAnimStyles) {
					idx = len(outputAnimStyles) - 1
				}
				id := outputAnimStyles[idx].ID
				a.svc.PatchSettings(func(st *model.Settings) { st.OutputAnim = id })
			})
		}
		cur := outputAnimStyles[outputAnimIndex(a.svc.Settings().OutputAnim)]
		ui.Text(c, T(cur.Desc)).FontSize(11.5).LineHeight(1.5).TextColor(p.muted).FillWidth()
	})
}

func (a *App) settingsStepper(c *ui.Context, p palette, key string, value, minV, maxV int, onChange func(int)) {
	ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
		a.stepButton(c, p, key+"-dec", "−", value > minV, func() {
			if value > minV {
				onChange(value - 1)
			}
		})
		ui.Box(c).Width(36).Height(30).Center().Children(func() {
			ui.Text(c, strconvItoa(value)).FontSize(13).FontWeight(560).TextColor(p.text)
		})
		a.stepButton(c, p, key+"-inc", "+", value < maxV, func() {
			if value < maxV {
				onChange(value + 1)
			}
		})
	})
}

func (a *App) stepButton(c *ui.Context, p palette, key, label string, enabled bool, onClick func()) {
	btn := ui.Box(c).Key(key).Size(30, 30).Center().Radius(8).
		Cursor(ui.CursorPointer).Label(label)
	if p.paper {
		handOutline(btn, p, 8, handSeed("step:"+key), handLineNormal)
	} else {
		btn.Border(1, p.border)
	}
	if enabled {
		btn.OnClick(onClick)
	}
	bgT := p.bg
	if btn.Hovered() && enabled {
		bgT = p.surfaceHov
	}
	bg := btn.AnimateColor("step-bg", bgT, motionHover)
	btn.Background(bg)
	btn.Children(func() {
		fg := p.text
		if !enabled {
			fg = p.faint
		}
		ui.Text(c, label).FontSize(15).TextColor(fg)
	})
}

func (a *App) settingsVoice(c *ui.Context, p palette, s model.Settings) {
	a.settingsItem(c, p, T("朗读音色"), func() {
		ui.Row(c).AlignItems(ui.Start).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, T("朗读音色")).FontSize(13.5).FontWeight(500).TextColor(p.text)
				ui.Text(c, T("选择消息下方朗读按钮使用的 DeepSeek 服务端语音风格")).
					FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
			})
			a.voicePicker(c, p)
		})
	})
	a.settingsItem(c, p, T("朗读倍速"), func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, T("朗读倍速")).FontSize(13.5).FontWeight(500).TextColor(p.text)
				ui.Text(c, T("朗读时保持音调不变的播放速度")).FontSize(11.5).TextColor(p.muted)
			})
			handSegmented(c, p, &a.settingsSpeedIdx, "speed", []string{"0.75x", "1x", "1.25x", "1.5x", "2x"}, func() {
				v := speedPresets[a.settingsSpeedIdx]
				a.setReadSpeed(v)
				a.svc.PatchSettings(func(st *model.Settings) { st.ReadSpeed = v })
			})
		})
	})
	_ = s
}

func (a *App) settingsAccount(c *ui.Context, p palette, snap service.Snapshot) {
	user := snap.User
	name := strings.TrimSpace(user.Name)
	if name == "" {
		name = T("DeepSeek 账号")
	}
	statusLabel, statusDot := statusInfo(snap)
	ui.Column(c).Gap(12).Padding(0, 2).Children(func() {
		// Account identity card: avatar, name, id, connection state.
		a.settingsItem(c, p, T("账号与登录"), func() {
			card := ui.Column(c).FillWidth().Radius(14).Gap(10)
			if !a.settingsSearching() {
				card.Background(p.bg).Padding(14, 16)
				if p.paper {
					handOutline(card, p, 14, 0xACC1, handLineNormal)
				} else {
					card.Border(1, p.border)
				}
			}
			card.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
					avatar := ui.Box(c).Size(44, 44).Radius(22).Clip().
						Background(p.surfaceHov).Center()
					avatar.Children(func() {
						if src := a.avatarSource(user.AvatarURL); src != nil {
							ui.Image(c, src).Size(44, 44).Fit(ui.Cover)
						} else {
							appIcon(c, iconUser, 20, p.muted)
						}
					})
					ui.Column(c).Grow(1).Gap(3).Clip().Children(func() {
						ui.Text(c, name).FontSize(15).FontWeight(600).TextColor(p.text).MaxLines(1)
						ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
							ui.Box(c).Size(6, 6).Radius(3).Background(statusDot(p))
							ui.Text(c, statusLabel).FontSize(11.5).TextColor(p.muted).MaxLines(1)
						})
					})
				})
				if p.paper {
					handRule(c, p, 0xACC2)
				} else {
					ui.Box(c).Height(1).FillWidth().Background(p.hairline)
				}
				idText := strings.TrimSpace(user.ID)
				if idText == "" {
					idText = T("登录后显示")
				}
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, T("账号 ID")).FontSize(12).TextColor(p.muted).Width(64)
					ui.Text(c, idText).FontSize(12.5).FontWeight(500).TextColor(p.text).
						Selectable().Grow(1)
					if strings.TrimSpace(user.ID) != "" {
						iconButton(c, p, iconCopy, 26, T("复制账号 ID"), func() {
							c.WriteClipboard(user.ID)
							a.showToast(T("账号 ID 已复制"))
						})
					}
				})
			})
		})

		a.settingsItem(c, p, T("登录设备管理"), func() {
			box := ui.Column(c).FillWidth().Radius(14)
			if !a.settingsSearching() {
				box.Background(p.bg)
				if p.paper {
					handOutline(box, p, 14, 0xACC4, handLineNormal)
				} else {
					box.Border(1, p.border)
				}
			}
			box.Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).
					Padding(a.settingsRowPadding(11, 16), a.settingsRowPadding(16, 0)).Children(func() {
					ui.Text(c, T("登录设备管理")).FontSize(13.5).FontWeight(500).TextColor(p.text).Grow(1)
					dataPillButton(c, p, "account-act:devices", T("管理"), nil, false, func() {
						a.openLoginDevices()
					})
				})
			})
		})

		a.settingsItem(c, p, T("用量与额度"), func() {
			a.renderUsageLedger(c, p)
		})

		a.settingsItem(c, p, T("退出登录"), func() {
			label := T("退出登录并清除本地缓存")
			if a.confirmLogout {
				label = T("再次点击确认退出登录并清除缓存")
			}
			btn := ui.Row(c).Height(36).FillWidth().Radius(10).Center().
				Cursor(ui.CursorPointer).Label(label)
			if p.paper {
				handOutline(btn, p, 10, 0xACC3, handLineNormal)
			} else {
				btn.Border(1, p.border)
			}
			btn.OnClick(func() {
				if a.confirmLogout {
					a.confirmLogout = false
					a.settingsOpen = false
					a.logoutAndClear()
				} else {
					a.confirmLogout = true
				}
			})
			hovered := btn.Hovered()
			bg := btn.AnimateColor("logout-bg", pick(hovered, p.surfaceHov, p.bg), motionHover)
			fg := btn.AnimateColor("logout-fg", p.danger, motionHover)
			btn.Background(bg)
			btn.Children(func() {
				ui.Text(c, label).FontSize(13).FontWeight(540).TextColor(fg)
			})
		})
		if !a.settingsSearching() {
			ui.Text(c, "DeepMac "+Version+T(" · 登录凭证保存在系统 WebKit 会话中；Keychain 默认不创建任何项，本地缓存只含会话标题、消息与设置。")).
				FontSize(11).LineHeight(1.6).TextColor(p.faint)
		}
	})
}

// settingsData groups every local-data control in one place: the official
// privacy/share/export options, the daily usage ledger and cache summary.
func (a *App) settingsData(c *ui.Context, p palette, snap service.Snapshot) {
	ui.Column(c).Gap(12).Children(func() {
		if !a.settingsSearching() {
			ui.Text(c, T("隐私与分享")).FontSize(12).FontWeight(620).LetterSpacing(0.3).TextColor(p.faint).Padding(0, 2)
		}
		group := ui.Column(c).FillWidth().Radius(14)
		if !a.settingsSearching() {
			group.Background(p.surface)
			if p.paper {
				group.Background(p.bg)
				handOutline(group, p, 14, 0xDA7A, handLineNormal)
			} else {
				group.Border(1, p.border)
			}
		}
		group.Children(func() {
			// 1) 数据用于优化体验：真实读取/更新账号设置，等待时显示呼吸点。
			a.settingsItem(c, p, T("数据用于优化体验"), func() {
				pad := float32(13)
				if a.settingsSearching() {
					pad = 0
				}
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Padding(pad, 16).Children(func() {
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Text(c, T("数据用于优化体验")).FontSize(13.5).FontWeight(500).TextColor(p.text)
						ui.Text(c, T("允许我们将你的对话内容用于优化 DeepSeek 的使用体验。我们保障你的数据隐私安全。")).
							FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
					})
					switch {
					case a.dataOptLoading || a.dataOptBusy:
						settingsBusyDots(c, p)
					case a.dataOptErr && !a.dataOptLoaded:
						dataPillButton(c, p, "data-opt-retry", T("重试"), nil, false, func() { a.loadDataOptimization() })
					default:
						toggleSwitch(c, p, "toggle:data-opt", a.dataOptValue, false, func() {
							a.toggleDataOptimization(!a.dataOptValue)
						})
					}
				})
			})
			a.settingsDivider(c, p)
			// 2) 我共享的链接
			a.settingsItem(c, p, T("我共享的链接"), func() {
				a.dataActionRow(c, p, T("我共享的链接"), T("查看并管理你通过账号分享的公开链接。"), T("管理"), func() {
					a.openSharedLinks()
				})
			})
			a.settingsDivider(c, p)
			// 3) 导出所有历史对话
			a.settingsItem(c, p, T("导出所有历史对话"), func() { a.exportHistoryRow(c, p) })
		})

		if !a.settingsSearching() {
			ui.Text(c, T("本地数据")).FontSize(12).FontWeight(620).LetterSpacing(0.3).TextColor(p.faint).Padding(0, 2)
		}
		cachedSessions := len(snap.Sessions)
		if cachedSessions > 0 {
			cachedSessions-- // the draft row is not a cached conversation
		}
		a.settingsItem(c, p, T("本地缓存"), func() {
			box := ui.Column(c).FillWidth().Radius(14).Gap(8)
			if !a.settingsSearching() {
				box.Background(p.surface).Padding(13, 16)
				if p.paper {
					handOutline(box, p, 14, 0xDA7B, handLineNormal)
				} else {
					box.Border(1, p.border)
				}
			}
			box.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					appIcon(c, iconUsage, 14, p.accent)
					ui.Text(c, T("本地缓存")).FontSize(12.5).FontWeight(620).TextColor(p.text).Grow(1)
					ui.Text(c, T("仅存本机")).FontSize(10).TextColor(p.faint)
				})
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					a.cacheStat(c, p, strconvItoa(cachedSessions), T("对话数"))
					a.cacheStat(c, p, strconvItoa(len(snap.Messages)), T("消息"))
					a.cacheStat(c, p, T("已同步"), T("设置"))
				})
			})
		})
		if !a.settingsSearching() {
			ui.Text(c, T("生成速度、Token 用量与用时在本机保留 15 天，到期后自动清除；重启应用仍可查看未过期数据。")).
				FontSize(11).LineHeight(1.5).TextColor(p.faint)
		}
	})
}

func (a *App) settingsRowPadding(normal, search float32) float32 {
	if a.settingsSearching() {
		return search
	}
	return normal
}

// dataActionRow renders a titled row with a capsule action button inside a
// grouped settings card.
func (a *App) dataActionRow(c *ui.Context, p palette, title, desc, action string, onClick func()) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).
		Padding(a.settingsRowPadding(13, 0), 16).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(13.5).FontWeight(500).TextColor(p.text)
			ui.Text(c, desc).FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
		})
		dataPillButton(c, p, "data-act:"+action, action, nil, false, onClick)
	})
}

func dataPillButton(c *ui.Context, p palette, key, label string, icon *iconDef, disabled bool, onClick func()) ui.Element {
	btn := ui.Row(c).Key(key).Height(30).Padding(0, 13).Radius(15).
		AlignItems(ui.Center).Gap(5).Label(label)
	if p.paper {
		handOutline(btn, p, 15, handSeed("pill:"+key), handLineNormal)
	} else {
		btn.Border(1, p.borderStrong)
	}
	if disabled {
		btn.Disabled(true)
	} else {
		btn.Cursor(ui.CursorPointer).OnClick(onClick)
	}
	hovered := !disabled && btn.Hovered()
	fgTarget := p.muted
	if hovered {
		fgTarget = p.text
	}
	if disabled {
		fgTarget = p.faint
	}
	fg := btn.AnimateColor("data-act-fg", fgTarget, motionHover)
	bg := btn.AnimateColor("data-act-bg", pick(hovered, p.surfaceHov, ui.Transparent), motionHover)
	btn.Background(bg)
	btn.Children(func() {
		if icon != nil {
			appIcon(c, icon, 12.5, fg)
		}
		ui.Text(c, label).FontSize(12.5).FontWeight(560).TextColor(fg)
	})
	return btn
}

func settingsBusyDots(c *ui.Context, p palette) {
	ui.Row(c).Width(36).Height(22).Center().Gap(3).Children(func() {
		for i := 0; i < 3; i++ {
			breathingDot(c, p, 4, 4, time.Duration(i)*140*time.Millisecond, p.faint)
		}
	})
}

// exportHistoryRow renders 导出所有历史对话 with the server's export state:
// EMPTY → 导出, PENDING → 导出中…, FINISHED → 下载 (plus inline 重新导出).
func (a *App) exportHistoryRow(c *ui.Context, p palette) {
	info := a.exportInfo
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).
		Padding(a.settingsRowPadding(13, 0), 16).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, T("导出所有历史对话")).FontSize(13.5).FontWeight(500).TextColor(p.text)
			switch {
			case info.Status == "FINISHED":
				ui.Text(c, T("历史对话于 ")+formatExportTime(info.ExportAt)+T(" 导出，将于 ")+
					formatExportTime(info.ExpireAt)+T(" 过期。")).
					FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					link := ui.Text(c, T("重新导出")).FontSize(11.5).TextColor(p.accent).
						Cursor(ui.CursorPointer).Label(T("重新导出")).OnClick(func() { a.requestExport() })
					_ = link
					ui.Text(c, T(" 将更新下载链接。")).FontSize(11.5).TextColor(p.muted)
				})
			default:
				ui.Text(c, T("导出内容中将包含你的账号信息和所有历史对话。导出可能需要一段时间，下载链接的有效期为 7 天。")).
					FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
			}
		})
		switch {
		case a.exportLoading || a.exportBusy:
			settingsBusyDots(c, p)
		case a.exportErr && !a.exportLoaded:
			dataPillButton(c, p, "export-retry", T("重试"), nil, false, func() { a.loadExportStatus(false) })
		case info.Status == "FINISHED":
			dataPillButton(c, p, "export-download", T("下载"), iconArrowDown, false, func() {
				a.downloadExport(info.DownloadURL, info.LegacyURL)
			})
		case info.Status == "PENDING":
			dataPillButton(c, p, "export-pending", T("导出中…"), nil, true, nil)
		default:
			dataPillButton(c, p, "export-start", T("导出"), nil, false, func() { a.requestExport() })
		}
	})
}

func formatExportTime(ms int64) string {
	if ms <= 0 {
		return "—"
	}
	return time.UnixMilli(ms).Format("2006-01-02 15:04")
}

// enterDataTab kicks off the live loads when the Data section is shown.
func (a *App) enterDataTab() {
	a.dataNeedInit = false
	if !a.dataOptLoaded && !a.dataOptLoading && !a.dataOptBusy {
		a.loadDataOptimization()
	}
	// Revisiting the tab revalidates quietly: when the export state is
	// already on screen, showing the loading state again would make the
	// panel blink and appear to load twice.
	a.loadExportStatus(a.exportLoaded)
}

// bootDataTab starts the Data tab's server loads once the window exists. Dev
// previews open Settings before Start, so openSettings defers the loads here.
func (a *App) bootDataTab() {
	if !a.dataNeedInit || !a.settingsOpen || a.settingsTab != "data" {
		a.dataNeedInit = false
		return
	}
	win := a.win
	if win == nil || win.IsDestroyed() {
		return
	}
	a.dataNeedInit = false
	go func() {
		time.Sleep(20 * time.Millisecond)
		if win.IsDestroyed() {
			return
		}
		win.Update(func() { a.enterDataTab() })
	}()
}

// loadDataOptimization reads 数据用于优化体验 from the server.
func (a *App) loadDataOptimization() {
	if a.dataOptLoading || a.dataOptBusy {
		return
	}
	a.dataOptLoading = true
	a.dataOptErr = false
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		v, err := a.svc.DataPrivacy(ctx)
		win := a.win
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() {
			a.dataOptLoading = false
			if err != nil {
				a.dataOptErr = true
				a.redraw()
				return
			}
			a.dataOptLoaded = true
			a.dataOptErr = false
			a.dataOptValue = v
			if a.svc.Settings().DisableDataOptimization != !v {
				a.svc.PatchSettings(func(st *model.Settings) { st.DisableDataOptimization = !v })
			}
			a.redraw()
		})
	}()
}

// toggleDataOptimization persists the switch to the server (POST
// /api/v0/users/update_settings) and only flips the UI on success, matching
// the official settings page.
func (a *App) toggleDataOptimization(next bool) {
	if a.dataOptBusy || a.dataOptLoading {
		return
	}
	a.dataOptBusy = true
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		err := a.svc.SetDataPrivacy(ctx, next)
		win := a.win
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() {
			a.dataOptBusy = false
			if err != nil {
				a.showToast(T("操作失败，请稍后重试"))
				a.redraw()
				return
			}
			a.dataOptLoaded = true
			a.dataOptErr = false
			a.dataOptValue = next
			a.svc.PatchSettings(func(st *model.Settings) { st.DisableDataOptimization = !next })
			a.redraw()
		})
	}()
}

// loadExportStatus reads /api/v0/download_export_history. A PENDING export is
// polled every 5 seconds while the Data section is open.
func (a *App) loadExportStatus(silent bool) {
	a.exportGen++
	gen := a.exportGen
	if !silent {
		a.exportLoading = true
		a.exportErr = false
		a.redraw()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		info, err := a.svc.HistoryExportStatus(ctx)
		win := a.win
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() {
			if a.exportGen != gen {
				return
			}
			a.exportLoading = false
			if err != nil {
				if !a.exportLoaded {
					a.exportErr = true
					a.redraw()
				}
				return
			}
			changed := !a.exportLoaded || a.exportErr || a.exportInfo != info
			a.exportErr = false
			a.exportLoaded = true
			a.exportInfo = info
			if info.Status == "PENDING" {
				a.scheduleExportPoll()
			}
			if changed || !silent {
				a.redraw()
			}
		})
	}()
}

func (a *App) scheduleExportPoll() {
	if a.exportPoll {
		return
	}
	a.exportPoll = true
	time.AfterFunc(5*time.Second, func() {
		win := a.win
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() {
			a.exportPoll = false
			if a.settingsOpen && a.settingsTab == "data" && a.exportInfo.Status == "PENDING" {
				a.loadExportStatus(true)
			}
		})
	})
}

// requestExport calls /api/v0/export_all. code 1 is the server's rate limit.
func (a *App) requestExport() {
	if a.exportBusy {
		return
	}
	a.exportBusy = true
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		code, err := a.svc.RequestHistoryExport(ctx)
		win := a.win
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() {
			a.exportBusy = false
			switch {
			case err != nil:
				a.showToast(T("导出失败，请稍候重试。"))
			case code == 1:
				a.showToast(T("导出过于频繁，请稍后重试。"))
			case code != 0:
				a.showToast(T("导出失败，请稍候重试。"))
			default:
				a.exportInfo = transport.ExportInfo{Status: "PENDING"}
				a.exportLoaded = true
				a.exportErr = false
				a.scheduleExportPoll()
			}
			// Revalidate like the web client's mutate() after the request.
			a.loadExportStatus(true)
			a.redraw()
		})
	}()
}

// downloadExport opens the prepared export links, matching the web client:
// the full export first and the legacy archive a second later.
func (a *App) downloadExport(url, legacy string) {
	if strings.TrimSpace(url) == "" {
		a.showToast(T("导出失败，请稍候重试。"))
		return
	}
	a.svcs.OpenURL(url)
	if strings.TrimSpace(legacy) != "" && legacy != url {
		win := a.win
		time.AfterFunc(time.Second, func() {
			if win == nil || win.IsDestroyed() {
				return
			}
			win.Update(func() { a.svcs.OpenURL(legacy) })
		})
	}
}

const shareBaseURL = "https://chat.deepseek.com/share/"

// openSharedLinks opens the full-panel manager and fetches ALL pages of the
// account's shared links from /api/v0/share/list.
func (a *App) openSharedLinks() {
	if a.devicesOpen {
		a.closeLoginDevices()
	}
	a.sharesOpen = true
	a.shareListScroll = ui.ScrollState{}
	a.shareConfirm = ""
	a.shareDeleting = ""
	a.redraw()
	a.fetchSharedLinks()
}

func (a *App) closeSharedLinks() {
	a.sharesOpen = false
	a.shareConfirm = ""
	a.sharesSeq++
	a.sharesLoading = false
	a.redraw()
}

func (a *App) fetchSharedLinks() {
	if a.sharesLoading {
		a.sharesSeq++
	}
	a.sharesSeq++
	gen := a.sharesSeq
	a.sharesLoading = true
	a.sharesLoaded = false
	a.sharesErr = false
	a.shares = nil
	a.redraw()
	go func() {
		const pageSize = 20
		var before float64
		seen := map[string]bool{}
		pages := 0
		first := true
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			items, err := a.svc.SharedLinks(ctx, pageSize, before)
			cancel()
			win := a.win
			if win == nil || win.IsDestroyed() {
				return
			}
			if err != nil {
				win.Update(func() {
					if a.sharesSeq != gen {
						return
					}
					a.sharesLoading = false
					if first {
						a.sharesErr = true
					} else {
						a.sharesLoaded = true
					}
					a.redraw()
				})
				return
			}
			var batch []transport.ShareLinkItem
			lastCreated := before
			for _, it := range items {
				if it.CreatedAt > 0 {
					lastCreated = it.CreatedAt
				}
				if seen[it.ShareID] {
					continue
				}
				seen[it.ShareID] = true
				batch = append(batch, it)
			}
			more := len(items) >= pageSize && len(batch) > 0 && lastCreated > 0 && lastCreated != before && pages < 100
			win.Update(func() {
				if a.sharesSeq != gen {
					return
				}
				a.shares = append(a.shares, batch...)
				if !more {
					a.sharesLoading = false
					a.sharesLoaded = true
				}
				a.redraw()
			})
			if !more {
				return
			}
			before = lastCreated
			pages++
			first = false
		}
	}()
}

func (a *App) deleteSharedLink(id string) {
	if id == "" || a.shareDeleting != "" {
		return
	}
	a.shareConfirm = ""
	a.shareDeleting = id
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		code, err := a.svc.DeleteSharedLink(ctx, id)
		win := a.win
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() {
			a.shareDeleting = ""
			// 0 OK, 1 not found (already gone), 2 multiple deleted — all mean
			// the link no longer exists on the server.
			if err != nil || (code != 0 && code != 1 && code != 2) {
				a.showToast(T("删除失败，请重试"))
				a.redraw()
				return
			}
			out := a.shares[:0]
			for _, it := range a.shares {
				if it.ShareID != id {
					out = append(out, it)
				}
			}
			a.shares = out
			if a.store != nil {
				_ = a.store.DeleteSharedLink(id)
			}
			a.showToast(T("删除成功"))
		})
	}()
}

// sharedLinksPage renders "我共享的链接" as a full-panel page: clicking 管理
// turns the whole settings dialog into the manager, with a back button.
func (a *App) sharedLinksPage(c *ui.Context, p palette) {
	page := ui.Column(c).Key("shares-page").Absolute().Left(0).Top(0).Right(0).Bottom(0).Clip()
	target := float32(0)
	anim := motionModalOut
	if a.sharesOpen {
		target = 1
		anim = motionModalIn
	}
	t := page.AnimateTo("shares-open", target, anim)
	page.IgnoreInput(!a.sharesOpen || t < 0.5)
	if t <= 0.002 {
		return
	}
	page.Background(p.surface).Opacity(t).Translate((1-t)*18, 0)
	page.OnClick(func() {})
	page.Children(func() {
		ui.Row(c).FillWidth().Padding(14, 16, 12, 16).AlignItems(ui.Center).Gap(10).Children(func() {
			back := ui.Box(c).Key("shares-back").Size(28, 28).Radius(8).Center().Cursor(ui.CursorPointer).
				Label(T("返回数据管理")).OnClick(func() { a.closeSharedLinks() })
			back.Children(func() {
				appIcon(c, iconChevron, 15, p.muted).Rotate(180)
			})
			ui.Text(c, T("我共享的链接")).FontSize(15).FontWeight(640).TextColor(p.text).Grow(1)
			if len(a.shares) > 0 {
				ui.Text(c, strconvItoa(len(a.shares))).FontSize(11.5).TextColor(p.faint)
			}
			iconButton(c, p, iconX, 28, T("关闭设置"), func() {
				a.closeSharedLinks()
				a.closeSettings()
			})
		})
		ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		switch {
		case a.sharesErr && len(a.shares) == 0:
			ui.Column(c).Grow(1).Center().Gap(10).Children(func() {
				appIcon(c, iconAlert, 26, p.faint)
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, T("加载失败，你可以")).FontSize(12.5).TextColor(p.muted)
					ui.Text(c, T("重试加载")).FontSize(12.5).TextColor(p.accent).Cursor(ui.CursorPointer).
						Label(T("重试加载")).OnClick(func() { a.fetchSharedLinks() })
				})
			})
		case a.sharesLoading && len(a.shares) == 0:
			ui.Column(c).Grow(1).Center().Children(func() {
				settingsBusyDots(c, p)
			})
		case a.sharesLoaded && len(a.shares) == 0:
			ui.Column(c).Grow(1).Center().Gap(10).Children(func() {
				appIcon(c, iconShare, 26, p.faint)
				ui.Text(c, T("暂无共享的链接")).FontSize(13).TextColor(p.muted)
			})
		default:
			ui.Scroll(c).Key("shares-scroll").FillWidth().Grow(1).TrackScroll(&a.shareListScroll).Children(func() {
				ui.Column(c).FillWidth().Padding(8, 16, 16, 16).Gap(2).Children(func() {
					for _, item := range a.shares {
						a.sharedLinkRow(c, p, item)
					}
					if a.sharesLoading {
						ui.Row(c).Height(40).FillWidth().Center().Children(func() { settingsBusyDots(c, p) })
					}
				})
			})
		}
	})
}

func (a *App) sharedLinkRow(c *ui.Context, p palette, item transport.ShareLinkItem) {
	link := shareBaseURL + item.ShareID
	row := ui.Row(c).Key("share:"+item.ShareID).FillWidth().Height(58).AlignItems(ui.Center).
		Gap(10).Padding(0, 10).Radius(10)
	bg := row.AnimateColor("share-bg", pick(row.Hovered(), p.hoverRow, ui.Transparent), motionHover)
	row.Background(bg)
	deleting := a.shareDeleting == item.ShareID
	row.Children(func() {
		appIcon(c, iconShare, 16, p.muted)
		title := strings.TrimSpace(item.Hint)
		if title == "" {
			title = T("共享的对话")
		}
		col := ui.Column(c).Grow(1).Gap(3).Clip().Cursor(ui.CursorPointer).
			Label(T("打开分享链接：") + title).OnClick(func() { a.svcs.OpenURL(link) })
		col.Children(func() {
			tc := p.text
			if col.Hovered() {
				tc = p.accent
			}
			ui.Text(c, title).FontSize(13).FontWeight(540).TextColor(tc).MaxLines(1)
			when := T("共享于 ") + time.Unix(int64(item.CreatedAt), 0).Format(T("2006年01月02日"))
			ui.Text(c, when).FontSize(11).TextColor(p.faint)
		})
		if deleting {
			settingsBusyDots(c, p)
		} else {
			iconButton(c, p, iconCopy, 26, T("复制链接"), func() {
				c.WriteClipboard(link)
				a.showToast(T("分享链接已复制"))
			})
			iconButton(c, p, iconTrash, 26, T("删除"), func() {
				a.shareConfirm = item.ShareID
				a.redraw()
			})
		}
	})
}

// shareDeleteConfirmOverlay is the confirmation dialog for revoking a share.
func (a *App) shareDeleteConfirmOverlay(c *ui.Context, p palette) {
	if a.shareConfirm == "" {
		return
	}
	layer := ui.Box(c).Key("share-delete-layer").Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Modal().Center().Material(glass.Blur{Radius: 26}).
		Background(ui.RGBA(0, 0, 0, p.scrimA)).
		OnClick(func() {
			a.shareConfirm = ""
			a.redraw()
		})
	layer.Children(func() {
		card := ui.Column(c).Width(380).MaxWidthPercent(90).
			Background(p.surface).Radius(18).
			Padding(20, 20, 16, 20).Gap(12).
			Shadow(0, 24, 64, 0, shadowColor(p, 0.45))
		if p.paper {
			handOutline(card, p, 18, 0x5DC1, handLineStrong)
		} else {
			card.Border(1, p.borderStrong)
		}
		card.OnClick(func() {})
		card.Children(func() {
			ui.Text(c, T("确认删除吗？")).FontSize(16).FontWeight(640).TextColor(p.text)
			ui.Text(c, T("删除链接后，任何人无法通过该链接访问你分享的对话。")).
				FontSize(12.5).LineHeight(1.6).TextColor(p.muted)
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Spacer(c)
				pillGhostButton(c, p, T("取消"), func() {
					a.shareConfirm = ""
					a.redraw()
				})
				id := a.shareConfirm
				btn := ui.Row(c).Height(32).Padding(0, 15).Radius(16).Center().
					Cursor(ui.CursorPointer).Label(T("删除")).OnClick(func() { a.deleteSharedLink(id) })
				bg := btn.AnimateColor("share-del-confirm", p.danger, motionHover)
				btn.Background(bg)
				btn.Children(func() {
					ui.Text(c, T("删除")).FontSize(12.5).FontWeight(600).TextColor(ui.Hex("#ffffff"))
				})
			})
		})
	})
}

// cacheStat renders one compact local-cache metric in the data panel.
func (a *App) cacheStat(c *ui.Context, p palette, value, label string) {
	stat := ui.Column(c).Grow(1).Basis(0).Gap(2).Padding(8, 10).Radius(9).
		Background(p.surfaceHov)
	if p.paper {
		handOutline(stat, p, 9, handSeed("cache:"+label), handLineSoft)
	}
	stat.Children(func() {
		ui.Text(c, value).FontSize(14).FontWeight(640).TextColor(p.text).MaxLines(1)
		ui.Text(c, label).FontSize(10).TextColor(p.faint)
	})
}

func strconvItoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b [12]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func (a *App) toggleRow(c *ui.Context, p palette, title, desc string, value bool, onChange func(bool)) {
	a.settingsItem(c, p, title, func() {
		hl := a.settingsHighlight != "" && a.settingsHighlight == title
		row := ui.Row(c).AlignItems(ui.Center).Gap(12).Padding(0, 2)
		if hl {
			row.Padding(8, 10, 8, 10).Radius(11).Background(p.accent.Alpha(0.09))
			if p.paper {
				handOutline(row, p, 11, 0x70A1, handLineAccent)
			} else {
				row.Border(1, p.accent.Alpha(0.18))
			}
		}
		row.Children(func() {
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, title).FontSize(13.5).FontWeight(500).TextColor(p.text)
				ui.Text(c, desc).FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
			})
			toggleSwitch(c, p, "toggle:"+title, value, false, func() { onChange(!value) })
		})
	})
}

func (a *App) logoutAndClear() {
	a.svc.Logout()
	a.list = ui.ListState{}
	a.listSession = "\x00"
	a.thinkOpen = map[string]bool{}
	a.mdSrcCache = map[string]mdSrcEntry{}
	a.clearAvatar()
	a.lmu.Lock()
	a.loginRequested = true
	a.loginSkipped = false
	a.bridgeSilentReauth = false
	web := a.loginWeb
	a.lmu.Unlock()
	// Send the embedded bridge page back to sign-in so the login pane starts
	// clean inside the same window.
	if web != nil {
		go func() {
			if web.Page() != nil {
				a.leaveBridgeShell(web)
				a.navigateToSignIn(web)
				a.startBridgeWatcher(web)
			}
			a.redraw()
		}()
	}
	a.svc.ReportAuth(model.AuthUnauthenticated, T("已退出登录"))
	a.redraw()
}

// voicePicker is the settings dropdown for the read-aloud voice style: a
// bordered capsule showing the current voice, expanding inline into the
// voice list with a check mark on the selected entry.
func (a *App) voicePicker(c *ui.Context, p palette) {
	ui.Column(c).AlignItems(ui.End).Gap(6).Children(func() {
		sel := a.selectedVoice()
		name := T(sel.Name)
		if name == "" {
			name = T("默认")
		}
		btn := ui.Row(c).Key("voice-btn").Height(32).Padding(0, 12).Radius(9).
			Gap(7).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).Label(T("朗读音色：") + name)
		btn.OnClick(func() {
			a.voiceMenuOpen = !a.voiceMenuOpen
			if a.voiceMenuOpen {
				a.voiceMenuKey = "voice"
				a.loadVoices()
			}
			a.redraw()
		})
		hovered, pressed := btn.Hovered(), btn.Pressed()
		bgT := p.bg
		if hovered || a.voiceMenuOpen {
			bgT = p.surfaceHov
		}
		bg := btn.AnimateColor("voice-bg", bgT, motionHover)
		sc := btn.AnimateTo("voice-press", pressScale(pressed), motionPress)
		btn.Background(bg).Scale(sc, sc)
		if p.paper {
			style := handLineNormal
			if a.voiceMenuOpen {
				style = handLineAccent
			}
			handOutline(btn, p, 9, 0x701C, style)
		} else {
			btn.Border(1, p.border)
		}
		btn.Children(func() {
			ui.Text(c, name).FontSize(12.5).FontWeight(540).TextColor(p.text)
			chev := appIcon(c, iconChevronD, 12, p.muted)
			rotTarget := float32(0)
			if a.voiceMenuOpen {
				rotTarget = 180
			}
			rot := chev.AnimateTo("voice-rot", rotTarget, motionHover)
			chev.Rotate(rot)
		})
		if b := btn.Bounds(); b.W > 0 {
			a.voiceMenuRect = b
		}
	})
}

// voiceMenuOverlay renders the voice list as an absolute floating popover so
// opening it never pushes the speed row below it. It animates in/out and flips
// above the trigger when there is not enough space below.
func (a *App) voiceMenuOverlay(c *ui.Context, p palette) {
	if a.voiceMenuKey == "" {
		return
	}
	menu := ui.Column(c).Key("voice-menu").Width(220).
		Background(p.surface).Radius(12).
		Padding(4, 4, 4, 4).Gap(1).
		Shadow(0, 14, 36, 0, shadowColor(p, 0.4)).Clip()
	if p.paper {
		menu.Background(p.bg)
		handOutline(menu, p, 12, 0x701D, handLineStrong)
	} else {
		menu.Border(1, p.borderStrong)
	}
	target := float32(0)
	if a.voiceMenuOpen {
		target = 1
	}
	v := menu.AnimateTo("voice-menu-anim", target, motionModalIn)
	if rendererReduceMotion(c) {
		v = target
	}
	if v <= 0.002 {
		a.voiceMenuKey = ""
		return
	}
	voices := a.effectiveVoices()
	menuH := float32(16 + len(voices)*35)
	r := a.voiceMenuRect
	winW, winH := float32(1000), float32(700)
	if a.win != nil {
		if w, h := a.win.Size(); w > 0 && h > 0 {
			winW, winH = float32(w), float32(h)
		}
	}
	left := r.X + r.W - 220
	if left < 8 {
		left = 8
	}
	if left+220 > winW-8 {
		left = winW - 228
	}
	top := r.Y + r.H + 6
	if top+menuH > winH-8 && r.Y > menuH+8 {
		top = r.Y - menuH - 6
	}
	menu.Absolute().Left(left).Top(top).
		Opacity(clamp01(v)).Scale(0.96+0.04*v, 0.96+0.04*v).
		IgnoreInput(!a.voiceMenuOpen || v < 0.5)
	menu.Children(func() {
		sel := a.selectedVoice()
		for _, v := range voices {
			v := v
			active := v.ID == sel.ID
			row := ui.Row(c).Key("voice-opt:"+v.ID).Height(34).FillWidth().
				AlignItems(ui.Center).Gap(8).Padding(0, 9).Radius(8).
				Cursor(ui.CursorPointer).Label(T(v.Name)).
				OnClick(func() { a.selectVoice(v) })
			h := row.Hovered()
			bgT := ui.Transparent
			if h || active {
				bgT = p.surfaceHov
			}
			bg := row.AnimateColor("vopt-bg", bgT, motionHover)
			row.Background(bg)
			row.Children(func() {
				label := T(v.Name)
				if label == "" {
					label = v.ID
				}
				ui.Text(c, label).FontSize(12.5).FontWeight(540).TextColor(p.text).Grow(1)
				if active {
					appIcon(c, iconCheck, 13, p.accent)
				}
			})
		}
	})
}

func (a *App) settingsRendererPromptEditor(c *ui.Context, p palette) {
	box := ui.Column(c).FillWidth().Background(p.bg).Radius(12).Padding(12, 14).Gap(8)
	if p.paper {
		handOutline(box, p, 12, 0x9E1, handLineNormal)
	} else {
		box.Border(1, p.border)
	}
	box.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, T("渲染器提示词（可编辑）")).FontSize(13).FontWeight(580).TextColor(p.text)
				ui.Text(c, a.rendererPromptFile()).FontSize(10.5).TextColor(p.faint).MaxLines(1)
			})
		})
		ta := ui.TextArea(c, &a.promptDraft).FillWidth().Height(170).FontSize(11.5).
			Background(p.codeBg).Radius(8).Padding(8, 10)
		if p.paper {
			handOutline(ta, p, 8, 0x9E2, handLineSoft)
		} else {
			ta.Border(1, p.border)
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			softButton(c, p, T("保存提示词"), true, func() {
				if err := a.saveRendererPromptDraft(a.promptDraft); err != nil {
					a.showToast(T("保存失败，请检查数据目录权限"))
				} else {
					a.showToast(T("提示词已保存，下一条消息生效"))
				}
				a.redraw()
			})
			softButton(c, p, T("恢复默认"), false, func() {
				a.promptDraft = model.DefaultRendererPrompt
				_ = a.saveRendererPromptDraft(a.promptDraft)
				a.showToast(T("已恢复默认提示词"))
				a.redraw()
			})
			ui.Spacer(c)
			ui.Text(c, T("关闭本页后保存；下一条消息生效")).FontSize(10.5).TextColor(p.faint)
		})
	})
}
