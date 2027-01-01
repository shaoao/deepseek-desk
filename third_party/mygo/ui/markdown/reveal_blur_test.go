package markdown

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func tokTexts(src string, streaming bool) []string {
	var rs RevealState
	toks := rs.tokenize(src, streaming)
	out := make([]string, len(toks))
	for i, t := range toks {
		out[i] = src[t.start:t.end]
	}
	return out
}

func TestRevealTokenize(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{
			name: "english words numbers urls",
			src:  "Hello, world! This is 3.14 and https://example.com/a?b=1#c.",
			want: []string{"Hello, ", "world! ", "This ", "is ", "3.14 ", "and ", "https://example.com/a?b=1#c."},
		},
		{
			name: "chinese punctuation and mixed digits",
			src:  "你好，世界！今天2026年。",
			want: []string{"你", "好，", "世", "界！", "今", "天", "2026", "年。"},
		},
		{
			name: "emoji grapheme clusters",
			src:  "a 👨‍👩‍👧‍👦 b 🇨🇳 c 👍🏽 d e\u0301 f",
			want: []string{"a ", "👨‍👩‍👧‍👦 ", "b ", "🇨🇳 ", "c ", "👍🏽 ", "d ", "e\u0301 ", "f"},
		},
		{
			name: "arabic words whole",
			src:  "مرحبا بالعالم",
			want: []string{"مرحبا ", "بالعالم"},
		},
		{
			name: "hebrew words whole",
			src:  "שלום עולם",
			want: []string{"שלום ", "עולם"},
		},
		{
			name: "indic clusters whole",
			src:  "हिन्दी भाषा",
			want: []string{"हिन्दी ", "भाषा"},
		},
		{
			name: "code identifier and query stay whole",
			src:  "call maxWidth_2(x, y) now",
			want: []string{"call ", "maxWidth_2(x, ", "y) ", "now"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tokTexts(tc.src, true)
			if strings.Join(got, "") != tc.src {
				t.Fatalf("tokens do not cover source exactly:\n got %q\nwant %q", strings.Join(got, ""), tc.src)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("token count = %d %q, want %d %q", len(got), got, len(tc.want), tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("token %d = %q, want %q (all %q)", i, got[i], tc.want[i], got)
				}
			}
		})
	}
}

func TestRevealTokenReadiness(t *testing.T) {
	var rs RevealState
	toks := rs.tokenize("hel", true)
	if len(toks) != 1 || toks[0].ready {
		t.Fatalf("partial word should wait: %+v", toks)
	}
	toks = rs.tokenize("hello ", true)
	if len(toks) != 1 || !toks[0].ready {
		t.Fatalf("word with trailing space should be ready: %+v", toks)
	}
	toks = rs.tokenize("hello.", true)
	if len(toks) != 1 || !toks[0].ready {
		t.Fatalf("sentence-ending word should be ready: %+v", toks)
	}
	toks = rs.tokenize("- ", true)
	if len(toks) != 1 || toks[0].ready {
		t.Fatalf("list marker alone should wait for its item: %+v", toks)
	}
	toks = rs.tokenize("- item", true)
	if len(toks) != 2 || !toks[0].ready || toks[1].ready {
		t.Fatalf("marker+item readiness wrong: %+v", toks)
	}
	toks = rs.tokenize("你", true)
	if len(toks) != 1 || !toks[0].ready {
		t.Fatalf("chinese character is a word and ready: %+v", toks)
	}
}

func blurOptions(rs *RevealState) *Options {
	return &Options{
		Theme:       mdTestTheme(),
		Reveal:      &Reveal{Unit: ByWord, Fade: 550 * time.Millisecond, Blur: 4.5, Stagger: 20 * time.Millisecond, BlurLevels: 10, MaxBacklog: 90, BacklogTail: 36, Drain: 900 * time.Millisecond, MinStagger: 4 * time.Millisecond},
		RevealState: rs,
	}
}

func mdTestTheme() *Theme { return nil } // nil uses markdown's default theme

type streamHarness struct {
	tst      *ui.Tester
	src      string
	opts     *Options
	lastEl   ui.Element
	revealed bool
}

func newStreamHarness(start string, rs *RevealState) *streamHarness {
	h := &streamHarness{src: start, opts: blurOptions(rs)}
	h.tst = ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(20).Children(func() {
			h.lastEl = Stream(c, h.src, h.opts)
			h.revealed = Revealed(h.lastEl)
		})
	}, 520, 300)
	return h
}

func (h *streamHarness) setSrc(s string) {
	h.src = s
	h.tst.Frame()
}

func TestBlurFreshViewCrisp(t *testing.T) {
	h := newStreamHarness("This history answer shows at once, with **bold** text and 中文。", nil)
	h.opts.Reveal = &Reveal{Unit: ByWord, Fade: 550 * time.Millisecond, Blur: 4.5}
	h.tst = ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(20).Children(func() {
			h.lastEl = View(c, h.src, h.opts)
			h.revealed = Revealed(h.lastEl)
		})
	}, 520, 300)
	h.tst.Frame()
	got := strings.Join(h.tst.Texts(), " ")
	if !strings.Contains(got, "shows at once") || !strings.Contains(got, "中文") {
		t.Fatalf("history view should show everything at once, got %q", got)
	}
	if !h.revealed {
		t.Fatal("history view should be revealed immediately")
	}
}

func TestBlurFreshStreamCrispThenAnimatesNew(t *testing.T) {
	rs := NewRevealState("Hello, world. ")
	h := newStreamHarness("Hello, world. ", rs)
	h.tst.Frame()
	if rs.shown != len("Hello, world. ") {
		t.Fatalf("pre-existing text should start shown, shown=%d", rs.shown)
	}
	if len(rs.marks) != 0 {
		t.Fatalf("pre-existing text must not animate again: %d marks", len(rs.marks))
	}
	h.setSrc("Hello, world. 新")
	if rs.shown <= len("Hello, world. ") {
		t.Fatal("new text should start revealing")
	}
	if len(rs.marks) == 0 {
		t.Fatal("new text should animate")
	}
}

func TestBlurBacklogFoldsMiddle(t *testing.T) {
	words := make([]string, 240)
	for i := range words {
		words[i] = "word"
	}
	src := strings.Join(words, " ") + " "
	rs := NewRevealState("")
	h := newStreamHarness(src, rs)
	h.tst.Frame()
	toks := rs.tokenize(src, false)
	left := 0
	for _, tok := range toks {
		if tok.end > rs.shown {
			left++
		}
	}
	if left > 36 || left == 0 {
		t.Fatalf("excess backlog should fold middle and keep tail <=36, got %d left (shown=%d)", left, rs.shown)
	}
	if len(rs.marks) == 0 {
		t.Fatal("tail should be animating")
	}
	for i := 0; i < 100; i++ {
		h.tst.Advance(20 * time.Millisecond)
		h.tst.Frame()
	}
	if rs.shown != len(src) {
		t.Fatalf("tail did not finish: shown=%d len=%d", rs.shown, len(src))
	}
	if len(rs.marks) != 0 {
		t.Fatalf("marks should be pruned after fade, got %d", len(rs.marks))
	}
}

func TestBlurPacingAndHiddenPause(t *testing.T) {
	src := strings.Repeat("字", 30) // thirty CJK tokens, all ready at once
	rs := NewRevealState("")
	h := newStreamHarness(src, rs)
	h.tst.Frame()
	initial := len(rs.tokenize(src, true))
	_ = initial
	// Reveal a little.
	for i := 0; i < 3; i++ {
		h.tst.Advance(20 * time.Millisecond)
		h.tst.Frame()
	}
	before := rs.shown
	if before == 0 || before >= len(src) {
		t.Fatalf("expected partial reveal, shown=%d len=%d", before, len(src))
	}
	// Hidden: no advancing, tokens keep queueing.
	h.tst.SetWindowHidden(true)
	h.tst.Advance(400 * time.Millisecond)
	h.tst.Frame()
	if rs.shown != before {
		t.Fatalf("hidden window must pause revealing: shown %d -> %d", before, rs.shown)
	}
	h.tst.SetWindowHidden(false)
	// Inactive but visible: keep revealing.
	h.tst.SetWindowActive(false)
	h.tst.Advance(120 * time.Millisecond)
	h.tst.Frame()
	if rs.shown <= before {
		t.Fatalf("unfocused visible window must keep revealing: %d -> %d", before, rs.shown)
	}
	if rs.shown >= len(src) {
		t.Fatalf("returning from hidden must not dump the whole queue at once: before=%d len=%d", before, len(src))
	}
}

func TestBlurReduceMotionNoMarks(t *testing.T) {
	src := "一二三四五六七八九十"
	rs := NewRevealState("")
	h := newStreamHarness(src, rs)
	h.tst.SetPreferences(ui.Preferences{ReduceMotion: true})
	h.tst.Frame()
	for i := 0; i < 20; i++ {
		h.tst.Advance(20 * time.Millisecond)
		h.tst.Frame()
	}
	if len(rs.marks) != 0 {
		t.Fatalf("ReduceMotion should not leave blur marks, got %d", len(rs.marks))
	}
	if rs.shown != len(src) {
		t.Fatalf("ReduceMotion should still reveal all text, shown=%d", rs.shown)
	}
}

func TestBlurEndDrainsWithinOneSecond(t *testing.T) {
	words := make([]string, 30)
	for i := range words {
		words[i] = "token"
	}
	src := strings.Join(words, " ") + "."
	rs := NewRevealState("")
	h := &streamHarness{src: src, opts: blurOptions(rs)}
	streaming := true
	h.tst = ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(20).Children(func() {
			if streaming {
				h.lastEl = Stream(c, h.src, h.opts)
			} else {
				h.lastEl = View(c, h.src, h.opts)
			}
			h.revealed = Revealed(h.lastEl)
		})
	}, 520, 300)
	h.tst.Frame()
	// Immediately finish the stream while the queue is still full.
	streaming = false
	h.tst.Frame()
	deadline := h.tst.Now().Add(1000 * time.Millisecond)
	for h.tst.Now().Before(deadline) {
		h.tst.Advance(20 * time.Millisecond)
		h.tst.Frame()
		if rs.shown == len(src) {
			break
		}
	}
	if rs.shown != len(src) {
		t.Fatalf("stream end queue did not reveal within 1s: shown=%d len=%d", rs.shown, len(src))
	}
	// Blur fade itself finishes shortly after.
	h.tst.Advance(600 * time.Millisecond)
	h.tst.Frame()
	if len(rs.marks) != 0 {
		t.Fatalf("last blur should finish, marks=%d", len(rs.marks))
	}
	if !h.revealed {
		t.Fatal("View should be Revealed once queue and fade finish")
	}
}

func TestBlurHalfSyntaxHoldback(t *testing.T) {
	rs := NewRevealState("")
	h := newStreamHarness("Hello **bo", rs)
	h.tst.Frame()
	got := strings.Join(h.tst.Texts(), " ")
	if strings.Contains(got, "**") || strings.Contains(got, "bo") {
		t.Fatalf("unclosed emphasis must not leak syntax or partial word: %q", got)
	}
	if !strings.Contains(got, "Hello") {
		t.Fatalf("complete earlier word should show: %q", got)
	}
	h.setSrc("Hello **bold** ")
	for i := 0; i < 30; i++ {
		h.tst.Advance(20 * time.Millisecond)
		h.tst.Frame()
	}
	got = strings.Join(h.tst.Texts(), " ")
	if !strings.Contains(got, "bold") || strings.Contains(got, "**") {
		t.Fatalf("closed emphasis should render cleanly: %q", got)
	}
	// Unclosed link destination must not leak markdown syntax.
	h2 := newStreamHarness("See [docs](https://exa", NewRevealState(""))
	h2.tst.Frame()
	got = strings.Join(h2.tst.Texts(), " ")
	if strings.Contains(got, "](") || strings.Contains(got, "https://exa") {
		t.Fatalf("unclosed link must hold back syntax: %q", got)
	}
}

func TestBlurCopyExact(t *testing.T) {
	src := "中文和English混排，标点、数字3.14都会逐词浮现。"
	rs := NewRevealState("")
	h := newStreamHarness(src, rs)
	h.tst.Frame()
	for i := 0; i < 80 && rs.shown < len(src); i++ {
		h.tst.Advance(20 * time.Millisecond)
		h.tst.Frame()
	}
	if rs.shown != len(src) || len(rs.marks) == 0 {
		t.Fatalf("need all text shown while blur is still active: shown=%d marks=%d", rs.shown, len(rs.marks))
	}
	h.tst.ClickAt(60, 30)
	h.tst.Key(ui.Cmd, ui.KeyA)
	h.tst.Key(ui.Cmd, ui.KeyC)
	got := strings.TrimSpace(h.tst.Clipboard())
	if got != src {
		t.Fatalf("copy while blurring differs:\n got %q\nwant %q", got, src)
	}
}

func TestBlurStreamViewTransition(t *testing.T) {
	rs := NewRevealState("")
	h := newStreamHarness("One two three four five six seven eight nine ten.", rs)
	h.tst.Frame()
	for i := 0; i < 2; i++ {
		h.tst.Advance(20 * time.Millisecond)
		h.tst.Frame()
	}
	shown := rs.shown
	if shown <= 0 || shown >= len(h.src) {
		t.Fatalf("expected some but not all shown, shown=%d", shown)
	}
	// Same source through View (completion): the reveal continues, not replays.
	h.tst = ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(20).Children(func() {
			h.lastEl = View(c, h.src, h.opts)
			h.revealed = Revealed(h.lastEl)
		})
	}, 520, 300)
	h.tst.Frame()
	if rs.shown < shown {
		t.Fatalf("completion must not replay: shown %d -> %d", shown, rs.shown)
	}
}

func TestBlurRTLWordsAndCopyExact(t *testing.T) {
	src := "مرحبا بالعالم هذا نص عربي طويل للاختبار."
	rs := NewRevealState("")
	h := newStreamHarness(src, rs)
	h.tst.Frame()
	for i := 0; i < 120 && rs.shown < len(src); i++ {
		h.tst.Advance(20 * time.Millisecond)
		h.tst.Frame()
	}
	if rs.shown != len(src) {
		t.Fatalf("arabic text did not finish revealing: shown=%d len=%d", rs.shown, len(src))
	}
	h.tst.Advance(600 * time.Millisecond)
	h.tst.Frame()
	h.tst.ClickAt(80, 30)
	h.tst.Key(ui.Cmd, ui.KeyA)
	h.tst.Key(ui.Cmd, ui.KeyC)
	got := strings.TrimSpace(h.tst.Clipboard())
	if got != src {
		t.Fatalf("arabic copy differs:\n got %q\nwant %q", got, src)
	}
}

func TestBlurLongDocumentKeepsTailOnly(t *testing.T) {
	src := strings.Repeat("这是一个很长的中文段落，用来验证五千字长文的模糊前沿只保留尾部活跃。", 150)
	if len([]rune(src)) < 5000 {
		t.Fatalf("test source too short: %d runes", len([]rune(src)))
	}
	rs := NewRevealState("")
	h := newStreamHarness(src, rs)
	start := time.Now()
	h.tst.Frame()
	if len(rs.marks) > 48 {
		t.Fatalf("active frontier too large after burst: %d marks", len(rs.marks))
	}
	if rs.shown == 0 || rs.shown == len(src) {
		t.Fatalf("expected folded middle with animated tail, shown=%d len=%d", rs.shown, len(src))
	}
	for i := 0; i < 120 && len(rs.marks) > 0; i++ {
		h.tst.Advance(20 * time.Millisecond)
		h.tst.Frame()
	}
	if rs.shown != len(src) || len(rs.marks) != 0 {
		t.Fatalf("long text not settled: shown=%d len=%d marks=%d", rs.shown, len(src), len(rs.marks))
	}
	if elapsed := time.Since(start); elapsed > 8*time.Second {
		t.Fatalf("long document animation test took too long: %s", elapsed)
	}
}

func TestBlurRewrittenSourceDoesNotReplay(t *testing.T) {
	rs := NewRevealState("")
	h := newStreamHarness("Here is a paragraph that is midway through.", rs)
	h.tst.Frame()
	for i := 0; i < 5; i++ {
		h.tst.Advance(20 * time.Millisecond)
		h.tst.Frame()
	}
	if rs.shown == 0 || rs.shown == len(h.src) {
		t.Fatalf("expected partial reveal, shown=%d", rs.shown)
	}
	// Simulate streamingSafeSource replacing an unclosed fence with a closed
	// preview and then the real fence: the prefix changes, not just appends.
	rewritten := "Here is a different prefix. More words follow soon."
	h.setSrc(rewritten)
	if rs.shown != len(rewritten) {
		t.Fatalf("rewritten source should be crisp at once, shown=%d len=%d", rs.shown, len(rewritten))
	}
	if len(rs.marks) != 0 {
		t.Fatalf("rewritten source must not replay blur marks: %d", len(rs.marks))
	}
	// New text appended afterwards still enters through the frontier.
	h.setSrc(rewritten + " Fresh ")
	if len(rs.marks) == 0 || rs.shown <= len(rewritten) {
		t.Fatalf("new text after rewrite should animate: shown=%d marks=%d", rs.shown, len(rs.marks))
	}
}

func TestBlurThemeAndResizeMidStream(t *testing.T) {
	rs := NewRevealState("")
	src := "The frontier keeps moving while the window changes size and theme."
	h := newStreamHarness(src, rs)
	h.tst.Frame()
	for i := 0; i < 5; i++ {
		h.tst.Advance(20 * time.Millisecond)
		h.tst.Frame()
	}
	shown := rs.shown
	if shown <= 0 || shown >= len(src) {
		t.Fatalf("expected mid-stream state, shown=%d", shown)
	}
	h.opts.Theme = DefaultTheme(ui.DarkTheme())
	h.tst.SetSize(360, 240)
	h.tst.Frame()
	if rs.shown < shown {
		t.Fatalf("theme/resize replayed frontier: %d -> %d", shown, rs.shown)
	}
	h.opts.Theme = DefaultTheme(ui.LightTheme())
	h.tst.SetSize(520, 300)
	h.tst.Frame()
	if rs.shown < shown {
		t.Fatalf("theme/resize replayed frontier: %d -> %d", shown, rs.shown)
	}
	if !h.tst.HasText("The frontier") {
		t.Fatalf("already shown words missing after reflow: %v", h.tst.Texts())
	}
}

// The default reveal must reproduce openui.com's .blurIn frame by frame:
// .9s cubic-bezier(.22,1,.36,1), opacity .15→1, blur(2px)→0, with a
// paced whole-line cadence so no more than ~3 lines grade at once.
func TestOpenUILineRevealFrameByFrame(t *testing.T) {
	rs := NewRevealState("")
	r := &Reveal{
		Unit: ByWord, Fade: 650 * time.Millisecond, Blur: 7.0,
		Stagger: 160 * time.Millisecond, BlurLevels: 64,
		LineWidth: 40, LineWait: 420 * time.Millisecond,
	}
	markTime := time.Unix(1000, 0)
	rs.marks = []revealMark{{at: 0, t: markTime}}
	rs.revealing = true
	for _, tc := range []struct {
		age   time.Duration
		e     float32
		alpha float32
		blur  float32
	}{
		{0, 0, 0, 7.0},
		{65 * time.Millisecond, 0.271, 0.271, 5.106},
		{162 * time.Millisecond, 0.593, 0.593, 2.849},
		{260 * time.Millisecond, 0.792, 0.792, 1.458},
	} {
		look := rs.lookAt(markTime.Add(tc.age), false, r)(0)
		if abs(look.e-tc.e) > 0.02 || abs(look.alpha-tc.alpha) > 0.02 || abs(look.blur-tc.blur) > 0.12 {
			t.Fatalf("age %v: look = e %.3f alpha %.3f blur %.3f, want e %.3f alpha %.3f blur %.3f",
				tc.age, look.e, look.alpha, look.blur, tc.e, tc.alpha, tc.blur)
		}
	}
	if look := rs.lookAt(markTime.Add(650*time.Millisecond), false, r); look != nil {
		t.Fatalf("line should be crisp after 650ms, got %v", look(0))
	}
}

// A burst of lines must be paced at a fixed 160ms per visual line — never
// accelerated by backlog drain or folded crisp — so ~3 lines grade at once
// during the 650ms resolve and the frontier never jumps.
func TestOpenUILineCadence(t *testing.T) {
	rs := NewRevealState("")
	r := &Reveal{
		Unit: ByWord, Fade: 650 * time.Millisecond, Blur: 7.0,
		Stagger: 160 * time.Millisecond, BlurLevels: 64,
		LineWidth: 40, LineWait: 420 * time.Millisecond,
		MaxBacklog: 1 << 30, BacklogTail: 1 << 30,
		Drain: 160 * time.Millisecond, MinStagger: 160 * time.Millisecond,
	}
	src := strings.Repeat("这是一行用于逐帧核对模糊揭示效果的中文文本。\n", 8)
	opts := &Options{Theme: mdTestTheme(), Reveal: r, RevealState: rs}
	tst := ui.NewTester(func(c *ui.Context) { Stream(c, src, opts) }, 520, 300)
	tst.Frame()
	if rs.shown == 0 || rs.shown >= len(src) {
		t.Fatalf("first frame should release one line, shown=%d len=%d", rs.shown, len(src))
	}
	first := rs.shown
	tst.Advance(100 * time.Millisecond)
	tst.Frame()
	if rs.shown != first {
		t.Fatalf("second line must wait for the 160ms beat: shown %d -> %d", first, rs.shown)
	}
	tst.Advance(70 * time.Millisecond)
	tst.Frame()
	if rs.shown <= first {
		t.Fatalf("second line should release at ~160ms: shown stuck at %d", rs.shown)
	}
	// Every subsequent line starts exactly 160ms after the previous one,
	// regardless of how many lines are waiting in the burst. Tokens of one
	// line share its start time, so compare the distinct release times.
	var times []time.Time
	for _, m := range rs.marks {
		if len(times) == 0 || !m.t.Equal(times[len(times)-1]) {
			times = append(times, m.t)
		}
	}
	if len(times) < 2 {
		t.Fatalf("expected at least two released lines, got %d", len(times))
	}
	for i := 1; i < len(times); i++ {
		if gap := times[i].Sub(times[i-1]); gap != 160*time.Millisecond {
			t.Fatalf("line %d started %v after previous, want 160ms", i, gap)
		}
	}
}

func abs(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

func TestCodeBlockLineReveal(t *testing.T) {
	rs := NewRevealState("")
	opts := blurOptions(rs)
	var got *CodeBlockView
	opts.CodeBlock = func(c *ui.Context, b *CodeBlockView) {
		got = b
		b.Body(c)
	}
	src := "```go\nfirst line here\nsecond line here\n```\n"
	tst := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(20).Children(func() {
			Stream(c, src, opts)
		})
	}, 520, 300)
	tst.Frame()
	animating := false
	for i := 0; i < 20 && !animating; i++ {
		tst.Advance(20 * time.Millisecond)
		tst.Frame()
		if got == nil {
			continue
		}
		if e, blur, ok := got.LineReveal(1); ok {
			if e < 0 || e >= 1 || blur <= 0 {
				t.Fatalf("line reveal mid-flight = e %v blur %v, want 0<=e<1 and blur>0", e, blur)
			}
			animating = true
		}
	}
	if !animating {
		t.Fatal("code line never reported an in-flight reveal")
	}
	if _, _, ok := got.LineReveal(99); ok {
		t.Fatal("out-of-range code line must not report a reveal")
	}
	// Once the frontier settles, lines are crisp and report no reveal.
	for i := 0; i < 100; i++ {
		tst.Advance(20 * time.Millisecond)
		tst.Frame()
	}
	if _, _, ok := got.LineReveal(0); ok {
		t.Fatal("settled code line should be crisp")
	}
}

// A code line that streams in over several beats keeps one clock: its blur
// keeps resolving as more tokens land on the line, and never snaps back to
// the entry blur when the next chunk of that same line arrives. Before the
// clock was taken from the line's start, every released chunk re-blurred the
// line from scratch, which read as flicker.
func TestCodeBlockLineKeepsClockAsItGrows(t *testing.T) {
	rs := NewRevealState("")
	opts := blurOptions(rs)
	var got *CodeBlockView
	opts.CodeBlock = func(c *ui.Context, b *CodeBlockView) {
		got = b
		b.Body(c)
	}
	line := "result = compute_something_with_a_very_long_line(alpha, beta, gamma, delta)\n"
	full := "```py\n" + line + "```\n"
	shown := len("```py\n") + 4
	tst := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(20).Children(func() {
			Stream(c, full[:shown], opts)
		})
	}, 520, 300)
	worst := float32(-1)
	seen, dropped := false, false
	for i := 0; i < 80; i++ {
		shown = min(shown+3, len(full))
		tst.Advance(50 * time.Millisecond)
		tst.Frame()
		if got == nil {
			continue
		}
		e, blur, ok := got.LineReveal(0)
		if !ok {
			continue
		}
		if e < 0 || e >= 1 || blur <= 0 {
			t.Fatalf("line reveal mid-flight = e %v blur %v, want 0<=e<1 and blur>0", e, blur)
		}
		if seen && e < worst-0.02 {
			dropped = true
		}
		if e > worst {
			worst = e
		}
		seen = true
	}
	if !seen {
		t.Fatal("code line never reported an in-flight reveal")
	}
	if dropped {
		t.Fatalf("code line blur went backwards while the line grew (reached e %v)", worst)
	}
}
