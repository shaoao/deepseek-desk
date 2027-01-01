package appui

import (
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
	for _, label := range []string{"输出动画", "模糊前沿", "经典淡入", "关闭"} {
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
