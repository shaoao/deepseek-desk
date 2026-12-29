package transport

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"deepmac/internal/model"
)

type fakePage struct {
	mu         sync.Mutex
	handler    func(code string) (string, error)
	injections int
	polls      int
}

func (f *fakePage) eval(ctx context.Context, code string) (any, error) {
	if strings.HasPrefix(code, "return (function") {
		f.mu.Lock()
		f.injections++
		f.mu.Unlock()
		return "ok", nil
	}
	f.mu.Lock()
	fn := f.handler
	f.mu.Unlock()
	s, err := fn(code)
	return s, err
}

func TestCurrentUserClassification(t *testing.T) {
	tests := []struct {
		name    string
		reply   string
		wantID  string
		wantErr ErrorKind
	}{
		{"ok", `{"status":200,"net":false,"code":0,"id":"42"}`, "42", ""},
		{"auth", `{"status":200,"net":false,"code":40003,"id":""}`, "", ErrAuth},
		{"http401", `{"status":401,"net":false,"code":-1,"id":""}`, "", ErrAuth},
		{"rate", `{"status":429,"net":false,"code":-1,"id":""}`, "", ErrRateLimit},
		{"server", `{"status":502,"net":false,"code":-1,"id":""}`, "", ErrServer},
		{"net", `{"status":0,"net":true,"code":-1,"id":""}`, "", ErrNetwork},
		{"biz_other", `{"status":200,"net":false,"code":99,"id":""}`, "", ErrProtocol},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tr := NewBridge()
			tr.Attach(func(ctx context.Context, code string) (any, error) {
				return tc.reply, nil
			})
			u, err := tr.CurrentUser(context.Background())
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if u.ID != tc.wantID {
					t.Fatalf("id = %q, want %q", u.ID, tc.wantID)
				}
				return
			}
			if err == nil {
				t.Fatal("expected error")
			}
			if KindOf(err) != tc.wantErr {
				t.Fatalf("kind = %q, want %q (%v)", KindOf(err), tc.wantErr, err)
			}
		})
	}
}

func TestRetryBackoffThenSuccess(t *testing.T) {
	var mu sync.Mutex
	attempts := 0
	tr := NewBridge()
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		if strings.HasPrefix(code, "return (function") {
			return "ok", nil
		}
		mu.Lock()
		attempts++
		n := attempts
		mu.Unlock()
		if n == 1 {
			return `{"status":429,"net":false,"code":-1,"id":""}`, nil
		}
		return `{"status":200,"net":false,"code":0,"id":"7"}`, nil
	})
	// Rate limit retries wait 1.2s; keep the test bounded but real.
	start := time.Now()
	u, err := tr.CurrentUser(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if u.ID != "7" {
		t.Fatalf("id = %q", u.ID)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if elapsed := time.Since(start); elapsed < 900*time.Millisecond {
		t.Fatalf("backoff too short: %v", elapsed)
	}
	if tr.Metrics.Retries.Load() != 1 {
		t.Fatalf("retries metric = %d", tr.Metrics.Retries.Load())
	}
}

func TestFetchSessionsAndCursor(t *testing.T) {
	var querySeen string
	tr := NewBridge()
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		if strings.HasPrefix(code, "return (function") {
			return "ok", nil
		}
		// window.__deepmac.sessions("...")
		start := strings.Index(code, `"`)
		end := strings.LastIndex(code, `"`)
		var q string
		_ = json.Unmarshal([]byte(code[start:end+1]), &q)
		querySeen = q
		return `{"status":200,"net":false,"code":0,"data":{"chat_sessions":[{"id":"s2","title":"B","updated_at":1700000200,"pinned":false,"model_type":"deepseek-chat"},{"id":"s1","title":"A","updated_at":1700000100,"pinned":true}],"has_more":true}}`, nil
	})
	c := &model.Cursor{Pinned: false, UpdatedAt: 1700000300, Set: true}
	page, err := tr.FetchSessions(context.Background(), c, 30)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(querySeen, "lte_cursor.pinned=false") || !strings.Contains(querySeen, "lte_cursor.updated_at=1700000300") || !strings.Contains(querySeen, "mode=lte") || !strings.Contains(querySeen, "count=30") {
		t.Fatalf("query = %q", querySeen)
	}
	if len(page.Sessions) != 2 || page.Sessions[0].ID != "s2" || page.Sessions[0].UpdatedAt != 1700000200000 || !page.Sessions[1].Pinned {
		t.Fatalf("sessions = %+v", page.Sessions)
	}
	if page.Next == nil || page.Next.UpdatedAt != 1700000100 || !page.Next.Pinned {
		t.Fatalf("next cursor = %+v", page.Next)
	}
	if !page.HasMore {
		t.Fatal("hasMore lost")
	}
}

func TestFetchHistoryMappingAndInvalid(t *testing.T) {
	tr := NewBridge()
	invalid := false
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		if strings.HasPrefix(code, "return (function") {
			return "ok", nil
		}
		if invalid {
			return `{"status":200,"net":false,"code":1,"data":{}}`, nil
		}
		return `{"status":200,"net":false,"code":0,"data":{
			"chat_session":{"id":"s1","title":"标题","updated_at":1700000000,"model_type":"deepseek-chat"},
			"chat_messages":[
				{"message_id":"m1","parent_id":"","role":"USER","status":"FINISHED","inserted_at":1700000001,"fragments":[{"type":"REQUEST","content":"你好"}]},
				{"message_id":"m2","parent_id":"m1","role":"ASSISTANT","status":"FINISHED","inserted_at":1700000002,"fragments":[{"type":"THINK","content":"想"},{"type":"RESPONSE","content":"你好！"}]},
				{"message_id":"m3","parent_id":"m2","role":"USER","status":"FINISHED","inserted_at":1700000003,"fragments":[{"type":"REQUEST","content":"继续"}]},
				{"message_id":"m4","parent_id":"m3","role":"ASSISTANT","status":"INCOMPLETE","inserted_at":1700000004,"fragments":[{"type":"RESPONSE","content":"好"}]}
			],
			"current_message_id":"m4","cache_control":"REPLACE"
		}}`, nil
	})
	h, err := tr.FetchHistory(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	if h.Invalid || len(h.Messages) != 4 || h.CurrentMsgID != "m4" {
		t.Fatalf("history = %+v", h)
	}
	if h.Messages[0].Role != model.RoleUser || h.Messages[0].Text() != "你好" {
		t.Fatalf("user message = %+v", h.Messages[0])
	}
	if h.Messages[1].Role != model.RoleAssistant || h.Messages[1].Text() != "你好！" || h.Messages[1].Thinking() != "想" {
		t.Fatalf("assistant message = %+v", h.Messages[1])
	}
	if h.Messages[3].Status != model.StatusStopped {
		t.Fatalf("incomplete status = %q", h.Messages[3].Status)
	}
	if !h.Messages[1].Completed || h.Messages[3].Completed {
		t.Fatalf("completed flags: finished=%v incomplete=%v", h.Messages[1].Completed, h.Messages[3].Completed)
	}
	if h.Messages[1].NeedsContinue() {
		t.Fatal("a FINISHED server answer must not ask to continue")
	}
	if h.Session.Title != "标题" || h.Session.UpdatedAt != 1700000000000 {
		t.Fatalf("session = %+v", h.Session)
	}
	invalid = true
	h, err = tr.FetchHistory(context.Background(), "gone")
	if err != nil || !h.Invalid {
		t.Fatalf("invalid history = %+v err=%v", h, err)
	}
}

func TestCompleteStreamFlow(t *testing.T) {
	var (
		mu          sync.Mutex
		startBody   string
		startHeader string
		polls       int
		stopCalled  int
	)
	// Fixture: a real DeepSeekHashV1 challenge whose answer is 1137 with
	// prefix "fixedsalt_1700000000_".
	testSeed := deepSeekHashV1([]byte("fixedsalt_1700000000_1137"))
	testChallenge := hex.EncodeToString(testSeed[:])
	tr := NewBridge()
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasPrefix(code, "return (function"):
			return "ok", nil
		case strings.Contains(code, "powChallenge"):
			if !strings.Contains(code, `"/api/v0/chat/completion"`) {
				t.Errorf("pow target: %s", code)
			}
			return fmt.Sprintf(`{"status":200,"net":false,"code":0,"challenge":{"algorithm":"DeepSeekHashV1","challenge":"%s","salt":"fixedsalt","signature":"fixedsig","difficulty":200000,"expire_at":1700000000,"expire_after":2}}`, testChallenge), nil
		case strings.Contains(code, "startStream("):
			// startStream(path, body, header): path and header are string
			// literals, body a JSON object literal.
			i := strings.Index(code, "startStream(") + len("startStream(")
			rest := code[i:]
			dec := json.NewDecoder(strings.NewReader(rest))
			var path string
			if err := dec.Decode(&path); err != nil {
				t.Errorf("decode path: %v (%s)", err, rest)
			}
			if path != "/api/v0/chat/completion" {
				t.Errorf("stream path = %q", path)
			}
			off := int(dec.InputOffset())
			tail := strings.TrimSpace(rest[off:])
			tail = strings.TrimPrefix(tail, ",")
			rest = strings.TrimSpace(tail)
			dec = json.NewDecoder(strings.NewReader(rest))
			var body map[string]any
			if err := dec.Decode(&body); err != nil {
				t.Errorf("decode body: %v (%s)", err, rest)
			}
			off = int(dec.InputOffset())
			tail = strings.TrimSpace(rest[off:])
			if strings.HasPrefix(tail, ",") {
				dec2 := json.NewDecoder(strings.NewReader(tail[1:]))
				if err := dec2.Decode(&startHeader); err != nil {
					t.Errorf("decode header: %v (%s)", err, tail)
				}
			}
			raw, _ := json.Marshal(body)
			startBody = string(raw)
			return "1", nil
		case strings.Contains(code, "pollStream("):
			polls++
			switch polls {
			case 1:
				return `{"events":[{"t":"ready","response_id":"m2","request_id":"m1","model_type":"deepseek-chat"}],"done":false}`, nil
			case 2:
				return `{"events":[{"t":"meta","id":"m2","parent_id":"m1","fragments":[]}],"done":false}`, nil
			case 3:
				return `{"events":[{"t":"frag","i":0,"typ":"RESPONSE","op":"set","v":"你好"},{"t":"frag","i":0,"typ":"RESPONSE","op":"append","v":"！"}],"done":false}`, nil
			case 4:
				return `{"events":[{"t":"title","v":"新标题"},{"t":"close","click":""}],"done":true}`, nil
			default:
				return `{"events":[],"done":true}`, nil
			}
		case strings.Contains(code, "stopStream("):
			stopCalled++
			return "1", nil
		default:
			t.Errorf("unexpected eval code: %.120s", code)
			return `{}`, nil
		}
	})

	s, err := tr.Complete(context.Background(), CompletionRequest{
		SessionID:       "s1",
		ParentMessageID: "m0",
		Prompt:          "你好",
		Thinking:        true,
		Search:          false,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	var got []StreamEvent
	timeout := time.After(8 * time.Second)
loop:
	for {
		select {
		case ev := <-s.Events():
			got = append(got, ev)
			if ev.Kind == EvEnd {
				break loop
			}
		case <-timeout:
			t.Fatalf("timeout; got %d events: %+v", len(got), got)
		}
	}
	kinds := make([]string, len(got))
	for i, ev := range got {
		kinds[i] = ev.Kind
	}
	want := []string{EvReady, EvMeta, EvFrag, EvFrag, EvTitle, EvClose, EvEnd}
	if strings.Join(kinds, ",") != strings.Join(want, ",") {
		t.Fatalf("events = %v, want %v", kinds, want)
	}
	if got[2].Text != "你好" || got[2].Op != "set" || got[3].Text != "！" || got[3].Op != "append" || got[3].Index != 0 {
		t.Fatalf("frag events = %+v", got[2:4])
	}
	if got[4].Title != "新标题" {
		t.Fatalf("title event = %+v", got[4])
	}

	// Verify PoW header: base64 JSON carrying the solved answer 1137.
	raw, err := base64.StdEncoding.DecodeString(startHeader)
	if err != nil {
		t.Fatalf("pow header base64: %v (%q)", err, startHeader)
	}
	var ph map[string]any
	if err := json.Unmarshal(raw, &ph); err != nil {
		t.Fatalf("pow header json: %v", err)
	}
	if ph["answer"] != float64(1137) || ph["target_path"] != "/api/v0/chat/completion" || ph["salt"] != "fixedsalt" {
		t.Fatalf("pow header = %v", ph)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(startBody), &body); err != nil {
		t.Fatal(err)
	}
	if body["chat_session_id"] != "s1" || body["parent_message_id"] != "m0" || body["prompt"] != "你好" || body["thinking_enabled"] != true || body["search_enabled"] != false {
		t.Fatalf("completion body = %v", body)
	}
	if _, hasModel := body["model_type"]; hasModel {
		t.Fatalf("empty model_type should be omitted: %v", body)
	}
	if arr, ok := body["ref_file_ids"].([]any); !ok || len(arr) != 0 {
		t.Fatalf("ref_file_ids = %v", body["ref_file_ids"])
	}
	if stopCalled != 0 {
		t.Fatalf("stopStream called unexpectedly")
	}
}

func TestCompleteErrorEvent(t *testing.T) {
	tr := NewBridge()
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		if strings.HasPrefix(code, "return (function") {
			return "ok", nil
		}
		if strings.Contains(code, "powChallenge") {
			return `{"status":403,"net":false,"code":-1}`, nil
		}
		t.Fatalf("should not continue after challenge failure: %s", code)
		return "", nil
	})
	s, err := tr.Complete(context.Background(), CompletionRequest{SessionID: "s1", Prompt: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	select {
	case ev := <-s.Events():
		if ev.Kind != EvError || ev.Err == nil || ev.Err.Kind != ErrRateLimit {
			t.Fatalf("first event = %+v", ev)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting error event")
	}
}

func TestDirectTransportDisabled(t *testing.T) {
	d := NewDirect()
	if d.Name() != "direct" {
		t.Fatal("name")
	}
	if _, err := d.CurrentUser(context.Background()); KindOf(err) != ErrProtocol {
		t.Fatalf("err = %v", err)
	}
	if _, err := d.Complete(context.Background(), CompletionRequest{SessionID: "x"}); err == nil {
		t.Fatal("direct complete should fail")
	}
}

func TestNumericIDsAndFractionalTimestamps(t *testing.T) {
	tr := NewBridge()
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		if strings.HasPrefix(code, "return (function") {
			return "ok", nil
		}
		if strings.Contains(code, "window.__deepmac.sessions(") {
			return `{"status":200,"net":false,"code":0,"data":{"chat_sessions":[{"id":"s1","title":"T","updated_at":1700000000.125,"pinned":false,"model_type":"deepseek-chat"}],"has_more":false}}`, nil
		}
		return `{"status":200,"net":false,"code":0,"data":{
			"chat_session":{"id":"s1","title":"标题","updated_at":1700000000.5,"model_type":"deepseek-chat","current_message_id":42},
			"chat_messages":[
				{"message_id":41,"parent_id":null,"role":"USER","status":"FINISHED","inserted_at":1700000001.25,"fragments":[{"id":1,"type":"REQUEST","content":"你好"}]},
				{"message_id":42,"parent_id":41,"role":"ASSISTANT","status":"FINISHED","inserted_at":1700000002.75,"fragments":[{"id":2,"type":"RESPONSE","content":"你好！"}]}
			]
		}}`, nil
	})
	page, err := tr.FetchSessions(context.Background(), nil, 60)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Sessions) != 1 || page.Sessions[0].UpdatedAt != 1700000000125 {
		t.Fatalf("sessions = %+v", page.Sessions)
	}
	h, err := tr.FetchHistory(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Messages) != 2 || h.Messages[0].ID != "41" || h.Messages[1].ParentID != "41" || h.Messages[1].ID != "42" {
		t.Fatalf("messages = %+v", h.Messages)
	}
	if h.CurrentMsgID != "42" {
		t.Fatalf("current_message_id = %q", h.CurrentMsgID)
	}
	if h.Messages[0].CreatedAt != 1700000001250 || h.Messages[1].CreatedAt != 1700000002750 {
		t.Fatalf("created_at = %d, %d", h.Messages[0].CreatedAt, h.Messages[1].CreatedAt)
	}
	if h.Messages[0].Text() != "你好" || h.Messages[1].Text() != "你好！" {
		t.Fatalf("text mismatch: %q / %q", h.Messages[0].Text(), h.Messages[1].Text())
	}
}

func TestCompletionBodyParentIDNumeric(t *testing.T) {
	b, err := completionBody(CompletionRequest{SessionID: "s1", ParentMessageID: "42", Prompt: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if v, ok := m["parent_message_id"].(float64); !ok || v != 42 {
		t.Fatalf("numeric parent should be a JSON number: %#v", m["parent_message_id"])
	}
	b, _ = completionBody(CompletionRequest{SessionID: "s1", ParentMessageID: "req-abc", Prompt: "hi"})
	m = map[string]any{}
	_ = json.Unmarshal(b, &m)
	if v, ok := m["parent_message_id"].(string); !ok || v != "req-abc" {
		t.Fatalf("non-numeric parent should stay a string: %#v", m["parent_message_id"])
	}
}

func TestToolFragmentsFromStream(t *testing.T) {
	seed := deepSeekHashV1([]byte("fixedsalt_1700000000_1137"))
	challenge := hex.EncodeToString(seed[:])
	tr := NewBridge()
	polls := 0
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		switch {
		case strings.HasPrefix(code, "return (function"):
			return "ok", nil
		case strings.Contains(code, "powChallenge"):
			return fmt.Sprintf(`{"status":200,"net":false,"code":0,"challenge":{"algorithm":"DeepSeekHashV1","challenge":"%s","salt":"fixedsalt","signature":"fixedsig","difficulty":200000,"expire_at":1700000000}}`, challenge), nil
		case strings.Contains(code, "startCompletion("):
			return "1", nil
		case strings.Contains(code, "pollStream("):
			polls++
			if polls == 1 {
				return `{"events":[{"t":"meta","id":"m2","parent_id":"m1","fragments":[
					{"type":"THINK","content":"想","elapsed_secs":0.4},
					{"type":"TOOL_SEARCH","status":"FINISHED","content":"Found 9 web pages","queries":[{"query":"天气"}],"results":[{"url":"https://e.test/a","title":"标题A","site_name":"站点A","site_icon":"https://e.test/i.png"}]},
					{"type":"TOOL_OPEN","status":"FINISHED","result":{"url":"https://e.test/b","title":"标题B","site_name":"站点B"}}
				]}],"done":false}`, nil
			}
			return `{"events":[
				{"t":"fragmeta","i":1,"f":{"type":"TOOL_SEARCH","status":"FINISHED","content":"搜索到 9 个网页","results":[{"url":"https://e.test/c","title":"标题C","site_name":"站点C"}]}},
				{"t":"frag","i":3,"typ":"RESPONSE","op":"append","v":"答案"}
			],"done":true}`, nil
		default:
			return "{}", nil
		}
	})
	s, err := tr.Complete(context.Background(), CompletionRequest{SessionID: "s1", Prompt: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var got []StreamEvent
	timeout := time.After(6 * time.Second)
loop:
	for {
		select {
		case ev := <-s.Events():
			got = append(got, ev)
			if ev.Kind == EvEnd {
				break loop
			}
		case <-timeout:
			t.Fatalf("timeout, got %+v", got)
		}
	}
	if len(got) < 4 || got[0].Kind != EvMeta || got[1].Kind != EvFragMeta || got[2].Kind != EvFrag || got[3].Kind != EvEnd {
		t.Fatalf("events = %+v", got)
	}
	meta := got[0].Fragments
	if len(meta) != 3 || meta[0].ElapsedSecs != 0.4 || meta[1].Type != "TOOL_SEARCH" ||
		len(meta[1].Results) != 1 || meta[1].Results[0].SiteName != "站点A" ||
		meta[2].Result == nil || meta[2].Result.Title != "标题B" {
		t.Fatalf("meta fragments = %+v", meta)
	}
	fm := got[1].Fragment
	if got[1].Index != 1 || fm.Type != "TOOL_SEARCH" || len(fm.Results) != 1 || fm.Results[0].Title != "标题C" {
		t.Fatalf("fragmeta = %+v", got[1])
	}
	if got[2].Text != "答案" || got[2].FragTyp != "RESPONSE" {
		t.Fatalf("frag = %+v", got[2])
	}
}

// decodeStartStreamCall parses the arguments of
// window.__deepmac.startStream(path, body, header) out of an eval expression.
func decodeStartStreamCall(t *testing.T, code string) (path string, body map[string]any, header string) {
	t.Helper()
	i := strings.Index(code, "startStream(") + len("startStream(")
	rest := code[i:]
	dec := json.NewDecoder(strings.NewReader(rest))
	if err := dec.Decode(&path); err != nil {
		t.Errorf("decode path: %v (%s)", err, rest)
		return
	}
	off := int(dec.InputOffset())
	tail := strings.TrimSpace(rest[off:])
	tail = strings.TrimPrefix(tail, ",")
	rest = strings.TrimSpace(tail)
	dec = json.NewDecoder(strings.NewReader(rest))
	if err := dec.Decode(&body); err != nil {
		t.Errorf("decode body: %v (%s)", err, rest)
		return
	}
	off = int(dec.InputOffset())
	tail = strings.TrimSpace(rest[off:])
	if strings.HasPrefix(tail, ",") {
		dec2 := json.NewDecoder(strings.NewReader(tail[1:]))
		if err := dec2.Decode(&header); err != nil {
			t.Errorf("decode header: %v (%s)", err, tail)
		}
	}
	return
}

// collectStream drains a stream until EvEnd and returns the events.
func collectStream(t *testing.T, s Stream) []StreamEvent {
	t.Helper()
	var got []StreamEvent
	timeout := time.After(8 * time.Second)
	for {
		select {
		case ev, ok := <-s.Events():
			if !ok {
				return got
			}
			got = append(got, ev)
			if ev.Kind == EvEnd {
				return got
			}
		case <-timeout:
			t.Fatalf("timeout; got %d events: %+v", len(got), got)
			return got
		}
	}
}

func TestContinueMatchesWebNoPoWHeader(t *testing.T) {
	var (
		mu       sync.Mutex
		path     string
		body     map[string]any
		header   string
		poWAsked bool
	)
	tr := NewBridge()
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		switch {
		case strings.HasPrefix(code, "return (function"):
			return "ok", nil
		case strings.Contains(code, "powChallenge"):
			mu.Lock()
			poWAsked = true
			mu.Unlock()
			t.Errorf("continue must not request a PoW challenge: %s", code)
			return `{"status":400,"net":false,"code":1}`, nil
		case strings.Contains(code, "startStream("):
			p, b, h := decodeStartStreamCall(t, code)
			mu.Lock()
			path, body, header = p, b, h
			mu.Unlock()
			return "7", nil
		case strings.Contains(code, "pollStream("):
			return `{"events":[{"t":"close"}],"done":true}`, nil
		case strings.Contains(code, "stopStream("):
			return "1", nil
		default:
			t.Errorf("unexpected eval code: %.120s", code)
			return `{}`, nil
		}
	})
	s, err := tr.Continue(context.Background(), ContinueRequest{SessionID: "s1", MessageID: "42"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	events := collectStream(t, s)
	for _, ev := range events {
		if ev.Kind == EvError {
			t.Fatalf("unexpected error event: %+v", ev.Err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if poWAsked {
		t.Fatal("continue requested a PoW challenge")
	}
	if path != "/api/v0/chat/continue" {
		t.Fatalf("path = %q", path)
	}
	if header != "" {
		t.Fatalf("continue must not send X-DS-PoW-Response, header = %q", header)
	}
	if body["chat_session_id"] != "s1" || body["message_id"] != float64(42) || body["fallback_to_resume"] != true {
		t.Fatalf("body = %v", body)
	}
}

func TestRegenerateAndEditUseCompletionPoWTarget(t *testing.T) {
	testSeed := deepSeekHashV1([]byte("fixedsalt_1700000000_1137"))
	testChallenge := hex.EncodeToString(testSeed[:])
	challengeReply := fmt.Sprintf(`{"status":200,"net":false,"code":0,"challenge":{"algorithm":"DeepSeekHashV1","challenge":"%s","salt":"fixedsalt","signature":"fixedsig","difficulty":200000,"expire_at":1700000000,"expire_after":2}}`, testChallenge)

	cases := []struct {
		name      string
		path      string
		start     func(*BridgeTransport) (Stream, error)
		bodyCheck func(map[string]any) bool
	}{
		{
			name: "regenerate",
			path: "/api/v0/chat/regenerate",
			start: func(b *BridgeTransport) (Stream, error) {
				return b.Regenerate(context.Background(), RegenerateRequest{SessionID: "s1", ChildMessageID: "55"})
			},
			bodyCheck: func(b map[string]any) bool {
				return b["chat_session_id"] == "s1" && b["child_message_id"] == float64(55)
			},
		},
		{
			name: "edit_message",
			path: "/api/v0/chat/edit_message",
			start: func(b *BridgeTransport) (Stream, error) {
				return b.EditMessage(context.Background(), EditRequest{SessionID: "s1", MessageID: "12", Prompt: "edited"})
			},
			bodyCheck: func(b map[string]any) bool {
				return b["chat_session_id"] == "s1" && b["message_id"] == float64(12) && b["prompt"] == "edited"
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var (
				mu         sync.Mutex
				powTarget  string
				path       string
				body       map[string]any
				header     string
				powChecked bool
			)
			tr := NewBridge()
			tr.Attach(func(ctx context.Context, code string) (any, error) {
				switch {
				case strings.HasPrefix(code, "return (function"):
					return "ok", nil
				case strings.Contains(code, "powChallenge"):
					// The expression carries the requested target path.
					mu.Lock()
					powTarget = code
					mu.Unlock()
					if !strings.Contains(code, `"/api/v0/chat/completion"`) {
						t.Errorf("PoW target must be the completion path: %s", code)
					}
					return challengeReply, nil
				case strings.Contains(code, "startStream("):
					p, b, h := decodeStartStreamCall(t, code)
					mu.Lock()
					path, body, header = p, b, h
					mu.Unlock()
					return "3", nil
				case strings.Contains(code, "pollStream("):
					return `{"events":[],"done":true}`, nil
				case strings.Contains(code, "stopStream("):
					return "1", nil
				default:
					t.Errorf("unexpected eval code: %.120s", code)
					return `{}`, nil
				}
			})
			s, err := tc.start(tr)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			for _, ev := range collectStream(t, s) {
				if ev.Kind == EvError {
					t.Fatalf("unexpected error event: %+v", ev.Err)
				}
			}
			mu.Lock()
			defer mu.Unlock()
			powChecked = powTarget != ""
			if !powChecked {
				t.Fatal("completion-like PoW challenge was not requested")
			}
			if path != tc.path {
				t.Fatalf("path = %q, want %q", path, tc.path)
			}
			if !tc.bodyCheck(body) {
				t.Fatalf("body = %v", body)
			}
			raw, err := base64.StdEncoding.DecodeString(header)
			if err != nil {
				t.Fatalf("pow header base64: %v (%q)", err, header)
			}
			var ph map[string]any
			if err := json.Unmarshal(raw, &ph); err != nil {
				t.Fatalf("pow header json: %v", err)
			}
			if ph["target_path"] != "/api/v0/chat/completion" || ph["answer"] != float64(1137) {
				t.Fatalf("pow header = %v", ph)
			}
		})
	}
}

func TestContinueRefusalIsTaggedAndNotVerification(t *testing.T) {
	tr := NewBridge()
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		switch {
		case strings.HasPrefix(code, "return (function"):
			return "ok", nil
		case strings.Contains(code, "startStream("):
			return "5", nil
		case strings.Contains(code, "pollStream("):
			return `{"events":[{"t":"error","status":200,"code":1}],"done":true}`, nil
		case strings.Contains(code, "stopStream("):
			return "1", nil
		default:
			t.Errorf("unexpected eval code: %.120s", code)
			return `{}`, nil
		}
	})
	s, err := tr.Continue(context.Background(), ContinueRequest{SessionID: "s1", MessageID: "42"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var gotErr *Error
	for _, ev := range collectStream(t, s) {
		if ev.Kind == EvError && ev.Err != nil {
			gotErr = ev.Err
		}
	}
	if gotErr == nil {
		t.Fatal("expected an error event")
	}
	if gotErr.Op != "continue" || gotErr.Kind != ErrProtocol || gotErr.Code != 1 {
		t.Fatalf("err = %+v", gotErr)
	}
	if NeedsVerifyPrompt(gotErr) {
		t.Fatal("continue biz code 1 must not open the verification pane")
	}
}
