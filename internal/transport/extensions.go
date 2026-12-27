package transport

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// numericID renders an id as a JSON number when it is numeric, keeping
// non-numeric ids as strings (message ids are integers on the wire).
func numericID(id string) any {
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		return n
	}
	return id
}

// Regenerate implements Regenerator.
func (b *BridgeTransport) Regenerate(ctx context.Context, req RegenerateRequest) (Stream, error) {
	if strings.TrimSpace(req.SessionID) == "" || strings.TrimSpace(req.ChildMessageID) == "" {
		return nil, &Error{Kind: ErrProtocol, Op: "regenerate", Detail: "missing session or message id"}
	}
	body := map[string]any{
		"chat_session_id":  req.SessionID,
		"child_message_id": numericID(req.ChildMessageID),
		"search_enabled":   req.Search,
		"thinking_enabled": req.Thinking,
	}
	if len(req.UserOptions) > 0 {
		body["user_options"] = req.UserOptions
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, &Error{Kind: ErrProtocol, Op: "regenerate", Detail: "encode request"}
	}
	return b.newStream(ctx, "/api/v0/chat/regenerate", raw, req.SessionID), nil
}

// Continue implements Continuer: /api/v0/chat/continue resumes an interrupted
// assistant message, appending newly generated fragments to that message.
func (b *BridgeTransport) Continue(ctx context.Context, req ContinueRequest) (Stream, error) {
	if strings.TrimSpace(req.SessionID) == "" || strings.TrimSpace(req.MessageID) == "" {
		return nil, &Error{Kind: ErrProtocol, Op: "continue", Detail: "missing session or message id"}
	}
	body := map[string]any{
		"chat_session_id":    req.SessionID,
		"message_id":         numericID(req.MessageID),
		"fallback_to_resume": true,
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, &Error{Kind: ErrProtocol, Op: "continue", Detail: "encode request"}
	}
	return b.newStream(ctx, "/api/v0/chat/continue", raw, req.SessionID), nil
}

// EditMessage implements Editor.
func (b *BridgeTransport) EditMessage(ctx context.Context, req EditRequest) (Stream, error) {
	if strings.TrimSpace(req.SessionID) == "" || strings.TrimSpace(req.MessageID) == "" {
		return nil, &Error{Kind: ErrProtocol, Op: "edit_message", Detail: "missing session or message id"}
	}
	refIDs := req.RefFileIDs
	if refIDs == nil {
		refIDs = []string{}
	}
	body := map[string]any{
		"chat_session_id":  req.SessionID,
		"message_id":       numericID(req.MessageID),
		"ref_file_ids":     refIDs,
		"prompt":           req.Prompt,
		"search_enabled":   req.Search,
		"thinking_enabled": req.Thinking,
		"action":           nil,
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, &Error{Kind: ErrProtocol, Op: "edit_message", Detail: "encode request"}
	}
	return b.newStream(ctx, "/api/v0/chat/edit_message", raw, req.SessionID), nil
}

// SetPinned implements Pinner using the batch pin endpoint with one id.
func (b *BridgeTransport) SetPinned(ctx context.Context, sessionID string, pinned bool) error {
	expr := "window.__deepmac.pinSession(" + jsStringLit(sessionID) + ", " + strconv.FormatBool(pinned) + ")"
	_, err := b.callAPI(ctx, "pin_session", expr)
	return err
}

// Search implements Searcher: full-text search across cached conversations.
func (b *BridgeTransport) Search(ctx context.Context, query, beforeSeq string) (SearchResponse, error) {
	if err := b.inject(ctx, "search"); err != nil {
		return SearchResponse{}, err
	}
	expr := "window.__deepmac.search(" + jsStringLit(query) + ", " + jsStringLit(beforeSeq) + ")"
	raw, err := b.evalString(ctx, "search", "return await "+expr)
	if err != nil {
		return SearchResponse{}, err
	}
	var r struct {
		Status int          `json:"status"`
		Net    bool         `json:"net"`
		Code   int          `json:"code"`
		Items  []SearchItem `json:"items"`
		Next   string       `json:"next"`
		Reason string       `json:"reason"`
	}
	if raw == "" || json.Unmarshal([]byte(raw), &r) != nil {
		return SearchResponse{}, &Error{Kind: ErrProtocol, Op: "search", Detail: "malformed bridge reply"}
	}
	if r.Net || r.Status == 0 {
		return SearchResponse{}, &Error{Kind: ErrNetwork, Op: "search", Status: 0}
	}
	if r.Status == 429 || r.Reason == "rate_limit" {
		return SearchResponse{}, &Error{Kind: ErrRateLimit, Op: "search", Status: r.Status, Code: r.Code}
	}
	if r.Status >= 500 {
		return SearchResponse{}, &Error{Kind: ErrServer, Op: "search", Status: r.Status, Code: r.Code}
	}
	if r.Status < 200 || r.Status >= 300 {
		return SearchResponse{}, &Error{Kind: ErrProtocol, Op: "search", Status: r.Status, Code: r.Code}
	}
	if r.Reason == "timeout" {
		return SearchResponse{Items: r.Items, Next: r.Next, Reason: r.Reason}, &Error{Kind: ErrTimeout, Op: "search", Detail: r.Reason}
	}
	if r.Reason == "error" {
		return SearchResponse{}, &Error{Kind: ErrServer, Op: "search", Detail: "search stream error"}
	}
	return SearchResponse{Items: r.Items, Next: r.Next, Reason: r.Reason}, nil
}

// SendFeedback implements FeedbackSender. Local feedback values are LIKE /
// DISLIKE; the server expects the wire values GOOD / BAD.
func (b *BridgeTransport) SendFeedback(ctx context.Context, sessionID, messageID, feedbackType string) error {
	wire := strings.ToUpper(strings.TrimSpace(feedbackType))
	switch wire {
	case "LIKE", "GOOD":
		wire = "GOOD"
	case "DISLIKE", "BAD":
		wire = "BAD"
	}
	body, err := json.Marshal(map[string]any{
		"chat_session_id": sessionID,
		"message_id":      numericID(messageID),
		"feedback_type":   wire,
	})
	if err != nil {
		return &Error{Kind: ErrProtocol, Op: "feedback", Detail: "encode request"}
	}
	expr := "window.__deepmac.postJSON(\"/api/v0/chat/message_feedback\", " + string(body) + ")"
	_, err = b.callAPI(ctx, "feedback", expr)
	return err
}

// Share implements Sharer and returns the created share id.
func (b *BridgeTransport) Share(ctx context.Context, sessionID string, messageIDs []string) (string, error) {
	ids := make([]any, 0, len(messageIDs))
	for _, id := range messageIDs {
		ids = append(ids, numericID(id))
	}
	body, err := json.Marshal(map[string]any{
		"chat_session_id": sessionID,
		"message_ids":     ids,
	})
	if err != nil {
		return "", &Error{Kind: ErrProtocol, Op: "share", Detail: "encode request"}
	}
	expr := "window.__deepmac.postJSON(\"/api/v0/share/create\", " + string(body) + ")"
	r, err := b.callAPI(ctx, "share", expr)
	if err != nil {
		return "", err
	}
	var data struct {
		ShareID flexString `json:"share_id"`
	}
	if json.Unmarshal(r.Data, &data) == nil && data.ShareID.String() != "" {
		return data.ShareID.String(), nil
	}
	return "", &Error{Kind: ErrProtocol, Op: "share", Detail: "missing share id"}
}

// UploadFile implements Uploader: it solves a PoW challenge for the upload
// endpoint, streams the bytes to the page in base64 chunks and returns the
// server file id.
func (b *BridgeTransport) UploadFile(ctx context.Context, name, mime string, data []byte) (string, error) {
	const op = "upload_file"
	const target = "/api/v0/file/upload_file"
	if len(data) == 0 {
		return "", &Error{Kind: ErrProtocol, Op: op, Detail: "empty file"}
	}
	ch, err := b.PoWChallenge(ctx, target)
	if err != nil {
		return "", err
	}
	answer, err := SolvePow(ch)
	if err != nil {
		return "", &Error{Kind: ErrPoW, Op: op, Detail: "no solution"}
	}
	header, err := PowHeaderWithAnswer(ch, target, answer)
	if err != nil {
		return "", &Error{Kind: ErrPoW, Op: op, Detail: "encode header"}
	}
	// One page call is fastest for small files, but WebKit's bridge has a
	// practical payload ceiling: the old chunked path deliberately stayed at
	// or below 1.5 MiB raw -> 2 MiB base64 per evaluation. Keep the single
	// call under the same proven envelope; larger screenshots fall back to
	// chunked upload instead of failing with a red thumbnail.
	const singleUploadMax = 1536 * 1024
	const chunkSize = 1536 * 1024
	var r jsReply
	var raw string
	if len(data) <= singleUploadMax {
		b64 := base64.StdEncoding.EncodeToString(data)
		raw, err = b.evalUpload(ctx, "upload_file", "return await window.__deepmac.uploadFile("+
			jsStringLit(b64)+", "+jsStringLit(name)+", "+jsStringLit(mime)+", "+jsStringLit(header)+")")
		if err != nil {
			// A failed bridge eval on one giant literal (or a stale cached
			// helper) must not surface as a broken attachment: navigate the
			// smaller, proven chunked path instead.
			if KindOf(err) != ErrNetwork && KindOf(err) != ErrProtocol && KindOf(err) != ErrTimeout {
				return "", err
			}
			r = jsReply{}
			raw = ""
		}
	}
	if len(data) > singleUploadMax || raw == "" {
		// upload_begin uses the same stale-helper-safe evaluation.
		beginRaw, err := b.evalUpload(ctx, "upload_begin", "return await window.__deepmac.uploadBegin("+jsStringLit(name)+", "+jsStringLit(mime)+", "+jsStringLit(header)+")")
		if err != nil {
			return "", err
		}
		id := strings.TrimSpace(beginRaw)
		if unq, uerr := strconv.Unquote(id); uerr == nil {
			id = unq
		}
		if id == "" {
			return "", &Error{Kind: ErrProtocol, Op: op, Detail: "missing upload id"}
		}
		for off := 0; off < len(data); off += chunkSize {
			if err := ctx.Err(); err != nil {
				return "", &Error{Kind: ErrCanceled, Op: op}
			}
			end := off + chunkSize
			if end > len(data) {
				end = len(data)
			}
			b64 := base64.StdEncoding.EncodeToString(data[off:end])
			if _, err := b.evalUpload(ctx, "upload_chunk", "return window.__deepmac.uploadChunk("+jsStringLit(id)+", "+jsStringLit(b64)+")"); err != nil {
				return "", err
			}
		}
		raw, err = b.evalUpload(ctx, "upload_finish", "return await window.__deepmac.uploadFinish("+jsStringLit(id)+")")
		if err != nil {
			return "", err
		}
	}
	if raw == "" || json.Unmarshal([]byte(raw), &r) != nil {
		return "", &Error{Kind: ErrProtocol, Op: op, Detail: "malformed upload reply"}
	}
	if err := envelopeError(op, r); err != nil {
		return "", err
	}
	if fid := findFileID(r.Data, 0); fid != "" {
		// Newly uploaded files start PENDING and are only accepted by
		// completion/edit once the server has parsed them.
		if err := b.waitFileReady(ctx, fid); err != nil {
			return "", err
		}
		return fid, nil
	}
	return "", &Error{Kind: ErrProtocol, Op: op, Detail: "missing file id"}
}

// evalUpload evaluates an upload helper expression and retries once after a
// transport-level failure. The bridge helper is cached per page generation;
// if the document reloaded underneath that cache, the first eval throws and
// we drop the cache before the retry so the helper is injected again. This
// never hides a real server/business error (those arrive as a valid reply).
func (b *BridgeTransport) evalUpload(ctx context.Context, op, expr string) (string, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if err := b.inject(ctx, op); err != nil {
			lastErr = err
			b.InvalidateHelper()
			continue
		}
		raw, err := b.evalString(ctx, op, expr)
		if err == nil {
			return raw, nil
		}
		lastErr = err
		b.InvalidateHelper()
	}
	if lastErr == nil {
		lastErr = &Error{Kind: ErrNetwork, Op: op, Detail: "page evaluation failed"}
	}
	return "", lastErr
}

// waitFileReady polls /api/v0/file/fetch_files until fid reaches SUCCESS or
// fails parsing. Other states (PENDING, PARSING, WAKING…) keep polling.
func (b *BridgeTransport) waitFileReady(ctx context.Context, fid string) error {
	const op = "upload_file"
	path := "/api/v0/file/fetch_files?file_ids=" + url.QueryEscape(fid)
	expr := "window.__deepmac.getJSON(" + jsStringLit(path) + ")"
	// Poll gently (350ms, ramping to 700ms). The parse state is advisory:
	// fetch_files can intermittently answer HTTP 200 with a transient
	// business/protocol error while the file is still being indexed. Those
	// responses are retried rather than surfacing as a failed attachment;
	// only auth/verification failures, cancellation/timeout, or a terminal
	// file state end the wait.
	delay := 350 * time.Millisecond
	for {
		r, err := b.callAPI(ctx, "fetch_files", expr)
		if err != nil {
			if ctx.Err() != nil {
				if ctx.Err() == context.DeadlineExceeded {
					return &Error{Kind: ErrTimeout, Op: op}
				}
				return &Error{Kind: ErrCanceled, Op: op}
			}
			switch KindOf(err) {
			case ErrAuth, ErrVerify, ErrCanceled, ErrTimeout:
				return err
			}
			select {
			case <-ctx.Done():
				if ctx.Err() == context.DeadlineExceeded {
					return &Error{Kind: ErrTimeout, Op: op}
				}
				return &Error{Kind: ErrCanceled, Op: op}
			case <-time.After(650 * time.Millisecond):
			}
			continue
		}
		var data struct {
			Files []struct {
				ID     flexString `json:"id"`
				Status string     `json:"status"`
			} `json:"files"`
		}
		if json.Unmarshal(r.Data, &data) == nil {
			for _, f := range data.Files {
				if f.ID.String() != fid {
					continue
				}
				switch strings.ToUpper(f.Status) {
				case "SUCCESS":
					return nil
				case "FAILED", "CONTENT_FILTER", "CONTENT_EMPTY":
					return &Error{Kind: ErrProtocol, Op: op, Detail: "file rejected: " + strings.ToLower(f.Status)}
				}
			}
		}
		select {
		case <-ctx.Done():
			if ctx.Err() == context.DeadlineExceeded {
				return &Error{Kind: ErrTimeout, Op: op}
			}
			return &Error{Kind: ErrCanceled, Op: op}
		case <-time.After(delay):
		}
		if delay < 700*time.Millisecond {
			delay += 175 * time.Millisecond
			if delay > 700*time.Millisecond {
				delay = 700 * time.Millisecond
			}
		}
	}
}

// findFileID walks a small JSON payload looking for the uploaded file id.
func findFileID(raw json.RawMessage, depth int) string {
	if len(raw) == 0 || depth > 4 {
		return ""
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	for _, k := range []string{"id", "file_id", "fileId"} {
		if v, ok := m[k]; ok {
			s := strings.TrimSpace(string(v))
			if s != "" && s != "null" {
				if s[0] == '"' {
					var str string
					if json.Unmarshal(v, &str) == nil && str != "" {
						return str
					}
				} else {
					var n json.Number
					if json.Unmarshal(v, &n) == nil && n.String() != "" {
						return n.String()
					}
					return s
				}
			}
		}
	}
	for _, k := range []string{"file", "biz_data", "data"} {
		if v, ok := m[k]; ok {
			if id := findFileID(v, depth+1); id != "" {
				return id
			}
		}
	}
	return ""
}

// TTSVoices implements VoiceProvider.
func (b *BridgeTransport) TTSVoices(ctx context.Context) ([]VoiceInfo, string, error) {
	expr := "window.__deepmac.getJSON(\"/api/v0/chat/tts/voices\")"
	r, err := b.callAPI(ctx, "tts_voices", expr)
	if err != nil {
		return nil, "", err
	}
	var data struct {
		Voices []struct {
			ID       flexString        `json:"voice_id"`
			NameI18n map[string]string `json:"name_i18n"`
			DescI18n map[string]string `json:"description_i18n"`
			Gender   string            `json:"gender"`
			IsDef    bool              `json:"is_default"`
		} `json:"voices"`
		DefaultVoice string `json:"default_voice_id"`
		CurrentVoice string `json:"current_voice_id"`
	}
	if json.Unmarshal(r.Data, &data) != nil {
		return nil, "", &Error{Kind: ErrProtocol, Op: "tts_voices", Detail: "unexpected voices payload"}
	}
	out := make([]VoiceInfo, 0, len(data.Voices))
	for _, v := range data.Voices {
		name := v.NameI18n["zh"]
		if name == "" {
			name = v.NameI18n["zh-CN"]
		}
		if name == "" {
			name = v.NameI18n["en"]
		}
		desc := v.DescI18n["zh"]
		if desc == "" {
			desc = v.DescI18n["en"]
		}
		out = append(out, VoiceInfo{ID: v.ID.String(), Name: name, Description: desc, Gender: v.Gender, IsDefault: v.IsDef})
	}
	return out, firstNonEmpty(data.CurrentVoice, data.DefaultVoice), nil
}

// SetVoice implements VoiceProvider.
func (b *BridgeTransport) SetVoice(ctx context.Context, voiceID string) error {
	body, _ := json.Marshal(map[string]string{"voice_id": voiceID})
	expr := "window.__deepmac.postJSON(\"/api/v0/chat/tts/voice\", " + string(body) + ")"
	_, err := b.callAPI(ctx, "set_voice", expr)
	return err
}

// ttsError maps a DeepSeek TTS finish code to a sanitized transport error.
func ttsError(code int) *Error {
	kind := ErrProtocol
	switch code {
	case 1, 3, 9, 10:
		kind = ErrServer
	case 4, 5:
		kind = ErrRateLimit
	}
	return &Error{Kind: kind, Op: "tts", Code: code, Detail: "server declined read-aloud"}
}

// Speak implements Synthesizer: it asks the logged-in page to open DeepSeek's
// TTS WebSocket for the assistant message and polls PCM packets back to Go.
func (b *BridgeTransport) Speak(ctx context.Context, sessionID, messageID string, onPCM func([]byte) error) error {
	const op = "tts"
	if strings.TrimSpace(sessionID) == "" || strings.TrimSpace(messageID) == "" {
		return &Error{Kind: ErrProtocol, Op: op, Detail: "missing session or message id"}
	}
	if err := b.inject(ctx, op); err != nil {
		return err
	}
	raw, err := b.evalString(ctx, "tts_ticket", "return await window.__deepmac.ttsTicket()")
	if err != nil {
		return err
	}
	var tk struct {
		OK     bool   `json:"ok"`
		Status int    `json:"status"`
		Code   int    `json:"code"`
		Net    bool   `json:"net"`
		Ticket string `json:"ticket"`
	}
	if raw == "" || json.Unmarshal([]byte(raw), &tk) != nil {
		return &Error{Kind: ErrProtocol, Op: op, Detail: "malformed tts ticket reply"}
	}
	if !tk.OK || tk.Ticket == "" {
		if tk.Net || tk.Status == 0 {
			return &Error{Kind: ErrNetwork, Op: op}
		}
		return ClassifyHTTP(op, tk.Status, tk.Code)
	}

	q := url.Values{}
	q.Set("chat_session_id", sessionID)
	q.Set("message_id", messageID)
	q.Set("ticket", tk.Ticket)
	q.Set("mode", "manual")
	q.Set("format", "pcm")
	base := b.ttsWSBase()
	if base == "" {
		base = "https://chat.deepseek.com"
	}
	u := strings.TrimRight(base, "/") + "/api/v0/chat/tts/?" + q.Encode()
	hdr := http.Header{}
	hdr.Set("Origin", "https://chat.deepseek.com")
	hdr.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15")
	hdr.Set("Accept-Language", "zh-CN,zh;q=0.9")
	if ck := b.ttsCookieHeader(); ck != "" {
		hdr.Set("Cookie", ck)
	}
	dctx, dcancel := context.WithTimeout(ctx, 12*time.Second)
	conn, _, derr := websocket.Dial(dctx, u, &websocket.DialOptions{HTTPHeader: hdr})
	dcancel()
	if derr != nil {
		if ctx.Err() != nil {
			return &Error{Kind: ErrCanceled, Op: op}
		}
		return &Error{Kind: ErrNetwork, Op: op, Detail: "websocket dial failed"}
	}
	defer conn.CloseNow()
	// Closing the socket unblocks Read as soon as playback is cancelled.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.CloseNow()
		case <-done:
		}
	}()

	lastSeq := int64(-1)
	received := int64(0)
	var lastAck time.Time
	finished := false
	for {
		typ, data, rerr := conn.Read(ctx)
		if rerr != nil {
			if finished {
				return nil
			}
			if ctx.Err() != nil {
				if ctx.Err() == context.DeadlineExceeded {
					return &Error{Kind: ErrTimeout, Op: op}
				}
				return &Error{Kind: ErrCanceled, Op: op}
			}
			return &Error{Kind: ErrNetwork, Op: op, Detail: "websocket closed"}
		}
		if typ == websocket.MessageText {
			var ev struct {
				Event string `json:"event"`
				Code  int    `json:"code"`
				Msg   string `json:"msg"`
			}
			if json.Unmarshal(data, &ev) != nil {
				continue
			}
			switch ev.Event {
			case "ready":
				lastAck = time.Time{}
			case "finish":
				if ev.Code != 0 {
					return ttsError(ev.Code)
				}
				finished = true
				return nil
			}
			continue
		}
		// Binary frame: 4-byte big-endian sequence number + s16le mono PCM.
		if typ != websocket.MessageBinary || len(data) <= 4 {
			continue
		}
		seq := int64(binary.BigEndian.Uint32(data[:4]))
		if seq <= lastSeq {
			continue
		}
		lastSeq = seq
		received++
		if onPCM != nil {
			if werr := onPCM(data[4:]); werr != nil {
				return werr
			}
		}
		if time.Since(lastAck) >= time.Second {
			lastAck = time.Now()
			ack, _ := json.Marshal(map[string]any{
				"event": "ack", "received_seq": received, "played_seq": received,
			})
			wctx, wcancel := context.WithTimeout(ctx, 2*time.Second)
			_ = conn.Write(wctx, websocket.MessageText, ack)
			wcancel()
		}
	}
}
