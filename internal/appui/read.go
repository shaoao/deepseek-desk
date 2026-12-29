package appui

import (
	"fmt"
	"math"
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

// advanceReadSmooth predicts the heard source-time position at the current
// playback speed and gently pulls it toward the measured audio position. The
// small real-time lead scales with speed, so the highlight stays locked to the
// voice at 1× and 2× alike instead of trailing behind.
func advanceReadSmooth(prev, pos, speed, dt float64, fresh bool, totalDur float64) float64 {
	const (
		// Lead the spoken position a little so the background always arrives
		// at the next sentence slightly before the voice does; measured in
		// real-time seconds and scaled by speed below so 2x stays in sync.
		leadSeconds = 0.35
		tau         = 0.016 // correction time constant, seconds
	)
	if speed <= 0 {
		speed = 1
	}
	clampDur := func(v float64) float64 {
		if v < 0 {
			return 0
		}
		if totalDur > 0 && v > totalDur {
			return totalDur
		}
		return v
	}
	target := clampDur(pos + leadSeconds*speed)
	if fresh || prev <= 0 {
		return target
	}
	if dt <= 0 {
		return clampDur(prev)
	}
	if dt > 0.25 || target < prev-0.15 {
		return target
	}
	pred := prev + dt*speed
	alpha := 1 - math.Exp(-dt/tau)
	return clampDur(pred + (target-pred)*alpha)
}

// readingPosition maps the audio playback position to a block, token and the
// progress within that token (0..1) for smooth word-level highlighting.
func (a *App) readingPosition(msgID string, cache readSegCacheEntry) (seg, tok int, frac float32) {
	seg, tok = -1, -1
	if len(cache.segs) == 0 {
		return
	}
	var pos, totalDur, speed float64
	speed = 1
	if a.readDemoMsg == msgID && !a.readDemoAt.IsZero() {
		rate := a.readWeightRate
		if rate <= 0 {
			rate = 4.3
		}
		totalDur = cache.totalWeight / rate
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
		if a.readSpeed > 0 {
			speed = a.readSpeed
		}
		receivedDur := 0.0
		if st.received != nil {
			receivedDur = float64(st.received.Load()) / 2.0 / 24000.0
		}
		synthesized := st.synthesized != nil && st.synthesized.Load()
		if synthesized && receivedDur > 0 {
			totalDur = receivedDur
			// Learn the account voice's real speaking rate from a completed
			// prose-only read. Answers with code blocks / math are skipped
			// because the server's reading pace there is very different, and
			// that skew used to make subsequent prose highlights lag badly.
			hasSpecial := false
			for _, sg := range cache.segs {
				if sg.code || sg.math {
					hasSpecial = true
					break
				}
			}
			if !hasSpecial && cache.totalWeight > 20 && receivedDur > 1.5 && a.readCalibMsg != msgID {
				measured := cache.totalWeight / receivedDur
				if measured >= 4.0 && measured <= 7.0 {
					if a.readWeightRate <= 0 {
						a.readWeightRate = measured
					} else {
						a.readWeightRate = a.readWeightRate*0.5 + measured*0.5
					}
				}
				a.readCalibMsg = msgID
			}
		} else {
			// While synthesis is still streaming, bias the estimate slightly
			// ahead of typical narration (5.0) rather than behind: a band that
			// reaches the next sentence a touch early reads as responsive,
			// while one that trails the voice feels broken.
			rate := a.readWeightRate
			if rate <= 0 {
				rate = 5.0
			}
			if rate < 4.2 {
				rate = 4.2
			}
			if rate > 6.8 {
				rate = 6.8
			}
			totalDur = cache.totalWeight / rate
			// The heard position can never be beyond received audio.
			if receivedDur > totalDur {
				totalDur = receivedDur
			}
		}
	}
	if totalDur <= 0.05 {
		return 0, 0, 0
	}
	// Player.Position() is in source-time seconds (speed-independent), and the
	// prediction below advances at the playback rate, so the highlight follows
	// the voice at any 倍速.
	now := time.Now()
	sm := advanceReadSmooth(a.readSmooth, pos, speed, now.Sub(a.readSmoothAt).Seconds(),
		a.readSmoothAt.IsZero(), totalDur)
	a.readSmooth = sm
	a.readSmoothAt = now
	f := sm / totalDur
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	// Do not clamp progress to a monotonic high-water mark: when synthesis
	// finishes and replaces the estimated duration with the exact one, the
	// highlight must be allowed to re-anchor immediately in either direction.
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
				sp.Font = codeFontFor(p)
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

// readingSentenceRange is one sentence-like run of tokens. Highlighting a
// whole sentence with a continuously fading rounded background gives a calm,
// silky reading indicator without recoloring glyphs or popping word pills.
func readingSentenceRanges(tokens []readingToken) [][2]int {
	var out [][2]int
	start := 0
	for i, t := range tokens {
		boundary := t.Text == "\n"
		if !boundary && t.Text != "" {
			boundary = strings.ContainsAny(t.Text, "。！？!?；;") || t.Text == "."
		}
		if boundary {
			if i > start {
				out = append(out, [2]int{start, i + 0})
				// Newline itself is not part of a highlight range.
				if t.Text != "\n" {
					// punctuation belongs to the sentence it closes
					out[len(out)-1][1] = i + 1
					start = i + 1
				} else {
					start = i + 1
				}
			} else if t.Text != "\n" {
				start = i + 1
			} else {
				start = i + 1
			}
		}
	}
	if start < len(tokens) {
		out = append(out, [2]int{start, len(tokens)})
	}
	return out
}

func readingRangeWeight(tokens []readingToken, a, b int) float64 {
	if a < 0 {
		a = 0
	}
	if b > len(tokens) {
		b = len(tokens)
	}
	var w float64
	for i := a; i < b; i++ {
		w += tokens[i].Weight
	}
	if w <= 0 {
		w = 0.01
	}
	return w
}

// readingHighlightSpans paints only a soft rounded background on the active
// sentence. Typography and glyph colors are left untouched; the background
// cross-fades between consecutive sentences as playback reaches them, so the
// highlight moves smoothly at any playback speed instead of stepping per word.
func readingHighlightSpans(base []ui.Span, tokens []readingToken, activeTok int, activeFrac float32, p palette) []ui.Span {
	if len(base) == 0 || len(tokens) == 0 {
		return base
	}
	if activeTok < 0 {
		activeTok = 0
	}
	if activeTok >= len(base) {
		activeTok = len(base) - 1
	}
	ranges := readingSentenceRanges(tokens)
	if len(ranges) == 0 {
		ranges = [][2]int{{0, len(tokens)}}
	}
	ci := -1
	for i, r := range ranges {
		if activeTok >= r[0] && activeTok < r[1] {
			ci = i
			break
		}
	}
	if ci < 0 {
		ci = len(ranges) - 1
	}
	cur := ranges[ci]
	wCur := readingRangeWeight(tokens, cur[0], cur[1])
	var before float64
	for j := cur[0]; j < activeTok && j < len(tokens); j++ {
		before += tokens[j].Weight
	}
	if activeTok >= 0 && activeTok < len(tokens) {
		before += float64(clamp01(activeFrac)) * tokens[activeTok].Weight
	}
	local := before / wCur
	if local < 0 {
		local = 0
	}
	if local > 1 {
		local = 1
	}
	alphas := make([]float32, len(base))
	apply := func(r [2]int, a float64) {
		if a <= 0.004 {
			return
		}
		for j := r[0]; j < r[1] && j < len(alphas); j++ {
			if j < len(tokens) && tokens[j].Text == "\n" {
				continue
			}
			if float32(a) > alphas[j] {
				alphas[j] = float32(a)
			}
		}
	}
	// Hold the current sentence fully lit, then hand the background over to
	// the next sentence during the final stretch of this one. When the next
	// sentence becomes active it is already fully highlighted, so the band
	// never trails behind the voice or pops at word boundaries.
	const leadPortion = 0.20
	if ci+1 < len(ranges) && local > 1-leadPortion {
		k := smoothStep01((local - (1 - leadPortion)) / leadPortion)
		apply(cur, 1-k)
		apply(ranges[ci+1], k)
	} else {
		apply(cur, 1)
	}

	out := make([]ui.Span, 0, len(base))
	for j, sp := range base {
		a := alphas[j]
		if a > 0.004 && sp.Text != "\n" {
			if p.paper {
				// Mustard marker wash over the sketchbook sheet.
				sp.Background = p.highlighter.Alpha(0.50 * a).Over(p.bg)
			} else {
				sp.Background = p.accent.Alpha(0.17 * a).Over(p.bg)
			}
			sp.Radius = 6
			sp.PaddingY = 2.5
		}
		if n := len(out); n > 0 && sp.Text != "\n" && out[n-1].Text != "\n" &&
			sameReadingBase(out[n-1], sp) && out[n-1].Background == sp.Background &&
			out[n-1].Radius == sp.Radius && out[n-1].PaddingY == sp.PaddingY &&
			out[n-1].Color == sp.Color {
			out[n-1].Text += sp.Text
			continue
		}
		out = append(out, sp)
	}
	return out
}

func sameReadingBase(a, b ui.Span) bool {
	return a.Font == b.Font && a.Size == b.Size && a.Weight == b.Weight && a.Italic == b.Italic &&
		a.Underline == b.Underline && a.WavyUnderline == b.WavyUnderline && a.DottedUnderline == b.DottedUnderline &&
		a.Strikethrough == b.Strikethrough && a.LetterSpacing == b.LetterSpacing && a.NoLetterSpacing == b.NoLetterSpacing &&
		a.Features == b.Features && a.Lang == b.Lang && a.BaselineShift == b.BaselineShift &&
		a.ObjectWidth == b.ObjectWidth && a.ObjectHeight == b.ObjectHeight
}
func smoothStep01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v * v * (3 - 2*v)
}

// renderReadingAnswer renders the answer being read with a soft rounded
// background that follows the sentence being spoken. Text colors never change;
// the active block scrolls smoothly into view.
func (a *App) renderReadingAnswer(c *ui.Context, p palette, m model.Message, ls float32) {
	a.renderReadingAnswerSized(c, p, m, ls, 430)
}

// renderReadingAnswerSized is the same highlight view with a caller-chosen
// inner max height, so the compact mini window can use a shorter band.
func (a *App) renderReadingAnswerSized(c *ui.Context, p palette, m model.Message, ls float32, maxH float32) {
	src := model.VisibleAssistantText(m.Text(), false)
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

	scrollEl := ui.Scroll(c).Key("read-scroll-" + m.ID).FillWidth().MaxHeight(maxH).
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
					el.Background(pickColor(p.paper, p.codeBg, p.bg)).Radius(10).Padding(9, 12, 9, 12)
					if p.paper {
						handOutline(el, p, 9, handSeed(fmt.Sprintf("readcode:%s:%d", m.ID, i)), handLineSoft)
					} else {
						el.Border(1, p.border)
					}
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
						spans = readingHighlightSpans(base, seg.tokens, activeTok, activeFrac, p)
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
