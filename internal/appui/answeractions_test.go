package appui

import (
	"testing"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
)

func TestPreviousVersionKeepsFullActionBar(t *testing.T) {
	p := paletteFor(false)
	app := &App{
		svc:       service.New(nil, nil),
		fbPending: map[string]string{},
		fbAt:      map[string]time.Time{},
		thinkOpen: map[string]bool{},
	}
	live := msgWithText("30", "最新回答")
	prev := msgWithText("29", "旧回答")
	prev.Feedback = model.FeedbackLike
	snap := service.Snapshot{CurrentID: "s1", Messages: []model.Message{live}}
	tt := ui.NewTester(func(c *ui.Context) {
		app.renderActionsFor(c, p, snap, live, prev, 0, 2)
	}, 560, 60)
	tt.Frame()
	// The pager and every answer action must stay visible on an earlier
	// version (copy, regenerate, like/dislike, read aloud, share, usage).
	for _, label := range []string{"上一个回答", "下一个回答", "复制", "重新生成", "喜欢", "不喜欢", "分享", "本轮消耗额度"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("previous-version action %q missing; labels = %v", label, tt.Texts())
		}
	}
	if !tt.HasText("朗读") {
		t.Fatalf("previous-version read-aloud button missing; labels = %v", tt.Texts())
	}
	if !tt.HasText("1 / 2") {
		t.Fatalf("pager counter missing; labels = %v", tt.Texts())
	}
	// A real server sibling can be liked directly; the click targets this
	// version's id rather than the live answer's.
	if err := tt.Click("不喜欢"); err != nil {
		t.Fatalf("click dislike on previous version: %v", err)
	}
	tt.Frame()
	if app.fbPending["29"] != model.FeedbackDislike {
		t.Fatalf("feedback target = %v, want previous version 29", app.fbPending)
	}
	if _, ok := app.fbPending["30"]; ok {
		t.Fatal("feedback must not target the live answer while viewing an older version")
	}
}

func TestLocalVersionSnapshotDisablesServerActions(t *testing.T) {
	app := &App{svc: service.New(nil, nil)}
	live := msgWithText("30", "最新回答")
	prev := msgWithText("30:v1", "本地旧回答")
	if isServerBackedID(prev.ID) {
		t.Fatal("local version snapshot must not count as a server-backed id")
	}
	if !isServerBackedID(live.ID) || isServerBackedID("local-a-1") || isServerBackedID("") {
		t.Fatal("isServerBackedID classification is wrong")
	}
	// Guard the mutating helpers themselves as well.
	app.toggleFeedback("s1", prev, model.FeedbackLike)
	if len(app.fbPending) != 0 {
		t.Fatal("feedback request was sent for a local snapshot")
	}
}

func TestVersionSwitchFadesOutThenIn(t *testing.T) {
	p := paletteFor(false)
	svc := service.New(nil, nil)
	app := &App{
		svc:        svc,
		thinkOpen:  map[string]bool{},
		statAnim:   map[string]*statAnimState{},
		statStart:  map[string]time.Time{},
		statTokens: map[string]statTokenCache{},
		genStats:   map[string]model.GenerationStat{},
		fbPending:  map[string]string{},
		fbAt:       map[string]time.Time{},
		mdSrcCache: map[string]mdSrcEntry{},
	}
	live := msgWithText("30", "最新一版的正文")
	live.Completed = true
	live.Previous = []*model.Message{
		ptrMsg(msgWithText("30:v1", "最早一版的正文")),
		ptrMsg(msgWithText("30:v2", "中间一版的正文")),
	}
	snap := service.Snapshot{CurrentID: "s1", Messages: []model.Message{live}, Settings: svc.Settings()}
	app.answerVer = map[string]int{"30": 0}
	app.answerVerTotal = map[string]int{"30": 3}
	tt := ui.NewTester(func(c *ui.Context) {
		app.renderAssistant(c, p, snap, live, 0)
	}, 640, 420)
	tt.Frame()
	yOld, ok := tt.Find("最早一版的正文")
	if !ok {
		t.Fatalf("first version not rendered: %v", tt.Texts())
	}
	// Page forward: phase 1 fades the outgoing page out in place while the
	// incoming page stays hidden — the two versions must never overlap.
	app.setAnswerVersion("30", 1, 1)
	tt.Frame()
	if _, ok := tt.Find("中间一版的正文"); ok {
		t.Fatalf("incoming version shown during fade-out: %v", tt.Texts())
	}
	if _, ok := tt.Find("最早一版的正文"); !ok {
		t.Fatalf("outgoing version disappeared before fading out: %v", tt.Texts())
	}
	tt.Advance(70 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("中间一版的正文"); ok {
		t.Fatalf("incoming version shown mid fade-out: %v", tt.Texts())
	}
	if _, ok := tt.Find("最早一版的正文"); !ok {
		t.Fatalf("outgoing version cut short mid fade-out: %v", tt.Texts())
	}
	// Once the fade-out finishes, the page swaps and the incoming version
	// fades in at the very same top edge.
	st := app.verFades["30"]
	if st == nil || st.phase != 1 {
		t.Fatalf("fade state = %+v, want phase 1", st)
	}
	app.applyVersionFadeSwap("30", st.token)
	tt.Frame()
	if _, ok := tt.Find("最早一版的正文"); ok {
		t.Fatalf("outgoing version still present after swap: %v", tt.Texts())
	}
	yMid, ok := tt.Find("中间一版的正文")
	if !ok {
		t.Fatalf("incoming version missing after swap: %v", tt.Texts())
	}
	if yMid.Y != yOld.Y {
		t.Fatalf("version content moved vertically across switch: %v -> %v", yOld.Y, yMid.Y)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	yNew, ok := tt.Find("中间一版的正文")
	if !ok || yNew.Y != yOld.Y {
		t.Fatalf("version content moved after fade-in: ok=%v y=%v want %v", ok, yNew.Y, yOld.Y)
	}
	for _, label := range []string{"复制", "重新生成", "喜欢", "不喜欢", "分享", "本轮消耗额度"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("action %q missing while viewing older version: %v", label, tt.Texts())
		}
	}
}
