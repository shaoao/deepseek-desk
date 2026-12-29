package service

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/store"
	"deepmac/internal/transport"
)

type fakeStream struct {
	ch       chan transport.StreamEvent
	mu       sync.Mutex
	stopped  bool
	closed   bool
	stopChan chan struct{}
}

func newFakeStream() *fakeStream {
	return &fakeStream{ch: make(chan transport.StreamEvent, 64), stopChan: make(chan struct{}, 1)}
}

func (f *fakeStream) Events() <-chan transport.StreamEvent { return f.ch }
func (f *fakeStream) Stop(ctx context.Context) error {
	f.mu.Lock()
	f.stopped = true
	f.mu.Unlock()
	select {
	case f.stopChan <- struct{}{}:
	default:
	}
	return nil
}
func (f *fakeStream) Close() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
}

type fakeTransport struct {
	mu          sync.Mutex
	user        model.User
	userErr     error
	sessions    []model.Session
	history     map[string]transport.History
	createSess  model.Session
	createCalls int
	lastReq     transport.CompletionRequest
	lastStream  *fakeStream
	completeErr error
	deleted     []string
	currentFail bool
}

func (f *fakeTransport) Name() string   { return "fake" }
func (f *fakeTransport) Attached() bool { return !f.currentFail }
func (f *fakeTransport) CurrentUser(ctx context.Context) (model.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.user, f.userErr
}
func (f *fakeTransport) FetchSessions(ctx context.Context, cursor *model.Cursor, limit int) (transport.SessionPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return transport.SessionPage{Sessions: append([]model.Session(nil), f.sessions...)}, nil
}
func (f *fakeTransport) FetchHistory(ctx context.Context, id string) (transport.History, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if h, ok := f.history[id]; ok {
		return h, nil
	}
	return transport.History{}, &transport.Error{Kind: transport.ErrNetwork, Op: "history"}
}
func (f *fakeTransport) CreateSession(ctx context.Context) (model.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createCalls++
	return f.createSess, nil
}
func (f *fakeTransport) DeleteSession(ctx context.Context, id string) error {
	f.mu.Lock()
	f.deleted = append(f.deleted, id)
	f.mu.Unlock()
	return nil
}
func (f *fakeTransport) RenameSession(ctx context.Context, id, title string) error { return nil }
func (f *fakeTransport) Complete(ctx context.Context, req transport.CompletionRequest) (transport.Stream, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastReq = req
	if f.completeErr != nil {
		return nil, f.completeErr
	}
	f.lastStream = newFakeStream()
	return f.lastStream, nil
}
func (f *fakeTransport) StopStream(ctx context.Context, sessionID, msgID string) error { return nil }
func (f *fakeTransport) Logout(ctx context.Context) error                              { return nil }

func newTestService(t *testing.T, ft *fakeTransport) (*Service, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	svc := New(st, ft)
	return svc, st
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

func TestStartupShowsCacheAndKeepsLoginOnNetworkError(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cached := model.Session{ID: "s1", Title: "缓存会话", UpdatedAt: 1700000000000}
	_ = st.UpsertSessions([]model.Session{cached})
	_ = st.ReplaceMessages("s1", []model.Message{
		{ID: "m1", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "旧问题"}}, CreatedAt: 1},
		{ID: "m2", ParentID: "m1", Role: model.RoleAssistant, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragResponse, Content: "旧回答"}}, CreatedAt: 2},
	})
	ft := &fakeTransport{userErr: &transport.Error{Kind: transport.ErrNetwork, Op: "current_user"}}
	svc := New(st, ft)
	snap := svc.Snapshot()
	if len(snap.Sessions) != 2 || !snap.Sessions[0].Draft || snap.Sessions[1].ID != "s1" {
		t.Fatalf("sessions = %+v", snap.Sessions)
	}
	// Default startup page is the new-chat draft; cached sessions stay in
	// the sidebar until the user opens one.
	if snap.CurrentID != "" || len(snap.Messages) != 0 || !snap.Draft {
		t.Fatalf("default startup should be a new chat: %+v", snap)
	}
	if snap.Auth.Status != model.AuthUnknown {
		t.Fatalf("initial auth = %v", snap.Auth.Status)
	}
	// Offline verification keeps cache and reports offline, never unauthenticated.
	if got := svc.CheckAuth(context.Background()); got != model.AuthOffline {
		t.Fatalf("auth = %v, want offline", got)
	}
	snap = svc.Snapshot()
	if snap.Auth.Status != model.AuthOffline || snap.CurrentID != "" || !snap.Draft {
		t.Fatalf("offline check changed startup page: %+v", snap)
	}
	svc.SelectSession("s1")
	snap = svc.Snapshot()
	if snap.CurrentID != "s1" || len(snap.Messages) != 2 || snap.Messages[1].Text() != "旧回答" {
		t.Fatalf("cached messages not shown: %+v", snap)
	}
	if snap.NoticeKind != "warn" || !strings.Contains(snap.Notice, "本地缓存") {
		t.Fatalf("notice = %q/%q", snap.NoticeKind, snap.Notice)
	}
}

func TestExplicitAuthFailureMarksUnauthenticated(t *testing.T) {
	ft := &fakeTransport{userErr: &transport.Error{Kind: transport.ErrAuth, Op: "current_user", Status: 200, Code: 40003}}
	svc, _ := newTestService(t, ft)
	if got := svc.CheckAuth(context.Background()); got != model.AuthUnauthenticated {
		t.Fatalf("auth = %v", got)
	}
	snap := svc.Snapshot()
	if snap.NoticeKind != "auth" || snap.Auth.Status != model.AuthUnauthenticated {
		t.Fatalf("snapshot = %+v", snap)
	}
	if svc.Send("你好") {
		t.Fatal("send should be blocked while unauthenticated")
	}
}

func TestDraftSendCreatesSessionAndStreams(t *testing.T) {
	ft := &fakeTransport{
		user:       model.User{ID: "u1"},
		createSess: model.Session{ID: "s-new", Title: "新对话", UpdatedAt: 1700000005000},
	}
	svc, st := newTestService(t, ft)
	if got := svc.CheckAuth(context.Background()); got != model.AuthAuthenticated {
		t.Fatalf("auth = %v", got)
	}
	if svc.Snapshot().CurrentID != "" || !svc.Snapshot().Draft {
		t.Fatal("expected draft on empty cache")
	}
	if !svc.Send("用一句话解释递归") {
		t.Fatal("send refused")
	}
	// immediately: optimistic user + assistant placeholder visible in draft
	snap := svc.Snapshot()
	if len(snap.Messages) != 2 || model.StripToneBlocks(snap.Messages[0].Text()) != "用一句话解释递归" || snap.Messages[1].Status != model.StatusStream || !snap.Streaming {
		t.Fatalf("optimistic snapshot = %+v", snap)
	}
	// wait until runSend has created the session and started the stream
	waitFor(t, "completion started", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return ft.lastStream != nil
	})
	ft.mu.Lock()
	req := ft.lastReq
	fs := ft.lastStream
	ft.mu.Unlock()
	if req.SessionID != "s-new" || model.StripToneBlocks(req.Prompt) != "用一句话解释递归" || req.ParentMessageID != "" {
		t.Fatalf("request = %+v", req)
	}
	waitFor(t, "current moved to server session", func() bool { return svc.Current() == "s-new" })

	fs.ch <- transport.StreamEvent{Kind: transport.EvReady, ResponseID: "m-a", RequestID: "m-u"}
	fs.ch <- transport.StreamEvent{Kind: transport.EvMeta, MessageID: "m-a", ParentID: "m-u"}
	fs.ch <- transport.StreamEvent{Kind: transport.EvFrag, Index: 0, FragTyp: "THINK", Op: "set", Text: "先想想"}
	fs.ch <- transport.StreamEvent{Kind: transport.EvFrag, Index: 1, FragTyp: "RESPONSE", Op: "set", Text: "递归是"}
	fs.ch <- transport.StreamEvent{Kind: transport.EvFrag, Index: 1, FragTyp: "RESPONSE", Op: "append", Text: "函数调用自身。"}
	fs.ch <- transport.StreamEvent{Kind: transport.EvTitle, Title: "递归解释"}
	fs.ch <- transport.StreamEvent{Kind: transport.EvClose}
	fs.ch <- transport.StreamEvent{Kind: transport.EvEnd}

	waitFor(t, "turn finalized", func() bool { return !svc.Streaming() })
	snap = svc.Snapshot()
	if snap.CurrentID != "s-new" || len(snap.Messages) != 2 {
		t.Fatalf("final snapshot = %+v", snap)
	}
	if snap.Messages[0].ID != "m-u" || snap.Messages[1].ID != "m-a" {
		t.Fatalf("ids not rekeyed: %+v", snap.Messages)
	}
	a := snap.Messages[1]
	if a.Status != model.StatusOK || a.Thinking() != "先想想" || a.Text() != "递归是函数调用自身。" {
		t.Fatalf("assistant = %+v", a)
	}
	if snap.Sessions[1].ID != "s-new" || snap.Sessions[1].Title != "递归解释" {
		t.Fatalf("session = %+v", snap.Sessions)
	}
	// persisted transcript & session survive reopening the store
	msgs, err := st.LoadMessages("s-new")
	if err != nil || len(msgs) != 2 || msgs[1].Text() != "递归是函数调用自身。" {
		t.Fatalf("persisted msgs = %+v err=%v", msgs, err)
	}
	sess, _ := st.LoadSessions()
	if len(sess) != 1 || sess[0].Title != "递归解释" {
		t.Fatalf("persisted sessions = %+v", sess)
	}
}

func TestFollowUpSendUsesParentAndStopFlow(t *testing.T) {
	ft := &fakeTransport{user: model.User{ID: "u1"}}
	svc, _ := newTestService(t, ft)
	if got := svc.CheckAuth(context.Background()); got != model.AuthAuthenticated {
		t.Fatalf("auth = %v", got)
	}
	// Seed an existing session with one finished turn.
	svc.mu.Lock()
	svc.sessions = []model.Session{{ID: "s1", Title: "已有", UpdatedAt: 1000}}
	svc.msgs["s1"] = []model.Message{
		{ID: "u0", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "问"}}},
		{ID: "a0", ParentID: "u0", Role: model.RoleAssistant, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragResponse, Content: "答"}}},
	}
	svc.current = "s1"
	svc.mu.Unlock()

	if !svc.Send("继续") {
		t.Fatal("send refused")
	}
	waitFor(t, "completion started", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return ft.lastStream != nil
	})
	ft.mu.Lock()
	req := ft.lastReq
	fs := ft.lastStream
	ft.mu.Unlock()
	if req.SessionID != "s1" || req.ParentMessageID != "a0" {
		t.Fatalf("follow-up request = %+v", req)
	}
	fs.ch <- transport.StreamEvent{Kind: transport.EvReady, ResponseID: "a1", RequestID: "u1"}
	fs.ch <- transport.StreamEvent{Kind: transport.EvFrag, Index: 0, FragTyp: "RESPONSE", Op: "set", Text: "部分的回复"}
	waitFor(t, "fragment applied", func() bool {
		list := svc.MessagesFor("s1")
		return len(list) == 4 && list[3].Text() == "部分的回复"
	})
	svc.Stop()
	// Stopping closes the stream through the fake; finalize may also be
	// triggered by the service context cancellation.
	waitFor(t, "stopped finalized", func() bool { return !svc.Streaming() })
	list := svc.MessagesFor("s1")
	if len(list) != 4 {
		t.Fatalf("messages = %+v", list)
	}
	last := list[3]
	if last.Status != model.StatusStopped || last.Error == "" {
		t.Fatalf("stopped message = %+v", last)
	}
	if !fs.stopped {
		t.Fatal("transport Stop was not called")
	}
}

func TestStreamErrorDoesNotLogout(t *testing.T) {
	ft := &fakeTransport{user: model.User{ID: "u1"}}
	svc, _ := newTestService(t, ft)
	svc.CheckAuth(context.Background())
	svc.mu.Lock()
	svc.sessions = []model.Session{{ID: "s1", Title: "x", UpdatedAt: 1}}
	svc.current = "s1"
	svc.mu.Unlock()
	if !svc.Send("hi") {
		t.Fatal("send refused")
	}
	waitFor(t, "completion started", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return ft.lastStream != nil
	})
	ft.mu.Lock()
	fs := ft.lastStream
	ft.mu.Unlock()
	fs.ch <- transport.StreamEvent{Kind: transport.EvError, Err: &transport.Error{Kind: transport.ErrRateLimit, Op: "stream", Status: 429}}
	fs.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "turn finalized", func() bool { return !svc.Streaming() })
	snap := svc.Snapshot()
	if snap.Auth.Status != model.AuthAuthenticated {
		t.Fatalf("auth changed to %v on rate limit", snap.Auth.Status)
	}
	list := svc.MessagesFor("s1")
	if len(list) != 2 || list[1].Status != model.StatusError || !strings.Contains(list[1].Error, "登录状态已保留") {
		t.Fatalf("error message = %+v", list)
	}
}

func TestStreamAuthErrorMarksUnauthenticated(t *testing.T) {
	ft := &fakeTransport{user: model.User{ID: "u1"}}
	svc, _ := newTestService(t, ft)
	svc.CheckAuth(context.Background())
	svc.mu.Lock()
	svc.sessions = []model.Session{{ID: "s1", Title: "x", UpdatedAt: 1}}
	svc.current = "s1"
	svc.mu.Unlock()
	svc.Send("hi")
	waitFor(t, "completion started", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return ft.lastStream != nil
	})
	ft.mu.Lock()
	fs := ft.lastStream
	ft.mu.Unlock()
	fs.ch <- transport.StreamEvent{Kind: transport.EvError, Err: &transport.Error{Kind: transport.ErrAuth, Op: "stream", Code: 40003}}
	fs.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "turn finalized", func() bool { return !svc.Streaming() })
	if svc.Snapshot().Auth.Status != model.AuthUnauthenticated {
		t.Fatalf("auth = %v", svc.Snapshot().Auth.Status)
	}
}

func TestSyncSessionsMergesAndSorts(t *testing.T) {
	ft := &fakeTransport{
		user: model.User{ID: "u1"},
		sessions: []model.Session{
			{ID: "s2", Title: "新", UpdatedAt: 2000},
			{ID: "s1", Title: "置顶", UpdatedAt: 1000, Pinned: true},
		},
	}
	svc, _ := newTestService(t, ft)
	svc.mu.Lock()
	svc.sessions = []model.Session{{ID: "old", Title: "旧缓存", UpdatedAt: 500}}
	svc.mu.Unlock()
	svc.SyncSessions(context.Background())
	snap := svc.Snapshot()
	ids := []string{}
	for _, x := range snap.Sessions[1:] {
		ids = append(ids, x.ID)
	}
	if strings.Join(ids, ",") != "s1,s2,old" {
		t.Fatalf("order = %v", ids)
	}
}

func TestToolFragmentsSurviveStreamAndCache(t *testing.T) {
	ft := &fakeTransport{
		user:       model.User{ID: "u1"},
		createSess: model.Session{ID: "s-tools", Title: "新对话", UpdatedAt: 1700000005000},
	}
	svc, st := newTestService(t, ft)
	if got := svc.CheckAuth(context.Background()); got != model.AuthAuthenticated {
		t.Fatalf("auth = %v", got)
	}
	if !svc.Send("今天北京天气怎么样？") {
		t.Fatal("send refused")
	}
	waitFor(t, "completion started", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return ft.lastStream != nil
	})
	ft.mu.Lock()
	fs := ft.lastStream
	ft.mu.Unlock()
	fs.ch <- transport.StreamEvent{Kind: transport.EvReady, ResponseID: "m-a", RequestID: "m-u"}
	fs.ch <- transport.StreamEvent{Kind: transport.EvMeta, MessageID: "m-a", ParentID: "m-u", Fragments: []model.Fragment{
		{Type: model.FragThink, Content: "先查天气。", ElapsedSecs: 0.4},
		{Type: "TOOL_SEARCH", Status: "WIP", Queries: []model.SearchQuery{{Query: "北京天气"}}},
		{Type: "TOOL_OPEN", Result: &model.SearchResult{URL: "https://e.test/a", Title: "天气页", SiteName: "站点A"}},
		{Type: model.FragResponse, Content: ""},
	}}
	fs.ch <- transport.StreamEvent{Kind: transport.EvFragMeta, Index: 1, Fragment: model.Fragment{
		Type: "TOOL_SEARCH", Status: "FINISHED", Content: "搜索到 9 个网页",
		Results: []model.SearchResult{{URL: "https://e.test/a", Title: "天气页", SiteName: "站点A"}},
	}}
	fs.ch <- transport.StreamEvent{Kind: transport.EvFrag, Index: 3, FragTyp: model.FragResponse, Op: "append", Text: "今天北京晴。参见[reference:0]"}
	fs.ch <- transport.StreamEvent{Kind: transport.EvClose}
	fs.ch <- transport.StreamEvent{Kind: transport.EvEnd}

	waitFor(t, "turn finalized", func() bool { return !svc.Streaming() })
	snap := svc.Snapshot()
	if len(snap.Messages) != 2 {
		t.Fatalf("messages = %+v", snap.Messages)
	}
	a := snap.Messages[1]
	if a.Status != model.StatusOK || len(a.Fragments) != 4 {
		t.Fatalf("assistant = %+v", a)
	}
	if a.Fragments[0].ElapsedSecs != 0.4 || a.Fragments[1].Type != "TOOL_SEARCH" || len(a.Fragments[1].Results) != 1 ||
		a.Fragments[2].Result == nil || a.Fragments[2].Result.Title != "天气页" || a.Fragments[3].Content != "今天北京晴。参见[reference:0]" {
		t.Fatalf("fragments = %+v", a.Fragments)
	}
	// Rich fragments persist in the local cache.
	persisted, err := st.LoadMessages("s-tools")
	if err != nil || len(persisted) != 2 || len(persisted[1].Fragments) != 4 ||
		len(persisted[1].Fragments[1].Results) != 1 || persisted[1].Fragments[2].Result == nil {
		t.Fatalf("persisted = %+v err=%v", persisted, err)
	}
}

func TestFinalizeTurnRecordsLocalUsageLedger(t *testing.T) {
	ft := &fakeTransport{
		user:       model.User{ID: "u1"},
		createSess: model.Session{ID: "s-ledger", Title: "用量账本", UpdatedAt: 1700000005000},
	}
	svc, st := newTestService(t, ft)
	if got := svc.CheckAuth(context.Background()); got != model.AuthAuthenticated {
		t.Fatalf("auth = %v", got)
	}
	if !svc.Send("统计这轮消耗") {
		t.Fatal("send refused")
	}
	waitFor(t, "completion started", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return ft.lastStream != nil
	})
	ft.mu.Lock()
	fs := ft.lastStream
	ft.mu.Unlock()
	usage := `{"title":"本轮消耗额度","cost":[{"label":"total","value":"0.00760236","currency":"CNY"}],"sections":[{"title":"输入","items":[{"title":"输入 · 缓存命中","quantity":"3,968 tokens","cost":"0.00007936 元"},{"title":"输入 · 缓存未命中","quantity":"1,212 tokens","cost":"0.002424 元"}]},{"title":"输出","items":[{"title":"输出","quantity":"637 tokens","cost":"0.005098 元"}]}]}`
	fs.ch <- transport.StreamEvent{Kind: transport.EvReady, ResponseID: "m-a", RequestID: "m-u"}
	fs.ch <- transport.StreamEvent{Kind: transport.EvMeta, MessageID: "m-a", ParentID: "m-u"}
	fs.ch <- transport.StreamEvent{Kind: transport.EvFrag, Index: 0, FragTyp: "RESPONSE", Op: "set", Text: "好的"}
	fs.ch <- transport.StreamEvent{Kind: transport.EvUsage, Usage: []byte(usage)}
	fs.ch <- transport.StreamEvent{Kind: transport.EvTokens, Tokens: 7936}
	fs.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "turn finalized", func() bool { return !svc.Streaming() })
	waitFor(t, "usage ledger written", func() bool {
		days, err := st.LoadUsageDays(5)
		return err == nil && len(days) == 1
	})
	days, err := st.LoadUsageDays(5)
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 1 || days[0].Tokens != 5817 || days[0].Turns != 1 {
		t.Fatalf("days = %+v", days)
	}
	if days[0].CostCNY < 0.007602 || days[0].CostCNY > 0.007603 {
		t.Fatalf("cost = %v", days[0].CostCNY)
	}
	rec := days[0].Records[0]
	if rec.SessionID != "s-ledger" || rec.Title != "用量账本" || len(rec.Details) != 3 {
		t.Fatalf("record = %+v", rec)
	}
}

func TestRefreshHistorySilentWhenUnchanged(t *testing.T) {
	msg := func(id, text string) model.Message {
		return model.Message{
			ID: id, Role: model.RoleAssistant, Status: model.StatusOK,
			Fragments: []model.Fragment{{Type: "RESPONSE", Content: text}},
			CreatedAt: 1700000000000,
		}
	}
	ft := &fakeTransport{
		user: model.User{ID: "u1"},
		sessions: []model.Session{
			{ID: "s1", Title: "标题", UpdatedAt: 1700000000000},
			{ID: "s2", Title: "另一个", UpdatedAt: 1700000000000},
		},
		history: map[string]transport.History{
			"s1": {Session: model.Session{ID: "s1", Title: "标题", UpdatedAt: 1700000000000}, Messages: []model.Message{msg("m1", "你好")}},
			"s2": {Session: model.Session{ID: "s2", Title: "另一个", UpdatedAt: 1700000000000}, Messages: []model.Message{msg("m3", "别处")}},
		},
	}
	svc, _ := newTestService(t, ft)
	if got := svc.CheckAuth(context.Background()); got != model.AuthAuthenticated {
		t.Fatalf("auth = %v", got)
	}
	svc.SyncSessions(context.Background())
	var mu sync.Mutex
	changes := 0
	svc.SetOnChange(func() {
		mu.Lock()
		changes++
		mu.Unlock()
	})
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		n := changes
		changes = 0
		return n
	}
	// Show s1 without SelectSession's own background refresh.
	svc.mu.Lock()
	svc.current = "s1"
	svc.mu.Unlock()
	ctx := context.Background()
	svc.RefreshHistory(ctx, "s1", false)
	snap := svc.Snapshot()
	if len(snap.Messages) != 1 || snap.Messages[0].Fragments[0].Content != "你好" {
		t.Fatalf("messages = %+v", snap.Messages)
	}
	count()

	// The same history again must not notify the UI at all.
	svc.RefreshHistory(ctx, "s1", false)
	time.Sleep(20 * time.Millisecond)
	if n := count(); n != 0 {
		t.Fatalf("identical refresh notified %d times, want 0", n)
	}

	// A real change to the visible transcript notifies once.
	ft.mu.Lock()
	h := ft.history["s1"]
	h.Messages = append(h.Messages, msg("m2", "世界"))
	ft.history["s1"] = h
	ft.mu.Unlock()
	svc.RefreshHistory(ctx, "s1", false)
	if n := count(); n != 1 {
		t.Fatalf("changed refresh notified %d times, want 1", n)
	}
	if got := svc.Snapshot(); len(got.Messages) != 2 || got.Messages[1].Fragments[0].Content != "世界" {
		t.Fatalf("messages after change = %+v", got.Messages)
	}

	// A hidden session's transcript change updates the cache silently.
	ft.mu.Lock()
	h2 := ft.history["s2"]
	h2.Messages = append(h2.Messages, msg("m4", "另一个回答"))
	ft.history["s2"] = h2
	ft.mu.Unlock()
	svc.RefreshHistory(ctx, "s2", false)
	time.Sleep(20 * time.Millisecond)
	if n := count(); n != 0 {
		t.Fatalf("hidden refresh notified %d times, want 0", n)
	}
	svc.mu.RLock()
	hidden := len(svc.msgs["s2"])
	svc.mu.RUnlock()
	if hidden != 2 {
		t.Fatalf("hidden session messages = %d, want 2", hidden)
	}

	// A session title change notifies even when the transcript is hidden.
	ft.mu.Lock()
	h2 = ft.history["s2"]
	h2.Session.Title = "改名后的会话"
	ft.history["s2"] = h2
	ft.mu.Unlock()
	svc.RefreshHistory(ctx, "s2", false)
	if n := count(); n != 1 {
		t.Fatalf("title change notified %d times, want 1", n)
	}
}

func TestFollowUpParentIgnoresReorderedTranscript(t *testing.T) {
	ft := &fakeTransport{user: model.User{ID: "u1"}}
	svc, _ := newTestService(t, ft)
	if got := svc.CheckAuth(context.Background()); got != model.AuthAuthenticated {
		t.Fatalf("auth = %v", got)
	}
	// Simulate a cached transcript loaded in inverted timestamp order: the
	// trailing server id is the USER message. The request must still use the
	// assistant id, otherwise the server returns biz_code 2.
	svc.mu.Lock()
	svc.sessions = []model.Session{{ID: "s1", Title: "已有", UpdatedAt: 1000}}
	svc.msgs["s1"] = []model.Message{
		{ID: "a0", ParentID: "u0", Role: model.RoleAssistant, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragResponse, Content: "答"}}, CreatedAt: 1000},
		{ID: "u0", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "问"}}, CreatedAt: 2000},
	}
	svc.current = "s1"
	svc.mu.Unlock()
	if !svc.Send("继续") {
		t.Fatal("send refused")
	}
	waitFor(t, "completion started", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return ft.lastStream != nil
	})
	ft.mu.Lock()
	req := ft.lastReq
	fs := ft.lastStream
	ft.mu.Unlock()
	if req.ParentMessageID != "a0" {
		t.Fatalf("parent_message_id = %q, want assistant a0", req.ParentMessageID)
	}
	// Drain the fake stream so the test does not leave a goroutine active.
	close(fs.ch)
	waitFor(t, "turn finalized", func() bool { return !svc.Streaming() })
}

func TestStartupPageLastRestoresLastPage(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.UpsertSessions([]model.Session{
		{ID: "s1", Title: "上上次", UpdatedAt: 1700000000000},
		{ID: "s2", Title: "最新", UpdatedAt: 1700000002000},
	})
	_ = st.ReplaceMessages("s1", []model.Message{
		{ID: "m1", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "旧问题"}}, CreatedAt: 1},
		{ID: "m2", ParentID: "m1", Role: model.RoleAssistant, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragResponse, Content: "旧回答"}}, CreatedAt: 2},
	})
	set := model.DefaultSettings()
	set.StartupPage = model.StartupPageLast
	if err := st.SaveSettings(set); err != nil {
		t.Fatal(err)
	}
	_ = st.SetMeta("last_session_id", "s1")
	svc := New(st, &fakeTransport{})
	snap := svc.Snapshot()
	if snap.CurrentID != "s1" || len(snap.Messages) != 2 || snap.Messages[1].Text() != "旧回答" {
		t.Fatalf("last page not restored: id=%q msgs=%d", snap.CurrentID, len(snap.Messages))
	}
	svc.SelectSession("s2")
	if got := st.GetMeta("last_session_id"); got != "s2" {
		t.Fatalf("last_session_id after select = %q", got)
	}
	svc.NewChat()
	if got := st.GetMeta("last_session_id"); got != "" {
		t.Fatalf("last_session_id after new chat = %q", got)
	}
}
