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
// When Blur is positive, text instead enters through a moving blur frontier:
// tokens are paced one at a time (Stagger, 20 ms by default), and each token
// starts blurred and faint and resolves in place over Fade (550 ms by default).
// A token past that moving frontier is drawn as a blurred shadow of its glyphs
// under its faint fill, so it costs no element or layer per word and leaves
// layout, shaping, bidi, selection and copying untouched.
type Reveal struct {
	// Unit is what shows at a time: a word by default.
	Unit RevealUnit
	// CatchUp is how long text that came waits at most before it shows:
	// 250 ms when zero. Text comes in faster the more there is waiting.
	CatchUp time.Duration
	// Fade is how long text takes to fade in: 300 ms when zero, none when
	// negative, nor when the desktop asks for less motion.
	Fade time.Duration

	// Blur is the largest blur of a token entering, as a standard deviation
	// in DIPs: zero keeps the plain fade. A positive value selects the blur
	// frontier and paces tokens one at a time.
	Blur float32
	// Stagger is the interval between tokens in blur mode: 20 ms when zero.
	Stagger time.Duration
	// Shadow is how opaque the blurred shadow is at entry: 0.55 when zero.
	Shadow float32
	// BlurLevels quantizes the blur radius: 10 when zero. Quantizing keeps the
	// glyph shadow raster cache small and reuses masks across frames.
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
// opacity, blur its Gaussian sigma in DIPs (zero for crisp text), and shadow
// the opacity of the blurred shadow standing in for it while it resolves.
type revealLook struct {
	alpha  float32
	blur   float32
	shadow float32
	// Blur mode keeps the eased line-reveal progress too, so the painter can
	// group spans by visual line and give the whole line one clock.
	blurMode bool
	e        float32
	blurMax  float32
}

func (l revealLook) clear() bool { return l.alpha >= 1 && l.blur == 0 && l.shadow == 0 }

// blockAlpha is the opacity for non-text blocks (code blocks, tables, math
// and list markers) that cannot carry the per-glyph blur shadow. Keeping a
// readable floor makes them settle in place instead of nearly vanishing while
// the newest line resolves.
func (l revealLook) blockAlpha() float32 {
	return l.alpha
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
// Stagger (20 ms), speeding up when a burst is waiting but never leaving the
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
		rs.last = now
		return rs.shown, false
	}
	// A burst too large to pace: fold its middle into clear text, leaving
	// only the tail to enter through the frontier.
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
	if pending > maxBacklog {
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

// fader returns the opacity of text at a source offset as it fades in,
// or nil when nothing fades. It is kept for callers that only want opacity;
// blur frontiers use lookAt.
func (rs *RevealState) fader(c *ui.Context, r *Reveal) func(src int) float32 {
	return rs.fadeAt(c.Now(), c.Preferences().ReduceMotion, r)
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
// each token's age drives its fill alpha, shadow opacity and blur radius.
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
		fade = 620 * time.Millisecond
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
	levels := r.BlurLevels
	if levels <= 0 {
		levels = 10
	}
	_ = r.Shadow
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
		// The reference curve: opacity .15 and blur(2px) at 0%, opacity 1
		// and blur 0 at 100%, over .9s with cubic-bezier(.22,1,.36,1).
		// The strong ease-out resolves the blur within the first fifth of
		// the duration, leaving only a gentle fade at the end.
		e := blurEase(p)
		// Quantize the eased progress so spans revealed together merge, and
		// let the painter derive opacity and blur from it.
		e = float32(int(e*64+0.5)) / 64
		if e > 1 {
			e = 1
		}
		sigma := maxBlur * (1 - e)
		if levels > 1 {
			q := float32(int(sigma/maxBlur*float32(levels)+0.5)) / float32(levels)
			sigma = q * maxBlur
		}
		if sigma < maxBlur/float32(levels)*0.5 {
			sigma = 0
		}
		alpha := 0.15 + 0.85*e
		if e >= 1 {
			return crisp
		}
		return revealLook{alpha: alpha, blur: sigma, blurMode: true, e: e, blurMax: maxBlur}
	}
}

// blurEase is cubic-bezier(.22,1,.36,1), the reference's ease for a
// streaming line's blur and opacity, solved for its parameter.
func blurEase(x float32) float32 {
	x = min(max(x, 0), 1)
	if x <= 0 || x >= 1 {
		return x
	}
	lo, hi := float32(0), float32(1)
	for i := 0; i < 14; i++ {
		t := (lo + hi) / 2
		u := 1 - t
		px := 3*u*u*t*0.22 + 3*u*t*t*0.36 + t*t*t
		if px < x {
			lo = t
		} else {
			hi = t
		}
	}
	t := (lo + hi) / 2
	u := 1 - t
	return 1 - u*u*u
}

func easeOut(t float32) float32 {
	t = min(max(t, 0), 1)
	u := 1 - t
	return 1 - u*u*u
}

// fading reports whether text still fades in.
func (rs *RevealState) fading() bool { return len(rs.marks) > 0 }

// revealed reports whether all of the source shows, done fading in.
func (rs *RevealState) revealed() bool { return rs.shown >= len(rs.src) && !rs.fading() }
