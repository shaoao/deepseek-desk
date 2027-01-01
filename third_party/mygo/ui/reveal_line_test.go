package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/text"
)

// A visual line resolves on the clock of its oldest span: text that joins
// the line later inherits the line's progress instead of pulling the whole
// line back to the entry blur, so a growing line sharpens monotonically.
func TestRevealLineKeepsOldestClock(t *testing.T) {
	sp := &spanPaint{
		spans: []Span{
			{Reveal: true, RevealE: 0.2, RevealBlur: 7},
			{Reveal: true, RevealE: 0.6, RevealBlur: 7},
		},
		styles: []text.Span{{End: 3}, {End: 6}},
	}
	line := &text.Line{Glyphs: []text.Glyph{{Cluster: 0}, {Cluster: 4}}}
	e, blur, ok := sp.revealLine(line)
	if !ok || e != 0.6 || blur != 7 {
		t.Fatalf("revealLine = %v, %v, %v, want 0.6, 7, true (the line's oldest clock)", e, blur, ok)
	}
	// Newly appended text at entry blur does not reset the line.
	sp.spans = append(sp.spans, Span{Reveal: true, RevealE: 0, RevealBlur: 7})
	sp.styles = append(sp.styles, text.Span{End: 9})
	line.Glyphs = append(line.Glyphs, text.Glyph{Cluster: 7})
	if e, _, ok := sp.revealLine(line); !ok || e != 0.6 {
		t.Fatalf("with a new span at entry, e = %v ok %v, want 0.6 true", e, ok)
	}
	// A line whose oldest span is crisp paints crisp, even with new text on it.
	sp.spans[1].RevealE = 1
	if _, _, ok := sp.revealLine(line); ok {
		t.Fatal("line with a crisp oldest span must not report a reveal")
	}
	// A line of only crisp spans, or none revealed, is crisp.
	if _, _, ok := (&spanPaint{spans: []Span{{RevealE: 1}}, styles: []text.Span{{End: 3}}}).revealLine(&text.Line{Glyphs: []text.Glyph{{Cluster: 0}}}); ok {
		t.Fatal("crisp line reported a reveal")
	}
	if _, _, ok := (*spanPaint)(nil).revealLine(line); ok {
		t.Fatal("nil spanPaint reported a reveal")
	}
}
