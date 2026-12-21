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

type readingSegment struct {
	src    string
	weight float64
}

type readSegCacheEntry struct {
	src         string
	segs        []readingSegment
	totalWeight float64
}

// splitReadingSegments splits markdown into top-level blocks (blank-line
// separated, respecting fenced code and $$ math blocks) so each block can be
// highlighted independently while read aloud.
func splitReadingSegments(src string) []readingSegment {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var segs []readingSegment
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
		w := spokenWeight(text)
		if w < 0.5 {
			w = 0.5
		}
		segs = append(segs, readingSegment{src: text, weight: w})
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
	return segs
}

// spokenWeight estimates how much time TTS spends on a markdown block: CJK
// characters weigh 1, ASCII letters/digits ~0.35, and punctuation carries a
// small pause weight. Markdown syntax characters are mostly ignored.
func spokenWeight(s string) float64 {
	var w float64
	for _, r := range s {
		switch {
		case unicode.IsSpace(r):
			continue
		case r == '#' || r == '*' || r == '`' || r == '_' || r == '>' || r == '|' ||
			r == '[' || r == ']' || r == '(' || r == ')' || r == '~' || r == '\\':
			w += 0.08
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

// readingActiveSegment maps the audio playback position to a block index.
func (a *App) readingActiveSegment(msgID string, cache readSegCacheEntry) int {
	if len(cache.segs) == 0 {
		return -1
	}
	a.ttsMu.Lock()
	st := a.tts
	a.ttsMu.Unlock()
	if st.id != msgID || st.player == nil || st.cancel == nil {
		return -1
	}
	pos := st.player.Position().Seconds()
	receivedDur := 0.0
	if st.received != nil {
		receivedDur = float64(st.received.Load()) / 2.0 / 24000.0
	}
	synthesized := st.synthesized != nil && st.synthesized.Load()
	totalDur := 0.0
	if synthesized && receivedDur > 0 {
		totalDur = receivedDur
	} else {
		// Estimate from spoken weight (~4.3 CJK chars per second) until the
		// server finishes synthesizing, then refine to the exact PCM duration.
		totalDur = cache.totalWeight / 4.3
		if receivedDur > totalDur {
			totalDur = receivedDur
		}
	}
	if totalDur <= 0.05 {
		return 0
	}
	frac := pos / totalDur
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	target := frac * cache.totalWeight
	var cum float64
	for i, seg := range cache.segs {
		cum += seg.weight
		if target <= cum {
			return i
		}
	}
	return len(cache.segs) - 1
}

// renderReadingAnswer renders the answer being read as highlighted blocks in
// a bounded smooth-scrolling reader. The active block follows playback and
// scrolls into view automatically.
func (a *App) renderReadingAnswer(c *ui.Context, p palette, m model.Message, ls float32) {
	src := a.refSource(m.ID, m.Text())
	cache := a.readingSegments(m.ID, src)
	if len(cache.segs) == 0 {
		return
	}
	active := a.readingActiveSegment(m.ID, cache)

	scrollEl := ui.Scroll(c).Key("read-scroll-" + m.ID).FillWidth().MaxHeight(430).
		TrackScroll(&a.readScroll)
	var segEls []ui.Element
	scrollEl.Children(func() {
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			for i := range cache.segs {
				seg := cache.segs[i]
				el := ui.Column(c).Key(fmt.Sprintf("read-seg-%s-%d", m.ID, i)).
					FillWidth().Padding(6, 10, 6, 10).Radius(10)
				bgTarget := ui.Transparent
				if i == active {
					bgTarget = p.accent.Alpha(0.14)
				}
				el.Background(el.AnimateColor("read-bg", bgTarget, motionFade))
				el.Children(func() {
					a.mdRefMsg = m
					a.mdCtx = c
					md := markdown.View(c, seg.src, &a.md)
					md.Key(fmt.Sprintf("read-md-%s-%d", m.ID, i))
					if ls != 0 {
						md.LetterSpacing(ls)
					}
				})
				segEls = append(segEls, el)
			}
		})
	})

	if sb := scrollEl.Bounds(); sb.H > 0 {
		for i, el := range segEls {
			if b := el.Bounds(); b.H > 0 {
				a.readSegY[i] = b.Y - sb.Y + a.readScroll.Y
			}
		}
	}
	if active >= 0 && (active != a.readActiveSeg || a.readSegMsg != m.ID) {
		if y, ok := a.readSegY[active]; ok {
			a.readActiveSeg = active
			a.readSegMsg = m.ID
			targetY := y - 70
			if targetY < 0 {
				targetY = 0
			}
			if a.readScroll.MaxY > 0 && targetY > a.readScroll.MaxY {
				targetY = a.readScroll.MaxY
			}
			if diff := targetY - a.readScroll.Y; diff > 4 || diff < -4 {
				a.readScroll.ScrollTo(0, targetY, ui.Smooth)
			}
		}
	}
	// Tick the progress while playing (and keep animating the inner glide).
	if time.Since(a.readTickAt) > 80*time.Millisecond {
		a.readTickAt = time.Now()
		time.AfterFunc(100*time.Millisecond, a.redraw)
	}
}
