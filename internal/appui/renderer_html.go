package appui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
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
<style>html,body{margin:0;padding:0;background:transparent;overflow:hidden}html,body{height:100%}iframe{border:0;width:100%;display:block;height:120px;background:transparent}</style>
</head><body><iframe id="frame" sandbox="allow-scripts allow-same-origin" referrerpolicy="no-referrer"></iframe>
<script>
window.__dmStatus='checking'; window.__dmHeight=120; window.__dmPanel=false;
window.__dmSetPanel=function(on){
  window.__dmPanel=!!on;
  const f=document.getElementById('frame');
  const h=document.documentElement, b=document.body;
  if(on){ h.style.height='100%'; b.style.height='100%'; b.style.display='flex'; b.style.flexDirection='column'; f.style.height='100%'; f.style.width='100%'; f.style.flex='1 1 auto'; }
  else { h.style.height=''; b.style.height=''; b.style.display=''; b.style.flexDirection=''; f.style.height='120px'; f.style.width='100%'; f.style.flex=''; try{window.__dmMeasure();}catch(e){} }
};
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
  if (window.__dmPanel) return;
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

func (a *App) runHTMLSandbox(hash, source string) { a.runHTMLSandboxIn(hash, source, "inline") }

func (a *App) runHTMLSandboxIn(hash, source, mode string) {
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
		r.htmlMode = mode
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
		r.htmlMode = mode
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
	r.htmlMode = mode
	r.htmlGen++
	gen := r.htmlGen
	r.htmlMu.Unlock()

	go a.monitorHTMLSandbox(web, hash, source, gen, mode)
	a.redraw()
}

func (a *App) monitorHTMLSandbox(web *mygo.WebView, hash, source string, gen int, mode string) {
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
	if mode == "panel" {
		_, _ = web.Page().EvalContext(ctx, "try{window.__dmSetPanel(true)}catch(e){}; window.__dmLoad("+jsString(source)+");")
	} else {
		_, _ = web.Page().EvalContext(ctx, "window.__dmLoad("+jsString(source)+"); setTimeout(window.__dmMeasure, 120)")
	}
	cancel()
	r.htmlMu.Lock()
	if r.htmlGen == gen {
		r.htmlSecure = true
	}
	r.htmlMu.Unlock()
	a.redraw()

	if mode == "panel" {
		// Panel mode fills the right-side viewport; the iframe scrolls itself.
		for {
			time.Sleep(500 * time.Millisecond)
			if web.IsDestroyed() || !a.htmlGenCurrent(gen) {
				return
			}
		}
	}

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
	web := r.htmlWeb
	height := r.htmlHeight
	errMsg := r.htmlErr
	panelOpen := r.previewOpen
	otherRunning := r.htmlRunning && r.htmlHash != e.key
	if running {
		r.htmlLastSeen = time.Now()
	}
	r.htmlMu.Unlock()
	if errMsg != "" && !running {
		a.rendererHTMLNotice(c, p, errMsg, e.key, e.source)
		return
	}
	if running && web != nil && !web.IsDestroyed() {
		if !panelOpen {
			c.After(700 * time.Millisecond)
		}
		// The isolated WebView itself is the rendered content: no badge, no
		// toolbar, no security copy. An html-app block fills directly in place.
		ui.WebView(c, web).FillWidth().Height(height)
		return
	}
	if !panelOpen && !otherRunning {
		// Direct rendering: start the isolated sandbox automatically.
		a.runHTMLSandboxIn(e.key, e.source, "inline")
		a.rendererHTMLSkeleton(c, p, height, nil)
		return
	}
	var openPanel func()
	if otherRunning && !panelOpen {
		openPanel = func() { a.openHTMLPreviewPanel(e.source) }
	}
	a.rendererHTMLSkeleton(c, p, height, openPanel)
}

// rendererHTMLSkeleton is the quiet loading surface shown while the isolated
// WebView spins up or while another HTML preview owns the single sandbox.
func (a *App) rendererHTMLSkeleton(c *ui.Context, p palette, height float32, onOpen func()) {
	if height < 96 {
		height = 96
	}
	box := ui.Box(c).Key("html-skeleton").FillWidth().Height(height).Background(p.codeBg).Radius(16).
		Center()
	if onOpen != nil {
		box.Cursor(ui.CursorPointer).Label("在右侧预览 HTML").Tooltip("在右侧预览").OnClick(onOpen)
	}
	box.Children(func() {
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			for i := 0; i < 3; i++ {
				breathingDot(c, p, 5, 5, time.Duration(i)*160*time.Millisecond, p.faint)
			}
		})
	})
}

// rendererHTMLNotice shows a calm error state with a retry affordance.
func (a *App) rendererHTMLNotice(c *ui.Context, p palette, msg, key, source string) {
	ui.Column(c).Key("html-notice").FillWidth().Padding(14, 16, 14, 16).Gap(9).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, iconAlert).Size(14, 14).TextColor(p.warn)
			ui.Text(c, msg).FontSize(12).LineHeight(1.5).TextColor(p.muted).Grow(1)
		})
		ui.Row(c).Children(func() {
			softButton(c, p, "重新运行", true, func() {
				a.runHTMLSandboxIn(key, source, "inline")
			})
		})
	})
}

// ---- right-side HTML preview panel ----------------------------------------

func (r *rendererRuntime) previewBounds(winW float32) (float32, float32) {
	minW := float32(340)
	maxW := winW - 300
	if winW < 760 {
		minW = 260
		maxW = winW - 220
	}
	if maxW < minW {
		maxW = winW - 80
		if maxW < 160 {
			maxW = 160
		}
		if minW > maxW {
			minW = maxW
		}
	}
	return minW, maxW
}

// openHTMLPreviewPanel loads an ordinary html code block in a minimal
// right-side sliding panel with a draggable divider. It replaces opening the
// system browser and is available independently of the content renderer
// switch.
func (a *App) openHTMLPreviewPanel(source string) {
	r := a.rend
	if r == nil || a.win == nil || a.win.IsDestroyed() {
		return
	}
	winW := float32(1000)
	if wi, _ := a.win.ContentSize(); wi > 0 {
		winW = float32(wi)
	}
	minW, maxW := r.previewBounds(winW)
	if r.previewWidth <= 0 {
		r.previewWidth = clampFloat(winW*0.46, minW, maxW)
	}
	r.previewWidth = clampFloat(r.previewWidth, minW, maxW)
	r.previewOpen = true
	r.previewSource = source
	r.previewHash = rendererHash("html-preview", source)
	a.runHTMLSandboxIn(r.previewHash, source, "panel")
	a.redraw()
}

func (a *App) closeHTMLPreviewPanel() {
	r := a.rend
	if r == nil {
		return
	}
	if r.previewOpen {
		r.previewOpen = false
		r.previewDrag = false
		a.destroyHTMLSandbox(false)
		a.redraw()
	}
}

// htmlPreviewOverlay draws the panel, its 1:1 draggable divider and the
// floating close control directly as window-level siblings so the left
// conversation stays visible and interactive while resizing.
func (a *App) htmlPreviewOverlay(c *ui.Context, p palette) {
	r := a.rend
	if r == nil || !r.previewOpen {
		return
	}
	wi, _ := a.win.ContentSize()
	winW := float32(wi)
	if winW <= 0 {
		return
	}
	minW, maxW := r.previewBounds(winW)
	r.previewWidth = clampFloat(r.previewWidth, minW, maxW)
	w := r.previewWidth
	edge := winW - w

	// Panel.
	panel := ui.Column(c).Key("html-preview-panel").Absolute().Right(0).Top(0).Bottom(0).Width(w).
		Background(p.bg).BorderWidth(0, 0, 0, 1).BorderColor(p.hairline).Focusable().
		Transition(func() ui.ElementTransition {
			if rendererReduceMotion(c) {
				return ui.ElementTransition{Duration: 90 * time.Millisecond, Ease: ui.EaseOut,
					Enter: &ui.Motion{Opacity: 0}, Exit: &ui.Motion{Opacity: 0}, ExitDuration: 70 * time.Millisecond, Position: true}
			}
			return ui.ElementTransition{
				Duration: 280 * time.Millisecond, Ease: ui.EaseOut, Position: true,
				Enter: &ui.Motion{X: 32, Opacity: 0}, Exit: &ui.Motion{X: 32, Opacity: 0},
				ExitDuration: 180 * time.Millisecond,
			}
		}())
	panel.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEscape {
			a.closeHTMLPreviewPanel()
			return true
		}
		return false
	})
	panel.Children(func() {
		r.htmlMu.Lock()
		web := r.htmlWeb
		running := r.htmlRunning && r.htmlHash == r.previewHash
		r.htmlMu.Unlock()
		if running && web != nil && !web.IsDestroyed() {
			ui.WebView(c, web).Fill()
		} else {
			ui.Box(c).Fill().Center().Children(func() {
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					for i := 0; i < 3; i++ {
						breathingDot(c, p, 5, 5, time.Duration(i)*160*time.Millisecond, p.faint)
					}
				})
			})
		}
	})

	// Divider: a hairline with a generous invisible hit target and a quiet
	// capsule grip that reveals on hover/drag.
	handle := ui.Box(c).Key("html-preview-handle").Absolute().Left(edge - 6).Top(0).Width(12).Bottom(0).
		Cursor(ui.CursorResizeEW)
	handle.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Clicks >= 2 {
				r.previewWidth = clampFloat(winW*0.46, minW, maxW)
				return true
			}
			r.previewDrag = true
			// Respect where inside the handle the pointer grabbed: the panel
			// edge keeps its exact offset relative to the pointer.
			r.previewDragGrab = ev.X - (winW - r.previewWidth)
			return true
		case ui.InputPointerMove:
			if r.previewDrag {
				newEdge := ev.X - r.previewDragGrab
				r.previewWidth = clampFloat(winW-newEdge, minW, maxW)
				return true
			}
		case ui.InputPointerUp:
			if r.previewDrag {
				r.previewDrag = false
				return true
			}
		}
		return false
	})
	hovered := handle.Hovered()
	gripAlphaT := float32(0)
	if hovered || r.previewDrag {
		gripAlphaT = 1
	}
	gripAlpha := handle.AnimateTo("grip-a", gripAlphaT, motionHover)
	if rendererReduceMotion(c) {
		gripAlpha = gripAlphaT
	}
	handle.Children(func() {
		ui.Box(c).Key("html-preview-line").Width(1).FillHeight().Background(p.hairline).AlignSelf(ui.Center)
		ui.Box(c).Key("html-preview-grip").Width(4).Height(40).Radius(2).Background(p.borderStrong).
			Absolute().Right(4).Top(0).Bottom(0).AlignSelf(ui.Center).Opacity(0.35 + 0.65*gripAlpha)
	})

	// Floating close control, materialized over the page content. Lives as a
	// window-level sibling anchored to the panel's top-right corner.
	closeBtn := ui.Box(c).Key("html-preview-close").Absolute().Right(14).Top(12).Size(28, 28).Radius(14).
		Center().Cursor(ui.CursorPointer).Label("关闭 HTML 预览（Esc）").Tooltip("关闭预览（Esc）")
	closeBtn.Material(glass.Blur{Radius: 18})
	hoveredClose := closeBtn.Hovered()
	bgT := p.surface.Alpha(0.78)
	if hoveredClose {
		bgT = p.surfaceHov
	}
	closeBtn.Background(closeBtn.AnimateColor("hp-close-bg", bgT, motionHover)).
		Border(1, p.border).OnClick(func() { a.closeHTMLPreviewPanel() })
	closeBtn.Children(func() {
		ui.Icon(c, iconX).Size(12, 12).TextColor(p.muted)
	})
}
