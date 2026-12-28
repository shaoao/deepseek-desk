package appui

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"deepmac/internal/transport"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// ---- risk-control captcha modal (Shumei) -----------------------------------
//
// DeepSeek answers a risk-control refusal (biz 40303) with a challenge that
// the web client renders as a Shumei captcha modal. Instead of showing the
// whole signed-in web page, the app renders the same widget in a compact
// sandboxed WebView inside a native modal card, then replays the refused
// request with the encoded x-ds-challenge-response header.

const captchaBodyHeight = 224

// captchaDocument builds the standalone page that hosts the Shumei widget.
// It only talks to Shumei's captcha endpoints; no app cookies or bridge are
// exposed (the WebView is untrusted, no-bridge and ephemeral).
func captchaDocument(ch transport.Challenge, p palette) string {
	mode := strings.TrimSpace(ch.Mode)
	switch mode {
	case "slide", "select", "icon_select", "seq_select", "spatial_select":
	default:
		mode = "spatial_select"
	}
	chID, _ := json.Marshal(ch.ID)
	modeJSON, _ := json.Marshal(mode)
	tint, _ := json.Marshal(colorHex(p.accent))
	doc := captchaHTMLTemplate
	doc = strings.ReplaceAll(doc, "__CHALLENGE_ID__", string(chID))
	doc = strings.ReplaceAll(doc, "__MODE__", string(modeJSON))
	doc = strings.ReplaceAll(doc, "__TINT__", string(tint))
	return doc
}

const captchaHTMLTemplate = `<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<style>
html,body{margin:0;padding:0;height:100%;background:transparent;overflow:hidden;-webkit-user-select:none;user-select:none;}
body{display:flex;align-items:center;justify-content:center;font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","PingFang SC","Helvetica Neue",Arial,sans-serif;}
#sm-captcha{width:100%;display:flex;justify-content:center;align-items:center;box-sizing:border-box;}
</style></head><body>
<div id="sm-captcha"></div>
<script>
(function(){
  var CHALLENGE_ID = __CHALLENGE_ID__;
  var MODE = __MODE__;
  var TINT = __TINT__;
  var inst = null, done = false, deviceId = "";
  function report(o){ try { window.__dmCaptcha = o; } catch (e) {} }
  report({status:"loading"});
  function b64utf8(str){
    try {
      var bytes = new TextEncoder().encode(str), bin = "";
      for (var i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
      return btoa(bin);
    } catch (e) { return btoa(unescape(encodeURIComponent(str))); }
  }
  function fail(reason){
    if (done) return;
    report({status:"error", error:String(reason || "error")});
  }
  // Mirror the web client's Shumei device fingerprint setup. Optional: the
  // captcha still works when the device script is unavailable.
  function setupDevice(){
    try {
      window._smConf = {
        organization: "P9usCUBauxft8eAmUXaZ",
        appId: "default",
        publicKey: "MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQDetfEgYD4aE1ZjmWJ6/jnPurhzI+yeRoJHWrnNtQMte3stQ4VjG3yu21FuN75E6cDpA9KtDXwcB2M/FiGUAe3G0rNotbWI8+SjZfUbW/OILFTzY0uaeEkmVGW5WyJ6weQbbr1xTCPa2OO3YIMeZljWUYHG5h21WAm/PATg8im8cQIDAQAB",
        staticHost: (location.host || "chat.deepseek.com"),
        protocol: "https",
        apiHost: "fp-it-acc.portal101.cn"
      };
      window._smReadyFuncs = [];
      window.SMSdk = { ready: function(cb){ if (cb) window._smReadyFuncs.push(cb); } };
      var s = document.createElement("script");
      s.src = "/static/fp.min.js";
      s.onload = function(){
        try {
          if (window.SMSdk && typeof window.SMSdk.ready === "function") {
            window.SMSdk.ready(function(){
              try {
                var id = window.SMSdk.getDeviceId ? String(window.SMSdk.getDeviceId() || "") : "";
                if (id) deviceId = id;
              } catch (e) {}
            });
          }
        } catch (e) {}
      };
      document.head.appendChild(s);
    } catch (e) {}
  }
  function pass(t){
    if (done) return;
    var rid = t && t.rid ? String(t.rid) : "";
    if (!rid) return;
    done = true;
    var payload = {
      provider: "shumei",
      challenge_id: CHALLENGE_ID,
      shumei_verification: { rid: rid, region: "CN" }
    };
    if (deviceId && deviceId.charAt(0) === "B") payload.shumei_device_id = deviceId;
    report({ status: "pass", rid: rid, token: b64utf8(JSON.stringify(payload)) });
  }
  function boot(){
    if (done) return;
    if (typeof initSMCaptcha !== "function") { fail("sdk"); return; }
    try {
      var started = false;
      var onInstance = function(p){
        if (!p || started || done) return;
        started = true;
        inst = p;
        try {
          if (p.onReady) p.onReady(function(){ if (!done) report({status:"ready"}); });
          if (p.onSuccess) p.onSuccess(function(t){ if (t && t.pass) pass(t); });
        } catch (e) { fail("hook"); }
      };
      var ret = initSMCaptcha({
        organization: "P9usCUBauxft8eAmUXaZ",
        appendTo: "sm-captcha",
        maskBindClose: false,
        lang: "zh-cn",
        mode: MODE,
        onError: function(type, info){ fail(type || "init"); },
        style: { slideBar: { border: "1px solid " + TINT, button: { boxShadow: "none", background: TINT } } }
      }, onInstance);
      if (ret && typeof ret.onReady === "function") onInstance(ret);
    } catch (e) { fail("exception"); }
  }
  function loadSdk(){
    var s = document.createElement("script");
    s.src = "https://castatic.fengkongcloud.cn/pr/v1.0.4/smcp.min.js";
    s.onload = boot;
    s.onerror = function(){ fail("script"); };
    document.head.appendChild(s);
    setTimeout(function(){ if (!inst && !done) fail("timeout"); }, 14000);
  }
  setupDevice();
  loadSdk();
})();
</script></body></html>`

// openCaptcha shows the captcha modal for a challenge. Must run on the UI
// thread.
func (a *App) openCaptcha(ch *transport.Challenge, p palette) {
	if ch == nil || strings.TrimSpace(ch.ID) == "" {
		return
	}
	// The modal replaces any open verification page.
	a.lmu.Lock()
	a.verifyOpen = false
	a.verifyGen++
	a.lmu.Unlock()

	doc := captchaDocument(*ch, p)
	bg := colorHex(p.surface)
	chCopy := *ch

	a.capMu.Lock()
	old := a.capWeb
	a.capWeb = nil
	a.capCreating = true
	a.capErr = ""
	a.capStatus = "loading"
	a.capToken = ""
	a.capChallenge = chCopy
	a.capDoc = doc
	a.capBg = bg
	a.capGen++
	gen := a.capGen
	a.capOpen = true
	a.capMu.Unlock()
	if old != nil && !old.IsDestroyed() {
		old.Destroy()
	}
	a.redraw()
	go a.createCaptchaWeb(gen, doc, bg)
}

func (a *App) createCaptchaWeb(gen int, doc, bg string) {
	win := a.win
	if win == nil || win.IsDestroyed() {
		a.setCaptchaErr(gen, T("窗口不可用"))
		return
	}
	web, err := win.NewWebView(mygo.WebViewOptions{
		BackgroundColor: bg,
		Page: mygo.PageOptions{
			Session:   mygo.NewEphemeralSession(),
			Untrusted: true,
			NoBridge:  true,
		},
		ScrollToContainer: false,
	})
	if err != nil {
		a.setCaptchaErr(gen, T("无法创建验证窗口，请重试"))
		return
	}
	a.capMu.Lock()
	if !a.capOpen || a.capGen != gen {
		a.capMu.Unlock()
		if !web.IsDestroyed() {
			web.Destroy()
		}
		return
	}
	a.capWeb = web
	a.capCreating = false
	a.capMu.Unlock()
	web.Page().LoadHTML(doc, "https://chat.deepseek.com/")
	web.Page().OnDidFinishLoad(func() { a.redraw() })
	web.Page().OnDidFailLoad(func(e *mygo.LoadError) {
		a.setCaptchaErr(gen, T("验证码加载失败，请刷新重试"))
	})
	a.redraw()
	go a.pollCaptcha(gen, web)
}

func (a *App) setCaptchaErr(gen int, msg string) {
	a.capMu.Lock()
	if a.capGen != gen {
		a.capMu.Unlock()
		return
	}
	a.capErr = msg
	a.capCreating = false
	a.capStatus = "error"
	a.capMu.Unlock()
	a.redraw()
}

// pollCaptcha watches window.__dmCaptcha in the widget page until it passes
// or fails.
func (a *App) pollCaptcha(gen int, web *mygo.WebView) {
	started := time.Now()
	for {
		time.Sleep(220 * time.Millisecond)
		a.capMu.Lock()
		open := a.capOpen && a.capGen == gen && a.capWeb == web
		a.capMu.Unlock()
		if !open || web == nil || web.IsDestroyed() {
			return
		}
		page := web.Page()
		if page == nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		raw, err := page.EvalContext(ctx, "JSON.stringify(window.__dmCaptcha||{})")
		cancel()
		if err != nil {
			continue
		}
		s, _ := raw.(string)
		if strings.TrimSpace(s) == "" {
			continue
		}
		var st struct {
			Status string `json:"status"`
			Token  string `json:"token"`
			Error  string `json:"error"`
		}
		if json.Unmarshal([]byte(s), &st) != nil {
			continue
		}
		switch st.Status {
		case "ready":
			a.capMu.Lock()
			if a.capGen == gen && a.capOpen {
				a.capStatus = "ready"
			}
			a.capMu.Unlock()
			a.redraw()
		case "pass":
			if strings.TrimSpace(st.Token) != "" {
				a.finishCaptcha(gen, st.Token)
				return
			}
		case "error":
			if time.Since(started) > 1200*time.Millisecond {
				a.setCaptchaErr(gen, T("验证码加载失败，请刷新重试"))
				return
			}
		}
	}
}

// finishCaptcha closes the modal, stores the challenge response in the
// bridge page and retries the refused request.
func (a *App) finishCaptcha(gen int, token string) {
	a.capMu.Lock()
	if !a.capOpen || a.capGen != gen {
		a.capMu.Unlock()
		return
	}
	a.capOpen = false
	a.capGen++
	a.capToken = token
	a.capMu.Unlock()
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		err := a.bridge.SetChallengeResponse(ctx, token)
		cancel()
		win := a.win
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() {
			if err == nil && a.svc.RetryAfterVerify() {
				a.showToast(T("验证通过，已重新发送刚才的消息"))
				return
			}
			a.svc.ClearVerify()
			a.showToast(T("验证已完成，可以重新发送刚才的消息"))
		})
	}()
}

// closeCaptcha dismisses the modal without completing the challenge. The
// verification notice stays so the banner can reopen it.
func (a *App) closeCaptcha() {
	a.capMu.Lock()
	if !a.capOpen {
		a.capMu.Unlock()
		return
	}
	a.capOpen = false
	a.capGen++
	a.capMu.Unlock()
	a.redraw()
}

// reloadCaptcha reloads the widget page with a fresh captcha instance.
func (a *App) reloadCaptcha() {
	a.capMu.Lock()
	if !a.capOpen {
		a.capMu.Unlock()
		return
	}
	a.capErr = ""
	a.capStatus = "loading"
	web := a.capWeb
	doc := a.capDoc
	bg := a.capBg
	gen := a.capGen
	a.capMu.Unlock()
	if web != nil && !web.IsDestroyed() {
		web.SetBackgroundColor(bg)
		web.Page().LoadHTML(doc, "https://chat.deepseek.com/")
		a.redraw()
		go a.pollCaptcha(gen, web)
		return
	}
	// The previous view is still being created or was torn down: start over.
	a.capMu.Lock()
	a.capGen++
	gen = a.capGen
	a.capCreating = true
	a.capOpen = true
	a.capMu.Unlock()
	a.redraw()
	go a.createCaptchaWeb(gen, doc, bg)
}

// reapCaptchaWeb destroys the widget WebView once the close animation has
// finished (or the modal was replaced).
func (a *App) reapCaptchaWeb() {
	a.capMu.Lock()
	if a.capOpen {
		a.capMu.Unlock()
		return
	}
	web := a.capWeb
	a.capWeb = nil
	a.capCreating = false
	a.capMu.Unlock()
	if web != nil && !web.IsDestroyed() {
		web.Destroy()
	}
}

// destroyCaptchaWeb tears the captcha WebView down at shutdown.
func (a *App) destroyCaptchaWeb() {
	a.capMu.Lock()
	web := a.capWeb
	a.capWeb = nil
	a.capOpen = false
	a.capCreating = false
	a.capMu.Unlock()
	if web != nil && !web.IsDestroyed() {
		web.Destroy()
	}
}

// captchaOverlay draws the modal above the chat shell.
func (a *App) captchaOverlay(c *ui.Context, p palette) {
	layer := ui.Box(c).Key("captcha-overlay").Absolute().Left(0).Top(0).Right(0).Bottom(0)
	a.capMu.Lock()
	open := a.capOpen
	ch := a.capChallenge
	web := a.capWeb
	errMsg := a.capErr
	a.capMu.Unlock()

	target := float32(0)
	anim := motionModalOut
	if open {
		target = 1
		anim = motionModalIn
	}
	// A closed overlay must never take pointer events from the UI beneath
	// it, even while it lingers in the tree for its close animation.
	layer.IgnoreInput(!open)
	t := layer.AnimateTo("captcha-modal", target, anim)
	if !open && t <= 0.002 {
		a.reapCaptchaWeb()
		return
	}
	if open {
		layer.OnClick(func() { a.closeCaptcha() })
	}
	if t <= 0.002 {
		return
	}
	layer.Modal().Center().Background(ui.RGBA(0, 0, 0, 0.56*t))

	layer.Children(func() {
		col := ui.Column(c).Key("captcha-stack").AlignItems(ui.Center).Gap(12).
			Opacity(clamp01(t)).Translate(0, (1-t)*8)
		col.OnClick(func() {})
		col.Children(func() {
			ui.Text(c, T("请完成真人验证后继续")).FontSize(15).FontWeight(600).
				TextColor(ui.RGBA(255, 255, 255, 0.94))
			card := ui.Column(c).Key("captcha-card").Width(372).MaxWidthPercent(92).
				Background(p.surface).Radius(20).
				Padding(10, 14, 14, 14).Gap(8).
				Shadow(0, 26, 68, 0, shadowColor(p, 0.5*t))
			if p.paper {
				handOutline(card, p, 20, 0xCA9, handLineStrong)
			} else {
				card.Border(1, p.borderStrong)
			}
			card.OnClick(func() {})
			card.Children(func() {
				ui.Row(c).FillWidth().Height(26).AlignItems(ui.Center).Gap(2).Children(func() {
					ui.Spacer(c)
					iconButton(c, p, iconRetry, 26, T("刷新验证码"), func() { a.reloadCaptcha() })
					iconButton(c, p, iconX, 26, T("关闭验证"), func() { a.closeCaptcha() })
				})
				body := ui.Column(c).Key("captcha-body").FillWidth().
					Height(captchaBodyHeight).Radius(12).Clip()
				body.Children(func() {
					switch {
					case errMsg != "":
						ui.Column(c).Fill().Center().Gap(10).Children(func() {
							appIcon(c, iconAlert, 20, p.warn)
							ui.Text(c, errMsg).FontSize(12.5).TextColor(p.muted).
								TextAlign(ui.Center).MaxWidth(280)
							softButton(c, p, T("重新加载"), true, func() { a.reloadCaptcha() })
						})
					case web != nil && !web.IsDestroyed():
						ui.WebView(c, web).Key("captcha-web").Fill()
					default:
						ui.Column(c).FillWidth().Padding(10, 12, 10, 12).Gap(10).Children(func() {
							bar1 := ui.Box(c).FillWidth().Height(132).Radius(10).Background(p.surfaceHov)
							bar2 := ui.Box(c).FillWidth().Height(38).Radius(10).Background(p.surfaceHov)
							if !rendererReduceMotion(c) {
								v := bar1.Keyframes("captcha-pulse", breathingFrames, ui.KeyframeOptions{
									Repeat: ui.RepeatForever, NonMotion: true,
								})
								bar1.Opacity(0.35 + 0.55*v)
								bar2.Opacity(0.35 + 0.55*v)
							}
							ui.Text(c, T("正在加载验证码…")).FontSize(11.5).TextColor(p.faint).
								TextAlign(ui.Center).FillWidth()
						})
					}
				})
				if ch.TraceID != "" {
					ui.Text(c, "ID: "+ch.TraceID).FontSize(11).TextColor(p.faint).
						TextAlign(ui.Center).FillWidth().MaxLines(1)
				}
				ui.Text(c, T("验证通过后会自动继续刚才的请求")).FontSize(11.5).TextColor(p.faint).
					TextAlign(ui.Center).FillWidth()
			})
		})
	})
}

// OpenCaptchaDev previews the captcha modal with a sample challenge.
func (a *App) OpenCaptchaDev() {
	p := a.pals[themeIndex(false, a.svc.Settings().Theme)]
	a.openCaptcha(&transport.Challenge{
		Provider: "shumei",
		ID:       "preview-challenge",
		Mode:     "spatial_select",
		TraceID:  "d14b764cd2e15fc1bba582638e0d1d79",
	}, p)
}
