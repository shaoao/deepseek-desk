package transport

import "testing"

func TestEnvelopeErrorVerifyClassification(t *testing.T) {
	cases := []struct {
		name       string
		reply      jsReply
		wantErr    bool
		wantVerify bool
		wantKind   ErrorKind
	}{
		{"ok", jsReply{Status: 200, Code: 0}, false, false, ""},
		{"verify_2xx_zero_code", jsReply{Status: 200, Code: 0, Verify: true}, true, true, ErrVerify},
		{"verify_2xx_biz_code", jsReply{Status: 200, Code: 99, Verify: true}, true, true, ErrVerify},
		{"verify_403", jsReply{Status: 403, Code: 1, Verify: true}, true, true, ErrRateLimit},
		{"verify_429", jsReply{Status: 429, Code: -1, Verify: true}, true, true, ErrRateLimit},
		{"plain_429", jsReply{Status: 429, Code: -1}, true, false, ErrRateLimit},
		{"business_error", jsReply{Status: 200, Code: 99}, true, false, ErrProtocol},
		{"auth_wins", jsReply{Status: 200, Code: 40003, Verify: true}, true, false, ErrAuth},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := envelopeError("complete", tc.reply)
			if tc.wantErr != (err != nil) {
				t.Fatalf("err = %v, wantErr=%v", err, tc.wantErr)
			}
			if err == nil {
				return
			}
			te, ok := err.(*Error)
			if !ok {
				t.Fatalf("error type = %T", err)
			}
			if tc.wantVerify != IsVerify(err) || tc.wantVerify != te.Verify {
				t.Fatalf("verify = %v/%v (IsVerify=%v), want %v", te.Verify, te.Kind, IsVerify(err), tc.wantVerify)
			}
			if tc.wantKind != "" && te.Kind != tc.wantKind {
				t.Fatalf("kind = %q, want %q", te.Kind, tc.wantKind)
			}
		})
	}
}

func TestClassifyStreamErrorVerify(t *testing.T) {
	err := classifyStreamError(jsEvent{T: "error", Status: 200, Code: 0, Verify: true})
	if err == nil || err.Kind != ErrVerify || !err.Verify || !IsVerify(err) {
		t.Fatalf("2xx verify stream error = %+v", err)
	}
	err = classifyStreamError(jsEvent{T: "error", Status: 403, Verify: true})
	if err == nil || !err.Verify || !IsVerify(err) {
		t.Fatalf("403 verify stream error = %+v", err)
	}
	err = classifyStreamError(jsEvent{T: "error", Status: 200, Code: 99})
	if err == nil || err.Kind != ErrProtocol || IsVerify(err) {
		t.Fatalf("plain protocol stream error = %+v", err)
	}
	err = classifyStreamError(jsEvent{T: "error", Status: 0, Net: true})
	if err == nil || IsVerify(err) {
		t.Fatalf("network stream error = %+v", err)
	}
}

func TestNeedsVerifyPrompt(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"explicit_verify", &Error{Kind: ErrVerify, Verify: true}, true},
		{"verify_flag", &Error{Kind: ErrRateLimit, Verify: true}, true},
		{"biz_code_1_protocol", &Error{Kind: ErrProtocol, Code: 1}, true},
		{"continue_biz_code_1", &Error{Kind: ErrProtocol, Op: "continue", Code: 1}, false},
		{"regenerate_biz_code_1", &Error{Kind: ErrProtocol, Op: "regenerate", Code: 1}, false},
		{"edit_biz_code_1", &Error{Kind: ErrProtocol, Op: "edit_message", Code: 1}, false},
		{"pow_challenge_biz_code_1", &Error{Kind: ErrProtocol, Op: "pow_challenge", Code: 1}, false},
		{"biz_code_99_protocol", &Error{Kind: ErrProtocol, Code: 99}, false},
		{"auth_code_40003", &Error{Kind: ErrAuth, Code: 40003}, false},
		{"plain_rate_limit", &Error{Kind: ErrRateLimit, Code: 1, Status: 429}, false},
		{"network", &Error{Kind: ErrNetwork}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NeedsVerifyPrompt(tc.err); got != tc.want {
				t.Fatalf("NeedsVerifyPrompt(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
	if !NeedsVerifyPrompt(envelopeError("complete", jsReply{Status: 200, Code: 1})) {
		t.Fatal("envelope biz code 1 should request verification prompt")
	}
	if !NeedsVerifyPrompt(classifyStreamError(jsEvent{T: "error", Status: 200, Code: 1})) {
		t.Fatal("stream biz code 1 should request verification prompt")
	}
	if NeedsVerifyPrompt(classifyStreamError(jsEvent{T: "error", Status: 200, Code: 2})) {
		t.Fatal("stream biz code 2 must not request verification prompt")
	}
}

func TestEnvelopeErrorKeepsServerMessage(t *testing.T) {
	err := envelopeError("regenerate", jsReply{Status: 400, Code: 1, Msg: "修改/重新生成过于频繁，请稍后重试"})
	te, ok := err.(*Error)
	if !ok {
		t.Fatalf("err = %T %v", err, err)
	}
	if te.Kind != ErrProtocol {
		t.Fatalf("kind = %s", te.Kind)
	}
	if te.ServerMsg != "修改/重新生成过于频繁，请稍后重试" {
		t.Fatalf("server msg = %q", te.ServerMsg)
	}
	if NeedsVerifyPrompt(err) {
		t.Fatal("rate-limit style protocol refusal must not open verification")
	}
	if got := CleanServerMsg("  <b>x</b> "); got != "" {
		t.Fatalf("markup message should be dropped, got %q", got)
	}
	if got := CleanServerMsg("a\nb"); got != "a b" {
		t.Fatalf("control chars not cleaned: %q", got)
	}
}
