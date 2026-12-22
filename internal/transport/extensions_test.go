package transport

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestBridgeHelperBoundsTTSHeap guards the JS-side heap controls that keep a
// long TTS stream from trapping WebKit's JSC collector.
func TestBridgeHelperBoundsTTSHeap(t *testing.T) {
	for _, want := range []string{
		"Math.min(st.queue.length, 8)",
		"st.done && st.queue.length === 0",
		"i += 0x2000",
	} {
		if !strings.Contains(bridgeHelperJS, want) {
			t.Fatalf("bridge helper missing %q", want)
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

func TestSetVoicePostsVoiceID(t *testing.T) {
	tr := NewBridge()
	var body string
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		if strings.HasPrefix(code, "return (function") {
			return "ok", nil
		}
		body = code
		return `{"status":200,"code":0}`, nil
	})
	if err := tr.SetVoice(context.Background(), "tide"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "/api/v0/chat/tts/voice") || !strings.Contains(body, `"voice_id":"tide"`) {
		t.Fatalf("request = %s", body)
	}
}

func TestSpeakStreamsPCMAndFinish(t *testing.T) {
	tr := NewBridge()
	var mu sync.Mutex
	polls := 0
	stopped := false
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasPrefix(code, "return (function"):
			return "ok", nil
		case strings.Contains(code, "ttsStart"):
			if !strings.Contains(code, `"s1"`) || !strings.Contains(code, `"m1"`) {
				return "", fmt.Errorf("bad ttsStart args: %s", code)
			}
			return `{"ok":true}`, nil
		case strings.Contains(code, "ttsPoll"):
			polls++
			if polls == 1 {
				a := base64.StdEncoding.EncodeToString([]byte{1, 2, 3, 4})
				b := base64.StdEncoding.EncodeToString([]byte{5, 6})
				return `{"events":[{"t":"ready"},{"t":"pcm","b64":"` + a + `"},{"t":"pcm","b64":"` + b + `"},{"t":"finish","code":0}],"done":true}`, nil
			}
			return `{"events":[],"done":true}`, nil
		case strings.Contains(code, "ttsStop"):
			stopped = true
			return "1", nil
		}
		return "", fmt.Errorf("unexpected code: %s", code)
	})
	var got []byte
	err := tr.Speak(context.Background(), "s1", "m1", func(pcm []byte) error {
		got = append(got, pcm...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string([]byte{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("pcm = %v", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if !stopped {
		t.Fatal("ttsStop was not called")
	}
}

func TestSpeakMapsServerErrors(t *testing.T) {
	cases := []struct {
		name     string
		start    string
		poll     string
		wantKind ErrorKind
		wantCode int
	}{
		{"auth", `{"ok":false,"status":401,"code":-1}`, "", ErrAuth, 0},
		{"protocol", `{"ok":false,"status":200,"code":99}`, "", ErrProtocol, 99},
		{"net", `{"ok":false,"status":0,"net":true,"code":-1}`, "", ErrNetwork, 0},
		{"quota", `{"ok":true}`, `{"events":[{"t":"finish","code":4}],"done":true}`, ErrRateLimit, 4},
		{"closed", `{"ok":true}`, `{"events":[{"t":"error","reason":"closed"}],"done":true}`, ErrNetwork, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tr := NewBridge()
			tr.Attach(func(ctx context.Context, code string) (any, error) {
				switch {
				case strings.HasPrefix(code, "return (function"):
					return "ok", nil
				case strings.Contains(code, "ttsStart"):
					return tc.start, nil
				case strings.Contains(code, "ttsPoll"):
					return tc.poll, nil
				case strings.Contains(code, "ttsStop"):
					return "1", nil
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

func TestSpeakCancelsAndStopsSocket(t *testing.T) {
	tr := NewBridge()
	var mu sync.Mutex
	stopped := false
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasPrefix(code, "return (function"):
			return "ok", nil
		case strings.Contains(code, "ttsStart"):
			return `{"ok":true}`, nil
		case strings.Contains(code, "ttsPoll"):
			return `{"events":[],"done":false}`, nil
		case strings.Contains(code, "ttsStop"):
			stopped = true
			return "1", nil
		}
		return "", fmt.Errorf("unexpected code: %s", code)
	})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(120 * time.Millisecond)
		cancel()
	}()
	defer cancel()
	err := tr.Speak(ctx, "s1", "m1", func([]byte) error { return nil })
	if KindOf(err) != ErrCanceled {
		t.Fatalf("err = %v, want canceled", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !stopped {
		t.Fatal("ttsStop was not called on cancel")
	}
}

func TestSpeakRejectsMissingIDs(t *testing.T) {
	tr := NewBridge()
	if err := tr.Speak(context.Background(), "", "m1", nil); KindOf(err) != ErrProtocol {
		t.Fatalf("err = %v", err)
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
