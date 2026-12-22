package service

import (
	"path/filepath"
	"testing"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/store"
)

func TestUsageRecordCoversEveryTurnAndMatchesModalTotals(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	s := New(st, nil)

	user := model.Message{ID: "u1", Role: model.RoleUser, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "你好，解释一下 LRU"}}}
	asst := model.Message{ID: "a1", ParentID: "u1", Role: model.RoleAssistant, Status: model.StatusOK,
		Fragments: []model.Fragment{{Type: model.FragResponse, Content: "LRU 是按最近最少使用淘汰的缓存。"}}, CreatedAt: model.NowMillis()}
	s.msgs["s1"] = []model.Message{user, asst}
	rec := s.usageRecordLocked("s1", &asst)
	if rec == nil {
		t.Fatalf("every assistant turn should produce a usage record")
	}
	in, out := model.TurnTokenCounts(&asst, &user)
	if rec.Tokens != in+out || rec.Tokens <= 0 {
		t.Fatalf("record tokens=%d, want local modal total %d", rec.Tokens, in+out)
	}
	if rec.CostCNY <= 0 || len(rec.Details) == 0 {
		t.Fatalf("local fallback should record cost and details")
	}

	// An interrupted empty answer still gets recorded (at least the input
	// prompt consumption) so no turn is missing from the daily ledger, and it
	// can be upgraded later by server usage from history.
	empty := model.Message{ID: "a2", ParentID: "u1", Role: model.RoleAssistant, Status: model.StatusError}
	rec2 := s.usageRecordLocked("s1", &empty)
	if rec2 == nil || rec2.Tokens <= 0 {
		t.Fatalf("interrupted turn should record input consumption: %+v", rec2)
	}

	// Server breakdown wins and produces the same total the native modal shows.
	srv := model.Message{ID: "a3", ParentID: "u1", Role: model.RoleAssistant, Status: model.StatusOK,
		AccumulatedTokenUsage: 999,
		UsageBreakdown:        []byte(`{"sections":[{"title":"输入","items":[{"quantity":"1,200 tokens","cost":"0.0024 元"}]},{"title":"输出","items":[{"quantity":"345 tokens","cost":"0.00276 元"}]}]}`),
		CreatedAt:             model.NowMillis()}
	rec3 := s.usageRecordLocked("s1", &srv)
	if rec3 == nil || rec3.Tokens != 1545 {
		t.Fatalf("server breakdown total=%v, want 1545", rec3)
	}
	if rec3.CostCNY <= 0 {
		t.Fatalf("server breakdown cost should be parsed")
	}
}

func TestBackfillUsageDoesNotOverwriteAndUpgradesEstimate(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	s := New(st, nil)
	now := time.Now()
	day := now.Format("2006-01-02")
	when := now.UnixMilli() + 1
	est := model.UsageRecord{MessageID: "a1", SessionID: "s1", Title: "t", Day: day, CreatedAt: when, Tokens: 100, CostCNY: 0.1,
		Details: []model.UsageDetail{{Title: "输入（本地估算）", Quantity: "100 tokens", Cost: "0.1 元"}}}
	if err := st.UpsertUsageRecord(est); err != nil {
		t.Fatalf("upsert estimated: %v", err)
	}
	realRec := model.UsageRecord{MessageID: "a1", SessionID: "s1", Title: "t", Day: day, CreatedAt: when, Tokens: 1545, CostCNY: 0.00516,
		Details: []model.UsageDetail{{Title: "输入", Quantity: "1,200 tokens", Cost: "0.0024 元"}, {Title: "输出", Quantity: "345 tokens", Cost: "0.00276 元"}}}
	if err := st.EnsureUsageRecord(realRec); err != nil {
		t.Fatalf("ensure upgrade: %v", err)
	}
	days, err := st.LoadUsageDays(7)
	if err != nil || len(days) != 1 {
		t.Fatalf("load usage days: %v days=%v", err, days)
	}
	if days[0].Tokens != 1545 {
		t.Fatalf("estimated record should be upgraded to server total 1545, got %d", days[0].Tokens)
	}
	// A second, smaller record (e.g. estimated from archived text) must not
	// overwrite the accurate one.
	weak := model.UsageRecord{MessageID: "a1", SessionID: "s1", Title: "t", Day: day, CreatedAt: when, Tokens: 12, CostCNY: 0.001,
		Details: []model.UsageDetail{{Title: "输入（本地估算）", Quantity: "12 tokens", Cost: "0.001 元"}}}
	if err := st.EnsureUsageRecord(weak); err != nil {
		t.Fatalf("ensure weak: %v", err)
	}
	days, _ = st.LoadUsageDays(7)
	if days[0].Tokens != 1545 {
		t.Fatalf("accurate record was overwritten: %d", days[0].Tokens)
	}
	// Live Upsert (finalize) still updates the same message row without
	// creating duplicates.
	realRec.Tokens = 1600
	if err := st.UpsertUsageRecord(realRec); err != nil {
		t.Fatalf("upsert live: %v", err)
	}
	days, _ = st.LoadUsageDays(7)
	if len(days) != 1 || days[0].Tokens != 1600 {
		t.Fatalf("live upsert should replace in place, got %+v", days)
	}
	_ = s
}
