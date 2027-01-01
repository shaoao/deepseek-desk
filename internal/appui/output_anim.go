package appui

import (
	"fmt"
	"strings"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Streamed-reply output animation tuning. The reference is openui.com's
// left-hand ("Without") streaming text, sampled frame by frame from its
// CSS and JS:
//
//	.blurIn: 0.9s cubic-bezier(.22,1,.36,1) both
//	         0%   { opacity: .15; filter: blur(2px) }
//	         100% { opacity: 1;   filter: blur(0)   }
//	.lineReveal: max-height .15s ease-out (whole visual lines appear at
//	             once; the body follows scrollHeight on every frame)
//	.body: mask-image: linear-gradient(#000 92%, #0000)
//
// Tokens still arrive in network bursts rather than the demo's constant
// 150 chars/s, so the frontier paces whole visual lines at blurStagger
// and accelerates only for a backlog, keeping ~2-3 lines in flight.
// The same frontier drives thinking, code, tables, formulas, images,
// tool steps and rich blocks, so every kind of output shares one visual
// language. blurLevels (64) quantizes sigma to ~0.03px and alpha to
// 1024 steps so the resolve interpolates continuously at 120Hz while
// the glyph-mask cache stays bounded. blurMaxBacklog folds a huge
// burst's middle into crisp text and keeps blurBacklogTail tokens
// animated; blurDrain limits how long the queue may take after EOF.
const (
	blurDuration    = 900 * time.Millisecond
	blurSigma       = 2.0
	blurStagger     = 280 * time.Millisecond
	blurLineWidth   = 36
	blurLineWait    = 260 * time.Millisecond
	blurLevels      = 64
	blurEntryAlpha  = 0.15
	blurMaxBacklog  = 180
	blurBacklogTail = 108
	blurDrain       = 900 * time.Millisecond
	blurMinStagger  = 160 * time.Millisecond
	classicCatchUp  = 95 * time.Millisecond
	classicFade     = 340 * time.Millisecond
)

// The three output animation presets, in settings order. The label and
// description strings are passed through T at render time.
var outputAnimStyles = []struct {
	ID   string
	Name string
	Desc string
}{
	{model.OutputAnimBlur, "逐行模糊", "思考、正文、代码、表格、图片等所有输出都逐行从柔和模糊中聚焦清晰。"},
	{model.OutputAnimFade, "经典淡入", "原有的逐词淡入动画，文字由浅到深自然浮现。"},
	{model.OutputAnimNone, "关闭", "关闭输出动画，文字到达即清晰显示，最省资源。"},
}

var (
	revealBlurConfig = &markdown.Reveal{
		Unit:        markdown.ByWord,
		Fade:        blurDuration,
		Blur:        blurSigma,
		Stagger:     blurStagger,
		BlurLevels:  blurLevels,
		MaxBacklog:  blurMaxBacklog,
		BacklogTail: blurBacklogTail,
		Drain:       blurDrain,
		MinStagger:  blurMinStagger,
		LineWidth:   blurLineWidth,
		LineWait:    blurLineWait,
	}
	revealFadeConfig = &markdown.Reveal{
		Unit:    markdown.ByWord,
		CatchUp: classicCatchUp,
		Fade:    classicFade,
	}
	revealNoneConfig = &markdown.Reveal{Unit: markdown.AtOnce}
)

func normalizeOutputAnim(v string) string {
	switch v {
	case model.OutputAnimFade, model.OutputAnimNone, model.OutputAnimBlur:
		return v
	default:
		return model.OutputAnimBlur
	}
}

func outputAnimIndex(v string) int {
	switch normalizeOutputAnim(v) {
	case model.OutputAnimFade:
		return 1
	case model.OutputAnimNone:
		return 2
	default:
		return 0
	}
}

func outputReveal(s model.Settings) *markdown.Reveal {
	switch normalizeOutputAnim(s.OutputAnim) {
	case model.OutputAnimFade:
		return revealFadeConfig
	case model.OutputAnimNone:
		return revealNoneConfig
	default:
		return revealBlurConfig
	}
}

func outputAnimEnabled(s model.Settings) bool {
	return normalizeOutputAnim(s.OutputAnim) != model.OutputAnimNone
}

// blurEaseAt is the markdown frontier's resolve curve, the same
// cubic-bezier(.22,1,.36,1) as the reference's CSS blurIn: half-clear at
// ~120ms of the 900ms resolve, then a long gentle settle into sharpness.
func blurEaseAt(x float32) float32 {
	return blurEase(min(max(x, 0), 1))
}

// timedLineReveal paints el as one line of output that first appeared at
// started, using the user's output-animation preset: in blur mode the same
// 900ms, opacity .15→1, blur 2px→0 resolve as a streamed text line; in
// classic mode a plain fade; off (or Reduce Motion) is crisp at once. It
// reports whether the line is still resolving, requesting animation frames
// while it is. Lines whose start lies slightly in the future (a staggered
// burst) sit at entry opacity until their turn.
func timedLineReveal(c *ui.Context, el ui.Element, started time.Time) bool {
	if c == nil || started.IsZero() || c.Preferences().ReduceMotion {
		return false
	}
	mode := model.OutputAnimBlur
	if current != nil && current.svc != nil {
		mode = normalizeOutputAnim(current.svc.Settings().OutputAnim)
	}
	if mode == model.OutputAnimNone {
		return false
	}
	dur := blurDuration
	if mode == model.OutputAnimFade {
		dur = classicFade
	}
	age := c.Now().Sub(started)
	if age >= dur {
		return false
	}
	x := float32(age) / float32(dur)
	if x < 0 {
		x = 0
	}
	e := blurEaseAt(x)
	el.Opacity(blurEntryAlpha + (1-blurEntryAlpha)*e)
	if mode == model.OutputAnimBlur {
		// Quantize sigma to blurLevels (~0.03px steps) so the element-blur
		// bitmap is reused across 120Hz frames without a visible staircase.
		sigma := blurSigma * (1 - e)
		step := float32(blurSigma / blurLevels)
		sigma = float32(int(sigma/step+0.5)) * step
		if sigma < step*0.5 {
			sigma = 0
		}
		el.Blur(sigma)
	}
	c.AnimationFrame()
	return true
}

// lineFirstSeen returns the stable first-appearance time of the output
// line identified by key. The first call records now (plus an optional
// stagger delay for a burst of lines); later calls — redraws, virtualized
// remounts, the same line in the mini window — return the same instant, so
// the blur-in never replays. When animate is false (history, an older
// version) the line is recorded as long-settled and never animates, even
// if it later becomes live under the same key. The map is pruned of old
// entries so a long session does not accumulate keys forever.
func (a *App) lineFirstSeen(key string, now time.Time, delay time.Duration, animate bool) time.Time {
	if a.lineRevealSeen == nil {
		a.lineRevealSeen = map[string]time.Time{}
	}
	if t, ok := a.lineRevealSeen[key]; ok {
		return t
	}
	if len(a.lineRevealSeen) > 512 {
		cutoff := now.Add(-2 * time.Minute)
		for k, t := range a.lineRevealSeen {
			if t.Before(cutoff) {
				delete(a.lineRevealSeen, k)
			}
		}
	}
	t := now.Add(delay)
	if !animate {
		t = now.Add(-time.Hour)
	}
	a.lineRevealSeen[key] = t
	return t
}

// revealLine paints el as one newly appeared output line (tool step,
// status, stats, follow-up chip) with the same blur-in as streamed text.
// key must identify the line stably across frames; animate=false renders
// history crisp and records it settled.
func (a *App) revealLine(c *ui.Context, el ui.Element, key string, animate bool) {
	a.revealLineDelayed(c, el, key, 0, animate)
}

// revealLineDelayed is revealLine with a stagger delay for lines that
// arrive as a group (opened pages, follow-up chips).
func (a *App) revealLineDelayed(c *ui.Context, el ui.Element, key string, delay time.Duration, animate bool) {
	if c == nil {
		return
	}
	timedLineReveal(c, el, a.lineFirstSeen(key, c.Now(), delay, animate))
}

// recentStreamEnd reports whether m is the turn that just finished
// streaming within the last few seconds — the window in which its stats,
// issue banner and follow-ups may still blur in. History never qualifies.
func recentStreamEnd(snap service.Snapshot, m model.Message) bool {
	return snap.StreamEndID != "" && snap.StreamEndID == m.ID &&
		!snap.StreamEndedAt.IsZero() && time.Since(snap.StreamEndedAt) < 10*time.Second
}

// staticDot is the quiet leading dot of a live status/tool line. It does
// not breathe or pulse: the line itself blurs in once, then rests.
func staticDot(c *ui.Context, size float32, col ui.Color) {
	ui.Box(c).Size(size, size).Radius(size / 2).Background(col).IgnoreInput(true)
}

// revealSession is the persistent reveal frontier of one live assistant
// message in this window. Keeping it on the App (not in a package global)
// lets a virtualized list remount a row, or a window reopen on the same turn,
// without replaying words, while separate windows stay independent.
type revealSession struct {
	st  *markdown.RevealState
	src string
}

// revealKey identifies one generation of one answer: conversation, row, and
// the turn's start time. Local→server message id changes mid-stream never
// change the key (rowKey is stable), while a regenerate/edit run gets a new
// StreamStartedAt and so a fresh frontier. Switching conversation changes the
// key too, which invalidates the old queue.
func revealKey(snap service.Snapshot, rowKey int) string {
	return fmt.Sprintf("%s|%d|%d", snap.CurrentID, rowKey, snap.StreamStartedAt.UnixNano())
}

// miniRevealKey is the mini window's frontier for the same generation.
// It differs from the main window's key so the two windows never advance
// or replay each other's queue, while sharing the generation suffix so
// pruning keeps both alive for the same turn.
func miniRevealKey(snap service.Snapshot, rowKey int) string {
	return "mini|" + revealKey(snap, rowKey)
}

// revealGeneration extracts the generation stamp (stream start) from a
// body or thinking session key, whatever surface prefix it carries.
func revealGeneration(key string) string {
	parts := strings.Split(key, "|")
	// Body keys (main and mini) end with the stamp; thinking keys carry
	// it second-to-last, before the fragment index.
	if strings.HasPrefix(key, "mini|") || len(parts) <= 4 {
		return parts[len(parts)-1]
	}
	return parts[len(parts)-2]
}

// revealSessionFor returns the frontier for key, creating it with src already
// shown when the message is newly mounted mid-stream (only text appended from
// now on animates), and dropping frontiers of other generations so an old
// queue can never keep running. Frontiers of the same generation — the main
// window and the mini window — coexist without advancing each other.
func (a *App) revealSessionFor(key, src string) *markdown.RevealState {
	if a.revealSessions == nil {
		a.revealSessions = map[string]*revealSession{}
	}
	if s := a.revealSessions[key]; s != nil {
		s.src = src
		return s.st
	}
	gen := revealGeneration(key)
	for k := range a.revealSessions {
		if revealGeneration(k) != gen {
			delete(a.revealSessions, k)
		}
	}
	for k := range a.thinkRevealSessions {
		if revealGeneration(k) != gen {
			delete(a.thinkRevealSessions, k)
		}
	}
	rs := markdown.NewRevealState(src)
	a.revealSessions[key] = &revealSession{st: rs, src: src}
	return rs
}

// thinkRevealFor returns the reveal frontier of one reasoning fragment of
// the current generation. Each fragment has its own queue, independent of
// the answer body and of other windows (this map belongs to the App).
func (a *App) thinkRevealFor(gen string, fi int, src string) *markdown.RevealState {
	if a.thinkRevealSessions == nil {
		a.thinkRevealSessions = map[string]*revealSession{}
	}
	key := fmt.Sprintf("%s|%d", gen, fi)
	if s := a.thinkRevealSessions[key]; s != nil {
		s.src = src
		return s.st
	}
	stamp := thinkStamp(gen)
	for k := range a.thinkRevealSessions {
		if thinkStamp(k) != stamp {
			delete(a.thinkRevealSessions, k)
		}
	}
	rs := markdown.NewRevealState(src)
	a.thinkRevealSessions[key] = &revealSession{st: rs, src: src}
	return rs
}

// thinkStamp extracts the generation stamp (stream start) from a thinking
// frontier key "<surface>|<session>|<msg>|<stamp>|<fragment>", or from its
// prefix "<surface>|<session>|<msg>|<stamp>". Both main and mini thinking
// frontiers of one generation share the stamp, so creating one never drops
// the other.
func thinkStamp(key string) string {
	parts := strings.Split(key, "|")
	if len(parts) >= 5 {
		// Stored frontier key: "<surface>|<session>|<msg>|<stamp>|<fragment>".
		return parts[len(parts)-2]
	}
	// Generation prefix passed by thinking.go: "...|<stamp>".
	return parts[len(parts)-1]
}

func (a *App) thinkRevealDrop(key string) {
	if a.thinkRevealSessions != nil {
		delete(a.thinkRevealSessions, key)
	}
}

// revealResume returns the frontier of a just-completed answer when its final
// source still extends what was streamed, so the tail queued at the end of
// the answer can finish within about a second. A stopped, failed or rewritten
// answer drops its queue instead: everything already shown is crisp at once.
func (a *App) revealResume(key, full string, status model.Status, settings model.Settings) *markdown.RevealState {
	if a.revealSessions == nil || !outputAnimEnabled(settings) {
		return nil
	}
	s := a.revealSessions[key]
	if s == nil {
		return nil
	}
	if status != model.StatusOK || !strings.HasPrefix(full, s.src) {
		delete(a.revealSessions, key)
		return nil
	}
	s.src = full
	return s.st
}

func (a *App) revealDrop(key string) {
	if a.revealSessions != nil {
		delete(a.revealSessions, key)
	}
}

func (a *App) revealDropAll() {
	if len(a.revealSessions) > 0 {
		for k := range a.revealSessions {
			delete(a.revealSessions, k)
		}
	}
	if len(a.thinkRevealSessions) > 0 {
		for k := range a.thinkRevealSessions {
			delete(a.thinkRevealSessions, k)
		}
	}
}
