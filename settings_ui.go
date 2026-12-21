package main

import (
	"fmt"
	"math"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type settingsTabDef struct {
	Icon, Title, Subtitle string
}

var settingsTabs = []settingsTabDef{
	{"key.fill", "账户", "登录状态与云端同步"},
	{"cpu", "模型", "默认模型、思考强度与系统提示词"},
	{"paintbrush", "外观", "主题与字号"},
	{"waveform", "语音", "朗读引擎、音色与语速"},
	{"globe", "搜索", "联网搜索说明与默认开关"},
	{"info.circle", "关于", "版本、快捷键与数据"},
}

// settingsLayer 是设置面板的外层：始终构建，进出场由子元素的过渡完成。
func (a *app) settingsLayer(c *ui.Context, t *ui.Theme, p palette) {
	ui.Overlay(c, func() {
		layer := ui.Row(c).Key("settings-layer").Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Justify(ui.Center).AlignItems(ui.Center).PassThrough()
		layer.Children(func() {
			if !a.showSettings {
				return
			}
			// Modal 遮罩阻止点击穿透到下层内容；card 作为其 children，
			// 并调用 card.Clicked() 消费落在卡片内的点击，避免冒泡到 backdrop 导致面板被关闭。
			backdrop := ui.Box(c).Key("settings-backdrop").Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Background(p.backdrop).Modal()
			backdrop.Transition(ui.ElementTransition{
				Duration:     180 * time.Millisecond,
				ExitDuration: 130 * time.Millisecond,
				Enter:        &ui.Motion{},
				Exit:         &ui.Motion{},
			})
			closeOnBackdrop := backdrop.Clicked()

			backdrop.Children(func() {
				center := ui.Row(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).
					Justify(ui.Center).AlignItems(ui.Center)
				center.Children(func() {
					card := ui.Row(c).Key("settings-card").Width(720).Height(520).Radius(20).
						Background(p.bg).Border(1, p.line).Shadow(0, 28, 70, 0, p.shadow).AlignItems(ui.Stretch).
						ClipInset(0, 0, 0, 0, 20).Role(ui.RoleDialog).Label("设置")
					card.Clicked() // 卡片内的点击仅停留在卡片，不触发 backdrop 关闭
					card.Transition(sheetTransition)
					card.Children(func() {
						a.settingsNav(c, t, p)
						a.settingsPane(c, t, p)
					})
				})
			})
			if closeOnBackdrop {
				a.showSettings = false
			}
		})
	})
}

func (a *app) settingsNav(c *ui.Context, t *ui.Theme, p palette) {
	nav := ui.Column(c).Width(196).Shrink(0).Background(p.sidebarSolid).Padding(16, 12, 12, 12).Gap(2)
	nav.Children(func() {
		ui.Text(c, "设置").FontSize(17).FontWeight(600).TextColor(p.text).Padding(2, 8, 14, 8)
		for i, tab := range settingsTabs {
			row := ui.Row(c).Key("tab:"+tab.Title).Height(36).AlignItems(ui.Center).Gap(9).Padding(0, 10).Radius(9).
				Cursor(ui.CursorPointer).Label(tab.Title)
			active := a.settingsTab == i
			if active {
				row.Background(p.accentSoft)
			} else if row.Hovered() {
				row.Background(p.cardHover)
			}
			row.Transition(ui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond})
			row.Children(func() {
				col := p.muted
				if active {
					col = p.accent
				}
				sym(c, tab.Icon, 13, col, sfsymbolsMedium)
				ui.Text(c, tab.Title).FontSize(13).FontWeight(500).TextColor(p.text).Grow(1)
			})
			if row.Clicked() {
				a.settingsTab = i
				a.clearArmed = false
			}
		}
		ui.Spacer(c)
		ui.Text(c, "DeepSeek Desk 2.1.0").FontSize(11).TextColor(p.muted).Padding(0, 8)
	})
}

func (a *app) settingsPane(c *ui.Context, t *ui.Theme, p palette) {
	tab := settingsTabs[a.settingsTab]
	pane := ui.Column(c).Key("settings-pane").Grow(1).MinWidth(0).Padding(22, 26, 16, 26)
	pane.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, tab.Title).FontSize(19).FontWeight(600).TextColor(p.text).
					ContentTransition(ui.ContentTransition{Morph: true})
				ui.Text(c, tab.Subtitle).FontSize(12.5).TextColor(p.muted)
			})
			iconButton(c, p, "xmark", "关闭设置  Esc", 13, func() { a.showSettings = false })
		})

		ui.Box(c).Key("settings-body").Grow(1).MinHeight(0).Margin(14, 0, 0, 0).Children(func() {
			ui.Column(c).Key("stab:" + tab.Title).Absolute().Fill().
				Transition(ui.ElementTransition{
					Animation:    &motionQuick,
					Enter:        &ui.Motion{X: 10},
					Exit:         &ui.Motion{X: -8},
					ExitDuration: 110 * time.Millisecond,
				}).Children(func() {
				ui.Scroll(c).Fill().Children(func() {
					ui.Column(c).Gap(14).Padding(0, 8, 10, 0).Children(func() {
						switch a.settingsTab {
						case 0:
							a.settingsAccount(c, t, p)
						case 1:
							a.settingsModel(c, t, p)
						case 2:
							a.settingsAppearance(c, t, p)
						case 3:
							a.settingsVoice(c, t, p)
						case 4:
							a.settingsSearch(c, t, p)
						case 5:
							a.settingsAbout(c, t, p)
						}
					})
				})
			})
		})
	})
}

// ---------- 通用设置控件 ----------

func settingGroup(c *ui.Context, p palette, fn func()) {
	box := ui.Column(c).Padding(4, 14).Radius(14).Background(p.card).Border(1, p.hairline).Gap(0)
	box.Children(fn)
}

func settingDivider(c *ui.Context, p palette) {
	ui.Box(c).Height(1).Background(p.hairline).Shrink(0)
}

func settingRow(c *ui.Context, p palette, label, detail string, control func()) {
	row := ui.Row(c).AlignItems(ui.Center).Gap(16).MinHeight(48).Padding(8, 0)
	row.Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, label).FontSize(13.5).FontWeight(500).TextColor(p.text)
			if detail != "" {
				ui.Text(c, detail).FontSize(12).LineHeight(1.45).TextColor(p.muted)
			}
		})
		control()
	})
}

// ---------- 账户 ----------

func (a *app) settingsAccount(c *ui.Context, t *ui.Theme, p palette) {
	if a.keyOK && a.apiKey != "" {
		// 已登录：展示账号状态与退出入口
		settingGroup(c, p, func() {
			ui.Column(c).Padding(14, 14).Gap(10).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
					box := ui.Row(c).Size(38, 38).AlignItems(ui.Center).Justify(ui.Center).Radius(19).
						Background(p.accentSoft).Clip()
					box.Children(func() { sym(c, "person.crop.circle.fill", 22, p.accent, sfsymbolsMedium) })
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						label := "DeepSeek 账号"
						if a.account != nil {
							if a.account.Email != "" {
								label = a.account.Email
							} else if a.account.Mobile != "" {
								label = a.account.Mobile
							}
						}
						ui.Text(c, label).FontSize(14).FontWeight(600).TextColor(p.text).SingleLine()
						ui.Text(c, "已登录 · 会话凭据保存在本机钥匙串").FontSize(12).TextColor(p.muted)
					})
					softBadge(c, p, "checkmark.circle.fill", "在线", p.success, p.success.Alpha(0.12))
				})
				settingDivider(c, p)
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, "云端对话会与网页版保持同步，重新打开应用无需再次登录。").FontSize(12.5).TextColor(p.muted).Grow(1)
					out := ui.Button(c, "退出登录").Disabled(a.loginBusy)
					if out.Clicked() {
						a.logout()
						a.showSettings = false
					}
				})
			})
		})
		return
	}

	// 未登录：主推网页登录，账号密码作为可选方式
	settingGroup(c, p, func() {
		ui.Column(c).Padding(18, 18).Gap(14).Children(func() {
			// 品牌头
			ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
				brandMark(c, p, 40, false)
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, "登录 DeepSeek 账号").FontSize(16).FontWeight(600).TextColor(p.text)
					ui.Text(c, "登录后即可同步云端历史与对话").FontSize(12.5).TextColor(p.muted)
				})
			})

			// 网页登录主入口
			webBtn := ui.Row(c).Height(44).AlignItems(ui.Center).Gap(10).Padding(0, 14).Radius(11).
				Background(p.accent).Cursor(ui.CursorPointer).Label("在网页中登录")
			webBtn.Transition(ui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond})
			if webBtn.Hovered() {
				webBtn.Background(p.accentHover)
			}
			webBtn.Children(func() {
				sym(c, "globe", 17, p.accentText, sfsymbolsMedium)
				ui.Text(c, "在网页中登录").FontSize(13.5).FontWeight(600).TextColor(p.accentText).Grow(1)
				sym(c, "arrow.up.right", 13, p.accentText, sfsymbolsMedium)
			})
			if webBtn.Clicked() {
				a.openWebLogin()
			}
			ui.Text(c, "打开内置浏览器前往 chat.deepseek.com，用扫码或任意网页支持的方式登录；登录状态会自动同步到应用。").
				FontSize(11.5).LineHeight(1.5).TextColor(p.muted)

			// 分隔
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Box(c).Height(1).Background(p.hairline).Grow(1)
				ui.Text(c, "或使用账号密码").FontSize(11.5).TextColor(p.muted)
				ui.Box(c).Height(1).Background(p.hairline).Grow(1)
			})

			// 账号密码入口（可折叠）
			more := ui.Row(c).Height(30).AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer).
				Label("使用账号密码登录")
			if more.Hovered() {
				more.Background(p.cardHover)
			}
			more.Children(func() {
				ui.Text(c, "使用账号密码登录").FontSize(12.5).FontWeight(500).TextColor(p.accent).Grow(1)
				chevronIcon(c, p, a.showPasswordLogin, 14, "pwd-login-chevron")
			})
			if more.Clicked() {
				a.showPasswordLogin = !a.showPasswordLogin
				a.loginError = ""
			}

			if a.showPasswordLogin {
				ui.Segmented(c, &a.loginMode, "邮箱登录", "手机号登录").Changed()
				input := func(label, placeholder string, v *string, password bool) {
					in := ui.TextInput(c, v).Height(34).Placeholder(placeholder).Label(label).FontSize(13)
					if password {
						in = in.Password()
					}
					in.Changed()
				}
				if a.loginMode == 0 {
					input("邮箱", "name@example.com", &a.loginEmail, false)
				} else {
					input("手机号", "请输入手机号", &a.loginMobile, false)
				}
				input("密码", "请输入密码", &a.loginPassword, true)
				if a.loginError != "" {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						sym(c, "exclamationmark.circle.fill", 12, p.danger, sfsymbolsMedium)
						ui.Text(c, a.loginError).FontSize(12).TextColor(p.danger).Grow(1)
					})
				}
				label := "登录"
				if a.loginBusy {
					label = "登录中…"
				}
				btn := ui.PrimaryButton(c, label).Disabled(a.loginBusy)
				if btn.Clicked() {
					a.login()
				}
				ui.Text(c, "密码仅用于令牌过期时自动续期，保存在钥匙串中。").
					FontSize(11).LineHeight(1.5).TextColor(p.muted)
			}
		})
	})
}

// ---------- 模型 ----------

func (a *app) settingsModel(c *ui.Context, t *ui.Theme, p palette) {
	settingGroup(c, p, func() {
		ui.Column(c).Padding(12, 0, 6, 0).Gap(2).Children(func() {
			ui.Text(c, "默认模型").FontSize(13.5).FontWeight(500).TextColor(p.text).Padding(0, 0, 2, 0)
			ui.Text(c, "新建对话时使用，也可以在对话顶栏随时切换。").FontSize(12).TextColor(p.muted).Padding(0, 0, 6, 0)
			for _, mi := range a.models {
				row := ui.Row(c).Height(46).AlignItems(ui.Center).Gap(10).Padding(0, 10).Radius(10).
					Cursor(ui.CursorPointer).Label(mi.displayName())
				sel := a.settings.DefaultModel == mi.ID
				if sel {
					row.Background(p.accentSoft)
				} else if row.Hovered() {
					row.Background(p.cardHover)
				}
				row.Transition(ui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond})
				row.Children(func() {
					ui.Column(c).Grow(1).Gap(1).Children(func() {
						ui.Text(c, mi.displayName()).FontSize(13).FontWeight(500).TextColor(p.text)
						ui.Text(c, mi.subtitle()).FontSize(11.5).TextColor(p.muted)
					})
					if sel {
						sym(c, "checkmark.circle.fill", 16, p.accent, sfsymbolsMedium).ContentTransition(ui.ContentTransition{})
					}
				})
				if row.Clicked() {
					a.settings.DefaultModel = mi.ID
					a.draftModel = mi.ID
					a.saveSettings()
				}
			}
		})
	})

	settingGroup(c, p, func() {
		settingRow(c, p, "默认开启深度思考", "先输出推理过程再给出回答，适合复杂问题。", func() {
			if ui.Switch(c, &a.settings.Thinking).Changed() {
				a.draftThinking = a.settings.Thinking
				a.saveSettings()
			}
		})
		settingDivider(c, p)
		settingRow(c, p, "思考强度", "更高强度会花更多时间推理，仅深度思考时生效。", func() {
			m := a.modelByID(a.settings.model())
			levels := effortLevels(m)
			labels := make([]string, len(levels))
			idx := 0
			for i, l := range levels {
				labels[i] = effortLabel(l)
				if l == a.settings.effort() {
					idx = i
				}
			}
			seg := ui.Segmented(c, &idx, labels...).Label("思考强度")
			if seg.Changed() && idx >= 0 && idx < len(levels) {
				a.settings.Effort = levels[idx]
				a.draftEffort = levels[idx]
				a.saveSettings()
			}
		})
		settingDivider(c, p)
		settingRow(c, p, "温度", fmt.Sprintf("%.2f · 越低越稳定，越高越有创造性", a.settings.Temperature), func() {
			sl := ui.Slider(c, &a.settings.Temperature, 0, 2).Width(170).Label("温度")
			if sl.Changed() {
				a.saveSettings()
			}
		})
	})

	settingGroup(c, p, func() {
		ui.Column(c).Padding(12, 0).Gap(8).Children(func() {
			ui.Text(c, "系统提示词").FontSize(13.5).FontWeight(500).TextColor(p.text)
			ui.Text(c, "每次请求都会作为 system 消息发送，用于设定回答风格与角色。").FontSize(12).TextColor(p.muted)
			ta := ui.TextArea(c, &a.settings.SystemPrompt).Height(92).FontSize(13).
				Placeholder("例如：你是一位简洁、严谨的中文助手。").Label("系统提示词")
			if ta.Changed() {
				a.saveSettings()
			}
		})
	})
}

// ---------- 外观 ----------

func (a *app) settingsAppearance(c *ui.Context, t *ui.Theme, p palette) {
	settingGroup(c, p, func() {
		settingRow(c, p, "外观", "跟随系统，或固定为浅色 / 深色。", func() {
			idx := a.themeIdx
			seg := ui.Segmented(c, &idx, "跟随系统", "浅色", "深色").Label("外观")
			if seg.Changed() {
				a.themeIdx = idx
				a.settings.Theme = themeName(idx)
				a.saveSettings()
			}
		})
		settingDivider(c, p)
		settingRow(c, p, "字号", fmt.Sprintf("%.0f px", a.settings.fontSize()), func() {
			size := float64(a.settings.fontSize())
			sl := ui.Slider(c, &size, 13, 18).Width(180).Label("字号")
			if sl.Changed() {
				a.settings.FontSize = float32(math.Round(size))
				a.saveSettings()
			}
		})
	})

	preview := ui.Column(c).Padding(16, 18).Radius(14).Background(p.card).Border(1, p.hairline).Gap(8)
	preview.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			brandMark(c, p, 20, false)
			ui.Text(c, "DeepSeek").FontSize(13).FontWeight(600).TextColor(p.text)
		})
		ui.Text(c, "这是一段预览文字：清晰、克制、耐看。").FontSize(a.settings.fontSize()).LineHeight(1.6).TextColor(p.text)
	})
}

// ---------- 语音 ----------

func (a *app) settingsVoice(c *ui.Context, t *ui.Theme, p palette) {
	settingGroup(c, p, func() {
		settingRow(c, p, "朗读引擎", "DeepSeek 官方音色更自然；系统语音完全离线且免费。", func() {
			idx := 0
			if a.settings.TTSVoice == "system" {
				idx = 1
			}
			seg := ui.Segmented(c, &idx, "DeepSeek 音色", "系统语音").Label("朗读引擎")
			if seg.Changed() {
				if idx == 1 {
					a.settings.TTSVoice = "system"
				} else {
					a.settings.TTSVoice = "deepseek"
				}
				a.saveSettings()
			}
		})
		if a.settings.TTSVoice != "system" {
			settingDivider(c, p)
			settingRow(c, p, "音色", "由 DeepSeek 语音合成服务提供，自动识别中英文。", func() {
				idx := 0
				if a.settings.TTSVoiceID == "tide" {
					idx = 1
				}
				seg := ui.Segmented(c, &idx, "Stella · 女声", "Tide · 男声").Label("音色")
				if seg.Changed() {
					if idx == 1 {
						a.settings.TTSVoiceID = "tide"
					} else {
						a.settings.TTSVoiceID = "stella"
					}
					a.saveSettings()
				}
			})
		} else {
			settingDivider(c, p)
			settingRow(c, p, "语速", fmt.Sprintf("%d 词/分钟", a.settings.TTSRate), func() {
				rate := float64(a.settings.TTSRate)
				sl := ui.Slider(c, &rate, 120, 280).Width(170).Label("语速")
				if sl.Changed() {
					a.settings.TTSRate = int(math.Round(rate))
					a.saveSettings()
				}
			})
		}
		settingDivider(c, p)
		settingRow(c, p, "自动朗读", "回答完成后自动开始朗读。", func() {
			if ui.Switch(c, &a.settings.AutoSpeak).Changed() {
				a.saveSettings()
			}
		})
	})

	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		previewID := "preview"
		speaking := a.speakingID == previewID
		label := "试听朗读"
		if speaking {
			label = "停止试听"
		}
		btn := ui.Button(c, label)
		if btn.Clicked() {
			if speaking {
				a.stopSpeaking()
			} else {
				a.speak("", &Message{ID: previewID, Role: roleAssistant, Content: "你好，我是 DeepSeek，很高兴为你服务。"})
			}
		}
		if a.settings.TTSVoice != "system" {
			ui.Text(c, "官方语音按字符计费（当前限时五折），系统语音免费。").FontSize(11.5).TextColor(p.muted)
		} else {
			ui.Text(c, "系统语音使用 macOS 内置语音合成，完全离线。").FontSize(11.5).TextColor(p.muted)
		}
	})
}

// ---------- 搜索 ----------

func (a *app) settingsSearch(c *ui.Context, t *ui.Theme, p palette) {
	settingGroup(c, p, func() {
		settingRow(c, p, "默认开启联网搜索", "新建对话时自动启用，也可在输入框下方随时切换。", func() {
			if ui.Switch(c, &a.settings.WebSearch).Changed() {
				a.draftWebSearch = a.settings.WebSearch
				a.saveSettings()
			}
		})
	})

	info := ui.Column(c).Padding(14, 16).Radius(14).Background(p.card).Border(1, p.hairline).Gap(8)
	info.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			sym(c, "globe", 14, p.accent, sfsymbolsSemibold)
			ui.Text(c, "由 DeepSeek 官方服务端工具提供").FontSize(13.5).FontWeight(600).TextColor(p.text)
		})
		for _, line := range []string{
			"联网搜索与网页版一致：开启后由服务端决定是否搜索、搜索什么，并在回答中给出引用来源。",
			"搜索与网页读取都在服务端完成，客户端不抓取任何第三方网页，也不需要额外配置。",
			"搜索结果与网页内容会进入上下文，回答中可查看并跳转每条来源。",
			"同时开启深度思考时会进入「深度思考搜索」，模型可以多轮搜索并打开链接后再作答。",
		} {
			ui.Row(c).AlignItems(ui.Start).Gap(8).Children(func() {
				ui.Text(c, "•").FontSize(13).TextColor(p.muted)
				ui.Text(c, line).FontSize(12.5).LineHeight(1.6).TextColor(p.muted).Grow(1)
			})
		}
	})
}

// ---------- 关于 ----------

func (a *app) settingsAbout(c *ui.Context, t *ui.Theme, p palette) {
	ui.Row(c).AlignItems(ui.Center).Gap(14).Children(func() {
		brandMark(c, p, 56, false)
		ui.Column(c).Gap(3).Children(func() {
			ui.Text(c, "DeepSeek Desk").FontSize(20).FontWeight(600).TextColor(p.text)
			ui.Text(c, "版本 2.1.0 · 使用 Go 与 MyGo 构建的原生 macOS 客户端").FontSize(12.5).TextColor(p.muted)
		})
	})

	settingGroup(c, p, func() {
		ui.Column(c).Padding(8, 0, 8, 0).Gap(0).Children(func() {
			shortcuts := [][2]string{
				{"新建对话", "⌘N"},
				{"命令面板", "⌘K"},
				{"打开设置", "⌘,"},
				{"显示或隐藏侧栏", "⌘\\"},
				{"导出当前对话", "⌘⇧S"},
				{"发送消息", "Enter"},
				{"换行", "Shift+Enter"},
				{"停止生成", "Esc"},
			}
			for i, kv := range shortcuts {
				if i > 0 {
					settingDivider(c, p)
				}
				ui.Row(c).Height(32).AlignItems(ui.Center).Children(func() {
					ui.Text(c, kv[0]).FontSize(13).TextColor(p.text).Grow(1)
					keycap(c, p, kv[1])
				})
			}
		})
	})

	settingGroup(c, p, func() {
		settingRow(c, p, "本地数据", "对话与设置仅保存在本机，不上传云端。", func() {
			if ui.Button(c, "在访达中显示").Clicked() {
				a.revealData()
			}
		})
		settingDivider(c, p)
		settingRow(c, p, "清除所有对话", "删除本机保存的全部对话，无法恢复。", func() {
			label := "清除…"
			if a.clearArmed {
				label = "再次点击确认"
			}
			btn := ui.Button(c, label)
			if a.clearArmed {
				btn.Background(p.danger).TextColor(ui.Hex("#FFFFFF"))
			}
			if btn.Clicked() {
				if a.clearArmed {
					a.clearAllConversations()
					a.toast("已清除全部对话")
				} else {
					a.clearArmed = true
				}
			}
		})
	})

	ui.Row(c).Gap(10).Children(func() {
		if ui.Button(c, "DeepSeek 网页版").Clicked() {
			a.openURL(webBaseURL)
		}
		if ui.Button(c, "GitHub 仓库").Clicked() {
			a.openURL(repoURL)
		}
	})
}

func (a *app) revealData() {
	if a.win == nil || a.store.dir == "" {
		return
	}
	_ = mygo.Shell.OpenPath(filepath.Join(a.store.dir))
}
