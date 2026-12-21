package main

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
)

type suggestion struct {
	Title    string
	Subtitle string
	Prompt   string
	Icon     string
}

var welcomeSuggestions = []suggestion{
	{Title: "编写代码", Subtitle: "并发安全的 LRU 缓存", Prompt: "请用 Go 实现一个并发安全的 LRU 缓存，并解释关键的设计取舍。", Icon: "chevron.left.forwardslash.chevron.right"},
	{Title: "解释概念", Subtitle: "什么是向量数据库", Prompt: "请用通俗易懂的语言解释什么是向量数据库，以及它适合哪些场景。", Icon: "lightbulb"},
	{Title: "撰写邮件", Subtitle: "告知项目延期", Prompt: "请帮我写一封向团队说明项目延期的邮件，语气诚恳、简洁，并给出后续补救计划。", Icon: "envelope"},
	{Title: "规划行程", Subtitle: "三天两晚的京都", Prompt: "请帮我规划一次三天两晚的京都旅行行程，包含交通、景点和美食建议。", Icon: "map"},
}

// view 是窗口的根视图，每一帧都会重建。
func (a *app) view(c *ui.Context) {
	dark := a.dark()
	t := themeFor(dark, a.settings.fontSize())
	c.SetTheme(t)
	p := paletteFor(dark)
	if a.mdDark != dark || a.mdFont != a.settings.fontSize() {
		a.mdDark = dark
		a.mdFont = a.settings.fontSize()
		a.md.Theme = markdownThemeFor(p, a.mdFont)
	}
	if idx := themeIndex(a.settings.Theme); idx != a.themeIdx {
		a.themeIdx = idx
	}

	a.handleShortcuts(c)

	// 复制反馈在 1.6 秒后自动复原
	if a.copiedID != "" {
		if time.Since(a.copyAt) > 1600*time.Millisecond {
			a.copiedID = ""
		} else {
			c.AnimationFrame()
		}
	}

	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	}

	root := ui.Row(c).Fill().AlignItems(ui.Stretch)
	root.Children(func() {
		a.sidebar(c, t, p)
		content := ui.Column(c).Key("content").Grow(1).MinWidth(0)
		content.Background(content.AnimateColor("bg", p.bg, motionColor))
		content.Children(func() {
			a.content(c, t, p)
		})
	})

	// 设置面板（始终构建外层容器，以便进出场过渡）
	a.settingsLayer(c, t, p)

	// 命令面板
	items := a.commandItems()
	if !c.FocusTakesText() && !a.showSettings && c.Shortcut(ui.Cmd, ui.KeyK) {
		a.palette.Open = true
	}
	if id, chosen := command.Palette(c, &a.palette, items); chosen {
		a.runCommand(c, id)
	}

	// 待显示的轻提示
	if a.toastMsg != "" {
		c.Toast(a.toastMsg)
		a.toastMsg = ""
	}
	if pt := a.toastAction; pt != nil {
		a.toastAction = nil
		c.ToastAction(pt.msg, pt.action, pt.fn)
	}
}

func (a *app) handleShortcuts(c *ui.Context) {
	if a.showSettings {
		if c.Shortcut(0, ui.KeyEscape) {
			a.showSettings = false
		}
		return
	}
	if !c.FocusTakesText() {
		if c.Shortcut(ui.Cmd, ui.KeyN) {
			a.newConversation()
		}
		if c.Shortcut(ui.Cmd, ui.KeyComma) {
			a.openSettings(0)
		}
		if c.Shortcut(ui.Cmd, ui.KeyBackslash) {
			a.toggleSidebar()
		}
		if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyS) {
			a.exportMarkdown()
		}
	}
	if c.Shortcut(0, ui.KeyEscape) && a.activeRun() != nil {
		a.stop()
	}
}

func (a *app) openSettings(tab int) {
	a.settingsTab = tab
	a.showSettings = true
	a.keyInput = a.apiKey
	a.keyStatus = ""
	a.keyOK = false
	a.showKey = false
	a.clearArmed = false
	if a.apiKey != "" {
		a.loadModels()
		if a.balance == nil {
			a.refreshBalance()
		}
	}
}

func (a *app) toggleSidebar() {
	a.settings.SidebarOpen = !a.settings.SidebarOpen
	a.saveSettings()
}

// content 是右侧主区域：顶栏 + 主体 + 输入框。
func (a *app) content(c *ui.Context, t *ui.Theme, p palette) {
	conv := a.activeConv()
	ui.Column(c).Fill().Children(func() {
		a.topBar(c, t, p, conv)
		ui.Box(c).Grow(1).MinHeight(0).Children(func() {
			if conv == nil || len(conv.Messages) == 0 {
				ui.Column(c).Key("page:welcome").Absolute().Fill().Transition(pageTransition).Children(func() {
					a.welcome(c, t, p)
				})
			} else {
				ui.Column(c).Key("page:" + conv.ID).Absolute().Fill().Transition(pageTransition).Children(func() {
					a.conversation(c, t, p, conv)
				})
			}
		})
		a.composer(c, t, p, conv)
	})
}

func (a *app) topBar(c *ui.Context, t *ui.Theme, p palette, conv *Conversation) {
	title := "新对话"
	if conv != nil {
		title = conv.displayTitle()
	}
	// 侧栏隐藏时内容区顶到窗口左边缘，需为 macOS 红绿灯留出安全区，
	// 否则侧栏切换按钮会被红绿灯遮挡。侧栏显示时按钮在侧栏右侧，不受影响。
	leftPad := float32(10)
	if !a.settings.SidebarOpen {
		leftPad = 76
	}
	bar := ui.Row(c).Height(52).Shrink(0).AlignItems(ui.Center).Gap(8).Padding(0, 16, 0, leftPad).DragWindow()
	bar.Children(func() {
		iconButton(c, p, "sidebar.left", "显示或隐藏侧栏  ⌘\\", 15, a.toggleSidebar)
		ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(p.text).
			SingleLine().Grow(1).MinWidth(0).
			ContentTransition(ui.ContentTransition{Morph: true})
		if conv != nil && len(conv.Messages) > 0 {
			iconButton(c, p, "square.and.arrow.up", "导出为 Markdown  ⌘⇧S", 14, a.exportMarkdown)
		}
		a.modelPicker(c, t, p, conv)
	})
}

// modelPicker 是顶栏右侧的模型选择胶囊。
func (a *app) modelPicker(c *ui.Context, t *ui.Theme, p palette, conv *Conversation) {
	cur := a.currentModel()
	m := a.modelByID(cur)
	pill := ui.Row(c).Height(30).AlignItems(ui.Center).Gap(6).Padding(0, 10).Radius(999).
		Border(1, p.hairline).Background(p.card).Cursor(ui.CursorPointer).Label("选择模型")
	if pill.Hovered() {
		pill.Background(p.cardHover)
	}
	pill.Transition(ui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond})
	pill.Children(func() {
		sym(c, "sparkles", 12, p.accent, sfsymbolsSemibold)
		ui.Text(c, m.displayName()).FontSize(12.5).FontWeight(600).TextColor(p.text)
		sym(c, "chevron.down", 9, p.muted, sfsymbolsSemibold)
	})
	if pill.Clicked() {
		a.modelMenuOpen = !a.modelMenuOpen
	}
	ui.Popover(c, pill, &a.modelMenuOpen, func() {
		ui.Column(c).Width(290).Padding(6).Gap(2).Children(func() {
			ui.Text(c, "选择模型").FontSize(11).FontWeight(600).TextColor(p.muted).Padding(4, 8, 6, 8)
			for _, mi := range a.models {
				row := ui.Row(c).AlignItems(ui.Center).Gap(10).Padding(8, 10).Radius(8).Cursor(ui.CursorPointer).Label(mi.displayName())
				sel := mi.ID == cur
				if sel {
					row.Background(p.accentSoft)
				} else if row.Hovered() {
					row.Background(p.cardHover)
				}
				row.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
				row.Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, mi.displayName()).FontSize(13).FontWeight(600).TextColor(p.text)
						ui.Text(c, mi.subtitle()).FontSize(11.5).TextColor(p.muted)
					})
					if sel {
						sym(c, "checkmark", 12, p.accent, sfsymbolsBold)
					}
				})
				if row.Clicked() {
					a.setModel(mi.ID)
					a.modelMenuOpen = false
				}
			}
		})
	})
}

func (a *app) setModel(id string) {
	if conv := a.activeConv(); conv != nil {
		conv.Model = id
		a.saveConvs()
	} else {
		a.draftModel = id
		a.settings.DefaultModel = id
		a.saveSettings()
	}
	m := a.modelByID(id)
	levels := effortLevels(m)
	valid := false
	for _, l := range levels {
		if l == a.currentEffort() {
			valid = true
			break
		}
	}
	if !valid && len(levels) > 0 {
		ne := levels[len(levels)-1]
		if m.Effort != nil && m.Effort.DefaultLevel != "" {
			ne = m.Effort.DefaultLevel
		}
		if conv := a.activeConv(); conv != nil {
			conv.Effort = ne
			a.saveConvs()
		} else {
			a.draftEffort = ne
		}
	}
}

// ---------- 空状态 ----------

func (a *app) enter(c *ui.Context, i int) float32 {
	if c.Preferences().ReduceMotion {
		return 1
	}
	elapsed := c.Now().Sub(a.welcomeAt) - time.Duration(i)*55*time.Millisecond
	if elapsed <= 0 {
		c.AnimationFrame()
		return 0
	}
	const dur = 440 * time.Millisecond
	if elapsed >= dur {
		return 1
	}
	c.AnimationFrame()
	x := float64(elapsed) / float64(dur)
	return float32(1 - math.Pow(1-x, 4))
}

func (a *app) welcome(c *ui.Context, t *ui.Theme, p palette) {
	ui.Row(c).Fill().Justify(ui.Center).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Grow(1).MaxWidth(660).Justify(ui.Center).AlignItems(ui.Center).Padding(12, 28, 16, 28).Children(func() {
			e0 := a.enter(c, 0)
			mark := brandMark(c, p, 76, false)
			mark.Opacity(e0).Translate(0, (1-e0)*14).Scale(0.86+0.14*e0, 0.86+0.14*e0)

			e1 := a.enter(c, 1)
			ui.Text(c, "你好，我是 DeepSeek").FontSize(30).FontWeight(600).TextColor(p.text).
				Opacity(e1).Translate(0, (1-e1)*14).Margin(22, 0, 0, 0)
			e2 := a.enter(c, 2)
			ui.Text(c, "有什么可以帮你的？可以问我任何问题，或从下面的示例开始。").FontSize(15).TextColor(p.muted).
				Opacity(e2).Translate(0, (1-e2)*14).Margin(8, 0, 0, 0)
			if a.apiKey == "" {
				loginCard := ui.Row(c).Height(36).AlignItems(ui.Center).Gap(8).Padding(0, 14).Radius(18).
					Background(p.accentSoft).Cursor(ui.CursorPointer).Label("登录 DeepSeek 账号")
				loginCard.Children(func() {
					sym(c, "person.crop.circle", 13, p.accent, sfsymbolsSemibold)
					ui.Text(c, "登录账号后可同步云端历史记录").FontSize(12.5).FontWeight(500).TextColor(p.accent)
				})
				if loginCard.Clicked() {
					a.openSettings(0)
				}
			}

			ui.Column(c).AlignSelf(ui.Stretch).Gap(12).Margin(28, 0, 0, 0).Children(func() {
				for row := 0; row < 2; row++ {
					ui.Row(c).Gap(12).Children(func() {
						for col := 0; col < 2; col++ {
							idx := row*2 + col
							e := a.enter(c, 3+idx)
							s := welcomeSuggestions[idx]
							a.suggestionCard(c, p, s, e)
						}
					})
				}
			})

			e7 := a.enter(c, 7)
			ui.Row(c).Gap(16).AlignItems(ui.Center).Justify(ui.Center).Margin(24, 0, 0, 0).Opacity(e7).Translate(0, (1-e7)*10).Children(func() {
				a.hintKey(c, p, "⌘K", "命令面板")
				a.hintKey(c, p, "⌘N", "新对话")
				a.hintKey(c, p, "⌘,", "设置")
			})
		})
	})
}

func (a *app) hintKey(c *ui.Context, p palette, key, label string) {
	ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
		keycap(c, p, key)
		ui.Text(c, label).FontSize(11.5).TextColor(p.muted)
	})
}

func (a *app) suggestionCard(c *ui.Context, p palette, s suggestion, e float32) {
	card := ui.Column(c).Key("sug:"+s.Title).Grow(1).Basis(0).Padding(14).Radius(16).
		Background(p.card).Border(1, p.hairline).Cursor(ui.CursorPointer).Label(s.Title + "：" + s.Subtitle)
	hovered := card.Hovered()
	if hovered {
		card.Background(p.cardHover).Border(1, p.accentLine).Shadow(0, 8, 22, 0, p.shadowSoft)
	} else {
		card.Shadow(0, 1, 2, 0, p.shadowSoft)
	}
	card.Transition(ui.ElementTransition{Colors: true, Shadows: true, Duration: 160 * time.Millisecond})
	lift := ui.Pose{}
	if hovered {
		lift = ui.Pose{Y: -3}
	}
	card.AnimatePose(lift, motionLift)
	card.Opacity(e).Translate(0, (1-e)*16)
	card.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Row(c).Size(32, 32).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Radius(9).Background(p.accentSoft).Children(func() {
				sym(c, s.Icon, 15, p.accent, sfsymbolsSemibold)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, s.Title).FontSize(13.5).FontWeight(600).TextColor(p.text).SingleLine()
				ui.Text(c, s.Subtitle).FontSize(12).TextColor(p.muted).SingleLine()
			})
		})
	})
	if card.Clicked() {
		a.send(s.Prompt)
	}
}

// ---------- 命令面板 ----------

func (a *app) commandItems() []command.Item {
	conv := a.activeConv()
	hasConv := conv != nil && len(conv.Messages) > 0
	streaming := a.activeRun() != nil
	last := lastAssistant(conv)

	thinking := a.currentThinking()
	search := a.currentWebSearch()
	thinkingTitle, thinkingDetail := "开启深度思考", "让模型先推理再回答"
	if thinking {
		thinkingTitle, thinkingDetail = "关闭深度思考", "当前会话已开启深度思考"
	}
	searchTitle, searchDetail := "开启联网搜索", "使用 DeepSeek 官方服务端搜索"
	if search {
		searchTitle, searchDetail = "关闭联网搜索", "当前会话已开启联网搜索"
	}

	items := []command.Item{
		{ID: "new", Title: "新建对话", Detail: "开始一段新的对话", Keywords: "new chat 新会话 新建", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyN}},
		{ID: "settings", Title: "打开设置", Detail: "账户、模型、外观与语音", Keywords: "settings preferences 偏好 配置", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyComma}},
		{ID: "toggle-sidebar", Title: "显示或隐藏侧栏", Keywords: "sidebar 侧边栏", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyBackslash}},
		{ID: "theme", Title: "切换外观", Detail: "跟随系统 → 浅色 → 深色", Keywords: "theme dark light 主题 深色 浅色 外观"},
		{ID: "thinking", Title: thinkingTitle, Detail: thinkingDetail, Keywords: "thinking 深度思考 推理 reasoner"},
		{ID: "search", Title: searchTitle, Detail: searchDetail, Keywords: "web search 联网 搜索 web_search"},
		{ID: "stop", Title: "停止生成", Keywords: "stop 取消 停止", Disabled: !streaming},
		{ID: "regenerate", Title: "重新生成上一条回答", Keywords: "regenerate retry 重新生成 重试", Disabled: !hasConv || streaming},
		{ID: "speak", Title: "朗读最后一条回答", Keywords: "tts speak voice 语音 朗读", Disabled: last == nil},
		{ID: "copy", Title: "复制最后一条回答", Keywords: "copy 复制", Disabled: last == nil},
		{ID: "export", Title: "导出当前对话为 Markdown", Keywords: "export markdown 导出", Disabled: !hasConv},
		{ID: "platform", Title: "打开 DeepSeek 网页版", Detail: "chat.deepseek.com", Keywords: "web 网页 登录 账号"},
	}
	return items
}

func (a *app) runCommand(c *ui.Context, id string) {
	conv := a.activeConv()
	switch id {
	case "new":
		a.newConversation()
	case "settings":
		a.openSettings(0)
	case "toggle-sidebar":
		a.toggleSidebar()
	case "theme":
		a.toggleTheme()
	case "thinking":
		a.toggleThinking()
	case "search":
		a.toggleWebSearch()
	case "stop":
		a.stop()
	case "regenerate":
		if last := lastAssistant(conv); last != nil {
			a.regenerate(last.ID)
		}
	case "speak":
		if last := lastAssistant(conv); last != nil && conv != nil {
			a.speak(conv.ID, last)
		}
	case "copy":
		if last := lastAssistant(conv); last != nil {
			a.copyText(last.Content, last.ID)
		}
	case "export":
		a.exportMarkdown()
	case "platform":
		a.openURL("https://chat.deepseek.com")
	}
}

func lastAssistant(conv *Conversation) *Message {
	if conv == nil {
		return nil
	}
	for i := len(conv.Messages) - 1; i >= 0; i-- {
		if !conv.Messages[i].isUser() {
			return conv.Messages[i]
		}
	}
	return nil
}

func (a *app) copyText(text, id string) {
	if text == "" {
		return
	}
	if a.win != nil {
		mygo.Clipboard.WriteText(text)
	}
	a.copiedID = id
	a.copyAt = time.Now()
}

func (a *app) openURL(url string) {
	if a.win != nil {
		_ = mygo.Shell.OpenExternal(url)
	}
}

// ---------- 会话级开关 ----------

func (a *app) currentThinking() bool {
	if conv := a.activeConv(); conv != nil {
		return conv.Thinking
	}
	return a.draftThinking
}

func (a *app) currentWebSearch() bool {
	if conv := a.activeConv(); conv != nil {
		return conv.WebSearch
	}
	return a.draftWebSearch
}

func (a *app) currentEffort() string {
	if conv := a.activeConv(); conv != nil && conv.Effort != "" {
		return conv.Effort
	}
	if a.draftEffort != "" {
		return a.draftEffort
	}
	return a.settings.effort()
}

func (a *app) toggleThinking() {
	if conv := a.activeConv(); conv != nil {
		conv.Thinking = !conv.Thinking
		a.saveConvs()
	} else {
		a.draftThinking = !a.draftThinking
	}
}

func (a *app) toggleWebSearch() {
	if conv := a.activeConv(); conv != nil {
		conv.WebSearch = !conv.WebSearch
		a.saveConvs()
	} else {
		a.draftWebSearch = !a.draftWebSearch
	}
}

// statusText 返回顶栏或欢迎页展示的当前状态摘要。
func statusText(s string) string {
	return strings.TrimSpace(s)
}
