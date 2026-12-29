package appui

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func TestLongCodeBlockExpandToggleWorks(t *testing.T) {
	opts := &markdown.Options{
		Theme: mdLight,
		CodeBlock: func(c *ui.Context, b *markdown.CodeBlockView) {
			deepmacCodeBlock(c, b, false)
		},
	}
	var sb strings.Builder
	sb.WriteString("```go\n")
	for i := 0; i < 70; i++ {
		sb.WriteString("fmt.Println(\"hello world hello world hello world hello world hello world hello world hello world\")\n")
	}
	sb.WriteString("```")
	src := sb.String()
	tt := ui.NewTester(func(c *ui.Context) {
		markdown.View(c, src, opts)
	}, 640, 1500)
	tt.Frame()
	if !tt.HasText("展开全部") {
		t.Fatalf("collapsed footer missing: %v", tt.Texts())
	}
	expandLabel := "展开全部 · 共 70 行"
	if err := tt.Click(expandLabel); err != nil {
		t.Fatalf("click expand: %v", err)
	}
	tt.Frame()
	tt.Frame()
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("收起长代码") {
		t.Fatalf("expand did not take effect: %v", tt.Texts())
	}
	if err := tt.Click("收起长代码"); err != nil {
		t.Fatalf("click collapse: %v", err)
	}
	tt.Frame()
	tt.Frame()
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("展开全部") {
		t.Fatalf("collapse did not take effect: %v", tt.Texts())
	}
}

func TestStreamStatsUseTrueElapsedTime(t *testing.T) {
	app := &App{
		statAnim:   map[string]*statAnimState{},
		statStart:  map[string]time.Time{},
		statTokens: map[string]statTokenCache{},
		genStats:   map[string]model.GenerationStat{},
	}
	p := paletteFor(false)
	text := strings.Repeat("word ", 80) // ~100 approximate tokens
	msg := model.Message{
		ID: "m1", Role: model.RoleAssistant, Status: model.StatusStream,
		Fragments: []model.Fragment{{Type: model.FragResponse, Content: text}},
	}
	start := time.Now().Add(-20 * time.Second)
	snap := service.Snapshot{Streaming: true, CurrentID: "s1", StreamStartedAt: start}
	tt := ui.NewTester(func(c *ui.Context) {
		app.renderStats(c, p, snap, msg, true)
	}, 520, 60)
	tt.Frame()
	st := app.statAnim["m1"]
	if st == nil {
		t.Fatal("stat state not created")
	}
	if st.finalElapsed < 19 || st.finalElapsed > 25 {
		t.Fatalf("live elapsed = %.2f, want ~20 (true wall clock)", st.finalElapsed)
	}
	want := approxTokens(text) / st.finalElapsed
	if st.finalSpeed < want*0.7 || st.finalSpeed > want*1.3 {
		t.Fatalf("live speed = %.2f, want ~%.2f", st.finalSpeed, want)
	}
	if st.finalSpeed > 250 {
		t.Fatalf("implausible live speed %.1f tok/s", st.finalSpeed)
	}
	for _, line := range tt.Texts() {
		if strings.Contains(line, "tok/s") {
			for _, f := range strings.Fields(line) {
				if strings.HasSuffix(f, "tok/s") {
					if v, err := strconv.ParseFloat(strings.TrimSuffix(f, "tok/s"), 64); err == nil && v > 200 {
						t.Fatalf("rendered absurd speed: %q", line)
					}
				}
			}
		}
	}

	// Finished turn: the service stamps the real stream duration.
	end := start.Add(25 * time.Second)
	msg.Status = model.StatusOK
	msg.Completed = true
	snap = service.Snapshot{
		Streaming: false, CurrentID: "s1",
		StreamEndID: "m1", StreamEndStarted: start, StreamEndedAt: end,
	}
	tt2 := ui.NewTester(func(c *ui.Context) {
		app.renderStats(c, p, snap, msg, false)
	}, 520, 60)
	tt2.Frame()
	if st.finalElapsed < 24 || st.finalElapsed > 26 {
		t.Fatalf("final elapsed = %.2f, want ~25", st.finalElapsed)
	}
	wantFinal := approxTokens(text) / 25
	if st.finalSpeed < wantFinal*0.7 || st.finalSpeed > wantFinal*1.3 {
		t.Fatalf("final speed = %.2f, want ~%.2f", st.finalSpeed, wantFinal)
	}
}

func TestSessionActivityRendersEveryKind(t *testing.T) {
	p := paletteFor(false)
	cases := []struct {
		kind, lang string
		text       string
	}{
		{"writing", "", "正在撰写回答"},
		{"thinking", "", "正在思考"},
		{"code", "python", "Py"},
		{"code", "html", "<>"},
		{"code", "js", "JS"},
		{"code", "rust", "Rs"},
		{"code", "sql", "SQL"},
		{"code", "unknown-lang", "</>"},
	}
	for _, tc := range cases {
		app := &App{}
		tt := ui.NewTester(func(c *ui.Context) {
			app.sessionActivity(c, p, tc.kind, tc.lang)
		}, 220, 44)
		tt.Frame()
		if !tt.HasText(tc.text) {
			// Tooltips are labels, not text nodes; check the accessible label too.
			if _, ok := tt.Find(tc.text); !ok {
				t.Fatalf("kind=%s lang=%s: missing %q in %v", tc.kind, tc.lang, tc.text, tt.Texts())
			}
		}
	}
}
