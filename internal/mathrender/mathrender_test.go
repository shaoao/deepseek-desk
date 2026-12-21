package mathrender

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func TestDefaultInitialisesAndBinds(t *testing.T) {
	r, err := Default()
	if err != nil || r == nil {
		t.Fatalf("renderer: %v", err)
	}
	var opts markdown.Options
	if !Bind(&opts) {
		t.Fatal("Bind failed")
	}
	if opts.Math == nil || opts.InlineMath == nil {
		t.Fatal("math callbacks were not installed")
	}
}

// TestMarkdownMathRenders checks that markdown with untie produces non-blank
// pixels for both inline and display TeX and does not panic on invalid TeX.
func TestMarkdownMathRenders(t *testing.T) {
	var opts markdown.Options
	if !Bind(&opts) {
		t.Fatal("Bind failed")
	}
	src := "行内 $E = mc^2$ 与 $\\frac{a}{b}$。\n\n$$\n\\int_0^1 x^2\\,dx = \\frac{1}{3}\n$$\n\n坏公式 $\\frac{$ 保留源码。\n"
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(ui.Hex("#0b0b0c")).Padding(16).Children(func() {
			markdown.View(c, src, &opts)
		})
	}, 640, 420)
	tester.Frame()
	img := tester.Image()
	if img == nil || img.Bounds().Dx() != 640 {
		t.Fatalf("unexpected image: %+v", img)
	}
	// Count non-background pixels; formulas and text must paint something.
	bg := img.RGBAAt(2, 2)
	diff := 0
	for y := 0; y < img.Bounds().Dy(); y += 3 {
		for x := 0; x < img.Bounds().Dx(); x += 3 {
			if img.RGBAAt(x, y) != bg {
				diff++
			}
		}
	}
	if diff < 50 {
		t.Fatalf("rendered frame looks blank (%d differing samples)", diff)
	}
	if st := Stats(); st.Entries == 0 {
		t.Fatalf("math cache has no entries: %+v", st)
	}
}

// TestRenderLatency reports cold and cached formula layout times; it asserts
// the cached path stays well under one frame so streaming stays smooth.
func TestRenderLatency(t *testing.T) {
	r, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	const src = `\sum_{k=1}^{n} k = \frac{n(n+1)}{2}`
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Children(func() { r.Element(c, src, 1) })
	}, 420, 120)
	t0 := time.Now()
	tester.Frame()
	cold := time.Since(t0)
	t1 := time.Now()
	for i := 0; i < 30; i++ {
		tester.Frame()
	}
	warm := time.Since(t1) / 30
	t.Logf("first frame=%v cached frame avg=%v stats=%+v", cold, warm, Stats())
	if warm > 16*time.Millisecond {
		t.Fatalf("cached frame too slow: %v", warm)
	}
}
