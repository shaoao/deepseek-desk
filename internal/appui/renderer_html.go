package appui

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const htmlSandboxRulesJSON = `[
 {"trigger":{"url-filter":"^https?://"},"action":{"type":"block"}},
 {"trigger":{"url-filter":"^wss?://"},"action":{"type":"block"}},
 {"trigger":{"url-filter":"^ftp://"},"action":{"type":"block"}},
 {"trigger":{"url-filter":"^file://"},"action":{"type":"block"}},
 {"trigger":{"url-filter":"^data:"},"action":{"type":"ignore-previous-rules"},"unless-domain":["__deepmac_never__"]}
]`

// htmlSandboxWrapperHTML builds the outer page. The user's document runs in a
// sandboxed iframe with no top navigation and no native bridge; CSP allows
// only inline scripts/styles and data/blob images. The wrapper performs a
// runtime probe that must confirm network and file access are blocked before
// the user document is inserted.
func htmlSandboxWrapperHTML() string {
	return `<!doctype html><html><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; font-src data:; media-src data: blob:; connect-src 'none'; frame-src 'self' data: blob:; form-action 'none'; base-uri 'none'; navigate-to 'none'">
<style>html,body{margin:0;padding:0;background:transparent;overflow:hidden}iframe{border:0;width:100%;display:block;height:120px;background:transparent}</style>
</head><body><iframe id="frame" sandbox="allow-scripts allow-same-origin" referrerpolicy="no-referrer"></iframe>
<script>
window.__dmStatus='checking'; window.__dmHeight=120;
(async function(){
  let ok = true;
  try { const r = await fetch('https://example.com/', {cache:'no-store'}); ok = false; } catch(e) {}
  try { const r = await fetch('file:///etc/passwd'); ok = false; } catch(e) {}
  try {
    const xhrOk = await new Promise(res=>{
      try {
        const x=new XMLHttpRequest(); x.open('GET','https://example.com/',true);
        x.onload=()=>res(false); x.onerror=()=>res(true);
        x.send();
        setTimeout(()=>res(true), 700);
      } catch(e){ res(true); }
    });
    if (!xhrOk) ok = false;
  } catch(e){}
  // Navigation / popup probes: top navigation must not leave the blank doc.
  let navBlocked = true;
  const before = location.href;
  try { const w = window.open('https://example.com/'); if (w) { navBlocked = false; try{w.close()}catch(e){} } } catch(e){}
  if (location.href !== before) navBlocked = false;
  if (!navBlocked) ok = false;
  window.__dmStatus = ok ? 'secure' : 'leak';
})();
window.__dmLoad = function(src){
  const f = document.getElementById('frame');
  f.addEventListener('load', function(){ window.__dmMeasure(); });
  f.srcdoc = src;
};
window.__dmMeasure = function(){
  try {
    const f = document.getElementById('frame');
    const d = f.contentDocument;
    if (!d) return;
    const h = Math.max(d.documentElement ? d.documentElement.scrollHeight : 0, d.body ? d.body.scrollHeight : 0, 80);
    window.__dmHeight = Math.min(Math.max(h, 80), 1400);
    f.style.height = window.__dmHeight + 'px';
  } catch(e) {}
};
setInterval(window.__dmMeasure, 450);
new ResizeObserver(window.__dmMeasure).observe(document.documentElement);
</script></body></html>`
}

func (a *App) runHTMLSandbox(hash, source string) {
	r := a.rend
	if a.win == nil || a.win.IsDestroyed() {
		a.showToast("窗口不可用")
		return
	}
	// Destroy the previous sandbox first: at most one HTML sandbox exists.
	a.destroyHTMLSandbox(false)
	win := a.win
	win2, _ := win.ContentSize()
	w := win2
	if w < 200 {
		w = 600
	}
	rules, err := mygo.CompileContentRules("deepmac-html-sandbox", htmlSandboxRulesJSON)
	if err != nil || rules == nil {
		r.htmlMu.Lock()
		r.htmlErr = "安全规则初始化失败，已停用 HTML 沙盒运行"
		r.htmlRunning = false
		r.htmlHash = hash
		r.htmlMu.Unlock()
		a.redraw()
		return
	}
	web, err := a.win.NewWebView(mygo.WebViewOptions{
		URL:               "about:blank",
		BackgroundColor:   "transparent",
		ScrollToContainer: false,
		Page: mygo.PageOptions{
			Session:      mygo.NewEphemeralSession(),
			Untrusted:    true,
			ContentRules: []*mygo.ContentRules{rules},
		},
	})
	if err != nil {
		r.htmlMu.Lock()
		r.htmlErr = "无法创建隔离沙盒：" + err.Error()
		r.htmlRunning = false
		r.htmlHash = hash
		r.htmlMu.Unlock()
		a.redraw()
		return
	}
	// Defense in depth: block every navigation away from the blank wrapper
	// and cancel all downloads outright.
	web.Page().OnWillNavigate(func(e *mygo.NavigateEvent) {
		if e.URL != "about:blank" {
			e.PreventDefault()
		}
	})
	web.Page().OnWillDownload(func(e *mygo.DownloadEvent) {
		e.PreventDefault()
	})
	web.Page().LoadHTML(htmlSandboxWrapperHTML(), "about:blank")

	r.htmlMu.Lock()
	r.htmlWeb = web
	r.htmlHash = hash
	r.htmlRunning = true
	r.htmlErr = ""
	r.htmlSecure = false
	r.htmlPaused = false
	r.htmlHeight = 120
	r.htmlLastSeen = time.Now()
	r.htmlSource = source
	r.htmlGen++
	gen := r.htmlGen
	r.htmlMu.Unlock()

	go a.monitorHTMLSandbox(web, hash, source, gen)
	a.redraw()
}

func (a *App) monitorHTMLSandbox(web *mygo.WebView, hash, source string, gen int) {
	r := a.rend
	deadline := time.Now().Add(8 * time.Second)
	// 1. Wait for the security probe to finish.
	secure := false
	for time.Now().Before(deadline) {
		if web.IsDestroyed() || !a.htmlGenCurrent(gen) {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		res, err := web.Page().EvalContext(ctx, "window.__dmStatus || 'checking'")
		cancel()
		if err == nil {
			st := fmt.Sprint(res)
			if st == "secure" {
				secure = true
				break
			}
			if st == "leak" {
				break
			}
		}
		time.Sleep(120 * time.Millisecond)
	}
	if !secure {
		r.htmlMu.Lock()
		if r.htmlGen == gen {
			r.htmlErr = "无法确认联网/本地文件访问已被拦截，已停用 HTML 沙盒运行"
			r.htmlRunning = false
			r.htmlWeb = nil
			r.htmlGen++
		}
		r.htmlMu.Unlock()
		if !web.IsDestroyed() {
			web.Destroy()
		}
		a.redraw()
		return
	}
	// 2. Insert the user's document only after the probe passed.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	_, _ = web.Page().EvalContext(ctx, "window.__dmLoad("+jsString(source)+"); setTimeout(window.__dmMeasure, 120)")
	cancel()
	r.htmlMu.Lock()
	if r.htmlGen == gen {
		r.htmlSecure = true
	}
	r.htmlMu.Unlock()
	a.redraw()

	// 3. Poll height and enforce offscreen release.
	lastH := float32(120)
	missed := 0
	for {
		time.Sleep(350 * time.Millisecond)
		if web.IsDestroyed() || !a.htmlGenCurrent(gen) {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		res, err := web.Page().EvalContext(ctx, "(function(){try{window.__dmMeasure()}catch(e){}; return window.__dmHeight||0})()")
		cancel()
		if err == nil {
			if f, ok := toFloatAny(res); ok {
				h := clampFloat(float32(f), 80, rendererHTMLHeightMax)
				if h != lastH {
					lastH = h
					r.htmlMu.Lock()
					if r.htmlGen == gen {
						r.htmlHeight = h
					}
					r.htmlMu.Unlock()
					a.redraw()
				}
			}
		}
		r.htmlMu.Lock()
		lastSeen := r.htmlLastSeen
		r.htmlMu.Unlock()
		if time.Since(lastSeen) > 2600*time.Millisecond {
			missed++
			if missed >= 2 {
				// Scrolled far away: release the WebView to keep memory low.
				a.destroyHTMLSandbox(true)
				return
			}
		} else {
			missed = 0
		}
	}
}

func toFloatAny(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case string:
		var f float64
		if _, err := fmt.Sscanf(strings.TrimSpace(n), "%f", &f); err == nil {
			return f, true
		}
	}
	return 0, false
}

func (a *App) htmlGenCurrent(gen int) bool {
	r := a.rend
	r.htmlMu.Lock()
	defer r.htmlMu.Unlock()
	return r.htmlGen == gen && r.htmlRunning
}

func (a *App) destroyHTMLSandbox(paused bool) {
	r := a.rend
	r.htmlMu.Lock()
	web := r.htmlWeb
	r.htmlWeb = nil
	r.htmlRunning = false
	r.htmlSecure = false
	r.htmlGen++
	if paused {
		r.htmlPaused = true
	} else {
		r.htmlPaused = false
		r.htmlHash = ""
	}
	r.htmlMu.Unlock()
	if web != nil && !web.IsDestroyed() {
		web.Destroy()
	}
}

func (a *App) renderHTMLPreview(c *ui.Context, p palette, st *rendererUIState, e *rendererEntry, expanded bool, uiKey string) {
	r := a.rend
	r.htmlMu.Lock()
	running := r.htmlRunning && r.htmlHash == e.key
	secure := r.htmlSecure
	web := r.htmlWeb
	height := r.htmlHeight
	errMsg := r.htmlErr
	paused := r.htmlPaused && r.htmlHash == e.key
	if running {
		r.htmlLastSeen = time.Now()
	}
	r.htmlMu.Unlock()
	if errMsg != "" && !running {
		ui.Column(c).FillWidth().Padding(14, 14, 14, 14).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, iconAlert).Size(15, 15).TextColor(p.warn)
				ui.Text(c, errMsg).FontSize(12).LineHeight(1.5).TextColor(p.muted)
			})
			ui.Text(c, "已保留上方源码，不会运行该页面。").FontSize(11.5).TextColor(p.faint)
		})
		return
	}
	if !running || web == nil {
		if a.rend.autoRunHTML && !a.rend.autoRanHTML && errMsg == "" {
			a.rend.autoRanHTML = true
			a.runHTMLSandbox(e.key, e.source)
			a.rendererLoading(c, p, "正在验证隔离并启动沙盒…", 120)
			return
		}
		ui.Column(c).FillWidth().Padding(16, 16, 16, 16).Gap(10).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				iconBox := ui.Box(c).Size(34, 34).Radius(10).Background(p.accent.Alpha(0.12)).Center()
				iconBox.Children(func() {
					ui.Icon(c, iconPlay).Size(15, 15).TextColor(p.accent)
				})
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					title := "HTML 沙盒（点击运行）"
					if paused {
						title = "HTML 沙盒已暂停（离开屏幕已释放内存）"
					}
					ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(p.text)
					ui.Text(c, "默认不运行。运行在独立无痕 WebView 中：禁止网络、本地文件、弹窗、跳转和下载，不暴露任何原生接口。").FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
				})
			})
			ui.Row(c).Gap(8).Children(func() {
				softButton(c, p, "运行", true, func() {
					a.runHTMLSandbox(e.key, e.source)
				})
				if paused {
					ui.Text(c, "再次点击运行会重新创建沙盒").FontSize(11).TextColor(p.faint)
				}
			})
		})
		return
	}
	// Running: show the WebView and controls.
	if running {
		c.After(700 * time.Millisecond)
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Padding(0, 10, 0, 8).Children(func() {
		ui.Row(c).Height(22).Padding(0, 8).Radius(11).AlignItems(ui.Center).Gap(4).Background(p.ok.Alpha(0.12)).Children(func() {
			ui.Icon(c, iconCheck).Size(10, 10).TextColor(p.ok)
			status := "沙盒中运行 · 已断网"
			if !secure {
				status = "正在验证隔离…"
			}
			ui.Text(c, status).FontSize(10.5).FontWeight(560).TextColor(p.ok)
		})
		ui.Text(c, fmt.Sprintf("高度 %d", int(height))).FontSize(10.5).TextColor(p.faint)
		ui.Spacer(c)
		a.rendererToolButton(c, p, iconRefresh, "重载", "重新加载页面", func() {
			a.runHTMLSandbox(e.key, e.source)
		})
		a.rendererToolButton(c, p, iconStop, "停止", "停止并销毁沙盒", func() {
			a.destroyHTMLSandbox(false)
			a.redraw()
		})
	})
	if web != nil && !web.IsDestroyed() {
		ui.WebView(c, web).FillWidth().Height(height)
	}
	_ = html.EscapeString
}
