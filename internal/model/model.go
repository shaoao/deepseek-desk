// Package model holds DeepMac's UI-independent data types. It must not import
// any UI framework so the business, transport and state layers stay portable.
package model

import (
	"bytes"
	"encoding/json"
	"sort"
	"strconv"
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
	URL          string  `json:"url,omitempty"`
	Title        string  `json:"title,omitempty"`
	SiteName     string  `json:"site_name,omitempty"`
	SiteIcon     string  `json:"site_icon,omitempty"`
	Snippet      string  `json:"snippet,omitempty"`
	PublishedAt  float64 `json:"published_at,omitempty"`
	CiteIndex    *int    `json:"cite_index,omitempty"`
	Provider     string  `json:"provider,omitempty"`
	QueryIndexes []int   `json:"query_indexes,omitempty"`
}

// PublishedMillis returns the publication time in unix milliseconds. The
// server sends seconds (sometimes fractional) or pre-scaled milliseconds.
func (r SearchResult) PublishedMillis() int64 {
	v := r.PublishedAt
	if v <= 0 {
		return 0
	}
	if v < 1e11 {
		return int64(v*1000 + 0.5)
	}
	return int64(v + 0.5)
}

// Host returns the display host of the result URL (without a leading www).
func (r SearchResult) Host() string {
	u := strings.TrimSpace(r.URL)
	if i := strings.Index(u, "://"); i >= 0 {
		u = u[i+3:]
	}
	if i := strings.IndexAny(u, "/?#"); i >= 0 {
		u = u[:i]
	}
	u = strings.TrimPrefix(strings.ToLower(u), "www.")
	return u
}

// FlexString decodes an identifier the server may send as a JSON string or
// number.
type FlexString string

func (f *FlexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		*f = ""
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = FlexString(s)
		return nil
	}
	*f = FlexString(string(b))
	return nil
}

func (f FlexString) String() string { return string(f) }

// FragmentRef is one entry of a RESPONSE fragment's references array: it
// maps the body marker [reference:N] (at array index N) to the tool fragment
// (by id) whose results back the citation.
type FragmentRef struct {
	ID   FlexString `json:"id"`
	Type string     `json:"type"`
	URLs []string   `json:"urls,omitempty"`
}

// FileInfo is one uploaded/attached file of a FILE fragment.
type FileInfo struct {
	ID         FlexString  `json:"id"`
	Status     string      `json:"status,omitempty"`
	FileName   string      `json:"file_name,omitempty"`
	FromShare  bool        `json:"from_share,omitempty"`
	FileSize   int64       `json:"file_size,omitempty"`
	ModelKind  string      `json:"model_kind,omitempty"`
	TokenUsage int64       `json:"token_usage,omitempty"`
	ErrorCode  int         `json:"error_code,omitempty"`
	MimeType   string      `json:"mime_type,omitempty"`
	InsertedAt float64     `json:"inserted_at,omitempty"`
	UpdatedAt  float64     `json:"updated_at,omitempty"`
	SignedPath string      `json:"signed_path,omitempty"`
	IsImage    bool        `json:"is_image,omitempty"`
	Width      int         `json:"width,omitempty"`
	Height     int         `json:"height,omitempty"`
	Audit      interface{} `json:"audit_result,omitempty"`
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
	ID          FlexString     `json:"id,omitempty"`
	Type        string         `json:"type"`
	Content     string         `json:"content"`
	Status      string         `json:"status,omitempty"`
	ElapsedSecs float64        `json:"elapsed_secs,omitempty"`
	Queries     []SearchQuery  `json:"queries,omitempty"`
	Results     []SearchResult `json:"results,omitempty"`
	Result      *SearchResult  `json:"result,omitempty"`
	References  []FragmentRef  `json:"references,omitempty"`
	Files       []FileInfo     `json:"files,omitempty"`
	StageID     FlexString     `json:"stage_id,omitempty"`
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

	// FinishReason is the server's finish_reason when it means the answer
	// stopped early (length, server busy, interrupted...). Issue carries the
	// page's own hint text for that problem so the UI can show it clearly.
	FinishReason string `json:"finish_reason,omitempty"`
	Issue        string `json:"issue,omitempty"`
	IssueKind    string `json:"issue_kind,omitempty"`
	// Completed marks a stream that ended cleanly (no error, not stopped) so
	// the UI trusts the server's completion instead of guessing from text.
	Completed bool `json:"completed,omitempty"`

	// Server-reported turn metadata (persisted with the cached transcript).
	Feedback              string          `json:"feedback,omitempty"` // LIKE | DISLIKE
	BanEdit               bool            `json:"ban_edit,omitempty"`
	BanRegenerate         bool            `json:"ban_regenerate,omitempty"`
	AccumulatedTokenUsage int64           `json:"accumulated_token_usage,omitempty"`
	UsageBreakdown        json.RawMessage `json:"usage_breakdown,omitempty"`
	ThinkingEnabled       bool            `json:"thinking_enabled,omitempty"`
	SearchEnabled         bool            `json:"search_enabled,omitempty"`
	SearchTriggered       bool            `json:"search_triggered,omitempty"`

	// AltAnswer keeps the previous answer when "重新生成时保留对比" is on.
	// The live message becomes the new answer; AltAnswer stays read-only so
	// the UI can switch between them or show them side by side.
	AltAnswer *Message `json:"alt_answer,omitempty"`

	// Previous holds the answers this message replaced when it was
	// regenerated, oldest first. The live message is always the newest
	// answer; the action bar's version pager steps through Previous plus the
	// live answer, keeping every earlier reply read-only.
	Previous []*Message `json:"previous,omitempty"`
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
	if len(m.Fragments) > 0 {
		out.Fragments = make([]Fragment, len(m.Fragments))
		for i, f := range m.Fragments {
			cf := f
			if len(f.Queries) > 0 {
				cf.Queries = append([]SearchQuery(nil), f.Queries...)
			}
			if len(f.Results) > 0 {
				cf.Results = make([]SearchResult, len(f.Results))
				for j, r := range f.Results {
					cr := r
					if r.CiteIndex != nil {
						v := *r.CiteIndex
						cr.CiteIndex = &v
					}
					if len(r.QueryIndexes) > 0 {
						cr.QueryIndexes = append([]int(nil), r.QueryIndexes...)
					}
					cf.Results[j] = cr
				}
			}
			if f.Result != nil {
				cr := *f.Result
				if f.Result.CiteIndex != nil {
					v := *f.Result.CiteIndex
					cr.CiteIndex = &v
				}
				cf.Result = &cr
			}
			if len(f.References) > 0 {
				cf.References = make([]FragmentRef, len(f.References))
				for j, r := range f.References {
					cr := r
					if len(r.URLs) > 0 {
						cr.URLs = append([]string(nil), r.URLs...)
					}
					cf.References[j] = cr
				}
			}
			if len(f.Files) > 0 {
				cf.Files = append([]FileInfo(nil), f.Files...)
			}
			out.Fragments[i] = cf
		}
	}
	if len(m.UsageBreakdown) > 0 {
		out.UsageBreakdown = append(json.RawMessage(nil), m.UsageBreakdown...)
	}
	if m.AltAnswer != nil {
		alt := m.AltAnswer.Clone()
		alt.AltAnswer = nil
		alt.Previous = nil
		out.AltAnswer = &alt
	}
	if len(m.Previous) > 0 {
		out.Previous = make([]*Message, 0, len(m.Previous))
		for _, p := range m.Previous {
			if p == nil {
				continue
			}
			cp := p.Clone()
			cp.AltAnswer = nil
			cp.Previous = nil
			out.Previous = append(out.Previous, &cp)
		}
	} else {
		out.Previous = nil
	}
	return out
}

// ParseUsageBreakdown decodes the server's usage_breakdown payload. The web
// API sends snake_case keys (unit_price); older cached or future payloads
// may use camelCase, so both spellings are accepted.
type UsageBreakdown struct {
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Badges      []UsageBadge   `json:"badges"`
	Cost        []UsageCost    `json:"cost"`
	Footer      *UsageFooter   `json:"footer"`
	Sections    []UsageSection `json:"sections"`
	Notices     []UsageNotice  `json:"notices"`
}

type UsageBadge struct {
	Text  string `json:"text"`
	Style string `json:"style"`
}

type UsageCost struct {
	Label    string `json:"label"`
	Value    string `json:"value"`
	Currency string `json:"currency"`
}

type UsageFooter struct {
	Text     string  `json:"text"`
	Progress float64 `json:"progress"`
}

type UsageNoticeSegment struct {
	Text string `json:"text"`
}

type UsageNotice struct {
	Style    string               `json:"style"`
	Segments []UsageNoticeSegment `json:"segments"`
}

type UsageSection struct {
	Title   string        `json:"title"`
	Items   []UsageItem   `json:"items"`
	Notices []UsageNotice `json:"notices"`
}

type UsageItem struct {
	Title     string        `json:"title"`
	Subtitle  string        `json:"subtitle"`
	UnitPrice string        `json:"unit_price"`
	Quantity  string        `json:"quantity"`
	Cost      string        `json:"cost"`
	Notices   []UsageNotice `json:"notices"`
}

func pickStr(m map[string]json.RawMessage, keys ...string) string {
	for _, k := range keys {
		if raw, ok := m[k]; ok {
			var s string
			if json.Unmarshal(raw, &s) == nil {
				return s
			}
			// numeric values are rendered as their literal text
			var n json.Number
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.UseNumber()
			if dec.Decode(&n) == nil {
				return n.String()
			}
		}
	}
	return ""
}

func (u *UsageBreakdown) UnmarshalJSON(b []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*u = UsageBreakdown{}
	u.Title = pickStr(raw, "title")
	u.Description = pickStr(raw, "description")
	if v, ok := raw["badges"]; ok {
		_ = json.Unmarshal(v, &u.Badges)
	}
	if v, ok := raw["cost"]; ok {
		_ = json.Unmarshal(v, &u.Cost)
	}
	if v, ok := raw["footer"]; ok && len(v) > 0 && string(v) != "null" {
		var f map[string]json.RawMessage
		if json.Unmarshal(v, &f) == nil {
			uf := UsageFooter{Text: pickStr(f, "text")}
			if pv, ok := f["progress"]; ok {
				var p float64
				if json.Unmarshal(pv, &p) == nil {
					uf.Progress = p
				}
			}
			u.Footer = &uf
		}
	}
	if v, ok := raw["notices"]; ok {
		u.Notices = parseUsageNotices(v)
	}
	if v, ok := raw["sections"]; ok {
		var secs []map[string]json.RawMessage
		if json.Unmarshal(v, &secs) == nil {
			for _, sec := range secs {
				us := UsageSection{Title: pickStr(sec, "title")}
				if nv, ok := sec["notices"]; ok {
					us.Notices = parseUsageNotices(nv)
				}
				if iv, ok := sec["items"]; ok {
					var items []map[string]json.RawMessage
					if json.Unmarshal(iv, &items) == nil {
						for _, it := range items {
							item := UsageItem{
								Title:     pickStr(it, "title"),
								Subtitle:  pickStr(it, "subtitle"),
								UnitPrice: pickStr(it, "unit_price", "unitPrice"),
								Quantity:  pickStr(it, "quantity"),
								Cost:      pickStr(it, "cost"),
							}
							if nv, ok := it["notices"]; ok {
								item.Notices = parseUsageNotices(nv)
							}
							us.Items = append(us.Items, item)
						}
					}
				}
				u.Sections = append(u.Sections, us)
			}
		}
	}
	return nil
}

func parseUsageNotices(raw json.RawMessage) []UsageNotice {
	var list []map[string]json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	out := make([]UsageNotice, 0, len(list))
	for _, n := range list {
		un := UsageNotice{Style: pickStr(n, "style")}
		var segs []map[string]json.RawMessage
		if sv, ok := n["segments"]; ok && json.Unmarshal(sv, &segs) == nil {
			for _, s := range segs {
				if text := pickStr(s, "text"); strings.TrimSpace(text) != "" {
					un.Segments = append(un.Segments, UsageNoticeSegment{Text: text})
				}
			}
		}
		if len(un.Segments) > 0 {
			out = append(out, un)
		}
	}
	return out
}

// ParseUsageBreakdown parses raw JSON, returning nil when empty or invalid.
func ParseUsageBreakdown(raw json.RawMessage) *UsageBreakdown {
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		return nil
	}
	var u UsageBreakdown
	if json.Unmarshal(raw, &u) != nil {
		return nil
	}
	if strings.TrimSpace(u.Title) == "" && len(u.Sections) == 0 && len(u.Cost) == 0 {
		return nil
	}
	return &u
}

// Feedback constants matching the web API's MessageFeedbackType enum.
const (
	FeedbackLike    = "LIKE"
	FeedbackDislike = "DISLIKE"
)

// ParseFlexInt decodes a JSON number or numeric string, returning 0 on null.
func ParseFlexInt(raw json.RawMessage) int {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0
	}
	s = strings.Trim(s, `"`)
	n, _ := strconv.Atoi(s)
	return n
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
	// ThemeHand is the hand-drawn sketchbook theme (formerly "paper").
	ThemeHand ThemeMode = "hand"
	// ThemePaper is kept as a source-compatible alias for ThemeHand.
	ThemePaper ThemeMode = ThemeHand
)

// Settings are non-sensitive local preferences stored in the local cache DB.
type Settings struct {
	Theme                   ThemeMode         `json:"theme"`
	Thinking                bool              `json:"thinking"`                      // DeepThink toggle default
	Search                  bool              `json:"search"`                        // web search toggle default
	ShowThink               bool              `json:"show_think"`                    // expand thinking blocks while streaming
	AutoCollapseThink       bool              `json:"auto_collapse_think,omitempty"` // collapse thinking when the answer finishes
	BridgeDebug             bool              `json:"bridge_debug"`                  // local metadata only (no values)
	DirectMode              bool              `json:"direct_mode"`                   // experimental, off by default
	Voice                   string            `json:"voice,omitempty"`               // preferred read-aloud voice id/name
	FontSize                float64           `json:"font_size,omitempty"`
	LineHeight              float64           `json:"line_height,omitempty"`
	LetterSpacing           float64           `json:"letter_spacing,omitempty"`
	ReadSpeed               float64           `json:"read_speed,omitempty"`
	ShowStats               bool              `json:"show_stats,omitempty"`                // live token speed / usage stats under answers
	Accent                  string            `json:"accent,omitempty"`                    // theme accent preset id
	AccentChosen            bool              `json:"accent_chosen,omitempty"`             // true once the user picked a theme color
	DisableDataOptimization bool              `json:"disable_data_optimization,omitempty"` // local privacy preference
	KeepRegenCompare        bool              `json:"keep_regen_compare,omitempty"`        // keep the old answer when regenerating
	Tone                    string            `json:"tone,omitempty"`                      // composer tone preset id ("" = default, inject nothing)
	ContentRenderers        bool              `json:"content_renderers,omitempty"`         // render mermaid/chart/html-app/card blocks natively
	FollowUps               bool              `json:"follow_ups,omitempty"`                // show 3 clickable follow-up suggestions after an answer
	DisableCardFavorites    bool              `json:"disable_card_favorites,omitempty"`    // hide card favorites collection and bookmark buttons
	DisableRendererPrompt   bool              `json:"disable_renderer_prompt,omitempty"`   // do not inject the hidden renderer protocol prompt
	FontFamily              string            `json:"font_family,omitempty"`               // UI / prose font family ("" = system)
	FontWeight              int               `json:"font_weight,omitempty"`               // prose weight (0 = default 400)
	CodeFont                string            `json:"code_font,omitempty"`                 // code font family ("" = system mono)
	CodeWeight              int               `json:"code_weight,omitempty"`               // code weight (0 = default)
	ContentWidth            float64           `json:"content_width,omitempty"`             // chat content max width in points
	AccentRecent            []string          `json:"accent_recent,omitempty"`             // recently used accent colors (preset ids or #RRGGBB)
	MemoryEnabled           bool              `json:"memory_enabled"`                      // inject and store long-term memories
	MemoryAuto              bool              `json:"memory_auto"`                         // extract new memories from what the user types
	SendAnim                string            `json:"send_anim,omitempty"`                 // send-message animation style id
	OutputAnim              string            `json:"output_anim,omitempty"`               // streamed-reply reveal style: blur | fade | none
	Language                string            `json:"language,omitempty"`                  // interface language: "" zh, "en" English
	StartupPage             string            `json:"startup_page,omitempty"`              // launch view: "new" new chat (default), "last" last viewed page
	Shortcuts               map[string]string `json:"shortcuts,omitempty"`                 // action id -> custom accelerator ("none" disables)
}

// StartupPage values select what the app shows when it launches.
const (
	StartupPageNew  = "new"
	StartupPageLast = "last"
)

// Typography defaults and bounds for the reading-style settings.
const (
	DefaultFontSize      = 15.0
	DefaultLineHeight    = 1.66
	DefaultLetterSpacing = 0.0
	DefaultReadSpeed     = 1.0
	DefaultAccent        = "blue"
	DefaultContentWidth  = 780.0
)

// AccentIDs lists the supported theme accent presets.
var AccentIDs = []string{"blue", "teal", "green", "orange", "pink"}

// DefaultSettings are the startup preferences.
const (
	OutputAnimBlur = "blur" // moving blur frontier (default)
	OutputAnimFade = "fade" // original opacity-only fade
	OutputAnimNone = "none" // text appears crisp immediately
)

func DefaultSettings() Settings {
	return Settings{
		Theme: ThemeSystem, Thinking: false, Search: false, ShowThink: true,
		FontSize: DefaultFontSize, LineHeight: DefaultLineHeight,
		LetterSpacing: DefaultLetterSpacing, ReadSpeed: DefaultReadSpeed,
		Accent: DefaultAccent, ContentWidth: DefaultContentWidth,
		StartupPage:   StartupPageNew,
		MemoryEnabled: true, MemoryAuto: true,
		OutputAnim: OutputAnimBlur,
	}
}

// NormalizeAccentHex accepts #rgb / #rrggbb and returns canonical #RRGGBB.
func NormalizeAccentHex(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if !strings.HasPrefix(v, "#") {
		v = "#" + v
	}
	h := v[1:]
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return "", false
	}
	for i := 0; i < 6; i++ {
		c := h[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return "", false
		}
	}
	return "#" + strings.ToUpper(h), true
}

// IsAccentValue reports whether v is a supported accent preset or hex color.
func IsAccentValue(v string) bool {
	for _, id := range AccentIDs {
		if v == id {
			return true
		}
	}
	_, ok := NormalizeAccentHex(v)
	return ok
}

// Normalize fills defaults and clamps reading-style values.
func (s *Settings) Normalize() {
	switch s.OutputAnim {
	case OutputAnimBlur, OutputAnimFade, OutputAnimNone:
	default:
		s.OutputAnim = OutputAnimBlur
	}
	if s.Theme == "paper" {
		s.Theme = ThemeHand // migrate the 0.6.63 paper theme to hand-drawn
	}
	switch s.Theme {
	case ThemeSystem, ThemeLight, ThemeDark, ThemeHand:
	default:
		s.Theme = ThemeSystem
	}
	if s.FontSize < 12 || s.FontSize > 22 {
		if s.FontSize == 0 {
			s.FontSize = DefaultFontSize
		} else {
			s.FontSize = min(max(s.FontSize, 12), 22)
		}
	}
	if s.LineHeight < 1.2 || s.LineHeight > 2.2 {
		if s.LineHeight == 0 {
			s.LineHeight = DefaultLineHeight
		} else {
			s.LineHeight = min(max(s.LineHeight, 1.2), 2.2)
		}
	}
	if s.LetterSpacing < 0 || s.LetterSpacing > 2 {
		if s.LetterSpacing < 0 {
			s.LetterSpacing = 0
		} else {
			s.LetterSpacing = 2
		}
	}
	if s.StartupPage != StartupPageNew && s.StartupPage != StartupPageLast {
		s.StartupPage = StartupPageNew
	}
	if !IsValidTone(s.Tone) {
		s.Tone = ""
	}
	if s.ReadSpeed <= 0 || s.ReadSpeed > 2.5 {
		if s.ReadSpeed == 0 {
			s.ReadSpeed = DefaultReadSpeed
		} else {
			s.ReadSpeed = min(max(s.ReadSpeed, 0.5), 2.5)
		}
	}
	if s.Accent == "" || s.Accent == "gray" {
		s.Accent = DefaultAccent
	} else if len(s.Accent) > 1 && s.Accent[0] == '#' {
		if hex, ok := NormalizeAccentHex(s.Accent); ok {
			s.Accent = hex
		} else {
			s.Accent = DefaultAccent
		}
	} else {
		ok := false
		for _, id := range AccentIDs {
			if s.Accent == id {
				ok = true
				break
			}
		}
		if !ok {
			s.Accent = DefaultAccent
		}
	}
	if len(s.AccentRecent) > 0 {
		seen := map[string]bool{}
		out := make([]string, 0, 7)
		for _, v := range s.AccentRecent {
			if !IsAccentValue(v) {
				continue
			}
			if hex, ok := NormalizeAccentHex(v); ok {
				v = hex
			}
			if seen[v] {
				continue
			}
			seen[v] = true
			out = append(out, v)
			if len(out) == 7 {
				break
			}
		}
		s.AccentRecent = out
	}
	if s.FontWeight != 0 && (s.FontWeight < 300 || s.FontWeight > 800) {
		s.FontWeight = 0
	}
	if s.CodeWeight != 0 && (s.CodeWeight < 300 || s.CodeWeight > 800) {
		s.CodeWeight = 0
	}
	if s.ContentWidth == 0 {
		s.ContentWidth = DefaultContentWidth
	} else {
		s.ContentWidth = min(max(s.ContentWidth, 640), 1040)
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
