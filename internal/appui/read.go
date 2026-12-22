package appui

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"deepmac/internal/model"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

type readingStyle uint8

const (
	readingNormal readingStyle = iota
	readingBold
	readingCode
	readingHeading
	readingMuted
)

type readingToken struct {
	Text   string
	Weight float64
	Style  readingStyle
}

type readingSegment struct {
	src    string
	weight float64
	tokens []readingToken
	code   bool
	math   bool
}

type readSegCacheEntry struct {
	src         string
	segs        []readingSegment
	totalWeight float64
	baseKey     string
	baseSpans   [][]ui.Span
}

// splitReadingSegments splits markdown into top-level blocks (blank-line
// separated, respecting fenced code and $$ math blocks) and tokenizes each
// block into words/characters for word-by-word read-aloud highlighting.
func splitReadingSegments(src string) []readingSegment {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var blocks []struct {
		text string
		code bool
		math bool
	}
	var buf []string
	inFence := false
	fenceMark := ""
	inMath := false
	flush := func() {
		if len(buf) == 0 {
			return
		}
		text := strings.TrimRight(strings.Join(buf, "\n"), "\n")
		buf = buf[:0]
		if strings.TrimSpace(text) == "" {
			return
		}
		trim := strings.TrimSpace(text)
		blocks = append(blocks, struct {
			text string
			code bool
			math bool
		}{
			text: text,
			code: strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~"),
			math: strings.HasPrefix(trim, "$$"),
		})
	}
	for _, raw := range lines {
		trim := strings.TrimSpace(raw)
		if !inFence && !inMath && trim == "" {
			flush()
			continue
		}
		if !inMath && (strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~")) {
			mark := trim[:3]
			if !inFence {
				inFence = true
				fenceMark = mark
			} else if mark == fenceMark {
				inFence = false
			}
		} else if !inFence && trim == "$$" {
			inMath = !inMath
		}
		buf = append(buf, raw)
	}
	flush()
	segs := make([]readingSegment, 0, len(blocks))
	for _, b := range blocks {
		var tokens []readingToken
		switch {
		case b.code:
			tokens = tokenizeCodeBlock(b.text)
		case b.math:
			tokens = tokenizePlain(stripMathFences(b.text), readingNormal)
		default:
			tokens = tokenizeProse(b.text)
		}
		if len(tokens) == 0 {
			continue
		}
		var w float64
		for _, t := range tokens {
			w += t.Weight
		}
		if w < 0.5 {
			w = 0.5
		}
		segs = append(segs, readingSegment{src: b.text, weight: w, tokens: tokens, code: b.code, math: b.math})
	}
	return segs
}

func stripMathFences(text string) string {
	lines := strings.Split(text, "\n")
	out := lines[:0]
	for _, l := range lines {
		if strings.TrimSpace(l) == "$$" {
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

func tokenizeCodeBlock(text string) []readingToken {
	lines := strings.Split(text, "\n")
	if len(lines) > 0 {
		trim := strings.TrimSpace(lines[0])
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			lines = lines[1:]
		}
	}
	if len(lines) > 0 {
		trim := strings.TrimSpace(lines[len(lines)-1])
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			lines = lines[:len(lines)-1]
		}
	}
	return tokenizePlain(strings.Join(lines, "\n"), readingCode)
}

// tokenizeProse converts markdown prose into styled tokens. Inline syntax is
// stripped while bold/heading/list structure is preserved for a clean reader.
func tokenizeProse(text string) []readingToken {
	var out []readingToken
	lines := strings.Split(text, "\n")
	for li, raw := range lines {
		line := strings.TrimRight(raw, " \t")
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		if li > 0 {
			out = append(out, readingToken{Text: "\n", Weight: 0.18, Style: readingNormal})
		}
		style := readingNormal
		if strings.HasPrefix(trim, "|") && strings.HasSuffix(trim, "|") {
			// Keep table rows readable as spaced text.
			trim = strings.Trim(trim, "|")
			trim = strings.ReplaceAll(trim, "|", "  ")
			if strings.Trim(trim, "-: ") == "" {
				continue
			}
		}
		if strings.HasPrefix(trim, "#") {
			i := 0
			for i < len(trim) && trim[i] == '#' {
				i++
			}
			if i > 0 && i <= 6 && (i == len(trim) || trim[i] == ' ') {
				style = readingHeading
				trim = strings.TrimSpace(trim[i:])
			}
		}
		if strings.HasPrefix(trim, "> ") || trim == ">" {
			style = readingMuted
			trim = strings.TrimSpace(strings.TrimPrefix(trim, ">"))
		}
		for _, prefix := range []string{"- ", "* ", "+ "} {
			if strings.HasPrefix(trim, prefix) {
				out = append(out, readingToken{Text: "• ", Weight: 0.12, Style: readingMuted})
				trim = strings.TrimSpace(trim[len(prefix):])
				break
			}
		}
		if isHorizontalRule(trim) {
			continue
		}
		trim = stripReferenceMarkers(trim)
		runs := parseInlineRuns(trim, style)
		for _, r := range runs {
			out = append(out, tokenizeRun(r.text, r.style)...)
		}
	}
	return out
}

func isHorizontalRule(s string) bool {
	if len(s) < 3 {
		return false
	}
	c := s[0]
	if c != '-' && c != '*' && c != '_' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] != c && s[i] != ' ' {
			return false
		}
	}
	return true
}

func stripReferenceMarkers(s string) string {
	for {
		i := strings.Index(s, "[reference:")
		if i < 0 {
			return s
		}
		j := strings.IndexByte(s[i:], ']')
		if j < 0 {
			return s
		}
		s = s[:i] + s[i+j+1:]
	}
}

type inlineRun struct {
	text  string
	style readingStyle
}

func parseInlineRuns(s string, base readingStyle) []inlineRun {
	var runs []inlineRun
	var buf strings.Builder
	bold := false
	code := false
	flush := func() {
		if buf.Len() == 0 {
			return
		}
		st := base
		if code {
			st = readingCode
		} else if bold || base == readingHeading {
			st = readingBold
			if base == readingHeading {
				st = readingHeading
			}
		}
		runs = append(runs, inlineRun{text: buf.String(), style: st})
		buf.Reset()
	}
	for i := 0; i < len(s); {
		if s[i] == '`' {
			flush()
			code = !code
			i++
			continue
		}
		if !code && strings.HasPrefix(s[i:], "**") {
			flush()
			bold = !bold
			i += 2
			continue
		}
		if !code && strings.HasPrefix(s[i:], "__") {
			flush()
			bold = !bold
			i += 2
			continue
		}
		if !code && (s[i] == '*' || s[i] == '_') {
			// Emphasis markers are dropped; the words stay in the base style.
			i++
			continue
		}
		if !code && s[i] == '\\' && i+1 < len(s) {
			buf.WriteByte(s[i+1])
			i += 2
			continue
		}
		if !code && s[i] == '[' {
			if label, next, ok := parseMarkdownLink(s, i); ok {
				buf.WriteString(label)
				i = next
				continue
			}
		}
		if !code && s[i] == '<' {
			if end := strings.IndexByte(s[i:], '>'); end > 0 && end < 48 {
				inner := s[i+1 : i+end]
				if !strings.ContainsAny(inner, " \t") {
					i += end + 1
					continue
				}
			}
		}
		buf.WriteByte(s[i])
		i++
	}
	flush()
	return runs
}

func parseMarkdownLink(s string, start int) (label string, next int, ok bool) {
	// Supports [label](url), ![alt](url) is handled when the '!' remains in
	// text (it will be shown as a small prefix before the alt text).
	i := start + 1
	depth := 1
	for i < len(s) && depth > 0 {
		switch s[i] {
		case '[':
			depth++
		case ']':
			depth--
		}
		i++
	}
	if depth != 0 || i >= len(s) || s[i] != '(' {
		return "", 0, false
	}
	label = s[start+1 : i-1]
	j := i + 1
	paren := 1
	for j < len(s) && paren > 0 {
		switch s[j] {
		case '(':
			paren++
		case ')':
			paren--
		}
		j++
	}
	if paren != 0 {
		return "", 0, false
	}
	return label, j, true
}

func tokenizeRun(s string, style readingStyle) []readingToken {
	if s == "" {
		return nil
	}
	var out []readingToken
	runes := []rune(s)
	for i := 0; i < len(runes); {
		r := runes[i]
		switch {
		case unicode.IsSpace(r):
			j := i
			for j < len(runes) && unicode.IsSpace(runes[j]) {
				j++
			}
			out = append(out, readingToken{Text: string(runes[i:j]), Weight: 0.12 * float64(j-i), Style: style})
			i = j
		case r >= 0x2E80:
			out = append(out, readingToken{Text: string(r), Weight: 1.0, Style: style})
			i++
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' || r == '-':
			j := i
			for j < len(runes) && (unicode.IsLetter(runes[j]) || unicode.IsDigit(runes[j]) || runes[j] == '\'' || runes[j] == '-') {
				j++
			}
			w := 0.35 * float64(j-i)
			if w < 0.35 {
				w = 0.35
			}
			out = append(out, readingToken{Text: string(runes[i:j]), Weight: w, Style: style})
			i = j
		default:
			w := 0.45
			if style == readingCode {
				w = 0.22
			}
			out = append(out, readingToken{Text: string(r), Weight: w, Style: style})
			i++
		}
	}
	return out
}

func tokenizePlain(s string, style readingStyle) []readingToken {
	if s == "" {
		return nil
	}
	var out []readingToken
	runes := []rune(s)
	for i := 0; i < len(runes); {
		r := runes[i]
		if r == '\n' {
			out = append(out, readingToken{Text: "\n", Weight: 0.3, Style: style})
			i++
			continue
		}
		j := i
		for j < len(runes) && runes[j] != '\n' {
			j++
		}
		out = append(out, tokenizeRun(string(runes[i:j]), style)...)
		i = j
	}
	return out
}

// spokenWeight estimates the speaking weight of markdown text; used by tests
// and as a fallback.
func spokenWeight(s string) float64 {
	var w float64
	for _, r := range s {
		switch {
		case unicode.IsSpace(r):
			continue
		case r >= 0x2E80:
			w += 1.0
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			w += 0.35
		default:
			w += 0.45
		}
	}
	return w
}

func (a *App) readingSegments(msgID, src string) readSegCacheEntry {
	if c, ok := a.readSegCache[msgID]; ok && c.src == src {
		return c
	}
	segs := splitReadingSegments(src)
	var total float64
	for _, s := range segs {
		total += s.weight
	}
	c := readSegCacheEntry{src: src, segs: segs, totalWeight: total}
	if len(a.readSegCache) > 16 {
		a.readSegCache = map[string]readSegCacheEntry{}
	}
	a.readSegCache[msgID] = c
	return c
}

// readingPosition maps the audio playback position to a block, token and the
// progress within that token (0..1) for smooth word-level highlighting.
func (a *App) readingPosition(msgID string, cache readSegCacheEntry) (seg, tok int, frac float32) {
	seg, tok = -1, -1
	if len(cache.segs) == 0 {
		return
	}
	var pos, totalDur float64
	if a.readDemoMsg == msgID && !a.readDemoAt.IsZero() {
		totalDur = cache.totalWeight / 4.3
		pos = time.Since(a.readDemoAt).Seconds()
		if pos > totalDur {
			pos = totalDur
		}
	} else {
		a.ttsMu.Lock()
		st := a.tts
		a.ttsMu.Unlock()
		if st.id != msgID || st.player == nil || st.cancel == nil {
			return -1, -1, 0
		}
		pos = st.player.Position().Seconds()
		receivedDur := 0.0
		if st.received != nil {
			receivedDur = float64(st.received.Load()) / 2.0 / 24000.0
		}
		synthesized := st.synthesized != nil && st.synthesized.Load()
		if synthesized && receivedDur > 0 {
			totalDur = receivedDur
		} else {
			// While PCM is still arriving the received duration keeps growing,
			// which would shrink pos/totalDur and drag the highlight backwards.
			// Use the text-derived estimate until synthesis completes.
			totalDur = cache.totalWeight / 4.3
		}
	}
	if totalDur <= 0.05 {
		return 0, 0, 0
	}
	// Position() is already in heard audio time (speed-independent), so it
	// tracks the voice through rate changes. Advance a monotonic progress value
	// so a late-arriving, longer total duration can never move the highlight
	// backwards. A small lead makes the block arrive with the word instead of
	// trailing it.
	f := pos / totalDur
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	if float32(f) > a.readMonotonic {
		a.readMonotonic = float32(f)
	}
	// Player position arrives in coarse chunks; ease toward the monotonic
	// target so the karaoke highlight glides with the voice instead of
	// jumping on each poll. A large gap (seek/new message) snaps directly.
	targetP := float32(f)
	sm := a.readSmooth
	if a.readSmoothAt.IsZero() || time.Since(a.readSmoothAt) > 400*time.Millisecond ||
		targetP < sm || targetP-sm > 0.12 {
		sm = targetP
	} else {
		sm += (targetP - sm) * 0.34
	}
	a.readSmooth = sm
	a.readSmoothAt = time.Now()
	f = float64(sm)
	target := f * cache.totalWeight
	var cum float64
	for i, s := range cache.segs {
		if target <= cum+s.weight || i == len(cache.segs)-1 {
			local := target - cum
			if local < 0 {
				local = 0
			}
			var tcum float64
			for j, t := range s.tokens {
				if local <= tcum+t.Weight || j == len(s.tokens)-1 {
					tf := 0.0
					if t.Weight > 0 {
						tf = (local - tcum) / t.Weight
					}
					if tf < 0 {
						tf = 0
					}
					if tf > 1 {
						tf = 1
					}
					return i, j, float32(tf)
				}
				tcum += t.Weight
			}
			return i, 0, 0
		}
		cum += s.weight
	}
	last := len(cache.segs) - 1
	lt := len(cache.segs[last].tokens) - 1
	if lt < 0 {
		lt = 0
	}
	return last, lt, 1
}

// readingActiveSegment is kept for callers that only need the block index.
func (a *App) readingActiveSegment(msgID string, cache readSegCacheEntry) int {
	seg, _, _ := a.readingPosition(msgID, cache)
	return seg
}

func (a *App) buildReadingBaseSpans(cache *readSegCacheEntry, p palette, baseSize, ls float32) {
	key := fmt.Sprintf("%v|%v|%v|%.1f|%.2f|%.2f", p.dark, p.accent, currentAccentID(), baseSize, ls, float32(1))
	if cache.baseKey == key && len(cache.baseSpans) == len(cache.segs) {
		return
	}
	spans := make([][]ui.Span, len(cache.segs))
	for i, seg := range cache.segs {
		row := make([]ui.Span, len(seg.tokens))
		for j, t := range seg.tokens {
			sp := ui.Span{Text: t.Text, Size: baseSize, Weight: 420, Color: p.text}
			switch t.Style {
			case readingBold:
				sp.Weight = 650
			case readingHeading:
				sp.Size = baseSize * 1.18
				sp.Weight = 660
			case readingCode:
				sp.Font = "Menlo"
				sp.Size = baseSize * 0.88
				sp.Weight = 430
			case readingMuted:
				sp.Color = p.muted
			}
			if t.Text == "\n" {
				sp.Size = baseSize
			}
			row[j] = sp
		}
		spans[i] = row
	}
	cache.baseKey = key
	cache.baseSpans = spans
}

func currentAccentID() string {
	if current != nil {
		return current.accentID
	}
	return ""
}

// renderReadingAnswer renders the answer being read with word-by-word
// karaoke highlighting that follows the audio playback position. Past words
// settle in the accent color while the active word fades in a soft accent
// pill; the active block scrolls smoothly into view.
func (a *App) renderReadingAnswer(c *ui.Context, p palette, m model.Message, ls float32) {
	src := m.Text()
	cache := a.readingSegments(m.ID, src)
	if len(cache.segs) == 0 {
		return
	}
	stg := a.svc.Settings()
	baseSize := float32(stg.FontSize)
	if baseSize <= 0 {
		baseSize = 15
	}
	lineH := float32(stg.LineHeight)
	if lineH <= 0 {
		lineH = 1.65
	}
	a.buildReadingBaseSpans(&cache, p, baseSize, ls)
	// Store the rebuilt cache (base spans are derived data).
	a.readSegCache[m.ID] = cache

	activeSeg, activeTok, activeFrac := a.readingPosition(m.ID, cache)

	scrollEl := ui.Scroll(c).Key("read-scroll-" + m.ID).FillWidth().MaxHeight(430).
		TrackScroll(&a.readScroll)
	var segEls []ui.Element
	scrollEl.Children(func() {
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			for i := range cache.segs {
				i := i
				seg := cache.segs[i]
				el := ui.Column(c).Key(fmt.Sprintf("read-seg-%s-%d", m.ID, i)).
					FillWidth().Padding(5, 10, 5, 10).Radius(10)
				if seg.code {
					el.Background(p.bg).Border(1, p.border).Radius(10).Padding(9, 12, 9, 12)
				}
				el.Children(func() {
					if seg.math {
						a.mdRefMsg = m
						a.mdCtx = c
						md := markdown.View(c, seg.src, &a.md)
						md.Key(fmt.Sprintf("read-md-%s-%d", m.ID, i))
						if ls != 0 {
							md.LetterSpacing(ls)
						}
						return
					}
					base := cache.baseSpans[i]
					spans := base
					if i == activeSeg && activeTok >= 0 {
						spans = make([]ui.Span, len(base))
						copy(spans, base)
						// Watercolor-marker wash. Every already-read token gets the
						// same soft translucent tint with Radius 0 and PaddingX 0,
						// so mygo draws each glyph run edge to edge and they tile
						// into ONE continuous stroke. Rounded rects were widened by
						// the renderer and overlapped their neighbours, whose alphas
						// stacked into the dark seams that looked like stacked blocks.
						// PaddingY only lifts the wash above and below the glyphs,
						// giving the soft, slightly uneven edge of a marker stroke.
						f := clamp01(activeFrac)
						f = f * f * (3 - 2*f) // smoothstep: the tip follows the voice
						wash := p.accent.Alpha(0.20)
						for j := range spans {
							if j > activeTok || spans[j].Text == "\n" {
								continue
							}
							spans[j].Color = p.accent
							spans[j].Background = wash
							spans[j].Radius = 0
							spans[j].PaddingY = 2.5
						}
						// The wet tip: a deeper pool of colour on the word being
						// spoken, easing back into the wash as the voice moves on.
						// No radius or horizontal padding, so it stays within the
						// same continuous band instead of forming a raised block.
						if activeTok < len(spans) && spans[activeTok].Text != "\n" {
							cur := &spans[activeTok]
							cur.Background = p.accent.Alpha(0.20 + 0.26*(1-f))
							cur.Color = ui.Hex("#ffffff")
							cur.Weight = 620
							cur.Radius = 0
							cur.PaddingY = 2.5
						}
					}
					rt := ui.RichText(c, spans...)
					rt.Key(fmt.Sprintf("read-rt-%s-%d", m.ID, i)).
						FontSize(baseSize).LineHeight(lineH)
					if ls != 0 {
						rt.LetterSpacing(ls)
					}
				})
				segEls = append(segEls, el)
			}
		})
	})

	sb := scrollEl.Bounds()
	if sb.H > 0 {
		for i, el := range segEls {
			if b := el.Bounds(); b.H > 0 {
				a.readSegY[i] = b.Y - sb.Y + a.readScroll.Y
			}
		}
	}
	if activeSeg >= 0 {
		a.readActiveSeg = activeSeg
		a.readActiveTok = activeTok
		a.readSegMsg = m.ID
		if y, ok := a.readSegY[activeSeg]; ok && sb.H > 0 {
			// Keep the active block inside a comfortable band using a steady
			// glide. Scrolling only when the block leaves the band avoids the
			// repeated up/down jump that centering on every segment causes,
			// and the motion stays smooth even when playback speed changes.
			viewTop := a.readScroll.Y
			leading := sb.H * 0.22
			trailing := sb.H * 0.72
			blockH := float32(0)
			if b := segEls[activeSeg].Bounds(); b.H > 0 {
				blockH = b.H
			}
			targetY := viewTop
			if y < viewTop+leading {
				targetY = y - leading
			} else if y+blockH > viewTop+trailing {
				targetY = y + blockH - trailing
			}
			if targetY < 0 {
				targetY = 0
			}
			if a.readScroll.MaxY > 0 && targetY > a.readScroll.MaxY {
				targetY = a.readScroll.MaxY
			}
			if diff := targetY - a.readScroll.Y; diff > 2 || diff < -2 {
				a.readScroll.ScrollTo(0, targetY, ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut})
			}
		}
	}
	// Redraw at ~60fps while playing so word highlights cross-fade smoothly
	// and stay locked to the audio position.
	if time.Since(a.readTickAt) > 15*time.Millisecond {
		a.readTickAt = time.Now()
		time.AfterFunc(16*time.Millisecond, a.redraw)
	}
}
