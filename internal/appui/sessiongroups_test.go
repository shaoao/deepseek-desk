package appui

import (
	"testing"
	"time"

	"deepmac/internal/model"
)

func TestGroupSessionsByDate(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 22, 10, 30, 0, 0, loc)
	at := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	list := []model.Session{
		{ID: "", Draft: true, UpdatedAt: at(time.Second)},
		{ID: "today-pin", Title: "置顶", Pinned: true, UpdatedAt: at(2 * time.Hour)},
		{ID: "today", UpdatedAt: at(time.Minute)},
		{ID: "yday", UpdatedAt: at(26 * time.Hour)},
		{ID: "d5", UpdatedAt: at(5 * 24 * time.Hour)},
		{ID: "d7", UpdatedAt: at(7 * 24 * time.Hour)},
		{ID: "d9", UpdatedAt: at(9 * 24 * time.Hour)},
		{ID: "d30", UpdatedAt: at(30 * 24 * time.Hour)},
		{ID: "d40", UpdatedAt: at(40 * 24 * time.Hour)},   // 2026-11-12
		{ID: "d400", UpdatedAt: at(400 * 24 * time.Hour)}, // 2025-11-17
		{ID: "future", UpdatedAt: at(-3 * time.Hour)},
	}
	groups := groupSessions(list, now)
	wantLabels := []string{"置顶", "今天", "昨天", "7 天内", "30 天内", "2026年11月12日", "2025年11月17日"}
	if len(groups) != len(wantLabels) {
		t.Fatalf("groups = %+v", groups)
	}
	for i, g := range groups {
		if g.Label != wantLabels[i] {
			t.Fatalf("group %d label = %q, want %q", i, g.Label, wantLabels[i])
		}
	}
	idsOf := func(g sessionGroup) []string {
		var out []string
		for _, s := range g.Sessions {
			out = append(out, s.ID)
		}
		return out
	}
	if !groups[0].Pinned || len(groups[0].Sessions) != 1 || groups[0].Sessions[0].ID != "today-pin" {
		t.Fatalf("pinned group = %+v", groups[0])
	}
	if got := idsOf(groups[1]); len(got) != 2 || got[0] != "today" || got[1] != "future" {
		t.Fatalf("today order = %v", got)
	}
	if got := idsOf(groups[2]); len(got) != 1 || got[0] != "yday" {
		t.Fatalf("yesterday = %v", got)
	}
	if got := idsOf(groups[3]); len(got) != 2 || got[0] != "d5" || got[1] != "d7" {
		t.Fatalf("7 days = %v", got)
	}
	if got := idsOf(groups[4]); len(got) != 2 || got[0] != "d9" || got[1] != "d30" {
		t.Fatalf("30 days = %v", got)
	}
	if got := idsOf(groups[5]); len(got) != 1 || got[0] != "d40" {
		t.Fatalf("dated = %v", got)
	}
}

func TestGroupSessionsSkipsDraftOnly(t *testing.T) {
	now := time.Now()
	groups := groupSessions([]model.Session{{ID: "", Draft: true, UpdatedAt: now.UnixMilli()}}, now)
	if len(groups) != 0 {
		t.Fatalf("expected no groups, got %+v", groups)
	}
}
