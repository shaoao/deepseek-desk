package appui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func snapshotRGBA(tt *ui.Tester) []byte {
	img := tt.Image()
	if img == nil {
		return nil
	}
	b := img.Bounds()
	out := make([]byte, 0, b.Dx()*b.Dy()*4)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			out = append(out, byte(r>>8), byte(g>>8), byte(bl>>8), byte(a>>8))
		}
	}
	return out
}

func linkCenter(tt *ui.Tester) (float32, float32, bool) {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleLink {
			return a.Bounds.X + a.Bounds.W/2, a.Bounds.Y + a.Bounds.H/2, true
		}
	}
	return 0, 0, false
}

// A citation link's icon paints the whole badge, so hovering it must not
// draw the link underline. Regression: ui.Link applies its hover underline
// as soon as its constructor returns (before callers can disable it), so the
// disable call has to clear the underline already applied.
func TestCitationHoverDrawsNoUnderline(t *testing.T) {
	opts := &markdown.Options{Theme: mdLight, LinkIcon: refLinkIcon}
	opts.LinkNoHoverUnderline = func(dest string) bool {
		_, _, ok := parseRefDest(dest)
		return ok
	}
	tt := ui.NewTester(func(c *ui.Context) {
		markdown.View(c, "这是引用测试文字[\u200b](deepmac-ref:Y2l0ZQ|0)后面的文字。", opts)
	}, 500, 120)
	tt.Frame()
	before := snapshotRGBA(tt)
	x, y, ok := linkCenter(tt)
	if !ok {
		t.Fatal("citation link not found")
	}
	tt.Move(x, y)
	tt.Frame()
	tt.Advance(300 * 1000000)
	tt.Frame()
	after := snapshotRGBA(tt)
	if !bytes.Equal(before, after) {
		t.Fatal("citation badge changed on hover (hover underline or style still drawn)")
	}
	if len(tt.AccessAll()) == 0 {
		t.Fatal("empty accessibility tree")
	}
}

// Ordinary links keep their hover underline (sanity check that hover is
// actually landing on the link in this harness).
func TestPlainLinkStillUnderlinesOnHover(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(10).Children(func() {
			ui.Link(c, "链接文字", "")
		})
	}, 300, 80)
	tt.Frame()
	before := snapshotRGBA(tt)
	x, y, ok := linkCenter(tt)
	if !ok {
		t.Fatal("plain link not found")
	}
	tt.Move(x, y)
	tt.Frame()
	tt.Advance(300 * 1000000)
	tt.Frame()
	if bytes.Equal(before, snapshotRGBA(tt)) {
		t.Fatal("plain link did not react to hover")
	}
}

func TestRewriteCiteMarkersTableSafe(t *testing.T) {
	const msgID = "msg-table-1"
	src := "| 地点 | 备注 |\n| --- | --- |\n| 南京 | 门店[citation:1]已确认[reference:2] |"
	got := rewriteCiteMarkers(msgID, src)
	if strings.Contains(got, "|0)") || strings.Contains(got, "|1)") || strings.Contains(got, "|2)") {
		t.Fatalf("synthetic citation destination still contains a table-breaking pipe: %q", got)
	}
	id, n, ok := parseRefDest(refDestFor(msgID, 3))
	if !ok || id != msgID || n != 3 {
		t.Fatalf("parseRefDest = %q %d %v", id, n, ok)
	}
	opts := &markdown.Options{Theme: mdLight, LinkIcon: refLinkIcon}
	opts.LinkNoHoverUnderline = func(dest string) bool {
		_, _, ok := parseRefDest(dest)
		return ok
	}
	tt := ui.NewTester(func(c *ui.Context) {
		markdown.View(c, got, opts)
	}, 600, 220)
	tt.Frame()
	joined := strings.Join(tt.Texts(), " ")
	if strings.Contains(joined, "deepmac-ref") || strings.Contains(joined, "[](deepmac") {
		t.Fatalf("raw citation link leaked in table: %q", joined)
	}
	if !strings.Contains(joined, "门店") || !strings.Contains(joined, "已确认") {
		t.Fatalf("table cell text missing: %q", joined)
	}
	if _, _, ok := linkCenter(tt); !ok {
		t.Fatalf("citation link not rendered inside table: %q", joined)
	}
}
