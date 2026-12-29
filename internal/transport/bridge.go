package transport

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"deepmac/internal/model"
)

// EvalFunc evaluates JavaScript in the logged-in DeepSeek page and returns the
// decoded result. The UI layer supplies a thin adapter over *mygo.Page so this
// package never imports a UI framework.
type EvalFunc func(ctx context.Context, code string) (any, error)

// BridgeMetrics counts Bridge activity without storing request or response
// values. It is safe to read from another goroutine.
type BridgeMetrics struct {
	Calls        atomic.Int64
	Retries      atomic.Int64
	Injections   atomic.Int64
	NetworkFails atomic.Int64
	LastCallMs   atomic.Int64
}

// retryPolicy is the exponential backoff for transient errors. 429 and 403
// wait longer than an ordinary 5xx. Auth and protocol errors are never
// retried because they are definitive answers from the server.
const (
	maxAttempts      = 3
	baseBackoff      = 400 * time.Millisecond
	rateLimitBackoff = 1200 * time.Millisecond
	maxBackoff       = 8 * time.Second
)

// BridgeTransport sends every DeepSeek API request from inside the logged-in
// WebKit page via window.__deepmac (see bridgeHelperJS). Cookies, tokens and
// browser environment never enter Go.
type BridgeTransport struct {
	mu        sync.RWMutex
	ev        EvalFunc
	gen       atomic.Int64
	injectMu  sync.Mutex
	helperGen atomic.Int64
	Metrics   BridgeMetrics
	cookie    string // transient Cookie header for the native TTS WebSocket
	ttsBase   string // test override for the TTS websocket base (empty = chat.deepseek.com)
}

// NewBridge returns a BridgeTransport with no page attached yet. Call Attach
// once the login/bridge web view exists.
func NewBridge() *BridgeTransport {
	b := &BridgeTransport{}
	b.helperGen.Store(-1)
	return b
}

// Name implements Transport.
func (b *BridgeTransport) Name() string { return "bridge" }

// Attach sets (or replaces) the evaluator of the logged-in page.
func (b *BridgeTransport) Attach(ev EvalFunc) {
	b.mu.Lock()
	b.ev = ev
	b.mu.Unlock()
	b.gen.Add(1)
}

// Detach removes the evaluator, e.g. when the login window is destroyed.
func (b *BridgeTransport) Detach() {
	b.mu.Lock()
	b.ev = nil
	b.mu.Unlock()
	b.gen.Add(1)
}

// SetTTSAuth stores the Cookie header used by the native read-aloud socket.
// It is called on the UI thread right before playback starts.
func (b *BridgeTransport) SetTTSAuth(cookieHeader string) {
	b.mu.Lock()
	b.cookie = cookieHeader
	b.mu.Unlock()
}

func (b *BridgeTransport) ttsCookieHeader() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.cookie
}

func (b *BridgeTransport) ttsWSBase() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.ttsBase
}

// Attached reports whether an evaluator is available.
func (b *BridgeTransport) Attached() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.ev != nil
}

func (b *BridgeTransport) evaluator() EvalFunc {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.ev
}

func (b *BridgeTransport) evalString(ctx context.Context, op, code string) (string, error) {
	ev := b.evaluator()
	if ev == nil {
		return "", &Error{Kind: ErrNetwork, Op: op, Detail: "bridge page not attached"}
	}
	start := time.Now()
	v, err := ev(ctx, code)
	b.Metrics.Calls.Add(1)
	b.Metrics.LastCallMs.Store(time.Since(start).Milliseconds())
	if err != nil {
		if ctx.Err() == context.Canceled || errors.Is(err, context.Canceled) {
			return "", &Error{Kind: ErrCanceled, Op: op}
		}
		if ctx.Err() == context.DeadlineExceeded || errors.Is(err, context.DeadlineExceeded) {
			return "", &Error{Kind: ErrTimeout, Op: op}
		}
		b.Metrics.NetworkFails.Add(1)
		return "", &Error{Kind: ErrNetwork, Op: op, Detail: "page evaluation failed"}
	}
	switch x := v.(type) {
	case string:
		return x, nil
	case nil:
		return "", nil
	default:
		raw, merr := json.Marshal(x)
		if merr != nil {
			return "", &Error{Kind: ErrProtocol, Op: op, Detail: "unexpected page result"}
		}
		return string(raw), nil
	}
}

// inject ensures window.__deepmac v12 is installed in the current page.
// Injecting the full helper is tens of kilobytes of JS, so remember which page
// generation already has it: ordinary calls skip re-sending the helper and go
// straight to their own expression. Attach/Detach bump gen, and appui calls
// InvalidateHelper when it replaces or navigates the bridge document.
func (b *BridgeTransport) inject(ctx context.Context, op string) error {
	g := b.gen.Load()
	if b.helperGen.Load() == g {
		return nil
	}
	b.injectMu.Lock()
	defer b.injectMu.Unlock()
	g = b.gen.Load()
	if b.helperGen.Load() == g {
		return nil
	}
	if _, err := b.evalString(ctx, op, "return "+bridgeHelperJS); err != nil {
		return err
	}
	b.Metrics.Injections.Add(1)
	b.helperGen.Store(g)
	return nil
}

// InvalidateHelper marks the page helper as missing after the WebView
// navigates or reloads its document. The next bridge call re-injects it.
func (b *BridgeTransport) InvalidateHelper() {
	b.helperGen.Store(-1)
}

// jsReply is the common envelope returned by every window.__deepmac call.
type jsReply struct {
	Status          int             `json:"status"`
	Net             bool            `json:"net"`
	Code            int             `json:"code"`
	Msg             string          `json:"msg"`
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	Picture         string          `json:"picture"`
	Data            json.RawMessage `json:"data"`
	Challenge       json.RawMessage `json:"challenge"`
	VerifyChallenge *Challenge      `json:"verify_challenge"`
	Events          []jsEvent       `json:"events"`
	Done            bool            `json:"done"`
	Missing         bool            `json:"missing"`
	Verify          bool            `json:"verify"`
	WAF             string          `json:"waf"`
}

type jsEvent struct {
	T               string           `json:"t"`
	I               int              `json:"i"`
	Typ             string           `json:"typ"`
	Op              string           `json:"op"`
	V               json.RawMessage  `json:"v"`
	ResponseID      string           `json:"response_id"`
	RequestID       string           `json:"request_id"`
	ModelType       string           `json:"model_type"`
	ID              string           `json:"id"`
	ParentID        string           `json:"parent_id"`
	Fragments       []model.Fragment `json:"fragments"`
	Status          int              `json:"status"`
	Code            int              `json:"code"`
	Msg             string           `json:"msg"`
	Net             bool             `json:"net"`
	Click           string           `json:"click"`
	Reason          string           `json:"reason"`
	Fin             string           `json:"fin"`
	Clear           bool             `json:"clear"`
	Verify          bool             `json:"verify"`
	VerifyChallenge *Challenge       `json:"verify_challenge"`
	WAF             string           `json:"waf"`
	F               json.RawMessage  `json:"f"`
}

// callOnce injects the helper (if needed) and invokes one helper expression.
func (b *BridgeTransport) callOnce(ctx context.Context, op, expr string) (jsReply, error) {
	if err := b.inject(ctx, op); err != nil {
		return jsReply{}, err
	}
	raw, err := b.evalString(ctx, op, "return await "+expr)
	if err != nil {
		// If the document navigated underneath a cached helper, drop the
		// cached flag so the next call re-injects instead of staying broken.
		b.InvalidateHelper()
		return jsReply{}, err
	}
	var r jsReply
	if raw == "" || json.Unmarshal([]byte(raw), &r) != nil {
		return jsReply{}, &Error{Kind: ErrProtocol, Op: op, Detail: "malformed bridge reply"}
	}
	return r, nil
}

func retryable(err error) bool {
	switch KindOf(err) {
	case ErrRateLimit, ErrServer, ErrNetwork:
		return true
	}
	return false
}

func backoffDelay(attempt int, err error) time.Duration {
	base := baseBackoff
	if KindOf(err) == ErrRateLimit {
		base = rateLimitBackoff
	}
	d := base << attempt
	if d > maxBackoff {
		d = maxBackoff
	}
	return d + time.Duration(rand.Int64N(int64(d/4)+1))
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// callAPI runs a helper expression with retry/backoff for transient failures
// and converts an error envelope into a sanitized *Error.
func (b *BridgeTransport) callAPI(ctx context.Context, op, expr string) (jsReply, error) {
	var last error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			b.Metrics.Retries.Add(1)
			if err := sleepCtx(ctx, backoffDelay(attempt-1, last)); err != nil {
				if ctx.Err() == context.DeadlineExceeded {
					return jsReply{}, &Error{Kind: ErrTimeout, Op: op}
				}
				return jsReply{}, &Error{Kind: ErrCanceled, Op: op}
			}
		}
		r, err := b.callOnce(ctx, op, expr)
		if err != nil {
			last = err
			if !retryable(err) {
				return jsReply{}, err
			}
			continue
		}
		if err := envelopeError(op, r); err != nil {
			last = err
			if !retryable(err) {
				return jsReply{}, err
			}
			continue
		}
		return r, nil
	}
	if last == nil {
		last = &Error{Kind: ErrUnknown, Op: op}
	}
	return jsReply{}, last
}

// envelopeError converts the HTTP-like status in a helper reply into a
// sanitized error, or nil on success (2xx with biz_code 0).
func envelopeError(op string, r jsReply) error {
	if r.Net || r.Status == 0 {
		return &Error{Kind: ErrNetwork, Op: op}
	}
	verify := r.Verify || r.VerifyChallenge != nil || r.WAF != "" || r.Code == 40303 || r.Code == 40304
	if r.Status >= 200 && r.Status < 300 {
		switch {
		case r.Code == 0 && !verify:
			return nil
		case op == "fetch_history" && r.Code == 1:
			// HistoryMessagesErrorCode.INVALID_SESSION_ID is handled by the
			// caller as an invalid/gone session, not as a transport failure.
			return nil
		case AuthCodeSet[r.Code]:
			return &Error{Kind: ErrAuth, Op: op, Status: r.Status, Code: r.Code}
		case verify:
			return &Error{Kind: ErrVerify, Op: op, Status: r.Status, Code: r.Code, Verify: true, Challenge: r.VerifyChallenge, ServerMsg: CleanServerMsg(r.Msg)}
		default:
			return &Error{Kind: ErrProtocol, Op: op, Status: r.Status, Code: r.Code, Detail: "business error", ServerMsg: CleanServerMsg(r.Msg)}
		}
	}
	e := ClassifyHTTP(op, r.Status, r.Code)
	if verify {
		e.Verify = true
		e.Challenge = r.VerifyChallenge
	}
	e.ServerMsg = CleanServerMsg(r.Msg)
	return e
}

func jsStringLit(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// CurrentUser implements Transport.
func (b *BridgeTransport) CurrentUser(ctx context.Context) (model.User, error) {
	r, err := b.callAPI(ctx, "current_user", "window.__deepmac.current()")
	if err != nil {
		return model.User{}, err
	}
	if r.ID == "" {
		return model.User{}, &Error{Kind: ErrAuth, Op: "current_user", Status: r.Status, Code: r.Code}
	}
	return model.User{ID: r.ID, Name: r.Name, AvatarURL: r.Picture}, nil
}

// FetchAvatarBytes downloads a small image through the logged-in page as a
// fallback when Go's direct image request fails. Only image bytes cross back;
// no URL, token or header is ever placed in an error or log.
func (b *BridgeTransport) FetchAvatarBytes(ctx context.Context, rawURL string) ([]byte, error) {
	const op = "avatar"
	if err := b.inject(ctx, op); err != nil {
		return nil, err
	}
	raw, err := b.evalString(ctx, op, "return await window.__deepmac.image("+jsStringLit(rawURL)+")")
	if err != nil {
		return nil, err
	}
	var r struct {
		OK  bool   `json:"ok"`
		B64 string `json:"b64"`
	}
	if json.Unmarshal([]byte(raw), &r) != nil {
		return nil, &Error{Kind: ErrProtocol, Op: op, Detail: "malformed image reply"}
	}
	if !r.OK || r.B64 == "" {
		return nil, &Error{Kind: ErrNetwork, Op: op, Detail: "image unavailable"}
	}
	if len(r.B64) > 6<<20 {
		return nil, &Error{Kind: ErrProtocol, Op: op, Detail: "image too large"}
	}
	data, err := base64.StdEncoding.DecodeString(r.B64)
	if err != nil {
		return nil, &Error{Kind: ErrProtocol, Op: op, Detail: "bad image encoding"}
	}
	return data, nil
}

// FetchSessions implements Transport. cursor == nil asks for the newest page;
// otherwise it pages with lte_cursor (older than the cursor).
func (b *BridgeTransport) FetchSessions(ctx context.Context, cursor *model.Cursor, limit int) (SessionPage, error) {
	if limit <= 0 {
		limit = 60
	}
	q := url.Values{}
	q.Set("count", strconv.Itoa(limit))
	q.Set("mode", "lte")
	if cursor != nil && cursor.Set {
		q.Set("lte_cursor.pinned", strconv.FormatBool(cursor.Pinned))
		q.Set("lte_cursor.updated_at", strconv.FormatFloat(cursor.UpdatedAt, 'f', -1, 64))
	} else {
		q.Set("lte_cursor.pinned", "false")
	}
	expr := "window.__deepmac.sessions(" + jsStringLit(q.Encode()) + ")"
	r, err := b.callAPI(ctx, "fetch_sessions", expr)
	if err != nil {
		return SessionPage{}, err
	}
	var data struct {
		Sessions []struct {
			ID        flexString `json:"id"`
			Title     string     `json:"title"`
			UpdatedAt float64    `json:"updated_at"`
			Pinned    bool       `json:"pinned"`
			ModelType string     `json:"model_type"`
		} `json:"chat_sessions"`
		HasMore bool `json:"has_more"`
	}
	if err := json.Unmarshal(r.Data, &data); err != nil {
		return SessionPage{}, &Error{Kind: ErrProtocol, Op: "fetch_sessions", Detail: "unexpected session payload"}
	}
	out := SessionPage{HasMore: data.HasMore}
	for _, s := range data.Sessions {
		id := s.ID.String()
		if id == "" {
			continue
		}
		out.Sessions = append(out.Sessions, model.Session{
			ID:        id,
			Title:     s.Title,
			UpdatedAt: toMillis(s.UpdatedAt),
			Pinned:    s.Pinned,
			ModelType: s.ModelType,
		})
	}
	if out.HasMore && len(out.Sessions) > 0 {
		last := out.Sessions[len(out.Sessions)-1]
		out.Next = &model.Cursor{Pinned: last.Pinned, UpdatedAt: cursorSeconds(last.UpdatedAt), Set: true}
	}
	return out, nil
}

// cursorSeconds returns the value sent as lte_cursor.updated_at. The web
// client stores seconds at this point (it divides millisecond timestamps by
// 1e3 before creating the cursor).
func cursorSeconds(ms int64) float64 {
	return float64(ms) / 1000.0
}

// toMillis accepts DeepSeek's fractional-second timestamps (e.g. 1734567890.123)
// as well as pre-scaled millisecond numbers.
func toMillis(v float64) int64 {
	if v <= 0 {
		return 0
	}
	if v < 1e11 { // seconds, possibly fractional
		return int64(math.Round(v * 1000))
	}
	return int64(math.Round(v))
}

// flexString decodes an ID that DeepSeek sends as either a JSON string or a
// JSON number (chat_session ids are UUID strings; message ids are integers).
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || string(b) == "null" {
		*f = ""
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	*f = flexString(strings.TrimSpace(string(b)))
	return nil
}

func (f flexString) String() string { return string(f) }

// flexInt64 decodes an integer sent as a JSON number, numeric string or null.
type flexInt64 int64

func (f *flexInt64) UnmarshalJSON(b []byte) error {
	t := strings.TrimSpace(string(b))
	if t == "" || t == "null" {
		*f = 0
		return nil
	}
	t = strings.Trim(t, `"`)
	if v, err := strconv.ParseInt(t, 10, 64); err == nil {
		*f = flexInt64(v)
		return nil
	}
	if v, err := strconv.ParseFloat(t, 64); err == nil {
		*f = flexInt64(int64(v))
		return nil
	}
	*f = 0
	return nil
}

// parseFeedback extracts "LIKE"/"DISLIKE" from the server's feedback field,
// which may be a string, {feedback_type: "..."} or null. The wire values are
// GOOD / BAD and are normalized to the local LIKE / DISLIKE constants.
func parseFeedback(raw json.RawMessage) string {
	t := strings.TrimSpace(string(raw))
	if t == "" || t == "null" {
		return ""
	}
	v := ""
	if t[0] == '"' {
		var s string
		_ = json.Unmarshal(raw, &s)
		v = strings.ToUpper(strings.TrimSpace(s))
	} else {
		var obj struct {
			FeedbackType string `json:"feedback_type"`
		}
		if json.Unmarshal(raw, &obj) == nil {
			v = strings.ToUpper(strings.TrimSpace(obj.FeedbackType))
		}
	}
	switch v {
	case "GOOD":
		return model.FeedbackLike
	case "BAD":
		return model.FeedbackDislike
	}
	return v
}

// historyBiz is the biz_data of /api/v0/chat/history_messages.
type historyBiz struct {
	ChatSession struct {
		ID               flexString `json:"id"`
		Title            string     `json:"title"`
		UpdatedAt        float64    `json:"updated_at"`
		ModelType        string     `json:"model_type"`
		CurrentMessageID flexString `json:"current_message_id"`
	} `json:"chat_session"`
	ChatMessages []struct {
		MessageID      flexString       `json:"message_id"`
		ParentID       flexString       `json:"parent_id"`
		Role           string           `json:"role"`
		Status         string           `json:"status"`
		Fragments      []model.Fragment `json:"fragments"`
		InsertedAt     float64          `json:"inserted_at"`
		Thinking       bool             `json:"thinking_enabled"`
		Search         bool             `json:"search_enabled"`
		Error          string           `json:"error"`
		Feedback       json.RawMessage  `json:"feedback"`
		BanEdit        bool             `json:"ban_edit"`
		BanRegenerate  bool             `json:"ban_regenerate"`
		TokenUsage     flexInt64        `json:"accumulated_token_usage"`
		UsageBreakdown json.RawMessage  `json:"usage_breakdown"`
		SearchTrigger  bool             `json:"search_triggered"`
	} `json:"chat_messages"`
	CurrentMessageID flexString `json:"current_message_id"`
}

// FetchHistory implements Transport.
func (b *BridgeTransport) FetchHistory(ctx context.Context, sessionID string) (History, error) {
	if strings.TrimSpace(sessionID) == "" {
		return History{}, &Error{Kind: ErrProtocol, Op: "fetch_history", Detail: "empty session id"}
	}
	expr := "window.__deepmac.history(" + jsStringLit(sessionID) + ")"
	r, err := b.callAPI(ctx, "fetch_history", expr)
	if err != nil {
		return History{}, err
	}
	if r.Code == 1 { // HistoryMessagesErrorCode.INVALID_SESSION_ID
		return History{Invalid: true}, nil
	}
	var hb historyBiz
	if err := json.Unmarshal(r.Data, &hb); err != nil {
		return History{}, &Error{Kind: ErrProtocol, Op: "fetch_history", Detail: "unexpected history payload"}
	}
	h := History{
		Session: model.Session{
			ID:        firstNonEmpty(hb.ChatSession.ID.String(), sessionID),
			Title:     hb.ChatSession.Title,
			UpdatedAt: toMillis(hb.ChatSession.UpdatedAt),
			ModelType: hb.ChatSession.ModelType,
		},
		CurrentMsgID: firstNonEmpty(hb.ChatSession.CurrentMessageID.String(), hb.CurrentMessageID.String()),
	}
	for _, m := range hb.ChatMessages {
		role := model.RoleAssistant
		if strings.EqualFold(m.Role, "USER") {
			role = model.RoleUser
		}
		st := model.StatusOK
		completed := false
		switch strings.ToUpper(m.Status) {
		case "FINISHED", "OK", "":
			st = model.StatusOK
			// The server marks a message FINISHED only once the answer is
			// complete. Remembering that stops the client from mistaking a
			// finished historical answer for a cut-off one (and from offering
			// 继续生成 / calling /chat/continue, which answers "invalid message
			// status").
			completed = role == model.RoleAssistant
		case "WIP":
			st = model.StatusOK
		case "INCOMPLETE":
			st = model.StatusStopped
		case "TIMEOUT":
			st = model.StatusTimeout
		case "CONTENT_FILTER":
			st = model.StatusFiltered
		}
		frags := m.Fragments
		if frags == nil {
			frags = []model.Fragment{}
		}
		msg := model.Message{
			ID:                    m.MessageID.String(),
			ParentID:              m.ParentID.String(),
			Role:                  role,
			Status:                st,
			Fragments:             frags,
			CreatedAt:             toMillis(m.InsertedAt),
			Error:                 m.Error,
			Feedback:              parseFeedback(m.Feedback),
			BanEdit:               m.BanEdit,
			BanRegenerate:         m.BanRegenerate,
			AccumulatedTokenUsage: int64(m.TokenUsage),
			Completed:             completed,
			ThinkingEnabled:       m.Thinking,
			SearchEnabled:         m.Search,
			SearchTriggered:       m.SearchTrigger,
		}
		if ub := strings.TrimSpace(string(m.UsageBreakdown)); ub != "" && ub != "null" {
			msg.UsageBreakdown = append(json.RawMessage(nil), m.UsageBreakdown...)
		}
		h.Messages = append(h.Messages, msg)
	}
	return h, nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// CreateSession implements Transport.
func (b *BridgeTransport) CreateSession(ctx context.Context) (model.Session, error) {
	r, err := b.callAPI(ctx, "create_session", "window.__deepmac.createSession()")
	if err != nil {
		return model.Session{}, err
	}
	var data struct {
		ChatSession struct {
			ID        string  `json:"id"`
			Title     string  `json:"title"`
			UpdatedAt float64 `json:"updated_at"`
			Pinned    bool    `json:"pinned"`
			ModelType string  `json:"model_type"`
		} `json:"chat_session"`
	}
	if err := json.Unmarshal(r.Data, &data); err != nil || data.ChatSession.ID == "" {
		return model.Session{}, &Error{Kind: ErrProtocol, Op: "create_session", Detail: "missing chat_session"}
	}
	cs := data.ChatSession
	return model.Session{
		ID:        cs.ID,
		Title:     cs.Title,
		UpdatedAt: toMillis(cs.UpdatedAt),
		Pinned:    cs.Pinned,
		ModelType: cs.ModelType,
	}, nil
}

// DeleteSession implements Transport.
func (b *BridgeTransport) DeleteSession(ctx context.Context, sessionID string) error {
	expr := "window.__deepmac.deleteSession(" + jsStringLit(sessionID) + ")"
	_, err := b.callAPI(ctx, "delete_session", expr)
	return err
}

// RenameSession implements Transport.
func (b *BridgeTransport) RenameSession(ctx context.Context, sessionID, title string) error {
	expr := "window.__deepmac.renameSession(" + jsStringLit(sessionID) + ", " + jsStringLit(title) + ")"
	_, err := b.callAPI(ctx, "rename_session", expr)
	return err
}

// Logout implements Transport. The app only calls it after explicit user
// confirmation; clearing cached content is the caller's decision.
func (b *BridgeTransport) Logout(ctx context.Context) error {
	_, err := b.callAPI(ctx, "logout", "window.__deepmac.logout()")
	return err
}

// PoWChallenge fetches a fresh DeepSeekHashV1 challenge for targetPath.
func (b *BridgeTransport) PoWChallenge(ctx context.Context, targetPath string) (PowChallenge, error) {
	expr := "window.__deepmac.powChallenge(" + jsStringLit(targetPath) + ")"
	r, err := b.callAPI(ctx, "pow_challenge", expr)
	if err != nil {
		return PowChallenge{}, err
	}
	var c PowChallenge
	if len(r.Challenge) == 0 || json.Unmarshal(r.Challenge, &c) != nil {
		return PowChallenge{}, &Error{Kind: ErrPoW, Op: "pow_challenge", Detail: "missing challenge"}
	}
	if c.Algorithm == "" {
		c.Algorithm = "DeepSeekHashV1"
	}
	c.TargetPath = targetPath
	if c.Challenge == "" || c.Salt == "" || c.Difficulty <= 0 {
		return PowChallenge{}, &Error{Kind: ErrPoW, Op: "pow_challenge", Detail: "incomplete challenge"}
	}
	return c, nil
}

// SetChallengeResponse stores the encoded x-ds-challenge-response produced by
// a completed captcha in the page helper. The next stream request consumes it
// once, matching the web client's replay of the refused request.
func (b *BridgeTransport) SetChallengeResponse(ctx context.Context, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil
	}
	if err := b.inject(ctx, "challenge_response"); err != nil {
		return err
	}
	_, err := b.evalString(ctx, "challenge_response", "return await window.__deepmac.setChallengeResponse("+jsStringLit(token)+")")
	return err
}

// completionBody builds the JSON object posted to /api/v0/chat/completion.
func completionBody(req CompletionRequest) ([]byte, error) {
	refIDs := req.RefFileIDs
	if refIDs == nil {
		refIDs = []string{}
	}
	body := map[string]any{
		"chat_session_id":   req.SessionID,
		"parent_message_id": nil,
		"prompt":            req.Prompt,
		"ref_file_ids":      refIDs,
		"thinking_enabled":  req.Thinking,
		"search_enabled":    req.Search,
		"source":            nil,
		"action":            nil,
		"preempt":           req.Preempt,
	}
	if req.ParentMessageID != "" {
		// The web API rejects a stringified numeric parent id with HTTP 422;
		// message ids are integers, so send them as JSON numbers and keep
		// non-numeric ids as strings.
		if n, perr := strconv.ParseInt(req.ParentMessageID, 10, 64); perr == nil {
			body["parent_message_id"] = n
		} else {
			body["parent_message_id"] = req.ParentMessageID
		}
	}
	if req.ModelType != "" {
		body["model_type"] = req.ModelType
	}
	return json.Marshal(body)
}

// Complete implements Transport. It returns a Stream immediately; the PoW
// challenge, solution and SSE fetch happen in the stream's goroutine so the
// caller (and the UI) never blocks.
func (b *BridgeTransport) Complete(ctx context.Context, req CompletionRequest) (Stream, error) {
	if strings.TrimSpace(req.SessionID) == "" {
		return nil, &Error{Kind: ErrProtocol, Op: "complete", Detail: "missing session id"}
	}
	body, err := completionBody(req)
	if err != nil {
		return nil, &Error{Kind: ErrProtocol, Op: "complete", Detail: "encode request"}
	}
	return b.newStream(ctx, "/api/v0/chat/completion", body, req.SessionID), nil
}

// newStream starts a page-side SSE stream against path. The PoW challenge is
// requested only for completion-like endpoints (see streamPowTarget) so callers
// never need to know about it.
func (b *BridgeTransport) newStream(ctx context.Context, path string, body []byte, sessionID string) *bridgeStream {
	sctx, cancel := context.WithCancel(ctx)
	s := &bridgeStream{
		b:         b,
		ctx:       sctx,
		cancel:    cancel,
		events:    make(chan StreamEvent, 512),
		done:      make(chan struct{}),
		body:      body,
		sessionID: sessionID,
		path:      path,
		op:        streamOp(path),
	}
	go s.run()
	return s
}

// streamPoWTarget mirrors the web client's "completion_like" PoW scene:
// /chat/completion, /chat/regenerate and /chat/edit_message all solve a
// challenge whose target_path is /api/v0/chat/completion. The web client sends
// /chat/continue without an X-DS-PoW-Response header at all, so we do the same
// instead of asking for a challenge with the continue path as its target.
func streamPoWTarget(path string) (string, bool) {
	switch path {
	case "/api/v0/chat/continue":
		return "", false
	case "/api/v0/chat/completion", "/api/v0/chat/regenerate", "/api/v0/chat/edit_message":
		return "/api/v0/chat/completion", true
	default:
		return path, true
	}
}

// streamOp names the operation for sanitized errors so the service layer can
// tell a completion refusal apart from a continue/regenerate rejection.
func streamOp(path string) string {
	switch path {
	case "/api/v0/chat/continue":
		return "continue"
	case "/api/v0/chat/regenerate":
		return "regenerate"
	case "/api/v0/chat/edit_message":
		return "edit_message"
	default:
		return "stream"
	}
}

// StopStream implements Transport: it asks the page to stop generating and
// posts /api/v0/chat/stop_stream when the response message id is known.
func (b *BridgeTransport) StopStream(ctx context.Context, sessionID, responseMessageID string) error {
	if strings.TrimSpace(sessionID) == "" {
		return nil
	}
	if responseMessageID != "" {
		body, _ := json.Marshal(map[string]string{
			"chat_session_id": sessionID,
			"message_id":      responseMessageID,
		})
		expr := "window.__deepmac.postJSON(\"/api/v0/chat/stop_stream\", " + string(body) + ")"
		_, err := b.callAPI(ctx, "stop_stream", expr)
		return err
	}
	return nil
}

// bridgeStream is one in-flight completion executed inside the page.
type bridgeStream struct {
	b         *BridgeTransport
	ctx       context.Context
	cancel    context.CancelFunc
	events    chan StreamEvent
	done      chan struct{}
	body      []byte
	sessionID string
	path      string
	op        string // sanitized error op: stream | continue | regenerate | edit_message

	mu         sync.Mutex
	jsID       string
	responseID string
	stopped    bool
	closed     bool
	closeOnce  sync.Once
}

func (s *bridgeStream) Events() <-chan StreamEvent { return s.events }

func (s *bridgeStream) emit(ev StreamEvent) bool {
	select {
	case s.events <- ev:
		return true
	case <-s.ctx.Done():
		return false
	}
}

func (s *bridgeStream) finish() {
	s.events <- StreamEvent{Kind: EvEnd}
	close(s.events)
	close(s.done)
}

func (s *bridgeStream) run() {
	defer s.finish()
	defer func() {
		if r := recover(); r != nil {
			s.emitError("stream", fmt.Errorf("stream panic recovered: %v", r))
		}
	}()

	target := s.path
	if target == "" {
		target = "/api/v0/chat/completion"
	}
	powTarget, needPow := streamPoWTarget(target)
	header := ""
	if needPow {
		// 1. Challenge (retried with backoff by callAPI).
		ch, err := s.b.PoWChallenge(s.ctx, powTarget)
		if err != nil {
			s.emitError("pow_challenge", err)
			return
		}
		if s.ctx.Err() != nil {
			return
		}
		// 2. Solve locally; cancellable only between attempts because the solver
		// is a tight loop bounded by difficulty.
		answer, err := SolvePow(ch)
		if err != nil {
			s.emit(StreamEvent{Kind: EvError, Err: &Error{Kind: ErrPoW, Op: "pow_solve", Detail: "no solution"}})
			return
		}
		if s.ctx.Err() != nil {
			return
		}
		header, err = PowHeaderWithAnswer(ch, powTarget, answer)
		if err != nil {
			s.emit(StreamEvent{Kind: EvError, Err: &Error{Kind: ErrPoW, Op: "pow_header", Detail: "encode header"}})
			return
		}
	}

	// 3. Start the page-side SSE fetch.
	if err := s.b.inject(s.ctx, "start_completion"); err != nil {
		s.emitError("start_completion", err)
		return
	}
	expr := "window.__deepmac.startStream(" + jsStringLit(target) + ", " + string(s.body) + ", " + jsStringLit(header) + ")"
	raw, err := s.b.evalString(s.ctx, "start_completion", "return await "+expr)
	if err != nil {
		s.emitError("start_completion", err)
		return
	}
	id := strings.TrimSpace(raw)
	// Eval decodes the JSON string, but the helper returns the id as a plain
	// JS string; tolerate a quoted "12" form too.
	if unq, uerr := strconv.Unquote(id); uerr == nil {
		id = unq
	}
	if id == "" {
		s.emit(StreamEvent{Kind: EvError, Err: &Error{Kind: ErrProtocol, Op: "start_completion", Detail: "missing stream id"}})
		return
	}
	s.mu.Lock()
	s.jsID = id
	stopped := s.stopped
	s.mu.Unlock()
	if stopped {
		s.abortPage()
		return
	}

	// 4. Poll semantic events out of the page until done. The cadence keeps
	// the text stream smooth (~45 Hz while tokens arrive, well above what
	// the eye resolves) while roughly halving the number of page script
	// evaluations compared to a 12 ms loop: every poll allocates JS objects
	// in the page, and JSC heap pressure is what can trap WebKit's collector
	// during long sessions.
	interval := 26 * time.Millisecond
	gotClose := false
	for {
		if s.ctx.Err() != nil {
			return
		}
		r, err := s.poll(id)
		if err != nil {
			if s.ctx.Err() != nil {
				return
			}
			s.emitError("poll_stream", err)
			return
		}
		if len(r.Events) == 0 && !r.Done {
			interval += 6 * time.Millisecond
			if interval > 60*time.Millisecond {
				interval = 60 * time.Millisecond
			}
		} else {
			interval = 22 * time.Millisecond
		}
		for _, je := range r.Events {
			ev, ok := s.convertEvent(je)
			if !ok {
				continue
			}
			if ev.Kind == EvClose {
				gotClose = true
			}
			if !s.emit(ev) {
				return
			}
		}
		if r.Done {
			if gotClose {
				// EvClose already told the service the stream ended; EvEnd follows.
			}
			return
		}
		if err := sleepCtx(s.ctx, interval); err != nil {
			return
		}
	}
}

// poll reads queued events from the page without re-injecting the helper.
func (s *bridgeStream) poll(id string) (jsReply, error) {
	raw, err := s.b.evalString(s.ctx, "poll_stream", "return await window.__deepmac.pollStream("+jsStringLit(id)+")")
	if err != nil {
		return jsReply{}, err
	}
	var r jsReply
	if raw == "" || json.Unmarshal([]byte(raw), &r) != nil {
		return jsReply{}, &Error{Kind: ErrProtocol, Op: "poll_stream", Detail: "malformed poll reply"}
	}
	if r.Missing {
		r.Done = true
	}
	return r, nil
}

func (s *bridgeStream) emitError(op string, err error) {
	te, ok := err.(*Error)
	if !ok {
		te = &Error{Kind: KindOf(err), Op: op}
	}
	if te.Kind == ErrCanceled {
		return
	}
	if te.Op == "" {
		te.Op = op
	}
	s.emit(StreamEvent{Kind: EvError, Err: te})
}

func (s *bridgeStream) convertEvent(je jsEvent) (StreamEvent, bool) {
	switch je.T {
	case "ready":
		s.mu.Lock()
		if je.ResponseID != "" {
			s.responseID = je.ResponseID
		}
		s.mu.Unlock()
		return StreamEvent{Kind: EvReady, ResponseID: je.ResponseID, RequestID: je.RequestID, ModelType: je.ModelType}, true
	case "meta":
		s.mu.Lock()
		if je.ID != "" {
			s.responseID = je.ID
		}
		s.mu.Unlock()
		return StreamEvent{Kind: EvMeta, MessageID: je.ID, ParentID: je.ParentID, Fragments: je.Fragments}, true
	case "fragmeta":
		var f model.Fragment
		if len(je.F) == 0 || json.Unmarshal(je.F, &f) != nil || f.Type == "" {
			return StreamEvent{}, false
		}
		return StreamEvent{Kind: EvFragMeta, Index: je.I, Fragment: f}, true
	case "frag":
		text := ""
		if len(je.V) > 0 {
			_ = json.Unmarshal(je.V, &text)
		}
		return StreamEvent{Kind: EvFrag, Index: je.I, FragTyp: je.Typ, Op: je.Op, Text: text}, true
	case "title":
		var v string
		_ = json.Unmarshal(je.V, &v)
		return StreamEvent{Kind: EvTitle, Title: v}, true
	case "hint":
		var v string
		_ = json.Unmarshal(je.V, &v)
		reason := je.Fin
		if reason == "" {
			reason = je.Reason
		}
		return StreamEvent{Kind: EvHint, Content: v, Reason: reason, HintType: je.Typ, Clear: je.Clear}, true
	case "finish":
		return StreamEvent{Kind: EvFinish, Reason: je.Reason}, true
	case "usage":
		if len(je.V) == 0 {
			return StreamEvent{}, false
		}
		return StreamEvent{Kind: EvUsage, Usage: append(json.RawMessage(nil), je.V...)}, true
	case "tokens":
		var n flexInt64
		if len(je.V) == 0 || json.Unmarshal(je.V, &n) != nil {
			return StreamEvent{}, false
		}
		return StreamEvent{Kind: EvTokens, Tokens: int64(n)}, true
	case "close":
		return StreamEvent{Kind: EvClose, Reason: je.Click}, true
	case "error":
		se := classifyStreamError(je)
		if se != nil && s.op != "" && s.op != "stream" && se.Op == "stream" {
			se.Op = s.op
		}
		return StreamEvent{Kind: EvError, Err: se}, true
	default:
		return StreamEvent{}, false
	}
}

// ReplyHintReason is kept as a method so hint events can carry their
// server-provided category without exposing raw payloads.
func (j jsEvent) ReplyHintReason() string { return j.Reason }

func classifyStreamError(je jsEvent) *Error {
	if je.Net || je.Status == 0 {
		return &Error{Kind: ErrNetwork, Op: "stream", Detail: "connection lost"}
	}
	verify := je.Verify || je.VerifyChallenge != nil || je.WAF != "" || je.Code == 40303 || je.Code == 40304
	if je.Status >= 200 && je.Status < 300 {
		if AuthCodeSet[je.Code] {
			return &Error{Kind: ErrAuth, Op: "stream", Status: je.Status, Code: je.Code}
		}
		if verify {
			return &Error{Kind: ErrVerify, Op: "stream", Status: je.Status, Code: je.Code, Verify: true, Challenge: je.VerifyChallenge, Detail: "verification required", ServerMsg: CleanServerMsg(je.Msg)}
		}
		return &Error{Kind: ErrProtocol, Op: "stream", Status: je.Status, Code: je.Code, Detail: "request rejected", ServerMsg: CleanServerMsg(je.Msg)}
	}
	e := ClassifyHTTP("stream", je.Status, je.Code)
	if verify {
		e.Verify = true
		e.Challenge = je.VerifyChallenge
	}
	e.ServerMsg = CleanServerMsg(je.Msg)
	return e
}

func (s *bridgeStream) abortPage() {
	s.mu.Lock()
	id := s.jsID
	s.mu.Unlock()
	if id == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	_, _ = s.b.evalString(ctx, "stop_stream", "return await window.__deepmac.stopStream("+jsStringLit(id)+")")
}

// Stop implements Stream.
func (s *bridgeStream) Stop(ctx context.Context) error {
	s.mu.Lock()
	already := s.stopped
	s.stopped = true
	respID := s.responseID
	s.mu.Unlock()
	if !already {
		s.abortPage()
	}
	if respID != "" {
		// Best-effort server-side stop; bounded so the caller never waits long.
		stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.b.StopStream(stopCtx, s.sessionID, respID)
	}
	s.cancel()
	return nil
}

// Close implements Stream. Safe to call multiple times.
func (s *bridgeStream) Close() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		s.abortPage()
		s.cancel()
	})
}

// Describe returns a short sanitized summary for diagnostics.
func (s *bridgeStream) Describe() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fmt.Sprintf("stream(id=%s)", s.jsID)
}
