package appui

import (
	"bytes"
	"errors"
	"io"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The highlight must stay locked to the voice at any playback speed: the
// predicted source-time position should stay within the small speed-scaled
// lead of the measured audio position while time advances.
func TestAdvanceReadSmoothTracksAtPlaybackSpeed(t *testing.T) {
	const dt = 1.0 / 60.0
	const total = 60.0
	for _, speed := range []float64{1, 1.5, 2} {
		prev := 0.0
		pos := 0.0
		fresh := true
		for tick := 0; tick < 600; tick++ {
			pos += speed * dt
			prev = advanceReadSmooth(prev, pos, speed, dt, fresh, total)
			fresh = false
			lead := prev - pos
			if lead < -1e-9 {
				t.Fatalf("speed %.1f tick %d: highlight trailed the voice by %.3fs", speed, tick, -lead)
			}
		}
		wantLead := 0.35 * speed
		if got := prev - pos; math.Abs(got-wantLead) > 0.02*speed {
			t.Fatalf("speed %.1f: settled lead %.3fs, want ≈%.3fs", speed, got, wantLead)
		}
	}
}

func TestAdvanceReadSmoothSnapsOnSeek(t *testing.T) {
	if got := advanceReadSmooth(10, 2, 1, 0.016, false, 60); math.Abs(got-2.35) > 1e-6 {
		t.Fatalf("backward jump = %v, want snap to 2.35", got)
	}
	if got := advanceReadSmooth(0, 5, 1, 0.016, true, 60); math.Abs(got-5.35) > 1e-6 {
		t.Fatalf("fresh = %v, want 5.35", got)
	}
	if got := advanceReadSmooth(59.99, 60, 1, 0.016, false, 60); got != 60 {
		t.Fatalf("clamped = %v, want 60", got)
	}
}

// The TTS pipe must buffer everything the server sends without waiting for
// playback, so synthesized=true (and the exact audio duration) arrives as soon
// as synthesis finishes instead of at the end of playback.
func TestPCMPipeBuffersWithoutBlockingWriter(t *testing.T) {
	p := newPCMPipe()
	payload := bytes.Repeat([]byte{0x01, 0x02}, 20000)
	done := make(chan struct{})
	go func() {
		for i := 0; i < len(payload); i += 8192 {
			end := i + 8192
			if end > len(payload) {
				end = len(payload)
			}
			if _, err := p.Write(payload[i:end]); err != nil {
				t.Errorf("write: %v", err)
			}
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Write blocked without a reader")
	}
	_ = p.Close()
	out, err := io.ReadAll(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, payload) {
		t.Fatalf("read %d bytes, want %d", len(out), len(payload))
	}
	if n, err := p.Read(make([]byte, 4)); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("final read = %d %v, want EOF", n, err)
	}
}

func TestPCMPipeCloseWithError(t *testing.T) {
	p := newPCMPipe()
	want := errors.New("boom")
	_ = p.CloseWithError(want)
	if _, err := p.Read(make([]byte, 4)); !errors.Is(err, want) {
		t.Fatalf("read err = %v, want %v", err, want)
	}
	if _, err := p.Write([]byte{1}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("write err = %v, want ErrClosedPipe", err)
	}
}

func TestReadingDemoReturnsProgress(t *testing.T) {
	a := &App{readSegCache: map[string]readSegCacheEntry{}, readDemoMsg: "m", readDemoAt: time.Now().Add(-2 * time.Second)}
	cache := a.readingSegments("m", "## 标题\n\n第一段内容用于测试高亮进度。\n\n第二段继续测试后续内容。")
	if cache.totalWeight <= 0 {
		t.Fatal("empty cache")
	}
	seg, tok, frac := a.readingPosition("m", cache)
	if seg < 0 || tok < 0 || frac < 0 {
		t.Fatalf("demo progress = seg %d tok %d frac %.2f (totalWeight %.1f)", seg, tok, frac, cache.totalWeight)
	}
	if seg >= len(cache.segs) {
		t.Fatalf("demo seg %d out of range (%d segs)", seg, len(cache.segs))
	}
	early := &App{readSegCache: map[string]readSegCacheEntry{}, readDemoMsg: "m", readDemoAt: time.Now().Add(-80 * time.Millisecond)}
	seg0, tok0, _ := early.readingPosition("m", cache)
	a.readDemoAt = time.Now().Add(-180 * time.Second)
	seg2, tok2, _ := a.readingPosition("m", cache)
	if seg2 < seg0 || (seg2 == seg0 && tok2 < tok0) {
		t.Fatalf("demo progress went backwards: (%d,%d) -> (%d,%d)", seg0, tok0, seg2, tok2)
	}
	if seg2 == seg0 && tok2 == tok0 {
		t.Fatalf("demo progress did not advance: seg %d tok %d", seg2, tok2)
	}
}

func TestReadingHighlightUsesOnlySoftBackground(t *testing.T) {
	p := darkPalette()
	base := []ui.Span{
		{Text: "第一", Color: p.text},
		{Text: "句。", Color: p.text},
		{Text: "\n", Color: p.text},
		{Text: "第二句", Color: p.text},
	}
	tokens := []readingToken{{Text: "第一", Weight: 1}, {Text: "句", Weight: 1}, {Text: "。", Weight: 1}, {Text: "\n", Weight: 1}, {Text: "第二", Weight: 1}}
	if len(base) != len(tokens) {
		// include one token per span to mirror production layout
		base = []ui.Span{{Text: "第一", Color: p.text}, {Text: "句", Color: p.text}, {Text: "。", Color: p.text}, {Text: "\n", Color: p.text}, {Text: "第二", Color: p.text}}
	}
	// Active inside the first sentence: text colors never change and the
	// sentence gets a rounded background.
	spans := readingHighlightSpans(base, tokens, 1, 0.6, p)
	for _, sp := range spans {
		if sp.Color != p.text {
			t.Fatalf("glyph color changed to %v (want %v)", sp.Color, p.text)
		}
		if sp.Text == "\n" && sp.Background != (ui.Color{}) {
			t.Fatalf("newline should not be highlighted")
		}
	}
	if spans[0].Background == (ui.Color{}) || spans[0].Radius <= 0 || spans[0].PaddingY <= 0 {
		t.Fatalf("active sentence missing rounded background: %+v", spans[0])
	}
	// At the start of the next sentence both sentences cross-fade; once past
	// the fade the background is stable instead of stepping per token.
	spansA := readingHighlightSpans(base, tokens, 4, 0.35, p)
	spansB := readingHighlightSpans(base, tokens, 4, 0.85, p)
	if spansA[0].Background != spansB[0].Background {
		t.Fatalf("background stepped within the same sentence")
	}
	for _, sp := range spansA {
		if sp.Color != p.text {
			t.Fatalf("glyph color changed while moving within sentence: %v", sp.Color)
		}
	}
	// Near the end of a sentence the next one starts lighting up early so the
	// band is already in place by the time the voice arrives.
	mid := readingHighlightSpans(base, tokens, 1, 0.5, p)
	lead := readingHighlightSpans(base, tokens, 2, 0.95, p)
	if mid[len(mid)-1].Background != (ui.Color{}) {
		t.Fatalf("next sentence lit too early")
	}
	if lead[len(lead)-1].Background == (ui.Color{}) {
		t.Fatalf("next sentence not anticipated before sentence end")
	}
	if lead[0].Background == mid[0].Background {
		t.Fatalf("current sentence did not yield while handing over")
	}
	for _, sp := range lead {
		if sp.Color != p.text {
			t.Fatalf("glyph color changed during hand-over: %v", sp.Color)
		}
	}
}
