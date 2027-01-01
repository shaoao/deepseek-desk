package appui

import (
	"strconv"
	"testing"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func TestOutputAnimSettings(t *testing.T) {
	if got := model.DefaultSettings().OutputAnim; got != model.OutputAnimBlur {
		t.Fatalf("default output animation = %q, want blur", got)
	}
	for in, want := range map[string]string{
		"":                   model.OutputAnimBlur,
		"unknown":            model.OutputAnimBlur,
		model.OutputAnimBlur: model.OutputAnimBlur,
		model.OutputAnimFade: model.OutputAnimFade,
		model.OutputAnimNone: model.OutputAnimNone,
	} {
		st := model.DefaultSettings()
		st.OutputAnim = in
		st.Normalize()
		if st.OutputAnim != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, st.OutputAnim, want)
		}
	}
}

func TestOutputAnimIndicesAndConfigs(t *testing.T) {
	if outputAnimIndex(model.OutputAnimBlur) != 0 || outputAnimIndex(model.OutputAnimFade) != 1 || outputAnimIndex(model.OutputAnimNone) != 2 {
		t.Fatal("outputAnimIndex order mismatch with settings labels")
	}
	if cfg := outputReveal(model.Settings{OutputAnim: model.OutputAnimBlur}); cfg != revealBlurConfig || cfg.Blur != blurSigma || cfg.Fade != blurDuration || cfg.Stagger != blurStagger {
		t.Fatalf("blur config mismatch: %+v", cfg)
	}
	if cfg := outputReveal(model.Settings{OutputAnim: model.OutputAnimFade}); cfg != revealFadeConfig || cfg.Blur != 0 || cfg.Fade != classicFade || cfg.CatchUp != classicCatchUp {
		t.Fatalf("classic fade config mismatch: %+v", cfg)
	}
	if cfg := outputReveal(model.Settings{OutputAnim: model.OutputAnimNone}); cfg != revealNoneConfig || cfg.Unit != markdown.AtOnce || cfg.Blur != 0 {
		t.Fatalf("none config mismatch: %+v", cfg)
	}
}

func TestRevealSessionLifecycle(t *testing.T) {
	a := &App{}
	snap := service.Snapshot{CurrentID: "s1", StreamStartedAt: time.Unix(100, 0)}
	key := revealKey(snap, 3)
	rs1 := a.revealSessionFor(key, "Hello, world. ")
	if rs1 == nil {
		t.Fatal("session not created")
	}
	// Same key must reuse the same frontier (remount / next frame).
	if rs2 := a.revealSessionFor(key, "Hello, world. more"); rs2 != rs1 {
		t.Fatal("same generation should reuse its reveal frontier")
	}
	// A new generation (regenerate) or another conversation drops the old.
	snap2 := snap
	snap2.StreamStartedAt = time.Unix(200, 0)
	key2 := revealKey(snap2, 3)
	if key2 == key {
		t.Fatal("new generation must get a new key")
	}
	rs2 := a.revealSessionFor(key2, "")
	if rs2 == rs1 {
		t.Fatal("new generation must not reuse old frontier")
	}
	if _, ok := a.revealSessions[key]; ok {
		t.Fatal("old generation frontier must be dropped")
	}
	snap3 := snap2
	snap3.CurrentID = "s2"
	if revealKey(snap3, 3) == key2 {
		t.Fatal("switching conversation must change key")
	}
}

func TestRevealResumeCompletionAndDrop(t *testing.T) {
	a := &App{}
	snap := service.Snapshot{CurrentID: "s1", StreamStartedAt: time.Unix(100, 0)}
	key := revealKey(snap, 2)
	rs := a.revealSessionFor(key, "one two ")
	st := model.Settings{OutputAnim: model.OutputAnimBlur}

	// Normal completion extending the stream carries on draining.
	if got := a.revealResume(key, "one two three four.", model.StatusOK, st); got != rs {
		t.Fatal("normal completion should resume the same frontier")
	}
	// A stopped / failed answer drops its queue immediately.
	if got := a.revealResume(key, "one two three four.", model.StatusStopped, st); got != nil {
		t.Fatal("stopped answer must drop its queue")
	}
	if _, ok := a.revealSessions[key]; ok {
		t.Fatal("stopped answer session should be deleted")
	}
	// Error status also drops.
	rs = a.revealSessionFor(key, "one two ")
	if got := a.revealResume(key, "one two three", model.StatusError, st); got != nil {
		t.Fatal("error answer must drop its queue")
	}
	// A rewritten final source (no longer a prefix) drops rather than replay.
	rs = a.revealSessionFor(key, "one two ")
	if got := a.revealResume(key, "completely different", model.StatusOK, st); got != nil {
		t.Fatal("rewritten source must drop its queue")
	}
	// Animation off never resumes.
	rs = a.revealSessionFor(key, "one two ")
	if got := a.revealResume(key, "one two three", model.StatusOK, model.Settings{OutputAnim: model.OutputAnimNone}); got != nil {
		t.Fatal("none mode should not resume a queue")
	}
}

func TestSettingsOutputAnimUI(t *testing.T) {
	if got := settingsSearchMatch("输出动画"); len(got) == 0 || got[0].Tab != "chat" {
		t.Fatalf("settings search should find 输出动画 under chat, got %+v", got)
	}
	svc := service.New(nil, nil)
	svc.PatchSettings(func(st *model.Settings) { st.OutputAnim = model.OutputAnimBlur })
	a := &App{svc: svc}
	a.syncSettingsIndices(svc.Settings())
	tst := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(16).FillWidth().Children(func() {
			a.settingsOutputAnimPicker(c, paletteFor(false))
		})
	}, 520, 220)
	tst.Frame()
	for _, label := range []string{"输出动画", "逐行模糊", "经典淡入", "关闭"} {
		if !tst.HasText(label) {
			t.Fatalf("settings picker missing %q; texts=%v", label, tst.Texts())
		}
	}
	if svc.Settings().OutputAnim != model.OutputAnimBlur || a.settingsOutputAnimIdx != 0 {
		t.Fatalf("default selection wrong: %q idx=%d", svc.Settings().OutputAnim, a.settingsOutputAnimIdx)
	}
	if err := tst.Click("经典淡入"); err != nil {
		t.Fatalf("click 经典淡入: %v", err)
	}
	tst.Frame()
	if got := svc.Settings().OutputAnim; got != model.OutputAnimFade {
		t.Fatalf("clicking 经典淡入 set %q", got)
	}
	if a.settingsOutputAnimIdx != 1 {
		t.Fatalf("index after click = %d, want 1", a.settingsOutputAnimIdx)
	}
	if !tst.HasText(outputAnimStyles[1].Desc) {
		t.Fatalf("description did not update; texts=%v", tst.Texts())
	}
	if err := tst.Click("关闭"); err != nil {
		t.Fatalf("click 关闭: %v", err)
	}
	tst.Frame()
	if got := svc.Settings().OutputAnim; got != model.OutputAnimNone {
		t.Fatalf("clicking 关闭 set %q", got)
	}
}

func TestBlurEaseAt(t *testing.T) {
	if blurEaseAt(0) != 0 || blurEaseAt(1) != 1 || blurEaseAt(-1) != 0 || blurEaseAt(2) != 1 {
		t.Fatal("blur ease endpoints must clamp to 0 and 1")
	}
	prev := float32(0)
	for i := 1; i < 20; i++ {
		e := blurEaseAt(float32(i) / 20)
		if e <= prev || e >= 1 {
			t.Fatalf("blur ease not monotonic at %d: %v after %v", i, e, prev)
		}
		prev = e
	}
	// openui.com's cubic-bezier(.22,1,.36,1): a quick lift out of the
	// blur, then a long gentle settle (half of the 900ms resolve is
	// already ~78% clear at 240ms).
	if q := blurEaseAt(0.25); q < 0.74 || q > 0.84 {
		t.Fatalf("blur ease at 25%% = %v, want ~0.79", q)
	}
	if mid := blurEaseAt(0.5); mid < 0.93 || mid > 0.99 {
		t.Fatalf("blur ease midpoint = %v, want ~0.976", mid)
	}
}

// The default blur preset must stay aligned with openui.com's .blurIn:
// .9s cubic-bezier(.22,1,.36,1), opacity .15→1, blur(2px)→0.
func TestBlurPresetMatchesOpenUI(t *testing.T) {
	cfg := revealBlurConfig
	if cfg.Fade != 900*time.Millisecond || cfg.Blur != 2.0 || cfg.BlurLevels != 64 ||
		cfg.Stagger != 280*time.Millisecond || cfg.LineWidth != 36 || blurEntryAlpha != 0.15 {
		t.Fatalf("blur preset drifted from OpenUI reference: %+v", cfg)
	}
}

// The main window and the mini window hold separate frontiers for the same
// generation: creating one must not drop or advance the other, while a new
// generation still prunes both.
func TestMiniAndMainRevealSessionsCoexist(t *testing.T) {
	a := &App{}
	snap := service.Snapshot{CurrentID: "s1", StreamStartedAt: time.Unix(100, 0)}
	mainKey, miniKey := revealKey(snap, 3), miniRevealKey(snap, 3)
	if mainKey == miniKey {
		t.Fatal("mini key must differ from main key")
	}
	mainRS := a.revealSessionFor(mainKey, "hello ")
	miniRS := a.revealSessionFor(miniKey, "hello ")
	if mainRS == miniRS {
		t.Fatal("mini must not share the main frontier")
	}
	if got := a.revealSessionFor(mainKey, "hello world"); got != mainRS {
		t.Fatal("creating the mini frontier dropped the main one")
	}
	if got := a.revealSessionFor(miniKey, "hello world"); got != miniRS {
		t.Fatal("reusing the main frontier dropped the mini one")
	}
	// Thinking frontiers are surface-scoped the same way.
	stamp := snap.StreamStartedAt.UnixNano()
	mainThink := a.thinkRevealFor("main|s1|m1|"+itoa64(stamp), 0, "think ")
	miniThink := a.thinkRevealFor("mini|s1|m1|"+itoa64(stamp), 0, "think ")
	if mainThink == miniThink {
		t.Fatal("mini thinking must not share the main frontier")
	}
	if got := a.thinkRevealFor("main|s1|m1|"+itoa64(stamp), 0, "think more"); got != mainThink {
		t.Fatal("creating mini thinking dropped main thinking")
	}
	// A new generation prunes every frontier of the old one.
	snap.StreamStartedAt = time.Unix(200, 0)
	a.revealSessionFor(revealKey(snap, 3), "")
	for _, k := range []string{mainKey, miniKey} {
		if _, ok := a.revealSessions[k]; ok {
			t.Fatalf("old generation frontier %q survived", k)
		}
	}
	if len(a.thinkRevealSessions) != 0 {
		t.Fatal("old generation thinking frontiers survived")
	}
}

func itoa64(v int64) string { return strconv.FormatInt(v, 10) }

// A status/tool line records its first appearance once: redraws and
// remounts return the same instant, history is recorded settled and never
// animates later, and the map prunes old keys instead of growing forever.
func TestLineFirstSeenStability(t *testing.T) {
	a := &App{}
	now := time.Unix(1000, 0)
	first := a.lineFirstSeen("search:m1:0", now, 0, true)
	if !first.Equal(now) {
		t.Fatalf("first seen = %v, want %v", first, now)
	}
	if got := a.lineFirstSeen("search:m1:0", now.Add(time.Minute), 0, true); !got.Equal(first) {
		t.Fatal("redraw/remount must not restart the blur-in")
	}
	// Stagger delay applies only at first sight.
	if got := a.lineFirstSeen("open:m1:1", now, 140*time.Millisecond, true); !got.Equal(now.Add(140 * time.Millisecond)) {
		t.Fatalf("staggered first seen = %v", got)
	}
	// History is settled on sight and stays settled even if later live.
	hist := a.lineFirstSeen("stats:old", now, 0, false)
	if now.Sub(hist) < time.Minute {
		t.Fatal("history line must be recorded long-settled")
	}
	if got := a.lineFirstSeen("stats:old", now.Add(time.Second), 0, true); !got.Equal(hist) {
		t.Fatal("history line must never animate later")
	}
	// Pruning: flooding past the cap drops entries older than two minutes.
	for i := 0; i < 600; i++ {
		a.lineFirstSeen("flood:"+itoa64(int64(i)), now, 0, false)
	}
	a.lineFirstSeen("fresh", now.Add(3*time.Minute), 0, true)
	if _, ok := a.lineRevealSeen["stats:old"]; ok {
		t.Fatal("old first-seen keys must be pruned")
	}
}

func TestRecentStreamEnd(t *testing.T) {
	m := model.Message{ID: "m1"}
	snap := service.Snapshot{StreamEndID: "m1", StreamEndedAt: time.Now()}
	if !recentStreamEnd(snap, m) {
		t.Fatal("just-finished turn should qualify")
	}
	snap.StreamEndedAt = time.Now().Add(-time.Minute)
	if recentStreamEnd(snap, m) {
		t.Fatal("history must not qualify")
	}
	snap.StreamEndedAt = time.Now()
	if recentStreamEnd(snap, model.Message{ID: "other"}) {
		t.Fatal("another turn must not qualify")
	}
}
