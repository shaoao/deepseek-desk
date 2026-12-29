// Package transport talks to DeepSeek's web backend. It is UI-independent and
// imports only the standard library plus the model package. The default
// implementation (BridgeTransport) issues every request inside the logged-in
// WebKit page, so cookies never enter Go.
package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"deepmac/internal/model"
)

// ErrorKind classifies transport failures without carrying raw server text.
type ErrorKind string

const (
	ErrNetwork   ErrorKind = "network"
	ErrTimeout   ErrorKind = "timeout"
	ErrRateLimit ErrorKind = "rate_limit"
	ErrServer    ErrorKind = "server"
	ErrAuth      ErrorKind = "auth"
	ErrProtocol  ErrorKind = "protocol"
	ErrPoW       ErrorKind = "pow"
	ErrVerify    ErrorKind = "verify"
	ErrCanceled  ErrorKind = "canceled"
	ErrUnknown   ErrorKind = "unknown"
)

// Challenge is the risk-control captcha challenge a refusal may carry
// (DeepSeek biz code 40303). It only holds identifiers the captcha widget
// needs to complete; no cookies, tokens or response bodies.
type Challenge struct {
	Provider string `json:"provider"`                // "shumei" or "hcaptcha"
	ID       string `json:"challenge_id"`            // server-issued challenge id
	Mode     string `json:"expected_mode,omitempty"` // shumei captcha mode
	RQData   string `json:"rqdata,omitempty"`        // hcaptcha rqdata
	TraceID  string `json:"trace_id,omitempty"`      // shown as "ID: …" under the captcha
}

// Error is a sanitized transport error: no bodies, headers, cookies or URLs
// with query strings. Op is a short operation label (e.g. "fetch_sessions").
type Error struct {
	Kind   ErrorKind
	Op     string
	Status int
	Code   int // DeepSeek biz_code when present
	Detail string
	// Verify marks a refusal that may require completing a human verification
	// (captcha) inside the embedded page. It is a boolean derived in-page;
	// response text is never carried here.
	Verify bool
	// Challenge carries the captcha challenge when the server sent one.
	Challenge *Challenge
	// ServerMsg is the short, user-facing message the server returned (for
	// example "修改/重新生成过于频繁，请稍后重试"). It is sanitized and
	// truncated before it is stored here.
	ServerMsg string
}

// ChallengeOf returns the captcha challenge attached to err, if any.
func ChallengeOf(err error) *Challenge {
	var te *Error
	if errors.As(err, &te) && te.Challenge != nil {
		c := *te.Challenge
		return &c
	}
	return nil
}

// CleanServerMsg trims a server-supplied user message to something safe to
// show in the UI: no markup, no control characters, bounded length.
func CleanServerMsg(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range raw {
		if r == '\n' || r == '\r' || r == '\t' {
			b.WriteByte(' ')
			continue
		}
		if r < 0x20 || r == 0x7f {
			continue
		}
		if r == '<' || r == '>' {
			return ""
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if rs := []rune(out); len(rs) > 160 {
		out = string(rs[:160])
	}
	return out
}

func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	s := string(e.Kind)
	if e.Op != "" {
		s = e.Op + ": " + s
	}
	if e.Status != 0 {
		s += fmt.Sprintf(" (http %d)", e.Status)
	}
	if e.Code != 0 && e.Code != -1 {
		s += fmt.Sprintf(" biz %d", e.Code)
	}
	if e.Detail != "" {
		s += ": " + e.Detail
	}
	return s
}

// KindOf returns the error kind, or ErrUnknown for non-transport errors.
func KindOf(err error) ErrorKind {
	var te *Error
	if errors.As(err, &te) {
		return te.Kind
	}
	if errors.Is(err, context.Canceled) {
		return ErrCanceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrTimeout
	}
	return ErrUnknown
}

// IsAuth reports whether err means the server explicitly rejected the login.
func IsAuth(err error) bool { return KindOf(err) == ErrAuth }

// IsVerify reports whether err suggests the server wants a human verification
// (captcha) before it will answer again.
func IsVerify(err error) bool {
	var te *Error
	if errors.As(err, &te) {
		return te.Kind == ErrVerify || te.Verify
	}
	return false
}

// NeedsVerifyPrompt reports whether err is a server refusal that should
// surface the in-app safety verification flow. Besides explicit captcha
// signals, DeepSeek's business code 1 on a completion send is the generic
// rejection the web client may answer with a captcha, so it also qualifies.
// The same numeric code means INVALID_SESSION_ID on continue/regenerate/edit
// streams and a PoW setup refusal on create_pow_challenge, so those ops never
// open the verification pane. Auth failures stay login problems.
func NeedsVerifyPrompt(err error) bool {
	if err == nil {
		return false
	}
	if IsVerify(err) {
		return true
	}
	var te *Error
	if errors.As(err, &te) {
		if te.Challenge != nil {
			return true
		}
		if te.Kind != ErrProtocol || te.Code != 1 {
			return false
		}
		switch te.Op {
		case "continue", "regenerate", "edit_message", "pow_challenge":
			return false
		}
		return true
	}
	return false
}

// AuthCodeSet lists DeepSeek business codes that unambiguously mean the
// session is not valid. These are the codes the web client treats as
// "unauthenticated"; any other non-zero code is a normal API error, never a
// reason to throw away the login.
var AuthCodeSet = map[int]bool{
	40001: true, // invalid/missing token
	40002: true,
	40003: true, // invalid token (web client's unauthenticated code)
	40004: true,
}

// ClassifyHTTP maps an HTTP status and optional biz_code to a sanitized error.
// Anything that is not an explicit auth rejection is retryable/uncertain, so
// callers never clear the login state on network errors, 429 or 5xx.
func ClassifyHTTP(op string, status, bizCode int) *Error {
	e := &Error{Op: op, Status: status, Code: bizCode}
	switch {
	case status == 401:
		e.Kind = ErrAuth
	case status == 403:
		// WAF/challenge or forbidden; not proof the login expired.
		e.Kind = ErrRateLimit
	case status == 429:
		e.Kind = ErrRateLimit
	case status >= 500:
		e.Kind = ErrServer
	case status == 0:
		e.Kind = ErrNetwork
	case status >= 200 && status < 300:
		if bizCode == 0 {
			e.Kind = ""
			return e
		}
		if AuthCodeSet[bizCode] {
			e.Kind = ErrAuth
		} else {
			e.Kind = ErrProtocol
		}
	default:
		e.Kind = ErrProtocol
	}
	return e
}

// SessionPage is one page of sessions plus the cursor for the next (older)
// page. Next is nil when there are no more pages.
type SessionPage struct {
	Sessions []model.Session
	HasMore  bool
	Next     *model.Cursor
}

// History is a decoded /chat/history_messages response.
type History struct {
	Session      model.Session
	Messages     []model.Message
	Invalid      bool // server explicitly says the session id is gone
	CurrentMsgID string
}

// CompletionRequest is the payload of a chat completion.
type CompletionRequest struct {
	SessionID       string
	ParentMessageID string // empty means null (new conversation)
	Prompt          string
	ModelType       string
	Thinking        bool
	Search          bool
	RefFileIDs      []string // uploaded attachment ids sent as ref_file_ids
	Preempt         bool     // stop an in-flight answer when a new prompt is sent
}

// StreamEvent kinds emitted by a completion stream.
const (
	EvReady    = "ready"
	EvMeta     = "meta"     // full fragment snapshot of the assistant message
	EvFragMeta = "fragmeta" // one fragment's rich metadata (tool results / status)
	EvFrag     = "frag"     // append/set one fragment's content
	EvTitle    = "title"    // auto-generated session title
	EvHint     = "hint"     // server-side hint/toast
	EvFinish   = "finish"   // server-side finish_reason (stop, length, ...)
	EvClose    = "close"    // server finished the stream logically
	EvUsage    = "usage"    // response/usage_breakdown update (raw JSON)
	EvTokens   = "tokens"   // response/accumulated_token_usage update
	EvError    = "error"    // transport/API error, sanitized
	EvEnd      = "end"      // channel finished
)

// StreamEvent is a normalized completion event. Bridge JS does the SSE and
// JSON-path parsing so Go only sees small semantic events.
type StreamEvent struct {
	Kind       string
	ResponseID string
	RequestID  string
	ModelType  string

	MessageID string
	ParentID  string
	Fragments []model.Fragment
	Fragment  model.Fragment // EvFragMeta: updated fragment at Index

	Index   int
	FragTyp string
	Op      string // "append" | "set"
	Text    string

	Title   string
	Content string
	Reason  string // finish_reason (EvFinish) or the hint's finish_reason
	// HintType is the server's hint category (warning, error, info) and Clear
	// mirrors the hint's clear_response flag.
	HintType string
	Clear    bool
	Usage    json.RawMessage // EvUsage: accumulated usage_breakdown object
	Tokens   int64           // EvTokens: accumulated_token_usage
	Err      *Error
}

// Stream is one in-flight completion.
type Stream interface {
	Events() <-chan StreamEvent
	// Stop cancels the HTTP stream and asks the server to stop generating.
	Stop(ctx context.Context) error
	// Close releases client-side resources. It is safe to call more than once.
	Close()
}

// Transport is the interface the service layer depends on. Both the default
// BridgeTransport and the optional DirectTransport implement it.
type Transport interface {
	Name() string
	CurrentUser(ctx context.Context) (model.User, error)
	FetchSessions(ctx context.Context, cursor *model.Cursor, limit int) (SessionPage, error)
	FetchHistory(ctx context.Context, sessionID string) (History, error)
	CreateSession(ctx context.Context) (model.Session, error)
	DeleteSession(ctx context.Context, sessionID string) error
	RenameSession(ctx context.Context, sessionID, title string) error
	Complete(ctx context.Context, req CompletionRequest) (Stream, error)
	StopStream(ctx context.Context, sessionID, responseMessageID string) error
	Logout(ctx context.Context) error
}

// SanitizeDetail trims an error detail to a short category-like string and
// strips query strings or token-looking substrings.
func SanitizeDetail(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

// RegenerateRequest asks the server to regenerate an assistant answer.
type RegenerateRequest struct {
	SessionID      string
	ChildMessageID string // the assistant message being regenerated
	Thinking       bool
	Search         bool
	UserOptions    []string
}

// EditRequest edits a user message and regenerates the answer from it.
type EditRequest struct {
	SessionID  string
	MessageID  string // the user message being edited
	Prompt     string
	RefFileIDs []string
	Thinking   bool
	Search     bool
}

// VoiceInfo is one read-aloud voice from /api/v0/chat/tts/voices.
type VoiceInfo struct {
	ID          string
	Name        string // localized display name (zh when available)
	Description string
	Gender      string
	IsDefault   bool
}

// Optional capability interfaces implemented by transports beyond the core
// Transport set. The service type-asserts for them so test fakes stay small.

// Regenerator can regenerate an assistant answer.
type Regenerator interface {
	Regenerate(ctx context.Context, req RegenerateRequest) (Stream, error)
}

// ContinueRequest asks the server to keep generating an interrupted answer.
type ContinueRequest struct {
	SessionID string
	MessageID string // assistant message id that was stopped / interrupted
}

// Continuer continues a stopped assistant answer from where it ended.
type Continuer interface {
	Continue(ctx context.Context, req ContinueRequest) (Stream, error)
}

// Editor can edit a user message and stream a fresh answer.
type Editor interface {
	EditMessage(ctx context.Context, req EditRequest) (Stream, error)
}

// FeedbackSender records a like/dislike on a message.
type FeedbackSender interface {
	SendFeedback(ctx context.Context, sessionID, messageID, feedbackType string) error
}

// Sharer creates a public share link for messages.
type Sharer interface {
	Share(ctx context.Context, sessionID string, messageIDs []string) (string, error)
}

// Uploader uploads one attachment and returns its server file id.
type Uploader interface {
	UploadFile(ctx context.Context, name, mime string, data []byte) (string, error)
}

// VoiceProvider lists and selects read-aloud voices.
type VoiceProvider interface {
	TTSVoices(ctx context.Context) ([]VoiceInfo, string, error)
	SetVoice(ctx context.Context, voiceID string) error
}

// Synthesizer streams server-side read-aloud audio for an assistant message.
// onPCM receives s16le mono 24 kHz PCM packets in order; Speak blocks until
// the stream finishes, fails or ctx is canceled.
type Synthesizer interface {
	Speak(ctx context.Context, sessionID, messageID string, onPCM func([]byte) error) error
}

// Pinner pins or unpins a chat session on the server.
type Pinner interface {
	SetPinned(ctx context.Context, sessionID string, pinned bool) error
}

// SearchPart is one highlighted/plain segment of a search result field.
type SearchPart struct {
	Text      string `json:"text"`
	Highlight bool   `json:"highlight"`
}

// SearchParts is a server-rendered rich text fragment used by search results.
type SearchParts struct {
	Parts   []SearchPart `json:"parts"`
	IsBegin bool         `json:"is_begin"`
	IsEnd   bool         `json:"is_end"`
}

// Text joins the segments into plain text.
func (p SearchParts) Text() string {
	if len(p.Parts) == 0 {
		return ""
	}
	var b strings.Builder
	for _, x := range p.Parts {
		b.WriteString(x.Text)
	}
	return b.String()
}

// SearchFile is a file referenced by a matched message.
type SearchFile struct {
	ID       string      `json:"id"`
	FileName SearchParts `json:"fileName"`
}

// SearchItem is one full-text search hit (a matched message or a session
// title). The web endpoint /api/v0/index/query streams these as SSE items.
type SearchItem struct {
	Type            string       `json:"type"` // message | sessionTitle
	ID              string       `json:"id"`
	SessionID       string       `json:"sessionId"`
	MessageID       string       `json:"messageId"`
	MessageRole     string       `json:"messageRole"`
	ParentMessageID string       `json:"parentMessageId"`
	Timestamp       float64      `json:"timestamp"` // unix seconds with fraction (or ms; normalized by callers)
	SeqID           string       `json:"seqId"`
	SessionTitle    SearchParts  `json:"sessionTitle"`
	Content         SearchParts  `json:"content"`
	IsThink         bool         `json:"isThink"`
	Files           []SearchFile `json:"files"`
	BranchIndex     int          `json:"branchIndex"`
	TotalBranches   int          `json:"totalBranches"`
}

// SearchResponse is the collected result of one full-text search query.
type SearchResponse struct {
	Items  []SearchItem
	Next   string // next before_seq_id when earlier results remain
	Reason string // success | invalid_query | timeout | error | rate_limit
}

// Searcher runs DeepSeek's full-text conversation search.
type Searcher interface {
	Search(ctx context.Context, query, beforeSeq string) (SearchResponse, error)
}
