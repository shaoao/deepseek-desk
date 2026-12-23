package service

import (
	"strings"
	"testing"

	"deepmac/internal/model"
	"deepmac/internal/transport"
)

func TestToneSendBlockRules(t *testing.T) {
	user := func(raw string) model.Message {
		return model.Message{Role: model.RoleUser, Fragments: []model.Fragment{{Type: model.FragRequest, Content: raw}}}
	}
	first := toneSendBlockLocked(nil, "direct")
	if !strings.Contains(first, "【直言不讳】") || strings.Contains(first, "以下设定替换之前的语气。") {
		t.Fatalf("first block = %q", first)
	}
	list := []model.Message{
		user(model.WithToneBlock(model.ToneBlock("direct", false), "q1")),
		{Role: model.RoleAssistant, Fragments: []model.Fragment{{Type: model.FragResponse, Content: "a1"}}},
	}
	if got := toneSendBlockLocked(list, "direct"); got != "" {
		t.Fatalf("same tone should not re-inject: %q", got)
	}
	sw := toneSendBlockLocked(list, "efficient")
	if !strings.Contains(sw, "以下设定替换之前的语气。") || !strings.Contains(sw, "【高效务实】") {
		t.Fatalf("switch block = %q", sw)
	}
	if got := toneSendBlockLocked(list, ""); got != "" {
		t.Fatalf("default injected: %q", got)
	}
}

func closeStream(t *testing.T, svc *Service, ftr *featureTransport, n int) {
	t.Helper()
	waitFor(t, "stream", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return len(ftr.streams) >= n
	})
	ftr.mu.Lock()
	st := ftr.streams[n-1]
	ftr.mu.Unlock()
	st.ch <- transport.StreamEvent{Kind: transport.EvClose}
	st.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "stream finalized", func() bool { return !svc.Streaming() })
}

func TestSendWithToneInjectsOnlyWhenNeeded(t *testing.T) {
	ft := &fakeTransport{}
	ftr := &featureTransport{fakeTransport: ft}
	svc, _ := newTestService(t, ft)
	svc = New(svc.st, ftr)
	seedSession(svc, "s1")
	svc.PatchSettings(func(s *model.Settings) { s.Tone = "professional" })

	if !svc.SendWithAttachments("第一问", nil) {
		t.Fatal("first send failed")
	}
	waitFor(t, "first stream", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return len(ftr.streams) == 1
	})
	ftr.mu.Lock()
	req1 := ftr.lastReq
	ftr.mu.Unlock()
	if !strings.Contains(req1.Prompt, model.ToneBasePrompt) || !strings.Contains(req1.Prompt, "【专业可靠】") ||
		strings.Contains(req1.Prompt, "以下设定替换之前的语气。") || !strings.HasSuffix(model.StripToneBlocks(req1.Prompt), "第一问") {
		t.Fatalf("first prompt wrong: %q", req1.Prompt)
	}
	msgs := svc.MessagesFor("s1")
	if len(msgs) == 0 || msgs[0].Role != model.RoleUser || !model.HasToneBlock(msgs[0].Text()) || model.StripToneBlocks(msgs[0].Text()) != "第一问" {
		t.Fatalf("local first user message = %+v", msgs)
	}
	closeStream(t, svc, ftr, 1)

	// Same tone on the next turn must reach the server as the plain prompt.
	if !svc.SendWithAttachments("第二问", nil) {
		t.Fatal("second send failed")
	}
	waitFor(t, "second stream", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return len(ftr.streams) == 2
	})
	ftr.mu.Lock()
	req2 := ftr.lastReq
	ftr.mu.Unlock()
	if got := model.StripToneBlocks(req2.Prompt); got != "第二问" || model.HasToneBlock(req2.Prompt) {
		t.Fatalf("same-tone prompt = %q, want plain", req2.Prompt)
	}
	closeStream(t, svc, ftr, 2)

	// Switching mid-conversation carries a replacement note and the new tone.
	svc.PatchSettings(func(s *model.Settings) { s.Tone = "friendly" })
	if !svc.SendWithAttachments("第三问", nil) {
		t.Fatal("third send failed")
	}
	waitFor(t, "third stream", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return len(ftr.streams) == 3
	})
	ftr.mu.Lock()
	req3 := ftr.lastReq
	ftr.mu.Unlock()
	if !strings.Contains(req3.Prompt, "以下设定替换之前的语气。") || !strings.Contains(req3.Prompt, "【亲和友善】") || !strings.HasSuffix(model.StripToneBlocks(req3.Prompt), "第三问") {
		t.Fatalf("switch prompt wrong: %q", req3.Prompt)
	}
	closeStream(t, svc, ftr, 3)

	// Default injects nothing.
	svc.PatchSettings(func(s *model.Settings) { s.Tone = "" })
	if !svc.SendWithAttachments("第四问", nil) {
		t.Fatal("fourth send failed")
	}
	waitFor(t, "fourth stream", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return len(ftr.streams) == 4
	})
	ftr.mu.Lock()
	req4 := ftr.lastReq
	ftr.mu.Unlock()
	if got := model.StripToneBlocks(req4.Prompt); got != "第四问" || model.HasToneBlock(req4.Prompt) {
		t.Fatalf("default prompt = %q", req4.Prompt)
	}
	for _, m := range svc.MessagesFor("s1") {
		if m.Role == model.RoleUser && model.HasToneBlock(m.Text()) && model.StripToneBlocks(m.Text()) == "第四问" {
			t.Fatal("default turn unexpectedly carried a tone block")
		}
	}
	closeStream(t, svc, ftr, 4)
}

func TestEditAndRegenerateKeepToneBlock(t *testing.T) {
	ft := &fakeTransport{}
	ftr := &featureTransport{fakeTransport: ft}
	svc, _ := newTestService(t, ft)
	svc = New(svc.st, ftr)
	svc.PatchSettings(func(s *model.Settings) { s.Tone = "direct"; s.KeepRegenCompare = true })
	raw := model.WithToneBlock(model.ToneBlock("direct", false), "旧问题")
	seedSession(svc, "s1",
		model.Message{ID: "10", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: raw}}},
		model.Message{ID: "11", ParentID: "10", Role: model.RoleAssistant, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragResponse, Content: "旧回答"}}},
	)
	if !svc.EditMessage("s1", "10", "新问题", nil) {
		t.Fatal("edit refused")
	}
	waitFor(t, "edit request", func() bool {
		ftr.mu.Lock()
		defer ftr.mu.Unlock()
		return ftr.edits == 1
	})
	ftr.mu.Lock()
	er := ftr.lastEdit
	ftr.mu.Unlock()
	if !strings.Contains(er.Prompt, "【直言不讳】") || !strings.HasSuffix(model.StripToneBlocks(er.Prompt), "新问题") {
		t.Fatalf("edit lost tone block: %q", er.Prompt)
	}
	if got := model.StripToneBlocks(svc.MessagesFor("s1")[0].Text()); got != "新问题" {
		t.Fatalf("edited visible text = %q", got)
	}
	closeStream(t, svc, ftr, 1)

	// Regenerating a first answer that predates tone injection re-sends the
	// first user message through EditMessage with the selected tone attached.
	svc2, _ := newTestService(t, &fakeTransport{})
	ft2 := &fakeTransport{}
	ftr2 := &featureTransport{fakeTransport: ft2}
	svc2 = New(svc2.st, ftr2)
	svc2.PatchSettings(func(s *model.Settings) { s.Tone = "direct"; s.KeepRegenCompare = true })
	seedSession(svc2, "s2",
		model.Message{ID: "10", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "普通首问"}}},
		model.Message{ID: "11", ParentID: "10", Role: model.RoleAssistant, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragResponse, Content: "旧回答"}}},
	)
	if !svc2.Regenerate("s2", "11") {
		t.Fatal("regenerate refused")
	}
	waitFor(t, "regenerate edit request", func() bool {
		ftr2.mu.Lock()
		defer ftr2.mu.Unlock()
		return ftr2.edits == 1
	})
	ftr2.mu.Lock()
	er2 := ftr2.lastEdit
	regenCalls := len(ftr2.lastRegen.ChildMessageID)
	ftr2.mu.Unlock()
	if regenCalls != 0 {
		t.Fatal("should use EditMessage fallback for first message without tone")
	}
	if !strings.Contains(er2.Prompt, "【直言不讳】") || !strings.HasSuffix(model.StripToneBlocks(er2.Prompt), "普通首问") {
		t.Fatalf("regenerate fallback prompt = %q", er2.Prompt)
	}
	msgs := svc2.MessagesFor("s2")
	if !model.HasToneBlock(msgs[0].Text()) || msgs[1].AltAnswer == nil || msgs[1].AltAnswer.Text() != "旧回答" {
		t.Fatalf("regenerate fallback state wrong: user=%q alt=%v", msgs[0].Text(), msgs[1].AltAnswer)
	}
	closeStream(t, svc2, ftr2, 1)
}
