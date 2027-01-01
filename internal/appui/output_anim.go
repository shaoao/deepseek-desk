package appui

import (
	"fmt"
	"strings"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui/markdown"
)

// Streamed-reply output animation tuning. All of the moving blur frontier's
// numbers live here: a token enters with a Gaussian blur of blurSigma DIPs
// and a blurred shadow of blurShadow opacity, resolving over blurDuration
// while tokens are revealed every blurStagger. At 24 ms and 620 ms about
// 26 tokens (one or two lines) are in flight at once, each at its own stage,
// which is the moving frontier. The entry look matches openui.com's reference:
// a solid grey, strongly blurred glyph silhouette that sharpens in place
// rather than a faint ghost. blurLevels quantizes the blur radius so the
// glyph shadow mask cache stays small; blurMaxBacklog folds a huge burst's
// middle into crisp text and keeps blurBacklogTail tokens animated; blurDrain
// is how long the queue may take once the stream ends.
const (
	blurDuration    = 620 * time.Millisecond
	blurSigma       = 4.2
	blurShadow      = 1.0
	blurStagger     = 24 * time.Millisecond
	blurLevels      = 10
	blurMaxBacklog  = 90
	blurBacklogTail = 36
	blurDrain       = 900 * time.Millisecond
	blurMinStagger  = 4 * time.Millisecond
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
	{model.OutputAnimBlur, "模糊前沿", "新出现的文字带着柔和模糊与淡影浮现，逐渐清晰，模糊前沿随输出向下移动。"},
	{model.OutputAnimFade, "经典淡入", "原有的逐词淡入动画，文字由浅到深自然浮现。"},
	{model.OutputAnimNone, "关闭", "关闭输出动画，文字到达即清晰显示，最省资源。"},
}

var (
	revealBlurConfig = &markdown.Reveal{
		Unit:        markdown.ByWord,
		Fade:        blurDuration,
		Blur:        blurSigma,
		Shadow:      blurShadow,
		Stagger:     blurStagger,
		BlurLevels:  blurLevels,
		MaxBacklog:  blurMaxBacklog,
		BacklogTail: blurBacklogTail,
		Drain:       blurDrain,
		MinStagger:  blurMinStagger,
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

// revealSessionFor returns the frontier for key, creating it with src already
// shown when the message is newly mounted mid-stream (only text appended from
// now on animates), and dropping frontiers of every other turn so an old
// queue can never keep running.
func (a *App) revealSessionFor(key, src string) *markdown.RevealState {
	if a.revealSessions == nil {
		a.revealSessions = map[string]*revealSession{}
	}
	if s := a.revealSessions[key]; s != nil {
		s.src = src
		return s.st
	}
	for k := range a.revealSessions {
		delete(a.revealSessions, k)
	}
	for k := range a.thinkRevealSessions {
		delete(a.thinkRevealSessions, k)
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
	prefix := gen + "|"
	for k := range a.thinkRevealSessions {
		if !strings.HasPrefix(k, prefix) {
			delete(a.thinkRevealSessions, k)
		}
	}
	rs := markdown.NewRevealState(src)
	a.thinkRevealSessions[key] = &revealSession{st: rs, src: src}
	return rs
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
