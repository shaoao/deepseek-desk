package service

import (
	"context"
	"strings"
	"sync"
	"testing"

	"deepmac/internal/model"
	"deepmac/internal/transport"
)

type featureTransport struct {
	*fakeTransport
	mu           sync.Mutex
	streams      []*fakeStream
	lastContinue transport.ContinueRequest
	lastRegen    transport.RegenerateRequest
	lastEdit     transport.EditRequest
	edits        int
	continueErr  error
	regenErr     error
}

func (f *featureTransport) Complete(ctx context.Context, req transport.CompletionRequest) (transport.Stream, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastReq = req
	st := newFakeStream()
	f.streams = append(f.streams, st)
	f.lastStream = st
	return st, nil
}

func (f *featureTransport) Continue(ctx context.Context, req transport.ContinueRequest) (transport.Stream, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastContinue = req
	if f.continueErr != nil {
		return nil, f.continueErr
	}
	st := newFakeStream()
	f.streams = append(f.streams, st)
	f.lastStream = st
	return st, nil
}

func (f *featureTransport) Regenerate(ctx context.Context, req transport.RegenerateRequest) (transport.Stream, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastRegen = req
	if f.regenErr != nil {
		return nil, f.regenErr
	}
	st := newFakeStream()
	f.streams = append(f.streams, st)
	f.lastStream = st
	return st, nil
}

func (f *featureTransport) EditMessage(ctx context.Context, req transport.EditRequest) (transport.Stream, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastEdit = req
	f.edits++
	st := newFakeStream()
	f.streams = append(f.streams, st)
	f.lastStream = st
	return st, nil
}

func seedSession(svc *Service, id string, msgs ...model.Message) {
	svc.mu.Lock()
	defer svc.mu.Unlock()
	svc.sessions = []model.Session{{ID: id, Title: "T"}}
	svc.current = id
	svc.msgs[id] = msgs
}

func TestContinueGenerationStreamsIntoStoppedAnswer(t *testing.T) {
	ft := &fakeTransport{}
	ftr := &featureTransport{fakeTransport: ft}
	svc, _ := newTestService(t, ft)
	_ = ftr
	// newTestService registered ft, so rebuild with the feature transport.
	st := svc.st
	ftr2 := &featureTransport{fakeTransport: ft}
	svc = New(st, ftr2)
	seedSession(svc, "s1",
		model.Message{ID: "10", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "hi"}}},
		model.Message{ID: "11", ParentID: "10", Role: model.RoleAssistant, Status: model.StatusStopped, Error: "已停止生成",
			Fragments: []model.Fragment{{Type: model.FragResponse, Content: "前半段"}}},
	)
	if !svc.ContinueGeneration("s1", "11") {
		t.Fatal("ContinueGeneration returned false")
	}
	waitFor(t, "continue request", func() bool {
		ftr2.mu.Lock()
		defer ftr2.mu.Unlock()
		return ftr2.lastContinue.MessageID == "11" && len(ftr2.streams) == 1
	})
	ftr2.mu.Lock()
	stream := ftr2.streams[0]
	req := ftr2.lastContinue
	ftr2.mu.Unlock()
	if req.SessionID != "s1" || req.MessageID != "11" {
		t.Fatalf("continue request = %+v", req)
	}
	// A meta snapshot containing only the old prefix must not wipe the answer,
	// and appended delta tokens must extend it in place.
	stream.ch <- transport.StreamEvent{Kind: transport.EvMeta, MessageID: "11", Fragments: []model.Fragment{{Type: model.FragResponse, Content: "前半段"}}}
	stream.ch <- transport.StreamEvent{Kind: transport.EvFrag, Index: 0, FragTyp: model.FragResponse, Op: "append", Text: "后半段"}
	stream.ch <- transport.StreamEvent{Kind: transport.EvClose}
	stream.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "continued message", func() bool {
		msgs := svc.MessagesFor("s1")
		return len(msgs) == 2 && msgs[1].Status == model.StatusOK && msgs[1].Text() == "前半段后半段"
	})
	if got := svc.MessagesFor("s1")[1]; got.Error != "" {
		t.Fatalf("error not cleared: %q", got.Error)
	}
}

func TestMergeContinueFragmentsKeepsOldTextOnDeltaMeta(t *testing.T) {
	old := []model.Fragment{{Type: model.FragResponse, Content: "old "}}
	// delta snapshot that lacks the old prefix
	got := mergeContinueFragments(old, []model.Fragment{{Type: model.FragResponse, Content: "new"}})
	if fragmentsPlainText(got) != "old new" {
		t.Fatalf("delta merge = %q", fragmentsPlainText(got))
	}
	// full snapshot containing old as prefix replaces cleanly
	got = mergeContinueFragments(old, []model.Fragment{{Type: model.FragResponse, Content: "old new"}})
	if fragmentsPlainText(got) != "old new" {
		t.Fatalf("full merge = %q", fragmentsPlainText(got))
	}
	// unchanged prefix snapshot does not duplicate
	got = mergeContinueFragments(old, []model.Fragment{{Type: model.FragResponse, Content: "old "}})
	if fragmentsPlainText(got) != "old " {
		t.Fatalf("prefix merge = %q", fragmentsPlainText(got))
	}
}

func TestSendWhileStreamingPreemptsAndKeepsOldAnswerContinuable(t *testing.T) {
	ft := &fakeTransport{}
	ftr := &featureTransport{fakeTransport: ft}
	svc, _ := newTestService(t, ft)
	svc = New(svc.st, ftr)
	seedSession(svc, "s1",
		model.Message{ID: "10", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "q1"}}},
	)
	if !svc.SendWithAttachments("first", nil) {
		t.Fatal("first send failed")
	}
	waitFor(t, "first stream", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return len(ftr.streams) == 1
	})
	ftr.mu.Lock()
	s1 := ftr.streams[0]
	ftr.mu.Unlock()
	// Simulate the server assigning ids and streaming partial content.
	s1.ch <- transport.StreamEvent{Kind: transport.EvReady, ResponseID: "200", RequestID: "100"}
	s1.ch <- transport.StreamEvent{Kind: transport.EvFrag, Index: 0, FragTyp: model.FragResponse, Op: "append", Text: "partial"}
	waitFor(t, "assistant server id", func() bool {
		msgs := svc.MessagesFor("s1")
		return len(msgs) >= 3 && msgs[2].ID == "200"
	})
	// Sending a follow-up while the first answer is still streaming must work.
	if !svc.SendWithAttachments("second", nil) {
		t.Fatal("send while streaming was rejected")
	}
	waitFor(t, "second stream", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return len(ftr.streams) == 2
	})
	ftr.mu.Lock()
	lastReq := ftr.lastReq
	ftr.mu.Unlock()
	if !lastReq.Preempt {
		t.Fatal("second completion did not set preempt=true")
	}
	waitFor(t, "old answer stopped", func() bool {
		for _, m := range svc.MessagesFor("s1") {
			if m.ID == "200" && m.Status == model.StatusStopped && m.Text() == "partial" {
				return true
			}
		}
		return false
	})
	s1.mu.Lock()
	stopped := s1.stopped
	s1.mu.Unlock()
	if !stopped {
		t.Fatal("in-flight stream was not asked to stop")
	}
	msgs := svc.MessagesFor("s1")
	if len(msgs) != 5 {
		t.Fatalf("expected 5 messages after preempt, got %d", len(msgs))
	}
	// The interrupted answer still carries its server id, so the UI shows 继续生成.
	if old := msgs[2]; old.ID != "200" || old.Status != model.StatusStopped {
		t.Fatalf("old answer = id:%s status:%s", old.ID, old.Status)
	}
}

func TestRegenerateKeepsOldAnswerForCompare(t *testing.T) {
	ft := &fakeTransport{}
	ftr := &featureTransport{fakeTransport: ft}
	svc, _ := newTestService(t, ft)
	svc = New(svc.st, ftr)
	svc.PatchSettings(func(s *model.Settings) { s.KeepRegenCompare = true })
	seedSession(svc, "s1",
		model.Message{ID: "10", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "q"}}},
		model.Message{ID: "11", ParentID: "10", Role: model.RoleAssistant, Status: model.StatusOK,
			Fragments: []model.Fragment{{Type: model.FragResponse, Content: "旧回答"}}},
	)
	if !svc.Regenerate("s1", "11") {
		t.Fatal("Regenerate returned false")
	}
	waitFor(t, "regenerate stream", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return len(ftr.streams) == 1
	})
	msgs := svc.MessagesFor("s1")
	m := msgs[1]
	if m.AltAnswer == nil || m.AltAnswer.Text() != "旧回答" {
		t.Fatalf("old answer not preserved: %+v", m.AltAnswer)
	}
	if len(m.Fragments) != 0 || m.Status != model.StatusStream {
		t.Fatalf("new answer not reset for streaming: frags=%d status=%s", len(m.Fragments), m.Status)
	}
	// Complete the new answer and ensure both survive for switching/side-by-side.
	ftr.mu.Lock()
	st := ftr.streams[0]
	ftr.mu.Unlock()
	st.ch <- transport.StreamEvent{Kind: transport.EvFrag, Index: 0, FragTyp: model.FragResponse, Op: "append", Text: "新回答"}
	st.ch <- transport.StreamEvent{Kind: transport.EvClose}
	st.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "new answer complete", func() bool {
		ms := svc.MessagesFor("s1")
		return len(ms) == 2 && ms[1].Status == model.StatusOK && ms[1].Text() == "新回答"
	})
	final := svc.MessagesFor("s1")[1]
	if final.AltAnswer == nil || final.AltAnswer.Text() != "旧回答" || final.Text() != "新回答" {
		t.Fatalf("comparison answers = new:%q old:%+v", final.Text(), final.AltAnswer)
	}
	// The comparison snapshot must survive a reload from the local cache.
	persisted, err := svc.st.LoadMessages("s1")
	if err != nil || len(persisted) != 2 || persisted[1].AltAnswer == nil || persisted[1].AltAnswer.Text() != "旧回答" {
		t.Fatalf("persisted alt answer = %+v err=%v", persisted, err)
	}
	if final.AltAnswer.AltAnswer != nil {
		t.Fatal("nested alt answer should not be retained")
	}
}

func TestIncompleteStreamKeepsServerIssueAndContinueClearsIt(t *testing.T) {
	ft := &fakeTransport{
		user:       model.User{ID: "u1"},
		createSess: model.Session{ID: "s-inc", Title: "新对话", UpdatedAt: 1700000005000},
	}
	ftr := &featureTransport{fakeTransport: ft}
	svc, _ := newTestService(t, ft)
	svc = New(svc.st, ftr)
	if !svc.Send("写一段动画代码") {
		t.Fatal("send refused")
	}
	waitFor(t, "completion started", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return ftr.lastStream != nil
	})
	ftr.mu.Lock()
	stream := ftr.lastStream
	ftr.mu.Unlock()
	stream.ch <- transport.StreamEvent{Kind: transport.EvReady, ResponseID: "a1", RequestID: "u1"}
	stream.ch <- transport.StreamEvent{Kind: transport.EvMeta, MessageID: "a1", ParentID: "u1", Fragments: []model.Fragment{{Type: model.FragResponse, Content: "```js\nMath.max(0, 0"}}}
	stream.ch <- transport.StreamEvent{Kind: transport.EvHint, Content: "服务器繁忙，请稍后再试", HintType: "warning", Reason: "insufficient_system_resource"}
	stream.ch <- transport.StreamEvent{Kind: transport.EvFinish, Reason: "insufficient_system_resource"}
	stream.ch <- transport.StreamEvent{Kind: transport.EvClose}
	stream.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "incomplete answer finalized", func() bool {
		msgs := svc.MessagesFor("s-inc")
		return len(msgs) == 2 && msgs[1].Status == model.StatusOK && msgs[1].Issue != ""
	})
	m := svc.MessagesFor("s-inc")[1]
	if m.Issue != "服务器繁忙，请稍后再试" || m.IssueKind != "warning" || m.FinishReason != "insufficient_system_resource" || !m.NeedsContinue() {
		t.Fatalf("incomplete message = %+v", m)
	}
	if svc.Snapshot().Notice != "" {
		t.Fatalf("warning hint should stay inline, not as a toast: %q", svc.Snapshot().Notice)
	}
	if !svc.ContinueGeneration("s-inc", m.ID) {
		t.Fatal("continue refused")
	}
	waitFor(t, "continue stream", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return len(ftr.streams) == 2
	})
	ftr.mu.Lock()
	stream2 := ftr.streams[1]
	ftr.mu.Unlock()
	stream2.ch <- transport.StreamEvent{Kind: transport.EvFrag, Index: 0, FragTyp: model.FragResponse, Op: "append", Text: ");\n```"}
	stream2.ch <- transport.StreamEvent{Kind: transport.EvFinish, Reason: "stop"}
	stream2.ch <- transport.StreamEvent{Kind: transport.EvClose}
	stream2.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "continued answer finalized", func() bool {
		msgs := svc.MessagesFor("s-inc")
		return len(msgs) == 2 && msgs[1].Status == model.StatusOK && !svc.Streaming() && msgs[1].Issue == ""
	})
	got := svc.MessagesFor("s-inc")[1]
	if got.NeedsContinue() || got.FinishReason != "" {
		t.Fatalf("continued message still incomplete: %+v", got)
	}
	if !strings.Contains(got.Text(), "Math.max(0, 0);") {
		t.Fatalf("continued text = %q", got.Text())
	}
}

func TestContinueRefusalShowsCannotContinueWithoutVerifyLoop(t *testing.T) {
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
	stream.ch <- transport.StreamEvent{Kind: transport.EvError, Err: &transport.Error{Kind: transport.ErrProtocol, Op: "continue", Status: 200, Code: 1}}
	stream.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "continue refusal reconciled", func() bool {
		msgs := svc.MessagesFor("s1")
		return len(msgs) == 2 && msgs[1].IssueKind == "cannot_continue" && !svc.Streaming()
	})

	snap := svc.Snapshot()
	if snap.VerifyRequired || snap.NoticeKind == "verify" || strings.Contains(snap.Notice, "安全验证") {
		t.Fatalf("continue refusal must not raise the verification prompt: %+v", snap)
	}
	msgs := svc.MessagesFor("s1")
	m := msgs[1]
	if m.Status != model.StatusError || m.IssueKind != "cannot_continue" {
		t.Fatalf("continue refusal message = status:%s issueKind:%s err:%q issue:%q", m.Status, m.IssueKind, m.Error, m.Issue)
	}
	if !strings.Contains(m.Issue, "无法继续生成") || m.Issue != m.Error {
		t.Fatalf("issue/error text = issue:%q error:%q", m.Issue, m.Error)
	}
	if !m.NeedsContinue() {
		t.Fatal("refused answer should still render the problem banner")
	}
	// The banner swaps to 重新生成 based on IssueKind; a fresh continue clears it.
	if !svc.ContinueGeneration("s1", "11") {
		t.Fatal("second ContinueGeneration returned false")
	}
	waitFor(t, "second continue stream", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return len(ftr.streams) == 2
	})
	msgs = svc.MessagesFor("s1")
	if msgs[1].IssueKind != "" || msgs[1].Status != model.StatusStream {
		t.Fatalf("retry did not clear the refusal: %+v", msgs[1])
	}
}
