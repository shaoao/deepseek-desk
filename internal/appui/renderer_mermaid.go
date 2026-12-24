package appui

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func mermaidHarnessHTML() string {
	js := string(mermaidJS)
	// The embedded bundle is trusted local code; the diagram source is passed
	// as a quoted JS string, never interpolated into HTML.
	return `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; font-src data:">` +
		`<style>html,body{margin:0;padding:0;background:transparent;font-family:-apple-system,BlinkMacSystemFont,'PingFang SC',sans-serif}#out{display:inline-block}</style></head><body><div id="out"></div><script>` + js + `</script><script>` +
		`
window.__dmReady = true;
// Mermaid's mindmap grammar rejects a node whose whole label is the reserved
// word "mindmap" (e.g. a diagram comparing "flowchart / gantt / mindmap").
// Rewrite only those lines to explicit node syntax so the text renders.
function dmSanitizeMindmap(code) {
  if (!/^\s*mindmap\b/.test(code)) return code;
  const lines = code.split(/\r?\n/);
  for (let i = 1; i < lines.length; i++) {
    const m = lines[i].match(/^(\s*)mindmap\s*$/i);
    if (m) lines[i] = m[1] + 'dm_node_mm[' + lines[i].trim() + ']';
  }
  return lines.join('\n');
}
window.__dmRender = async function(code, dark, boost) {
  try {
    code = dmSanitizeMindmap(code);
    mermaid.initialize({
      startOnLoad: false, securityLevel: 'strict',
      theme: 'base',
      htmlLabels: false, flowchart: { htmlLabels: false, useMaxWidth: false, curve: 'basis', nodeSpacing: 42, rankSpacing: 54, padding: 10 },
      sequence: { useMaxWidth: false, actorFontSize: 14, messageFontSize: 14, noteFontSize: 13, mirrorActors: false },
      themeCSS: '.node rect, .cluster rect { rx: 10px; ry: 10px; } * { filter: none !important; } .edgeLabel rect { opacity: 0.92; } .mindmap-node > rect, .mindmap-node > path, .mindmap-node > circle, .mindmap-node > polygon { stroke-width: 1.5px; }',
      gantt: { useMaxWidth: false, useWidth: 780, axisFormat: '%m-%d', tickInterval: '1day' },
      class: { htmlLabels: false }, mindmap: { htmlLabels: false },
      themeVariables: dark ? { background: 'transparent', primaryColor: '#1c2b40', primaryBorderColor: '#3b82f6', primaryTextColor: '#f5f5f7', secondaryColor: '#2b2140', tertiaryColor: '#262629', textColor: '#f5f5f7', lineColor: '#98989f', mainBkg: '#1c2b40', nodeBorder: '#3b82f6', clusterBkg: '#161618', clusterBorder: '#38383d', edgeLabelBackground: '#262629', fontFamily: '-apple-system,BlinkMacSystemFont,PingFang SC,sans-serif', fontSize: '15px', actorBkg: '#1c2b40', actorBorder: '#3b82f6', actorTextColor: '#f5f5f7', actorLineColor: '#48484a', signalColor: '#c7c7cc', signalTextColor: '#f5f5f7', labelBoxBkgColor: '#262629', labelBoxBorderColor: '#48484a', labelTextColor: '#f5f5f7', noteBkgColor: '#3b3115', noteBorderColor: '#ffd60a', noteTextColor: '#f5f5f7', activationBkgColor: '#243b5e', activationBorderColor: '#3b82f6', sequenceNumberColor: '#ffffff' } : { background: 'transparent', primaryColor: '#eef5ff', primaryBorderColor: '#4d94ff', primaryTextColor: '#1d1d1f', secondaryColor: '#f4eeff', tertiaryColor: '#f5f5f7', textColor: '#1d1d1f', lineColor: '#7d7d85', mainBkg: '#eef5ff', nodeBorder: '#4d94ff', clusterBkg: '#f8f9fb', clusterBorder: '#d8dce3', edgeLabelBackground: '#ffffff', fontFamily: '-apple-system,BlinkMacSystemFont,PingFang SC,sans-serif', fontSize: '15px', actorBkg: '#eef5ff', actorBorder: '#4d94ff', actorTextColor: '#1d1d1f', actorLineColor: '#c7c7cc', signalColor: '#3a3a3c', signalTextColor: '#1d1d1f', labelBoxBkgColor: '#f5f5f7', labelBoxBorderColor: '#d2d2d7', labelTextColor: '#1d1d1f', noteBkgColor: '#fff7e0', noteBorderColor: '#ffd60a', noteTextColor: '#1d1d1f', activationBkgColor: '#d6e8ff', activationBorderColor: '#4d94ff', sequenceNumberColor: '#ffffff', cScale0: '#4d94ff', cScale1: '#64d2ff', cScale2: '#30d158', cScale3: '#ff9f0a', cScale4: '#af52de', cScale5: '#ff2d55', cScale6: '#5856d6', cScale7: '#32ade6', cScale8: '#40cbe0', cScale9: '#5ac8fa' }
    });
    const id = 'dm' + (++window.__dmSeq || (window.__dmSeq = 1));
    const res = await mermaid.render(id, code);
    const svg = res.svg || '';
    const holder = document.createElement('div');
    holder.innerHTML = svg;
    document.body.appendChild(holder);
    const svgEl = holder.querySelector('svg');
    if (!svgEl) { holder.remove(); return JSON.stringify({ok:false, error:'Mermaid 没有生成 SVG'}); }
    svgEl.style.maxWidth = 'none';
    svgEl.style.height = 'auto';
    // Prefer Mermaid's own viewBox when it is non-degenerate: getBBox() on
    // sequence diagrams can include invisible lifelines extending far below.
    const vb0 = svgEl.viewBox && svgEl.viewBox.baseVal;
    const vb0Valid = !!(vb0 && vb0.width > 0 && vb0.height > 0);
    let w = vb0Valid ? vb0.width : 0, h = vb0Valid ? vb0.height : 0;
    let bbx = vb0Valid ? vb0.x : 0, bby = vb0Valid ? vb0.y : 0;
    try {
      const bb = svgEl.getBBox();
      if (!vb0Valid && bb.width > 0 && bb.height > 0) {
        bbx = bb.x; bby = bb.y; w = bb.width; h = bb.height;
      }
    } catch (e) {}
    const vb = vb0;
    const vbValid = vb0Valid;
    if (vbValid) {
      svgEl.setAttribute('viewBox', vb.x + ' ' + vb.y + ' ' + vb.width + ' ' + vb.height);
    }
    if (!vbValid && w > 0 && h > 0) {
      // Mermaid's Gantt renderer can emit viewBox="0 0 0 220" when layout
      // width is measured before styles settle; the SVG then rasterizes to
      // an empty bitmap. Rebuild the viewBox from the real bounding box
      // (including negative x/y from D3's transform) so it renders fully.
      svgEl.setAttribute('viewBox', bbx + ' ' + bby + ' ' + w + ' ' + h);
    }
    if ((!w || !h) && vbValid) { w = vb.width; h = vb.height; }
    if (!w || !h) { w = parseFloat(svgEl.getAttribute('width')) || 720; h = parseFloat(svgEl.getAttribute('height')) || 420; }
    // Drop any hardcoded pixel dimensions so our bitmap scales cleanly.
    svgEl.removeAttribute('style');
    svgEl.style.background = 'transparent';
    svgEl.setAttribute('width', w);
    svgEl.setAttribute('height', h);
    const bgRects = svgEl.querySelectorAll('rect.background');
    bgRects.forEach(function (r) { r.setAttribute('fill', 'transparent'); r.setAttribute('fill-opacity', '0'); });
    const ratio = Math.min(Math.max((window.devicePixelRatio || 1) * (boost || 1), 1), 4);
    let rw = Math.ceil(w * ratio), rh = Math.ceil(h * ratio);
    // Cap decoded pixels per diagram: 1.6 MP keeps Retina text crisp at the
    // inline width while holding each RGBA bitmap to ~6.4 MB (plus mip levels).
    const maxPix = 1.6e6;
    const f = Math.min(1, Math.sqrt(maxPix / Math.max(1, rw * rh)));
    rw = Math.max(1, Math.floor(rw * f)); rh = Math.max(1, Math.floor(rh * f));
    const canvas = document.createElement('canvas');
    canvas.width = rw; canvas.height = rh;
    const ctx = canvas.getContext('2d');
    const blob = new Blob([svgEl.outerHTML], {type: 'image/svg+xml;charset=utf-8'});
    const url = URL.createObjectURL(blob);
    let rasterOk = false;
    try {
      await new Promise((resolve, reject) => {
        const img = new Image();
        img.onload = () => { try { ctx.drawImage(img, 0, 0, rw, rh); rasterOk = true; resolve(); } catch (e) { reject(e); } };
        img.onerror = () => reject(new Error('位图转换失败'));
        img.src = url;
      });
    } catch (e) {
      rasterOk = false;
    }
    URL.revokeObjectURL(url);
    holder.remove();
    const finalSvg = svgEl.outerHTML;
    return JSON.stringify({ok:true, svg: finalSvg, png: rasterOk ? canvas.toDataURL('image/png') : '', width: w, height: h, ratio: ratio, pixW: rw, pixH: rh, rasterOk: rasterOk});
  } catch (e) {
    return JSON.stringify({ok:false, error: String((e && e.message) || e || '渲染失败')});
  }
};
` + `</script></body></html>`
}

type mermaidAPIResult struct {
	OK       bool    `json:"ok"`
	Err      string  `json:"error"`
	SVG      string  `json:"svg"`
	PNG      string  `json:"png"`
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
	Ratio    float64 `json:"ratio"`
	PixW     int     `json:"pixW"`
	PixH     int     `json:"pixH"`
	RasterOK bool    `json:"rasterOk"`
}

func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func (a *App) scheduleMermaid(key, source string, dark bool) {
	r := a.rend
	if a.win == nil || a.win.IsDestroyed() {
		return
	}
	boost := float32(1)
	if st := r.uiState(key); st.zoomAsked >= 2 {
		boost = 2
	}
	qkey := fmt.Sprintf("%s|%v|%.0f", key, dark, boost)
	r.jobMu.Lock()
	if r.queued[qkey] {
		r.jobMu.Unlock()
		return
	}
	r.queued[qkey] = true
	r.mermGen++
	if r.mermIdle != nil {
		r.mermIdle.Stop()
		r.mermIdle = nil
	}
	r.jobMu.Unlock()
	job := rendererJob{key: key, kind: rendererKindMermaid, source: source, dark: dark, boost: boost}
	select {
	case r.mermQ <- job:
	default:
		go func() { r.mermQ <- job }()
	}
}

func (a *App) ensureMermaidWeb() (*mygo.WebView, error) {
	r := a.rend
	r.jobMu.Lock()
	web := r.mermWeb
	r.jobMu.Unlock()
	if web != nil && !web.IsDestroyed() {
		return web, nil
	}
	rules, _ := mygo.CompileContentRules("deepmac-mermaid", `[{"trigger":{"url-filter":"^https?://"},"action":{"type":"block"}},{"trigger":{"url-filter":"^file://"},"action":{"type":"block"}},{"trigger":{"url-filter":"^ftp://"},"action":{"type":"block"}}]`)
	web, err := a.win.NewWebView(mygo.WebViewOptions{
		URL:             "about:blank",
		BackgroundColor: "transparent",
		Page: mygo.PageOptions{
			Session:      mygo.NewEphemeralSession(),
			Untrusted:    true,
			NoBridge:     true,
			ContentRules: []*mygo.ContentRules{rules},
		},
	})
	if err != nil {
		return nil, err
	}
	r.jobMu.Lock()
	r.mermWeb = web
	r.mermHarnessLoaded = false
	r.mermJobs = 0
	r.jobMu.Unlock()
	return web, nil
}

func (a *App) loadMermaidHarness(web *mygo.WebView) error {
	r := a.rend
	r.jobMu.Lock()
	if r.mermHarnessLoaded {
		r.jobMu.Unlock()
		return nil
	}
	r.jobMu.Unlock()
	web.Page().LoadHTML(mermaidHarnessHTML(), "about:blank")
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(80 * time.Millisecond)
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		res, err := web.Page().EvalContext(ctx, "typeof window.__dmRender === 'function' ? 'ready' : 'wait'")
		cancel()
		if err == nil && fmt.Sprint(res) == "ready" {
			r.jobMu.Lock()
			r.mermHarnessLoaded = true
			r.jobMu.Unlock()
			return nil
		}
	}
	return fmt.Errorf("渲染引擎加载失败")
}

func (r *rendererRuntime) mermaidWorker() {
	a := r.app
	for job := range r.mermQ {
		r.jobMu.Lock()
		delete(r.queued, fmt.Sprintf("%s|%v|%.0f", job.key, job.dark, job.boost))
		viewing := r.mermViewOpen
		r.jobMu.Unlock()
		if viewing {
			// Keep the job queued until the interactive viewer closes.
			time.Sleep(150 * time.Millisecond)
			r.jobMu.Lock()
			r.queued[fmt.Sprintf("%s|%v|%.0f", job.key, job.dark, job.boost)] = true
			r.jobMu.Unlock()
			go func(j rendererJob) { r.mermQ <- j }(job)
			continue
		}
		a.runMermaidJobSafely(job)
		// WebKit's JSC heap holds the whole Mermaid bundle plus every parsed
		// SVG/DOM node. Recycle the hidden renderer after a small batch so a
		// long answer with many diagrams cannot grow its heap without bound.
		a.maybeRecycleMermaidWeb()
		r.jobMu.Lock()
		if len(r.mermQ) == 0 && !r.mermViewOpen {
			r.mermGen++
			gen := r.mermGen
			r.mermIdle = time.AfterFunc(5*time.Second, func() {
				r.jobMu.Lock()
				if gen != r.mermGen || len(r.mermQ) > 0 || r.mermViewOpen {
					r.jobMu.Unlock()
					return
				}
				web := r.mermWeb
				r.mermWeb = nil
				r.mermHarnessLoaded = false
				r.jobMu.Unlock()
				if web != nil && !web.IsDestroyed() {
					web.Destroy()
				}
			})
		}
		r.jobMu.Unlock()
	}
}

// runMermaidJobSafely turns a panic on malformed diagram input into a normal
// renderer error instead of taking down the app from the worker goroutine.
func (a *App) runMermaidJobSafely(job rendererJob) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[mermaid] recovered panic: %v\n%s", r, debug.Stack())
			a.rendererSetStatus(job.key, rendererErr, "图表渲染出错，可点「让模型修复」重试")
		}
	}()
	a.processMermaidJob(job)
}

// maybeRecycleMermaidWeb destroys the shared renderer WebView after a few
// diagrams, or when it has been idle, releasing its JavaScript heap.
func (a *App) maybeRecycleMermaidWeb() {
	r := a.rend
	r.jobMu.Lock()
	r.mermJobs++
	if r.mermJobs < 6 || r.mermViewOpen || len(r.mermQ) > 0 {
		r.jobMu.Unlock()
		return
	}
	web := r.mermWeb
	r.mermWeb = nil
	r.mermHarnessLoaded = false
	r.mermJobs = 0
	if r.mermIdle != nil {
		r.mermIdle.Stop()
		r.mermIdle = nil
	}
	r.jobMu.Unlock()
	if web != nil && !web.IsDestroyed() {
		web.Destroy()
	}
}

func (a *App) processMermaidJob(job rendererJob) {
	web, err := a.ensureMermaidWeb()
	if err != nil {
		a.rendererSetStatus(job.key, rendererErr, "无法创建离线渲染引擎："+err.Error())
		return
	}
	if err := a.loadMermaidHarness(web); err != nil {
		a.rendererSetStatus(job.key, rendererErr, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	js := fmt.Sprintf("window.__dmRender(%s, %v, %v)", jsString(job.source), job.dark, job.boost)
	res, err := web.Page().EvalContext(ctx, js)
	cancel()
	if err != nil {
		a.rendererSetStatus(job.key, rendererErr, "渲染超时或失败，可点「让模型修复」重试")
		return
	}
	raw := fmt.Sprint(res)
	if s, ok := res.(string); ok {
		raw = s
	}
	var out mermaidAPIResult
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		a.rendererSetStatus(job.key, rendererErr, "渲染结果无法解析")
		return
	}
	if !out.OK {
		msg := strings.TrimSpace(out.Err)
		if msg == "" {
			msg = "Mermaid 语法有误"
		}
		a.rendererSetStatus(job.key, rendererErr, truncateText(msg, 180))
		return
	}
	if out.Width <= 0 || out.Height <= 0 {
		out.Width, out.Height = 720, 420
	}
	if out.Width > 4000 || out.Height > 4000 {
		f := 4000 / maxFloat64(out.Width, out.Height)
		out.Width *= f
		out.Height *= f
	}
	var img *mermaidImage
	if out.RasterOK && strings.TrimSpace(out.PNG) != "" {
		png, derr := decodeBase64PNG(out.PNG)
		if derr == nil {
			bm, berr := ui.DecodeBitmap(png)
			if berr == nil {
				img = &mermaidImage{bitmap: bm, png: png, scale: float32(out.Ratio), w: float32(out.Width), h: float32(out.Height), pixW: out.PixW, pixH: out.PixH}
			}
		}
	}
	a.rendererSetResult(job.key, func(e *rendererEntry) {
		if e.merm == nil {
			e.merm = &mermaidResult{images: map[bool]*mermaidImage{}}
		}
		m := e.merm
		m.svg = out.SVG
		m.kind = mermaidGraphKind(job.source)
		before := e.bytes
		if img != nil {
			if old := m.images[job.dark]; old != nil && old.bitmap != nil {
				old.bitmap.ReleasePixels()
			}
			m.images[job.dark] = img
			m.viewWeb = false
			e.bytes = 0
			for _, im := range m.images {
				if im != nil && im.bitmap != nil {
					// Count the decoded RGBA pixels of the base bitmap plus the
					// mip levels the renderer keeps for smooth downscaling, and
					// the retained PNG bytes, so the budget reflects real heap.
					px := im.pixW * im.pixH
					if px <= 0 {
						px = int(im.w*im.h*im.scale*im.scale) + 1
					}
					e.bytes += px*4 + px*4/3 + len(im.png)
				}
			}
			if e.bytes < 0 {
				e.bytes = 0
			}
		} else {
			m.viewWeb = true
		}
		_ = before
		e.status = rendererOK
		e.err = ""
	})
	reclaimMemory()
}

func mermaidGraphKind(source string) string {
	s := strings.ToLower(strings.TrimSpace(source))
	if i := strings.IndexAny(s, "\r\n"); i > 0 {
		s = strings.TrimSpace(s[:i])
	}
	switch {
	case strings.HasPrefix(s, "mindmap"):
		return "mindmap"
	case strings.HasPrefix(s, "timeline"):
		return "timeline"
	case strings.HasPrefix(s, "gantt"):
		return "gantt"
	case strings.HasPrefix(s, "sequencediagram"):
		return "sequence"
	case strings.HasPrefix(s, "classdiagram"):
		return "class"
	}
	return "flow"
}

func maxFloat64(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func (a *App) renderMermaidPreview(c *ui.Context, p palette, st *rendererUIState, e *rendererEntry, expanded bool, uiKey string) {
	if e.merm == nil {
		a.rendererLoading(c, p, "", 168)
		return
	}
	dark := p.dark
	im := e.merm.images[dark]
	if im == nil || im.bitmap == nil {
		if e.merm.viewWeb {
			card := ui.Column(c).Key("mermaid-web-fallback").FillWidth().Padding(16, 16, 16, 16).Gap(10)
			rendererCardFrame(card, p, 20)
			card.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Icon(c, iconAlert).Size(15, 15).TextColor(p.warn)
					ui.Text(c, "这张图更适合在交互视图中查看").FontSize(12.5).LineHeight(1.5).TextColor(p.muted)
				})
				ui.Row(c).Gap(8).Children(func() {
					softButton(c, p, "交互查看", true, func() {
						a.mermaidOpenWebView(e.key, e.source, dark)
					})
				})
			})
			return
		}
		// Light/dark switch: ask the worker for the other palette on demand.
		a.scheduleMermaid(e.key, e.source, dark)
		a.rendererLoading(c, p, "", 168)
		return
	}

	// Ask for a sharper bitmap once the user zooms far enough in.
	if st.zoom >= 2.2 && st.zoomAsked < 2 && im.scale < 1.9 {
		st.zoomAsked = 2
		a.scheduleMermaid(e.key, e.source, dark)
	}
	// Draw in logical DIPs; the diagram fills the card width so text stays
	// crisp and readable, and the viewer keeps the whole area for the image.
	viewportH := float32(300)
	if expanded {
		viewportH = 480
	}
	if im.w > 0 && im.h > 0 {
		h := im.h * minFloat32(1, 720/im.w)
		viewportH = clampFloat(h+38, 240, 460)
		if expanded {
			viewportH = clampFloat(h+38, 260, 700)
		}
	}

	card := ui.Column(c).Key("mermaid-card:"+e.key+":"+uiKey).FillWidth().Padding(16, 18, 12, 18).Gap(10)
	cardSurfaceStyle(card, p, p.accent)
	if !rendererReduceMotion(c) {
		card.Transition(ui.ElementTransition{
			Duration: 240 * time.Millisecond, Ease: ui.EaseOut,
			Enter: &ui.Motion{Opacity: 0, Y: 6},
		})
	}
	renderCanvas := func() {
		box := ui.Box(c).Key("mermaid-view:"+e.key+":"+uiKey).FillWidth().Height(viewportH).
			Background(rendererSurfaceColor(p)).Border(1, p.border).Radius(16).
			Shadow(0, 8, 24, 0, rendererShadow(p)).Clip()
		box.Draw(func(pt *ui.Painter, r ui.Rect) {
			bw, bh := im.w, im.h
			if bw <= 0 || bh <= 0 {
				bw, bh = 720, 420
			}
			inner := ui.Rect{X: r.X + 14, Y: r.Y + 14, W: r.W - 28, H: r.H - 28}
			if inner.W < 40 || inner.H < 40 {
				inner = r
			}
			fit := minFloat32(inner.W/bw, inner.H/bh)
			if fit > 2 {
				fit = 2
			}
			if fit <= 0 {
				fit = 0.2
			}
			// Clip in the painter as well as on the element: custom Draw callbacks
			// paint after the element clip, so zoomed or unusual-aspect diagrams
			// could otherwise spill below the rounded card.
			pt.Clip(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, 16, func() {
				sc := fit * st.zoom
				dw, dh := bw*sc, bh*sc
				dx := inner.X + (inner.W-dw)/2 + st.panX
				dy := inner.Y + (inner.H-dh)/2 + st.panY
				pt.Image(im.bitmap, ui.Rect{X: dx, Y: dy, W: dw, H: dh}, ui.Contain)
			})
		})
		// Floating toolbar: hidden until the pointer rests on the diagram (or a
		// zoom/menu is active), revealed with a soft opacity spring so the diagram
		// stays the focus while controls remain one hover away.
		tbBg := ui.RGBA(28, 28, 32, 0.84)
		tbBorder := ui.RGBA(255, 255, 255, 0.13)
		tbHover := ui.RGBA(255, 255, 255, 0.15)
		tbFg := ui.Hex("#f2f2f4")
		menuBg := ui.Hex("#232327")
		if !p.dark {
			tbBg = ui.RGBA(255, 255, 255, 0.88)
			tbBorder = ui.RGBA(0, 0, 0, 0.10)
			tbHover = ui.RGBA(0, 0, 0, 0.07)
			tbFg = ui.Hex("#1d1d1f")
			menuBg = ui.Hex("#ffffff")
		}
		box.Children(func() {
			// Input layer is a sibling UNDER the floating controls, so button
			// clicks are handled by the buttons instead of being swallowed by the
			// diagram's own pointer handler (which made zoom/download inert).
			hit := ui.Box(c).Key("mermaid-hit:" + e.key + ":" + uiKey).
				Absolute().Left(0).Top(0).Right(0).Bottom(0).Cursor(ui.CursorPointer)
			hit.HandleInput(func(ev ui.InputEvent) bool {
				switch ev.Kind {
				case ui.InputZoom:
					old := st.zoom
					nz := clampFloat(st.zoom*ev.Scale, 0.5, 6)
					if old > 0 {
						r := nz / old
						st.panX = ev.X - (ev.X-st.panX)*r
						st.panY = ev.Y - (ev.Y-st.panY)*r
					}
					st.zoom = nz
					return true
				case ui.InputScroll:
					// Cmd + scroll zooms; a plain wheel keeps scrolling the chat so
					// diagrams never trap the transcript scroll.
					if ev.Mods == ui.Cmd {
						old := st.zoom
						nz := clampFloat(st.zoom*(1-ev.DY*0.01), 0.5, 6)
						if old > 0 {
							r := nz / old
							st.panX = ev.X - (ev.X-st.panX)*r
							st.panY = ev.Y - (ev.Y-st.panY)*r
						}
						st.zoom = nz
						return true
					}
					return false
				case ui.InputPointerDown:
					if ev.Clicks >= 2 {
						// Double-click opens the full viewer; a single click stays
						// on the page so reading and panning never jump abruptly.
						st.dragOn = false
						st.dragMoved = true
						a.openMermaidLightbox(e.key, e.source, dark, im.bitmap)
						return true
					}
					st.dragOn = true
					st.dragMoved = false
					st.dragX, st.dragY = ev.X, ev.Y
					return true
				case ui.InputPointerMove:
					if st.dragOn && ev.Button == 0 {
						dx, dy := ev.X-st.dragX, ev.Y-st.dragY
						if abs32(dx)+abs32(dy) > 3 {
							st.dragMoved = true
						}
						st.panX += dx
						st.panY += dy
						st.dragX, st.dragY = ev.X, ev.Y
						return true
					}
				case ui.InputPointerUp:
					st.dragOn = false
				}
				return false
			})
			if st.mermMenu {
				catcher := ui.Box(c).Key("merm-catch:" + e.key + ":" + uiKey).
					Absolute().Left(0).Top(0).Right(0).Bottom(0)
				catcher.OnClick(func() {
					st.mermMenu = false
					a.redraw()
				})
			}
			showTools := box.Hovered() || hit.Hovered() || st.mermMenu || st.zoom != 1 || st.panX != 0 || st.panY != 0
			tbTarget := float32(0)
			if showTools {
				tbTarget = 1
			}
			tbAlpha := hit.AnimateTo("merm-tb", tbTarget, motionHover)
			if rendererReduceMotion(c) {
				tbAlpha = tbTarget
			}
			toolbar := ui.Row(c).Key("merm-toolbar:"+e.key+":"+uiKey).Absolute().Right(10).Top(10).
				Height(30).Padding(0, 4, 0, 4).Radius(15).AlignItems(ui.Center).Gap(1).
				Background(tbBg).Border(1, tbBorder).Shadow(0, 8, 22, 0, ui.RGBA(0, 0, 0, 0.28)).
				Opacity(clamp01(tbAlpha)).IgnoreInput(tbAlpha < 0.35)
			toolbar.Children(func() {
				toolBtn := func(key string, icon *ui.SVG, tip string, active bool, onClick func()) {
					b := ui.Box(c).Key("mt:"+key).Size(26, 26).Radius(13).Center().
						Cursor(ui.CursorPointer).Tooltip(tip).Label(tip).OnClick(onClick)
					bgT := ui.Transparent
					if active || b.Hovered() {
						bgT = tbHover
					}
					b.Background(b.AnimateColor("mt-bg", bgT, rendererHoverDur(c))).Children(func() {
						ui.Icon(c, icon).Size(14, 14).TextColor(tbFg)
					})
				}
				toolBtn("out", iconZoomOut, "缩小", false, func() {
					old := st.zoom
					st.zoom = clampFloat(st.zoom/1.25, 0.5, 6)
					if st.zoom < 1.02 {
						st.zoom, st.panX, st.panY = 1, 0, 0
					}
					if st.zoom != old {
						a.redraw()
					}
				})
				toolBtn("in", iconZoomIn, "放大", false, func() {
					st.zoom = clampFloat(st.zoom*1.25, 0.5, 6)
					a.redraw()
				})
				toolBtn("download", iconDownload, "下载", st.mermMenu, func() {
					st.mermMenu = !st.mermMenu
					a.redraw()
				})
				toolBtn("full", iconExpand, "全屏查看（双击）", false, func() {
					a.openMermaidLightbox(e.key, e.source, dark, im.bitmap)
				})
			})
			if st.mermMenu {
				menu := ui.Column(c).Key("merm-menu:"+e.key+":"+uiKey).Absolute().Right(10).Top(46).
					Width(124).Padding(4, 4, 4, 4).Radius(11).Background(menuBg).
					Border(1, tbBorder).Shadow(0, 14, 34, 0, ui.RGBA(0, 0, 0, 0.36)).Gap(1)
				menu.Children(func() {
					items := []struct{ key, label, format string }{
						{"svg", "下载 SVG", "svg"},
						{"png", "下载 PNG", "png"},
						{"code", "下载代码", "code"},
					}
					for _, it := range items {
						it := it
						row := ui.Row(c).Key("mm:"+it.key).Height(28).FillWidth().Padding(0, 8).Radius(7).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(it.label)
						row.Children(func() {
							ui.Text(c, it.label).FontSize(12).FontWeight(500).TextColor(tbFg)
						})
						row.OnClick(func() {
							st.mermMenu = false
							switch it.format {
							case "svg":
								a.rendererExportMermaidFormat(rendererKindMermaid, e.source, dark, "svg")
							case "png":
								a.rendererExportMermaidFormat(rendererKindMermaid, e.source, dark, "png")
							default:
								ts := time.Now().Format("20060102-150405")
								if saved, err := saveRendererFile("deepmac-mermaid-"+ts+".mmd", []byte(e.source)); err == nil {
									a.showToast("已导出到下载文件夹：" + saved)
								} else {
									a.showToast("导出失败")
								}
							}
							a.redraw()
						})
						row.Background(row.AnimateColor("mm-bg", pick(row.Hovered(), tbHover, ui.Transparent), rendererHoverDur(c)))
					}
				})
			}
		})
	}
	card.Children(func() {
		kindLabel := map[string]string{
			"flow": "流程图", "mindmap": "思维导图", "timeline": "时间轴图",
			"gantt": "甘特图", "sequence": "时序图", "class": "类图",
		}[e.merm.kind]
		if kindLabel == "" {
			kindLabel = "流程图"
		}
		zoomTxt := fmt.Sprintf("%.0f%%", st.zoom*100)
		cardHeaderCustom(c, p, "mermaid", kindLabel, "", func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				if st.zoom != 1 {
					// Tap zoom pill to reset view.
					zb := ui.Row(c).Height(24).Padding(0, 8).Radius(12).Background(p.accent.Alpha(0.10)).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("重置缩放").
						OnClick(func() { st.zoom, st.panX, st.panY = 1, 0, 0; a.redraw() })
					zb.Children(func() {
						ui.Text(c, zoomTxt).FontSize(11).FontWeight(600).TextColor(p.accent)
					})
				}
				cardGhostAction(c, p, iconExpand, "全屏", "全屏查看（或双击图表）", func() {
					a.openMermaidLightbox(e.key, e.source, dark, im.bitmap)
				})
			})
		})
		renderCanvas()
		ui.Row(c).FillWidth().Padding(0, 2, 0, 0).Children(func() {
			ui.Text(c, "拖拽平移 · 按住 ⌘ 滚动缩放 · 双击全屏查看").FontSize(11).TextColor(p.faint).MaxLines(1)
		})
	})
}

func minFloat32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func (a *App) mermaidZoomButton(c *ui.Context, p palette, label, tip string, onClick func()) {
	btn := ui.Row(c).Key("mz:"+label).Height(24).Padding(0, 8).Radius(7).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Tooltip(tip).Label(tip).OnClick(onClick)
	bgT := ui.Transparent
	if btn.Hovered() {
		bgT = p.surfaceHov
	}
	btn.Background(btn.AnimateColor("mz-bg", bgT, rendererHoverDur(c))).Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(540).TextColor(p.muted)
	})
}

// ---- interactive WebView fallback (uses the same single Mermaid WebView) ----

func (a *App) mermaidOpenWebView(key, source string, dark bool) {
	r := a.rend
	if a.win == nil || a.win.IsDestroyed() {
		a.showToast("窗口不可用")
		return
	}
	web, err := a.ensureMermaidWeb()
	if err != nil {
		a.showToast("无法创建 WebView")
		return
	}
	page := `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; font-src data:">` +
		`<style>html,body{margin:0;height:100%;overflow:auto;background:` + map[bool]string{true: "#17171a", false: "#ffffff"}[dark] + `;font-family:-apple-system,'PingFang SC',sans-serif}#out{padding:20px;display:flex;justify-content:center}#out svg{max-width:100%;height:auto}</style></head><body><div id="out"></div><script>` + string(mermaidJS) + `</script><script>` +
		`mermaid.initialize({startOnLoad:false,securityLevel:'strict',htmlLabels:false,theme:` + map[bool]string{true: "'dark'", false: "'default'"}[dark] + `});mermaid.render('dmview',` + jsString(source) + `).then(r=>{document.getElementById('out').innerHTML=r.svg;}).catch(e=>{document.getElementById('out').textContent='渲染失败：'+e.message;});</script></body></html>`
	web.Page().LoadHTML(page, "about:blank")
	r.jobMu.Lock()
	r.mermViewOpen = true
	r.mermHarnessLoaded = false
	r.mermViewTitle = "Mermaid 交互查看"
	r.jobMu.Unlock()
	a.redraw()
}

func (a *App) mermaidCloseWebView() {
	r := a.rend
	r.jobMu.Lock()
	r.mermViewOpen = false
	r.mermHarnessLoaded = false
	r.mermJobs = 0
	web := r.mermWeb
	r.jobMu.Unlock()
	if web != nil && !web.IsDestroyed() {
		// Reset the shared renderer page for the next queued raster job.
		web.Page().LoadHTML(mermaidHarnessHTML(), "about:blank")
		r.jobMu.Lock()
		r.mermHarnessLoaded = true
		r.jobMu.Unlock()
	}
	a.redraw()
}

// rendererMermaidViewOverlay shows the single shared Mermaid WebView when a
// diagram could not be rasterized reliably.
func (a *App) rendererMermaidViewOverlay(c *ui.Context, p palette) {
	r := a.rend
	r.jobMu.Lock()
	open := r.mermViewOpen
	web := r.mermWeb
	r.jobMu.Unlock()
	if !open {
		return
	}
	layer := ui.Column(c).Key("mermaid-web-layer").Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Background(p.bg.Alpha(0.72)).Focusable().AutoFocus()
	layer.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEscape {
			a.mermaidCloseWebView()
			return true
		}
		return false
	})
	layer.Children(func() {
		ui.Column(c).Absolute().Left(24).Right(24).Top(24).Bottom(24).Background(p.bg).
			Border(1, p.borderStrong).Radius(16).Clip().Children(func() {
			ui.Row(c).FillWidth().Height(44).AlignItems(ui.Center).Padding(0, 12, 0, 12).Gap(8).Children(func() {
				ui.Icon(c, rendererKindIcon(rendererKindMermaid)).Size(15, 15).TextColor(p.accent)
				ui.Text(c, "Mermaid 交互查看").FontSize(13).FontWeight(620).TextColor(p.text)
				ui.Text(c, "离线沙盒 · 无网络").FontSize(11).TextColor(p.faint)
				ui.Spacer(c)
				softButton(c, p, "关闭", false, func() { a.mermaidCloseWebView() })
			})
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			if web != nil && !web.IsDestroyed() {
				ui.WebView(c, web).Grow(1).FillWidth()
			}
		})
	})
}

func htmlEscape(s string) string { return html.EscapeString(s) }
func runeLen(s string) int       { return utf8.RuneCountInString(s) }
func itoa(n int) string          { return strconv.Itoa(n) }
