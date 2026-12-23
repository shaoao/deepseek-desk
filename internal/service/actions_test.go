package service

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"deepmac/internal/model"
	"deepmac/internal/store"
	"deepmac/internal/transport"
)

type fakeActionsTransport struct {
	*fakeTransport
	mu         sync.Mutex
	regenReq   transport.RegenerateRequest
	regenS     *fakeStream
	editReq    transport.EditRequest
	editS      *fakeStream
	feedback   []string
	shareIDs   []string
	uploadName string
	uploadData []byte
	voices     []transport.VoiceInfo
	voiceCur   string
	setVoice   string
	speakPCM   [][]byte
	speakErr   error
}

func (f *fakeActionsTransport) Regenerate(ctx context.Context, req transport.RegenerateRequest) (transport.Stream, error) {
	f.mu.Lock()
	f.regenReq = req
	s := f.regenS
	f.mu.Unlock()
	if s == nil {
		s = newFakeStream()
	}
	return s, nil
}

func (f *fakeActionsTransport) EditMessage(ctx context.Context, req transport.EditRequest) (transport.Stream, error) {
	f.mu.Lock()
	f.editReq = req
	s := f.editS
	f.mu.Unlock()
	if s == nil {
		s = newFakeStream()
	}
	return s, nil
}

func (f *fakeActionsTransport) SendFeedback(ctx context.Context, sessionID, messageID, feedbackType string) error {
	f.mu.Lock()
	f.feedback = append(f.feedback, feedbackType)
	f.mu.Unlock()
	return nil
}

func (f *fakeActionsTransport) Share(ctx context.Context, sessionID string, messageIDs []string) (string, error) {
	f.mu.Lock()
	f.shareIDs = append([]string(nil), messageIDs...)
	f.mu.Unlock()
	return "abc123", nil
}

func (f *fakeActionsTransport) UploadFile(ctx context.Context, name, mime string, data []byte) (string, error) {
	f.mu.Lock()
	f.uploadName = name
	f.uploadData = append([]byte(nil), data...)
	f.mu.Unlock()
	return "file-1", nil
}

func (f *fakeActionsTransport) TTSVoices(ctx context.Context) ([]transport.VoiceInfo, string, error) {
	return f.voices, f.voiceCur, nil
}

func (f *fakeActionsTransport) SetVoice(ctx context.Context, voiceID string) error {
	f.mu.Lock()
	f.setVoice = voiceID
	f.mu.Unlock()
	return nil
}

func (f *fakeActionsTransport) Speak(ctx context.Context, sessionID, messageID string, onPCM func([]byte) error) error {
	f.mu.Lock()
	f.speakPCM = append(f.speakPCM, []byte(messageID))
	err := f.speakErr
	f.mu.Unlock()
	if err != nil {
		return err
	}
	if onPCM != nil {
		return onPCM([]byte{1, 2})
	}
	return nil
}

func newActionsService(t *testing.T, ft *fakeActionsTransport) (*Service, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	svc := New(st, ft)
	svc.mu.Lock()
	svc.sessions = []model.Session{{ID: "s1", Title: "会话", UpdatedAt: 1000}}
	svc.msgs["s1"] = []model.Message{
		{ID: "u0", Role: model.RoleUser, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "旧问题"}}, CreatedAt: 1},
		{ID: "a0", ParentID: "u0", Role: model.RoleAssistant, Status: model.StatusOK, Fragments: []model.Fragment{{Type: model.FragResponse, Content: "旧回答"}}, CreatedAt: 2},
	}
	svc.current = "s1"
	svc.mu.Unlock()
	return svc, st
}

func TestRegenerateDelegatesAndStreamsIntoPlace(t *testing.T) {
	ft := &fakeActionsTransport{fakeTransport: &fakeTransport{}}
	svc, _ := newActionsService(t, ft)
	if !svc.Regenerate("s1", "a0") {
		t.Fatal("regenerate refused")
	}
	waitFor(t, "regenerate request", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return ft.regenReq.SessionID == "s1"
	})
	ft.mu.Lock()
	req := ft.regenReq
	ft.mu.Unlock()
	if req.ChildMessageID != "a0" {
		t.Fatalf("request = %+v", req)
	}
	snap := svc.Snapshot()
	if !snap.Streaming || snap.Messages[1].Status != model.StatusStream {
		t.Fatalf("snapshot = %+v", snap.Messages)
	}
	svc.Stop()
	waitFor(t, "regenerate finalized", func() bool { return !svc.Streaming() })
}

func TestEditMessageRewritesUserAndSends(t *testing.T) {
	ft := &fakeActionsTransport{fakeTransport: &fakeTransport{}}
	svc, _ := newActionsService(t, ft)
	atts := []OutAttachment{{ID: "f1", Name: "图.png", IsImage: true}}
	if !svc.EditMessage("s1", "u0", "新问题", atts) {
		t.Fatal("edit refused")
	}
	waitFor(t, "edit request", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return ft.editReq.MessageID == "u0"
	})
	ft.mu.Lock()
	req := ft.editReq
	ft.mu.Unlock()
	if model.StripToneBlocks(req.Prompt) != "新问题" || len(req.RefFileIDs) != 1 || req.RefFileIDs[0] != "f1" {
		t.Fatalf("request = %+v", req)
	}
	snap := svc.Snapshot()
	if model.StripToneBlocks(snap.Messages[0].Text()) != "新问题" {
		t.Fatalf("user message = %+v", snap.Messages[0])
	}
	if snap.Messages[1].Status != model.StatusStream {
		t.Fatalf("assistant = %+v", snap.Messages[1])
	}
	svc.Stop()
	waitFor(t, "edit finalized", func() bool { return !svc.Streaming() })
}

func TestFeedbackPersistsToMessage(t *testing.T) {
	ft := &fakeActionsTransport{fakeTransport: &fakeTransport{}}
	svc, _ := newActionsService(t, ft)
	svc.SetFeedback("s1", "a0", model.FeedbackLike)
	waitFor(t, "feedback saved", func() bool {
		list := svc.MessagesFor("s1")
		return len(list) == 2 && list[1].Feedback == model.FeedbackLike
	})
	ft.mu.Lock()
	defer ft.mu.Unlock()
	if len(ft.feedback) != 1 || ft.feedback[0] != model.FeedbackLike {
		t.Fatalf("feedback calls = %v", ft.feedback)
	}
}

func TestShareUploadVoicesAndSpeakDelegate(t *testing.T) {
	ft := &fakeActionsTransport{
		fakeTransport: &fakeTransport{},
		voices:        []transport.VoiceInfo{{ID: "mira", Name: "贝壳", IsDefault: true}},
		voiceCur:      "mira",
	}
	svc, st := newActionsService(t, ft)
	ctx := context.Background()

	id, err := svc.ShareMessage(ctx, "s1", "a0")
	if err != nil || id != "abc123" {
		t.Fatalf("share = %q, %v", id, err)
	}
	ft.mu.Lock()
	if len(ft.shareIDs) != 2 || ft.shareIDs[0] != "u0" || ft.shareIDs[1] != "a0" {
		t.Fatalf("share ids = %v, want paired user+assistant", ft.shareIDs)
	}
	ft.mu.Unlock()
	links, err := st.LoadSharedLinks()
	if err != nil || len(links) != 1 || links[0].ID != "abc123" || links[0].Title != "旧问题" {
		t.Fatalf("recorded share links = %+v, %v", links, err)
	}
	if err := st.DeleteSharedLink("abc123"); err != nil {
		t.Fatal(err)
	}

	fid, err := svc.UploadAttachment(ctx, "a.txt", "text/plain", []byte("hello"))
	if err != nil || fid != "file-1" {
		t.Fatalf("upload = %q, %v", fid, err)
	}
	ft.mu.Lock()
	if ft.uploadName != "a.txt" || string(ft.uploadData) != "hello" {
		t.Fatalf("upload = %q %q", ft.uploadName, ft.uploadData)
	}
	ft.mu.Unlock()

	list, cur, err := svc.Voices(ctx)
	if err != nil || len(list) != 1 || cur != "mira" {
		t.Fatalf("voices = %+v %q %v", list, cur, err)
	}
	if err := svc.SetVoice(ctx, "echo"); err != nil {
		t.Fatal(err)
	}
	ft.mu.Lock()
	if ft.setVoice != "echo" {
		t.Fatalf("set voice = %q", ft.setVoice)
	}
	ft.mu.Unlock()

	var got []byte
	err = svc.Speak(ctx, "s1", "a0", func(b []byte) error {
		got = append(got, b...)
		return nil
	})
	if err != nil || len(got) != 2 {
		t.Fatalf("speak = %v %v", got, err)
	}
	ft.mu.Lock()
	if len(ft.speakPCM) != 1 || string(ft.speakPCM[0]) != "a0" {
		t.Fatalf("speak calls = %v", ft.speakPCM)
	}
	ft.mu.Unlock()
}
