package markdown

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
	"github.com/go-text/typesetting/segmenter"
)

// Reveal is how Stream shows text as it comes: rather than in the bursts
// a network delivers, at an even pace that catches up with what came
// within CatchUp, a unit at a time, each fading in, as the chat apps show
// replies.
//
// When Blur is positive, text instead enters through a line-level blur
// reveal: a line starts blurred and faint and resolves in place over Fade
// (700 ms by default in blur mode; the plain fade defaults to 300 ms), one
// line per Stagger interval on a beat grid anchored to the last line shown.
// A line's clock is the oldest reveal span on it, so text that joins the
// line later inherits the line's current state instead of restarting it,
// and the whole line is blurred as a single layer image with a continuous
// radius — no per-token element or layer, and layout, shaping, bidi,
// selection and copying stay untouched.
type Reveal struct {
	// Unit is what shows at a time: a word by default.
	Unit RevealUnit
	// CatchUp is how long text that came waits at most before it shows:
	// 250 ms when zero. Text comes in faster the more there is waiting.
	CatchUp time.Duration
	// Fade is how long text takes to fade in: when zero, 300 ms for the
	// plain fade and 700 ms in blur mode; none when negative, nor when the
	// desktop asks for less motion.
	Fade time.Duration

	// Blur is the largest blur of a token entering, as a standard deviation
	// in DIPs: zero keeps the plain fade. A positive value selects the blur
	// frontier and paces tokens one at a time.
	Blur float32
	// Stagger is the interval between tokens in blur mode: 24 ms when zero.
	Stagger time.Duration
	// BlurLevels quantized a per-token blur radius to keep the glyph-mask
	// cache small. The whole-line reveal now blurs one layer image per
	// line with a continuous radius, so it is no longer read; the field
	// stays for callers that still set it.
	BlurLevels int
	// MaxBacklog is the most tokens blur mode lets wait unpaced before it
	// folds the middle of the backlog into clear text: 90 when zero.
	MaxBacklog int
	// BacklogTail is how many tokens of an excessive backlog stay animated:
	// 36 when zero. Only used when MaxBacklog is exceeded.
	BacklogTail int
	// Drain is how long a blur stream's remaining queue may take once the
	// stream ends: 900 ms when zero.
	Drain time.Duration
	// MinStagger is the fastest catch-up interval: 4 ms when zero.
	MinStagger time.Duration
	// LineWidth, when positive, quantizes the frontier to whole visual
	// lines like the reference web demo: tokens accumulate until they
	// span about LineWidth CJK cells (a newline ends the line sooner),
	// then the whole line appears at once with one clock, one line per
	// Stagger interval. Without it tokens appear one at a time and a
	// line visibly grows left to right, which the reference never does.
	LineWidth float32
	// LineWait caps how long a partial line waits for its remainder
	// before showing as-is, so a slow stream never stalls: 420 ms when
	// zero. Only used with LineWidth.
	LineWait time.Duration
}

// RevealUnit is what Reveal shows at a time.
type RevealUnit uint8

const (
	// ByWord shows a word and the spaces after it at a time. In Chinese
	// and Japanese, written without spaces, each ideograph and kana is a
	// word.
	ByWord RevealUnit = iota
	// ByCharacter shows a character at a time.
	ByCharacter
	// BySentence shows a sentence at a time, once it is complete: up to
	// a period, a question or exclamation mark followed by a space, an
	// ideographic full stop, or the end of a line.
	BySentence
	// ByLine shows a line at a time, once it is complete.
	ByLine
	// ByParagraph shows a paragraph, a block between blank lines, at a
	// time, once it is complete.
	ByParagraph
	// AtOnce shows text as it comes, without pacing.
	AtOnce
)

// DefaultReveal is the Reveal of Stream without Options.Reveal.
var DefaultReveal = Reveal{}

// revealLook is how one run of revealed text paints: alpha is its fill's
// opacity and blur its Gaussian sigma in DIPs (zero for crisp text).
type revealLook struct {
	alpha float32
	blur  float32
	// Blur mode keeps the eased line-reveal progress too, so the painter can
	// group spans by visual line and give the whole line one clock.
	blurMode bool
	e        float32
	blurMax  float32
}

func (l revealLook) clear() bool { return l.alpha >= 1 && l.blur == 0 }

// blockAlpha is the opacity for non-text blocks (code blocks, tables, math
// and images) that cannot carry the per-glyph blur. It uses the same
// entry opacity as a text line so blocks and lines settle together.
func (l revealLook) blockAlpha() float32 {
	return l.alpha
}

// apply paints a non-text element with this look: the same opacity and
// Gaussian blur a visual text line has at the same point of the frontier.
// Text itself should use its spans instead, so it is not blurred twice.
func (l revealLook) apply(el ui.Element) {
	if l.alpha < 1 {
		el.Opacity(l.blockAlpha())
	}
	if l.blurMode && l.e < 1 && l.blur > 0 {
		el.Blur(l.blur)
	}
}

// RevealState is the reveal frontier of one stream: how much of the source
// shows and when each token showed. A view makes its own and keeps it across
// frames; an app that remounts a live message (a virtualized list, a window
// reopened on the same turn) can pass one in Options.RevealState so already
// revealed text never replays.
type RevealState struct {
	// revealing tells a stream being revealed, or done with text left to
	// reveal.
	revealing bool
	src       string
	shown     int
	carry     float64
	last      time.Time
	marks     []revealMark
	fade      time.Duration
	// pendingAt/pendingSince track when the current partial line (the
	// tokens after shown) started waiting, for LineWait.
	pendingAt    int
	pendingSince time.Time

	// tokens is the tokenization of tokensSrc, reused while the source grows
	// or stays as it was.
	tokensSrc string
	tokens    []revealToken
	gbuf      []grapheme
	seg       segmenter.Segmenter
}

// NewRevealState starts the reveal state of a stream whose source is already
// src (which shows at once), so only text appended afterwards animates.
func NewRevealState(src string) *RevealState {
	rs := &RevealState{}
	rs.Settle(src)
	rs.revealing = true
	return rs
}

// Settle makes src show at once and clears any pending frontier: the queue of
// a stopped generation, a session left behind, or an error is dropped and
// everything already shown becomes crisp. Text appended afterwards animates
// again when the stream continues.
func (rs *RevealState) Settle(src string) {
	rs.src = src
	rs.shown = len(src)
	rs.carry = 0
	rs.last = time.Time{}
	rs.marks = rs.marks[:0]
	rs.revealing = true
	rs.tokensSrc = ""
	rs.tokens = rs.tokens[:0]
}

// SettleCurrent makes everything in the state's last source show at once,
// dropping any pending frontier without needing the source again.
func (rs *RevealState) SettleCurrent() { rs.Settle(rs.src) }

// Reset drops everything, as for a new generation.
func (rs *RevealState) Reset() {
	rs.src = ""
	rs.shown = 0
	rs.carry = 0
	rs.last = time.Time{}
	rs.marks = rs.marks[:0]
	rs.revealing = false
	rs.tokensSrc = ""
	rs.tokens = rs.tokens[:0]
}

// revealMark notes that the token starting at source byte at showed at time t.
type revealMark struct {
	at int
	t  time.Time
}

// revealToken is one token of the source: a word, a number, a URL, a code
// identifier, a grapheme of Chinese or kana text, or punctuation with its
// neighbour.
type revealToken struct {
	start, end int
	ready      bool
	cjk        bool
	hasWord    bool
}

type grapheme struct {
	s, e int
	text []rune
}

func isCJKStart(r rune) bool { return text.StandsAlone(r) }

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r)
}

func endsStrongPunct(rs []rune) bool {
	if len(rs) == 0 {
		return false
	}
	switch rs[len(rs)-1] {
	case '.', '!', '?', '。', '！', '？', '…', '；', ';', '：', ':':
		return true
	}
	return false
}

// tokenize splits src into reveal tokens over grapheme clusters. English
// words, URLs, numbers and code identifiers stay whole; Chinese and kana are
// one grapheme per token; trailing punctuation sticks to the token before it;
// spaces stay with the token before them so a revealed word brings its space
// with it. Grapheme clusters keep emoji sequences (ZWJ, flags, skin tones),
// combining marks and Indic clusters from ever being split. RTL text is kept
// whole per word and rendered by the normal bidi/shaping engine, so Arabic
// joining is never broken by the frontier itself.
func (rs *RevealState) tokenize(src string, streaming bool) []revealToken {
	if rs.tokensSrc == src {
		return rs.tokens
	}
	rs.tokensSrc = src
	rs.tokens = rs.tokens[:0]
	if src == "" {
		rs.gbuf = rs.gbuf[:0]
		return rs.tokens
	}
	runes := []rune(src)
	rs.seg.Init(runes)
	gs := rs.gbuf[:0]
	it := rs.seg.GraphemeIterator()
	for it.Next() {
		g := it.Grapheme()
		gs = append(gs, grapheme{s: g.OffsetInBytes, e: g.OffsetInBytes + g.LengthInBytes, text: g.Text})
	}
	rs.gbuf = gs

	i := 0
	for i < len(gs) {
		g := gs[i]
		first := g.text[0]
		if unicode.IsSpace(first) {
			// Whitespace belongs to the token before it; leading whitespace
			// starts the first token and is included when its word comes.
			if n := len(rs.tokens); n > 0 {
				rs.tokens[n-1].end = g.e
				i++
				for i < len(gs) && unicode.IsSpace(gs[i].text[0]) {
					rs.tokens[n-1].end = gs[i].e
					i++
				}
				continue
			}
		}
		start, end := g.s, g.e
		cjk := isCJKStart(first)
		hasWord := cjk || isWordRune(first)
		i++
		if cjk {
			// One Han/kana grapheme is a token; closing punctuation and
			// spaces that follow belong with it so punctuation never flashes
			// alone at the start of a line.
			for i < len(gs) {
				ng := gs[i]
				nr := ng.text[0]
				if unicode.IsSpace(nr) {
					break
				}
				if isCJKStart(nr) || isWordRune(nr) {
					break
				}
				end = ng.e
				i++
			}
		} else {
			// A run without spaces or CJK boundaries (a word, number, URL,
			// code identifier, markdown emphasis, or punctuation) is one
			// token; letters/digits inside make it a word token.
			for i < len(gs) {
				ng := gs[i]
				nr := ng.text[0]
				if unicode.IsSpace(nr) || isCJKStart(nr) {
					break
				}
				end = ng.e
				if isWordRune(nr) {
					hasWord = true
				}
				i++
			}
		}
		rs.tokens = append(rs.tokens, revealToken{start: start, end: end, ready: true, cjk: cjk, hasWord: hasWord})
	}
	// The last token may still be growing: a Latin word waits for its
	// delimiter (a space, a CJK boundary, a sentence-ending mark) unless the
	// stream is over. A CJK grapheme is complete on its own; leading
	// whitespace and punctuation-only tokens (a list marker) wait with the
	// word they belong to.
	if streaming && len(rs.tokens) > 0 {
		last := &rs.tokens[len(rs.tokens)-1]
		if !last.cjk {
			lg := gs[len(gs)-1]
			lastSpace := len(lg.text) > 0 && unicode.IsSpace(lg.text[0])
			last.ready = last.hasWord && (lastSpace || endsStrongPunct(lg.text))
		}
	}
	return rs.tokens
}

// step returns how much of src shows this frame, and whether more is to
// come in.
func (rs *RevealState) step(c *ui.Context, src string, streaming bool, r *Reveal) (int, bool) {
	if r == nil {
		r = &DefaultReveal
	}
	if r.Blur > 0 {
		return rs.stepBlur(c, src, streaming, r)
	}
	now := c.Now()
	// Text a stream left to reveal still comes in once it is done; other
	// text a finished view is given shows at once, as does an edit.
	edited := rs.shown > len(src) || rs.shown > len(rs.src) || !strings.HasPrefix(src, rs.src[:rs.shown])
	pending := rs.revealing && rs.shown < len(rs.src) && !edited
	rs.src = src
	if !streaming && !pending || r.Unit == AtOnce || edited {
		rs.shown, rs.last, rs.revealing = len(src), now, streaming
		rs.marks = rs.marks[:0]
		return rs.shown, false
	}
	rs.revealing = true
	target := len(src)
	if streaming && r.Unit != ByWord && r.Unit != ByCharacter {
		// Only complete sentences, lines or paragraphs, while more is
		// coming.
		target = rs.shown
		for i := rs.shown; ; {
			e := unitEnd(src, i, len(src), r.Unit)
			if e < 0 {
				break
			}
			target, i = e, e
		}
	}
	if rs.shown >= target {
		// Nothing to show until more text comes, which builds a frame.
		rs.last = now
		return rs.shown, false
	}
	dt := now.Sub(rs.last)
	if rs.last.IsZero() || dt > 100*time.Millisecond {
		dt = 16 * time.Millisecond
	}
	rs.last = now
	catchUp := r.CatchUp
	if catchUp <= 0 {
		catchUp = 250 * time.Millisecond
	}
	backlog := target - rs.shown
	// As many bytes a second as show the backlog within catchUp, and at
	// least a few hundred, so that a trickle does not crawl.
	rate := max(float64(backlog)/catchUp.Seconds(), 240)
	rs.carry += rate * dt.Seconds()
	n := int(rs.carry)
	if n == 0 {
		return rs.shown, true
	}
	rs.carry -= float64(n)
	next := min(rs.shown+n, target)
	next = snap(src, next, target, r.Unit)
	if next > rs.shown {
		rs.marks = append(rs.marks, revealMark{rs.shown, now})
		rs.shown = next
	}
	return rs.shown, rs.shown < len(src)
}

// stepBlur is step's moving blur frontier. It reveals one complete token per
// Stagger (24 ms), speeding up when a burst is waiting but never leaving the
// frontier more than MaxBacklog tokens behind: an excessive middle folds into
// clear text at once and only the last BacklogTail tokens animate. Once the
// stream ends, what is left drains within Drain. Hidden windows keep their
// queue and pause; merely unfocused visible windows keep revealing.
func (rs *RevealState) stepBlur(c *ui.Context, src string, streaming bool, r *Reveal) (int, bool) {
	now := c.Now()
	// A finished view with no stream frontier behind it (history, an opened
	// conversation, an error settled elsewhere) shows everything crisp at
	// once: only text revealed while a stream is live enters blurred.
	if !streaming && !rs.revealing {
		rs.src, rs.shown, rs.last = src, len(src), now
		rs.marks = rs.marks[:0]
		return rs.shown, false
	}
	edited := rs.shown > len(src) || rs.shown > len(rs.src) || !strings.HasPrefix(src, rs.src[:rs.shown])
	if edited {
		// The source was rewritten rather than appended (for example an
		// unclosed code fence was replaced by its real block). Show what is
		// there crisp at once instead of replaying the whole answer; text
		// appended from now on animates normally.
		rs.src = src
		rs.shown = len(src)
		rs.carry = 0
		rs.marks = rs.marks[:0]
		rs.revealing = streaming
		rs.tokensSrc = ""
		rs.last = now
		rs.fade = 0
		return rs.shown, false
	}
	rs.src = src
	if r.Unit == AtOnce {
		rs.shown, rs.last, rs.revealing = len(src), now, streaming
		rs.marks = rs.marks[:0]
		return rs.shown, false
	}
	if c.WindowHidden() {
		// Pause revealing while nothing can be seen; tokens keep queueing.
		rs.revealing = true
		rs.last = now
		return rs.shown, false
	}
	tokens := rs.tokenize(src, streaming)
	ready := len(tokens)
	if streaming && ready > 0 && !tokens[ready-1].ready {
		ready--
	}
	// Advance past tokens already shown, and grow a token that was extended
	// in place (punctuation or a space appended after it was revealed).
	idx := 0
	for idx < len(tokens) && tokens[idx].end <= rs.shown {
		idx++
	}
	if idx < len(tokens) && tokens[idx].start < rs.shown {
		if tokens[idx].end > rs.shown {
			rs.shown = tokens[idx].end
		}
		idx++
	}
	if ready < idx {
		ready = idx
	}
	if idx >= ready {
		// Nothing ready that is not shown yet. Keep active marks animating
		// (fading out requests frames) but do not spin for a half-written word.
		// Whole-line mode keeps its absolute beat across idle frames.
		if r.LineWidth <= 0 {
			rs.last = now
		}
		return rs.shown, false
	}
	// A burst too large to pace: fold its middle into clear text, leaving
	// only the tail to enter through the frontier. Whole-line mode never
	// folds: folding dumps a batch of lines crisp in one frame, breaking
	// the constant 160ms cadence.
	pending := ready - idx
	stagger := r.Stagger
	if stagger <= 0 {
		stagger = 24 * time.Millisecond
	}
	drain := r.Drain
	if drain <= 0 {
		drain = 900 * time.Millisecond
	}
	minStagger := r.MinStagger
	if minStagger <= 0 {
		minStagger = 4 * time.Millisecond
	}
	maxBacklog := r.MaxBacklog
	if maxBacklog <= 0 {
		maxBacklog = 90
	}
	keepTail := r.BacklogTail
	if keepTail <= 0 {
		keepTail = 36
	}
	if pending > maxBacklog && r.LineWidth <= 0 {
		skip := pending - keepTail
		if skip > 0 {
			rs.shown = tokens[idx+skip-1].end
			idx += skip
			// Everything folded is crisp now.
			k := 0
			for k < len(rs.marks) && rs.marks[k].at < rs.shown {
				k++
			}
			if k > 0 {
				rs.marks = append(rs.marks[:0], rs.marks[k:]...)
			}
			pending = ready - idx
		}
	}
	if pending <= 0 {
		rs.last = now
		return rs.shown, false
	}
	if r.LineWidth > 0 {
		return rs.stepLine(c, src, streaming, r, tokens, idx, ready, stagger, drain, minStagger, now)
	}
	// Catch up when a burst waits: drain it in roughly Drain time, never
	// faster than MinStagger between tokens.
	pace := stagger
	if d := drain / time.Duration(pending); d < pace {
		pace = d
	}
	if pace < minStagger {
		pace = minStagger
	}
	rs.revealing = true
	if rs.last.IsZero() || now.Sub(rs.last) > 250*time.Millisecond {
		// Start (or resume after visibility returns) at the normal rhythm:
		// reveal one now, then stagger, never a single-frame burst.
		rs.last = now.Add(-pace)
	}
	revealed := false
	reduceMotion := c.Preferences().ReduceMotion
	for idx < ready && !now.Before(rs.last) {
		if !reduceMotion {
			at := rs.last
			rs.marks = append(rs.marks, revealMark{at: tokens[idx].start, t: at})
		}
		rs.shown = tokens[idx].end
		idx++
		revealed = true
		rs.last = rs.last.Add(pace)
		if rs.last.Before(now.Add(-4 * pace)) {
			// A stalled frame must not schedule a catch-up burst in the past.
			rs.last = now
		}
	}
	if !revealed {
		return rs.shown, true
	}
	return rs.shown, idx < ready
}

// tokenWidth estimates a token's visual width in CJK cells: a Han/kana
// grapheme is one cell, Latin letters and digits about half a cell.
// Markdown syntax counts too; the estimate only has to land near a real
// visual line, the painter still groups by the true wrapped line.
func tokenWidth(src string, tok revealToken) float32 {
	w := float32(0)
	for _, r := range src[tok.start:tok.end] {
		switch {
		case r == '\n':
		case isCJKStart(r):
			w++
		default:
			w += 0.52
		}
	}
	return w
}

// stepLine is the whole-line frontier: pending tokens accumulate until
// they span about LineWidth cells (or a newline ends the line), then the
// entire line appears in one frame under one clock. Lines start on a fixed
// absolute beat of Stagger (160ms in the main-window reference), so no
// burst can accelerate or bunch them; a ~3-line graded frontier forms
// naturally against the 650ms resolve. A partial line holds whole until
// LineWait so slow streams never stall, and a long idle gap resets the
// beat so a backgrounded window never replays missed lines in a batch.
func (rs *RevealState) stepLine(c *ui.Context, src string, streaming bool, r *Reveal, tokens []revealToken, idx, ready int, stagger, _, _ time.Duration, now time.Time) (int, bool) {
	rs.revealing = true
	if c.Preferences().ReduceMotion {
		rs.shown = tokens[ready-1].end
		rs.last = now
		return rs.shown, false
	}
	if rs.pendingAt != rs.shown || rs.pendingSince.IsZero() {
		rs.pendingAt, rs.pendingSince = rs.shown, now
	}
	// The next line: tokens up to LineWidth cells or a newline.
	end, width, ended := idx, float32(0), false
	for end < ready {
		tok := tokens[end]
		width += tokenWidth(src, tok)
		end++
		if strings.Contains(src[tok.start:tok.end], "\n") {
			ended = true
			break
		}
		if width >= r.LineWidth {
			ended = true
			break
		}
	}
	wait := r.LineWait
	if wait <= 0 {
		wait = 420 * time.Millisecond
	}
	if !ended && streaming && now.Sub(rs.pendingSince) < wait {
		// The line is still arriving; hold it whole rather than letting
		// it grow. Returning true keeps frames coming for the timeout.
		return rs.shown, true
	}
	beat := stagger
	if beat <= 0 {
		beat = 160 * time.Millisecond
	}
	if rs.last.IsZero() {
		// First line starts now, establishing the beat.
		rs.last = now.Add(-beat)
	}
	// The next beat on the absolute grid. A line that only became
	// releasable after its slot (it waited for the rest of the line, or the
	// stream paused) starts a fresh beat instead of a stale one: marking it
	// with a past time would show it already half resolved and let the
	// beats after it bunch up in consecutive frames.
	next := rs.last.Add(beat)
	if now.Before(next) {
		return rs.shown, true
	}
	at := next
	if now.Sub(at) > beat/4 {
		at = now
	}
	for k := idx; k < end; k++ {
		rs.marks = append(rs.marks, revealMark{at: tokens[k].start, t: at})
	}
	rs.shown = tokens[end-1].end
	rs.last = at
	rs.pendingAt, rs.pendingSince = rs.shown, now
	return rs.shown, end < ready
}

// snap moves offset i of src forward to the end of the unit it is in.
func snap(src string, i, target int, u RevealUnit) int {
	switch u {
	case ByWord:
		// Up to a space, or to an ideograph or a kana, each a word: past
		// the one i is at or inside, else up to the next.
		at := i
		for i > 0 && i < len(src) && !utf8.RuneStart(src[i]) {
			i--
		}
		for i < target && src[i] != ' ' && src[i] != '\n' {
			r, n := utf8.DecodeRuneInString(src[i:])
			if text.StandsAlone(r) {
				if i <= at {
					i += n
				}
				break
			}
			i += n
		}
		i = min(i, target)
		for i < target && (src[i] == ' ' || src[i] == '\n') {
			i++
		}
	case BySentence, ByLine, ByParagraph:
		if e := unitEnd(src, i, target, u); e >= 0 {
			i = e
		} else {
			i = target
		}
	}
	for i < target && !utf8.RuneStart(src[i]) {
		i++
	}
	return i
}

// unitEnd returns where the first sentence, line or paragraph of src
// ending after i and by limit ends, or -1.
func unitEnd(src string, i, limit int, u RevealUnit) int {
	switch u {
	case ByLine:
		if k := strings.IndexByte(src[i:limit], '\n'); k >= 0 {
			return i + k + 1
		}
	case ByParagraph:
		if k := strings.Index(src[i:limit], "\n\n"); k >= 0 {
			return i + k + 2
		}
	case BySentence:
		for j := i; j < limit; {
			r, n := utf8.DecodeRuneInString(src[j:limit])
			j += n
			switch r {
			case '\n':
				return j
			case '.', '!', '?', '…':
				// Closing quotes and brackets go with it, then a space.
				for j < limit && strings.IndexByte(`"')]*_`, src[j]) >= 0 {
					j++
				}
				if j < limit && (src[j] == ' ' || src[j] == '\n') {
					return j + 1
				}
			case '。', '！', '？':
				return j
			}
		}
	}
	return -1
}

func (rs *RevealState) fadeAt(now time.Time, reduceMotion bool, r *Reveal) func(src int) float32 {
	if r == nil {
		r = &DefaultReveal
	}
	fade := r.Fade
	if fade == 0 {
		fade = 300 * time.Millisecond
	}
	// Marks done fading are gone.
	k := 0
	for k < len(rs.marks) && (fade < 0 || now.Sub(rs.marks[k].t) >= fade) {
		k++
	}
	rs.marks = append(rs.marks[:0], rs.marks[k:]...)
	if len(rs.marks) == 0 || fade < 0 || reduceMotion {
		rs.marks = rs.marks[:0]
		return nil
	}
	rs.fade = fade
	marks := rs.marks
	return func(src int) float32 {
		if src < marks[0].at {
			return 1
		}
		// The last mark at or before src.
		lo, hi := 0, len(marks)
		for lo < hi {
			m := (lo + hi) / 2
			if marks[m].at <= src {
				lo = m + 1
			} else {
				hi = m
			}
		}
		age := now.Sub(marks[lo-1].t)
		a := float32(age) / float32(fade)
		// Quantized very finely (64 steps) so the fade is visually continuous
		// at 120 Hz, while spans of text revealed together still merge into one.
		return min(1, float32(int(easeOut(a)*64))/64)
	}
}

// lookAt returns the paint of text at a source offset for the frontier:
// plain fade when r.Blur is zero (alpha only), or the blur frontier where
// each token's age drives its fill alpha and blur radius.
// A nil result means everything is crisp.
func (rs *RevealState) lookAt(now time.Time, reduceMotion bool, r *Reveal) func(src int) revealLook {
	if r == nil {
		r = &DefaultReveal
	}
	if r.Blur <= 0 {
		f := rs.fadeAt(now, reduceMotion, r)
		if f == nil {
			return nil
		}
		return func(src int) revealLook { return revealLook{alpha: f(src)} }
	}
	fade := r.Fade
	if fade == 0 {
		fade = 700 * time.Millisecond
	}
	// Marks done resolving are gone.
	k := 0
	for k < len(rs.marks) && (fade < 0 || now.Sub(rs.marks[k].t) >= fade) {
		k++
	}
	if k > 0 {
		rs.marks = append(rs.marks[:0], rs.marks[k:]...)
	}
	if len(rs.marks) == 0 || fade < 0 || reduceMotion {
		rs.marks = rs.marks[:0]
		return nil
	}
	rs.fade = fade
	marks := rs.marks
	maxBlur := r.Blur
	crisp := revealLook{alpha: 1, blurMode: true, e: 1, blurMax: maxBlur}
	return func(src int) revealLook {
		if src < marks[0].at {
			return crisp
		}
		lo, hi := 0, len(marks)
		for lo < hi {
			m := (lo + hi) / 2
			if marks[m].at <= src {
				lo = m + 1
			} else {
				hi = m
			}
		}
		age := now.Sub(marks[lo-1].t)
		if age >= fade {
			return crisp
		}
		if age < 0 {
			age = 0
		}
		p := float32(age) / float32(fade)
		// The reference's .vl.in: 0% { opacity: 0; filter: blur(7px) }
		// → 100% { opacity: 1; filter: blur(0) } over 650ms with
		// cubic-bezier(.22,.61,.36,1), uniform across the whole visual line.
		e := blurEase(p)
		// Quantize the eased progress finely (1024 steps) so opacity
		// interpolates continuously at 120Hz; all spans sharing one mark
		// still have the same look and merge into one span.
		e = float32(int(e*1024+0.5)) / 1024
		if e > 1 {
			e = 1
		}
		// Continuous blur radius: the whole line is drawn as one blurred
		// layer image, so the radius is no longer quantized to protect a
		// per-glyph mask cache (which made softness visibly step).
		sigma := maxBlur * (1 - e)
		if sigma < 0.01 {
			sigma = 0
		}
		alpha := e
		if e >= 1 {
			return crisp
		}
		return revealLook{alpha: alpha, blur: sigma, blurMode: true, e: e, blurMax: maxBlur}
	}
}

// blurEase is the reference's .vl.in curve, cubic-bezier(.22,.61,.36,1):
// quick lift out of blur(7px), long gentle settle into crispness over 650ms.
var blurEase = ui.CubicBezier(0.22, 0.61, 0.36, 1)

func easeOut(t float32) float32 {
	t = min(max(t, 0), 1)
	u := 1 - t
	return 1 - u*u*u
}

// fading reports whether text still fades in.
func (rs *RevealState) fading() bool { return len(rs.marks) > 0 }

// revealed reports whether all of the source shows, done fading in.
func (rs *RevealState) revealed() bool { return rs.shown >= len(rs.src) && !rs.fading() }
