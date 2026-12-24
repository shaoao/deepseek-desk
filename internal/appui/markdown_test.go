package appui

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestStreamingSafeSource(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"closed inline untouched", "用 $S = \\pi r^2$ 计算", "用 $S = \\pi r^2$ 计算"},
		{"closed display untouched", "前文\n\n$$\na^2+b^2=c^2\n$$\n\n后文", "前文\n\n$$\na^2+b^2=c^2\n$$\n\n后文"},
		{"unclosed inline stays inline", "用 $S = \\pi", "用 `S = \\pi`"},
		{"unclosed inline at line start", "$x^2 +", "`x^2 +`"},
		{"unclosed display becomes block", "前文\n\n$$\na^2 + b^2", "前文\n\n```tex\na^2 + b^2\n```"},
		{"unclosed fence becomes block", "前文\n\n```go\nfunc f() {", "前文\n\n```\nfunc f() {\n```"},
		{"closed fence untouched", "前文\n\n```go\nfunc f() {}\n```\n\n后文", "前文\n\n```go\nfunc f() {}\n```\n\n后文"},
		{"escaped dollar ignored", "价格 \\$5 不变", "价格 \\$5 不变"},
		{"dollar in code span ignored", "看 `$x` 不变", "看 `$x` 不变"},
		{"inline math before fence closing", "式子 $a$ 与\n\n```\ncode", "式子 $a$ 与\n\n```\ncode\n```"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := streamingSafeSource(tc.in); got != tc.want {
				t.Fatalf("streamingSafeSource(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestInitMarkdownOptionsKeepsGFM guards the regression where Untie's
// BindMarkdown ORs only the math bits into a zero Extensions field, which
// disables the markdown package's "zero means Default" fallback and silently
// drops tables, task lists and alerts.
func TestInitMarkdownOptionsKeepsGFM(t *testing.T) {
	var opts markdown.Options
	initMarkdownOptions(&opts)
	for _, ext := range []parser.Extensions{parser.ExtTables, parser.ExtTaskLists, parser.ExtStrikethrough, parser.ExtAutolinks, parser.ExtMath, parser.ExtDollarMath} {
		if opts.Extensions&ext == 0 {
			t.Fatalf("Extensions = %b, missing %b", opts.Extensions, ext)
		}
	}
	if opts.InlineMath == nil || opts.Math == nil {
		t.Fatalf("math callbacks not installed")
	}
}

// TestRefBadgeMatchesTextHeight guards the visual regression where a fixed
// badge height made the citation chip much taller than the surrounding
// glyphs. The chip sits 6% taller than the text by design so it reads a
// touch more comfortably without disturbing the line height.
func TestRefBadgeMatchesTextHeight(t *testing.T) {
	for _, size := range []float32{12, 15, 18, 22} {
		o, ok := refLinkIcon(refDestFor("m1", 2), size)
		if !ok {
			t.Fatalf("no inline object at size %v", size)
		}
		want := float64(size * 1.06)
		if got := float64(o.Height + o.Depth); math.Abs(got-want) > 0.01 {
			t.Fatalf("size %v: badge height = %v, want %v", size, got, want)
		}
		if o.Width < 16 || o.Width > size*2 {
			t.Fatalf("size %v: badge width = %v", size, o.Width)
		}
	}
}

func TestStreamingPlaceholderHasNoUnclosedMath(t *testing.T) {
	src := "先看 $e^{i\\pi}+1=0$，再算 $S = \\pi r"
	out := streamingSafeSource(src)
	if strings.Count(out, "$") != 2 {
		t.Fatalf("placeholder output has stray dollar: %q", out)
	}
	if !strings.HasSuffix(out, "`") {
		t.Fatalf("partial formula is not a closed literal: %q", out)
	}
	if !strings.HasPrefix(out, "先看 $e^{i\\pi}+1=0$，再算 `S = \\pi r") {
		t.Fatalf("unexpected placeholder placement: %q", out)
	}
}
