package appui

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo"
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
func (a *App) syncSettingsIndices(s model.Settings) {
	a.settingsLineIdx = nearestIdx(s.LineHeight, linePresets)
	a.settingsSpaceIdx = nearestIdx(s.LetterSpacing, spacePresets)
	a.settingsSpeedIdx = nearestIdx(s.ReadSpeed, speedPresets)
}

func (a *App) openSettings() {
	a.confirmLogout = false
	a.closeUsage()
	a.closeSearchPanel()
	a.syncSettingsIndices(a.svc.Settings())
	a.settingsOpen = true
	a.voiceMenuOpen = false
	a.settingsScroll = ui.ScrollState{}
	a.settingsRight = ui.ScrollState{}
	a.loadVoices()
	a.loadUsageLedger()
	a.redraw()
}

func (a *App) closeSettings() {
	a.settingsOpen = false
	a.confirmLogout = false
	a.voiceMenuOpen = false
	a.redraw()
}

type settingsTabDef struct {
	id    string
	label string
	icon  *ui.SVG
}

var settingsTabs = []settingsTabDef{
	{"appearance", "外观", iconGear},
	{"chat", "对话", iconSpark},
	{"reading", "阅读样式", iconSliders},
	{"voice", "朗读", iconVolume},
	{"connection", "连接", iconGlobe},
	{"account", "账号管理", iconUser},
	{"data", "数据管理", iconUsage},
}

func (a *App) settingsTabLabel() string {
	for _, t := range settingsTabs {
		if t.id == a.settingsTab {
			return t.label
		}
	}
	return "设置"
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
	overlay.Modal().Center().
		Material(glass.Blur{Radius: 28}).
		Background(ui.RGBA(0, 0, 0, p.scrimA*t)).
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
		panel := ui.Row(c).Key("settings-panel").
			Width(780).MaxWidthPercent(94).Height(580).MaxHeightPercent(88).
			Background(p.surface).Border(1, p.borderStrong).Radius(20).
			Shadow(0, 24, 64, 0, ui.RGBA(0, 0, 0, shadowA*t)).
			Opacity(clamp01((t - 0.12) / 0.88)).Clip()
		sc := 0.96 + 0.04*t
		panel.Scale(sc, sc)
		// Absorb clicks inside the panel so only the scrim dismisses.
		panel.OnClick(func() {})
		panel.Children(func() {
			a.settingsSidebar(c, p)
			ui.Box(c).Width(1).FillHeight().Background(p.hairline)
			a.settingsMain(c, p, snap)
		})
		if a.voiceMenuOpen {
			ui.Box(c).Key("voice-menu-scrim").Absolute().Left(0).Top(0).Right(0).Bottom(0).
				Cursor(ui.CursorPointer).OnClick(func() {
				a.voiceMenuOpen = false
				a.redraw()
			})
		}
		a.voiceMenuOverlay(c, p)
		a.sharedLinksPage(c, p)
	})
}

func (a *App) settingsSidebar(c *ui.Context, p palette) {
	ui.Column(c).Key("settings-side").Width(188).FillHeight().Background(p.sidebarSolid).
		Padding(14, 8, 12, 8).Gap(2).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(4, 10, 12, 10).Children(func() {
			ui.Icon(c, iconGear).Size(15, 15).TextColor(p.muted)
			ui.Text(c, "设置").FontSize(14.5).FontWeight(600).TextColor(p.text)
		})
		for _, tab := range settingsTabs {
			tab := tab
			active := a.settingsTab == tab.id
			row := ui.Row(c).Key("settings-tab:"+tab.id).Height(36).FillWidth().
				AlignItems(ui.Center).Gap(10).Padding(0, 10).Radius(9).
				Cursor(ui.CursorPointer).Label(tab.label).OnClick(func() {
				a.settingsTab = tab.id
				a.settingsRight = ui.ScrollState{}
				a.voiceMenuOpen = false
				if tab.id == "account" || tab.id == "data" {
					a.loadUsageLedger()
				}
				a.redraw()
			})
			bgT := ui.Transparent
			if active {
				bgT = p.accent.Alpha(0.14)
			} else if row.Hovered() {
				bgT = p.surfaceHov
			}
			bg := row.AnimateColor("tab-bg", bgT, motionHover)
			row.Background(bg)
			row.Children(func() {
				fg := p.muted
				if active {
					fg = p.accent
				}
				ui.Icon(c, tab.icon).Size(16, 16).TextColor(fg)
				ui.Text(c, tab.label).FontSize(13).TextColor(fg).Grow(1)
			})
		}
	})
}

func (a *App) settingsMain(c *ui.Context, p palette, snap service.Snapshot) {
	ui.Column(c).Key("settings-main").Grow(1).FillHeight().Children(func() {
		ui.Row(c).FillWidth().Padding(20, 20, 12, 20).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.settingsTabLabel()).FontSize(17).FontWeight(640).TextColor(p.text).Grow(1)
			iconButton(c, p, iconX, 28, "关闭设置", func() { a.closeSettings() })
		})
		ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		ui.Scroll(c).Key("settings-main-scroll").FillWidth().Grow(1).
			TrackScroll(&a.settingsRight).Children(func() {
			ui.Column(c).FillWidth().Padding(18, 12, 20, 20).Gap(14).Children(func() {
				a.settingsBody(c, p, snap)
			})
		})
	})
}

func (a *App) settingsBody(c *ui.Context, p palette, snap service.Snapshot) {
	s := snap.Settings
	switch a.settingsTab {
	case "chat":
		a.toggleRow(c, p, "流式时展开思考过程", "深度思考的回复在生成中自动展开思考内容",
			s.ShowThink, func(v bool) {
				a.svc.PatchSettings(func(st *model.Settings) { st.ShowThink = v })
			})
		a.toggleRow(c, p, "默认开启深度思考", "新消息默认打开输入框下方的“深度思考”",
			s.Thinking, func(v bool) {
				a.svc.PatchSettings(func(st *model.Settings) { st.Thinking = v })
			})
		a.toggleRow(c, p, "默认开启联网搜索", "新消息默认打开“联网搜索”",
			s.Search, func(v bool) {
				a.svc.PatchSettings(func(st *model.Settings) { st.Search = v })
			})
		a.toggleRow(c, p, "显示生成统计", "在回答下方显示输出速度、Token 用量与用时，数字变化带平滑动画",
			s.ShowStats, func(v bool) {
				a.svc.PatchSettings(func(st *model.Settings) { st.ShowStats = v })
			})
	case "reading":
		a.settingsReading(c, p, s)
	case "voice":
		a.settingsVoice(c, p, s)
	case "connection":
		ui.Row(c).AlignItems(ui.Center).Gap(12).Padding(0, 2).Children(func() {
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, "实验性直连（未启用）").FontSize(13.5).TextColor(p.text)
				ui.Text(c, "直连会跳过页内上下文、显著提高风控概率，本版本不提供；所有请求始终通过已登录页面的 BridgeTransport 发出。").
					FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
			})
			toggleSwitch(c, p, "direct", false, true, nil)
		})
	case "account":
		a.settingsAccount(c, p, snap)
	case "data":
		a.settingsData(c, p, snap)
	default:
		a.settingsAppearance(c, p, s)
	}
}

func (a *App) settingsAppearance(c *ui.Context, p palette, s model.Settings) {
	ui.Row(c).AlignItems(ui.Center).Gap(12).Padding(0, 2).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, "主题").FontSize(13.5).FontWeight(500).TextColor(p.text)
			ui.Text(c, "跟随系统会随 macOS 外观自动切换浅色与深色").FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
		})
		seg := ui.Segmented(c, &a.settingsTheme, "跟随系统", "浅色", "深色")
		if seg.Changed() {
			mode := model.ThemeSystem
			switch a.settingsTheme {
			case 1:
				mode = model.ThemeLight
			case 2:
				mode = model.ThemeDark
			}
			a.svc.PatchSettings(func(st *model.Settings) { st.Theme = mode })
		}
	})
	// Theme accent color: five swatches with an animated ring on the active one.
	ui.Row(c).AlignItems(ui.Center).Gap(12).Padding(0, 2).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, "主题色").FontSize(13.5).FontWeight(500).TextColor(p.text)
			ui.Text(c, "用于发送按钮、喜欢状态、引用与搜索高亮").FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			for _, d := range accentDefs {
				d := d
				active := s.Accent == d.ID || (s.Accent == "" && d.ID == model.DefaultAccent)
				col := accentFor(d.ID, p.dark)
				sw := ui.Box(c).Key("accent:"+d.ID).Size(24, 24).Radius(12).Center().
					Background(col).Cursor(ui.CursorPointer).Label("主题色：" + d.Label).
					OnClick(func() {
						a.svc.PatchSettings(func(st *model.Settings) {
							st.Accent = d.ID
							st.AccentChosen = true
						})
						a.redraw()
					})
				hovered := sw.Hovered()
				sc := sw.AnimateTo("sc", pickF(hovered, 1.1, 1), motionHover)
				sw.Scale(sc, sc)
				sw.Children(func() {
					if active {
						ui.Icon(c, iconCheck).Size(13, 13).TextColor(ui.Hex("#ffffff"))
					}
				})
			}
		})
	})
}

func (a *App) settingsReading(c *ui.Context, p palette, s model.Settings) {
	ui.Text(c, "调整消息正文、思考过程与输入框的阅读排版，改动即时生效。").
		FontSize(11.5).LineHeight(1.5).TextColor(p.muted)

	// Font size stepper.
	ui.Row(c).AlignItems(ui.Center).Gap(12).Padding(0, 2).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, "字体大小").FontSize(13.5).FontWeight(500).TextColor(p.text)
			ui.Text(c, "正文基础字号（12–22）").FontSize(11.5).TextColor(p.muted)
		})
		cur := float64(int(math.Round(s.FontSize)))
		a.settingsStepper(c, p, "font-size", int(cur), 12, 22, func(v int) {
			a.svc.PatchSettings(func(st *model.Settings) { st.FontSize = float64(v) })
		})
	})
	// Line height.
	ui.Row(c).AlignItems(ui.Center).Gap(12).Padding(0, 2).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, "行间距").FontSize(13.5).FontWeight(500).TextColor(p.text)
			ui.Text(c, "段落与行之间的留白").FontSize(11.5).TextColor(p.muted)
		})
		seg := ui.Segmented(c, &a.settingsLineIdx, "紧凑", "标准", "宽松")
		if seg.Changed() {
			v := linePresets[a.settingsLineIdx]
			a.svc.PatchSettings(func(st *model.Settings) { st.LineHeight = v })
		}
	})
	// Letter spacing.
	ui.Row(c).AlignItems(ui.Center).Gap(12).Padding(0, 2).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, "字间距").FontSize(13.5).FontWeight(500).TextColor(p.text)
			ui.Text(c, "调整文字之间的疏密").FontSize(11.5).TextColor(p.muted)
		})
		seg := ui.Segmented(c, &a.settingsSpaceIdx, "标准", "微宽", "宽松")
		if seg.Changed() {
			v := spacePresets[a.settingsSpaceIdx]
			a.svc.PatchSettings(func(st *model.Settings) { st.LetterSpacing = v })
		}
	})

	ui.Box(c).Height(1).FillWidth().Background(p.hairline)
	ui.Column(c).FillWidth().Background(p.bg).Border(1, p.border).Radius(12).
		Padding(12, 14).Gap(6).Children(func() {
		ui.Text(c, "预览：夜色沉下来，屏幕上的文字依然清晰而舒展。").
			FontSize(float32(s.FontSize)).LineHeight(float32(s.LineHeight)).
			LetterSpacing(float32(s.LetterSpacing)).TextColor(p.text)
		ui.Text(c, "The quick brown fox jumps over the lazy dog.").
			FontSize(float32(s.FontSize - 1)).LineHeight(float32(s.LineHeight)).
			LetterSpacing(float32(s.LetterSpacing)).TextColor(p.muted)
	})
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		btn := ui.Row(c).Height(30).Padding(0, 12).Radius(8).Border(1, p.border).
			Cursor(ui.CursorPointer).Label("恢复默认排版").OnClick(func() {
			a.svc.PatchSettings(func(st *model.Settings) {
				st.FontSize = model.DefaultFontSize
				st.LineHeight = model.DefaultLineHeight
				st.LetterSpacing = model.DefaultLetterSpacing
			})
			a.syncSettingsIndices(a.svc.Settings())
			a.redraw()
		})
		bg := btn.AnimateColor("reset-type-bg", pick(btn.Hovered(), p.surfaceHov, p.bg), motionHover)
		btn.Background(bg)
		btn.Children(func() {
			ui.Text(c, "恢复默认排版").FontSize(12).TextColor(p.muted)
		})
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
	btn := ui.Box(c).Key(key).Size(30, 30).Center().Radius(8).Border(1, p.border).
		Cursor(ui.CursorPointer).Label(label)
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
	ui.Row(c).AlignItems(ui.Start).Gap(12).Padding(0, 2).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, "朗读音色").FontSize(13.5).FontWeight(500).TextColor(p.text)
			ui.Text(c, "选择消息下方朗读按钮使用的 DeepSeek 服务端语音风格").
				FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
		})
		a.voicePicker(c, p)
	})
	ui.Row(c).AlignItems(ui.Center).Gap(12).Padding(0, 2).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, "朗读倍速").FontSize(13.5).FontWeight(500).TextColor(p.text)
			ui.Text(c, "朗读时保持音调不变的播放速度").FontSize(11.5).TextColor(p.muted)
		})
		seg := ui.Segmented(c, &a.settingsSpeedIdx, "0.75x", "1x", "1.25x", "1.5x", "2x")
		if seg.Changed() {
			v := speedPresets[a.settingsSpeedIdx]
			a.setReadSpeed(v)
			a.svc.PatchSettings(func(st *model.Settings) { st.ReadSpeed = v })
		}
	})
	_ = s
}

func (a *App) settingsAccount(c *ui.Context, p palette, snap service.Snapshot) {
	user := snap.User
	name := strings.TrimSpace(user.Name)
	if name == "" {
		name = "DeepSeek 账号"
	}
	statusLabel, statusDot := statusInfo(snap)
	ui.Column(c).Gap(12).Padding(0, 2).Children(func() {
		// Account identity card: avatar, name, id, connection state.
		ui.Column(c).FillWidth().Background(p.bg).Border(1, p.border).Radius(14).
			Padding(14, 16).Gap(10).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
				avatar := ui.Box(c).Size(44, 44).Radius(22).Clip().
					Background(p.surfaceHov).Center()
				avatar.Children(func() {
					if src := a.avatarSource(user.AvatarURL); src != nil {
						ui.Image(c, src).Size(44, 44).Fit(ui.Cover)
					} else {
						ui.Icon(c, iconUser).Size(20, 20).TextColor(p.muted)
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
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			idText := strings.TrimSpace(user.ID)
			if idText == "" {
				idText = "登录后显示"
			}
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "账号 ID").FontSize(12).TextColor(p.muted).Width(64)
				ui.Text(c, idText).FontSize(12.5).FontWeight(500).TextColor(p.text).
					Selectable().Grow(1)
				if strings.TrimSpace(user.ID) != "" {
					iconButton(c, p, iconCopy, 26, "复制账号 ID", func() {
						c.WriteClipboard(user.ID)
						a.showToast("账号 ID 已复制")
					})
				}
			})
		})

		label := "退出登录并清除本地缓存"
		if a.confirmLogout {
			label = "再次点击确认退出登录并清除缓存"
		}
		btn := ui.Row(c).Height(36).FillWidth().Radius(10).Center().
			Border(1, p.border).Cursor(ui.CursorPointer).Label(label).OnClick(func() {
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
		ui.Text(c, "DeepMac "+Version+" · 登录凭证保存在系统 WebKit 会话中；Keychain 默认不创建任何项，本地缓存只含会话标题、消息与设置。").
			FontSize(11).LineHeight(1.6).TextColor(p.faint)
	})
}

// settingsData groups every local-data control in one place: the official
// privacy/share/export options, the daily usage ledger and cache summary.
func (a *App) settingsData(c *ui.Context, p palette, snap service.Snapshot) {
	ui.Column(c).Gap(12).Padding(0, 2).Children(func() {
		ui.Text(c, "隐私与分享").FontSize(12).FontWeight(620).LetterSpacing(0.3).TextColor(p.faint)
		a.toggleRow(c, p, "数据用于优化体验",
			"允许我们将你的对话内容用于优化 DeepSeek 的使用体验。我们保障你的数据隐私安全。",
			!snap.Settings.DisableDataOptimization, func(v bool) {
				a.svc.PatchSettings(func(st *model.Settings) { st.DisableDataOptimization = !v })
			})
		a.dataActionRow(c, p, "我共享的链接", "查看并管理已从本机生成的分享链接。", "管理", func() {
			a.openSharedLinks()
		})
		a.dataActionRow(c, p, "导出所有历史对话",
			"导出内容中将包含你的账号信息和所有历史对话。导出可能需要一段时间，下载链接的有效期为 7 天。",
			"导出", func() { a.exportHistory() })

		ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		ui.Text(c, "本地数据").FontSize(12).FontWeight(620).LetterSpacing(0.3).TextColor(p.faint)
		a.renderUsageLedger(c, p)

		cachedSessions := len(snap.Sessions)
		if cachedSessions > 0 {
			cachedSessions-- // the draft row is not a cached conversation
		}
		ui.Column(c).FillWidth().Background(p.surface).Border(1, p.border).Radius(14).
			Padding(13, 16).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, iconUsage).Size(14, 14).TextColor(p.accent)
				ui.Text(c, "本地缓存").FontSize(12.5).FontWeight(620).TextColor(p.text).Grow(1)
				ui.Text(c, "仅存本机").FontSize(10).TextColor(p.faint)
			})
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				a.cacheStat(c, p, strconvItoa(cachedSessions), "对话")
				a.cacheStat(c, p, strconvItoa(len(snap.Messages)), "消息")
				a.cacheStat(c, p, "已同步", "设置")
			})
		})
		ui.Text(c, "生成速度、Token 用量与用时在本机保留 15 天，到期后自动清除；重启应用仍可查看未过期数据。").
			FontSize(11).LineHeight(1.5).TextColor(p.faint)
	})
}

func (a *App) dataActionRow(c *ui.Context, p palette, title, desc, action string, onClick func()) {
	ui.Row(c).AlignItems(ui.Center).Gap(12).Padding(0, 2).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(13.5).FontWeight(500).TextColor(p.text)
			ui.Text(c, desc).FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
		})
		btn := ui.Row(c).Height(32).Padding(0, 14).Radius(16).Border(1, p.borderStrong).
			AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(action).OnClick(onClick)
		fg := btn.AnimateColor("data-act-fg", pick(btn.Hovered(), p.text, p.muted), motionHover)
		bg := btn.AnimateColor("data-act-bg", pick(btn.Hovered(), p.surfaceHov, ui.Transparent), motionHover)
		btn.Background(bg)
		btn.Children(func() {
			ui.Text(c, action).FontSize(12.5).FontWeight(560).TextColor(fg)
		})
	})
}

// openSharedLinks loads the locally recorded shares and slides the manager
// page over the settings content.
func (a *App) openSharedLinks() {
	a.sharesOpen = true
	a.shareListScroll = ui.ScrollState{}
	if a.store != nil {
		if links, err := a.store.LoadSharedLinks(); err == nil {
			a.sharedLinks = links
		} else {
			a.sharedLinks = nil
		}
	}
	a.redraw()
}

func (a *App) closeSharedLinks() {
	a.sharesOpen = false
	a.redraw()
}

// sharedLinksPage renders "我共享的链接" as a sub-page of the settings panel.
func (a *App) sharedLinksPage(c *ui.Context, p palette) {
	page := ui.Column(c).Key("shares-page").Absolute().Left(188).Top(0).Right(0).Bottom(0).Clip()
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
	page.Background(p.surface).Opacity(t).Translate((1-t)*14, 0)
	page.Children(func() {
		ui.Row(c).FillWidth().Padding(14, 16, 12, 16).AlignItems(ui.Center).Gap(10).Children(func() {
			back := ui.Box(c).Size(28, 28).Radius(8).Center().Cursor(ui.CursorPointer).
				Label("返回数据管理").OnClick(func() { a.closeSharedLinks() })
			back.Children(func() {
				ui.Icon(c, iconChevron).Size(15, 15).TextColor(p.muted).Rotate(180)
			})
			ui.Text(c, "我共享的链接").FontSize(15).FontWeight(640).TextColor(p.text).Grow(1)
			ui.Box(c).Size(28, 28).Radius(8).Center().Cursor(ui.CursorPointer).
				Label("关闭").OnClick(func() {
				a.closeSharedLinks()
				a.closeSettings()
			}).Children(func() {
				ui.Icon(c, iconX).Size(14, 14).TextColor(p.muted)
			})
		})
		ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		if len(a.sharedLinks) == 0 {
			ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
				ui.Icon(c, iconShare).Size(26, 26).TextColor(p.faint)
				ui.Text(c, "暂无共享链接").FontSize(13).TextColor(p.muted)
				ui.Text(c, "从会话菜单或消息操作栏分享后，链接会显示在这里。").
					FontSize(11.5).TextColor(p.faint)
			})
			return
		}
		ui.Scroll(c).FillWidth().Grow(1).TrackScroll(&a.shareListScroll).Children(func() {
			ui.Column(c).FillWidth().Padding(4, 16, 16, 16).Children(func() {
				for _, link := range a.sharedLinks {
					a.sharedLinkRow(c, p, link)
				}
			})
		})
	})
}

func (a *App) sharedLinkRow(c *ui.Context, p palette, link model.SharedLink) {
	row := ui.Row(c).Key("share:" + link.ID).FillWidth().Height(56).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Icon(c, iconShare).Size(16, 16).TextColor(p.muted)
		ui.Column(c).Grow(1).Gap(3).Clip().Children(func() {
			ui.Text(c, link.Title).FontSize(12.5).FontWeight(540).TextColor(p.text).MaxLines(1)
			when := "共享于 " + time.UnixMilli(link.CreatedAt).Format("2006年01月02日")
			ui.Text(c, when).FontSize(11).TextColor(p.faint)
		})
		iconButton(c, p, iconCopy, 26, "复制分享链接", func() {
			c.WriteClipboard("https://chat.deepseek.com/share/" + link.ID)
			a.showToast("分享链接已复制")
		})
		iconButton(c, p, iconTrash, 26, "删除本机记录", func() {
			if a.store != nil {
				_ = a.store.DeleteSharedLink(link.ID)
			}
			links, _ := a.store.LoadSharedLinks()
			a.sharedLinks = links
			a.showToast("已从本机移除，服务端链接仍有效")
			a.redraw()
		})
	})
	row.OnClick(func() {})
}

// exportHistory writes all cached conversations to a JSON file chosen by the
// user. It never sends data to the network.
func (a *App) exportHistory() {
	if a.shareExporting {
		return
	}
	a.shareExporting = true
	a.redraw()
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: a.win, Title: "导出所有历史对话", DefaultPath: "deepmac-history.json",
			ButtonLabel: "导出", Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
		})
		if err == nil && path != "" && a.store != nil {
			snap := a.svc.Snapshot()
			type exportedSession struct {
				ID        string          `json:"id"`
				Title     string          `json:"title"`
				UpdatedAt int64           `json:"updated_at"`
				Messages  []model.Message `json:"messages"`
			}
			type exported struct {
				ExportedAt string            `json:"exported_at"`
				AccountID  string            `json:"account_id,omitempty"`
				Sessions   []exportedSession `json:"sessions"`
			}
			sessions, lerr := a.store.LoadSessions()
			out := exported{ExportedAt: time.Now().Format(time.RFC3339), AccountID: snap.User.ID}
			for _, s := range sessions {
				msgs, merr := a.store.LoadMessages(s.ID)
				if merr != nil {
					continue
				}
				out.Sessions = append(out.Sessions, exportedSession{
					ID: s.ID, Title: s.DisplayTitle(), UpdatedAt: s.UpdatedAt, Messages: msgs,
				})
			}
			var data []byte
			if lerr == nil {
				data, err = json.MarshalIndent(out, "", "  ")
			} else {
				err = lerr
			}
			if err == nil {
				err = os.WriteFile(path, data, 0o600)
			}
		}
		win := a.win
		if win != nil && !win.IsDestroyed() {
			win.Update(func() {
				a.shareExporting = false
				if err != nil {
					a.showToast("导出失败：" + shortErr(err))
				} else if path != "" {
					a.showToast("历史对话已导出")
				}
				a.redraw()
			})
		}
	}()
}

// cacheStat renders one compact local-cache metric in the data panel.
func (a *App) cacheStat(c *ui.Context, p palette, value, label string) {
	ui.Column(c).Grow(1).Basis(0).Gap(2).Padding(8, 10).Radius(9).
		Background(p.surfaceHov).Children(func() {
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
	ui.Row(c).AlignItems(ui.Center).Gap(12).Padding(0, 2).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(13.5).FontWeight(500).TextColor(p.text)
			ui.Text(c, desc).FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
		})
		toggleSwitch(c, p, "toggle:"+title, value, false, func() { onChange(!value) })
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
	web := a.loginWeb
	a.lmu.Unlock()
	// Send the embedded bridge page back to sign-in so the login pane starts
	// clean inside the same window.
	if web != nil {
		go func() {
			if web.Page() != nil {
				a.navigateToSignIn(web)
				a.startBridgeWatcher(web)
			}
			a.redraw()
		}()
	}
	a.svc.ReportAuth(model.AuthUnauthenticated, "已退出登录")
	a.redraw()
}

// voicePicker is the settings dropdown for the read-aloud voice style: a
// bordered capsule showing the current voice, expanding inline into the
// voice list with a check mark on the selected entry.
func (a *App) voicePicker(c *ui.Context, p palette) {
	ui.Column(c).AlignItems(ui.End).Gap(6).Children(func() {
		sel := a.selectedVoice()
		name := sel.Name
		if name == "" {
			name = "默认"
		}
		btn := ui.Row(c).Key("voice-btn").Height(32).Padding(0, 12).Radius(9).
			Border(1, p.border).Gap(7).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).Label("朗读音色：" + name).
			OnClick(func() {
				a.voiceMenuOpen = !a.voiceMenuOpen
				if a.voiceMenuOpen {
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
		btn.Children(func() {
			ui.Text(c, name).FontSize(12.5).FontWeight(540).TextColor(p.text)
			chev := ui.Icon(c, iconChevronD)
			rotTarget := float32(0)
			if a.voiceMenuOpen {
				rotTarget = 180
			}
			rot := chev.AnimateTo("voice-rot", rotTarget, motionHover)
			chev.Size(12, 12).TextColor(p.muted).Rotate(rot)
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
	menu := ui.Column(c).Key("voice-menu").Width(220).
		Background(p.surface).Border(1, p.borderStrong).Radius(12).
		Padding(4, 4, 4, 4).Gap(1).
		Shadow(0, 14, 36, 0, shadowColor(p, 0.4)).Clip()
	target := float32(0)
	if a.voiceMenuOpen {
		target = 1
	}
	v := menu.AnimateTo("voice-menu-anim", target, motionModalIn)
	if v <= 0.002 {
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
				Cursor(ui.CursorPointer).Label(v.Name).
				OnClick(func() { a.selectVoice(v) })
			h := row.Hovered()
			bgT := ui.Transparent
			if h || active {
				bgT = p.surfaceHov
			}
			bg := row.AnimateColor("vopt-bg", bgT, motionHover)
			row.Background(bg)
			row.Children(func() {
				label := v.Name
				if label == "" {
					label = v.ID
				}
				ui.Text(c, label).FontSize(12.5).FontWeight(540).TextColor(p.text).Grow(1)
				if active {
					ui.Icon(c, iconCheck).Size(13, 13).TextColor(p.accent)
				}
			})
		}
	})
}
