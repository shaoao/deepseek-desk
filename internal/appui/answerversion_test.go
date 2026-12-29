package appui

import (
	"testing"

	"deepmac/internal/model"

	"github.com/egoist/mygo/ui"
)

func msgWithText(id, text string) model.Message {
	return model.Message{
		ID: id, Role: model.RoleAssistant, Status: model.StatusOK,
		Fragments: []model.Fragment{{Type: model.FragResponse, Content: text}},
	}
}

func TestAnswerVersionsOrderAndLegacyAlt(t *testing.T) {
	cur := msgWithText("m1", "新回答")
	cur.Previous = []*model.Message{
		ptrMsg(msgWithText("m1:v1", "第一版")),
		ptrMsg(msgWithText("m1:v2", "第二版")),
	}
	vs := answerVersions(cur)
	if len(vs) != 3 || vs[0].Text() != "第一版" || vs[1].Text() != "第二版" || vs[2].Text() != "新回答" {
		t.Fatalf("versions = %d", len(vs))
	}
	legacy := msgWithText("m2", "新回答")
	legacy.AltAnswer = ptrMsg(msgWithText("m2:old", "旧回答"))
	vs2 := answerVersions(legacy)
	if len(vs2) != 2 || vs2[0].Text() != "旧回答" || vs2[1].Text() != "新回答" {
		t.Fatalf("legacy versions = %d", len(vs2))
	}
	single := answerVersions(msgWithText("m3", "只有一条"))
	if len(single) != 1 || single[0].Text() != "只有一条" {
		t.Fatalf("single versions = %d", len(single))
	}
}

func ptrMsg(m model.Message) *model.Message { return &m }

func TestAnswerVersionsChronologicalWhenCurrentIsOlder(t *testing.T) {
	// Server collapsed an older current branch (id "2", created 200) plus a
	// newer sibling (id "3", created 300) into Previous. The list must stay
	// chronological and the default selection must point at the live/current
	// older answer, not silently jump to the newer branch.
	cur := msgWithText("2", "较旧的当前回答")
	cur.CreatedAt = 200
	newer := msgWithText("3", "较新的兄弟回答")
	newer.CreatedAt = 300
	cur.Previous = []*model.Message{ptrMsg(newer)}
	vs := answerVersions(cur)
	if len(vs) != 2 || vs[0].ID != "2" || vs[1].ID != "3" {
		t.Fatalf("chronological order wrong: %q, %q", vs[0].ID, vs[1].ID)
	}
	if idx := answerVersionCurrentIdx(vs, cur.ID); idx != 0 {
		t.Fatalf("current index = %d, want 0", idx)
	}
	app := &App{}
	if got := app.answerVersionSel(cur.ID, len(vs), answerVersionCurrentIdx(vs, cur.ID)); got != 0 {
		t.Fatalf("default selection = %d, want current older answer (0)", got)
	}
}

func TestAnswerVersionPagerSwitchesWithDirection(t *testing.T) {
	p := paletteFor(false)
	app := &App{}
	tt := ui.NewTester(func(c *ui.Context) {
		sel := app.answerVersionSel("m1", 3, 2)
		app.answerPager(c, p, "m1", sel, 3)
	}, 220, 40)
	tt.Frame()
	if !tt.HasText("3 / 3") {
		t.Fatalf("pager counter missing: %v", tt.Texts())
	}
	if app.answerVer["m1"] != 2 {
		t.Fatalf("initial selection = %d, want newest (2)", app.answerVer["m1"])
	}
	if err := tt.Click("上一个回答"); err != nil {
		t.Fatalf("click prev: %v", err)
	}
	tt.Frame()
	if app.answerVer["m1"] != 1 || app.answerSwitchDir("m1") != -1 {
		t.Fatalf("after prev: sel=%d dir=%d", app.answerVer["m1"], app.answerSwitchDir("m1"))
	}
	if !tt.HasText("2 / 3") {
		t.Fatalf("counter after prev = %v", tt.Texts())
	}
	if err := tt.Click("下一个回答"); err != nil {
		t.Fatalf("click next: %v", err)
	}
	tt.Frame()
	if app.answerVer["m1"] != 2 || app.answerSwitchDir("m1") != 1 {
		t.Fatalf("after next: sel=%d dir=%d", app.answerVer["m1"], app.answerSwitchDir("m1"))
	}
	// The newest version's "next" arrow is disabled and must not change state.
	_ = tt.Click("下一个回答")
	tt.Frame()
	if app.answerVer["m1"] != 2 {
		t.Fatalf("disabled next changed selection to %d", app.answerVer["m1"])
	}
	// A new regeneration (history grows) snaps the pager back to the newest.
	app.answerVerTotal["m1"] = 3
	if got := app.answerVersionSel("m1", 4, 3); got != 3 {
		t.Fatalf("after new version selection = %d, want 3", got)
	}
}

func TestVersionFadeIgnoresSessionSwitch(t *testing.T) {
	app := &App{}
	app.verFades = map[string]*versionFade{
		"m": {from: 0, to: 1, phase: 1, token: 7, session: "s1"},
	}
	// The user switched sessions before the fade-out timer fired.
	app.listSession = "s2"
	app.list = ui.ListState{FollowEnd: true}
	app.applyVersionFadeSwap("m", 7)
	if app.verHoldMsg != "" || app.list.HoldTail || !app.list.FollowEnd {
		t.Fatalf("stale fade clobbered new session: hold=%q tail=%v follow=%v",
			app.verHoldMsg, app.list.HoldTail, app.list.FollowEnd)
	}
	if _, ok := app.verFades["m"]; ok {
		t.Fatal("stale fade entry kept")
	}
}

func TestMiniVersionSwitchLeavesMainListAlone(t *testing.T) {
	app := &App{miniMode: true}
	app.list = ui.ListState{FollowEnd: true}
	app.answerVer = map[string]int{"m": 1}
	app.setAnswerVersion("m", 0, -1)
	if app.answerVer["m"] != 0 {
		t.Fatalf("answer selection = %d, want 0", app.answerVer["m"])
	}
	if app.list.HoldTail || !app.list.FollowEnd || app.verHoldMsg != "" {
		t.Fatalf("mini switch touched main list: hold=%q tail=%v follow=%v",
			app.verHoldMsg, app.list.HoldTail, app.list.FollowEnd)
	}
	if len(app.verFades) != 0 {
		t.Fatalf("mini switch scheduled fade: %v", app.verFades)
	}
}
