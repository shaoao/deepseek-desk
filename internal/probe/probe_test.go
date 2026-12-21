package probe

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func findText(t *testing.T, tt *ui.Tester, s string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("text %q not found; texts: %q", s, tt.Texts())
	}
	return r
}

// TestIMECompositionDoesNotSend covers the hard requirement: Enter while an
// input method is composing never reaches the send handler; Enter after the
// composition is committed sends, and Shift+Enter inserts a line break.
func TestIMECompositionDoesNotSend(t *testing.T) {
	s := &IMEState{}
	tt := ui.NewTester(s.View, 760, 640)
	tt.Frame()

	// The composer has the keyboard and reports a caret anchor for the IME.
	if active, _ := tt.TextInputActive(); !active {
		t.Fatal("composer is not taking text input")
	}
	caret, ok := tt.TextCaret()
	if !ok || caret.W <= 0 || caret.H <= 0 {
		t.Fatalf("no IME caret anchor: %+v ok=%v", caret, ok)
	}

	// A Pinyin composition is underway: the text is marked, not in the value.
	tt.Compose("nihao", 5)
	tt.Frame()
	if !s.Composing {
		t.Fatal("Composing() is false while text is marked")
	}
	if s.Draft != "" {
		t.Fatalf("marked text leaked into the bound value: %q", s.Draft)
	}

	// Enter confirms a candidate for the IME: never sends.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if s.Submits != 0 || len(s.Sent) != 0 {
		t.Fatalf("Enter while composing sent: submits=%d sent=%q", s.Submits, s.Sent)
	}
	if s.KeysSeen != 0 {
		t.Fatalf("OnTextKey received the composing Enter: %d", s.KeysSeen)
	}
	if !s.Composing {
		t.Fatal("composition ended by Enter without the input method committing")
	}

	// The IME commits "你好"; it is now ordinary text.
	tt.Type("你好")
	tt.Frame()
	if s.Composing {
		t.Fatal("still composing after commit")
	}
	if s.Draft != "你好" {
		t.Fatalf("draft after commit = %q, want 你好", s.Draft)
	}

	// Shift+Enter breaks the line in a multi-line composer.
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Frame()
	if s.Draft != "你好\n" {
		t.Fatalf("Shift+Enter draft = %q, want line break", s.Draft)
	}
	if s.Submits != 0 {
		t.Fatalf("Shift+Enter sent: %d", s.Submits)
	}

	// Plain Enter now sends.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if s.Submits != 1 || len(s.Sent) != 1 || s.Sent[0] != "你好" {
		t.Fatalf("Enter send: submits=%d sent=%q draft=%q", s.Submits, s.Sent, s.Draft)
	}
	if s.Draft != "" {
		t.Fatalf("draft not cleared after send: %q", s.Draft)
	}
	if !tt.HasText("你好") {
		t.Fatalf("sent message not shown: %q", tt.Texts())
	}
}

// TestListVirtualizationAndAnchoring covers the 1000-row variable-height
// list: only rows in view are built, prepending older rows keeps the
// reading position, and jump-to-end lands on the newest row.
func TestListVirtualizationAndAnchoring(t *testing.T) {
	s := NewListState()
	tt := ui.NewTester(s.View, 760, 760)
	tt.Frame()

	if s.Built == 0 || s.Built > 80 {
		t.Fatalf("built %d rows out of %d for the viewport", s.Built, len(s.Msgs))
	}
	if s.LastID != 1000 {
		t.Fatalf("list did not start at the end: last built #%d", s.LastID)
	}
	t.Logf("at end: built=%d first=#%d last=#%d frame=%v", s.Built, s.FirstID, s.LastID, s.LastBuild)

	// Scroll to the middle of the history.
	s.State.ScrollTo(500, ui.Start)
	tt.Frame()
	firstBefore, builtBefore := s.FirstID, s.Built
	if builtBefore > 80 {
		t.Fatalf("built %d rows scrolled to the middle", builtBefore)
	}
	if firstBefore < 450 || firstBefore > 560 {
		t.Fatalf("ScrollTo(500) landed at #%d", firstBefore)
	}

	// Prepend an older page above the current position.
	anchorBefore, okBefore := tt.Find("#500")
	if !okBefore {
		t.Fatalf("row #500 not visible after scrolling to 500; texts: %q", tt.Texts())
	}
	s.Prepend(20)
	tt.Frame()
	if len(s.Msgs) != 1020 {
		t.Fatalf("len after prepend = %d", len(s.Msgs))
	}
	anchorAfter, okAfter := tt.Find("#500")
	if !okAfter {
		t.Fatalf("row #500 left the viewport after prepend; first=#%d last=#%d", s.FirstID, s.LastID)
	}
	if dy := anchorAfter.Y - anchorBefore.Y; dy < -2 || dy > 2 {
		t.Fatalf("row #500 moved %.1f DIP after prepend (y %.1f -> %.1f); first visible #%d -> #%d", dy, anchorBefore.Y, anchorAfter.Y, firstBefore, s.FirstID)
	}
	if s.FirstID <= 0 {
		t.Fatalf("prepended older rows took over the viewport: first=#%d", s.FirstID)
	}
	if s.Built > 80 {
		t.Fatalf("prepend built %d rows", s.Built)
	}
	t.Logf("after prepend 20: built=%d first=#%d last=#%d frame=%v anchorY=%.1f->%.1f", s.Built, s.FirstID, s.LastID, s.LastBuild, anchorBefore.Y, anchorAfter.Y)

	// Back to the newest message.
	s.State.ScrollToEnd()
	tt.Frame()
	tt.Frame()
	if s.LastID != 1000 {
		t.Fatalf("ScrollToEnd ended at #%d, want #1000", s.LastID)
	}
}

// TestMotionSpringRetarget covers the spring's interruptibility: switching
// the target mid-flight continues from the displayed value and velocity
// rather than jumping, then settles at the new target. Ease-out runs over
// its duration; Reduce Motion snaps position to the target.
func TestMotionSpringRetarget(t *testing.T) {
	s := &MotionState{}
	tt := ui.NewTester(s.View, 760, 700)
	tt.Frame()
	if s.X != 0 {
		t.Fatalf("initial x = %v", s.X)
	}

	if err := tt.Click("弹到右侧 →"); err != nil {
		t.Fatalf("click right: %v", err)
	}
	tt.Advance(90 * time.Millisecond)
	if s.X <= 1 || s.X >= 199 {
		t.Fatalf("after 90ms spring x = %.1f, want mid-flight", s.X)
	}
	x1, v1 := s.X, s.Velocity
	if v1 <= 0 {
		t.Fatalf("velocity while flying right = %.0f, want > 0", v1)
	}

	// Retarget mid-flight.
	if err := tt.Click("← 弹回左侧（途中改目标）"); err != nil {
		t.Fatalf("click left: %v", err)
	}
	x2 := s.X
	if math.Abs(float64(x2-x1)) > 25 {
		t.Fatalf("spring jumped on retarget: %.1f -> %.1f", x1, x2)
	}
	if s.Target != 0 {
		t.Fatalf("target after retarget = %v", s.Target)
	}

	tt.Advance(2 * time.Second)
	tt.Frame()
	if math.Abs(float64(s.X)) > 1 {
		t.Fatalf("spring settled at %.2f, want ~0", s.X)
	}

	// Ease-out curve over 140 ms.
	if err := tt.Click("缓动到 100%"); err != nil {
		t.Fatalf("click ease: %v", err)
	}
	tt.Advance(60 * time.Millisecond)
	if s.EaseVal <= 0.5 || s.EaseVal >= 1 {
		t.Fatalf("ease-out at 60/140ms = %.3f, want > 0.5 and < 1", s.EaseVal)
	}
	tt.Advance(300 * time.Millisecond)
	if s.EaseVal != 1 {
		t.Fatalf("ease-out settled at %.3f, want 1", s.EaseVal)
	}

	// Reduced motion: the spring target applies at once.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("弹到右侧 →"); err != nil {
		t.Fatalf("click right (reduced motion): %v", err)
	}
	tt.Frame()
	if s.X != 200 {
		t.Fatalf("Reduce Motion x = %.1f, want 200 immediately", s.X)
	}
}

const copyDoc = "# 标题\n\n" +
	"第一段纯文本用于选择复制验证。\n\n" +
	"第二段纯文本继续，跨段落复制成功。\n\n" +
	"第三段包含 **粗体** 与 `code`。\n\n" +
	"```go\nfunc main() { println(\"hi\") }\n```\n\n" +
	"| 列 A | 列 B |\n| --- | --- |\n| 1 | 2 |\n"

// TestMarkdownStreamRenderAndCopy covers streaming render without panic,
// cross-paragraph text copy (blank line between paragraphs) and Markdown
// source copy (Shift+Cmd+C), plus the table and code block content.
func TestMarkdownStreamRenderAndCopy(t *testing.T) {
	s := &MarkdownState{Source: copyDoc}
	s.ensure()
	s.Restart()
	tt := ui.NewTester(s.View, 760, 1500)
	tt.Frame()
	if s.Done {
		t.Fatal("stream finished in its first frame")
	}
	// Advance simulated time until the whole document arrived.
	for i := 0; i < 200 && !s.Done; i++ {
		tt.Advance(40 * time.Millisecond)
	}
	if !s.Done || s.Shown != len(s.runes) {
		t.Fatalf("stream did not finish: done=%v shown=%d/%d", s.Done, s.Shown, len(s.runes))
	}
	// Even once every byte arrived, View finishes revealing what Stream was
	// still pacing in; give the fade/catch-up its time.
	if s.revealed {
		t.Fatal("text revealed instantly on completion; expected pacing to finish")
	}
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !s.revealed {
		t.Fatalf("view never reported Revealed after the pacing window")
	}
	for _, want := range []string{"第一段纯文本用于选择复制验证。", "第二段纯文本继续，跨段落复制成功。", "第三段包含"} {
		if !tt.HasText(want) {
			t.Errorf("rendered document lacks %q; texts: %q", want, tt.Texts())
		}
	}

	// The code block's own copy button copies the highlighted code.
	if err := tt.Click("Copy"); err != nil {
		t.Fatalf("click code Copy button: %v (texts: %q)", err, tt.Texts())
	}
	if got := tt.Clipboard(); got != "func main() { println(\"hi\") }\n" {
		t.Errorf("code copy button clipboard = %q", got)
	}

	// Focus the document, select all: plain text includes paragraphs separated
	// by a blank line, the code block and table cells separated by tabs.
	head := findText(t, tt, "标题")
	tt.ClickAt(head.X+2, head.Y+head.H/2)
	tt.Command("selectAll")
	tt.Command("copy")
	all := tt.Clipboard()
	for _, want := range []string{
		"第一段纯文本用于选择复制验证。\n\n第二段纯文本继续，跨段落复制成功。",
		"func main() { println(\"hi\") }",
		"列 A\t列 B\n1\t2",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("select-all clipboard missing %q; got %q", want, all)
		}
	}
	// Shift+Cmd+C copies the Markdown source of the whole selection.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if md, want := tt.Clipboard(), strings.TrimSuffix(copyDoc, "\n"); md != want {
		t.Errorf("select-all Markdown copy = %q, want %q", md, want)
	}

	// Drag from the start of the first paragraph to the end of the second.
	from := findText(t, tt, "第一段纯文本用于选择复制验证。")
	to := findText(t, tt, "第二段纯文本继续，跨段落复制成功。")
	tt.Press(from.X+1, from.Y+from.H/2)
	tt.Move(to.X+to.W-1, to.Y+to.H/2)
	tt.Release(to.X+to.W-1, to.Y+to.H/2)
	tt.Command("copy")
	clip := tt.Clipboard()
	wantText := "第一段纯文本用于选择复制验证。\n\n第二段纯文本继续，跨段落复制成功。"
	if clip != wantText {
		t.Errorf("clipboard text = %q, want %q", clip, wantText)
	}

	// Select through the third paragraph and copy as Markdown source.
	third := findText(t, tt, "第三段包含 粗体 与 code。")
	tt.Press(third.X+1, third.Y+third.H/2)
	tt.Move(third.X+third.W-1, third.Y+third.H/2)
	tt.Release(third.X+third.W-1, third.Y+third.H/2)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if md := tt.Clipboard(); !strings.Contains(md, "**粗体**") || !strings.Contains(md, "`code`") {
		t.Errorf("Shift+Cmd+C clipboard = %q, want Markdown source with **粗体** and `code`", md)
	}
}

// TestAccessibilityTree covers named roles, states, values and a live
// announcement reaching assistive technology.
func TestAccessibilityTree(t *testing.T) {
	s := &A11yState{Name: "小主"}
	tt := ui.NewTester(s.View, 760, 720)
	tt.Frame()

	if _, ok := tt.AccessByRole(ui.RoleHeading, "偏好设置"); !ok {
		t.Errorf("section heading not exposed as RoleHeading")
	}
	tf, ok := tt.AccessByRole(ui.RoleTextField, "显示名称")
	if !ok {
		t.Errorf("name field not exposed as RoleTextField")
	} else if tf.Value != "小主" {
		t.Errorf("name field value = %q, want 小主", tf.Value)
	}
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "新消息通知")
	if !ok {
		t.Errorf("notify control not exposed as RoleSwitch")
	} else if !sw.Checked {
		t.Errorf("notify switch should start checked")
	}
	if _, ok := tt.AccessByRole(ui.RoleSlider, "音量"); !ok {
		t.Errorf("volume not exposed as RoleSlider")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "保存设置"); !ok {
		t.Errorf("save button not exposed as RoleButton")
	}

	tt.UseScreenReader()
	tt.Click("新消息通知")
	tt.Click("保存设置")
	tt.Frame()
	if sw, _ := tt.AccessByRole(ui.RoleSwitch, "新消息通知"); sw.Checked {
		t.Errorf("notify switch still checked after click")
	}
	anns := tt.Announcements()
	if len(anns) == 0 || !strings.Contains(strings.Join(anns, " | "), "设置已保存") {
		t.Errorf("announcements = %q, want it to mention 设置已保存", anns)
	}
	if s.Saved != 1 {
		t.Errorf("saved %d times, want 1", s.Saved)
	}
}

// TestShellBuildsEveryProbe is a smoke test: the window shell and every
// headless-capable probe build together without panics or duplicate keys.
func TestShellBuildsEveryProbe(t *testing.T) {
	for _, id := range []string{ProbeIME, ProbeList, ProbeMotion, ProbeMD, ProbeChrome, ProbeA11y} {
		a := NewApp()
		a.Probe = id
		tt := ui.NewTester(a.Root, 1180, 820)
		tt.Frame()
		if len(tt.Texts()) == 0 {
			t.Errorf("probe %s rendered no text", id)
		}
	}
}
