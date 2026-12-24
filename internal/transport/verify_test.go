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
