package transport

import (
	"context"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestBridgeHelperFetchesOnlyTTSTicket(t *testing.T) {
	// Read-aloud audio now flows over a native Go WebSocket; the page helper
	// only returns a short-lived ticket, so the JSC heap never accumulates
	// PCM/base64 frame queues while reading long answers.
	for _, want := range []string{"dm.ttsTicket", "/api/v0/auth/ticket", "scope: \"tts\""} {
		if !strings.Contains(bridgeHelperJS, want) {
			t.Fatalf("bridge helper missing %q", want)
		}
	}
	for _, banned := range []string{"new WebSocket", "ttsPoll", "ttsStart"} {
		if strings.Contains(bridgeHelperJS, banned) {
			t.Fatalf("bridge helper still contains legacy TTS transport %q", banned)
		}
	}
}

func TestTTSVoicesParsesServerList(t *testing.T) {
	tr := NewBridge()
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		if strings.HasPrefix(code, "return (function") {
			return "ok", nil
		}
		if !strings.Contains(code, "/api/v0/chat/tts/voices") {
			return "", fmt.Errorf("unexpected code: %s", code)
		}
		return `{"status":200,"code":0,"data":{"voices":[{"voice_id":"mira","name_i18n":{"zh":"贝壳","en":"Shell"},"description_i18n":{"zh":"温暖"},"gender":"female","is_default":true},{"voice_id":"echo","name_i18n":{"zh":"白浪"},"is_default":false}],"default_voice_id":"mira","current_voice_id":"echo"}}`, nil
	})
	list, cur, err := tr.TTSVoices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != "mira" || list[0].Name != "贝壳" || !list[0].IsDefault || list[1].ID != "echo" {
		t.Fatalf("voices = %+v", list)
	}
	if cur != "echo" {
		t.Fatalf("current voice = %q, want echo", cur)
	}
}

func TestSpeakStreamsNativePCMAndFinish(t *testing.T) {
	var gotPath, gotQuery, gotCookie, gotOrigin string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotCookie = r.Header.Get("Cookie")
		gotOrigin = r.Header.Get("Origin")
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer c.CloseNow()
		ctx := r.Context()
		_ = c.Write(ctx, websocket.MessageText, []byte(`{"event":"ready"}`))
		f1 := make([]byte, 8)
		binary.BigEndian.PutUint32(f1[:4], 1)
		copy(f1[4:], []byte{1, 2, 3, 4})
		_ = c.Write(ctx, websocket.MessageBinary, f1)
		// Duplicate sequence 1 must be ignored.
		_ = c.Write(ctx, websocket.MessageBinary, f1)
		f2 := make([]byte, 6)
		binary.BigEndian.PutUint32(f2[:4], 2)
		copy(f2[4:], []byte{5, 6})
		_ = c.Write(ctx, websocket.MessageBinary, f2)
		_ = c.Write(ctx, websocket.MessageText, []byte(`{"event":"finish","code":0}`))
	}))
	defer srv.Close()

	tr := NewBridge()
	tr.ttsBase = "ws" + strings.TrimPrefix(srv.URL, "http")
	tr.SetTTSAuth("ds_session_id=abc")
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		switch {
		case strings.HasPrefix(code, "return (function"):
			return "ok", nil
		case strings.Contains(code, "ttsTicket"):
			return `{"ok":true,"status":200,"ticket":"tk1"}`, nil
		}
		return "", fmt.Errorf("unexpected code: %s", code)
	})
	var got []byte
	if err := tr.Speak(context.Background(), "s1", "m1", func(pcm []byte) error {
		got = append(got, pcm...)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if string(got) != string([]byte{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("pcm = %v", got)
	}
	if gotPath != "/api/v0/chat/tts/" {
		t.Fatalf("path = %q", gotPath)
	}
	for _, want := range []string{"chat_session_id=s1", "message_id=m1", "ticket=tk1", "mode=manual", "format=pcm"} {
		if !strings.Contains(gotQuery, want) {
			t.Fatalf("query missing %q: %s", want, gotQuery)
		}
	}
	if gotCookie != "ds_session_id=abc" {
		t.Fatalf("cookie = %q", gotCookie)
	}
	if gotOrigin != "https://chat.deepseek.com" {
		t.Fatalf("origin = %q", gotOrigin)
	}
}

func TestSpeakMapsTicketErrors(t *testing.T) {
	cases := []struct {
		name     string
		reply    string
		wantKind ErrorKind
		wantCode int
	}{
		{"auth", `{"ok":false,"status":401,"code":-1}`, ErrAuth, 0},
		{"protocol", `{"ok":false,"status":200,"code":99}`, ErrProtocol, 99},
		{"net", `{"ok":false,"status":0,"net":true,"code":-1}`, ErrNetwork, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tr := NewBridge()
			tr.Attach(func(ctx context.Context, code string) (any, error) {
				switch {
				case strings.HasPrefix(code, "return (function"):
					return "ok", nil
				case strings.Contains(code, "ttsTicket"):
					return tc.reply, nil
				}
				return "", fmt.Errorf("unexpected code: %s", code)
			})
			err := tr.Speak(context.Background(), "s1", "m1", nil)
			if err == nil {
				t.Fatal("expected error")
			}
			if KindOf(err) != tc.wantKind {
				t.Fatalf("kind = %q, want %q (%v)", KindOf(err), tc.wantKind, err)
			}
			if tc.wantCode != 0 {
				te, ok := err.(*Error)
				if !ok || te.Code != tc.wantCode {
					t.Fatalf("code = %+v, want %d", err, tc.wantCode)
				}
			}
		})
	}
}

func TestSpeakFinishQuotaError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer c.CloseNow()
		_ = c.Write(r.Context(), websocket.MessageText, []byte(`{"event":"finish","code":4}`))
	}))
	defer srv.Close()
	tr := NewBridge()
	tr.ttsBase = "ws" + strings.TrimPrefix(srv.URL, "http")
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		if strings.HasPrefix(code, "return (function") {
			return "ok", nil
		}
		return `{"ok":true,"status":200,"ticket":"tk1"}`, nil
	})
	err := tr.Speak(context.Background(), "s1", "m1", nil)
	if KindOf(err) != ErrRateLimit {
		t.Fatalf("kind = %q, want rate limit (%v)", KindOf(err), err)
	}
}

func TestSpeakCancelsAndClosesSocket(t *testing.T) {
	closed := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer c.CloseNow()
		_ = c.Write(r.Context(), websocket.MessageText, []byte(`{"event":"ready"}`))
		for {
			if _, _, err := c.Read(r.Context()); err != nil {
				closed <- struct{}{}
				return
			}
		}
	}))
	defer srv.Close()
	tr := NewBridge()
	tr.ttsBase = "ws" + strings.TrimPrefix(srv.URL, "http")
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		if strings.HasPrefix(code, "return (function") {
			return "ok", nil
		}
		return `{"ok":true,"status":200,"ticket":"tk1"}`, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- tr.Speak(ctx, "s1", "m1", nil) }()
	time.Sleep(120 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err == nil || KindOf(err) != ErrCanceled {
			t.Fatalf("err = %v, want canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Speak did not return after cancel")
	}
}

func TestSpeakRejectsMissingIDs(t *testing.T) {
	tr := NewBridge()
	if err := tr.Speak(context.Background(), "", "m1", nil); KindOf(err) != ErrProtocol {
		t.Fatalf("empty session = %v", err)
	}
	if err := tr.Speak(context.Background(), "s1", "", nil); KindOf(err) != ErrProtocol {
		t.Fatalf("empty message = %v", err)
	}
}

func TestSendFeedbackMapsLocalValuesToWire(t *testing.T) {
	cases := []struct {
		local string
		wire  string
	}{
		{"LIKE", `"feedback_type":"GOOD"`},
		{"DISLIKE", `"feedback_type":"BAD"`},
		{"GOOD", `"feedback_type":"GOOD"`},
	}
	for _, tc := range cases {
		tr := NewBridge()
		var body string
		tr.Attach(func(ctx context.Context, code string) (any, error) {
			if strings.HasPrefix(code, "return (function") {
				return "ok", nil
			}
			body = code
			return `{"status":200,"code":0}`, nil
		})
		if err := tr.SendFeedback(context.Background(), "s1", "a0", tc.local); err != nil {
			t.Fatalf("%s: %v", tc.local, err)
		}
		if !strings.Contains(body, "/api/v0/chat/message_feedback") || !strings.Contains(body, tc.wire) {
			t.Fatalf("%s request = %s", tc.local, body)
		}
	}
}

func TestWaitFileReadyPollsUntilSuccess(t *testing.T) {
	tr := NewBridge()
	polls := 0
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		if strings.HasPrefix(code, "return (function") {
			return "ok", nil
		}
		if !strings.Contains(code, "fetch_files") {
			return "", fmt.Errorf("unexpected code: %s", code)
		}
		polls++
		if polls == 1 {
			return `{"status":200,"code":0,"data":{"files":[{"id":"file-1","status":"PENDING"}]}}`, nil
		}
		return `{"status":200,"code":0,"data":{"files":[{"id":"file-1","status":"SUCCESS"}]}}`, nil
	})
	if err := tr.waitFileReady(context.Background(), "file-1"); err != nil {
		t.Fatal(err)
	}
	if polls < 2 {
		t.Fatalf("polls = %d, want >= 2", polls)
	}
}

func TestWaitFileReadyReportsRejectedFile(t *testing.T) {
	tr := NewBridge()
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		if strings.HasPrefix(code, "return (function") {
			return "ok", nil
		}
		return `{"status":200,"code":0,"data":{"files":[{"id":"file-1","status":"CONTENT_FILTER"}]}}`, nil
	})
	err := tr.waitFileReady(context.Background(), "file-1")
	if err == nil || KindOf(err) != ErrProtocol {
		t.Fatalf("err = %v, want protocol rejection", err)
	}
}
