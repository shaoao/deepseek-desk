package service

import (
	"testing"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/transport"
)

func TestOpenCodeFenceLang(t *testing.T) {
	cases := []struct {
		name string
		text string
		lang string
		open bool
	}{
		{"open python", "看代码：\n```python\nprint(1)\n", "python", true},
		{"closed", "```python\nprint(1)\n```", "", false},
		{"tilde open", "~~~html\n<div>", "html", true},
		{"long fence keeps inner triple as content", "````markdown\n```python\nprint(1)\n````", "", false},
		{"inner triple not closing outer", "````markdown\n```js\nx\n````", "", false},
		{"aliases", "```py\n1", "python", true},
		{"no fence", "普通文字", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lang, open := openCodeFenceLang(tc.text)
			if open != tc.open || lang != tc.lang {
				t.Fatalf("openCodeFenceLang = (%q,%v), want (%q,%v)", lang, open, tc.lang, tc.open)
			}
		})
	}
}

func TestActiveActivityReportsCodeLanguageAndPhase(t *testing.T) {
	ft := &fakeTransport{}
	svc, _ := newTestService(t, ft)
	seedSession(svc, "s1",
		model.Message{ID: "10", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "写个脚本"}}},
		model.Message{ID: "11", ParentID: "10", Role: model.RoleAssistant, Status: model.StatusStream,
			Fragments: []model.Fragment{{Type: model.FragResponse, Content: "这是思路。\n```python\nfor i in range(3):\n"}}},
	)
	svc.mu.Lock()
	svc.active = &activeStream{sessionID: "s1", assistLocalID: "11", running: true, startedAt: time.Now().Add(-2 * time.Second)}
	svc.mu.Unlock()
	svc.changed()
	snap := svc.Snapshot()
	if !snap.Generating || snap.ActiveID != "s1" {
		t.Fatalf("generating=%v active=%q", snap.Generating, snap.ActiveID)
	}
	if snap.ActiveKind != "code" || snap.ActiveLang != "python" {
		t.Fatalf("activity = %q/%q, want code/python", snap.ActiveKind, snap.ActiveLang)
	}
	if d := time.Since(snap.StreamStartedAt); d < time.Second {
		t.Fatalf("stream start time not exposed: %v", d)
	}

	// Thinking phase: only reasoning so far.
	seedSession(svc, "s2",
		model.Message{ID: "20", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "难问题"}}},
		model.Message{ID: "21", ParentID: "20", Role: model.RoleAssistant, Status: model.StatusStream,
			Fragments: []model.Fragment{{Type: model.FragThink, Content: "先梳理一下"}}},
	)
	svc.mu.Lock()
	svc.active = &activeStream{sessionID: "s2", assistLocalID: "21", running: true}
	svc.mu.Unlock()
	svc.changed()
	if snap := svc.Snapshot(); snap.ActiveKind != "thinking" || snap.ActiveKind == "" {
		t.Fatalf("activity = %q, want thinking", snap.ActiveKind)
	}

	// Plain prose.
	seedSession(svc, "s3",
		model.Message{ID: "30", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "你好"}}},
		model.Message{ID: "31", ParentID: "30", Role: model.RoleAssistant, Status: model.StatusStream,
			Fragments: []model.Fragment{{Type: model.FragResponse, Content: "这是回答正文"}}},
	)
	svc.mu.Lock()
	svc.active = &activeStream{sessionID: "s3", assistLocalID: "31", running: true}
	svc.mu.Unlock()
	svc.changed()
	if snap := svc.Snapshot(); snap.ActiveKind != "writing" {
		t.Fatalf("activity = %q, want writing", snap.ActiveKind)
	}
}

func TestRegenerateFailureRestoresPreviousAnswer(t *testing.T) {
	ft := &fakeTransport{}
	ftr := &featureTransport{fakeTransport: ft}
	svc, _ := newTestService(t, ft)
	svc = New(svc.st, ftr)
	seedSession(svc, "s1",
		model.Message{ID: "10", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "hi"}}},
		model.Message{ID: "11", ParentID: "10", Role: model.RoleAssistant, Status: model.StatusOK, Completed: true,
			Fragments: []model.Fragment{{Type: model.FragResponse, Content: "已经生成好的完整回答"}}},
	)
	if !svc.Regenerate("s1", "11") {
		t.Fatal("Regenerate returned false")
	}
	waitFor(t, "regenerate stream", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return len(ftr.streams) == 1
	})
	ftr.mu.Lock()
	stream := ftr.streams[0]
	ftr.mu.Unlock()
	stream.ch <- transport.StreamEvent{Kind: transport.EvError, Err: &transport.Error{
		Kind: transport.ErrProtocol, Op: "regenerate", Status: 400, Code: 1,
		ServerMsg: "修改/重新生成过于频繁，请稍后重试",
	}}
	stream.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "regenerate finalized", func() bool { return !svc.Streaming() })

	m := svc.MessagesFor("s1")[1]
	if m.Text() != "已经生成好的完整回答" {
		t.Fatalf("failed regenerate lost the previous answer: %q", m.Text())
	}
	if m.Status != model.StatusOK || !m.Completed || m.AltAnswer != nil {
		t.Fatalf("restored message = %+v", m)
	}
	if got := svc.Snapshot().Notice; got != "修改/重新生成过于频繁，请稍后重试" {
		t.Fatalf("notice = %q, want server message", got)
	}
}

func TestVerifyRetryResumesContinueAfterCaptcha(t *testing.T) {
	ft := &fakeTransport{}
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
	stream.ch <- transport.StreamEvent{Kind: transport.EvError, Err: &transport.Error{Kind: transport.ErrVerify, Op: "continue", Verify: true}}
	stream.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "continue finalized", func() bool { return !svc.Streaming() })
	if !svc.Snapshot().VerifyRequired {
		t.Fatal("verify refusal should raise VerifyRequired")
	}
	if !svc.RetryAfterVerify() {
		t.Fatal("RetryAfterVerify should resume the refused continue automatically")
	}
	waitFor(t, "resumed continue stream", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return len(ftr.streams) == 2
	})
	ftr.mu.Lock()
	req := ftr.lastContinue
	stream2 := ftr.streams[1]
	ftr.mu.Unlock()
	if req.SessionID != "s1" || req.MessageID != "11" {
		t.Fatalf("resumed continue request = %+v", req)
	}
	if svc.Snapshot().VerifyRequired {
		t.Fatal("verification state not cleared after retry")
	}
	stream2.ch <- transport.StreamEvent{Kind: transport.EvFrag, Index: 0, FragTyp: model.FragResponse, Op: "append", Text: "后半段"}
	stream2.ch <- transport.StreamEvent{Kind: transport.EvFinish, Reason: "stop"}
	stream2.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "resumed continue finalized", func() bool { return !svc.Streaming() })
	got := svc.MessagesFor("s1")[1]
	if got.Text() != "前半段后半段" || !got.Completed {
		t.Fatalf("after auto-resume = %q completed=%v", got.Text(), got.Completed)
	}
}
