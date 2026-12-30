package appui

import (
	"context"
	"fmt"
	"math"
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

// isServerBackedID reports whether id names a message the server actually
// stores. Local placeholders (local-…) and locally synthesised version
// snapshots (id:vN, id:old) exist only on this device, so actions that call
// the server with the message id cannot target them.
func isServerBackedID(id string) bool {
	return id != "" && !isLocalMessage(id) && !strings.Contains(id, ":")
}

// spinFrames drive the busy spinner on action buttons.
var spinFrames = []ui.Keyframe{
	{At: 0, Value: 0},
	{At: 900 * time.Millisecond, Value: 1},
}

func spinner(c *ui.Context, p palette, size float32) ui.Element {
	box := ui.Box(c).Size(size, size).Center()
	box.Children(func() {
		ic := appIcon(c, iconRetry, size, p.muted)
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
	key        string
	icon       *iconDef
	activeIcon *iconDef // filled icon shown while active
	iconSize   float32  // optional glyph size override (0 uses 13)
	tip        string
	active     bool
	accent     bool // active state uses the theme color fill instead of gray
	disabled   bool
	busy       bool
	bars       bool
	onClick    func()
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
		if o.accent {
			bgTarget = ui.Transparent
			fgTarget = p.accent
		}
	}
	if hovered && !o.disabled {
		if !(o.active && o.accent) {
			bgTarget = p.surfaceHov
			fgTarget = p.text
		}
	}
	if o.disabled {
		fgTarget = p.faint
	}
	bg := btn.AnimateColor("abg", bgTarget, motionHover)
	sc := btn.AnimateTo("apress", pressScale(pressed && !o.disabled), motionPress)
	btn.Background(bg).Scale(sc, sc).Opacity(pickF(o.disabled && !o.active, 0.45, 1))
	if p.paper && !o.disabled {
		seed := handSeed(o.key)
		if o.active {
			handOutline(btn, p, 14, seed, handLineAccent)
		} else if hovered {
			// A lightly sketched circle around the hovered action icon.
			handOutline(btn, p, 14, seed, handLineSoft)
		}
	}
	if !o.disabled {
		btn.Tooltip(o.tip)
	}
	btn.Children(func() {
		switch {
		case o.bars:
			equalizer(c, p, 13)
		case o.busy:
			spinner(c, p, 13)
		default:
			icon := o.icon
			if o.active && o.activeIcon != nil {
				icon = o.activeIcon
			}
			sz := o.iconSize
			if sz <= 0 {
				sz = 13
			}
			appIcon(c, icon, sz, fgTarget)
		}
	})
	return btn
}

// renderActions draws the action row for the live answer. It is kept for the
// compact mini window, which does not page through older versions.
func (a *App) renderActions(c *ui.Context, p palette, snap service.Snapshot, m model.Message, sel, total int) {
	a.renderActionsFor(c, p, snap, m, m, sel, total)
}

// renderActionsFor draws the per-answer action row for the version currently
// shown: the version pager (when the answer was regenerated), copy,
// regenerate, like, dislike, read aloud, share, usage cost and the "N web
// pages" button. live carries the current answer identity used by the pager
// and regenerate; view is the version on screen (equal to live on the newest
// page, or an earlier version when paging back). Older versions keep every
// action; server-backed ones are enabled whenever the version carries a real
// server message id (history siblings do) and disabled for local snapshots.
// 继续生成 lives in the problem banner above, not here.
func (a *App) renderActionsFor(c *ui.Context, p palette, snap service.Snapshot, live, view model.Message, sel, total int) {
	const barH = float32(30)
	// Shift the row left by the icon button's inner inset ((28-13)/2) so the
	// first icon's glyph lines up with the answer text above it.
	ui.Row(c).Key("actions:"+view.ID).Height(barH).FillWidth().AlignItems(ui.Center).Gap(2).
		Margin(0, 0, 0, -8).Children(func() {
		a.answerPager(c, p, live.ID, sel, total)
		// Copy
		copied := a.copiedID == view.ID && view.ID != ""
		a.actionButton(c, p, actionOpts{
			key: "act-copy", icon: pickIcon(copied, iconCheck, iconCopy), active: copied, tip: pickText(copied, T("已复制"), T("复制")),
			onClick: func() { a.copyMessage(view) },
		})

		// Regenerate always creates a new branch under the live answer.
		canRegen := live.ID != "" && isServerBackedID(live.ID) && !live.BanRegenerate && !snap.Streaming
		a.actionButton(c, p, actionOpts{
			key: "act-regen", icon: iconRetry, tip: T("重新生成"), disabled: !canRegen,
			onClick: func() {
				if a.svc.Regenerate(snap.CurrentID, live.ID) {
					a.afterMessageChanged()
				}
			},
		})

		// Like / Dislike with pending state.
		pending, hasPending := a.fbPending[view.ID]
		if hasPending && view.Feedback == pending {
			delete(a.fbPending, view.ID)
			delete(a.fbAt, view.ID)
			hasPending = false
		}
		canFb := isServerBackedID(view.ID)
		likeBusy := hasPending && pending == model.FeedbackLike
		dislikeBusy := hasPending && pending == model.FeedbackDislike
		a.actionButton(c, p, actionOpts{
			key: "act-like", icon: iconThumbUp, activeIcon: iconThumbUpFill, tip: T("喜欢"),
			active: view.Feedback == model.FeedbackLike, accent: true,
			disabled: !canFb, busy: likeBusy,
			onClick: func() { a.toggleFeedback(snap.CurrentID, view, model.FeedbackLike) },
		})
		a.actionButton(c, p, actionOpts{
			key: "act-dislike", icon: iconThumbDown, activeIcon: iconThumbDownFill, tip: T("不喜欢"),
			active: view.Feedback == model.FeedbackDislike, accent: true,
			disabled: !canFb, busy: dislikeBusy,
			onClick: func() { a.toggleFeedback(snap.CurrentID, view, model.FeedbackDislike) },
		})

		// Read aloud: equalizer bars replace the speaker while speaking.
		speaking := a.isSpeaking(view.ID)
		canRead := isServerBackedID(view.ID) && view.Status != model.StatusStream
		a.actionButton(c, p, actionOpts{
			key: "act-read", icon: iconVolume,
			tip:      pickText(speaking, T("停止朗读"), a.shortcutTip(T("朗读"), "read_latest")),
			iconSize: 15,
			active:   speaking, bars: speaking,
			disabled: !canRead,
			onClick:  func() { a.toggleRead(snap.CurrentID, view) },
		})

		// Share
		canShare := isServerBackedID(view.ID)
		a.actionButton(c, p, actionOpts{
			key: "act-share", icon: pickIcon(a.shareCopied == view.ID && canShare, iconCheck, iconShare),
			active:   a.shareCopied == view.ID && canShare,
			tip:      pickText(a.shareCopied == view.ID && canShare, T("链接已复制"), T("分享")),
			disabled: !canShare,
			busy:     a.shareBusy == view.ID,
			onClick:  func() { a.startShare(snap.CurrentID, view) },
		})

		// Usage / cost breakdown
		a.actionButton(c, p, actionOpts{
			key: "act-usage", icon: iconUsage, tip: T("本轮消耗额度"),
			active:  a.usageOpenID == view.ID,
			onClick: func() { a.toggleUsage(view) },
		})

		// "N web pages" list button
		if n := webCount(view); n > 0 {
			ui.Box(c).Width(6)
			chip := ui.Row(c).Key("act-web").Height(26).Padding(0, 9).Radius(8).Gap(5).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(fmt.Sprintf(T("显示 %d 个网页"), n)).
				Tooltip(T("查看引用的网页来源")).OnClick(func() { a.openMsgSearchPanel(view) })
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
				appIcon(c, iconGlobe, 13, fg)
				ui.Text(c, fmt.Sprintf(T("%d 个网页"), n)).FontSize(12).FontWeight(520).TextColor(fg)
			})
		}
	})
}

func pickIcon(cond bool, a, b *iconDef) *iconDef {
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
		text = model.StripToneBlocks(m.Text())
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
	if !isServerBackedID(m.ID) || m.Feedback == kind {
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
	if a.shareBusy != "" || !isServerBackedID(m.ID) {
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
				a.showToast(T("分享失败：") + shortErr(err))
			} else {
				link := "https://chat.deepseek.com/share/" + id
				mygo.Clipboard.WriteText(link)
				a.shareCopied = msgID
				a.showToast(T("分享链接已复制到剪贴板"))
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
		return T("登录状态已失效")
	case transport.ErrNetwork:
		return T("网络连接失败")
	case transport.ErrTimeout:
		return T("请求超时")
	case transport.ErrRateLimit:
		return T("请求过于频繁")
	case transport.ErrServer:
		return T("服务暂时不可用")
	case transport.ErrProtocol:
		if te, ok := err.(*transport.Error); ok {
			if strings.HasPrefix(te.Detail, "file rejected") {
				return T("文件未能解析或未通过审核")
			}
			if te.Code > 0 {
				return fmt.Sprintf(T("请求被拒绝（%d）"), te.Code)
			}
		}
		return T("请求被拒绝")
	default:
		return T("请稍后重试")
	}
}

// ---- toast ------------------------------------------------------------------

func (a *App) showToast(text string) {
	a.showToastFor(text, 2200*time.Millisecond)
}

func (a *App) showToastFor(text string, dur time.Duration) {
	a.toastMsg = text
	a.toastAt = time.Now()
	a.toastToken++
	tok := a.toastToken
	win := a.win
	time.AfterFunc(dur, func() {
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
		row := ui.Row(c).Radius(12).Padding(9, 16).
			Shadow(0, 10, 30, 0, shadowColor(p, 0.4*t))
		if p.paper {
			row.Background(p.noteButter)
			handOutline(row, p, 11, 0x7057, handLineNormal)
		} else {
			row.Background(p.surface).Border(1, p.borderStrong)
		}
		row.Children(func() {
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
			cur = T("元")
		case "USD":
			cur = T("美元")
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
	layer.Modal().Center()
	if !p.paper {
		layer.Material(glass.Blur{Radius: 26})
	}
	layer.Background(scrimColorA(p, p.scrimA*t)).
		OnClick(func() { a.closeUsage() })
	layer.Children(func() {
		shadowA := float32(0.5)
		if !p.dark {
			shadowA = 0.18
		}
		card := ui.Column(c).Key("usage-card").Width(460).MaxWidthPercent(90).
			Background(p.surface).Radius(20).
			Padding(22, 22, 18, 22).Gap(12).
			Shadow(0, 24, 64, 0, ui.RGBA(0, 0, 0, shadowA*t)).
			Opacity(clamp01((t - 0.12) / 0.88))
		if p.paper {
			handOutline(card, p, 18, 0xA5E, handLineStrong)
		} else {
			card.Border(1, p.borderStrong)
		}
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
			u := usageBreakdownFor(m, snap)
			total := usageTotal(u)
			title := T("本轮消耗额度")
			if u != nil && strings.TrimSpace(u.Title) != "" {
				title = u.Title
			}
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, title).FontSize(15.5).FontWeight(650).TextColor(p.text)
				ui.Spacer(c)
				if total != "" {
					ui.Text(c, total).FontSize(20).FontWeight(670).TextColor(p.text)
				}
				iconButton(c, p, iconX, 28, T("关闭用量"), func() { a.closeUsage() })
			})
			desc := ""
			if u != nil {
				desc = strings.TrimSpace(u.Description)
			}
			totalTokens := usageTokenTotal(u)
			if desc != "" || totalTokens > 0 {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					if desc != "" {
						ui.Text(c, desc).FontSize(11.5).TextColor(p.muted).LineHeight(1.5)
					}
					ui.Spacer(c)
					if totalTokens > 0 {
						ui.Text(c, T("共 ")+formatUsageThousands(totalTokens)+".00 tokens").
							FontSize(11.5).FontWeight(500).TextColor(p.muted)
					}
				})
			}
			if p.paper {
				handRule(c, p, 0xA5D)
			} else {
				ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			}
			ui.Column(c).FillWidth().Padding(0, 2, 0, 0).Gap(14).Children(func() {
				a.usageBody(c, p, m, snap)
			})
		})
	})
}

// usageBreakdownFor prefers the server-provided usage_breakdown and falls back
// to a local estimate computed from the turn's input/output token counts and
// DeepSeek's published pricing (including the off-peak discount window).
func usageBreakdownFor(m model.Message, snap service.Snapshot) *model.UsageBreakdown {
	if u := model.ParseUsageBreakdown(m.UsageBreakdown); u != nil {
		return u
	}
	return localUsageBreakdown(m, snap)
}

func isOffPeakTime(t time.Time) bool {
	mins := t.Hour()*60 + t.Minute()
	return mins >= 30 && mins < 8*60+30
}

func formatUsageThousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	pre := len(s) % 3
	if pre > 0 {
		b.WriteString(s[:pre])
		if len(s) > pre {
			b.WriteByte(',')
		}
	}
	for i := pre; i < len(s); i += 3 {
		if i > pre {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func formatUsageMoney(v float64) string {
	return strconv.FormatFloat(v, 'f', 6, 64)
}

// withTwoDecimals appends ".00" to an integer number at the start of s, so
// token counts and unit prices read as "1,212.00 tokens" / "2.00 元 / 百万 tokens".
// Values that already carry a decimal part (costs) are left untouched.
func withTwoDecimals(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return s
	}
	start := -1
	end := -1
	hasDot := false
	for i, r := range trimmed {
		if r >= '0' && r <= '9' {
			if start < 0 {
				start = i
			}
			end = i + 1
		} else if start >= 0 && (r == ',' || r == '.') {
			if r == '.' {
				hasDot = true
			}
			end = i + 1
		} else if start >= 0 {
			break
		}
	}
	if start < 0 || hasDot {
		return s
	}
	return trimmed[:end] + ".00" + trimmed[end:]
}

// parseUsageTokens extracts the numeric token count from a usage quantity
// string such as "3,968 tokens" or "72.00 tokens".
func parseUsageTokens(s string) int64 {
	trimmed := strings.TrimSpace(s)
	var b strings.Builder
	started := false
	for _, r := range trimmed {
		if (r >= '0' && r <= '9') || (started && (r == ',' || r == '.')) {
			if r != ',' {
				b.WriteRune(r)
			}
			started = true
		} else if started {
			break
		}
	}
	if b.Len() == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(b.String(), 64)
	if err != nil || v < 0 {
		return 0
	}
	return int64(math.Round(v))
}

// usageTokenTotal sums every item quantity in a usage breakdown. This is the
// total shown in the stats row so both views always agree.
func usageTokenTotal(u *model.UsageBreakdown) int64 {
	if u == nil {
		return 0
	}
	total, _, _ := model.UsageSummary(u)
	return total
}

func localUsageBreakdown(m model.Message, snap service.Snapshot) *model.UsageBreakdown {
	var parent *model.Message
	found := false
	for i := range snap.Messages {
		x := &snap.Messages[i]
		if x.ID == m.ParentID && x.Role == model.RoleUser {
			parent, found = x, true
			break
		}
	}
	if !found {
		for i := range snap.Messages {
			if snap.Messages[i].ID == m.ID {
				for j := i - 1; j >= 0; j-- {
					if snap.Messages[j].Role == model.RoleUser {
						parent, found = &snap.Messages[j], true
						break
					}
				}
				break
			}
		}
	}
	inTokens, outTokens := model.TurnTokenCounts(&m, parent)
	if inTokens == 0 && outTokens == 0 {
		return nil
	}
	when := time.Now()
	if m.CreatedAt > 0 {
		when = time.UnixMilli(m.CreatedAt)
	}
	inPrice, outPrice := 2.0, 8.0
	period := T("标准时段")
	if isOffPeakTime(when) {
		inPrice, outPrice = 1.0, 4.0
		period = T("空闲时段")
	}
	u := &model.UsageBreakdown{
		Title:       T("本轮消耗额度"),
		Description: T("按「") + period + T("」价格计算"),
		Badges:      []model.UsageBadge{{Text: T("本地估算"), Style: "secondary"}},
	}
	total := 0.0
	addSection := func(title string, tokens int64, price float64) {
		if tokens <= 0 {
			return
		}
		cost := float64(tokens) * price / 1e6
		total += cost
		u.Sections = append(u.Sections, model.UsageSection{
			Title: title,
			Items: []model.UsageItem{{
				UnitPrice: fmt.Sprintf(T("%s 元 / 百万 tokens"), strconv.FormatFloat(price, 'f', 0, 64)),
				Quantity:  formatUsageThousands(tokens) + " tokens",
				Cost:      formatUsageMoney(cost) + T(" 元"),
			}},
		})
	}
	addSection(T("输入 缓存未命中"), inTokens, inPrice)
	addSection(T("输出"), outTokens, outPrice)
	u.Cost = []model.UsageCost{{Value: formatUsageMoney(total), Currency: T("元")}}
	u.Footer = &model.UsageFooter{Text: T("本地按 Token 用量估算，实际以 DeepSeek 官方账单为准")}
	return u
}

func (a *App) usageBody(c *ui.Context, p palette, m model.Message, snap service.Snapshot) {
	u := usageBreakdownFor(m, snap)
	if u == nil {
		if m.Status == model.StatusStream {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Padding(4, 2).Children(func() {
				for i := 0; i < 3; i++ {
					breathingDot(c, p, 4, 4, time.Duration(i)*150*time.Millisecond, p.muted)
				}
				ui.Text(c, T("正在统计本轮用量…")).FontSize(12.5).TextColor(p.muted)
			})
		} else {
			empty := ui.Column(c).FillWidth().Background(p.bg).Radius(14).Padding(14, 16).Gap(4)
			if p.paper {
				handOutline(empty, p, 14, 0xA5F, handLineNormal)
			} else {
				empty.Border(1, p.border)
			}
			empty.Children(func() {
				ui.Text(c, T("暂无用量数据")).FontSize(13).FontWeight(540).TextColor(p.text)
				ui.Text(c, T("该消息没有可用的 token 用量或费用明细。")).
					FontSize(11.5).LineHeight(1.55).TextColor(p.muted)
			})
		}
		return
	}
	// Top-level notices (if the server sends them).
	for _, n := range u.Notices {
		usageNoticeRow(c, p, n)
	}
	// Sections: each item is a compact 3-column metric row.
	for si, sec := range u.Sections {
		if si > 0 {
			if p.paper {
				handRule(c, p, 0xA5C+uint32(si))
			} else {
				ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			}
		}
		secTitle := strings.TrimSpace(sec.Title)
		single := len(sec.Items) == 1 && secTitle != ""
		ui.Column(c).Gap(8).Children(func() {
			if secTitle != "" && !single {
				ui.Text(c, secTitle).FontSize(11.5).FontWeight(600).TextColor(p.faint)
			}
			for _, it := range sec.Items {
				ui.Column(c).Gap(5).Children(func() {
					itTitle := strings.TrimSpace(it.Title)
					if single {
						if itTitle == "" {
							itTitle = secTitle
						}
					}
					if itTitle != "" {
						ui.Text(c, itTitle).FontSize(13).FontWeight(580).TextColor(p.text)
					}
					if strings.TrimSpace(it.Subtitle) != "" {
						ui.Text(c, it.Subtitle).FontSize(11.5).TextColor(p.muted)
					}
					ui.Row(c).AlignItems(ui.Start).Gap(12).Padding(0, 0, 2, 0).Children(func() {
						usageMetric(c, p, T("单价"), withTwoDecimals(it.UnitPrice))
						usageMetric(c, p, T("用量"), withTwoDecimals(it.Quantity))
						usageMetric(c, p, T("金额"), it.Cost)
					})
					for _, n := range it.Notices {
						usageNoticeRow(c, p, n)
					}
				})
			}
			for _, n := range sec.Notices {
				usageNoticeRow(c, p, n)
			}
		})
	}
	if u.Footer != nil && strings.TrimSpace(u.Footer.Text) != "" {
		ui.Text(c, u.Footer.Text).FontSize(11).TextColor(p.faint).AlignSelf(ui.Center)
	}
}

func usageMetric(c *ui.Context, p palette, label, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	ui.Column(c).Grow(1).Basis(0).Gap(2).Clip().Children(func() {
		ui.Text(c, label).FontSize(10.5).TextColor(p.faint)
		ui.Text(c, value).FontSize(12).FontWeight(500).TextColor(p.text).
			LineHeight(1.4).Selectable()
	})
}

func usageNoticeRow(c *ui.Context, p palette, n model.UsageNotice) {
	if len(n.Segments) == 0 {
		return
	}
	var b strings.Builder
	for _, s := range n.Segments {
		b.WriteString(s.Text)
	}
	if strings.TrimSpace(b.String()) == "" {
		return
	}
	ui.Text(c, b.String()).FontSize(11.5).LineHeight(1.55).TextColor(p.muted)
}

var _ = strconv.Itoa
