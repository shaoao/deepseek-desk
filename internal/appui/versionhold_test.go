package appui

import (
	"fmt"
	"testing"

	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
)

// TestHoldTailKeepsPlaceWhenAnswerShrinks covers the list half of the
// version switch: while an older (shorter) answer is shown, the rows must
// stay exactly where they are instead of sliding down to the list bottom.
func TestHoldTailKeepsPlaceWhenAnswerShrinks(t *testing.T) {
	var state ui.ListState
	state.FollowEnd = true
	height := float32(300)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.List(c, &state, 3, func(i int) {
			h := float32(500)
			if i == 2 {
				h = height
			}
			ui.Box(c).Key(fmt.Sprintf("row:%d", i)).Height(h).FillWidth().Children(func() {
				ui.Text(c, fmt.Sprintf("rowtext%d", i)).Height(h)
			})
		}).Grow(1).FillWidth()
	}, 600, 400)
	tt.Frame()
	before, ok := tt.Find("rowtext2")
	if !ok {
		t.Fatalf("last row not rendered: %v", tt.Texts())
	}
	// The last answer gets shorter when switching to an earlier version.
	height = 100
	state.FollowEnd = false
	state.HoldTail = true
	state.HoldPlace()
	for frame := 0; frame < 3; frame++ {
		tt.Frame()
		now, ok := tt.Find("rowtext2")
		if !ok {
			t.Fatalf("frame %d: last row missing: %v", frame, tt.Texts())
		}
		if now.Y != before.Y {
			t.Fatalf("frame %d: older answer moved down from y=%v to y=%v", frame, before.Y, now.Y)
		}
	}
}

func TestSetAnswerVersionHoldsTranscriptInPlace(t *testing.T) {
	svc := service.New(nil, nil)
	app := &App{svc: svc, thinkOpen: map[string]bool{}}
	app.answerVer = map[string]int{"30": 1}
	app.answerVerTotal = map[string]int{"30": 2}

	app.setAnswerVersion("30", 0, -1)
	if app.list.FollowEnd || !app.list.HoldTail || app.verHoldMsg != "30" {
		t.Fatalf("viewing older version: FollowEnd=%v HoldTail=%v hold=%q", app.list.FollowEnd, app.list.HoldTail, app.verHoldMsg)
	}
	st := app.verFades["30"]
	if st == nil || st.phase != 1 {
		t.Fatalf("fade not started: %+v", st)
	}
	// Once the fade-out finishes and the swap happens, the newer version is
	// still held in place.
	app.applyVersionFadeSwap("30", st.token)
	if app.list.FollowEnd || !app.list.HoldTail || app.verHoldMsg != "30" {
		t.Fatalf("after swap: FollowEnd=%v HoldTail=%v hold=%q", app.list.FollowEnd, app.list.HoldTail, app.verHoldMsg)
	}
	// Going forward to the newest version also holds the place: the pager
	// never scrolls the list.
	app.setAnswerVersion("30", 1, 1)
	if app.list.FollowEnd || !app.list.HoldTail || app.verHoldMsg != "30" {
		t.Fatalf("back to newest: FollowEnd=%v HoldTail=%v hold=%q", app.list.FollowEnd, app.list.HoldTail, app.verHoldMsg)
	}
}
