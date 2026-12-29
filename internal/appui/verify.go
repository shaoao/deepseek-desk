package appui

import (
	"context"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"
	"deepmac/internal/transport"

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
	a.verifyGen++
	a.verifyAutoArmed = false
	gen := a.verifyGen
	a.lmu.Unlock()
	a.redraw()
	if web != nil && !web.IsDestroyed() {
		a.prepareVerifyPage(web)
		go a.watchVerifyCompletion(web, gen)
		return
	}
	// The embedded page may not exist yet (created lazily after launch):
	// create it, then mount the verification page once it is ready.
	go func() {
		a.ensureBridgeView()
		for i := 0; i < 60; i++ {
			a.lmu.Lock()
			stillOpen := a.verifyOpen && a.verifyGen == gen
			web := a.loginWeb
			a.lmu.Unlock()
			if !stillOpen {
				return
			}
			if web != nil && !web.IsDestroyed() {
				a.prepareVerifyPage(web)
				go a.watchVerifyCompletion(web, gen)
				a.redraw()
				return
			}
			time.Sleep(120 * time.Millisecond)
		}
	}()
}

// openVerificationFlow picks the lightest way to complete a server refusal:
// when the refusal carried a Shumei challenge, show the same captcha modal
// the web client uses; otherwise fall back to the embedded verification page.
func (a *App) openVerificationFlow(p palette) {
	if ch := a.svc.VerifyChallenge(); ch != nil && ch.Provider == "shumei" && ch.ID != "" {
		a.openCaptcha(ch, p)
		return
	}
	a.openVerify()
}

// maybeAutoOpenVerify opens the verification UI once per new refusal: it
// triggers on the rising edge of snap.VerifyRequired, so a manual close is
// respected until the next refusal arrives. Call from the UI frame builder.
func (a *App) maybeAutoOpenVerify(snap service.Snapshot, p palette) {
	if a.perfMode {
		return
	}
	a.lmu.Lock()
	if !snap.VerifyRequired {
		a.verifyAutoArmed = true
		a.lmu.Unlock()
		return
	}
	if !a.verifyAutoArmed || a.verifyPrompting || a.verifyOpen {
		a.lmu.Unlock()
		return
	}
	a.capMu.Lock()
	capOpen := a.capOpen
	a.capMu.Unlock()
	if capOpen {
		a.lmu.Unlock()
		return
	}
	a.verifyAutoArmed = false
	a.verifyPrompting = true
	a.lmu.Unlock()
	go func() {
		// Short delay lets the error state paint first so the modal does not
		// replace the conversation mid-frame.
		time.Sleep(260 * time.Millisecond)
		need := a.svc.Snapshot().VerifyRequired && !a.verifyOpenState() && !a.perfMode
		a.lmu.Lock()
		a.verifyPrompting = false
		a.lmu.Unlock()
		if !need {
			return
		}
		win := a.win
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() {
			if a.svc.Snapshot().VerifyRequired && !a.verifyOpenState() {
				a.openVerificationFlow(p)
			}
		})
	}()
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
	fromShell := a.leaveBridgeShell(web)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if fromShell {
			// The hidden bridge lives on a tiny shell; the verification pane
			// needs the real signed-in app so captcha widgets can render.
			_, _ = p.EvalContext(ctx, "try { location.assign('https://chat.deepseek.com/'); } catch (e) {}; 'ok'")
			return
		}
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
// finishing the challenge (or the page watcher confirmed it), so the pending
// verification notice is cleared.
func (a *App) closeVerify(done bool) {
	a.lmu.Lock()
	a.verifyOpen = false
	a.verifyGen++
	a.lmu.Unlock()
	if done {
		// A pending refused turn (send / continue / regenerate) resumes by
		// itself once verification passes — the user should not have to press
		// the action button again.
		if a.svc.RetryAfterVerify() {
			a.showToast(T("验证通过，已自动继续生成"))
		} else {
			a.svc.ClearVerify()
			a.showToast(T("验证已完成"))
		}
	}
	// The verification pane needed the full DeepSeek app. Once the user is
	// back in native chat, swap the hidden page back to the tiny shell so its
	// JavaScript heap does not remain parked in the background.
	a.lmu.Lock()
	web := a.loginWeb
	requested := a.loginRequested
	a.lmu.Unlock()
	if web != nil && !web.IsDestroyed() && !requested && a.svc.Snapshot().Auth.Status == model.AuthAuthenticated {
		go func() {
			if a.beginBridgeShell(web) {
				a.waitBridgeShell(web)
			}
		}()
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

	ui.Column(c).Key("verify-pane").Fill().Background(pickColor(p.paper, ui.Transparent, p.bg)).Transition(ui.ElementTransition{
		Animation: &motionPage, Enter: &ui.Motion{Y: 6, Opacity: 0},
		Exit: &ui.Motion{Opacity: 0, Scale: 0.985}, ExitDuration: motionPageOut.Duration,
		Position: true, Size: true,
	}).Children(func() {
		// Native drag strip; traffic lights sit over its left portion.
		ui.Row(c).Height(46).FillWidth().DragWindow().AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.hairline).
			Padding(0, 12, 0, 78).Gap(8).Children(func() {
			appIcon(c, iconAlert, 15, p.warn)
			ui.Column(c).Gap(1).Children(func() {
				ui.Text(c, T("安全验证")).FontSize(13).FontWeight(600).TextColor(p.text)
				ui.Text(c, T("服务端拒绝了上一条请求，需要完成安全验证")).FontSize(11).TextColor(p.muted)
			})
			ui.Spacer(c)
			iconButton(c, p, iconGlobe, 28, T("在浏览器中打开验证页"), func() {
				c.OpenURL("https://chat.deepseek.com/")
			})
			iconButton(c, p, iconRetry, 28, T("重新加载验证页"), func() {
				a.reloadVerifyPage()
			})
			softButton(c, p, T("返回聊天"), false, func() {
				a.closeVerify(false)
			})
			softButton(c, p, T("我已完成验证"), true, func() {
				a.closeVerify(true)
			})
		})

		ui.Row(c).FillWidth().Padding(10, 16, 10, 16).Gap(8).AlignItems(ui.Center).Children(func() {
			appIcon(c, iconInfo, 14, p.muted)
			ui.Text(c, T("请在下方页面按提示完成安全验证（滑块、点选或人机校验）。验证通过后会自动返回对话并继续刚才的请求；也可手动点击「我已完成验证」或「返回聊天」。若页面无法显示，可点击右上角地球图标在浏览器中打开验证。")).
				FontSize(12).LineHeight(1.5).TextColor(p.muted).Grow(1)
		})

		if !ready {
			ui.Column(c).Grow(1).FillWidth().Center().Gap(12).Children(func() {
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					breathingDot(c, p, 5, 5, 0, p.muted)
					breathingDot(c, p, 5, 5, 150*time.Millisecond, p.muted)
					breathingDot(c, p, 5, 5, 300*time.Millisecond, p.muted)
				})
				ui.Text(c, T("正在打开验证页面…")).FontSize(13).TextColor(p.muted)
				ui.Text(c, T("若长时间没有显示，请点击右上角重新加载，或稍后重试。")).FontSize(11.5).TextColor(p.faint)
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

// verifyWatchJS reports whether a captcha / risk-control challenge is on the
// page. The state lives on window.__deepmacVerifyWatch so a short disappearance
// (a re-rendered widget, an animation swap) does not count as progress.
const verifyWatchJS = `(function () {
  try {
    var w = window.__deepmacVerifyWatch || (window.__deepmacVerifyWatch = { seen: false, goneSince: 0 });
    var sels = [
      'iframe[src*="captcha" i]', 'iframe[src*="geetest" i]', 'iframe[src*="hcaptcha" i]', 'iframe[src*="challenge" i]',
      'iframe[src*="fengkongcloud" i]', '[id^="sm-captcha"]', '[class*="shumei" i]',
      '[id*="captcha" i]', '[class*="captcha" i]', '[class*="geetest" i]', '[id*="geetest" i]',
      '[class*="slider-verify" i]', '[class*="verify-slider" i]', '[class*="drag-verify" i]', '[class*="captcha-verify" i]'
    ];
    var visible = function (el) {
      if (!el) return false;
      var r = el.getBoundingClientRect();
      if (r.width < 20 || r.height < 20) return false;
      var cs = getComputedStyle(el);
      return cs.visibility !== 'hidden' && cs.display !== 'none' && parseFloat(cs.opacity || '1') > 0.05;
    };
    var hit = function () {
      for (var i = 0; i < sels.length; i++) {
        try { var list = document.querySelectorAll(sels[i]); for (var j = 0; j < list.length; j++) { if (visible(list[j])) return true; } } catch (e) {}
      }
      var re = /安全验证|人机验证|滑块验证|请完成验证|拖动滑块|向右滑动|滑动验证|点击完成验证|依次点击|按顺序点击/;
      var nodes = document.querySelectorAll('div,dialog,section');
      var limit = Math.min(nodes.length, 600);
      for (var k = 0; k < limit; k++) {
        var el = nodes[k];
        if (el.children.length > 8) continue;
        var t = (el.textContent || '').trim();
        if (!t || t.length > 80 || !re.test(t)) continue;
        var cs = getComputedStyle(el);
        if (cs.position !== 'fixed' && cs.position !== 'absolute') continue;
        if (visible(el) && el.getBoundingClientRect().width > 80 && el.getBoundingClientRect().height > 40) return true;
      }
      return false;
    };
    var active = hit();
    var now = Date.now();
    if (active) { w.seen = true; w.goneSince = 0; return { seen: true, active: true }; }
    if (w.seen) {
      if (!w.goneSince) w.goneSince = now;
      return { seen: true, active: false, goneMs: now - w.goneSince };
    }
    return { seen: false, active: false };
  } catch (e) { return { seen: false, active: false }; }
})()`

// watchVerifyCompletion auto-closes the verification pane once the page-side
// challenge widget disappears and a lightweight request through the same
// logged-in page is accepted again. Only then is the verification counted as
// passed; a dismissed challenge that still blocks the API keeps the pane open.
func (a *App) watchVerifyCompletion(web *mygo.WebView, gen int) {
	seen := false
	started := time.Now()
	var goneAt time.Time
	var lastActive time.Time
	lastProbe := time.Time{}
	for {
		time.Sleep(900 * time.Millisecond)
		a.lmu.Lock()
		open := a.verifyOpen && a.verifyGen == gen
		a.lmu.Unlock()
		if !open || web == nil || web.IsDestroyed() {
			return
		}
		page := web.Page()
		if page == nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		raw, err := page.EvalContext(ctx, verifyWatchJS)
		cancel()
		if err != nil {
			continue
		}
		active, stateSeen := false, false
		goneMs := 0.0
		if m, ok := raw.(map[string]any); ok {
			active, _ = m["active"].(bool)
			stateSeen, _ = m["seen"].(bool)
			goneMs, _ = m["goneMs"].(float64)
		}
		if active {
			seen, goneAt = true, time.Time{}
			lastActive = time.Now()
			continue
		}
		if stateSeen {
			seen = true
		}
		if !seen {
			// No challenge widget was detected on the page (for example it
			// renders inside a closed shadow root). After letting the page
			// settle, still probe: every rejection is re-checked by the
			// server, so a page that is still blocked keeps the pane open.
			if time.Since(started) < 3500*time.Millisecond || (!lastActive.IsZero() && time.Since(lastActive) < 900*time.Millisecond) {
				continue
			}
		} else {
			if goneAt.IsZero() {
				goneAt = time.Now().Add(-time.Duration(goneMs) * time.Millisecond)
			}
			// Let a swapped or re-rendered challenge settle before probing.
			if time.Since(goneAt) < 900*time.Millisecond {
				continue
			}
		}
		if !lastProbe.IsZero() && time.Since(lastProbe) < 2200*time.Millisecond {
			continue
		}
		lastProbe = time.Now()
		pctx, pcancel := context.WithTimeout(context.Background(), 6*time.Second)
		_, perr := a.bridge.CurrentUser(pctx)
		pcancel()
		if perr == nil {
			// The server accepts requests from this page again: the captcha
			// is cleared. Close the pane on the UI thread.
			if win := a.win; win != nil && !win.IsDestroyed() {
				win.Update(func() {
					a.lmu.Lock()
					still := a.verifyOpen && a.verifyGen == gen
					a.lmu.Unlock()
					if still {
						a.closeVerify(true)
					}
				})
			}
			return
		}
		if transport.IsVerify(perr) {
			// Dismissed without passing (or a new challenge is coming): arm
			// the watcher again from a clean state.
			seen, goneAt = false, time.Time{}
			started = time.Now()
			ctx2, cancel2 := context.WithTimeout(context.Background(), time.Second)
			_, _ = page.EvalContext(ctx2, "try { window.__deepmacVerifyWatch = null; } catch (e) {}; 'ok'")
			cancel2()
		}
	}
}
