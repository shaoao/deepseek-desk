package appui

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/transport"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	loginPageURL = "https://chat.deepseek.com/sign_in"
	chatOrigin   = "https://chat.deepseek.com"
)

type probeResult int

const (
	probeOK probeResult = iota
	probeAuthErr
	probeNet
)

// loginView renders the separate WebKit window. It contains only the web view
// and the native traffic lights over it — no toolbar, no fake browser chrome.
func (a *App) loginView(c *ui.Context) {
	a.lmu.Lock()
	web := a.loginWeb
	a.lmu.Unlock()
	bg := ui.Hex("#0c0c0e")
	if web == nil {
		ui.Column(c).Fill().Background(bg).Center().Children(func() {
			ui.Text(c, "正在打开 DeepSeek 登录页…").FontSize(13).TextColor(ui.Hex("#8e8e96"))
		})
		return
	}
	ui.Column(c).Fill().Background(bg).Children(func() {
		ui.WebView(c, web).Fill()
	})
}

// createBridgeWindow builds the hidden (or visible) login/bridge window once.
// The WebKit view uses the persistent "deepseek" session so cookies and
// localStorage survive app and machine restarts without Go ever seeing them.
func (a *App) createBridgeWindow(hidden bool) (*mygo.Window, *mygo.WebView) {
	a.createMu.Lock()
	defer a.createMu.Unlock()

	a.lmu.Lock()
	if a.loginWin != nil && !a.loginWin.IsDestroyed() {
		w, web := a.loginWin, a.loginWeb
		a.lmu.Unlock()
		return w, web
	}
	a.loginWin, a.loginWeb = nil, nil
	a.lmu.Unlock()

	sess := mygo.NewSession("deepseek")
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:                "DeepSeek 登录",
		Width:                1040,
		Height:               780,
		MinWidth:             720,
		MinHeight:            560,
		TitleBarStyle:        mygo.TitleBarHidden,
		TrafficLightPosition: &mygo.Point{X: 14, Y: 14},
		BackgroundColor:      "light-dark(#0c0c0e, #0c0c0e)",
		Hidden:               hidden,
		Content:              ui.View(a.loginView),
	})
	web, err := win.NewWebView(mygo.WebViewOptions{
		URL:             loginPageURL,
		BackgroundColor: "light-dark(#0c0c0e, #0c0c0e)",
		Page:            mygo.PageOptions{Session: sess},
	})
	if err != nil {
		a.logf("bridge web view: %v", err)
		win.Destroy()
		return nil, nil
	}
	eval := transport.EvalFunc(func(ctx context.Context, code string) (any, error) {
		return web.Page().EvalContext(ctx, code)
	})
	a.bridge.Attach(eval)
	a.lmu.Lock()
	a.loginWin = win
	a.loginWeb = web
	a.loginShown = !hidden
	a.loginAuthed = false
	a.bridgeReady = false
	a.loginStarted = time.Now()
	a.lmu.Unlock()
	a.svc.SetAttached(true)
	if !hidden {
		win.Focus()
	}
	// Build a frame so ui.WebView attaches the web view to the window.
	win.Update(func() {})
	a.diag("window", fmt.Sprintf("bridge window created hidden=%v", hidden))
	return win, web
}

// startBridgeWatcher invalidates any previous watcher and starts a new one that
// watches only the page URL (local) until login succeeds; API probes are sent
// at most once per state change, never in a tight loop.
func (a *App) startBridgeWatcher(win *mygo.Window, web *mygo.WebView) {
	if win == nil || web == nil {
		return
	}
	a.lmu.Lock()
	a.watcherGen++
	gen := a.watcherGen
	a.loginAuthed = false
	a.loginStarted = time.Now()
	a.lmu.Unlock()
	go a.watchLogin(win, web, gen)
}

// ensureBridgeWindow is used at startup: it creates the hidden window if
// needed and starts its watcher.
func (a *App) ensureBridgeWindow(hidden bool) {
	win, web := a.createBridgeWindow(hidden)
	if win == nil || web == nil {
		return
	}
	a.startBridgeWatcher(win, web)
}

// OpenLogin is called from the UI (login banner / settings) to bring up the
// login window and navigate to DeepSeek's sign-in page.
func (a *App) OpenLogin() {
	go func() {
		win, web := a.createBridgeWindow(false)
		if win == nil || web == nil {
			a.svc.SetNotice("error", "无法创建登录窗口，请重启应用后重试。")
			return
		}
		a.lmu.Lock()
		a.loginShown = true
		a.loginAuthed = false
		a.lmu.Unlock()
		win.Show()
		win.Focus()
		// Best effort navigation back to sign-in if the page is on the app.
		if page := web.Page(); page != nil {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				_, _ = page.EvalContext(ctx, "try { if (!location.pathname.startsWith('/sign_in')) location.assign('https://chat.deepseek.com/sign_in'); } catch (e) {}; 'ok'")
			}()
		}
		a.startBridgeWatcher(win, web)
	}()
}

func (a *App) evalString(ctx context.Context, page *mygo.Page, code string) (string, error) {
	if page == nil {
		return "", fmt.Errorf("no page")
	}
	v, err := page.EvalContext(ctx, code)
	if err != nil {
		return "", err
	}
	if v == nil {
		return "", nil
	}
	if s, ok := v.(string); ok {
		return s, nil
	}
	return fmt.Sprint(v), nil
}

func (a *App) currentHref(page *mygo.Page) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	href, err := a.evalString(ctx, page, "location.href")
	if err != nil {
		return ""
	}
	return href
}

// classifyURL groups a page URL into login, app or other.
func classifyURL(href string) string {
	u, err := url.Parse(href)
	if err != nil || u.Host == "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if host != "chat.deepseek.com" {
		return "other"
	}
	p := u.Path
	if strings.HasPrefix(p, "/sign_in") || strings.HasPrefix(p, "/sign_up") || strings.HasPrefix(p, "/login") || strings.HasPrefix(p, "/signup") {
		return "login"
	}
	return "app"
}

func (a *App) probeCurrentUser(eval transport.EvalFunc) probeResult {
	a.lastProbeAt = time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	_, err := a.bridge.CurrentUser(ctx)
	switch {
	case err == nil:
		a.diag("probe", "current_user ok")
		return probeOK
	case transport.IsAuth(err):
		a.diag("probe", "current_user unauthenticated")
		return probeAuthErr
	default:
		a.diag("probe", "current_user failed: "+err.Error())
		return probeNet
	}
}

// watchLogin runs on a goroutine. It polls only location.href (a local WebKit
// call, no network) every 1.2s. A server probe happens once after page load
// and after each URL state change, with a cooldown while offline.
func (a *App) watchLogin(win *mygo.Window, web *mygo.WebView, gen int) {
	page := web.Page()
	if page == nil {
		return
	}
	lastURL := ""
	probed := false
	lastResult := probeNet
	lastProbe := time.Time{}

	stale := func() bool {
		if win.IsDestroyed() {
			a.onLoginWindowGone(win, gen)
			return true
		}
		a.lmu.Lock()
		cur := a.watcherGen
		a.lmu.Unlock()
		return cur != gen
	}

	for {
		if stale() {
			return
		}
		href := a.currentHref(page)
		if href != lastURL {
			lastURL = href
			probed = false
			a.diag("url", classifyURL(href)+" "+safePath(href))
		}
		state := classifyURL(href)
		if state != "" {
			if probed && lastResult == probeNet && time.Since(lastProbe) > 15*time.Second {
				probed = false // retry the single probe after a quiet cool-down
			}
			if probed && state == "app" && lastResult == probeAuthErr && time.Since(lastProbe) > 6*time.Second {
				probed = false // server still says signed out on an app URL: re-route/check
			}
			if !probed {
				ready := true
				if state != "app" {
					ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
					rs, err := a.evalString(ctx, page, "document.readyState")
					cancel()
					ready = err == nil && rs == "complete"
				}
				if ready {
					probed = true
					lastProbe = time.Now()
					lastResult = a.probeCurrentUser(nil)
					switch lastResult {
					case probeOK:
						a.onAuthSuccess(win, web, gen)
						a.monitorDestroyed(win, gen)
						return
					case probeAuthErr:
						a.onAuthRejected(win, gen)
						if state == "app" {
							ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
							_, _ = page.EvalContext(ctx, "try { location.assign('https://chat.deepseek.com/sign_in'); } catch (e) {}; 'ok'")
							cancel()
						}
					case probeNet:
						a.onAuthNetwork(gen)
					}
				}
			}
		}
		time.Sleep(1200 * time.Millisecond)
	}
}

// safePath strips the query and fragment so diagnostics never log tokens.
func safePath(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	return u.Host + u.Path
}

func (a *App) onAuthSuccess(win *mygo.Window, web *mygo.WebView, gen int) {
	a.lmu.Lock()
	if a.watcherGen != gen {
		a.lmu.Unlock()
		return
	}
	first := !a.loginAuthed
	a.loginAuthed = true
	a.bridgeReady = true
	a.loginShown = false
	if first {
		a.loginAt = time.Now()
	}
	a.lmu.Unlock()

	a.svc.SetAttached(true)
	if first {
		a.diag("auth", "login verified; hiding bridge window")
	}
	win.Hide()

	if a.svc.Snapshot().Auth.Status == model.AuthAuthenticated {
		return
	}
	a.diag("auth", "mark authenticated and start sync")
	a.svc.MarkAuthenticated()
	a.redraw()
}

func (a *App) onAuthRejected(win *mygo.Window, gen int) {
	a.svc.ReportAuth(model.AuthUnauthenticated, "服务端返回未登录")
	show := false
	a.lmu.Lock()
	if a.watcherGen == gen && !a.loginShown && !a.loginAuthed {
		a.loginShown = true
		show = true
	}
	a.lmu.Unlock()
	if show && !a.suppressLoginPrompt {
		a.diag("auth", "login required; showing bridge window")
		win.Show()
		win.Focus()
	}
	a.redraw()
}

func (a *App) onAuthNetwork(gen int) {
	a.svc.ReportAuth(model.AuthOffline, "登录校验未完成：网络或风控限制")
	a.redraw()
}

// monitorDestroyed only checks window liveness locally; no network traffic.
func (a *App) monitorDestroyed(win *mygo.Window, gen int) {
	for {
		time.Sleep(900 * time.Millisecond)
		if win.IsDestroyed() {
			a.onLoginWindowGone(win, gen)
			return
		}
		a.lmu.Lock()
		cur := a.watcherGen
		a.lmu.Unlock()
		if cur != gen {
			return
		}
	}
}

// onLoginWindowGone handles the user closing the login/bridge window.
func (a *App) onLoginWindowGone(win *mygo.Window, gen int) {
	a.lmu.Lock()
	if a.loginWin != win {
		a.lmu.Unlock()
		return
	}
	a.watcherGen++
	a.loginWin, a.loginWeb = nil, nil
	a.loginShown, a.loginAuthed, a.bridgeReady = false, false, false
	a.lmu.Unlock()

	a.bridge.Detach()
	a.svc.SetAttached(false)
	a.svc.ReportAuth(model.AuthOffline, "登录/连接窗口已关闭")
	a.svc.SetNotice("warn", "登录/连接窗口已关闭。点击“登录”可重新打开并恢复连接。")
	a.diag("window", "bridge window destroyed")
	a.redraw()
}
