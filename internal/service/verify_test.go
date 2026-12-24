package service

import (
	"context"
	"strings"
	"testing"

	"deepmac/internal/model"
	"deepmac/internal/transport"
)

func TestErrTextAndSanitizeVerify(t *testing.T) {
	verify := &transport.Error{Kind: transport.ErrVerify, Op: "stream", Status: 403, Verify: true}
	if got := errText(verify); !strings.Contains(got, "安全验证") || !strings.Contains(got, "验证码") {
		t.Fatalf("errText(verify) = %q", got)
	}
	marked := &transport.Error{Kind: transport.ErrRateLimit, Op: "stream", Status: 429, Verify: true}
	if got := errText(marked); !strings.Contains(got, "安全验证") {
		t.Fatalf("errText(rate+verify) = %q", got)
	}
	plain := &transport.Error{Kind: transport.ErrRateLimit, Op: "stream", Status: 429}
	if got := errText(plain); strings.Contains(got, "安全验证") {
		t.Fatalf("plain rate limit must not mention verification: %q", got)
	}
	if got := sanitizeErr(verify); got != "需要安全验证" {
		t.Fatalf("sanitizeErr(verify) = %q", got)
	}
	if got := sanitizeErr(marked); got != "需要安全验证" {
		t.Fatalf("sanitizeErr(rate+verify) = %q", got)
	}
	if !transport.IsVerify(verify) || transport.IsVerify(plain) {
		t.Fatal("IsVerify mismatch")
	}
}

func TestClearVerifyAndClearNotice(t *testing.T) {
	svc, _ := newTestService(t, &fakeTransport{})
	svc.mu.Lock()
	svc.verifyRequired = true
	svc.notice = "需要验证"
	svc.noticeKind = "verify"
	svc.mu.Unlock()
	if snap := svc.Snapshot(); !snap.VerifyRequired || snap.NoticeKind != "verify" {
		t.Fatalf("snapshot = %+v", snap)
	}
	svc.ClearVerify()
	snap := svc.Snapshot()
	if snap.VerifyRequired || snap.Notice != "" || snap.NoticeKind != "" {
		t.Fatalf("after ClearVerify: %+v", snap)
	}

	svc.mu.Lock()
	svc.verifyRequired = true
	svc.notice = "需要验证"
	svc.noticeKind = "verify"
	svc.mu.Unlock()
	svc.ClearNotice()
	snap = svc.Snapshot()
	if snap.VerifyRequired || snap.Notice != "" || snap.NoticeKind != "" {
		t.Fatalf("after ClearNotice: %+v", snap)
	}
}

func TestStreamVerifyErrorShowsVerifyNotice(t *testing.T) {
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
	fs.ch <- transport.StreamEvent{Kind: transport.EvError, Err: &transport.Error{
		Kind: transport.ErrVerify, Op: "stream", Status: 403, Verify: true,
	}}
	fs.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "turn finalized", func() bool { return !svc.Streaming() })
	snap := svc.Snapshot()
	if !snap.VerifyRequired || snap.NoticeKind != "verify" {
		t.Fatalf("verify notice not set: %+v", snap)
	}
	if snap.Auth.Status == model.AuthUnauthenticated {
		t.Fatal("verification must not log the user out")
	}
	list := svc.MessagesFor("s1")
	if len(list) != 2 || !strings.Contains(list[1].Error, "安全验证") {
		t.Fatalf("assistant error text = %+v", list)
	}
	// Sending again clears the pending flag so a fresh refusal can raise it.
	if !svc.Send("retry") {
		t.Fatal("retry refused")
	}
	if svc.Snapshot().VerifyRequired {
		t.Fatal("VerifyRequired should reset on a new send")
	}
}

func TestBizCode1TriggersVerifyPrompt(t *testing.T) {
	biz := &transport.Error{Kind: transport.ErrProtocol, Op: "complete", Status: 200, Code: 1}
	got := errText(biz)
	if !strings.Contains(got, "业务码 1") || !strings.Contains(got, "安全验证") || !strings.Contains(got, "验证码") {
		t.Fatalf("errText(biz code 1) = %q", got)
	}
	if !transport.NeedsVerifyPrompt(biz) || transport.IsVerify(biz) {
		t.Fatal("biz code 1 should need verify prompt without being classified as ErrVerify")
	}

	// 1) Stream error with biz code 1 raises the verification notice.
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
	fs.ch <- transport.StreamEvent{Kind: transport.EvError, Err: biz}
	fs.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "turn finalized", func() bool { return !svc.Streaming() })
	snap := svc.Snapshot()
	if !snap.VerifyRequired || snap.NoticeKind != "verify" || !strings.Contains(snap.Notice, "业务码 1") {
		t.Fatalf("biz code 1 stream verify notice = %+v", snap)
	}
	if snap.Auth.Status == model.AuthUnauthenticated {
		t.Fatal("biz code 1 must not clear login")
	}

	// 2) Synchronous Complete failure (no stream) also raises the notice.
	ft2 := &fakeTransport{user: model.User{ID: "u1"}, completeErr: biz}
	svc2, _ := newTestService(t, ft2)
	svc2.CheckAuth(context.Background())
	svc2.mu.Lock()
	svc2.sessions = []model.Session{{ID: "s1", Title: "x", UpdatedAt: 1}}
	svc2.current = "s1"
	svc2.mu.Unlock()
	if !svc2.Send("hi") {
		t.Fatal("send refused")
	}
	waitFor(t, "sync turn finalized", func() bool { return !svc2.Streaming() })
	snap2 := svc2.Snapshot()
	if !snap2.VerifyRequired || snap2.NoticeKind != "verify" {
		t.Fatalf("sync complete biz code 1 verify notice = %+v", snap2)
	}
	list := svc2.MessagesFor("s1")
	if len(list) != 2 || !strings.Contains(list[1].Error, "业务码 1") {
		t.Fatalf("sync error text = %+v", list)
	}
}
