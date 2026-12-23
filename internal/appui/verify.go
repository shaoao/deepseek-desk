package appui

import (
	"context"
	"time"

	"deepmac/internal/service"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// openVerify switches the main window to the in-app safety verification pane.
// The pane mounts the same embedded, already signed-in DeepSeek page used by
// the bridge, so a captcha or risk-control challenge can be completed right
// inside the app instead of in an external browser.
func (a *App) openVerify() {
	a.lmu.Lock()
	web := a.loginWeb
	a.verifyOpen = true
	a.lmu.Unlock()
	a.redraw()
	if web != nil && !web.IsDestroyed() {
		a.prepareVerifyPage(web)
	}
}

// verifyOpenState reads the verification pane flag under the bridge lock.
func (a *App) verifyOpenState() bool {
	a.lmu.Lock()
	defer a.lmu.Unlock()
	return a.verifyOpen
}

// prepareVerifyPage keeps the embedded page on the signed-in app so any
// challenge overlay is reachable. An existing app page is left untouched so
// the SPA keeps its own verification state; only a sign-in page is redirected
// back to the chat root.
func (a *App) prepareVerifyPage(web *mygo.WebView) {
	if web == nil || web.IsDestroyed() {
		return
	}
	p := web.Page()
	if p == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = p.EvalContext(ctx, "try { if (location.pathname.startsWith('/sign_in') || location.pathname.startsWith('/sign_up')) location.assign('https://chat.deepseek.com/'); } catch (e) {}; 'ok'")
	}()
}

// reloadVerifyPage reloads the embedded page inside the verification pane.
func (a *App) reloadVerifyPage() {
	a.lmu.Lock()
	web := a.loginWeb
	a.lmu.Unlock()
	if web == nil || web.IsDestroyed() {
		go a.ensureBridgeView()
		return
	}
	p := web.Page()
	if p == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = p.EvalContext(ctx, "try { location.reload(); } catch (e) {}; 'ok'")
		a.redraw()
	}()
}

// closeVerify leaves the verification pane. done=true means the user reports
// finishing the challenge, so the pending verification notice is cleared.
func (a *App) closeVerify(done bool) {
	a.lmu.Lock()
	a.verifyOpen = false
	a.lmu.Unlock()
	if done {
		a.svc.ClearVerify()
		a.showToast("已完成验证，可以重新发送刚才的消息")
	}
	a.redraw()
}

// verifyPane is the full-window safety verification screen: a slim draggable
// header with actions, a short plain-language explanation, and the embedded
// page filling the rest of the window.
func (a *App) verifyPane(c *ui.Context, p palette, _ service.Snapshot) {
	a.lmu.Lock()
	web := a.loginWeb
	ready := web != nil && !web.IsDestroyed()
	a.lmu.Unlock()

	ui.Column(c).Key("verify-pane").Fill().Background(p.bg).Transition(ui.ElementTransition{
		Animation: &motionPage, Enter: &ui.Motion{Y: 6, Opacity: 0},
		Exit: &ui.Motion{Opacity: 0, Scale: 0.985}, ExitDuration: motionPageOut.Duration,
		Position: true, Size: true,
	}).Children(func() {
		// Native drag strip; traffic lights sit over its left portion.
		ui.Row(c).Height(46).FillWidth().DragWindow().AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.hairline).
			Padding(0, 12, 0, 78).Gap(8).Children(func() {
			ui.Icon(c, iconAlert).Size(15, 15).TextColor(p.warn)
			ui.Column(c).Gap(1).Children(func() {
				ui.Text(c, "安全验证").FontSize(13).FontWeight(600).TextColor(p.text)
				ui.Text(c, "服务端拒绝了上一条回答，可能触发了验证码").FontSize(11).TextColor(p.muted)
			})
			ui.Spacer(c)
			iconButton(c, p, iconRetry, 28, "重新加载验证页", func() {
				a.reloadVerifyPage()
			})
			softButton(c, p, "返回聊天", false, func() {
				a.closeVerify(false)
			})
			softButton(c, p, "我已完成验证", true, func() {
				a.closeVerify(true)
			})
		})

		ui.Row(c).FillWidth().Padding(10, 16, 10, 16).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconInfo).Size(14, 14).TextColor(p.muted)
			ui.Text(c, "请在下方页面按提示完成验证（如滑块、点选或人机校验）。完成后点击右上角「我已完成验证」，再回到对话重新发送即可。").
				FontSize(12).LineHeight(1.5).TextColor(p.muted).Grow(1)
		})

		if !ready {
			ui.Column(c).Grow(1).FillWidth().Center().Gap(12).Children(func() {
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					breathingDot(c, p, 5, 5, 0, p.muted)
					breathingDot(c, p, 5, 5, 150*time.Millisecond, p.muted)
					breathingDot(c, p, 5, 5, 300*time.Millisecond, p.muted)
				})
				ui.Text(c, "正在打开验证页面…").FontSize(13).TextColor(p.muted)
				ui.Text(c, "若长时间没有显示，请点击右上角重新加载，或稍后重试。").FontSize(11.5).TextColor(p.faint)
			})
			return
		}

		ui.Column(c).Key("verify-web-wrap").Grow(1).FillWidth().Padding(0, 14, 14, 14).Children(func() {
			ui.Column(c).Key("verify-web").Grow(1).FillWidth().Background(p.surface).
				Border(1, p.border).Radius(16).Clip().Transition(ui.ElementTransition{
				Animation: &motionStream, Enter: &ui.Motion{Opacity: 0},
				Position: true, Size: true,
			}).Children(func() {
				ui.WebView(c, web).Fill()
			})
		})
	})
}

// OpenVerifyDev opens the verification pane at launch (dev preview flag).
func (a *App) OpenVerifyDev() {
	if !a.verifyOpenState() {
		a.openVerify()
	}
}
