package appui

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"deepmac/internal/model"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Content renderer kinds dispatched from fenced code blocks. Ordinary html and
// json blocks are intentionally not in this list and stay normal code.
const (
	rendererKindMermaid = "mermaid"
	rendererKindChart   = "chart"
	rendererKindHTMLApp = "html-app"
	rendererKindCard    = "card"
)

const rendererCacheBudget = 8 << 20 // 8 MiB of decoded bitmaps/parsed data
const rendererMaxEntries = 16

type rendererStatus int

const (
	rendererPending rendererStatus = iota
	rendererOK
	rendererErr
)

type mermaidImage struct {
	bitmap *ui.Bitmap
	png    []byte
	scale  float32 // raster multiplier relative to logical size
	w, h   float32 // logical size in DIPs
	pixW   int     // actual decoded raster width in pixels
	pixH   int     // actual decoded raster height in pixels
}

type mermaidResult struct {
	svg     string
	images  map[bool]*mermaidImage // keyed by dark
	err     string
	viewWeb bool // graph type needs interactive WebView fallback
	kind    string
}

type rendererEntry struct {
	key       string
	kind      string
	source    string
	status    rendererStatus
	err       string
	createdAt time.Time
	lastFrame uint64
	lastUsed  time.Time
	bytes     int

	// Parsed/render payload (valid when status == rendererOK).
	chart *chartSpec
	card  *cardSpec
	merm  *mermaidResult
}

type rendererUIState struct {
	showSource bool
	// mermaid zoom/pan (logical viewport transform)
	mermMenu   bool
	zoom       float32
	panX, panY float32
	zoomAsked  float32
	dragOn     bool
	dragMoved  bool
	dragX      float32
	dragY      float32
	// chart controls
	chartType      string
	chartW, chartH float32
	legendOff      map[int]bool
	hoverIndex     int
	hoverX         float32
	hoverY         float32
	hoverValid     bool
	// card interactions
	quizPick      map[int]int // question -> option picked
	quizDone      map[int]bool
	quizIndex     int // current question page for multi-question quizzes
	flashFlip     map[int]bool
	timerRun      bool
	timerEnd      int64 // unix ms
	timerRemain   int
	timerNotified bool
	flashIndex    int
	checks        map[int]bool
	faqOpen       map[int]bool
	vals          map[string]float64 // interactive numeric values (mortgage etc.)
	mode          string             // interactive mode/unit choice
	wheelDone     bool
	wheelIndex    int
	wheelRot      float32 // final / resting rotation in degrees
	wheelFrom     float32
	wheelTo       float32
	wheelStart    time.Time
	wheelDur      time.Duration
	wheelSpin     bool
	cardLoaded    bool
	cardHash      string
	palettePick   int
	paletteAt     time.Time
	labelOn       bool
}

type rendererCanvasVersion struct {
	hash   string
	kind   string
	source string
	label  string
}

type rendererJob struct {
	key    string
	kind   string
	source string
	dark   bool
	boost  float32
}

// rendererRuntime holds caches and UI state for content renderers. Cache and
// job fields are guarded by mu; UI-only fields are touched on the UI thread.
type rendererRuntime struct {
	mu sync.Mutex

	cache    map[string]*rendererEntry
	lruOrder []string
	bytes    int

	jobMu             sync.Mutex
	queued            map[string]bool
	mermQ             chan rendererJob
	mermWeb           *mygo.WebView
	mermAt            time.Time
	mermGen           int
	mermIdle          *time.Timer
	mermHarnessLoaded bool
	mermJobs          int // renders handled by the current Mermaid WebView
	mermViewOpen      bool
	mermViewTitle     string

	// HTML preview WebView (single instance, owned by the right panel).
	htmlMu          sync.Mutex
	htmlWeb         *mygo.WebView
	htmlHash        string
	htmlRunning     bool
	htmlErr         string
	htmlKilled      bool
	htmlGen         int
	htmlCapture     *ui.Bitmap // snapshot drawn into the scene while a modal is up
	htmlCaptureHash string
	htmlCaptureAt   time.Time

	// Right-side HTML preview panel opened by the 运行 button on html blocks.
	previewOpen      bool
	previewAnimating bool
	previewWidth     float32
	previewAnimW     float32
	previewAnimVX    float32
	previewAnimLast  time.Time
	previewDrag      bool
	previewDragGrab  float32
	previewSource    string
	previewHash      string

	// Inline HTML component cards ({"type":"html"}): one sandboxed WebView per
	// visible card, created lazily and destroyed once scrolled away.
	inlineMu   sync.Mutex
	inlineWebs map[string]*inlineHTMLView

	htmlSrvMu sync.Mutex
	htmlSrv   *previewServer

	// UI thread state
	frame          uint64
	ui             map[string]*rendererUIState
	copiedAt       map[string]time.Time
	canvasOpen     bool
	canvasWidth    float32
	canvasScroll   ui.ScrollState
	canvasVersions []rendererCanvasVersion
	canvasIdx      int
	canvasDrag     bool
	canvasDragW    float32
	fullscreen     bool
	fullscreenVer  rendererCanvasVersion
	demoOpen       bool
	demoPart       int
	demoOverride   string
	autoRunHTML    bool
	autoRanHTML    bool
	demoScroll     ui.ScrollState
	demoForce      bool

	promptPath string
	lastDark   bool
	app        *App
}

func newRendererRuntime(dataDir string) *rendererRuntime {
	r := &rendererRuntime{
		cache:       map[string]*rendererEntry{},
		queued:      map[string]bool{},
		ui:          map[string]*rendererUIState{},
		copiedAt:    map[string]time.Time{},
		canvasWidth: 440,
		mermQ:       make(chan rendererJob, 32),
		promptPath:  filepath.Join(dataDir, "renderer-prompt.md"),
	}
	return r
}

func (r *rendererRuntime) uiState(key string) *rendererUIState {
	st := r.ui[key]
	if st == nil {
		st = &rendererUIState{zoom: 1, zoomAsked: 1, chartType: "", hoverIndex: -1}
		r.ui[key] = st
	}
	if st.zoom <= 0 {
		st.zoom = 1
	}
	return st
}

func rendererHash(kind, source string) string {
	h := sha256.New()
	_, _ = h.Write([]byte(kind))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(source))
	return hex.EncodeToString(h.Sum(nil))[:20]
}

// copyRendererEntry returns a UI-safe snapshot; parsed payloads are immutable
// once published, so pointers are safe to share.
func (r *rendererRuntime) get(key string) *rendererEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.cache[key]
	if e == nil {
		return nil
	}
	e.lastUsed = time.Now()
	return &rendererEntry{
		key: e.key, kind: e.kind, source: e.source, status: e.status, err: e.err,
		createdAt: e.createdAt, lastFrame: e.lastFrame, chart: e.chart, card: e.card, merm: e.merm,
	}
}

// ensure returns the cached entry, creating a pending one and scheduling the
// background work if needed.
func (a *App) rendererEnsure(kind, source string, dark bool) *rendererEntry {
	r := a.rend
	key := rendererHash(kind, source)
	r.mu.Lock()
	if e := r.cache[key]; e != nil {
		e.lastFrame = r.frame
		e.lastUsed = time.Now()
		out := *e
		r.mu.Unlock()
		return &out
	}
	e := &rendererEntry{key: key, kind: kind, source: source, status: rendererPending, createdAt: time.Now(), lastFrame: r.frame, lastUsed: time.Now()}
	r.cache[key] = e
	r.lruOrder = append(r.lruOrder, key)
	r.mu.Unlock()
	switch kind {
	case rendererKindChart:
		go a.parseChartJob(key, source)
	case rendererKindCard:
		go a.parseCardJob(key, source)
	case rendererKindHTMLApp:
		a.rendererSetStatus(key, rendererOK, "")
	case rendererKindMermaid:
		a.scheduleMermaid(key, source, dark)
	}
	return r.get(key)
}

func (a *App) rendererSetResult(key string, fn func(e *rendererEntry)) {
	r := a.rend
	r.mu.Lock()
	e := r.cache[key]
	if e != nil {
		before := e.bytes
		fn(e)
		e.lastUsed = time.Now()
		r.bytes += e.bytes - before
		if r.bytes < 0 {
			r.bytes = 0
		}
	}
	r.mu.Unlock()
	a.evictRendererCache()
	a.redraw()
}

func (a *App) rendererSetStatus(key string, status rendererStatus, err string) {
	a.rendererSetResult(key, func(e *rendererEntry) {
		e.status = status
		e.err = err
	})
}

func (a *App) evictRendererCache() {
	r := a.rend
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.cache) <= rendererMaxEntries && r.bytes <= rendererCacheBudget {
		return
	}
	// Oldest first, never evict entries touched this frame.
	idx := 0
	for len(r.cache) > 1 && idx < len(r.lruOrder) && (r.bytes > rendererCacheBudget || len(r.cache) > rendererMaxEntries) {
		key := r.lruOrder[idx]
		idx++
		e := r.cache[key]
		if e == nil {
			continue
		}
		if e.lastFrame+1 >= r.frame {
			// keep entries in active frame; move to end
			r.lruOrder = append(r.lruOrder, key)
			if len(r.lruOrder) > 4*len(r.cache)+200 {
				break
			}
			continue
		}
		r.bytes -= e.bytes
		if e.merm != nil {
			for _, im := range e.merm.images {
				if im != nil && im.bitmap != nil {
					im.bitmap.ReleasePixels()
					im.bitmap = nil
				}
			}
		}
		delete(r.cache, key)
	}
	if idx > 0 && idx <= len(r.lruOrder) {
		r.lruOrder = r.lruOrder[idx:]
	}
}

// reclaimMemory asks the Go runtime to hand freed heap pages back to macOS
// right away, so transient SVG/PNG/base64 buffers never linger in the process
// footprint after a diagram or chart is rendered.
func reclaimMemory() {
	go debug.FreeOSMemory()
}

// ---- block rendering -------------------------------------------------------

// registerRendererCode installs language dispatch on the answer markdown
// options. Thinking blocks keep the old code renderer.
func (a *App) registerRendererCode() {
	handlers := map[string]func(c *ui.Context, b *markdown.CodeBlockView){}
	langs := []string{rendererKindMermaid, rendererKindChart, rendererKindCard, "json", "text", "txt", "plaintext", ""}
	langs = append(langs, cardFenceAliases...)
	for _, lang := range langs {
		lang := lang
		handlers[lang] = func(c *ui.Context, b *markdown.CodeBlockView) {
			kind, ok := rendererFenceKind(lang, b.Code(), a.rendererEnabled())
			if !ok {
				deepmacCodeBlock(c, b, true)
				return
			}
			a.rendererBlock(c, b, kind)
		}
	}
	// NOTE: html / html-app fences are deliberately NOT registered here.
	// HTML is always shown as a normal code block with copy/download/run and
	// is completely independent of the content renderer setting.
	a.md.Code = handlers
}

// cardFenceAliases are the per-type fence names models sometimes write
// instead of the documented ```card fence (e.g. ```weather, ```recipe). They
// are treated as card blocks so a small prompt slip never leaks raw JSON.
var cardFenceAliases = []string{"weather", "quiz", "flashcard", "compare", "recipe", "itinerary", "timer", "stats", "checklist", "wheel", "mortgage", "word", "tutorial", "poll", "rating", "timeline", "proscons", "faq", "budget"}

func isKnownCardType(t string) bool {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "weather", "quiz", "flashcard", "compare", "recipe", "itinerary", "timer", "stats", "checklist", "wheel", "mortgage", "word", "tutorial", "poll", "rating", "timeline", "proscons", "faq", "budget", "html", "custom", "component", "html-component":
		return true
	}
	return false
}

// commandCardScript turns a legacy ```card {"type":"command"} payload into a
// plain shell script so retired command cards degrade to a native shell code
// block with per-line copy and run, instead of an error card.
func commandCardScript(source string) (string, bool) {
	var probe struct {
		Type     string          `json:"type"`
		Title    string          `json:"title"`
		Command  string          `json:"command"`
		Commands json.RawMessage `json:"commands"`
	}
	if err := json.Unmarshal([]byte(source), &probe); err != nil {
		return "", false
	}
	switch strings.ToLower(strings.TrimSpace(probe.Type)) {
	case "command", "commands", "terminal", "shell", "cli", "cmd":
	default:
		return "", false
	}
	type cmdItem struct {
		Label string `json:"label"`
		Cmd   string `json:"cmd"`
		Note  string `json:"note"`
	}
	var items []cmdItem
	if len(probe.Commands) > 0 {
		trim := strings.TrimSpace(string(probe.Commands))
		if strings.HasPrefix(trim, "[") {
			if err := json.Unmarshal(probe.Commands, &items); err != nil {
				var strs []string
				if json.Unmarshal(probe.Commands, &strs) == nil {
					items = nil
					for _, c := range strs {
						items = append(items, cmdItem{Cmd: c})
					}
				} else {
					items = nil
				}
			}
		}
	}
	if strings.TrimSpace(probe.Command) != "" {
		items = append([]cmdItem{{Cmd: probe.Command}}, items...)
	}
	comment := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	var b strings.Builder
	if t := comment(probe.Title); t != "" {
		b.WriteString("# " + t + "\n")
	}
	n := 0
	for _, it := range items {
		cmd := strings.TrimSpace(it.Cmd)
		if cmd == "" {
			continue
		}
		if label := comment(it.Label); label != "" {
			b.WriteString("# " + label)
			if note := comment(it.Note); note != "" {
				b.WriteString(" — " + note)
			}
			b.WriteString("\n")
		}
		b.WriteString(cmd)
		if !strings.HasSuffix(cmd, "\n") {
			b.WriteByte('\n')
		}
		n++
	}
	if n == 0 {
		return "", false
	}
	return strings.TrimRight(b.String(), "\n"), true
}

// looksLikeCardJSON reports whether code is a complete, valid card payload.
// Used to rescue cards written in a ```json or bare fence.
func looksLikeCardJSON(code string) bool {
	trim := strings.TrimSpace(code)
	if !strings.HasPrefix(trim, "{") || !strings.HasSuffix(trim, "}") {
		return false
	}
	var probe struct {
		Type string `json:"type"`
	}
	if jsonUnmarshalStrict(repairJSONSource(trim), &probe) != nil || !isKnownCardType(probe.Type) {
		return false
	}
	_, err := cardParse(trim)
	return err == nil
}

// looksLikeChartJSON rescues chart payloads written in a ```json fence.
func looksLikeChartJSON(code string) bool {
	trim := strings.TrimSpace(code)
	if !strings.HasPrefix(trim, "{") || !strings.HasSuffix(trim, "}") {
		return false
	}
	var probe struct {
		Type string `json:"type"`
	}
	if jsonUnmarshalStrict(repairJSONSource(trim), &probe) != nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(probe.Type)) {
	case "bar", "line", "pie", "radar", "sankey":
	default:
		return false
	}
	_, err := chartParse(trim)
	return err == nil
}

func jsonUnmarshalStrict(s string, v any) error {
	dec := json.NewDecoder(strings.NewReader(s))
	return dec.Decode(v)
}

// rendererFenceKind maps a fence language (and, for json/bare fences, its
// content) to a renderer kind. ok=false means plain code block.
func rendererFenceKind(lang, code string, enabled bool) (string, bool) {
	l := strings.ToLower(strings.TrimSpace(lang))
	switch l {
	case rendererKindMermaid, rendererKindChart, rendererKindCard:
		return l, true
	}
	for _, a := range cardFenceAliases {
		if l == a {
			return rendererKindCard, true
		}
	}
	if l == "json" || l == "" || l == "text" || l == "txt" || l == "plaintext" {
		if enabled {
			if looksLikeCardJSON(code) {
				return rendererKindCard, true
			}
			if looksLikeChartJSON(code) {
				return rendererKindChart, true
			}
		}
	}
	return "", false
}

func (a *App) rendererEnabled() bool {
	if a.rend != nil && a.rend.demoForce {
		return true
	}
	return a.svc != nil && a.svc.Settings().ContentRenderers
}

func isRendererKind(kind string) bool {
	switch kind {
	case rendererKindMermaid, rendererKindChart, rendererKindCard:
		return true
	}
	return false
}

func rendererReduceMotion(c *ui.Context) bool {
	return c != nil && c.Preferences().ReduceMotion
}

func rendererHoverDur(c *ui.Context) ui.Animation {
	if rendererReduceMotion(c) {
		return ui.Animation{}
	}
	return motionHover
}

func rendererIsDark(c *ui.Context) bool {
	if c.Theme() != nil && c.Theme().Dark {
		return true
	}
	return false
}

func (a *App) rendererBlock(c *ui.Context, b *markdown.CodeBlockView, kind string) {
	if !a.rendererEnabled() {
		deepmacCodeBlock(c, b, true)
		return
	}
	dark := rendererIsDark(c)
	a.rend.lastDark = dark
	source := b.Code()
	hash := rendererHash(kind, source)
	st := a.rend.uiState(hash)

	// Unclosed fence while streaming: show the source itself resolving
	// line by line on the same frontier as every other output, instead of
	// a skeleton that would flash and then swap for the preview. The
	// preview, once the fence closes, takes the last source line's clock
	// (below), so source and preview read as one continuous focus pull.
	if b.Open {
		if strings.TrimSpace(source) == "" {
			a.rendererSkeleton(c, b, kind, 168)
			return
		}
		pp := paletteForContext(dark)
		src := ui.Column(c).Key("renderer-streaming:"+kind+":"+strconv.Itoa(b.SourceLine())).FillWidth().
			Background(pp.codeBg).Radius(16).Padding(12, 14, 12, 14).Gap(8)
		if pp.paper {
			handOutline(src, pp, 16, 0xCA70, handLineNormal)
		} else {
			src.Border(1, pp.border)
		}
		src.Children(func() {
			head := ui.Row(c).AlignItems(ui.Center).Gap(7)
			b.ApplyReveal(head)
			head.Children(func() {
				appIcon(c, rendererKindIcon(kind), 13, pp.muted)
				ui.Text(c, rendererKindLabel(kind)).FontSize(11.5).FontWeight(600).TextColor(pp.muted)
			})
			b.Body(c)
		})
		return
	}

	if kind == rendererKindCard {
		if script, ok := commandCardScript(source); ok {
			a.renderCommandScriptBlock(c, paletteForContext(dark), script, hash, b)
			return
		}
	}

	entry := a.rendererEnsure(kind, source, dark)
	wrap := ui.Column(c).Key("renderer:" + hash).FillWidth().Role(ui.RoleGroup)
	wrap.ContextMenu(func(m *ui.Menu) {
		if m.Item(T("复制源码")).Chosen() {
			c.WriteClipboard(source)
			a.rendererMarkCopied(hash)
		}
		if m.Item(T("导出…")).Chosen() {
			a.rendererExport(kind, source, entry)
		}
		if kind == rendererKindHTMLApp {
			if m.Item(T("在右侧预览")).Chosen() {
				a.openHTMLPreviewPanel(source)
			}
		} else {
			if m.Item(T("在右侧画布打开")).Chosen() {
				a.openRendererCanvas(kind, source, hash, rendererLabel(kind))
			}
			if m.Item(T("全屏查看")).Chosen() {
				a.openRendererFullscreen(kind, source, hash)
			}
		}
		if m.Item(T("切换预览 / 源码")).Chosen() {
			st.showSource = !st.showSource
			a.redraw()
		}
		if kind == rendererKindCard {
			m.Separator()
			if m.Item(T("重置卡片进度")).Chosen() {
				a.resetCardState(hash)
				a.redraw()
			}
		}
		m.Separator()
		m.EditItems()
	})
	wrap.Children(func() {
		if st.showSource && entry != nil && entry.status == rendererOK {
			pp := paletteForContext(dark)
			src := ui.Column(c).Key("render-source:"+hash).FillWidth().
				Background(pp.codeBg).Radius(16).
				Padding(12, 14, 12, 14)
			if pp.paper {
				handOutline(src, pp, 16, 0xCA70, handLineNormal)
			} else {
				src.Border(1, pp.border)
			}
			src.Children(func() {
				b.Body(c)
			})
		} else {
			body := ui.Column(c).Key("render-body:" + hash).FillWidth()
			// The preview blurs in exactly once, when it first renders:
			// a first-seen timed reveal keyed by message + block, so
			// source growth, re-renders and remounts never re-blur it.
			// It animates only while the frontier is still in flight
			// (live turn); history is recorded settled and stays crisp.
			// The streaming source above still reveals line by line.
			_, _, inFlight := b.LineReveal(len(codeLines(source)) - 1)
			a.revealLine(c, body, "renderer-preview:"+a.mdRefMsg.ID+":"+strconv.Itoa(b.SourceLine())+":"+hash, inFlight)
			body.Children(func() {
				a.rendererPreview(c, paletteForContext(dark), st, entry, false, hash)
			})
		}
	})
}

// renderCommandScriptBlock renders a retired command card as a native shell
// code block: its commands become real lines with copy and run controls.
func (a *App) renderCommandScriptBlock(c *ui.Context, p palette, script, hash string, b *markdown.CodeBlockView) {
	key := codeKey(script)
	copied := false
	if last, ok := codeCopyAt.Load(key); ok {
		if t, ok := last.(time.Time); ok && c.Now().Sub(t) < 1600*time.Millisecond {
			copied = true
		}
	}
	box := ui.Column(c).Key("cmd-script:"+hash).Background(p.codeBg).Border(1, p.border).
		Radius(14).AlignSelf(ui.Stretch).Clip()
	box.Role(ui.RoleGroup)
	box.Children(func() {
		head := ui.Row(c).AlignItems(ui.Center).Padding(7, 8, 7, 14).Background(p.codeBg)
		if b != nil {
			b.ApplyReveal(head)
		}
		head.Children(func() {
			ui.Text(c, "bash").FontSize(11.5).FontWeight(600).LetterSpacing(0.2).TextColor(p.faint)
			ui.Spacer(c)
			copyBtn := ui.Row(c).Height(26).Padding(0, 8).Radius(7).Gap(5).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(T("复制命令脚本"))
			copyBtn.Background(copyBtn.AnimateColor("code-copy-bg", copyHoverColor(copyBtn.Hovered(), p), motionHover))
			copyBtn.Children(func() {
				icon, label := iconCopy, T("复制")
				if copied {
					icon, label = iconCheck, T("已复制")
				}
				appIcon(c, icon, 13, p.muted)
				ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(p.muted)
			})
			if copyBtn.Clicked() {
				c.WriteClipboard(script)
				codeCopyAt.Store(key, c.Now())
				c.After(1650 * time.Millisecond)
			}
			ui.Box(c).Width(1).Height(14).Background(p.border).Margin(2, 3)
			shellRunButton(c, p, key, script, false)
		})
		// The script's lines are derived from the card JSON, not the source
		// lines, so they take no per-line frontier (nil block).
		shellCodeBody(c, p, key, script, false, nil)
		shellRunPanelLatest(c, p, key, shellLineCount(script))
	})
}

// rendererSurfaceColor is the quiet raised surface used by rendered charts
// and cards. It sits one luminance step above the conversation background.
func rendererSurfaceColor(p palette) ui.Color {
	if p.paper {
		return p.bg
	}
	if p.dark {
		return ui.Hex("#151518")
	}
	return ui.Hex("#fbfbfd")
}

// rendererShadow is a restrained ambient lift; restrained enough that a stack
// of rendered cards never reads as noisy.
func rendererShadow(p palette) ui.Color {
	if p.dark {
		return ui.RGBA(0, 0, 0, 0.42)
	}
	return ui.RGBA(15, 23, 42, 0.07)
}

// rendererCardFrame applies the shared continuous-corner surface style.
func rendererCardFrame(el ui.Element, p palette, radius float32) ui.Element {
	if p.paper {
		el = el.Background(p.bg).Radius(radius).Shadow(0, 6, 18, 0, ui.RGBA(70, 46, 28, 0.08)).Clip()
		return handOutline(el, p, radius, 0xCA4D, handLineNormal)
	}
	return el.Background(rendererSurfaceColor(p)).Border(1, p.border).Radius(radius).
		Shadow(0, 10, 28, 0, rendererShadow(p)).Clip()
}

func (a *App) rendererToolButton(c *ui.Context, p palette, icon *iconDef, label, tip string, onClick func()) {
	btn := ui.Row(c).Key("rtool:"+label).Height(26).Padding(0, 7).Radius(8).Gap(4).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip(tip).Label(tip).OnClick(onClick)
	bg := btn.AnimateColor("rt-bg", copyHoverColor(btn.Hovered(), p), rendererHoverDur(c))
	btn.Background(bg).Children(func() {
		appIcon(c, icon, 12, p.muted)
		ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(p.muted)
	})
}

func rendererKindLabel(kind string) string {
	switch kind {
	case rendererKindMermaid:
		return T("Mermaid 图")
	case rendererKindChart:
		return T("数据图表")
	case rendererKindHTMLApp:
		return T("HTML 沙盒")
	case rendererKindCard:
		return T("原生卡片")
	}
	return kind
}

func rendererLabel(kind string) string { return rendererKindLabel(kind) }

func rendererKindIcon(kind string) *iconDef {
	switch kind {
	case rendererKindMermaid:
		return iconShare
	case rendererKindChart:
		return iconUsage
	case rendererKindHTMLApp:
		return iconPlay
	case rendererKindCard:
		return iconPage
	}
	return iconCode
}

func (a *App) rendererMarkCopied(hash string) {
	a.rend.copiedAt[hash] = time.Now()
	a.showToast(T("已复制源码"))
	a.redraw()
}

// rendererSkeleton is only the placeholder for a rich fence with no source
// yet; once source arrives the streaming source view replaces it. It is
// static (no shimmer) and resolves on the block's frontier like any block.
func (a *App) rendererSkeleton(c *ui.Context, b *markdown.CodeBlockView, kind string, height float32) {
	p := paletteForContext(rendererIsDark(c))
	body := ui.Column(c).Key("renderer-skeleton:" + kind).FillWidth().Height(height)
	if b != nil {
		b.ApplyReveal(body)
	}
	rendererCardFrame(body, p, 20).Padding(20).Gap(12)
	body.Children(func() {
		for i := 0; i < 3; i++ {
			w := float32(0.88)
			if i == 1 {
				w = 0.64
			} else if i == 2 {
				w = 0.76
			}
			bar := ui.Box(c).Key("sk" + strconv.Itoa(i)).Height(14).Radius(7).Background(p.surfaceHov)
			bar.WidthPercent(w * 100)
			bar.Opacity(0.55 + 0.25*float32(i))
		}
	})
}

func (a *App) rendererErrorCard(c *ui.Context, p palette, kind, source, msg string, height float32) {
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		card := ui.Column(c).Key("render-error").FillWidth().Padding(16, 16, 16, 16).Gap(10)
		rendererCardFrame(card, p, 20)
		card.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
				appIcon(c, iconAlert, 15, p.warn)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, T("内容暂时无法渲染")).FontSize(13).FontWeight(600).TextColor(p.text)
					ui.Text(c, msg).FontSize(11.5).LineHeight(1.5).TextColor(p.muted).MaxLines(3)
				})
			})
			ui.Column(c).FillWidth().Background(p.codeBg).Border(1, p.hairline).Radius(12).
				Padding(10, 12, 10, 12).Children(func() {
				ui.Text(c, truncateRendererSource(source, 1400)).FontSize(11.5).LineHeight(1.55).
					TextColor(p.muted)
			})
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				softButton(c, p, T("让模型修复"), true, func() { a.requestRendererFix(kind, source, msg) })
			})
		})
	})
}

func (a *App) requestRendererFix(kind, source, errMsg string) {
	text := fmt.Sprintf(T("下面这个 %s 内容块无法渲染：%s\n请输出修正后的完整代码块，保持同样内容目的，只返回一个代码块：\n```%s\n%s\n```"), kind, errMsg, kind, strings.TrimSpace(source))
	if a.svc != nil && a.svc.SendWithAttachments(text, nil) {
		a.showToast(T("已发送修复请求"))
		a.redraw()
	}
}

func truncateRendererSource(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "\n…"
}

func (a *App) rendererLoading(c *ui.Context, p palette, label string, height float32) {
	// Static placeholder: the preview container's blur resolve is the
	// transition, so the loading state itself does not breathe or shimmer.
	ui.Column(c).FillWidth().Height(height).Center().Gap(9).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(p.muted)
		if label != "" {
			ui.Text(c, label).FontSize(11.5).TextColor(p.muted)
		}
	})
}

// ---- export ----------------------------------------------------------------

func saveRendererFile(name string, data []byte) (string, error) {
	dir, err := mygo.App.Path(mygo.PathDownloads)
	if err != nil || strings.TrimSpace(dir) == "" {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return "", herr
		}
		dir = filepath.Join(home, "Downloads")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	full := filepath.Join(dir, name)
	for i := 2; ; i++ {
		if _, statErr := os.Stat(full); os.IsNotExist(statErr) {
			break
		}
		full = filepath.Join(dir, fmt.Sprintf("%s-%d%s", base, i, ext))
	}
	if err := os.WriteFile(full, data, 0o644); err != nil {
		return "", err
	}
	return filepath.Base(full), nil
}

func (a *App) rendererExport(kind, source string, entry *rendererEntry) {
	ts := time.Now().Format("20060102-150405")
	var name string
	var data []byte
	var err error
	switch kind {
	case rendererKindMermaid:
		if entry == nil || entry.merm == nil || entry.merm.svg == "" {
			a.showToast(T("图还没渲染完成"))
			return
		}
		if im := entry.merm.images[a.rend.lastDark]; im != nil && len(im.png) > 0 {
			name, data = "deepmac-mermaid-"+ts+".png", im.png
		} else {
			name, data = "deepmac-mermaid-"+ts+".svg", []byte(entry.merm.svg)
		}
	case rendererKindChart:
		if entry == nil || entry.chart == nil {
			a.showToast(T("图表还没解析完成"))
			return
		}
		name, data, err = "deepmac-chart-"+ts+".csv", []byte(chartCSV(entry.chart)), nil
	case rendererKindHTMLApp:
		name, data = "deepmac-html-app-"+ts+".html", []byte(source)
	default:
		name, data = "deepmac-card-"+ts+".json", []byte(source)
	}
	if err != nil {
		a.showToast(T("导出失败"))
		return
	}
	saved, err := saveRendererFile(name, data)
	if err != nil {
		a.showToast(T("导出失败，请检查「下载」文件夹权限"))
		return
	}
	a.showToast(T("已导出到下载文件夹：") + saved)
}

func (a *App) rendererExportMermaidFormat(kind, source string, dark bool, format string) {
	entry := a.rend.get(rendererHash(kind, source))
	if entry == nil || entry.merm == nil {
		a.showToast(T("图还没渲染完成"))
		return
	}
	ts := time.Now().Format("20060102-150405")
	if format == "svg" {
		if saved, err := saveRendererFile("deepmac-mermaid-"+ts+".svg", []byte(entry.merm.svg)); err == nil {
			a.showToast(T("已导出到下载文件夹：") + saved)
		} else {
			a.showToast(T("导出失败"))
		}
		return
	}
	im := entry.merm.images[dark]
	if im == nil || len(im.png) == 0 {
		im = entry.merm.images[!dark]
	}
	if im == nil || len(im.png) == 0 {
		a.showToast(T("PNG 还在生成"))
		return
	}
	if saved, err := saveRendererFile("deepmac-mermaid-"+ts+".png", im.png); err == nil {
		a.showToast(T("已导出到下载文件夹：") + saved)
	} else {
		a.showToast(T("导出失败"))
	}
}

// ---- canvas / fullscreen overlays -----------------------------------------

func (a *App) openRendererCanvas(kind, source, hash, label string) {
	r := a.rend
	// Reuse existing version entry for identical content.
	found := -1
	for i, v := range r.canvasVersions {
		if v.hash == hash {
			found = i
			break
		}
	}
	if found >= 0 {
		r.canvasIdx = found
	} else {
		r.canvasVersions = append(r.canvasVersions, rendererCanvasVersion{hash: hash, kind: kind, source: source, label: label})
		if len(r.canvasVersions) > 8 {
			r.canvasVersions = r.canvasVersions[len(r.canvasVersions)-8:]
		}
		r.canvasIdx = len(r.canvasVersions) - 1
	}
	r.canvasOpen = true
	a.redraw()
}

func (a *App) openRendererFullscreen(kind, source, hash string) {
	a.rend.fullscreen = true
	a.rend.fullscreenVer = rendererCanvasVersion{hash: hash, kind: kind, source: source, label: rendererKindLabel(kind)}
	a.redraw()
}

func (a *App) rendererOverlays(c *ui.Context, p palette) {
	r := a.rend
	if r.canvasOpen {
		a.rendererCanvasOverlay(c, p)
	}
	if r.fullscreen {
		a.rendererFullscreenOverlay(c, p)
	}
	if r.demoOpen {
		a.rendererDemoOverlay(c, p)
	}
}

func (a *App) rendererCanvasOverlay(c *ui.Context, p palette) {
	r := a.rend
	if len(r.canvasVersions) == 0 {
		r.canvasOpen = false
		return
	}
	if r.canvasIdx < 0 || r.canvasIdx >= len(r.canvasVersions) {
		r.canvasIdx = len(r.canvasVersions) - 1
	}
	ver := r.canvasVersions[r.canvasIdx]
	wi, _ := a.win.ContentSize()
	winW := float32(wi)
	w := clampFloat(r.canvasWidth, 320, winW*0.68)
	// Left drag handle to resize the canvas.
	handle := ui.Box(c).Key("canvas-handle").Absolute().Left(winW - w - 3).Top(0).Width(7).Bottom(0).
		Cursor(ui.CursorResizeEW).HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			r.canvasDrag = true
			r.canvasDragW = w
			return true
		case ui.InputPointerMove:
			if r.canvasDrag {
				r.canvasWidth = clampFloat(r.canvasDragW-ev.X, 320, winW*0.68)
				return true
			}
		case ui.InputPointerUp:
			if r.canvasDrag {
				r.canvasDrag = false
				return true
			}
		}
		return false
	})
	handle.Children(func() {
		ui.Box(c).Width(1).FillHeight().Background(p.hairline).AlignSelf(ui.Center)
	})
	panel := ui.Column(c).Key("renderer-canvas").Absolute().Right(0).Top(0).Bottom(0).Width(w).
		Background(p.bg).BorderWidth(0, 0, 0, 1).BorderColor(p.borderStrong).
		Transition(func() ui.ElementTransition {
			t := ui.ElementTransition{
				Duration: 200 * time.Millisecond, Ease: ui.EaseOut, Position: true, Size: true,
				Enter: &ui.Motion{X: 18, Opacity: 0},
				Exit:  &ui.Motion{X: 14, Opacity: 0}, ExitDuration: 150 * time.Millisecond,
			}
			if rendererReduceMotion(c) {
				t.Duration = 0
				t.ExitDuration = 0
			}
			return t
		}())
	panel.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEscape {
			r.canvasOpen = false
			a.redraw()
			return true
		}
		return false
	})
	panel.Children(func() {
		// Header.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(12, 14, 12, 14).Children(func() {
			appIcon(c, rendererKindIcon(ver.kind), 15, p.accent)
			ui.Text(c, ver.label).FontSize(13.5).FontWeight(620).TextColor(p.text)
			if len(r.canvasVersions) > 1 {
				for i := range r.canvasVersions {
					i := i
					active := i == r.canvasIdx
					btn := ui.Row(c).Key("canvas-ver:"+strconv.Itoa(i)).Height(24).Padding(0, 8).Radius(7).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(fmt.Sprintf(T("版本 %d"), i+1)).
						OnClick(func() {
							r.canvasIdx = i
							a.redraw()
						})
					bgT := ui.Transparent
					fgT := p.muted
					if active {
						bgT = p.accent.Alpha(0.16)
						fgT = p.accent
					} else if btn.Hovered() {
						bgT = p.surfaceHov
						fgT = p.text
					}
					btn.Background(btn.AnimateColor("cv-vbg", bgT, rendererHoverDur(c))).
						Children(func() {
							ui.Text(c, strconv.Itoa(i+1)).FontSize(11.5).FontWeight(560).TextColor(fgT)
						})
				}
			}
			ui.Spacer(c)
			a.rendererToolButton(c, p, iconX, T("关闭"), T("关闭画布（Esc）"), func() {
				r.canvasOpen = false
				a.redraw()
			})
		})
		ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		ui.Scroll(c).Key("canvas-scroll").Grow(1).FillWidth().TrackScroll(&r.canvasScroll).Children(func() {
			ui.Column(c).FillWidth().Padding(14, 14, 18, 14).Gap(10).Children(func() {
				entry := a.rendererEnsure(ver.kind, ver.source, rendererIsDark(c))
				st := r.uiState(ver.hash)
				ui.Column(c).Key("canvas-body:" + ver.hash).FillWidth().Children(func() {
					a.rendererPreview(c, p, st, entry, true, ver.hash)
				})
			})
		})
	})
}

func (a *App) rendererFullscreenOverlay(c *ui.Context, p palette) {
	r := a.rend
	ver := r.fullscreenVer
	entry := a.rendererEnsure(ver.kind, ver.source, rendererIsDark(c))
	st := r.uiState(ver.hash)
	layer := ui.Column(c).Key("renderer-fullscreen").Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Background(p.bg.Alpha(0.72)).Focusable().AutoFocus()
	layer.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputKeyDown {
			if ev.Key == ui.KeyEscape {
				r.fullscreen = false
				a.redraw()
				return true
			}
			if ev.Mods == ui.Cmd && (ev.Key == ui.KeyS) {
				a.rendererExport(ver.kind, ver.source, entry)
				return true
			}
			if ev.Mods == ui.Cmd && (ev.Key == ui.KeyC) {
				c.WriteClipboard(ver.source)
				a.showToast(T("已复制源码"))
				return true
			}
		}
		return false
	})
	layer.OnClick(func() {
		r.fullscreen = false
		a.redraw()
	})
	layer.Children(func() {
		fsCard := ui.Column(c).Key("fs-card").Absolute().Left(24).Right(24).Top(24).Bottom(24).
			Background(p.bg).Radius(18).Clip()
		if p.paper {
			handOutline(fsCard, p, 18, 0xCA71, handLineStrong)
		} else {
			fsCard.Border(1, p.borderStrong)
		}
		fsCard.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(10, 12, 10, 12).Children(func() {
				appIcon(c, rendererKindIcon(ver.kind), 15, p.accent)
				ui.Text(c, rendererKindLabel(ver.kind)).FontSize(13.5).FontWeight(620).TextColor(p.text)
				ui.Spacer(c)
				ui.Text(c, T("Esc 关闭 · ⌘C 复制 · ⌘S 导出")).FontSize(11).TextColor(p.faint)
				a.rendererToolButton(c, p, iconX, T("关闭"), T("关闭全屏"), func() {
					r.fullscreen = false
					a.redraw()
				})
			})
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			ui.Scroll(c).Key("fs-scroll").Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(14, 16, 20, 16).Children(func() {
					ui.Column(c).Key("fs-body:" + ver.hash).FillWidth().Children(func() {
						a.rendererPreview(c, p, st, entry, true, ver.hash)
					})
				})
			})
		})
	})
}

// rendererPreview renders a block's current preview/source/loading/error
// state. placement is the body instance key; inline=false is used inside
// fullscreen and canvas.
func (a *App) rendererPreview(c *ui.Context, p palette, st *rendererUIState, e *rendererEntry, expanded bool, uiKey string) {
	if e == nil || e.status == rendererPending {
		a.rendererPreviewPending(c, p, st, uiKey)
		return
	}
	if e.status == rendererErr {
		if e.kind == rendererKindCard {
			a.rendererCardFallback(c, p, e.source, e.err)
			return
		}
		a.rendererErrorCard(c, p, e.kind, e.source, e.err, 0)
		return
	}
	switch e.kind {
	case rendererKindMermaid:
		a.renderMermaidPreview(c, p, st, e, expanded, uiKey)
	case rendererKindChart:
		a.renderChartPreview(c, p, st, e, expanded, uiKey)
	case rendererKindCard:
		a.renderCardPreview(c, p, st, e, expanded, uiKey)
	default:
		a.rendererErrorCard(c, p, e.kind, e.source, T("未知的内容类型"), 0)
	}
}

func (a *App) rendererPreviewPending(c *ui.Context, p palette, st *rendererUIState, uiKey string) {
	a.rendererLoading(c, p, T("正在准备渲染…"), 168)
}

func clampFloat(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ---- helpers for image drag out and base64 --------------------------------

func decodeBase64PNG(s string) ([]byte, error) {
	if i := strings.Index(s, ","); i >= 0 {
		s = s[i+1:]
	}
	return base64.StdEncoding.DecodeString(s)
}

// promptFilePath returns the editable renderer protocol prompt path.
func (a *App) rendererPromptFile() string {
	if a.rend == nil {
		return ""
	}
	return a.rend.promptPath
}

// loadRendererPrompt ensures the editable prompt file exists and returns the
// active prompt text (file contents, falling back to the built-in default).
func loadRendererPromptFile(path string) string {
	if strings.TrimSpace(path) == "" {
		return model.DefaultRendererPrompt
	}
	if b, err := os.ReadFile(path); err == nil {
		if s := strings.TrimSpace(string(b)); s != "" {
			return s
		}
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, []byte(model.DefaultRendererPrompt+"\n"), 0o644)
	return model.DefaultRendererPrompt
}

func (a *App) currentRendererPrompt() string {
	// Always use the built-in protocol: the editable prompt UI is hidden and
	// stale/custom prompt files must never break card or chart rendering.
	return model.DefaultRendererPrompt
}

// shutdown releases all WebViews and caches owned by the renderer runtime.
func (r *rendererRuntime) shutdown() {
	if r == nil {
		return
	}
	r.jobMu.Lock()
	if r.mermIdle != nil {
		r.mermIdle.Stop()
		r.mermIdle = nil
	}
	merm := r.mermWeb
	r.mermWeb = nil
	r.mermViewOpen = false
	r.jobMu.Unlock()
	if merm != nil && !merm.IsDestroyed() {
		merm.Destroy()
	}
	r.previewOpen = false
	r.previewAnimating = false
	r.destroyInlineHTMLViews()
	if r.htmlSrv != nil {
		r.htmlSrv.stop()
		r.htmlSrv = nil
	}
	r.htmlMu.Lock()
	hw := r.htmlWeb
	r.htmlWeb = nil
	r.htmlRunning = false
	r.htmlGen++
	r.htmlMu.Unlock()
	if hw != nil && !hw.IsDestroyed() {
		hw.Destroy()
	}
	r.mu.Lock()
	for _, e := range r.cache {
		if e.merm != nil {
			for _, im := range e.merm.images {
				if im != nil && im.bitmap != nil {
					im.bitmap.ReleasePixels()
					im.bitmap = nil
				}
			}
		}
	}
	r.cache = map[string]*rendererEntry{}
	r.bytes = 0
	r.mu.Unlock()
}

// rendererDemoOverlay is provided in renderer_demo.go.

func (a *App) readRendererPromptDraft() string {
	path := a.rendererPromptFile()
	_ = loadRendererPromptFile(path)
	if b, err := os.ReadFile(path); err == nil {
		return string(b)
	}
	return model.DefaultRendererPrompt
}

func (a *App) saveRendererPromptDraft(draft string) error {
	path := a.rendererPromptFile()
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("no prompt path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if strings.TrimSpace(draft) == "" {
		draft = model.DefaultRendererPrompt
	}
	if err := os.WriteFile(path, []byte(strings.TrimRight(draft, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	a.promptDraft = strings.TrimRight(draft, "\n") + "\n"
	return nil
}

// OpenRendererDemoDev opens the offline renderer demo page (dev preview).
func (a *App) OpenRendererDemoDev() { a.openRendererDemo() }

// OpenLightboxDemoDev opens the zoomable viewer on the first rendered chart
// or Mermaid diagram once it is ready (dev preview).
func (a *App) OpenLightboxDemoDev(kind string) {
	go func() {
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			r := a.rend
			r.mu.Lock()
			var chartKey string
			var spec *chartSpec
			var mermKey string
			var mermImg *mermaidImage
			for k, e := range r.cache {
				if e.status != rendererOK {
					continue
				}
				if kind == "chart" && e.chart != nil && chartKey == "" {
					chartKey, spec = k, e.chart
				}
				if kind != "chart" && e.merm != nil && mermKey == "" {
					if im := e.merm.images[r.lastDark]; im != nil && im.bitmap != nil {
						mermKey, mermImg = k, im
					}
				}
			}
			r.mu.Unlock()
			if spec != nil {
				a.openChartLightbox(chartKey, spec, spec.Type, nil)
				return
			}
			if mermImg != nil {
				a.openLightboxImage(mermKey, "mermaid", mermImg.bitmap)
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
	}()
}

// ScrollRendererDemoDev positions the offline demo scroll (dev preview).
func (a *App) ScrollRendererDemoDev(y float32) {
	a.rend.demoScroll.ScrollTo(0, y, ui.Animation{})
	a.redraw()
}

// SetRendererDemoPartDev starts the demo at section 0..4 (dev preview).
func (a *App) SetRendererDemoPartDev(part int) { a.rend.demoPart = part }

// SetDemoAutoRunHTMLDev makes the demo automatically run its HTML sandbox
// block (dev preview for security verification).
func (a *App) SetDemoAutoRunHTMLDev(v bool) { a.rend.autoRunHTML = v }

// OpenRendererDemoHTMLDev opens the demo's HTML block in the split preview
// pane at launch (dev preview).
func (a *App) OpenRendererDemoHTMLDev() {
	if src := rendererDemoHTMLSource(); src != "" {
		a.openHTMLPreviewPanel(src)
	}
}

// OpenPreviewDemoDev opens the sample preview in the normal chat shell (dev preview).
func (a *App) OpenPreviewDemoDev() {
	if src := rendererDemoHTMLSource(); src != "" {
		a.openHTMLPreviewPanel(src)
	}
}

// rendererCardFallback shows the raw JSON card code when the card type is
// unknown or required fields are missing.
func (a *App) rendererCardFallback(c *ui.Context, p palette, source, errMsg string) {
	card := ui.Column(c).Key("card-fallback").FillWidth().Padding(16, 16, 16, 16).Gap(9)
	rendererCardFrame(card, p, 20)
	card.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			appIcon(c, iconAlert, 14, p.warn)
			ui.Text(c, T("无法识别为已支持的卡片")).FontSize(12.5).FontWeight(560).TextColor(p.text)
		})
		if errMsg != "" {
			ui.Text(c, errMsg).FontSize(11).LineHeight(1.5).TextColor(p.muted)
		}
		ui.Column(c).FillWidth().Background(p.codeBg).Border(1, p.hairline).Radius(12).
			Padding(10, 12, 12, 12).Children(func() {
			ui.Text(c, truncateRendererSource(source, 2400)).FontSize(11.5).LineHeight(1.55).TextColor(p.muted)
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			softButton(c, p, T("让模型修复"), true, func() { a.requestRendererFix(rendererKindCard, source, errMsg) })
		})
	})
}

// OpenRendererBenchDev opens an offline page with n unique Mermaid diagrams
// for memory measurement (dev preview).
func (a *App) OpenRendererBenchDev(n int) {
	if n <= 0 {
		n = 10
	}
	var b strings.Builder
	b.WriteString(T("## Mermaid 图 × ") + strconv.Itoa(n) + T("（内存测量）\n\n"))
	for i := 0; i < n; i++ {
		id := strconv.Itoa(i + 1)
		b.WriteString("```mermaid\nflowchart LR\n  A" + id + T("[用户提问 ") + id + "] --> B" + id + T("{需要图表?}\n  B") + id + T(" -->|是| C") + id + T("[生成图表 ") + id + "]\n  B" + id + T(" -->|否| D") + id + T("[文字回答 ") + id + "]\n  C" + id + " --> E" + id + T("[原生显示 ") + id + "]\n```\n\n")
	}
	a.rend.demoOpen = true
	a.rend.demoForce = true
	a.rend.demoOverride = b.String()
	a.redraw()
}

// StopHTMLSandboxDev stops and destroys the running sandbox (dev preview).
func (a *App) StopHTMLSandboxDev() {
	a.destroyHTMLSandbox(false)
	a.redraw()
}
