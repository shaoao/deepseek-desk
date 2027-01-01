package appui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"
	"deepmac/internal/transport"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	loginPageURL = "https://chat.deepseek.com/sign_in"
	chatOrigin   = "https://chat.deepseek.com"

	// bridgeShellHTML is intentionally tiny: once the user is signed in the
	// hidden WebView only needs the chat.deepseek.com origin, cookies and
	// localStorage for its fetch bridge. Keeping the full DeepSeek single-page
	// app loaded in the background made WebKit's JSC heap grow for minutes and
	// occasionally trap its heap collector while an answer was streaming.
	bridgeShellHTML = `<!doctype html><html><head><meta charset="utf-8"><title>DeepMac Bridge</title></head><body></body></html>`
)

type probeResult int

const (
	probeOK probeResult = iota
	probeAuthErr
	probeNet
)

// shouldShowLogin reports whether the single app window should show the
// embedded login page instead of the native chat UI. The bridge page lives
// in the same window and is only painted while the login pane is active.
func (a *App) shouldShowLogin(snap service.Snapshot) bool {
	if a.perfMode || a.suppressLoginPrompt {
		return false
	}
	a.lmu.Lock()
	requested := a.loginRequested
	skipped := a.loginSkipped
	a.lmu.Unlock()
	if requested {
		return true
	}
	if skipped {
		return false
	}
	switch snap.Auth.Status {
	case model.AuthUnauthenticated:
		return true
	case model.AuthUnknown:
		// Fresh install with no cached conversation starts directly on the
		// embedded sign-in page. With cached sessions the native chat shows
		// first and a background probe decides whether login is needed.
		return len(snap.Sessions) <= 1
	}
	return false
}

// loginPane is the full-window login screen shown inside the main window:
// a slim draggable header (traffic lights sit over its left side) and the
// WKWebView filling the rest. The web view keeps its page while hidden, so
// after login the chat takes over without creating another window.
func (a *App) loginPane(c *ui.Context, p palette, snap service.Snapshot) {
	a.lmu.Lock()
	web := a.loginWeb
	ready := web != nil && !web.IsDestroyed()
	a.lmu.Unlock()

	ui.Column(c).Key("login-pane").Fill().Background(pickColor(p.paper, ui.Transparent, p.bg)).Transition(ui.ElementTransition{
		Animation: &motionPage, Enter: &ui.Motion{Opacity: blurEntryAlpha, Blur: blurSigma},
		Exit: &ui.Motion{Opacity: 0, Blur: blurSigma * 0.7}, ExitDuration: motionPageOut.Duration,
		Position: true, Size: true,
	}).Children(func() {
		// Native drag strip; the traffic lights are drawn by the window over
		// its left portion (window padding 78 keeps labels clear of them).
		ui.Row(c).Height(44).FillWidth().DragWindow().AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.hairline).
			Padding(0, 10, 0, 78).Gap(8).Children(func() {
			ui.Text(c, T("登录 DeepSeek")).FontSize(12.5).FontWeight(540).TextColor(p.muted)
			ui.Spacer(c)
			iconButton(c, p, iconRetry, 28, T("重新加载登录页"), func() {
				a.reloadLoginPage()
			})
			softButton(c, p, T("稍后进入"), false, func() {
				a.skipLogin()
			})
		})

		if !ready {
			wait := ui.Column(c).Grow(1).FillWidth().Center().Gap(12)
			a.revealLine(c, wait, "login-wait", true)
			wait.Children(func() {
				staticDot(c, 5, p.muted)
				ui.Text(c, T("正在打开 DeepSeek 登录页…")).FontSize(13).TextColor(p.muted)
			})
			return
		}

		ui.Column(c).Key("login-web").Grow(1).FillWidth().Background(p.bg).Transition(ui.ElementTransition{
			Animation: &motionStream, Enter: &ui.Motion{Opacity: blurEntryAlpha, Blur: blurSigma}, Exit: &ui.Motion{Opacity: 0, Blur: blurSigma * 0.7}, ExitDuration: motionPageOut.Duration,
			Position: true, Size: true,
		}).Children(func() {
			ui.WebView(c, web).Fill()
		})
	})
}

// ensureBridgeView creates the embedded WebKit page inside the main window
// once. It is the only WebView in the app: hidden when native chat is shown,
// visible as the login screen when the user must sign in.
func (a *App) ensureBridgeView() {
	a.createMu.Lock()
	defer a.createMu.Unlock()
	a.ensureBridgeViewLocked()
}

// ensureBridgeViewLocked is the creation body; callers must hold createMu.
func (a *App) ensureBridgeViewLocked() {
	a.lmu.Lock()
	existing := a.loginWeb
	a.lmu.Unlock()
	if existing != nil && !existing.IsDestroyed() {
		a.startBridgeWatcher(existing)
		a.redraw()
		return
	}

	win := a.win
	if win == nil || win.IsDestroyed() {
		return
	}
	sess := mygo.NewSession("deepseek")
	web, err := win.NewWebView(mygo.WebViewOptions{
		URL:             "", // the shell or sign-in page is loaded right below
		BackgroundColor: "light-dark(#ffffff, #0b0b0d)",
		Page:            mygo.PageOptions{Session: sess, NoBridge: true},
	})
	if err != nil {
		a.logf("bridge web view: %v", err)
		a.svc.SetNotice("error", T("无法创建内嵌登录页，请重启应用后重试。"))
		a.redraw()
		return
	}
	eval := transport.EvalFunc(func(ctx context.Context, code string) (any, error) {
		return web.Page().EvalContext(ctx, code)
	})
	a.bridge.Attach(eval)
	a.lmu.Lock()
	a.loginWeb = web
	a.loginAuthed = false
	a.bridgeReady = false
	a.bridgeOnShell = false
	a.loginStarted = time.Now()
	a.lmu.Unlock()
	a.svc.SetAttached(true)
	// Start on the minimal same-origin shell. If no valid token exists the
	// watcher rejects auth and redirects to the real sign-in page; if the
	// cached token is valid, the full web app never has to load at all.
	a.beginBridgeShell(web)
	a.startBridgeWatcher(web)
	a.diag("window", "embedded bridge view created")
	a.redraw()
}

// startBridgeWatcher invalidates any previous watcher and starts a new one that
// watches only the page URL (local) until login succeeds; API probes are sent
// at most once per state change, never in a tight loop.
func (a *App) startBridgeWatcher(web *mygo.WebView) {
	if web == nil || web.IsDestroyed() {
		return
	}
	a.lmu.Lock()
	a.watcherGen++
	gen := a.watcherGen
	a.loginAuthed = false
	a.loginStarted = time.Now()
	a.lmu.Unlock()
	go a.watchLogin(web, gen)
}

// reloadLoginPage reloads the embedded page (used by the login header).
func (a *App) reloadLoginPage() {
	a.lmu.Lock()
	web := a.loginWeb
	a.lmu.Unlock()
	if web == nil || web.IsDestroyed() {
		go a.ensureBridgeView()
		return
	}
	if p := web.Page(); p != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			a.bridge.InvalidateHelper()
			_, _ = p.EvalContext(ctx, "try { location.reload(); } catch (e) {}; 'ok'")
			time.AfterFunc(250*time.Millisecond, a.bridge.InvalidateHelper)
			a.redraw()
		}()
	}
}

// OpenLogin is called from the UI (login banner / settings) to switch the
// single window to the embedded DeepSeek sign-in page.
func (a *App) OpenLogin() {
	a.lmu.Lock()
	a.loginRequested = true
	a.loginSkipped = false
	a.bridgeSilentReauth = false
	web := a.loginWeb
	a.lmu.Unlock()
	a.redraw()
	go func() {
		if web == nil || web.IsDestroyed() {
			a.ensureBridgeView()
		} else {
			a.leaveBridgeShell(web)
			a.navigateToSignIn(web)
			a.startBridgeWatcher(web)
		}
		a.redraw()
	}()
}

// skipLogin lets the user look at the cached native UI without signing in;
// the auth banner keeps a one-click way back to the login pane.
func (a *App) skipLogin() {
	a.lmu.Lock()
	a.loginRequested = false
	a.loginSkipped = true
	a.lmu.Unlock()
	a.redraw()
}

func (a *App) navigateToSignIn(web *mygo.WebView) {
	if web == nil || web.IsDestroyed() {
		return
	}
	p := web.Page()
	if p == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	a.bridge.InvalidateHelper()
	_, _ = p.EvalContext(ctx, "try { if (!location.pathname.startsWith('/sign_in')) location.assign('https://chat.deepseek.com/sign_in'); } catch (e) {}; 'ok'")
	time.AfterFunc(250*time.Millisecond, a.bridge.InvalidateHelper)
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

// bridgeShellState reports whether web is currently on the lightweight
// bridge shell rather than the full DeepSeek app or sign-in page.
func (a *App) bridgeShellState(web *mygo.WebView) bool {
	if web == nil || web.IsDestroyed() {
		return false
	}
	a.lmu.Lock()
	defer a.lmu.Unlock()
	return a.loginWeb == web && a.bridgeOnShell
}

// beginBridgeShell swaps the WebView document for the minimal same-origin
// shell. It only starts the navigation; callers that need the shell ready
// before sending bridge requests use waitBridgeShell from a non-UI goroutine.
func (a *App) beginBridgeShell(web *mygo.WebView) bool {
	if web == nil || web.IsDestroyed() {
		return false
	}
	a.lmu.Lock()
	if a.loginWeb != web {
		a.lmu.Unlock()
		return false
	}
	if a.bridgeOnShell {
		a.lmu.Unlock()
		return false
	}
	a.bridgeOnShell = true
	a.lmu.Unlock()
	p := web.Page()
	if p == nil {
		a.lmu.Lock()
		a.bridgeOnShell = false
		a.lmu.Unlock()
		return false
	}
	a.bridge.InvalidateHelper()
	p.LoadHTML(bridgeShellHTML, chatOrigin+"/")
	a.diag("bridge", "load lightweight bridge shell")
	return true
}

// leaveBridgeShell marks the page as leaving the shell before it navigates to
// the sign-in or verification page.
func (a *App) leaveBridgeShell(web *mygo.WebView) bool {
	if web == nil || web.IsDestroyed() {
		return false
	}
	a.lmu.Lock()
	defer a.lmu.Unlock()
	if a.loginWeb != web || !a.bridgeOnShell {
		return false
	}
	a.bridgeOnShell = false
	return true
}

// waitBridgeShell waits until the minimal shell document is ready. It must be
// called off the UI thread: Page.EvalContext hops to the main thread.
func (a *App) waitBridgeShell(web *mygo.WebView) bool {
	if web == nil || web.IsDestroyed() {
		return false
	}
	p := web.Page()
	if p == nil {
		return false
	}
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if web.IsDestroyed() {
			return false
		}
		ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
		raw, err := a.evalString(ctx, p, `location.origin === "https://chat.deepseek.com" && document.readyState === "complete" ? "ready" : "wait"`)
		cancel()
		if err == nil && raw == "ready" {
			a.diag("bridge", "lightweight bridge shell ready")
			return true
		}
		time.Sleep(25 * time.Millisecond)
	}
	a.diag("bridge", "lightweight bridge shell timed out")
	return false
}

func (a *App) probeCurrentUser() (probeResult, model.User) {
	a.lastProbeAt = time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	u, err := a.bridge.CurrentUser(ctx)
	switch {
	case err == nil:
		a.diag("probe", "current_user ok")
		return probeOK, u
	case transport.IsAuth(err):
		a.diag("probe", "current_user unauthenticated")
		return probeAuthErr, model.User{}
	default:
		a.diag("probe", "current_user failed: "+err.Error())
		return probeNet, model.User{}
	}
}

// loginSignature reads only local page state in one round-trip: href,
// whether the document finished loading, and whether DeepSeek's bearer token
// is present in localStorage (boolean only; the token value never leaves the
// page).
func (a *App) loginSignature(page *mygo.Page) (href, state string, ready, token, ok bool) {
	const js = `(() => {
  const href = String(location.href || "");
  const ready = document.readyState === "complete";
  let token = false;
  try {
    const raw = localStorage.getItem("userToken");
    if (raw) {
      let t = raw;
      try {
        const j = JSON.parse(raw);
        if (j && typeof j === "object") {
          if (typeof j.value === "string") t = j.value;
          else if (typeof j.token === "string") t = j.token;
        }
      } catch (e) {}
      token = typeof t === "string" && t.trim().length > 10;
    }
  } catch (e) {}
  return JSON.stringify([href, ready, token]);
})()`
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	raw, err := a.evalString(ctx, page, js)
	if err != nil || raw == "" {
		return "", "", false, false, false
	}
	var arr [3]any
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return "", "", false, false, false
	}
	href, _ = arr[0].(string)
	ready, _ = arr[1].(bool)
	token, _ = arr[2].(bool)
	return href, classifyURL(href), ready, token, true
}

// watchLogin runs on a goroutine. It polls only local page state every
// 800 ms: document URL, readyState and whether the page stores its bearer
// token. The server is asked who we are (one users/current probe) only when
// that local state changes or after a retry cool-down. It never reloads or
// redirects the page on its own: DeepSeek's own router handles sign-in, and
// the native UI switches as soon as one probe succeeds.
func (a *App) watchLogin(web *mygo.WebView, gen int) {
	page := web.Page()
	if page == nil {
		return
	}

	lastHref := ""
	lastSig := ""
	probedSig := ""
	reported := "" // "", "unauth", "net"
	lastResult := probeNet
	lastProbe := time.Time{}
	startedAt := time.Now()
	authFails := 0

	stale := func() bool {
		if web.IsDestroyed() {
			a.onLoginWindowGone(web, gen)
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
		href, state, ready, token, ok := a.loginSignature(page)
		if ok && ready && state != "" {
			sig := href + "|" + strconv.FormatBool(token)
			if href != lastHref {
				lastHref = href
				a.diag("url", state+" "+safePath(href))
			}
			if sig != lastSig {
				lastSig = sig
				authFails = 0
			}
			tryProbe := false
			canProbe := state == "app" || (state == "login" && token)
			if canProbe {
				if probedSig != sig {
					tryProbe = true
				} else {
					// Retry only after a cool-down, never in a tight loop.
					wait := 15 * time.Second
					if lastResult == probeAuthErr {
						wait = time.Duration(2<<minInt(authFails, 3)) * time.Second
					}
					if time.Since(lastProbe) > wait {
						tryProbe = true
					}
				}
			} else if reported != "unauth" {
				// Sign-in page without a token: definitely signed out; no
				// network request is needed to know that.
				reported = "unauth"
				a.onAuthRejected(web, gen)
			}

			if tryProbe {
				probedSig = sig
				lastProbe = time.Now()
				res, user := a.probeCurrentUser()
				if res == probeNet && token {
					// A cached token is a strong signal the user is still signed in.
					// Retry once after a short pause so a transient hiccup during
					// page startup never flashes the offline banner.
					time.Sleep(500 * time.Millisecond)
					if stale() {
						return
					}
					res, user = a.probeCurrentUser()
				}
				lastResult = res
				switch res {
				case probeOK:
					a.onAuthSuccess(web, gen, user)
					a.monitorDestroyed(web, gen)
					return
				case probeAuthErr:
					authFails++
					if reported != "unauth" {
						reported = "unauth"
						a.onAuthRejected(web, gen)
					}
				case probeNet:
					if reported != "net" {
						reported = "net"
						a.onAuthNetwork(gen)
					}
				}
			}
		}
		// Poll quickly right after launch so cached logins enter the app fast,
		// then settle to a calm cadence.
		delay := 800 * time.Millisecond
		if time.Since(startedAt) < 4*time.Second {
			delay = 180 * time.Millisecond
		}
		time.Sleep(delay)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// safePath strips the query and fragment so diagnostics never log tokens.
func safePath(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	return u.Host + u.Path
}

func (a *App) onAuthSuccess(web *mygo.WebView, gen int, user model.User) {
	a.lmu.Lock()
	if a.watcherGen != gen {
		a.lmu.Unlock()
		return
	}
	first := !a.loginAuthed
	silent := a.bridgeSilentReauth
	a.bridgeSilentReauth = false
	a.loginAuthed = true
	a.loginRequested = false
	a.loginSkipped = false
	if first {
		a.loginAt = time.Now()
	}
	a.lmu.Unlock()

	a.svc.SetAttached(true)
	// A freshly verified login is still sitting on the full DeepSeek SPA.
	// Replace its document with the tiny bridge shell before the native UI
	// starts issuing requests, so the SPA's React state and timers are freed.
	if !a.bridgeShellState(web) && a.beginBridgeShell(web) {
		a.waitBridgeShell(web)
		// The document was swapped asynchronously; ensure no concurrent probe
		// marked the old page's helper as ready.
		a.bridge.InvalidateHelper()
	}
	a.lmu.Lock()
	if a.watcherGen == gen {
		a.bridgeReady = true
	}
	a.lmu.Unlock()
	// A fresh sign-in means account-backed attachments can load now: drop
	// earlier backoff so history placeholders fill in immediately.
	if first {
		if win := a.win; win != nil && !win.IsDestroyed() {
			win.Update(func() { a.clearHistoryImageRetries() })
		}
	}
	if silent {
		// Recycled bridge page is signed in again. The service already knows
		// the account is authenticated, so skip MarkAuthenticated and its
		// session/history resync (which would redraw the UI after idle).
		a.diag("bridge", "recycled bridge page ready")
		return
	}
	if first {
		a.diag("auth", "login verified; switching to native chat")
	}
	a.diag("auth", "mark authenticated and start sync")
	a.svc.MarkAuthenticated(user)
	a.redraw()
}

func (a *App) onAuthRejected(web *mygo.WebView, gen int) {
	a.svc.ReportAuth(model.AuthUnauthenticated, T("服务端返回未登录"))
	a.lmu.Lock()
	a.bridgeSilentReauth = false
	if a.watcherGen == gen {
		a.loginRequested = false
	}
	a.lmu.Unlock()
	// The shell has no visible content; put the real sign-in page back so
	// the login pane never shows an empty document.
	if a.leaveBridgeShell(web) {
		a.navigateToSignIn(web)
	}
	a.diag("auth", "login required; embedded login pane available")
	a.redraw()
}

func (a *App) onAuthNetwork(gen int) {
	a.svc.ReportAuth(model.AuthOffline, T("登录校验未完成：网络或风控限制"))
	a.redraw()
}

// monitorDestroyed checks web view liveness locally and rebuilds the hidden
// DeepSeek view after it has been idle for a while. The page's JavaScript heap
// grows during long sessions and WebKit's JSC collector can eventually trap;
// a quiet recreation while no request or read-aloud is active releases that
// heap while the named session keeps the user signed in.
func (a *App) monitorDestroyed(web *mygo.WebView, gen int) {
	tick := 0
	for {
		time.Sleep(900 * time.Millisecond)
		if web.IsDestroyed() {
			a.onLoginWindowGone(web, gen)
			return
		}
		a.lmu.Lock()
		cur := a.watcherGen
		a.lmu.Unlock()
		if cur != gen {
			return
		}
		tick++
		if tick%4 != 0 {
			continue
		}
		// Idle WebView recycling: the hidden bridge page's JavaScript heap
		// grows with every stream and history fetch, and WebKit's JSC heap
		// collector can eventually trap (EXC_BREAKPOINT on its collector
		// thread). Replacing the view releases that heap. The destroy and
		// recreate run on the main thread only, and only while the window is
		// unfocused and nothing is streaming, uploading, reading aloud or
		// verifying, so no request can be caught mid-recreate.
		win := a.win
		if win == nil || win.IsDestroyed() || win.IsFocused() {
			continue
		}
		mygo.RunOnMain(func() {
			a.lmu.Lock()
			curWeb := a.loginWeb
			sameGen := a.watcherGen == gen
			a.lmu.Unlock()
			if !sameGen || curWeb != web || web.IsDestroyed() {
				return
			}
			if !a.shouldRecycleBridge() {
				return
			}
			a.recycleBridgeView(web)
		})
	}
}

func (a *App) shouldRecycleBridge() bool {
	if a.svc.Streaming() || a.searchLoading {
		return false
	}
	if a.verifyOpenState() {
		return false // the verification pane is using the embedded page
	}
	if len(a.attachments) > 0 {
		for _, att := range a.attachments {
			if att != nil && att.Uploading {
				return false
			}
		}
	}
	if a.ttsBusy() {
		return false
	}
	a.lmu.Lock()
	born, lastRecycle := a.loginAt, a.bridgeLastRecycle
	a.lmu.Unlock()
	if !lastRecycle.IsZero() && lastRecycle.After(born) {
		born = lastRecycle
	}
	if born.IsZero() || time.Since(born) < 2*time.Minute {
		return false
	}
	lastCall := a.bridge.Metrics.LastCallMs.Load()
	if lastCall > 0 {
		if time.Since(time.UnixMilli(lastCall)) < 40*time.Second {
			return false
		}
	}
	return true
}

// recycleBridgeView replaces the hidden WebView with a fresh one on the same
// persistent "deepseek" session. A page reload is not enough: WebKit keeps the
// old JavaScript heap alive, and its collector can trap during a TTS stream.
// Destroying the view releases that heap; the named session keeps cookies and
// localStorage, so the user stays signed in without a second login.
func (a *App) recycleBridgeView(web *mygo.WebView) {
	a.createMu.Lock()
	defer a.createMu.Unlock()
	a.lmu.Lock()
	cur := a.loginWeb
	requested := a.loginRequested
	a.lmu.Unlock()
	if web == nil || web.IsDestroyed() || cur != web || requested {
		return
	}
	a.bridge.Detach()
	a.lmu.Lock()
	a.loginWeb = nil
	a.bridgeOnShell = false
	a.watcherGen++
	a.bridgeLastRecycle = time.Now()
	// The new page signs back in silently: the account never logged out, so
	// the probe only re-establishes bridgeReady without re-syncing sessions.
	a.bridgeSilentReauth = true
	a.lmu.Unlock()
	web.Destroy()
	a.diag("bridge", "recycle hidden web view to release JS heap")
	a.ensureBridgeViewLocked()
}

// maybeRecycleAfterRead releases the JS heap grown by a long TTS stream once
// playback has ended. It is rate-limited so consecutive reads do not churn
// WebViews, and it never runs while another request or read is active.
func (a *App) maybeRecycleAfterRead() {
	if a.ttsBusy() || a.svc.Streaming() || a.searchLoading {
		return
	}
	a.lmu.Lock()
	lastRecycle := a.bridgeLastRecycle
	a.lmu.Unlock()
	if lastRecycle.IsZero() || time.Since(lastRecycle) < 3*time.Minute {
		return
	}
	a.lmu.Lock()
	web := a.loginWeb
	a.lmu.Unlock()
	if web != nil && !web.IsDestroyed() {
		a.recycleBridgeView(web)
	}
}

func (a *App) ttsBusy() bool {
	a.ttsMu.Lock()
	defer a.ttsMu.Unlock()
	return a.tts.cancel != nil
}

// waitBridgeReady waits until the hidden WebView has finished loading the
// signed-in page after a recycle. It bounds the wait so a failed page cannot
// leave a read hanging forever.
func (a *App) waitBridgeReady(ctx context.Context) error {
	waitCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		a.lmu.Lock()
		ready := a.bridgeReady && a.loginWeb != nil && !a.loginWeb.IsDestroyed()
		a.lmu.Unlock()
		if ready {
			return nil
		}
		select {
		case <-waitCtx.Done():
			return waitCtx.Err()
		case <-ticker.C:
		}
	}
}

// onLoginWindowGone handles losing the embedded web view.
func (a *App) onLoginWindowGone(web *mygo.WebView, gen int) {
	a.lmu.Lock()
	if a.loginWeb != web {
		a.lmu.Unlock()
		return
	}
	a.watcherGen++
	a.loginWeb = nil
	a.loginAuthed, a.bridgeReady, a.bridgeOnShell = false, false, false
	a.lmu.Unlock()

	a.bridge.Detach()
	a.svc.SetAttached(false)
	a.svc.ReportAuth(model.AuthOffline, T("登录/连接页面已关闭"))
	a.svc.SetNotice("warn", T("登录/连接页面已关闭。点击“登录”可重新打开并恢复连接。"))
	a.diag("window", "embedded bridge view destroyed")
	a.redraw()
}
