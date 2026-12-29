package service

import (
	"testing"

	"deepmac/internal/model"
	"deepmac/internal/transport"
)

// Regenerating more than once must keep every earlier answer, oldest first,
// so the action-bar pager can step through the whole history; the history
// must also survive a reload from the local cache.
func TestRegenerateRetainsAllPreviousAnswers(t *testing.T) {
	ft := &fakeTransport{}
	ftr := &featureTransport{fakeTransport: ft}
	svc, _ := newTestService(t, ft)
	svc = New(svc.st, ftr)
	seedSession(svc, "s1",
		model.Message{ID: "10", Role: model.RoleUser, Status: model.StatusOK,
			Fragments: []model.Fragment{{Type: model.FragRequest, Content: "q"}}},
		model.Message{ID: "11", ParentID: "10", Role: model.RoleAssistant, Status: model.StatusOK, Completed: true,
			Fragments: []model.Fragment{{Type: model.FragResponse, Content: "第一版"}}},
	)
	finish := func(n int, text string) {
		t.Helper()
		waitFor(t, "regenerate stream", func() bool {
			ftr.mu.Lock()
			defer ftr.mu.Unlock()
			return len(ftr.streams) >= n
		})
		ftr.mu.Lock()
		st := ftr.streams[n-1]
		ftr.mu.Unlock()
		st.ch <- transport.StreamEvent{Kind: transport.EvFrag, Index: 0, FragTyp: model.FragResponse, Op: "append", Text: text}
		st.ch <- transport.StreamEvent{Kind: transport.EvClose}
		st.ch <- transport.StreamEvent{Kind: transport.EvEnd}
		waitFor(t, "turn finalized", func() bool {
			ms := svc.MessagesFor("s1")
			return len(ms) == 2 && ms[1].Status == model.StatusOK && ms[1].Text() == text
		})
	}

	if !svc.Regenerate("s1", "11") {
		t.Fatal("first regenerate refused")
	}
	m := svc.MessagesFor("s1")[1]
	if len(m.Previous) != 1 || m.Previous[0].Text() != "第一版" {
		t.Fatalf("after first regenerate previous = %d %+v", len(m.Previous), m.Previous)
	}
	finish(1, "第二版")

	if !svc.Regenerate("s1", "11") {
		t.Fatal("second regenerate refused")
	}
	m = svc.MessagesFor("s1")[1]
	if len(m.Previous) != 2 || m.Previous[0].Text() != "第一版" || m.Previous[1].Text() != "第二版" {
		t.Fatalf("after second regenerate previous = %+v", m.Previous)
	}
	if m.Previous[0].ID == m.Previous[1].ID || m.Previous[1].ID == m.ID {
		t.Fatalf("previous snapshots must have distinct ids: v1=%q v2=%q live=%q",
			m.Previous[0].ID, m.Previous[1].ID, m.ID)
	}
	for i, p := range m.Previous {
		if p.AltAnswer != nil || p.Previous != nil {
			t.Fatalf("previous[%d] must not carry nested history", i)
		}
	}
	finish(2, "第三版")

	persisted, err := svc.st.LoadMessages("s1")
	if err != nil || len(persisted) != 2 {
		t.Fatalf("persisted messages = %d err=%v", len(persisted), err)
	}
	p := persisted[1]
	if len(p.Previous) != 2 || p.Previous[0].Text() != "第一版" || p.Previous[1].Text() != "第二版" || p.Text() != "第三版" {
		t.Fatalf("persisted history lost: current=%q previous=%d", p.Text(), len(p.Previous))
	}
}
