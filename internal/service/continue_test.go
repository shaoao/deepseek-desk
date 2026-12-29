package service

import (
	"strings"
	"testing"

	"deepmac/internal/model"
	"deepmac/internal/store"
	"deepmac/internal/transport"
)

func TestContinueRejectionHealsStalePartialFromServer(t *testing.T) {
	full := model.Message{
		ID: "2", ParentID: "1", Role: model.RoleAssistant, Status: model.StatusOK, Completed: true,
		Fragments: []model.Fragment{
			{Type: model.FragThink, Content: "完整的思考内容"},
			{Type: model.FragResponse, Content: "完整的回答正文"},
		},
	}
	ft := &fakeTransport{
		user: model.User{ID: "u1"},
		history: map[string]transport.History{
			"s1": {
				Session:      model.Session{ID: "s1", Title: "T"},
				CurrentMsgID: "2",
				Messages: []model.Message{
					{ID: "1", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "q"}}},
					full,
				},
			},
		},
	}
	ftr := &featureTransport{fakeTransport: ft}
	st, err := store.Open(t.TempDir() + "/cache.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	svc := New(st, ftr)
	seedSession(svc, "s1",
		model.Message{ID: "1", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "q"}}},
		model.Message{ID: "2", ParentID: "1", Role: model.RoleAssistant, Status: model.StatusStopped, Error: "已停止生成",
			Fragments: []model.Fragment{{Type: model.FragThink, Content: "不完整的思考"}}},
	)
	if !svc.ContinueGeneration("s1", "2") {
		t.Fatal("ContinueGeneration returned false")
	}
	waitFor(t, "continue stream", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return len(ftr.streams) == 1
	})
	ftr.mu.Lock()
	stream := ftr.streams[0]
	ftr.mu.Unlock()
	// The server reports the message already finished because our cached copy
	// was stale: continue is refused with "invalid message status".
	stream.ch <- transport.StreamEvent{Kind: transport.EvError, Err: &transport.Error{
		Kind: transport.ErrProtocol, Op: "continue", Status: 200, Code: 1, ServerMsg: "invalid message status",
	}}
	stream.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "healed answer", func() bool {
		msgs := svc.MessagesFor("s1")
		return len(msgs) == 2 && msgs[1].Status == model.StatusOK && msgs[1].Completed &&
			strings.Contains(msgs[1].Text(), "完整的回答正文") && msgs[1].IssueKind == "" && msgs[1].Error == ""
	})
	m := svc.MessagesFor("s1")[1]
	if m.NeedsContinue() {
		t.Fatalf("healed answer still needs continue: %+v", m)
	}
	if strings.Contains(m.Text(), "invalid message status") {
		t.Fatalf("protocol error leaked into answer: %q", m.Text())
	}
}

func TestOpeningSessionHealsStalePartialAnswer(t *testing.T) {
	full := model.Message{
		ID: "2", ParentID: "1", Role: model.RoleAssistant, Status: model.StatusOK, Completed: true,
		Fragments: []model.Fragment{
			{Type: model.FragThink, Content: "思考"},
			{Type: model.FragResponse, Content: "已经生成完的正文"},
		},
	}
	ft := &fakeTransport{
		user: model.User{ID: "u1"},
		history: map[string]transport.History{
			"s1": {Session: model.Session{ID: "s1", Title: "T"}, CurrentMsgID: "2", Messages: []model.Message{
				{ID: "1", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "q"}}},
				full,
			}},
		},
	}
	st, err := store.Open(t.TempDir() + "/cache.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.UpsertSessions([]model.Session{{ID: "s1", Title: "T", UpdatedAt: 100}}); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceMessages("s1", []model.Message{
		{ID: "1", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "q"}}},
		{ID: "2", ParentID: "1", Role: model.RoleAssistant, Status: model.StatusError,
			Error: "invalid message status", Issue: "invalid message status", IssueKind: "cannot_continue",
			Fragments: []model.Fragment{{Type: model.FragThink, Content: "思考"}}},
	}); err != nil {
		t.Fatal(err)
	}
	svc := New(st, ft)
	// New() auto-opens the newest cached session; make s1 an explicit switch
	// so the cached-transcript healing path runs.
	svc.mu.Lock()
	svc.current = ""
	delete(svc.msgs, "s1")
	svc.mu.Unlock()
	svc.SelectSession("s1")
	waitFor(t, "cached partial healed on open", func() bool {
		msgs := svc.MessagesFor("s1")
		return len(msgs) == 2 && msgs[1].Status == model.StatusOK && msgs[1].Error == "" &&
			msgs[1].IssueKind == "" && msgs[1].Completed && strings.Contains(msgs[1].Text(), "已经生成完的正文")
	})
}

func TestContinueRejectionWithoutServerCopyShowsRegenerateBanner(t *testing.T) {
	ft := &fakeTransport{user: model.User{ID: "u1"}}
	ftr := &featureTransport{fakeTransport: ft}
	svc, _ := newTestService(t, ft)
	svc = New(svc.st, ftr)
	seedSession(svc, "s1",
		model.Message{ID: "10", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "hi"}}},
		model.Message{ID: "11", ParentID: "10", Role: model.RoleAssistant, Status: model.StatusStopped, Error: "已停止生成",
			Fragments: []model.Fragment{{Type: model.FragResponse, Content: "前半段"}}},
	)
	if !svc.ContinueGeneration("s1", "11") {
		t.Fatal("ContinueGeneration returned false")
	}
	waitFor(t, "continue stream", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return len(ftr.streams) == 1
	})
	ftr.mu.Lock()
	stream := ftr.streams[0]
	ftr.mu.Unlock()
	stream.ch <- transport.StreamEvent{Kind: transport.EvError, Err: &transport.Error{
		Kind: transport.ErrProtocol, Op: "continue", Status: 200, Code: 1, ServerMsg: "invalid message status",
	}}
	stream.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "cannot-continue banner", func() bool {
		msgs := svc.MessagesFor("s1")
		return len(msgs) == 2 && msgs[1].IssueKind == "cannot_continue" && !svc.Streaming()
	})
	m := svc.MessagesFor("s1")[1]
	if m.Status != model.StatusError || !strings.Contains(m.Issue, "无法继续生成") {
		t.Fatalf("refusal banner = status:%s issue:%q err:%q", m.Status, m.Issue, m.Error)
	}
	if !strings.Contains(m.Text(), "前半段") {
		t.Fatalf("previous text lost on refused continue: %q", m.Text())
	}
}
