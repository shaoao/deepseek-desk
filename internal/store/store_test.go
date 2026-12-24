package store

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"deepmac/internal/model"

	_ "modernc.org/sqlite"
)

func TestOpenMigratesOldMessagesTableWithMeta(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	// Schema from before messages.meta was added.
	if _, err := db.Exec(`CREATE TABLE messages (
		session_id TEXT NOT NULL,
		id TEXT NOT NULL,
		parent_id TEXT NOT NULL DEFAULT '',
		role TEXT NOT NULL,
		status TEXT NOT NULL,
		fragments TEXT NOT NULL,
		created_at INTEGER NOT NULL DEFAULT 0,
		error TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (session_id, id)
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO messages(session_id, id, parent_id, role, status, fragments, created_at, error)
		VALUES('s1','m1','','user','ok','[{"type":"REQUEST","content":"旧消息"}]',1,'')`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open old db: %v", err)
	}
	defer st.Close()
	msgs, err := st.LoadMessages("s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].Text() != "旧消息" {
		t.Fatalf("migrated messages = %+v", msgs)
	}
	if msgs[0].Feedback != "" || msgs[0].BanEdit {
		t.Fatalf("unexpected meta on old row: %+v", msgs[0])
	}
}

func TestSaveLoadMessageMetaRoundTrip(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	usage := json.RawMessage(`{"title":"本轮消耗","cost":[{"value":"0.1","currency":"CNY"}]}`)
	want := model.Message{
		ID: "a1", ParentID: "u1", Role: model.RoleAssistant, Status: model.StatusOK,
		Fragments:             []model.Fragment{{Type: model.FragResponse, Content: "回答"}},
		CreatedAt:             2,
		Feedback:              model.FeedbackLike,
		BanEdit:               true,
		BanRegenerate:         true,
		AccumulatedTokenUsage: 1234,
		UsageBreakdown:        usage,
		ThinkingEnabled:       true,
		SearchEnabled:         true,
		SearchTriggered:       true,
		FinishReason:          "length",
		Issue:                 "回答达到长度上限",
		IssueKind:             "warning",
	}
	if err := st.SaveMessage("s1", want); err != nil {
		t.Fatal(err)
	}
	got, err := st.LoadMessages("s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("messages = %+v", got)
	}
	g := got[0]
	if g.Feedback != want.Feedback || g.BanEdit != want.BanEdit || g.BanRegenerate != want.BanRegenerate ||
		g.AccumulatedTokenUsage != want.AccumulatedTokenUsage || string(g.UsageBreakdown) != string(usage) ||
		g.ThinkingEnabled != want.ThinkingEnabled || g.SearchEnabled != want.SearchEnabled || g.SearchTriggered != want.SearchTriggered ||
		g.FinishReason != want.FinishReason || g.Issue != want.Issue || g.IssueKind != want.IssueKind {
		t.Fatalf("meta round trip = %+v", g)
	}
	if g.Text() != "回答" {
		t.Fatalf("text = %q", g.Text())
	}
}

func TestSettingsAndMetaPersist(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	set := model.DefaultSettings()
	set.Voice = "echo"
	set.Theme = model.ThemeDark
	if err := st.SaveSettings(set); err != nil {
		t.Fatal(err)
	}
	got := st.LoadSettings()
	if got.Voice != "echo" || got.Theme != model.ThemeDark {
		t.Fatalf("settings = %+v", got)
	}
	if err := st.SetMeta("k", "v"); err != nil {
		t.Fatal(err)
	}
	if v := st.GetMeta("k"); v != "v" {
		t.Fatalf("meta = %q", v)
	}
	if err := st.ClearAll(); err != nil {
		t.Fatal(err)
	}
	if got := st.LoadSettings(); got.Voice != "" || got.Theme != model.ThemeSystem {
		t.Fatalf("settings after clear = %+v", got)
	}
	if v := st.GetMeta("k"); v != "" {
		t.Fatalf("meta after clear = %q", v)
	}
}

func TestUsageLedgerUpsertAndLoad(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	rec := model.UsageRecord{
		MessageID: "m1", SessionID: "s1", Title: "测试对话", Day: "2026-12-22",
		CreatedAt: 1000, Tokens: 1200, CostCNY: 0.0024,
		Details: []model.UsageDetail{{Title: "输出", Quantity: "1,200 tokens", Cost: "0.0024 元"}},
	}
	if err := st.UpsertUsageRecord(rec); err != nil {
		t.Fatal(err)
	}
	// Regenerating the same assistant message updates rather than duplicates.
	rec.Tokens = 1500
	rec.CostCNY = 0.0030
	if err := st.UpsertUsageRecord(rec); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertUsageRecord(model.UsageRecord{
		MessageID: "m2", SessionID: "s1", Title: "另一轮", Day: "2026-12-22",
		CreatedAt: 2000, Tokens: 800, CostCNY: 0.001,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertUsageRecord(model.UsageRecord{
		MessageID: "m3", SessionID: "s2", Title: "昨天", Day: "2026-12-21",
		CreatedAt: 500, Tokens: 500, CostCNY: 0.0005,
	}); err != nil {
		t.Fatal(err)
	}
	days, err := st.LoadUsageDays(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 2 {
		t.Fatalf("days = %+v", days)
	}
	if days[0].Day != "2026-12-22" || days[0].Tokens != 2300 || days[0].Turns != 2 {
		t.Fatalf("today = %+v", days[0])
	}
	if len(days[0].Records) != 2 || days[0].Records[0].MessageID != "m2" {
		t.Fatalf("records = %+v", days[0].Records)
	}
	if days[1].Day != "2026-12-21" || days[1].Tokens != 500 {
		t.Fatalf("yesterday = %+v", days[1])
	}
	if len(days[0].Records[1].Details) != 1 {
		t.Fatalf("details = %+v", days[0].Records[1].Details)
	}
}

func TestGenerationStatsRetentionAndSharedLinks(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now()
	fresh := model.GenerationStat{MessageID: "fresh", SessionID: "s1", CreatedAt: now.AddDate(0, 0, -3).UnixMilli(), Speed: 88.5, Tokens: 900, Elapsed: 10.2}
	stale := model.GenerationStat{MessageID: "stale", CreatedAt: now.AddDate(0, 0, -16).UnixMilli(), Speed: 12, Tokens: 100, Elapsed: 2}
	if err := st.UpsertGenerationStat(fresh); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertGenerationStat(stale); err != nil {
		t.Fatal(err)
	}
	stats, err := st.LoadGenerationStats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 1 || stats["fresh"].Speed != 88.5 || stats["fresh"].Tokens != 900 {
		t.Fatalf("generation stats = %+v, want only the unexpired row", stats)
	}
	if err := st.UpsertSharedLink(model.SharedLink{ID: "abc", Title: "分享标题", CreatedAt: now.UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	links, err := st.LoadSharedLinks()
	if err != nil || len(links) != 1 || links[0].Title != "分享标题" {
		t.Fatalf("shared links = %+v, %v", links, err)
	}
	if err := st.DeleteSharedLink("abc"); err != nil {
		t.Fatal(err)
	}
	links, _ = st.LoadSharedLinks()
	if len(links) != 0 {
		t.Fatalf("shared links after delete = %+v", links)
	}
}

func TestLoadMessagesKeepsInsertionOrderWhenTimestampsInvert(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// Server timestamps can place the assistant a few ms before its user
	// message. Transcript order must follow insertion/tree order, not created_at.
	msgs := []model.Message{
		{ID: "1", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "问"}}, CreatedAt: 2000},
		{ID: "2", ParentID: "1", Role: model.RoleAssistant, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragResponse, Content: "答"}}, CreatedAt: 1000},
	}
	if err := st.ReplaceMessages("s1", msgs); err != nil {
		t.Fatal(err)
	}
	got, err := st.LoadMessages("s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "1" || got[1].ID != "2" {
		t.Fatalf("message order = %+v", got)
	}
}
