package appui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"
	"deepmac/internal/transport"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

func isLocalMessage(id string) bool { return strings.HasPrefix(id, "local-") }

// spinFrames drive the busy spinner on action buttons.
var spinFrames = []ui.Keyframe{
	{At: 0, Value: 0},
	{At: 900 * time.Millisecond, Value: 1},
}

func spinner(c *ui.Context, p palette, size float32) ui.Element {
	box := ui.Box(c).Size(size, size).Center()
	box.Children(func() {
		ic := ui.Icon(c, iconRetry).Size(size, size).TextColor(p.muted)
		v := ic.Keyframes("spin", spinFrames, ui.KeyframeOptions{Repeat: ui.RepeatForever})
		ic.Rotate(v * 360)
	})
	return box
}

func eqFramesFor(i int) []ui.Keyframe {
	d := 760*time.Millisecond + time.Duration(i%3)*90*time.Millisecond
	return []ui.Keyframe{
		{At: 0, Value: 0.32},
		{At: d / 4, Value: 1, Ease: ui.EaseInOut},
		{At: d / 2, Value: 0.45, Ease: ui.EaseInOut},
		{At: d * 3 / 4, Value: 0.86, Ease: ui.EaseInOut},
		{At: d, Value: 0.32, Ease: ui.EaseInOut},
	}
}

// equalizer renders the four animated bars shown on the read-aloud button
// while speech is playing.
func equalizer(c *ui.Context, p palette, size float32) ui.Element {
	row := ui.Row(c).Height(size).AlignItems(ui.Center).Gap(2)
	row.Children(func() {
		heights := []float32{0.62, 1, 0.48, 0.82}
		for i := 0; i < 4; i++ {
			bar := ui.Box(c).Width(2.5).Height(size * heights[i]).Radius(1.25).Background(p.text)
			v := bar.Keyframes("eq", eqFramesFor(i), ui.KeyframeOptions{
				Repeat: ui.RepeatForever,
				Delay:  time.Duration(i) * 80 * time.Millisecond,
			})
			bar.Scale(1, 0.3+0.7*v)
		}
	})
	return row
}

type actionOpts struct {
	key      string
	icon     *ui.SVG
	tip      string
	active   bool
	disabled bool
	busy     bool
	bars     bool
	onClick  func()
}

// actionButton is the quiet 28pt icon button used in the per-message action
// bar: hover cross-fades the background and color, press scales to 0.97.
func (a *App) actionButton(c *ui.Context, p palette, o actionOpts) ui.Element {
	btn := ui.Box(c).Key(o.key).Size(28, 28).Radius(8).Center().
		Cursor(ui.CursorPointer).Label(o.tip)
	if o.onClick != nil {
		btn.OnClick(func() {
			if !o.disabled {
				o.onClick()
			}
		})
	}
	if o.disabled {
		btn.Disabled(true)
	}
	hovered, pressed := btn.Hovered(), btn.Pressed()
	bgTarget := ui.Transparent
	fgTarget := p.muted
	if o.active {
		bgTarget = p.surfaceHov
		fgTarget = p.text
	}
	if hovered && !o.disabled {
		bgTarget = p.surfaceHov
		fgTarget = p.text
	}
	if o.disabled {
		fgTarget = p.faint
	}
	bg := btn.AnimateColor("abg", bgTarget, motionHover)
	sc := btn.AnimateTo("apress", pressScale(pressed && !o.disabled), motionPress)
	btn.Background(bg).Scale(sc, sc).Opacity(pickF(o.disabled && !o.active, 0.45, 1))
	if !o.disabled {
		btn.Tooltip(o.tip)
	}
	btn.Children(func() {
		switch {
		case o.bars:
			equalizer(c, p, 13)
		case o.busy:
			spinner(c, p, 14)
		default:
			ui.Icon(c, o.icon).Size(15, 15).TextColor(fgTarget)
		}
	})
	return btn
}

// renderActions draws the per-answer action row: copy, regenerate, like,
// dislike, read aloud, share, usage cost and the "N web pages" button.
func (a *App) renderActions(c *ui.Context, p palette, snap service.Snapshot, m model.Message) {
	const barH = float32(30)
	ui.Row(c).Key("actions:" + m.ID).Height(barH).FillWidth().AlignItems(ui.Center).Gap(2).Children(func() {
		// Copy
		copied := a.copiedID == m.ID && m.ID != ""
		a.actionButton(c, p, actionOpts{
			key: "act-copy", icon: pickIcon(copied, iconCheck, iconCopy), active: copied, tip: pickText(copied, "已复制", "复制"),
			onClick: func() { a.copyMessage(m) },
		})

		// Regenerate
		canRegen := m.ID != "" && !isLocalMessage(m.ID) && !m.BanRegenerate && !snap.Streaming
		a.actionButton(c, p, actionOpts{
			key: "act-regen", icon: iconRetry, tip: "重新生成", disabled: !canRegen,
			onClick: func() {
				if a.svc.Regenerate(snap.CurrentID, m.ID) {
					a.afterMessageChanged()
				}
			},
		})

		// Like / Dislike with pending state.
		pending, hasPending := a.fbPending[m.ID]
		if hasPending && m.Feedback == pending {
			delete(a.fbPending, m.ID)
			delete(a.fbAt, m.ID)
			hasPending = false
		}
		canFb := m.ID != "" && !isLocalMessage(m.ID)
		likeBusy := hasPending && pending == model.FeedbackLike
		dislikeBusy := hasPending && pending == model.FeedbackDislike
		a.actionButton(c, p, actionOpts{
			key: "act-like", icon: iconThumbUp, tip: "喜欢", active: m.Feedback == model.FeedbackLike,
			disabled: !canFb, busy: likeBusy,
			onClick: func() { a.toggleFeedback(snap.CurrentID, m, model.FeedbackLike) },
		})
		a.actionButton(c, p, actionOpts{
			key: "act-dislike", icon: iconThumbDown, tip: "不喜欢", active: m.Feedback == model.FeedbackDislike,
			disabled: !canFb, busy: dislikeBusy,
			onClick: func() { a.toggleFeedback(snap.CurrentID, m, model.FeedbackDislike) },
		})

		// Read aloud: equalizer bars replace the speaker while speaking.
		speaking := a.isSpeaking(m.ID)
		a.actionButton(c, p, actionOpts{
			key: "act-read", icon: iconVolume, tip: pickText(speaking, "停止朗读", "朗读"),
			active: speaking, bars: speaking,
			disabled: m.Status == model.StatusStream,
			onClick:  func() { a.toggleRead(snap.CurrentID, m) },
		})

		// Share
		a.actionButton(c, p, actionOpts{
			key: "act-share", icon: pickIcon(a.shareCopied == m.ID && m.ID != "", iconCheck, iconShare),
			active:   a.shareCopied == m.ID && m.ID != "",
			tip:      pickText(a.shareCopied == m.ID && m.ID != "", "链接已复制", "分享"),
			disabled: m.ID == "" || isLocalMessage(m.ID),
			busy:     a.shareBusy == m.ID,
			onClick:  func() { a.startShare(snap.CurrentID, m) },
		})

		// Usage / cost breakdown
		a.actionButton(c, p, actionOpts{
			key: "act-usage", icon: iconUsage, tip: "本轮消耗额度",
			active:  a.usageOpenID == m.ID,
			onClick: func() { a.toggleUsage(m) },
		})

		// "N web pages" list button
		if n := webCount(m); n > 0 {
			ui.Box(c).Width(6)
			chip := ui.Row(c).Key("act-web").Height(26).Padding(0, 9).Radius(8).Gap(5).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(fmt.Sprintf("显示 %d 个网页", n)).
				Tooltip("查看引用的网页来源").OnClick(func() { a.openMsgSearchPanel(m) })
			hovered, pressed := chip.Hovered(), chip.Pressed()
			bgT := ui.Transparent
			fgT := p.muted
			if hovered {
				bgT = p.surfaceHov
				fgT = p.text
			}
			bg := chip.AnimateColor("web-bg", bgT, motionHover)
			fg := chip.AnimateColor("web-fg", fgT, motionHover)
			sc := chip.AnimateTo("web-press", pressScale(pressed), motionPress)
			chip.Background(bg).Scale(sc, sc)
			chip.Children(func() {
				ui.Icon(c, iconGlobe).Size(13, 13).TextColor(fg)
				ui.Text(c, fmt.Sprintf("%d 个网页", n)).FontSize(12).FontWeight(520).TextColor(fg)
			})
		}
	})
}

func pickIcon(cond bool, a, b *ui.SVG) *ui.SVG {
	if cond {
		return a
	}
	return b
}

// copyMessage copies the visible answer without internal citation markers
// and shows the check mark for a moment.
func (a *App) copyMessage(m model.Message) {
	text := cleanCopyText(m)
	if m.Role == model.RoleUser {
		text = m.Text()
	}
	if c := a.mdCtx; c != nil {
		c.WriteClipboard(text)
	} else {
		mygo.Clipboard.WriteText(text)
	}
	id := m.ID
	a.copiedID = id
	win := a.win
	time.AfterFunc(1400*time.Millisecond, func() {
		if win != nil && !win.IsDestroyed() {
			win.Update(func() {
				if a.copiedID == id {
					a.copiedID = ""
				}
			})
		}
	})
}

func (a *App) afterMessageChanged() {
	a.redraw()
}

func (a *App) toggleFeedback(sessionID string, m model.Message, kind string) {
	if m.ID == "" || isLocalMessage(m.ID) || m.Feedback == kind {
		return
	}
	a.fbPending[m.ID] = kind
	a.fbAt[m.ID] = time.Now()
	msgID := m.ID
	a.svc.SetFeedback(sessionID, msgID, kind)
	win := a.win
	time.AfterFunc(5*time.Second, func() {
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() {
			if t, ok := a.fbAt[msgID]; ok && time.Since(t) >= 5*time.Second {
				delete(a.fbPending, msgID)
				delete(a.fbAt, msgID)
			}
		})
	})
	a.redraw()
}

func (a *App) startShare(sessionID string, m model.Message) {
	if a.shareBusy != "" || m.ID == "" || isLocalMessage(m.ID) {
		return
	}
	a.shareBusy = m.ID
	msgID := m.ID
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		id, err := a.svc.ShareMessage(ctx, sessionID, msgID)
		win := a.win
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() {
			a.shareBusy = ""
			if err != nil {
				a.showToast("分享失败：" + shortErr(err))
			} else {
				link := "https://chat.deepseek.com/share/" + id
				mygo.Clipboard.WriteText(link)
				a.shareCopied = msgID
				a.showToast("分享链接已复制到剪贴板")
				time.AfterFunc(1800*time.Millisecond, func() {
					if w := a.win; w != nil && !w.IsDestroyed() {
						w.Update(func() {
							if a.shareCopied == msgID {
								a.shareCopied = ""
							}
						})
					}
				})
			}
		})
	}()
}

func shortErr(err error) string {
	switch transport.KindOf(err) {
	case transport.ErrAuth:
		return "登录状态已失效"
	case transport.ErrNetwork:
		return "网络连接失败"
	case transport.ErrTimeout:
		return "请求超时"
	case transport.ErrRateLimit:
		return "请求过于频繁"
	case transport.ErrServer:
		return "服务暂时不可用"
	case transport.ErrProtocol:
		if te, ok := err.(*transport.Error); ok {
			if strings.HasPrefix(te.Detail, "file rejected") {
				return "文件未能解析或未通过审核"
			}
			if te.Code > 0 {
				return fmt.Sprintf("请求被拒绝（%d）", te.Code)
			}
		}
		return "请求被拒绝"
	default:
		return "请稍后重试"
	}
}

// ---- toast ------------------------------------------------------------------

func (a *App) showToast(text string) {
	a.toastMsg = text
	a.toastAt = time.Now()
	a.toastToken++
	tok := a.toastToken
	win := a.win
	time.AfterFunc(2200*time.Millisecond, func() {
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() {
			if a.toastToken == tok {
				a.toastMsg = ""
			}
		})
	})
	a.redraw()
}

func (a *App) toastLayer(c *ui.Context, p palette) {
	box := ui.Box(c).Key("toast").Absolute().Left(0).Right(0).Bottom(104).AlignItems(ui.Center).IgnoreInput(true)
	target := float32(0)
	if a.toastMsg != "" {
		target = 1
	}
	t := box.AnimateTo("toast", target, motionToast)
	if t <= 0.002 {
		return
	}
	box.Opacity(t).Translate(0, (1-t)*8)
	box.Children(func() {
		ui.Row(c).Background(p.surface).Border(1, p.borderStrong).Radius(12).
			Padding(8, 14).Shadow(0, 10, 30, 0, shadowColor(p, 0.4*t)).Children(func() {
			ui.Text(c, a.toastMsg).FontSize(12.5).FontWeight(520).TextColor(p.text).MaxLines(2)
		})
	})
}

// ---- voices -----------------------------------------------------------------

var fallbackVoices = []transport.VoiceInfo{
	{ID: "mira", Name: "贝壳", IsDefault: true},
	{ID: "echo", Name: "白浪"},
	{ID: "stella", Name: "海星"},
	{ID: "tide", Name: "暗潮"},
}

// effectiveVoices returns the server list when loaded, else the built-in
// four names shown in the settings screenshot.
func (a *App) effectiveVoices() []transport.VoiceInfo {
	if len(a.voices) > 0 {
		return a.voices
	}
	return fallbackVoices
}

// selectedVoice returns the preferred voice (or the first/default one).
func (a *App) selectedVoice() transport.VoiceInfo {
	list := a.effectiveVoices()
	want := a.svc.Settings().Voice
	if want != "" {
		for _, v := range list {
			if v.ID == want || v.Name == want {
				return v
			}
		}
	}
	if a.voiceDefaultID != "" {
		for _, v := range list {
			if v.ID == a.voiceDefaultID {
				return v
			}
		}
	}
	for _, v := range list {
		if v.IsDefault {
			return v
		}
	}
	return list[0]
}

// loadVoices fetches the server voice list for the settings dropdown.
func (a *App) loadVoices() {
	if a.voicesLoading || a.voicesLoaded {
		return
	}
	if !a.voicesAt.IsZero() && time.Since(a.voicesAt) < 8*time.Second {
		return
	}
	a.voicesLoading = true
	a.voicesAt = time.Now()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		list, cur, err := a.svc.Voices(ctx)
		win := a.win
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() {
			a.voicesLoading = false
			if err == nil && len(list) > 0 {
				a.voices = list
				a.voicesLoaded = true
				a.voiceDefaultID = cur
			}
		})
	}()
}

// selectVoice persists the chosen voice and syncs it to the server. Like the
// web client, switching voices stops any read-aloud in progress.
func (a *App) selectVoice(v transport.VoiceInfo) {
	a.voiceMenuOpen = false
	a.stopRead()
	a.svc.PatchSettings(func(s *model.Settings) { s.Voice = v.ID })
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = a.svc.SetVoice(ctx, v.ID)
	}()
	a.redraw()
}

// ---- usage breakdown --------------------------------------------------------

func (a *App) toggleUsage(m model.Message) {
	if a.usageOpenID == m.ID {
		a.usageOpenID = ""
	} else {
		a.usageMsg = m.Clone()
		a.usageOpenID = m.ID
		a.usageScroll = ui.ScrollState{}
	}
	a.redraw()
}

func (a *App) closeUsage() {
	if a.usageOpenID != "" {
		a.usageOpenID = ""
		a.redraw()
	}
}

func usageTotal(u *model.UsageBreakdown) string {
	if u == nil || len(u.Cost) == 0 {
		return ""
	}
	parts := make([]string, 0, len(u.Cost))
	for _, c := range u.Cost {
		cur := c.Currency
		switch strings.ToUpper(cur) {
		case "CNY", "RMB":
			cur = "元"
		case "USD":
			cur = "美元"
		}
		v := strings.TrimSpace(c.Value)
		if v == "" {
			continue
		}
		if cur != "" {
			parts = append(parts, v+" "+cur)
		} else {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, "  ")
}

// usageOverlay is the centered "本轮消耗额度" modal over a blurred backdrop.
func (a *App) usageOverlay(c *ui.Context, p palette, snap service.Snapshot) {
	layer := ui.Box(c).Key("usage-layer").Absolute().Left(0).Top(0).Right(0).Bottom(0)
	target := float32(0)
	anim := motionModalOut
	if a.usageOpenID != "" {
		target = 1
		anim = motionModalIn
	}
	t := layer.AnimateTo("usage", target, anim)
	layer.IgnoreInput(a.usageOpenID == "")
	if t <= 0.002 {
		return
	}
	layer.Modal().Center().
		Material(glass.Blur{Radius: 26}).
		Background(ui.RGBA(0, 0, 0, p.scrimA*t)).
		OnClick(func() { a.closeUsage() })
	layer.Children(func() {
		shadowA := float32(0.5)
		if !p.dark {
			shadowA = 0.18
		}
		card := ui.Column(c).Key("usage-card").Width(460).MaxWidthPercent(90).
			Background(p.surface).Border(1, p.borderStrong).Radius(20).
			Padding(22, 22, 18, 22).Gap(12).
			Shadow(0, 24, 64, 0, ui.RGBA(0, 0, 0, shadowA*t)).
			Opacity(clamp01((t - 0.12) / 0.88))
		sc := 0.96 + 0.04*t
		card.Scale(sc, sc)
		card.OnClick(func() {})
		card.Children(func() {
			// Refresh the cached message from the live snapshot when open.
			m := a.usageMsg
			for _, x := range snap.Messages {
				if x.ID == a.usageOpenID {
					m = x
					break
				}
			}
			u := model.ParseUsageBreakdown(m.UsageBreakdown)
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, iconUsage).Size(16, 16).TextColor(p.muted)
				ui.Text(c, "本轮消耗额度").FontSize(14.5).FontWeight(640).TextColor(p.text)
				if u != nil && len(u.Badges) > 0 && strings.TrimSpace(u.Badges[0].Text) != "" {
					ui.Row(c).Height(20).Padding(0, 6).Radius(5).Border(1, p.border).
						AlignItems(ui.Center).Children(func() {
						ui.Text(c, u.Badges[0].Text).FontSize(10.5).FontWeight(520).TextColor(p.muted)
					})
				}
				ui.Spacer(c)
				iconButton(c, p, iconX, 28, "关闭用量", func() { a.closeUsage() })
			})
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			ui.Column(c).FillWidth().Padding(0, 4, 0, 0).Gap(12).Children(func() {
				a.usageBody(c, p, m)
			})
		})
	})
}

func (a *App) usageBody(c *ui.Context, p palette, m model.Message) {
	u := model.ParseUsageBreakdown(m.UsageBreakdown)
	total := usageTotal(u)
	if u != nil && strings.TrimSpace(u.Description) != "" {
		ui.Text(c, u.Description).FontSize(11.5).TextColor(p.muted).LineHeight(1.5)
	}
	if u == nil {
		// Even without the server's cost breakdown, show accumulated tokens
		// so the modal always carries useful data.
		if m.Status == model.StatusStream {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Padding(4, 2).Children(func() {
				for i := 0; i < 3; i++ {
					breathingDot(c, p, 4, 4, time.Duration(i)*150*time.Millisecond, p.muted)
				}
				ui.Text(c, "正在统计本轮用量…").FontSize(12.5).TextColor(p.muted)
			})
		} else if m.AccumulatedTokenUsage > 0 {
			ui.Column(c).FillWidth().Background(p.bg).Border(1, p.border).Radius(14).
				Padding(14, 16).Gap(2).Children(func() {
				ui.Text(c, "累计消耗").FontSize(11.5).TextColor(p.muted)
				ui.Row(c).AlignItems(ui.End).Gap(6).Children(func() {
					ui.Text(c, fmt.Sprintf("%d", m.AccumulatedTokenUsage)).
						FontSize(28).FontWeight(650).TextColor(p.text)
					ui.Text(c, "tokens").FontSize(12).TextColor(p.muted).Padding(0, 0, 5, 0)
				})
			})
			ui.Text(c, "服务端未返回本消息的费用明细（usage_breakdown），已显示累计 token 用量。").
				FontSize(11.5).LineHeight(1.55).TextColor(p.muted)
		} else {
			ui.Column(c).FillWidth().Background(p.bg).Border(1, p.border).Radius(14).
				Padding(14, 16).Gap(4).Children(func() {
				ui.Text(c, "暂无用量数据").FontSize(13).FontWeight(540).TextColor(p.text)
				ui.Text(c, "服务端未返回本消息的 usage_breakdown 与 token 用量。").
					FontSize(11.5).LineHeight(1.55).TextColor(p.muted)
			})
		}
		return
	}
	if total != "" {
		ui.Column(c).FillWidth().Background(p.bg).Border(1, p.border).Radius(14).
			Padding(14, 16).Gap(2).Children(func() {
			ui.Text(c, "合计费用").FontSize(11.5).TextColor(p.muted)
			ui.Text(c, total).FontSize(26).FontWeight(650).TextColor(p.text)
			if m.AccumulatedTokenUsage > 0 {
				ui.Text(c, fmt.Sprintf("累计 %d tokens", m.AccumulatedTokenUsage)).
					FontSize(11.5).TextColor(p.muted)
			}
		})
	} else if m.AccumulatedTokenUsage > 0 {
		ui.Text(c, fmt.Sprintf("累计消耗 %d tokens", m.AccumulatedTokenUsage)).
			FontSize(12.5).TextColor(p.muted)
	}

	// Sections
	ui.Column(c).Gap(12).Children(func() {
		for si, sec := range u.Sections {
			if si > 0 {
				ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			}
			ui.Column(c).Gap(6).Children(func() {
				if strings.TrimSpace(sec.Title) != "" {
					ui.Text(c, sec.Title).FontSize(13).FontWeight(620).TextColor(p.text)
				}
				for _, it := range sec.Items {
					ui.Column(c).Gap(2).Children(func() {
						if strings.TrimSpace(it.Title) != "" {
							ui.Text(c, it.Title).FontSize(12.5).FontWeight(540).TextColor(p.text)
						}
						if strings.TrimSpace(it.Subtitle) != "" {
							ui.Text(c, it.Subtitle).FontSize(11.5).TextColor(p.muted)
						}
						usageKV(c, p, "单价", it.UnitPrice)
						usageKV(c, p, "用量", it.Quantity)
						usageKV(c, p, "金额", it.Cost)
					})
				}
			})
		}
	})
	if u.Footer != nil && strings.TrimSpace(u.Footer.Text) != "" {
		ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		ui.Row(c).AlignItems(ui.Center).Justify(ui.Center).Gap(6).Children(func() {
			ui.Box(c).Size(9, 9).Radius(4.5).Border(1.5, p.muted)
			ui.Text(c, u.Footer.Text).FontSize(11.5).TextColor(p.muted)
		})
	}
}

func usageKV(c *ui.Context, p palette, label, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(12.5).TextColor(p.muted)
		ui.Spacer(c)
		ui.Text(c, value).FontSize(12.5).TextColor(p.text)
	})
}

var _ = strconv.Itoa
