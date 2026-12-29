package service

import (
	"context"
	"strings"
	"testing"

	"deepmac/internal/model"
	"deepmac/internal/transport"
)

func branchMsg(id, parent string, role model.Role, created int64, text string) model.Message {
	m := model.Message{ID: id, ParentID: parent, Role: role, Status: model.StatusOK, CreatedAt: created}
	if text != "" {
		typ := model.FragResponse
		if role == model.RoleUser {
			typ = model.FragRequest
		}
		m.Fragments = []model.Fragment{{Type: typ, Content: text}}
	} else {
		m.Fragments = []model.Fragment{}
	}
	return m
}

func TestCollapseServerBranchesFoldsSiblingAnswersIntoVersions(t *testing.T) {
	list := []model.Message{
		branchMsg("1", "", model.RoleUser, 100, "q"),
		branchMsg("2", "1", model.RoleAssistant, 200, "old"),
		branchMsg("3", "1", model.RoleAssistant, 300, "new"),
	}
	out := collapseServerBranches(list, "3")
	if len(out) != 2 || out[1].ID != "3" {
		t.Fatalf("current=3 collapsed = %+v", out)
	}
	if len(out[1].Previous) != 1 || out[1].Previous[0].ID != "2" || out[1].Previous[0].Text() != "old" {
		t.Fatalf("versions = %+v", out[1].Previous)
	}
	// Without current_message_id the newest sibling is the active one.
	out = collapseServerBranches(list, "")
	if len(out) != 2 || out[1].ID != "3" || len(out[1].Previous) != 1 {
		t.Fatalf("no-current collapsed = %+v", out)
	}
	// Selecting the older sibling makes the newer one its next version.
	out = collapseServerBranches(list, "2")
	if len(out) != 2 || out[1].ID != "2" || len(out[1].Previous) != 1 || out[1].Previous[0].ID != "3" {
		t.Fatalf("current=2 collapsed = %+v", out)
	}
}

func TestCollapseAndTrimDropDeadLocalTail(t *testing.T) {
	stopped := branchMsg("5", "4", model.RoleAssistant, 500, "")
	stopped.Status = model.StatusStopped
	stopped.Error = "已停止生成"
	errA := branchMsg("local-a-2", "local-u-2", model.RoleAssistant, 700, "")
	errA.Status = model.StatusError
	errA.Error = "invalid message id"
	list := []model.Message{
		branchMsg("1", "", model.RoleUser, 100, "q"),
		branchMsg("2", "1", model.RoleAssistant, 200, "old"),
		branchMsg("3", "1", model.RoleAssistant, 300, "new"),
		branchMsg("4", "3", model.RoleUser, 400, "继续优化"),
		stopped,
		branchMsg("local-u-2", "5", model.RoleUser, 600, "hello"),
		errA,
	}
	got := collapseServerBranches(list, "")
	got, parent := trimDeadTail(got)
	if parent != "3" {
		t.Fatalf("parent = %q, want 3", parent)
	}
	if len(got) != 2 || got[0].ID != "1" || got[1].ID != "3" ||
		len(got[1].Previous) != 1 || got[1].Previous[0].ID != "2" {
		t.Fatalf("trimmed = %+v", got)
	}
}

func TestFollowUpParentSkipsEmptyStoppedAssistant(t *testing.T) {
	ft := &fakeTransport{}
	svc, _ := newTestService(t, ft)
	seedSession(svc, "s1",
		branchMsg("1", "", model.RoleUser, 100, "q"),
		branchMsg("2", "1", model.RoleAssistant, 200, "answer"),
		branchMsg("4", "2", model.RoleUser, 300, "继续优化"),
		func() model.Message {
			m := branchMsg("5", "4", model.RoleAssistant, 400, "")
			m.Status = model.StatusStopped
			return m
		}(),
		branchMsg("local-u-2", "5", model.RoleUser, 500, "hello"),
		func() model.Message {
			m := branchMsg("local-a-2", "local-u-2", model.RoleAssistant, 600, "")
			m.Status = model.StatusError
			m.Error = "invalid message id"
			return m
		}(),
	)
	if !svc.Send("follow-up") {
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
	if req.ParentMessageID != "2" {
		t.Fatalf("parent_message_id = %q, want 2", req.ParentMessageID)
	}
	msgs := svc.MessagesFor("s1")
	if len(msgs) != 4 || msgs[2].Role != model.RoleUser || !strings.Contains(msgs[2].Text(), "follow-up") {
		t.Fatalf("messages after send = %d", len(msgs))
	}
	close(fs.ch)
	waitFor(t, "turn finalized", func() bool { return !svc.Streaming() })
}

func TestRefreshHistoryCollapsesBranchesAndPersistsVersions(t *testing.T) {
	ft := &fakeTransport{
		user:     model.User{ID: "u1"},
		sessions: []model.Session{{ID: "s1", Title: "T", UpdatedAt: 1000}},
		history: map[string]transport.History{
			"s1": {
				Session:      model.Session{ID: "s1", Title: "T", UpdatedAt: 1000},
				CurrentMsgID: "3",
				Messages: []model.Message{
					branchMsg("1", "", model.RoleUser, 100, "q"),
					branchMsg("2", "1", model.RoleAssistant, 200, "old"),
					branchMsg("3", "1", model.RoleAssistant, 300, "new"),
				},
			},
		},
	}
	svc, st := newTestService(t, ft)
	svc.mu.Lock()
	svc.current = "s1"
	svc.mu.Unlock()
	svc.RefreshHistory(context.Background(), "s1", false)
	snap := svc.Snapshot()
	if len(snap.Messages) != 2 || snap.Messages[1].ID != "3" || len(snap.Messages[1].Previous) != 1 {
		t.Fatalf("snapshot messages = %+v", snap.Messages)
	}
	if snap.Messages[1].Previous[0].ID != "2" {
		t.Fatalf("previous = %+v", snap.Messages[1].Previous)
	}
	saved, err := st.LoadMessages("s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 2 || len(saved[1].Previous) != 1 || saved[1].Previous[0].Text() != "old" {
		t.Fatalf("persisted = %+v", saved)
	}
	// A second identical refresh must not notify the UI again.
	changes := 0
	svc.SetOnChange(func() { changes++ })
	svc.RefreshHistory(context.Background(), "s1", false)
	if changes != 0 {
		t.Fatalf("identical refresh notified %d times", changes)
	}
}

func TestRegenerateEmptyFailedAnswerRetriesAsSend(t *testing.T) {
	ft := &fakeTransport{}
	ftr := &featureTransport{fakeTransport: ft}
	svc, _ := newTestService(t, ft)
	svc = New(svc.st, ftr)
	dead := branchMsg("2", "1", model.RoleAssistant, 200, "")
	dead.Issue = "服务器繁忙，请稍后重试"
	dead.Completed = true
	dead.FinishReason = "generation_timeout"
	seedSession(svc, "s1",
		branchMsg("1", "", model.RoleUser, 100, "hello"),
		dead,
	)
	if !svc.Regenerate("s1", "2") {
		t.Fatal("regenerate of empty answer refused")
	}
	waitFor(t, "completion started", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return len(ftr.streams) == 1
	})
	ftr.mu.Lock()
	req := ft.lastReq
	regen := ftr.lastRegen
	st := ftr.streams[0]
	ftr.mu.Unlock()
	if regen.SessionID != "" {
		t.Fatalf("regenerate endpoint should not be called: %+v", regen)
	}
	if !strings.Contains(req.Prompt, "hello") {
		t.Fatalf("retry prompt = %q", req.Prompt)
	}
	if req.ParentMessageID != "" {
		t.Fatalf("retry parent = %q, want empty", req.ParentMessageID)
	}
	msgs := svc.MessagesFor("s1")
	if len(msgs) != 2 || msgs[0].Role != model.RoleUser || msgs[1].Status != model.StatusStream {
		t.Fatalf("messages after retry = %+v", msgs)
	}
	close(st.ch)
	waitFor(t, "turn finalized", func() bool { return !svc.Streaming() })
}
