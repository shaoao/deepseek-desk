package appui

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSendAnimStylesAreCompleteAndUnique(t *testing.T) {
	if len(sendAnimStyles) != 7 {
		t.Fatalf("want none + 5 effects + random, got %d", len(sendAnimStyles))
	}
	if sendAnimStyles[0].ID != noneSendAnimID || sendAnimStyles[0].Name != "无" {
		t.Fatalf("first option should be 无, got %+v", sendAnimStyles[0])
	}
	if got := sendAnimIndex(""); sendAnimStyles[got].ID != defaultSendAnimID || defaultSendAnimID != "lift" {
		t.Fatalf("empty setting should select 气泡升起, got index %d (%s)", got, sendAnimStyles[got].ID)
	}
	seen := map[string]bool{}
	for _, st := range sendAnimStyles {
		if st.ID == "" || st.Name == "" || len([]rune(st.Desc)) < 12 {
			t.Errorf("incomplete style metadata: %+v", st)
		}
		if seen[st.ID] {
			t.Errorf("duplicate style id %q", st.ID)
		}
		seen[st.ID] = true
		minDur := 600 * time.Millisecond
		if st.ID == defaultSendAnimID || st.ID == noneSendAnimID {
			minDur = 200 * time.Millisecond
		}
		if sendAnimDuration(st.ID) < minDur {
			t.Errorf("style %s is too short to read", st.ID)
		}
		if got := sendAnimIndex(st.ID); sendAnimStyles[got].ID != st.ID {
			t.Errorf("index roundtrip failed for %s: got %d", st.ID, got)
		}
	}
	if normalizeSendAnim("") != defaultSendAnimID || normalizeSendAnim("nope") != defaultSendAnimID {
		t.Fatalf("unknown/empty style should fall back to %q", defaultSendAnimID)
	}
	for _, oldID := range []string{"inhale", "imessage", "ink"} {
		if normalizeSendAnim(oldID) != defaultSendAnimID {
			t.Errorf("removed style %q should fall back to %q", oldID, defaultSendAnimID)
		}
	}
	if normalizeSendAnim("confetti") != "confetti" || normalizeSendAnim(noneSendAnimID) != noneSendAnimID {
		t.Fatalf("known style not preserved")
	}
	if normalizeSendAnim("default") != defaultSendAnimID {
		t.Fatalf("legacy default should migrate to %q", defaultSendAnimID)
	}
	fromComposer := 0
	for _, st := range sendAnimStyles {
		if sendAnimFromComposer(st.ID) {
			fromComposer++
		}
	}
	if fromComposer != 3 {
		t.Fatalf("want 3 continuous send-button-to-bubble styles, got %d", fromComposer)
	}
	if sendAnimFromComposer("feather") || sendAnimFromComposer("confetti") {
		t.Fatal("feather/confetti should keep their own bubble effects")
	}
	if sendAnimFromComposer(noneSendAnimID) || sendAnimFromComposer("random") {
		t.Fatal("none/random should not run the composer overlay")
	}
	// Random resolves once to one of the five bespoke effects, never to
	// default or random itself.
	allowed := map[string]bool{}
	for _, id := range sendAnimRandomPool {
		allowed[id] = true
	}
	if len(sendAnimRandomPool) != 5 {
		t.Fatalf("random pool should hold the 5 effects, got %v", sendAnimRandomPool)
	}
	for i := 0; i < 200; i++ {
		got := resolveSendAnim("random")
		if !allowed[got] {
			t.Fatalf("resolveSendAnim(random) = %q, not in pool", got)
		}
	}
	if resolveSendAnim("lift") != "lift" || resolveSendAnim(noneSendAnimID) != noneSendAnimID {
		t.Fatal("non-random styles should pass through untouched")
	}
	if resolveSendAnim("default") != defaultSendAnimID {
		t.Fatal("legacy default should resolve to the software default")
	}
	if resolveSendAnim("nope") != defaultSendAnimID {
		t.Fatal("unknown style should resolve to the plain default")
	}
}

func TestWelcomeGreetingIsShortAndVaries(t *testing.T) {
	base := time.Date(2026, 12, 25, 9, 0, 0, 0, time.Local)
	seen := map[string]bool{}
	named := 0
	for hour := 0; hour < 24; hour++ {
		now := base.Add(time.Duration(hour) * time.Hour)
		g := welcomeGreeting(now, "小奥")
		if strings.TrimSpace(g) == "" {
			t.Fatalf("hour %d produced empty greeting", hour)
		}
		if len([]rune(g)) > 16 {
			t.Errorf("hour %d greeting %q should stay short", hour, g)
		}
		if strings.Contains(g, "%!") {
			t.Errorf("hour %d greeting has formatting error: %q", hour, g)
		}
		if strings.Contains(g, "小奥") {
			named++
		}
		seen[g] = true
		if again := welcomeGreeting(now, "小奥"); again != g {
			t.Errorf("greeting should be stable within the same hour: %q vs %q", g, again)
		}
	}
	if len(seen) < 5 {
		t.Errorf("expected time-of-day variants, got %d: %v", len(seen), seen)
	}
	if named == 0 {
		t.Error("at least some greetings should include the user name")
	}
	if named == 24 {
		t.Error("some greetings should read well without the name")
	}
	noName := welcomeGreeting(base, "  ")
	if strings.Contains(noName, "%") || len([]rune(noName)) > 16 {
		t.Errorf("nameless greeting should be clean and short, got %q", noName)
	}
	plainSeen := map[string]bool{}
	for day := 0; day < 12; day++ {
		g := welcomeGreeting(base.AddDate(0, 0, day), "")
		if strings.Contains(g, "%") || len([]rune(g)) > 16 {
			t.Errorf("nameless greeting should stay clean and short, got %q", g)
		}
		plainSeen[g] = true
	}
	if len(plainSeen) < 3 {
		t.Errorf("nameless greetings should rotate over several lines, got %v", plainSeen)
	}
	long := welcomeGreeting(base, "一二三四五六七八九十")
	if strings.Contains(long, "一二三四五六七八") {
		t.Errorf("long name should be truncated, got %q", long)
	}
}

func TestFormatStatSeconds(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{7.23, "7.23 秒"},
		{59.9, "59.90 秒"},
		{60, "1 分 00.0 秒"},
		{75.4, "1 分 15.4 秒"},
		{1362.04, "22 分 42.0 秒"},
	}
	for _, c := range cases {
		if got := formatStatSeconds(c.in); got != c.want {
			t.Errorf("formatStatSeconds(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSendPathStartsAtButtonAndEndsAtBubble(t *testing.T) {
	src := saPoint{x: 700, y: 900}
	dst := saPoint{x: 620, y: 300}
	p0, p1, p2, p3 := saSendPath(src, dst)
	if p0 != src || p3 != dst {
		t.Fatalf("path endpoints = %v .. %v, want %v .. %v", p0, p3, src, dst)
	}
	mid := saCubicAt(p0, p1, p2, p3, 0.5)
	if mid.y >= src.y || mid.y <= dst.y {
		t.Fatalf("curve midpoint %v should lie between button and bubble", mid)
	}
	if gap := saDist(mid, dst); gap > 400 {
		t.Fatalf("curve midpoint unexpectedly far from bubble: %v", mid)
	}
}

func TestSendPathClampsOverlappingSource(t *testing.T) {
	// A degenerate layout where the button overlaps the bubble must still
	// produce a finite curve that leaves the button upward and bends back.
	p0, p1, p2, p3 := saSendPath(saPoint{x: 400, y: 300}, saPoint{x: 400, y: 320})
	if p1.y >= p0.y {
		t.Fatalf("curve should leave the button upward, got p0=%v p1=%v", p0, p1)
	}
	if p2.y <= p3.y {
		t.Fatalf("curve should bend back into the bubble, got p2=%v p3=%v", p2, p3)
	}
	mid := saCubicAt(p0, p1, p2, p3, 0.5)
	if mid.x != 400 || mid.y < 200 || mid.y > 400 {
		t.Fatalf("degenerate curve midpoint out of range: %v", mid)
	}
}

func saDist(a, b saPoint) float32 {
	dx, dy := a.x-b.x, a.y-b.y
	return float32(math.Sqrt(float64(dx*dx + dy*dy)))
}

func TestSendAnimHandDrawFadesInWithFill(t *testing.T) {
	// The hand-drawn pencil outline must ride the same fade as the bubble
	// fill so a freshly sent note is drawn by hand from its first visible
	// frame, instead of showing a plain rounded fill and switching over a
	// second later.
	for _, st := range sendAnimStyles {
		if st.ID == noneSendAnimID || st.ID == randomSendAnimID {
			continue
		}
		dur := sendAnimDuration(st.ID)
		// Before the fill starts, neither fill nor ink should show.
		if a := sendAnimFillAlpha(st.ID, 0); a != 0 {
			t.Errorf("%s: fill alpha at t=0 = %v, want 0", st.ID, a)
		}
		// At the end of the animation both are fully present.
		if a := sendAnimFillAlpha(st.ID, 1); a != 1 {
			t.Errorf("%s: fill alpha at t=1 = %v, want 1", st.ID, a)
		}
		t0 := time.Now().Add(-dur - 10*time.Millisecond)
		if a := sendAnimHandAlpha(st.ID, t0, dur); a != 1 {
			t.Errorf("%s: hand alpha after finish = %v, want 1", st.ID, a)
		}
		// Find where the fill is half faded in; the ink fades on the same curve.
		midT := float32(-1)
		for step := 1; step < 1000; step++ {
			p := float32(step) / 1000
			if a := sendAnimFillAlpha(st.ID, p); a >= 0.25 && a <= 0.75 {
				midT = p
				break
			}
		}
		if midT < 0 {
			t.Fatalf("%s: fill alpha never passes through a partial fade", st.ID)
		}
		mid := time.Now().Add(-time.Duration(float64(dur) * float64(midT)))
		got := sendAnimHandAlpha(st.ID, mid, dur)
		if got <= 0.05 || got >= 0.95 {
			t.Errorf("%s: hand alpha mid-fade = %v, want a partial fade", st.ID, got)
		}
	}
}

func TestHandPaintBubbleDrawsAtPartialAlpha(t *testing.T) {
	p := paperPalette()
	render := func(alpha float32) []byte {
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Background(p.bg)
			ui.Box(c).Absolute().Left(20).Top(20).Size(180, 64).Draw(func(pt *ui.Painter, r ui.Rect) {
				handPaintBubble(pt, p, r, 11, 0xB00, handLineNormal, alpha)
			})
		}, 220, 110)
		return append([]byte(nil), tt.Image().Pix...)
	}
	none, half, full := render(0), render(0.5), render(1)
	if iconPixelDiff(none, half) == 0 {
		t.Fatal("hand-drawn outline did not show at half opacity")
	}
	if iconPixelDiff(half, full) == 0 {
		t.Fatal("hand-drawn outline did not deepen from half to full opacity")
	}
	if iconPixelDiff(none, full) == 0 {
		t.Fatal("hand-drawn outline never painted")
	}
}
