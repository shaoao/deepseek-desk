// Package model holds DeepMac's UI-independent data types. It must not import
// any UI framework so the business, transport and state layers stay portable.
package model

import (
	"sort"
	"strings"
	"time"
)

// Role is who wrote a message.
type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message status. Streaming is a local state; the server uses WIP/FINISHED.
type Status string

const (
	StatusOK       Status = "ok"
	StatusStream   Status = "streaming"
	StatusStopped  Status = "stopped"
	StatusError    Status = "error"
	StatusFiltered Status = "filtered"
	StatusTimeout  Status = "timeout"
)

// Fragment types used by DeepSeek's web API.
const (
	FragThink    = "THINK"
	FragResponse = "RESPONSE"
	FragTemplate = "TEMPLATE_RESPONSE"
	FragRequest  = "REQUEST"
)

// SearchResult is one web result attached to a TOOL_SEARCH or TOOL_OPEN
// fragment (title, URL and site identity for the tool-step display).
type SearchResult struct {
	URL      string `json:"url,omitempty"`
	Title    string `json:"title,omitempty"`
	SiteName string `json:"site_name,omitempty"`
	SiteIcon string `json:"site_icon,omitempty"`
	Snippet  string `json:"snippet,omitempty"`
}

// SearchQuery is one query string issued by a TOOL_SEARCH fragment.
type SearchQuery struct {
	Query string `json:"query,omitempty"`
}

// Fragment is one piece of a message: reasoning (THINK), final answer
// (RESPONSE / TEMPLATE_RESPONSE), the user's request (REQUEST), or a web
// tool step (TOOL_SEARCH / TOOL_OPEN) with its queries/results. DeepSeek's
// rich fragment fields are kept so the renderer can show the full thinking
// process (search counts, opened pages) rather than only plain text.
type Fragment struct {
	Type        string         `json:"type"`
	Content     string         `json:"content"`
	Status      string         `json:"status,omitempty"`
	ElapsedSecs float64        `json:"elapsed_secs,omitempty"`
	Queries     []SearchQuery  `json:"queries,omitempty"`
	Results     []SearchResult `json:"results,omitempty"`
	Result      *SearchResult  `json:"result,omitempty"`
}

// IsTool reports whether f is a web-tool step fragment.
func (f Fragment) IsTool() bool {
	return f.Type == "TOOL_SEARCH" || f.Type == "TOOL_OPEN" || f.Type == "SEARCH"
}

// Message is one chat turn. For user messages the prompt lives in a REQUEST
// fragment; for assistant messages thinking lives in THINK fragments and the
// visible answer in RESPONSE / TEMPLATE_RESPONSE fragments.
type Message struct {
	ID        string     `json:"id"`
	ParentID  string     `json:"parent_id,omitempty"`
	Role      Role       `json:"role"`
	Status    Status     `json:"status"`
	Fragments []Fragment `json:"fragments"`
	CreatedAt int64      `json:"created_at"` // unix milliseconds
	Error     string     `json:"error,omitempty"`
}

// Text returns the visible answer of an assistant message, or the prompt of a
// user message.
func (m Message) Text() string {
	var b strings.Builder
	for _, f := range m.Fragments {
		switch {
		case m.Role == RoleUser && f.Type == FragRequest:
			b.WriteString(f.Content)
		case m.Role == RoleAssistant && (f.Type == FragResponse || f.Type == FragTemplate):
			if b.Len() > 0 && f.Content != "" {
				b.WriteString("\n\n")
			}
			b.WriteString(f.Content)
		}
	}
	return b.String()
}

// Thinking returns the concatenated THINK fragments of an assistant message.
func (m Message) Thinking() string {
	var b strings.Builder
	for _, f := range m.Fragments {
		if f.Type == FragThink {
			b.WriteString(f.Content)
		}
	}
	return b.String()
}

// Clone returns a deep copy so callers can render snapshots without locks.
func (m Message) Clone() Message {
	out := m
	out.Fragments = append([]Fragment(nil), m.Fragments...)
	return out
}

// Session is a chat session in the sidebar. Its ID is empty for a local draft
// ("new chat") that has not been created on the server yet.
type Session struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	UpdatedAt int64  `json:"updated_at"` // unix milliseconds
	Pinned    bool   `json:"pinned"`
	ModelType string `json:"model_type,omitempty"`
	CreatedAt int64  `json:"created_at,omitempty"`
	Draft     bool   `json:"draft,omitempty"`
	FromCache bool   `json:"from_cache,omitempty"`
}

// Clone copies a session.
func (s Session) Clone() Session { return s }

// DisplayTitle returns a fallback title for untitled sessions.
func (s Session) DisplayTitle() string {
	if strings.TrimSpace(s.Title) != "" {
		return s.Title
	}
	return "新对话"
}

// Cursor is the server-side pagination cursor for chat_session/fetch_page.
type Cursor struct {
	Pinned    bool
	UpdatedAt float64 // unix seconds; zero means unset
	Set       bool
}

// SessionPage is one page of sessions.
type SessionPage struct {
	Sessions []Session `json:"sessions"`
	HasMore  bool      `json:"has_more"`
}

// User is the account identity DeepMac keeps in memory only (never in the
// local cache DB): id, display name and avatar URL are used to draw the
// sidebar profile row. The account session itself lives in WebKit.
type User struct {
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

// ThemeMode selects the app appearance.
type ThemeMode string

const (
	ThemeSystem ThemeMode = "system"
	ThemeLight  ThemeMode = "light"
	ThemeDark   ThemeMode = "dark"
)

// Settings are non-sensitive local preferences stored in the local cache DB.
type Settings struct {
	Theme       ThemeMode `json:"theme"`
	Thinking    bool      `json:"thinking"`     // DeepThink toggle default
	Search      bool      `json:"search"`       // web search toggle default
	ShowThink   bool      `json:"show_think"`   // expand thinking blocks while streaming
	BridgeDebug bool      `json:"bridge_debug"` // local metadata only (no values)
	DirectMode  bool      `json:"direct_mode"`  // experimental, off by default
}

// DefaultSettings are the startup preferences.
func DefaultSettings() Settings {
	return Settings{Theme: ThemeSystem, Thinking: false, Search: false, ShowThink: true}
}

// Normalize fills defaults for unknown values.
func (s *Settings) Normalize() {
	switch s.Theme {
	case ThemeSystem, ThemeLight, ThemeDark:
	default:
		s.Theme = ThemeSystem
	}
}

// AuthStatus is the result of a login-state check.
type AuthStatus string

const (
	AuthUnknown         AuthStatus = "unknown"
	AuthAuthenticated   AuthStatus = "authenticated"
	AuthUnauthenticated AuthStatus = "unauthenticated"
	AuthOffline         AuthStatus = "offline"
)

// NowMillis is the current wall clock in unix milliseconds.
func NowMillis() int64 { return time.Now().UnixMilli() }

// SortSessions orders pinned first, then newest updated first. Drafts stay at
// the top in the sidebar regardless of time.
func SortSessions(list []Session) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Draft != b.Draft {
			return a.Draft
		}
		if a.Pinned != b.Pinned {
			return a.Pinned
		}
		if a.UpdatedAt != b.UpdatedAt {
			return a.UpdatedAt > b.UpdatedAt
		}
		return a.ID < b.ID
	})
}
