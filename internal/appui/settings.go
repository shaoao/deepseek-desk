package appui

import (
	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
)

func (a *App) openSettings() {
	a.confirmLogout = false
	a.settingsOpen = true
	a.redraw()
}

func (a *App) closeSettings() {
	a.settingsOpen = false
	a.confirmLogout = false
	a.redraw()
}

// settingsOverlay is a persistent layer animated by one implicit value: the
// panel scales from 0.96 to 1 and fades in over 220 ms ease-out, and leaves
// over 140 ms (faster out than in). Clicking the scrim closes it.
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
		panel := ui.Column(c).Width(500).Background(p.surface).
			Border(1, p.borderStrong).Radius(20).
			Padding(20, 20, 16, 20).Gap(14).
			Shadow(0, 22, 60, 0, ui.RGBA(0, 0, 0, shadowA*t)).
			Opacity(clamp01((t - 0.12) / 0.88))
		sc := 0.96 + 0.04*t
		panel.Scale(sc, sc)
		// Absorb clicks inside the panel so only the scrim dismisses.
		panel.OnClick(func() {})
		panel.Children(func() {
			a.settingsBody(c, p, snap)
		})
	})
}

func settingsSection(c *ui.Context, p palette, title string) {
	ui.Text(c, title).FontSize(11).FontWeight(600).LetterSpacing(0.4).
		TextColor(p.faint).Padding(2, 2, 0, 2)
}

func (a *App) settingsBody(c *ui.Context, p palette, snap service.Snapshot) {
	// Header
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Icon(c, iconGear).Size(18, 18).TextColor(p.text)
		ui.Text(c, "设置").FontSize(19).FontWeight(650).LetterSpacing(-0.2).TextColor(p.text).Grow(1)
		iconButton(c, p, iconX, 28, "关闭设置", func() { a.closeSettings() })
	})

	// Appearance
	settingsSection(c, p, "外观")
	ui.Row(c).AlignItems(ui.Center).Gap(12).Padding(0, 2).Children(func() {
		ui.Text(c, "主题").FontSize(13.5).TextColor(p.text).Grow(1)
		seg := ui.Segmented(c, &a.settingsTheme, "跟随系统", "浅色", "深色")
		if seg.Changed() {
			mode := model.ThemeSystem
			switch a.settingsTheme {
			case 1:
				mode = model.ThemeLight
			case 2:
				mode = model.ThemeDark
			}
			a.svc.PatchSettings(func(s *model.Settings) { s.Theme = mode })
		}
	})

	ui.Box(c).Height(1).FillWidth().Background(p.hairline)

	// Conversation
	settingsSection(c, p, "对话")
	a.toggleRow(c, p, "流式时展开思考过程", "深度思考的回复在生成中自动展开思考内容",
		snap.Settings.ShowThink, func(v bool) {
			a.svc.PatchSettings(func(s *model.Settings) { s.ShowThink = v })
		})
	a.toggleRow(c, p, "默认开启深度思考", "新消息默认打开输入框下方的“深度思考”",
		snap.Settings.Thinking, func(v bool) {
			a.svc.PatchSettings(func(s *model.Settings) { s.Thinking = v })
		})
	a.toggleRow(c, p, "默认开启联网搜索", "新消息默认打开“联网搜索”",
		snap.Settings.Search, func(v bool) {
			a.svc.PatchSettings(func(s *model.Settings) { s.Search = v })
		})

	ui.Box(c).Height(1).FillWidth().Background(p.hairline)

	// Transport (honest: direct mode is off in this build).
	settingsSection(c, p, "连接")
	ui.Row(c).AlignItems(ui.Center).Gap(12).Padding(0, 2).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, "实验性直连（未启用）").FontSize(13.5).TextColor(p.text)
			ui.Text(c, "直连会跳过页内上下文、显著提高风控概率，本版本不提供；所有请求始终通过已登录页面的 BridgeTransport 发出。").
				FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
		})
		toggleSwitch(c, p, "direct", false, true, nil)
	})

	ui.Box(c).Height(1).FillWidth().Background(p.hairline)

	// Account & cache
	settingsSection(c, p, "账号与缓存")
	ui.Column(c).Gap(10).Padding(0, 2).Children(func() {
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
