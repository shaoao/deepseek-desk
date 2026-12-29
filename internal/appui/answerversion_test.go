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

func TestAnswerVersionPagerSwitchesWithDirection(t *testing.T) {
	p := paletteFor(false)
	app := &App{}
	tt := ui.NewTester(func(c *ui.Context) {
		sel := app.answerVersionSel("m1", 3)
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
	if got := app.answerVersionSel("m1", 4); got != 3 {
		t.Fatalf("after new version selection = %d, want 3", got)
	}
}
