package appui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func allAppIcons() []*iconDef {
	return []*iconDef{
		iconCompose, iconSidebar, iconChevron, iconChevronD, iconArrowUp, iconArrowDown, iconCopy, iconDownload,
		iconCheck, iconX, iconPlus, iconMinus, iconZoomIn, iconZoomOut, iconPin, iconSpark,
		iconGlobe, iconMultiSelect, iconSliders, iconGear, iconUser, iconAlert, iconLogin, iconLogout, iconRetry,
		iconStop, iconTrash, iconSearch, iconCode, iconExpand, iconPanel, iconClock, iconRefresh,
		iconPage, iconArrowUR, iconThumbUp, iconThumbDown, iconThumbUpFill, iconThumbDownFill, iconPlay, iconVolume,
		iconShare, iconUsage, iconPaperclip, iconPencil, iconMore, iconChat, iconInfo, iconMemory,
		iconTerminal, iconStar, iconStarFill, iconKeyboard, iconMini, iconPinFill,
	}
}

func TestLucideIconGeometryAndAnimations(t *testing.T) {
	icons := allAppIcons()
	if len(icons) != 55 {
		t.Fatalf("expected 55 icons, got %d", len(icons))
	}
	seen := map[*iconDef]bool{}
	for _, def := range icons {
		if def == nil || def.name == "" || def.svg == nil || len(def.layers) == 0 {
			t.Fatalf("icon %v is incomplete", def)
		}
		if seen[def] {
			t.Fatalf("duplicate icon %q", def.name)
		}
		seen[def] = true
		for i, layer := range def.layers {
			if layer.d == "" || len(layer.cmds) == 0 {
				t.Fatalf("%s layer %d has empty geometry", def.name, i)
			}
		}
		if def.anim != animNone {
			if def.dur <= 0 {
				t.Fatalf("%s has animation %d without duration", def.name, def.anim)
			}
			ps := newIconPoses(len(def.layers))
			for _, sample := range []float32{0, 0.2, 0.5, 0.8, 1} {
				def.computePoses(sample, ps)
				for i, p := range ps {
					for _, v := range []float32{p.dx, p.dy, p.rot, p.sx, p.sy, p.opacity, p.fill, p.t0, p.t1} {
						if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
							t.Fatalf("%s layer %d produced non-finite pose at t=%v", def.name, i, sample)
						}
					}
				}
			}
		}
	}
	// The alert glyph carries its ring and both exclamation strokes.
	if len(iconAlert.layers) != 3 {
		t.Fatalf("circle-alert should keep 3 layers, got %d", len(iconAlert.layers))
	}
}

func TestLucideIconHoverExpandedAreaAndRestore(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(255, 255, 255))
		ui.Box(c).Absolute().Left(50).Top(50).Size(30, 30).Children(func() {
			appIcon(c, iconDownload, 30, ui.RGB(24, 24, 27))
		})
	}, 140, 140)
	rest := append([]byte(nil), tt.Image().Pix...)
	// 18pt from the icon center sits inside the expanded hit box (21pt)
	// but outside the 30pt glyph box itself.
	tt.Move(65+18, 65)
	tt.Advance(140 * time.Millisecond)
	mid := tt.Image().Pix
	diff := 0
	for i := 0; i < len(rest) && i < len(mid); i += 4 {
		if rest[i+3] != 0 && (rest[i] != mid[i] || rest[i+1] != mid[i+1] || rest[i+2] != mid[i+2]) {
			diff++
		}
	}
	if diff == 0 {
		t.Fatal("hovering just outside the glyph did not animate the icon")
	}
	tt.Move(5, 5)
	tt.Advance(500 * time.Millisecond)
	after := tt.Image().Pix
	if len(after) != len(rest) {
		t.Fatalf("unexpected image size change: %d vs %d", len(after), len(rest))
	}
	for i := 0; i < len(rest); i += 4 {
		if rest[i] != after[i] || rest[i+1] != after[i+1] || rest[i+2] != after[i+2] || rest[i+3] != after[i+3] {
			t.Fatalf("icon did not return to its static frame after the pointer left")
		}
	}
}

func iconPixelDiff(a, b []byte) int {
	n := 0
	for i := 0; i+3 < len(a) && i+3 < len(b); i += 4 {
		if a[i] != b[i] || a[i+1] != b[i+1] || a[i+2] != b[i+2] || a[i+3] != b[i+3] {
			n++
		}
	}
	return n
}

func TestLucideIconPlaysOnceAndRestsOnLeave(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(255, 255, 255))
		ui.Box(c).Absolute().Left(50).Top(50).Size(30, 30).Children(func() {
			appIcon(c, iconPin, 30, ui.RGB(24, 24, 27))
		})
	}, 140, 140)
	rest := append([]byte(nil), tt.Image().Pix...)
	tt.Move(65, 65)
	tt.Advance(120 * time.Millisecond)
	if iconPixelDiff(rest, tt.Image().Pix) == 0 {
		t.Fatal("pin did not animate on hover")
	}
	tt.Advance(800 * time.Millisecond)
	if d := iconPixelDiff(rest, tt.Image().Pix); d != 0 {
		t.Fatalf("pin did not come to rest after playing once (%d pixels differ)", d)
	}
	// Leaving a finished, resting icon must not replay or wiggle the motion.
	tt.Move(5, 5)
	tt.Advance(60 * time.Millisecond)
	if d := iconPixelDiff(rest, tt.Image().Pix); d != 0 {
		t.Fatalf("pin moved after leaving a resting state (%d pixels differ)", d)
	}
	tt.Advance(120 * time.Millisecond)
	if d := iconPixelDiff(rest, tt.Image().Pix); d != 0 {
		t.Fatalf("pin kept animating after leaving (%d pixels differ)", d)
	}
}

func TestLucideIconReturnsFromDisplacedHoverPose(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(255, 255, 255))
		ui.Box(c).Absolute().Left(50).Top(50).Size(30, 30).Children(func() {
			appIcon(c, iconCopy, 30, ui.RGB(24, 24, 27))
		})
	}, 140, 140)
	rest := append([]byte(nil), tt.Image().Pix...)
	tt.Move(65, 65)
	tt.Advance(600 * time.Millisecond)
	if iconPixelDiff(rest, tt.Image().Pix) == 0 {
		t.Fatal("copy icon should keep its displaced hover pose while hovered")
	}
	tt.Move(5, 5)
	tt.Advance(70 * time.Millisecond)
	mid := iconPixelDiff(rest, tt.Image().Pix)
	tt.Advance(400 * time.Millisecond)
	if d := iconPixelDiff(rest, tt.Image().Pix); d != 0 {
		t.Fatalf("copy icon did not return to rest after leaving (%d pixels differ)", d)
	}
	if mid == 0 {
		t.Log("copy icon returned before midpoint; still settled at rest")
	}
}

func TestLucideIconHoverAnimationSurvivesRebuilds(t *testing.T) {
	// Reproduces the crash path: while a hover animation is running (its Draw
	// callback asks for paint-only frames), other UI updates trigger build
	// passes and retained/faded copies of the icon element are painted again.
	// The Draw callback must not touch the Element handle captured in the pass
	// that built it, or the stale handle panics ("element from pass X used in
	// pass Y"). Keep the state on ui.Local and drive the animation from there.
	clicks := 0
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(255, 255, 255))
		ui.Box(c).Absolute().Left(30).Top(30).Size(120, 90).Opacity(0.86).
			Transition(ui.ElementTransition{Duration: 180 * time.Millisecond}).Children(func() {
			appIcon(c, iconDownload, 30, ui.RGB(24, 24, 27))
		})
		ui.Box(c).Absolute().Left(30).Top(60).Size(120, 40).
			Cursor(ui.CursorPointer).OnClick(func() { clicks++ })
	}, 200, 160)
	rest := append([]byte(nil), tt.Image().Pix...)
	// Hover the icon and let the motion start.
	tt.Move(45, 45)
	tt.Advance(24 * time.Millisecond)
	if iconPixelDiff(rest, tt.Image().Pix) == 0 {
		t.Fatal("hover did not start the icon animation")
	}
	// Trigger repeated rebuilds while the motion is in flight.
	for i := 0; i < 8; i++ {
		tt.ClickAt(80, 80)
		tt.Advance(16 * time.Millisecond)
	}
	if clicks == 0 {
		t.Fatal("test setup: rebuild clicks were not delivered")
	}
	tt.Advance(900 * time.Millisecond)
	// Leaving still returns to the resting frame after all those passes.
	tt.Move(190, 150)
	tt.Advance(500 * time.Millisecond)
	if d := iconPixelDiff(rest, tt.Image().Pix); d > 40 {
		t.Fatalf("icon did not settle back to rest after rebuilds (%d pixels differ)", d)
	}
}

func TestLucideIconHoverWithExitTransitionDoesNotPanic(t *testing.T) {
	// Sending a draft message replaces the draft row with the real one: the
	// old row exits through a Transition while its hover animation (and its
	// paint-only Draw frames) may still be running. The exit copy keeps the
	// old pass's Draw callbacks alive, so they must not touch that pass's
	// expired Element handle. Mirror that with an icon inside a keyed row
	// that is removed mid-hover.
	visible := true
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(255, 255, 255))
		if visible {
			ui.Row(c).Key("draft-row").Absolute().Left(30).Top(30).Size(80, 60).
				Transition(ui.ElementTransition{Duration: 300 * time.Millisecond,
					Exit: &ui.Motion{Collapse: true, Opacity: 0}}).Children(func() {
				appIcon(c, iconArrowUp, 30, ui.RGB(24, 24, 27))
			})
		} else {
			ui.Row(c).Key("sent-row").Absolute().Left(30).Top(30).Size(80, 60).Children(func() {
				ui.Text(c, "sent").FontSize(12)
			})
		}
		ui.Box(c).Key("send").Absolute().Left(140).Top(30).Size(40, 30).
			Cursor(ui.CursorPointer).OnClick(func() { visible = false })
	}, 200, 140)
	tt.Move(45, 45)
	tt.Advance(40 * time.Millisecond)
	tt.ClickAt(160, 45)
	for i := 0; i < 12; i++ {
		tt.Advance(16 * time.Millisecond)
	}
	tt.Advance(400 * time.Millisecond)
}
