// Package service is DeepMac's UI-independent state layer: sessions, message
// transcripts, streaming state, cached login state and settings. It talks to
// transport.Transport and store.Store and calls an onChange callback when a
// snapshot changed so the native UI can redraw. It imports no UI framework.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"reflect"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/store"
	"deepmac/internal/transport"
)

// AuthInfo is the locally known login state. Offline means the check could
// not be completed — the cached login and UI stay as they are.
type AuthInfo struct {
	Status   model.AuthStatus
	Checked  time.Time
	Detail   string // short sanitized reason, never a token or response body
	LoginURL string
}

// Snapshot is an immutable view for one UI frame.
type Snapshot struct {
	Sessions  []model.Session
	CurrentID string // "" means the untitled local draft
	Draft     bool
	Messages  []model.Message
	Streaming bool // current session has an active model turn
	ActiveID  string
	// Generating is true while any session has an active model turn (it may
	// differ from the conversation on screen). ActiveKind/ActiveLang describe
	// what the live answer is doing right now for the sidebar indicator.
	Generating bool
	ActiveKind string // "thinking" | "writing" | "code"
	ActiveLang string
	// Stream timing for the most recent / active turn, used for exact tok/s.
	StreamStartedAt  time.Time
	StreamEndedAt    time.Time
	StreamEndStarted time.Time
	StreamEndID      string
	StreamEndSess    string
	Auth             AuthInfo
	Syncing          bool
	LoadingMore      bool
	LoadingHist      bool
	HasMore          bool
	Notice           string
	NoticeKind       string // info | warn | error | auth
	User             model.User
	Settings         model.Settings
	Attached         bool
	TotalTurns       int
	LastSyncedAt     time.Time
	Memories         []model.Memory
	Shortcuts        []model.Shortcut
	RecentShortcuts  []string
	// MemoryActivity is what the memory system is doing for the live turn:
	// "reading" while stored memories are injected into the prompt, "writing"
	// while the background model is distilling new memories. Empty when idle.
	MemoryActivity string
	// MemoryRemembered / MemoryUpdated / MemoryForgotten are the counts of
	// memories just changed by the finished answer's hidden memory block; they
	// stay fresh for a few seconds so the bottom status line can briefly show
	// "已记住 N 条 · 已忘掉 M 条" before returning to its default wording.
	MemoryRemembered int
	MemoryUpdated    int
	MemoryForgotten  int
	// VerifyRequired is true after a refusal that looks like a captcha /
	// risk-control challenge; the UI offers an in-app verification pane.
	VerifyRequired bool
}

// OutAttachment describes an attachment to send with the next message.
type OutAttachment struct {
	ID      string
	Name    string
	Mime    string
	Size    int64
	IsImage bool
	Width   int
	Height  int
}

// activeStream tracks the single in-flight completion (single-flight keeps
// request pacing calm and matches the one-account web usage pattern).
type activeStream struct {
	sessionID     string
	userLocalID   string
	assistLocalID string
	stream        transport.Stream
	cancel        context.CancelFunc
	responseID    string
	running       bool
	stopped       bool
	created       bool
	continueMode  bool // appending to an existing stopped answer
	// contOld keeps the answer's state before /chat/continue was attempted so
	// a refused continue restores the text and banner instead of overwriting
	// them with a protocol error.
	contOld      *continueSnapshot
	finishReason string
	startedAt    time.Time
	// regenOld keeps the answer that Regenerate/EditMessage replaced so a
	// failed retry can restore it instead of leaving an empty message.
	regenOld *model.Message
	// Original send inputs kept so a captcha refusal can be retried once the
	// challenge is solved (the failed local turn is removed first).
	retryText string
	retryAtts []OutAttachment
}

// continueSnapshot is the pre-continue state of an answer restored when the
// server refuses to resume it.
type continueSnapshot struct {
	status       model.Status
	err          string
	finishReason string
	issue        string
	issueKind    string
	completed    bool
}

// pendingVerifyRetry remembers the failed local turn that should be re-sent
// automatically after the user completes a captcha.
type pendingVerifyRetry struct {
	kind      string // "send" (default) | "continue" | "regenerate"
	sessionID string
	userID    string
	assistID  string
	text      string
	atts      []OutAttachment
}

// Service is the application state machine.
type Service struct {
	mu sync.RWMutex

	st *store.Store
	tr transport.Transport

	settings model.Settings
	sessions []model.Session
	msgs     map[string][]model.Message
	current  string // session ID, "" = draft
	active   *activeStream

	auth           AuthInfo
	user           model.User // memory only; never persisted
	attached       bool
	syncing        bool
	loadingMore    bool
	loadingHist    bool
	hasMore        bool
	nextCursor     *model.Cursor
	lastHistory    map[string]time.Time
	lastSyncedAt   time.Time
	notice         string
	noticeKind     string
	noticeSeq      int
	verifyRequired bool
	// verifyChallenge is the captcha challenge attached to the latest refusal,
	// if the server sent one; the UI shows the matching captcha widget.
	verifyChallenge *transport.Challenge
	// pendingRetry is the failed turn to re-send after the captcha passes.
	pendingRetry *pendingVerifyRetry
	// Timing of the last finished turn, exposed in the snapshot so the stats
	// row can show the true wall-clock generation time/speed.
	lastStreamStartedAt time.Time
	lastStreamEndedAt   time.Time
	lastStreamSession   string
	lastStreamMsgID     string
	localSeq            int
	memories            []model.Memory
	shortcuts           []model.Shortcut
	recentShortcuts     []string

	// Memory analysis runs in a hidden temporary conversation that never
	// appears in the session list and is deleted once the analysis finishes.
	memReading       bool
	memAnalyzing     bool
	memCancel        context.CancelFunc
	memRemembered    int
	memUpdated       int
	memForgotten     int
	memRememberedAt  time.Time
	memRememberedSeq int
	memNoticeSession string
	hiddenSessions   map[string]bool

	// snapCache keeps the last immutable snapshot; it is rebuilt only after a
	// state change (changed), so animation-only frames reuse it without
	// cloning the transcript.
	snapCache *Snapshot
	snapDirty bool

	onChange func()
	// rendererPrompt supplies the user-editable renderer protocol prompt.
	rendererPrompt func() string
	// retryArmed prevents overlapping background auth retry timers.
	retryArmed bool
}

// New loads cached sessions, messages and settings from st. It never touches
// the network; call Start for the silent verification pass.
func New(st *store.Store, tr transport.Transport) *Service {
	s := &Service{
		st:             st,
		tr:             tr,
		msgs:           map[string][]model.Message{},
		lastHistory:    map[string]time.Time{},
		hiddenSessions: map[string]bool{},
		auth:           AuthInfo{Status: model.AuthUnknown},
	}
	if st != nil {
		s.settings = st.LoadSettings()
		s.settings.Normalize()
		list, err := st.LoadSessions()
		if err == nil {
			model.SortSessions(list)
			s.sessions = list
		}
		if list, err := st.LoadMemories(); err == nil {
			kept, removed := pruneInvalidAutoMemories(list)
			s.memories = kept
			// Drop junk entries written by the old analysis (e.g. "用户已取消…")
			// so upgraded libraries start clean; manual memories are untouched.
			for _, m := range removed {
				_ = st.DeleteMemory(m.ID)
			}
		}
		if list, err := st.LoadShortcuts(); err == nil {
			if len(list) == 0 && st.GetMeta("shortcuts_seeded") == "" {
				// First launch: seed the built-in "/" commands once, so a user
				// who deletes them all does not get them back on restart.
				list = model.DefaultShortcuts()
				now := model.NowMillis()
				for i := range list {
					list[i].CreatedAt, list[i].UpdatedAt = now+int64(i), now
				}
				_ = st.ReplaceShortcuts(list)
				_ = st.SetMeta("shortcuts_seeded", "1")
				_ = st.SetMeta("shortcuts_defaults_v2", "1")
				_ = st.SetMeta("shortcuts_defaults_v3", "1")
			} else if st.GetMeta("shortcuts_defaults_v3") == "" {
				// 0.6.53 briefly shipped self-written V2 prompts; replace that
				// unedited library with the real top-voted community prompts
				// fetched from aishort.top. User edits and custom commands are
				// always preserved, and deleted defaults are never resurrected.
				oldV2 := map[string]string{}
				if st.GetMeta("shortcuts_defaults_v2") != "" {
					for _, c := range model.OldSelfWrittenShortcutsV2() {
						oldV2[c.Name] = c.Body
					}
				}
				v3 := model.NewShortcutsV3()
				v3ByName := make(map[string]model.Shortcut, len(v3))
				for _, c := range v3 {
					v3ByName[c.Name] = c
				}
				now := model.NowMillis()
				out := make([]model.Shortcut, 0, len(list)+len(v3))
				have := map[string]bool{}
				changedList := false
				for i, c := range list {
					if body, ok := oldV2[c.Name]; ok && c.Body == body {
						// Untouched 0.6.53 default: replace in place if a V3
						// command uses the same trigger, otherwise drop it.
						if repl, ok := v3ByName[c.Name]; ok {
							repl.CreatedAt = c.CreatedAt
							repl.UpdatedAt = now + int64(i)
							out = append(out, repl)
							have[c.Name] = true
							changedList = true
							continue
						}
						changedList = true
						continue
					}
					out = append(out, c)
					have[c.Name] = true
				}
				for i, d := range v3 {
					if have[d.Name] || len(out) >= 100 {
						continue
					}
					d.CreatedAt, d.UpdatedAt = now+int64(i), now
					out = append(out, d)
					changedList = true
				}
				if changedList {
					_ = st.ReplaceShortcuts(out)
				}
				list = out
				_ = st.SetMeta("shortcuts_defaults_v3", "1")
				_ = st.SetMeta("shortcuts_defaults_v2", "1")
			}
			s.shortcuts = list
			if raw := st.GetMeta("shortcuts_recent"); raw != "" {
				var names []string
				if json.Unmarshal([]byte(raw), &names) == nil {
					s.recentShortcuts = names
				}
			}
		}
	}
	if st != nil {
		if s.settings.StartupPage == model.StartupPageLast {
			last := strings.TrimSpace(st.GetMeta("last_session_id"))
			if last != "" {
				for _, x := range s.sessions {
					if x.ID == last {
						s.current = last
						break
					}
				}
			}
		}
		// Record the page that is actually about to be shown (an empty id is
		// the new-chat page), so switching to "last" later always restores
		// the real last page rather than a stale session id.
		_ = st.SetMeta("last_session_id", s.current)
	}
	if s.current != "" && st != nil {
		if list, err := st.LoadMessages(s.current); err == nil {
			s.msgs[s.current] = normalizeMessages(list)
		}
		s.backfillUsageFromMessages(s.current)
	}
	return s
}

// rememberLastSessionLocked persists the page currently on screen so the
// optional "last page" startup mode can restore it on the next launch. Must
// be called with s.mu held.
func (s *Service) rememberLastSessionLocked() {
	if s.st != nil {
		_ = s.st.SetMeta("last_session_id", s.current)
	}
}

// SetRendererPromptProvider installs the provider for the editable renderer
// protocol prompt (usually a file loaded from the data directory).
func (s *Service) SetRendererPromptProvider(fn func() string) {
	s.mu.Lock()
	s.rendererPrompt = fn
	s.mu.Unlock()
}

// hiddenSendBlocksLocked returns the hidden protocol/tone blocks to prepend
// to the next outgoing message. Renderer protocol is injected once per
// conversation when content renderers are on and the prompt switch is on;
// it is merged with the tone block so existing conversations upgrade cleanly.
// Must be called with s.mu held.
func (s *Service) hiddenSendBlocksLocked(list []model.Message) string {
	blocks := ""
	if s.settings.ContentRenderers && s.rendererPrompt != nil {
		if text := strings.TrimSpace(s.rendererPrompt()); text != "" {
			has := false
			// Scan request fragments directly (newest first) so long histories do
			// not allocate a joined copy of every user message on each send.
			for i := len(list) - 1; i >= 0 && !has; i-- {
				m := &list[i]
				if m.Role != model.RoleUser {
					continue
				}
				for _, f := range m.Fragments {
					if f.Type != model.FragRequest {
						continue
					}
					if strings.Contains(f.Content, model.RendererPromptMarker) && model.HasRendererPrompt(f.Content) {
						has = true
						break
					}
				}
			}
			if !has {
				blocks = model.RendererPromptBlock(text)
			}
		}
	}
	if tb := toneSendBlockLocked(list, s.settings.Tone); tb != "" {
		if blocks != "" {
			blocks = blocks + "\n\n" + tb
		} else {
			blocks = tb
		}
	}
	if mb := s.memorySendBlockLocked(list); mb != "" {
		if blocks != "" {
			blocks = blocks + "\n\n" + mb
		} else {
			blocks = mb
		}
	}
	return blocks
}

// SetOnChange registers the callback invoked after state changes. It may be
// called from any goroutine; UI code typically wraps window.Update.
func (s *Service) SetOnChange(fn func()) {
	s.mu.Lock()
	s.onChange = fn
	s.mu.Unlock()
}

func (s *Service) changed() {
	s.mu.Lock()
	s.snapDirty = true
	fn := s.onChange
	s.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// Settings returns the current preferences.
func (s *Service) Settings() model.Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

// PatchSettings mutates settings under lock and persists them.
func (s *Service) PatchSettings(fn func(*model.Settings)) {
	s.mu.Lock()
	fn(&s.settings)
	s.settings.Normalize()
	set := s.settings
	st := s.st
	s.mu.Unlock()
	if st != nil {
		_ = st.SaveSettings(set)
	}
	s.changed()
}

// ToggleThinking flips the DeepThink switch used for the next message.
func (s *Service) ToggleThinking() {
	s.PatchSettings(func(set *model.Settings) { set.Thinking = !set.Thinking })
}

// ToggleSearch flips the web-search switch used for the next message.
func (s *Service) ToggleSearch() {
	s.PatchSettings(func(set *model.Settings) { set.Search = !set.Search })
}

// SetAttached records whether the bridge page currently accepts evaluation.
func (s *Service) SetAttached(v bool) {
	s.mu.Lock()
	s.attached = v
	s.mu.Unlock()
	s.changed()
}

// SetLoginURL stores where the login window should navigate.
func (s *Service) SetLoginURL(u string) {
	s.mu.Lock()
	s.auth.LoginURL = u
	s.snapDirty = true
	s.mu.Unlock()
}

// Current returns the ID of the shown session ("" for draft).
func (s *Service) Current() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}

// Snapshot builds an immutable copy of what the UI needs to draw one frame.
// The copy is cached between state changes so frames driven only by UI
// animations never re-clone the whole transcript.
func (s *Service) Snapshot() Snapshot {
	s.mu.RLock()
	if !s.snapDirty && s.snapCache != nil {
		snap := *s.snapCache
		s.mu.RUnlock()
		return snap
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.snapDirty && s.snapCache != nil {
		return *s.snapCache
	}
	snap := s.buildSnapshotLocked()
	s.snapCache = &snap
	s.snapDirty = false
	return snap
}

func (s *Service) buildSnapshotLocked() Snapshot {
	snap := Snapshot{
		CurrentID:      s.current,
		Draft:          s.current == "",
		Auth:           s.auth,
		Syncing:        s.syncing,
		LoadingMore:    s.loadingMore,
		LoadingHist:    s.loadingHist,
		HasMore:        s.hasMore,
		Notice:         s.notice,
		NoticeKind:     s.noticeKind,
		VerifyRequired: s.verifyRequired,
		User:           s.user,
		Settings:       s.settings,
		Attached:       s.attached,
		LastSyncedAt:   s.lastSyncedAt,
	}
	if len(s.memories) > 0 {
		snap.Memories = make([]model.Memory, len(s.memories))
		copy(snap.Memories, s.memories)
	}
	if len(s.shortcuts) > 0 {
		snap.Shortcuts = make([]model.Shortcut, len(s.shortcuts))
		copy(snap.Shortcuts, s.shortcuts)
	}
	if len(s.recentShortcuts) > 0 {
		snap.RecentShortcuts = make([]string, len(s.recentShortcuts))
		copy(snap.RecentShortcuts, s.recentShortcuts)
	}
	if snap.Auth.LoginURL == "" {
		snap.Auth.LoginURL = "https://chat.deepseek.com/sign_in"
	}
	// Sessions with the local draft at the top.
	snap.Sessions = make([]model.Session, 0, len(s.sessions)+1)
	snap.Sessions = append(snap.Sessions, model.Session{
		ID:        "",
		Title:     "新对话",
		UpdatedAt: model.NowMillis(),
		Draft:     true,
		ModelType: s.settingsDefaultModel(),
	})
	for _, x := range s.sessions {
		if s.hiddenSessions[x.ID] {
			continue
		}
		snap.Sessions = append(snap.Sessions, x)
	}
	if s.memReading {
		snap.MemoryActivity = "reading"
	} else if s.memAnalyzing {
		snap.MemoryActivity = "writing"
	}
	noticeHere := s.memNoticeSession == "" || s.memNoticeSession == s.current
	if s.memRemembered > 0 && noticeHere && time.Since(s.memRememberedAt) < memoryRememberedTTL {
		snap.MemoryRemembered = s.memRemembered
	}
	if (s.memUpdated > 0 || s.memForgotten > 0) && noticeHere && time.Since(s.memRememberedAt) < memoryRememberedTTL {
		snap.MemoryUpdated = s.memUpdated
		snap.MemoryForgotten = s.memForgotten
	}

	if list := s.msgs[s.current]; len(list) > 0 {
		// A cached transcript can contain a message still marked streaming
		// from an interrupted app run (quit, crash, macOS sleep). Only the turn
		// this service is actively running may stay streaming; everything else
		// is finalised as stopped so its timer can never tick forever.
		activeAssist := ""
		if s.active != nil && s.active.running && s.active.sessionID == s.current {
			activeAssist = s.active.assistLocalID
		}
		snap.Messages = make([]model.Message, len(list))
		for i, m := range list {
			copyM := m.Clone()
			if copyM.Role == model.RoleAssistant && copyM.Status == model.StatusStream &&
				(activeAssist == "" || copyM.ID != activeAssist) {
				copyM.Status = model.StatusStopped
				if copyM.Error == "" {
					copyM.Error = "已停止生成"
				}
				list[i].Status = model.StatusStopped
				if list[i].Error == "" {
					list[i].Error = "已停止生成"
				}
			}
			snap.Messages[i] = copyM
			if len(m.Fragments) > 0 {
				// Clone is shallow for fragment strings, which are immutable.
			}
		}
	}
	for _, m := range snap.Messages {
		if m.Role == model.RoleAssistant {
			snap.TotalTurns++
		}
	}
	if s.active != nil && s.active.running {
		snap.ActiveID = s.active.sessionID
		snap.Streaming = s.active.sessionID == s.current || (s.current == "" && s.active.sessionID == "")
		snap.Generating = true
		snap.ActiveKind, snap.ActiveLang = s.activeActivityLocked()
		if !s.active.startedAt.IsZero() {
			snap.StreamStartedAt = s.active.startedAt
		}
	}
	if !s.lastStreamEndedAt.IsZero() {
		snap.StreamEndedAt = s.lastStreamEndedAt
		snap.StreamEndStarted = s.lastStreamStartedAt
		snap.StreamEndID = s.lastStreamMsgID
		snap.StreamEndSess = s.lastStreamSession
	}
	return snap
}

// activeActivityLocked describes what the live assistant turn is doing: a
// language-tagged code block while writing code, a thinking phase, or plain
// prose. Read on the snapshot path; holds s.mu.
func (s *Service) activeActivityLocked() (kind, lang string) {
	a := s.active
	if a == nil {
		return "", ""
	}
	var m *model.Message
	if list, ok := s.msgs[a.sessionID]; ok {
		for i := range list {
			if list[i].ID == a.assistLocalID {
				m = &list[i]
				break
			}
		}
	}
	if m == nil {
		for _, list := range s.msgs {
			for i := range list {
				if list[i].ID == a.assistLocalID {
					m = &list[i]
					break
				}
			}
			if m != nil {
				break
			}
		}
	}
	if m == nil {
		return "thinking", ""
	}
	body := m.Text()
	thinking := m.Thinking()
	if thinking != "" && strings.TrimSpace(body) == "" {
		// The model is still working through its reasoning trace. If the
		// trace itself is writing a code block, mirror that.
		if l, ok := openCodeFenceLang(thinking); ok {
			return "code", l
		}
		return "thinking", ""
	}
	if l, ok := openCodeFenceLang(body); ok {
		return "code", l
	}
	return "writing", ""
}

// openCodeFenceLang reports the language of the last currently-open fenced
// code block in text (an odd fence that has not been closed yet).
func openCodeFenceLang(text string) (string, bool) {
	if text == "" {
		return "", false
	}
	lines := strings.Split(text, "\n")
	open := false
	lang := ""
	var fenceCh byte
	fenceLen := 0
	for _, line := range lines {
		t := strings.TrimLeft(line, " \t")
		// Only column-leading fences open/close; indented lines inside code
		// stay content.
		if line != t {
			continue
		}
		n := 0
		for n < len(t) && (t[n] == '`' || t[n] == '~') {
			n++
		}
		if !open {
			if n >= 3 {
				open = true
				fenceCh = t[0]
				fenceLen = n
				lang = strings.TrimSpace(t[n:])
				if i := strings.IndexAny(lang, " \t{:,;"); i >= 0 {
					lang = lang[:i]
				}
			}
			continue
		}
		if n >= fenceLen && t[0] == fenceCh && strings.TrimSpace(t[n:]) == "" {
			open = false
			lang = ""
		}
	}
	if !open {
		return "", false
	}
	return normalizeCodeLang(lang), true
}

// normalizeCodeLang maps common fence info strings onto a canonical badge
// key used by the sidebar activity indicator.
func normalizeCodeLang(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "text", "txt", "plain", "plaintext", "output", "log":
		return "code"
	case "py", "python", "python3", "py3":
		return "python"
	case "html", "htm", "xhtml", "html5", "vue", "svelte":
		return "html"
	case "js", "javascript", "jsx", "mjs", "cjs", "node", "nodejs":
		return "js"
	case "ts", "typescript", "tsx":
		return "ts"
	case "css", "scss", "sass", "less", "stylus":
		return "css"
	case "go", "golang":
		return "go"
	case "rs", "rust":
		return "rust"
	case "java":
		return "java"
	case "kt", "kotlin", "kts":
		return "kotlin"
	case "c", "h", "objc", "objective-c":
		return "c"
	case "cpp", "c++", "cc", "cxx", "hpp", "hh":
		return "cpp"
	case "cs", "csharp", "c#":
		return "csharp"
	case "swift":
		return "swift"
	case "rb", "ruby":
		return "ruby"
	case "php":
		return "php"
	case "sh", "bash", "zsh", "shell", "fish", "console", "terminal":
		return "bash"
	case "sql", "mysql", "postgres", "postgresql", "sqlite":
		return "sql"
	case "json", "jsonc", "json5":
		return "json"
	case "yaml", "yml":
		return "yaml"
	case "md", "markdown":
		return "markdown"
	case "xml", "svg":
		return "xml"
	case "dart":
		return "dart"
	case "lua":
		return "lua"
	case "r":
		return "r"
	case "toml", "ini", "conf", "dockerfile":
		return "config"
	case "diff", "patch":
		return "diff"
	default:
		return "code"
	}
}

// settingsDefaultModel returns the model hint used by drafts.
func (s *Service) settingsDefaultModel() string { return "" }

func normalizeMessages(list []model.Message) []model.Message {
	for i := range list {
		if list[i].Fragments == nil {
			list[i].Fragments = []model.Fragment{}
		}
	}
	return list
}

// messageHasContent reports whether an assistant message produced any visible
// text or thinking.
func messageHasContent(m *model.Message) bool {
	if m == nil {
		return false
	}
	return strings.TrimSpace(m.Text()) != "" || strings.TrimSpace(m.Thinking()) != ""
}

// usableAssistantParent reports whether m can safely be used as the
// parent_message_id of the next completion. DeepSeek rejects ids of messages
// it never persisted ("invalid message id"), which happens for empty
// placeholders created locally or for stopped/errored turns that produced no
// content before the server discarded them.
func usableAssistantParent(m *model.Message) bool {
	if m == nil || m.Role != model.RoleAssistant || m.ID == "" || isLocalID(m.ID) {
		return false
	}
	if messageHasContent(m) {
		return true
	}
	switch m.Status {
	case model.StatusError, model.StatusStopped, model.StatusTimeout, model.StatusFiltered:
		return false
	}
	if m.Issue != "" || m.FinishReason != "" {
		return false
	}
	return m.Completed || len(m.Fragments) > 0
}

// trimDeadTail drops trailing turns that never became a usable answer on the
// server (empty stopped/errored placeholders and the user prompt that produced
// them) and returns the trimmed transcript plus the last usable assistant id
// to use as parent_message_id ("" when none).
func trimDeadTail(list []model.Message) ([]model.Message, string) {
	parentID := ""
	keep := 0
	for i := len(list) - 1; i >= 0; i-- {
		if usableAssistantParent(&list[i]) {
			parentID = list[i].ID
			keep = i + 1
			break
		}
	}
	if keep == 0 {
		// No server-backed assistant yet: only drop a trailing failed turn
		// (dead assistant placeholder plus the user prompt that produced it).
		cut := len(list)
		for cut > 0 {
			last := &list[cut-1]
			if !deadAssistantTurn(last) {
				break
			}
			cut--
			if cut > 0 && list[cut-1].Role == model.RoleUser {
				cut--
			}
		}
		keep = cut
	}
	if keep < len(list) {
		list = append([]model.Message(nil), list[:keep]...)
	}
	return list, parentID
}

// deadAssistantTurn reports whether an assistant row is an unfinished or
// failed placeholder that the server never persisted as a usable turn.
func deadAssistantTurn(m *model.Message) bool {
	if m == nil || m.Role != model.RoleAssistant || usableAssistantParent(m) {
		return false
	}
	if m.Status == model.StatusOK && m.Error == "" && m.Issue == "" && m.FinishReason == "" &&
		(m.Completed || messageHasContent(m)) {
		return false
	}
	return true
}

// messagesNeedHistoryHeal reports whether a cached transcript contains local
// assistant placeholders that only the server copy can resolve.
func messagesNeedHistoryHeal(list []model.Message) bool {
	for i := range list {
		m := &list[i]
		if m.Role == model.RoleAssistant && isLocalID(m.ID) {
			return true
		}
	}
	return false
}

// messagesNeedContinueHeal reports whether a cached transcript contains an
// unfinished or failed assistant answer whose authoritative copy lives on the
// server. Opening such a conversation refreshes it in the background, so a
// stale partial answer (for example a stream that died mid-reply) is replaced
// by the completed answer the web shows instead of offering a continue that
// the server will refuse.
func messagesNeedContinueHeal(list []model.Message) bool {
	for i := range list {
		m := &list[i]
		if m.Role == model.RoleAssistant && m.NeedsContinue() {
			return true
		}
	}
	return false
}

// shouldHealAfterFailure reports whether a failed turn left local error
// placeholders next to a transcript the server already knows about. A brand
// new conversation that fails before the server stores anything keeps its
// local turn so the user can retry; an established conversation resyncs so
// phantom bubbles never linger.
func shouldHealAfterFailure(list []model.Message) bool {
	hasServer, hasLocal := false, false
	for i := range list {
		m := &list[i]
		if m.Role != model.RoleAssistant {
			continue
		}
		if isLocalID(m.ID) {
			if m.Status != model.StatusStream {
				hasLocal = true
			}
			continue
		}
		if usableAssistantParent(m) {
			hasServer = true
		}
	}
	return hasServer && hasLocal
}

// collapseServerBranches folds DeepSeek's flat history_messages array into the
// single branch the web client displays. The server returns every branch
// (regenerated answers are siblings sharing the same parent), while the web
// shows only the active branch — the chain ending at currentID — and offers a
// pager to reach the other answers. Sibling assistant messages become the
// active answer's Previous versions (oldest first) instead of separate rows.
func collapseServerBranches(list []model.Message, currentID string) []model.Message {
	if len(list) < 2 {
		return list
	}
	idIdx := make(map[string]int, len(list))
	for i := range list {
		if list[i].ID != "" {
			idIdx[list[i].ID] = i
		}
	}
	children := make(map[string][]int, len(list))
	roots := make([]int, 0, 1)
	for i := range list {
		pid := list[i].ParentID
		if pid == "" {
			roots = append(roots, i)
			continue
		}
		if _, ok := idIdx[pid]; ok {
			children[pid] = append(children[pid], i)
		} else {
			roots = append(roots, i)
		}
	}
	if len(roots) == 0 {
		return list
	}
	latestChild := func(pid string) int {
		kids := children[pid]
		if len(kids) == 0 {
			return -1
		}
		best := kids[0]
		for _, k := range kids[1:] {
			if list[k].CreatedAt > list[best].CreatedAt {
				best = k
			}
		}
		return best
	}
	// preferred records the child on the path to currentID, so branch points
	// along that chain keep the web's selected answer while every other branch
	// point falls back to the newest child.
	preferred := make(map[string]int, 8)
	if idx, ok := idIdx[currentID]; ok && currentID != "" {
		for cur := idx; ; {
			pid := list[cur].ParentID
			if pid == "" {
				break
			}
			p, ok := idIdx[pid]
			if !ok {
				break
			}
			if _, dup := preferred[pid]; !dup {
				preferred[pid] = cur
			}
			cur = p
		}
	}
	path := make([]int, 0, len(list))
	seen := make(map[int]bool, len(list))
	for _, root := range roots {
		if seen[root] {
			continue
		}
		cur := root
		for cur >= 0 && !seen[cur] {
			seen[cur] = true
			path = append(path, cur)
			next := -1
			if k, ok := preferred[list[cur].ID]; ok && !seen[k] {
				next = k
			} else {
				next = latestChild(list[cur].ID)
				if next >= 0 && seen[next] {
					next = -1
				}
			}
			cur = next
		}
	}
	out := make([]model.Message, 0, len(path))
	for _, idx := range path {
		m := list[idx].Clone()
		if m.Role == model.RoleAssistant && m.ParentID != "" {
			sibs := make([]int, 0, 2)
			for _, k := range children[m.ParentID] {
				if k == idx || list[k].Role != model.RoleAssistant || isLocalID(list[k].ID) {
					continue
				}
				if !messageHasContent(&list[k]) && len(list[k].Fragments) == 0 {
					continue
				}
				sibs = append(sibs, k)
			}
			if len(sibs) > 0 {
				sort.SliceStable(sibs, func(a, b int) bool {
					ca, cb := list[sibs[a]].CreatedAt, list[sibs[b]].CreatedAt
					if ca != cb {
						return ca < cb
					}
					return sibs[a] < sibs[b]
				})
				prev := make([]*model.Message, 0, len(sibs))
				for _, k := range sibs {
					p := list[k].Clone()
					p.AltAnswer = nil
					p.Previous = nil
					prev = append(prev, &p)
				}
				if len(prev) > 0 {
					m.Previous = prev
					m.AltAnswer = nil
				}
			}
		}
		out = append(out, m)
	}
	return out
}

// SetNotice sets a transient banner. kind: info | warn | error | auth.
func (s *Service) SetNotice(kind, text string) {
	s.mu.Lock()
	s.notice, s.noticeKind = text, kind
	s.mu.Unlock()
	s.changed()
}

// ClearNotice removes the banner.
func (s *Service) ClearNotice() {
	s.mu.Lock()
	wasVerify := s.noticeKind == "verify"
	if s.notice != "" {
		s.notice, s.noticeKind = "", ""
	}
	if wasVerify {
		s.verifyRequired = false
		s.verifyChallenge = nil
		s.pendingRetry = nil
	}
	s.mu.Unlock()
	s.changed()
}

// VerifyChallenge returns a copy of the pending captcha challenge, if any.
func (s *Service) VerifyChallenge() *transport.Challenge {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.verifyChallenge == nil {
		return nil
	}
	c := *s.verifyChallenge
	return &c
}

// markVerifyRequiredLocked raises the verification notice. Callers must hold
// s.mu. The challenge payload, when present, is kept for the captcha modal.
func (s *Service) markVerifyRequiredLocked(err error) {
	msg := "服务端拒绝回答，需要完成安全验证（验证码）。请完成验证后重试。"
	var te *transport.Error
	if errors.As(err, &te) && te.Kind == transport.ErrProtocol && te.Code == 1 && !transport.IsVerify(err) {
		msg = "请求被服务端拒绝（业务码 1），可能触发了安全验证（验证码）。请完成验证后重试。"
	}
	if ch := transport.ChallengeOf(err); ch != nil {
		s.verifyChallenge = ch
		msg = "服务端要求完成安全验证（验证码），请完成弹出的验证后继续。"
	} else {
		s.verifyChallenge = nil
	}
	s.verifyRequired = true
	s.notice = tr(msg)
	s.noticeKind = "verify"
}

// ClearVerify dismisses the in-app verification prompt after the user has
// completed the challenge in the embedded page.
func (s *Service) ClearVerify() {
	s.mu.Lock()
	was := s.verifyRequired || s.noticeKind == "verify"
	s.verifyRequired = false
	s.verifyChallenge = nil
	s.pendingRetry = nil
	if s.noticeKind == "verify" {
		s.notice, s.noticeKind = "", ""
	}
	s.mu.Unlock()
	if was {
		s.changed()
	}
}

// RetryAfterVerify removes the failed local turn and re-sends its prompt once
// a captcha has been solved. Returns true when the retry started; callers
// should fall back to asking the user to re-send when it returns false.
func (s *Service) RetryAfterVerify() bool {
	s.mu.Lock()
	pr := s.pendingRetry
	s.pendingRetry = nil
	s.verifyChallenge = nil
	s.verifyRequired = false
	if s.noticeKind == "verify" {
		s.notice, s.noticeKind = "", ""
	}
	if pr == nil {
		s.mu.Unlock()
		s.changed()
		return false
	}
	kind := pr.kind
	if kind == "" {
		kind = "send"
	}
	if kind == "continue" || kind == "regenerate" {
		assistID := pr.assistID
		sess := pr.sessionID
		s.mu.Unlock()
		s.changed()
		if kind == "continue" {
			return s.ContinueGeneration(sess, assistID)
		}
		return s.Regenerate(sess, assistID)
	}
	if s.current != pr.sessionID || (pr.text == "" && len(pr.atts) == 0) {
		s.mu.Unlock()
		s.changed()
		return false
	}
	list := s.msgs[pr.sessionID]
	out := make([]model.Message, 0, len(list))
	removed := false
	for _, m := range list {
		if m.ID == pr.userID || m.ID == pr.assistID {
			removed = true
			continue
		}
		out = append(out, m)
	}
	if removed {
		s.msgs[pr.sessionID] = out
	}
	s.mu.Unlock()
	s.changed()
	return s.SendWithAttachments(pr.text, pr.atts)
}

// Start runs the silent post-launch check: verify the cached login, then sync
// sessions and refresh the open conversation if authenticated. The caller has
// already rendered the cached UI before calling.
func (s *Service) Start(ctx context.Context) {
	go func() {
		st := s.CheckAuth(ctx)
		if st == model.AuthAuthenticated {
			s.SyncSessions(ctx)
			if id := s.Current(); id != "" {
				s.RefreshHistory(ctx, id, false)
			}
		}
		s.mu.RLock()
		needRetry := st == model.AuthOffline || st == model.AuthUnknown
		s.mu.RUnlock()
		if needRetry {
			s.armAuthRetry()
		}
	}()
}

// armAuthRetry schedules one background re-check after a network failure.
// It is deliberately single-shot with a delay: no polling loops.
func (s *Service) armAuthRetry() {
	s.mu.Lock()
	if s.retryArmed {
		s.mu.Unlock()
		return
	}
	s.retryArmed = true
	s.mu.Unlock()
	go func() {
		t := time.NewTimer(8 * time.Second)
		defer t.Stop()
		<-t.C
		s.mu.Lock()
		s.retryArmed = false
		status := s.auth.Status
		s.mu.Unlock()
		if status == model.AuthOffline || status == model.AuthUnknown {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if s.CheckAuth(ctx) == model.AuthAuthenticated {
				s.SyncSessions(ctx)
				if id := s.Current(); id != "" {
					s.RefreshHistory(ctx, id, false)
				}
			}
		}
	}()
}

// CheckAuth asks the server who we are. Only an explicit auth rejection
// (http 401 or a known business auth code) marks the user signed out; network,
// timeout, 429 and 5xx keep the cached state and report offline.
func (s *Service) CheckAuth(ctx context.Context) model.AuthStatus {
	if !transportAttached(s.tr) {
		s.mu.Lock()
		s.auth.Status = model.AuthOffline
		s.auth.Checked = time.Now()
		s.auth.Detail = tr("bridge 页面尚未就绪")
		s.mu.Unlock()
		s.changed()
		return model.AuthOffline
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	user, err := s.tr.CurrentUser(cctx)
	s.mu.Lock()
	s.auth.Checked = time.Now()
	var status model.AuthStatus
	switch {
	case err == nil:
		status = model.AuthAuthenticated
		s.user = user
		s.auth.Detail = ""
		s.notice, s.noticeKind = "", ""
	case transport.IsAuth(err):
		status = model.AuthUnauthenticated
		s.user = model.User{}
		s.auth.Detail = tr("服务端明确返回登录已失效")
		s.notice, s.noticeKind = tr("登录状态已失效，请重新登录。本地缓存仍保留。"), "auth"
	default:
		status = model.AuthOffline
		s.auth.Detail = sanitizeErr(err)
		if s.auth.Status != model.AuthAuthenticated {
			if s.notice == "" {
				s.notice, s.noticeKind = tr("网络不可用，正在显示本地缓存；登录状态未受影响。"), "warn"
			}
		}
	}
	s.auth.Status = status
	s.mu.Unlock()
	s.changed()
	return status
}

func transportAttached(tr transport.Transport) bool {
	type attacher interface{ Attached() bool }
	if a, ok := tr.(attacher); ok {
		return a.Attached()
	}
	return tr != nil
}

// ReportAuth records an auth probe result observed by the login watcher
// without issuing another request. detail is a short sanitized reason.
func (s *Service) ReportAuth(status model.AuthStatus, detail string) {
	s.mu.Lock()
	prev := s.auth.Status
	s.auth.Status = status
	s.auth.Checked = time.Now()
	s.auth.Detail = detail
	switch status {
	case model.AuthUnauthenticated:
		s.user = model.User{}
		s.notice, s.noticeKind = tr("登录状态已失效或尚未登录，请重新登录。本地缓存仍保留。"), "auth"
	case model.AuthOffline:
		if prev != model.AuthAuthenticated {
			s.notice, s.noticeKind = tr("网络不可用，正在显示本地缓存；登录状态未受影响。"), "warn"
		}
	case model.AuthAuthenticated:
		s.notice, s.noticeKind = "", ""
	}
	s.mu.Unlock()
	s.changed()
}

// Logout signs out on the server (best effort), then clears the cached
// sessions and transcripts. It is only called after explicit user
// confirmation in settings.
func (s *Service) Logout() {
	s.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = s.tr.Logout(ctx)
	s.mu.Lock()
	s.sessions = nil
	s.msgs = map[string][]model.Message{}
	s.current = ""
	s.hasMore = false
	s.nextCursor = nil
	s.lastHistory = map[string]time.Time{}
	s.auth.Status = model.AuthUnauthenticated
	s.user = model.User{}
	s.auth.Checked = time.Now()
	s.auth.Detail = tr("用户主动退出登录")
	s.notice, s.noticeKind = tr("已退出登录，本机缓存已清除。"), "info"
	if s.st != nil {
		_ = s.st.ClearAll()
	}
	s.mu.Unlock()
	s.changed()
}

// MarkAuthenticated is called by the login watcher after the user completed
// login in the WebView. user is the profile read by the same probe (memory
// only). It runs the sync pass in the background.
func (s *Service) MarkAuthenticated(user model.User) {
	s.mu.Lock()
	s.auth.Status = model.AuthAuthenticated
	if user.ID != "" {
		s.user = user
	}
	s.auth.Checked = time.Now()
	s.auth.Detail = ""
	s.notice, s.noticeKind = "", ""
	s.mu.Unlock()
	s.changed()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		s.SyncSessions(ctx)
		// Never jump away from the new-chat page after login/sync: the
		// startup page is decided by the startup-page setting in New().
		if id := s.Current(); id != "" {
			s.RefreshHistory(ctx, id, false)
		}
	}()
}

// SyncNow re-checks auth and syncs sessions; used by manual refresh.
func (s *Service) SyncNow() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		switch s.CheckAuth(ctx) {
		case model.AuthAuthenticated:
			s.SyncSessions(ctx)
			if id := s.Current(); id != "" {
				s.RefreshHistory(ctx, id, true)
			}
		case model.AuthOffline:
			s.armAuthRetry()
		}
	}()
}

// SyncSessions fetches the newest page of sessions and merges it with local
// state. Server order is authoritative for returned rows; older cached rows
// stay available until load-more replaces them.
func (s *Service) SyncSessions(ctx context.Context) {
	s.mu.Lock()
	if s.syncing {
		s.mu.Unlock()
		return
	}
	s.syncing = true
	s.mu.Unlock()
	s.changed()
	defer func() {
		s.mu.Lock()
		s.syncing = false
		s.mu.Unlock()
		s.changed()
	}()

	page, err := s.tr.FetchSessions(ctx, nil, 60)
	if err != nil {
		s.handleSyncErr(err, "会话列表")
		return
	}
	s.mu.Lock()
	byID := make(map[string]model.Session, len(s.sessions))
	for _, x := range s.sessions {
		byID[x.ID] = x
	}
	for _, x := range page.Sessions {
		if x.ID == "" || s.hiddenSessions[x.ID] {
			continue
		}
		byID[x.ID] = x
	}
	list := make([]model.Session, 0, len(byID))
	for _, x := range byID {
		if s.hiddenSessions[x.ID] {
			continue
		}
		list = append(list, x)
	}
	model.SortSessions(list)
	s.sessions = list
	s.nextCursor = page.Next
	s.hasMore = page.HasMore
	s.lastSyncedAt = time.Now()
	if s.auth.Status == model.AuthAuthenticated {
		s.syncing = false
	}
	visible := make([]model.Session, 0, len(page.Sessions))
	for _, x := range page.Sessions {
		if x.ID != "" && !s.hiddenSessions[x.ID] {
			visible = append(visible, x)
		}
	}
	s.mu.Unlock()
	if s.st != nil {
		_ = s.st.UpsertSessions(visible)
	}
	s.changed()
}

// LoadMoreSessions fetches the next older page.
func (s *Service) LoadMoreSessions() {
	s.mu.Lock()
	if s.loadingMore || !s.hasMore || s.nextCursor == nil {
		s.mu.Unlock()
		return
	}
	cur := *s.nextCursor
	s.loadingMore = true
	s.mu.Unlock()
	s.changed()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		page, err := s.tr.FetchSessions(ctx, &cur, 60)
		s.mu.Lock()
		s.loadingMore = false
		if err != nil {
			s.mu.Unlock()
			s.handleSyncErr(err, "更多会话")
			return
		}
		byID := make(map[string]model.Session, len(s.sessions))
		for _, x := range s.sessions {
			byID[x.ID] = x
		}
		for _, x := range page.Sessions {
			if x.ID == "" || s.hiddenSessions[x.ID] {
				continue
			}
			byID[x.ID] = x
		}
		list := make([]model.Session, 0, len(byID))
		for _, x := range byID {
			if s.hiddenSessions[x.ID] {
				continue
			}
			list = append(list, x)
		}
		model.SortSessions(list)
		s.sessions = list
		s.nextCursor = page.Next
		s.hasMore = page.HasMore && page.Next != nil
		visible := make([]model.Session, 0, len(page.Sessions))
		for _, x := range page.Sessions {
			if x.ID != "" && !s.hiddenSessions[x.ID] {
				visible = append(visible, x)
			}
		}
		s.mu.Unlock()
		if s.st != nil {
			_ = s.st.UpsertSessions(visible)
		}
		s.changed()
	}()
}

func (s *Service) handleSyncErr(err error, what string) {
	if transport.IsAuth(err) {
		s.mu.Lock()
		s.auth.Status = model.AuthUnauthenticated
		s.auth.Checked = time.Now()
		s.auth.Detail = tr("同步时服务端返回登录失效")
		s.notice, s.noticeKind = tr("登录状态已失效，请重新登录。本地缓存仍保留。"), "auth"
		s.mu.Unlock()
		s.changed()
		return
	}
	s.mu.Lock()
	text := tr("同步") + tr(what) + tr("失败：") + sanitizeErr(err)
	if transport.KindOf(err) == transport.ErrRateLimit {
		text = tr("请求过于频繁，已暂停同步；登录状态已保留，请稍后再试。")
	}
	s.notice, s.noticeKind = text, "warn"
	s.mu.Unlock()
	s.changed()
}

// SelectSession switches the visible conversation and loads its cached
// messages immediately; a background history refresh runs at most once every
// 20 seconds per session.
func (s *Service) SelectSession(id string) {
	s.mu.Lock()
	if s.current == id {
		s.mu.Unlock()
		return
	}
	s.current = id
	s.rememberLastSessionLocked()
	loadedCached := false
	if id != "" {
		if _, ok := s.msgs[id]; !ok && s.st != nil {
			if list, err := s.st.LoadMessages(id); err == nil {
				list, _ = trimDeadTail(collapseServerBranches(normalizeMessages(list), ""))
				s.msgs[id] = list
				loadedCached = true
			}
		}
	}
	needHistory := id != "" && len(s.msgs[id]) == 0
	s.mu.Unlock()
	s.changed()
	if loadedCached {
		// The ledger backfill writes one row per historical turn. Running it
		// on the UI thread made switching to a not-yet-visited cache entry
		// stall for hundreds of milliseconds; the transcript is already on
		// screen by the time it runs, and it never changes the visible list.
		go s.backfillUsageFromMessages(id)
		// Older builds replaced references[] on each streamed APPEND patch,
		// leaving a truncated citation table in cache. Refresh that transcript
		// once in the background (the server copy is complete) so citation
		// numbering and previews heal without the user re-opening the chat.
		s.mu.RLock()
		needsRefs := messagesNeedRefRepair(s.msgs[id]) || shouldHealAfterFailure(s.msgs[id]) ||
			messagesNeedContinueHeal(s.msgs[id])
		s.mu.RUnlock()
		if needsRefs {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
				defer cancel()
				s.RefreshHistory(ctx, id, false)
			}()
		}
	}
	if needHistory {
		// Only conversations with no local transcript need a network fetch
		// on open. Refreshing a cached conversation in the background right
		// after painting it replaced the slice a second later ("it rendered,
		// then refreshed"); the startup sync and manual refresh still fetch
		// history in the background.
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			s.RefreshHistory(ctx, id, false)
		}()
	}
}

// NewChat switches to the local draft. A running stream for another session
// is stopped so the single-flight lane stays for the visible conversation.
func (s *Service) NewChat() {
	s.Stop()
	s.mu.Lock()
	s.current = ""
	s.msgs[""] = nil
	s.rememberLastSessionLocked()
	s.mu.Unlock()
	s.changed()
}

// RefreshHistory loads /chat/history_messages for id and replaces the cached
// transcript (the request omits cache_version, so the server returns the full
// list). It never runs while that session has a live stream.
func (s *Service) RefreshHistory(ctx context.Context, id string, manual bool) {
	if id == "" {
		return
	}
	s.mu.Lock()
	if s.active != nil && s.active.running && s.active.sessionID == id {
		s.mu.Unlock()
		return
	}
	if s.st == nil && s.tr == nil {
		s.mu.Unlock()
		return
	}
	s.loadingHist = true
	s.mu.Unlock()
	if manual {
		s.changed()
	}
	h, err := s.tr.FetchHistory(ctx, id)
	s.mu.Lock()
	s.loadingHist = false
	stillIdle := !(s.active != nil && s.active.running && s.active.sessionID == id)
	if err != nil {
		s.mu.Unlock()
		if manual {
			s.handleSyncErr(err, "对话记录")
		}
		return
	}
	if h.Invalid {
		// Server explicitly says this session id no longer exists.
		s.removeSessionLocked(id)
		s.mu.Unlock()
		if s.st != nil {
			_ = s.st.DeleteSession(id)
		}
		s.changed()
		return
	}
	if !stillIdle {
		s.mu.Unlock()
		return
	}
	list := collapseServerBranches(normalizeMessages(h.Messages), h.CurrentMsgID)
	// A background history refresh that returns the same visible transcript
	// must stay completely silent. reflect.DeepEqual also looked at cache-only
	// metadata (timestamps, usage, fragment ids) that the server omits or
	// formats differently, so a healthy cached transcript still got replaced
	// and repainted once after opening ("content appears, then refreshes").
	sameMsgs := reflect.DeepEqual(s.msgs[id], list)
	sameVisible := sameMsgs || sameVisibleTranscript(s.msgs[id], list)
	if !sameMsgs {
		s.msgs[id] = list
	}
	s.lastHistory[id] = time.Now()
	metaChanged := s.mergeSessionLocked(h.Session, id)
	visible := s.current == id
	recs := s.usageRecordsForListLocked(id, list)
	s.mu.Unlock()
	if s.st != nil && (!sameMsgs || metaChanged) {
		if !sameMsgs {
			_ = s.st.ReplaceMessages(id, list)
		}
		if h.Session.Title != "" && metaChanged {
			_ = s.st.UpsertSessions([]model.Session{h.Session})
		}
	}
	if s.st != nil {
		for _, rec := range recs {
			_ = s.st.EnsureUsageRecord(rec)
		}
	}
	// Only a visible transcript change, or a session-list change (title,
	// order), needs a frame; refreshing a conversation the user is not
	// looking at updates the cache silently.
	if metaChanged || (!sameVisible && visible) {
		s.changed()
	}
}

// sameVisibleTranscript compares only what the transcript actually draws, so
// server metadata differences do not trigger a pointless repaint.
func sameVisibleTranscript(a, b []model.Message) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !sameVisibleMessage(&a[i], &b[i]) {
			return false
		}
	}
	return true
}

func sameVisibleMessage(x, y *model.Message) bool {
	if x.ID != y.ID || x.Role != y.Role || x.Status != y.Status ||
		x.Error != y.Error || x.FinishReason != y.FinishReason ||
		x.Issue != y.Issue || x.IssueKind != y.IssueKind ||
		x.Feedback != y.Feedback || x.BanEdit != y.BanEdit ||
		x.BanRegenerate != y.BanRegenerate {
		return false
	}
	if len(x.Previous) != len(y.Previous) {
		return false
	}
	for i := range x.Previous {
		px, py := x.Previous[i], y.Previous[i]
		if px == nil || py == nil {
			if px != py {
				return false
			}
			continue
		}
		if !sameVisibleMessage(px, py) {
			return false
		}
	}
	if len(x.Fragments) != len(y.Fragments) {
		return false
	}
	for j := range x.Fragments {
		fx, fy := x.Fragments[j], y.Fragments[j]
		if fx.Type != fy.Type || fx.Content != fy.Content || fx.Status != fy.Status ||
			fx.ElapsedSecs != fy.ElapsedSecs || !reflect.DeepEqual(fx.Queries, fy.Queries) ||
			!reflect.DeepEqual(fx.Results, fy.Results) || !reflect.DeepEqual(fx.Result, fy.Result) ||
			!reflect.DeepEqual(fx.References, fy.References) || !reflect.DeepEqual(fx.Files, fy.Files) {
			return false
		}
	}
	return true
}

func (s *Service) removeSessionLocked(id string) {
	out := s.sessions[:0]
	for _, x := range s.sessions {
		if x.ID != id {
			out = append(out, x)
		}
	}
	s.sessions = out
	delete(s.msgs, id)
	if s.current == id {
		if len(s.sessions) > 0 {
			s.current = s.sessions[0].ID
		} else {
			s.current = ""
		}
		s.rememberLastSessionLocked()
	}
}

func (s *Service) mergeSessionLocked(from model.Session, id string) bool {
	if from.ID == "" {
		from.ID = id
	}
	changed := false
	for i := range s.sessions {
		if s.sessions[i].ID == id {
			if from.Title != "" && from.Title != s.sessions[i].Title {
				s.sessions[i].Title = from.Title
				changed = true
			}
			if from.UpdatedAt > 0 && from.UpdatedAt != s.sessions[i].UpdatedAt {
				s.sessions[i].UpdatedAt = from.UpdatedAt
				changed = true
			}
			if from.ModelType != "" && from.ModelType != s.sessions[i].ModelType {
				s.sessions[i].ModelType = from.ModelType
				changed = true
			}
		}
	}
	return changed
}

// DeleteSession removes a session on the server and locally. When offline,
// local removal still succeeds for the cache while the server call may fail
// with a notice.
func (s *Service) DeleteSession(id string) {
	if id == "" {
		return
	}
	s.mu.Lock()
	if s.active != nil && s.active.running && s.active.sessionID == id {
		s.mu.Unlock()
		s.SetNotice("warn", tr("该会话正在生成回复，请先停止再删除。"))
		return
	}
	s.removeSessionLocked(id)
	s.mu.Unlock()
	if s.st != nil {
		_ = s.st.DeleteSession(id)
	}
	s.changed()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := s.tr.DeleteSession(ctx, id); err != nil && transport.IsAuth(err) {
			s.handleSyncErr(err, "删除会话")
		}
	}()
}

// Send appends the user's prompt and an assistant placeholder, then runs the
// completion in the background. It returns false when there is a live turn.
func (s *Service) Send(text string) bool {
	return s.SendWithAttachments(text, nil)
}

// toneSendBlockLocked returns the hidden tone instruction to prepend to the
// next outgoing message, or "" when nothing should be injected. Must be called
// with s.mu held.
func toneSendBlockLocked(list []model.Message, selected string) string {
	if selected == "" {
		return ""
	}
	hasUser := false
	active := ""
	for i := len(list) - 1; i >= 0; i-- {
		m := &list[i]
		if m.Role != model.RoleUser {
			continue
		}
		hasUser = true
		id := ""
		for _, f := range m.Fragments {
			if f.Type == model.FragRequest {
				if v := model.ToneIDFromMessage(f.Content); v != "" {
					id = v
				}
			}
		}
		if id != "" {
			active = id
			break
		}
	}
	if !hasUser {
		return model.ToneBlock(selected, false)
	}
	if selected == active {
		return ""
	}
	return model.ToneBlock(selected, true)
}

// SendWithAttachments appends the user's prompt (plus optional uploaded
// attachment descriptors) and an assistant placeholder, then streams the
// completion in the background.
func (s *Service) SendWithAttachments(text string, atts []OutAttachment) bool {
	text = strings.TrimSpace(text)
	if text == "" && len(atts) == 0 {
		return false
	}
	s.mu.Lock()
	if s.auth.Status == model.AuthUnauthenticated {
		s.mu.Unlock()
		s.SetNotice("auth", tr("请先登录 DeepSeek，登录后会自动同步并发送。"))
		return false
	}
	preempted := false
	var preemptStop transport.Stream
	if s.active != nil && s.active.running {
		// Typing and sending a follow-up while the model is still answering
		// mirrors the official client: the in-flight answer is interrupted
		// (marked stopped/incomplete, still continuable) and the new question
		// is sent immediately with preempt=true.
		old := s.active
		preempted = true
		old.stopped = true
		old.running = false
		preemptStop = old.stream
		if m := s.findMessageLocked(old.sessionID, old.assistLocalID); m != nil && m.Status == model.StatusStream {
			m.Status = model.StatusStopped
			if m.Error == "" {
				m.Error = "已停止生成"
			}
		}
		if old.cancel != nil {
			old.cancel()
		}
		s.active = nil
	}
	sessionID := s.current
	list := s.msgs[sessionID]
	// DeepSeek validates that parent_message_id belongs to an ASSISTANT message
	// the server persisted (otherwise it returns biz_code 2
	// PARENT_ROLE_NOT_ASSISTANT, or "invalid message id" for a placeholder the
	// server never stored). Pick the last usable server-backed assistant
	// explicitly instead of trusting slice order or timestamp ordering, and
	// drop any trailing local/empty failed turn that cannot be a parent.
	list, parentID := trimDeadTail(list)
	s.msgs[sessionID] = list
	// Tone preset: the first message of a new conversation carries the full
	// setting; a mid-conversation change injects the new setting (marked as a
	// replacement) before the next message; repeating the active tone or
	// choosing 默认 injects nothing.
	prompt := text
	if block := s.hiddenSendBlocksLocked(list); block != "" {
		prompt = model.WithHiddenBlocks(block, text)
	}
	// Memory maintenance is delegated to the same answer model: the hidden
	// protocol instruction sits at the very end of the user's message and the
	// model appends a hidden ops block at the end of its reply. No extra
	// request or hidden session is created.
	if task := s.memoryOpsTaskBlockLocked(); task != "" {
		prompt = model.WithTrailingHidden(task, prompt)
	}
	if s.settings.MemoryEnabled && len(s.memories) > 0 {
		s.memReading = true
	}
	modelType := ""
	if sessionID != "" {
		for _, x := range s.sessions {
			if x.ID == sessionID {
				modelType = x.ModelType
				break
			}
		}
	}
	s.localSeq++
	uID := fmt.Sprintf("local-u-%d", s.localSeq)
	aID := fmt.Sprintf("local-a-%d", s.localSeq)
	now := model.NowMillis()
	userFrags := []model.Fragment{{Type: model.FragRequest, Content: prompt}}
	refIDs := make([]string, 0, len(atts))
	if len(atts) > 0 {
		files := make([]model.FileInfo, 0, len(atts))
		for _, a := range atts {
			refIDs = append(refIDs, a.ID)
			files = append(files, model.FileInfo{
				ID: model.FlexString(a.ID), FileName: a.Name, FileSize: a.Size,
				IsImage: a.IsImage, Width: a.Width, Height: a.Height, Status: "SUCCESS",
			})
		}
		userFrags = append(userFrags, model.Fragment{Type: "FILE", Files: files})
	}
	list = append(list,
		model.Message{
			ID: uID, ParentID: parentID, Role: model.RoleUser, Status: model.StatusOK,
			Fragments: userFrags,
			CreatedAt: now,
		},
		model.Message{
			ID: aID, ParentID: uID, Role: model.RoleAssistant, Status: model.StatusStream,
			Fragments: []model.Fragment{}, CreatedAt: now + 1,
		},
	)
	s.msgs[sessionID] = list
	ctx, cancel := context.WithCancel(context.Background())
	active := &activeStream{
		sessionID:     sessionID,
		userLocalID:   uID,
		assistLocalID: aID,
		cancel:        cancel,
		running:       true,
		startedAt:     time.Now(),
		retryText:     text,
		retryAtts:     atts,
	}
	s.active = active
	thinking := s.settings.Thinking
	search := s.settings.Search
	s.notice, s.noticeKind = "", ""
	if s.verifyRequired {
		s.verifyRequired = false
	}
	s.verifyChallenge = nil
	s.pendingRetry = nil
	s.mu.Unlock()
	if preemptStop != nil {
		go func(st transport.Stream) {
			cctx, ccancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = st.Stop(cctx)
			ccancel()
		}(preemptStop)
	}
	s.changed()
	go s.runSend(ctx, active, prompt, parentID, modelType, thinking, search, refIDs, preempted)
	return true
}

func isLocalID(id string) bool { return strings.HasPrefix(id, "local-") }

// errText converts a transport error into a short user-facing Chinese line.
// It never includes response bodies, headers or tokens.
func errText(err error) string {
	te, ok := err.(*transport.Error)
	if !ok {
		switch transport.KindOf(err) {
		case transport.ErrAuth:
			return tr("登录状态已失效，请重新登录")
		case transport.ErrVerify:
			return tr("服务端要求完成安全验证，请在软件内验证后重试")
		case transport.ErrCanceled:
			return ""
		default:
			return tr("请求失败，请稍后重试（登录状态已保留）")
		}
	}
	if te.Verify && te.Kind != transport.ErrAuth {
		return tr("服务端拒绝回答并要求安全验证（验证码），请在软件内完成验证后重试")
	}
	// Prefer the server's own user-facing message (rate limits, cooldowns,
	// refusal reasons) over a generic label when it sent one.
	if msg := strings.TrimSpace(te.ServerMsg); msg != "" {
		switch te.Kind {
		case transport.ErrProtocol, transport.ErrRateLimit, transport.ErrServer, transport.ErrTimeout:
			return tr(msg)
		}
	}
	switch te.Kind {
	case transport.ErrNetwork:
		return tr("网络连接失败，请检查网络后重试（登录状态已保留）")
	case transport.ErrTimeout:
		return tr("请求超时，请稍后重试（登录状态已保留）")
	case transport.ErrRateLimit:
		return tr("请求过于频繁或触发了人机校验，已自动退避；请稍后再试（登录状态已保留）")
	case transport.ErrServer:
		return tr("DeepSeek 服务暂时不可用，请稍后重试（登录状态已保留）")
	case transport.ErrAuth:
		return tr("登录状态已失效，请重新登录")
	case transport.ErrPoW:
		return tr("人机验证（PoW）未通过，请稍后重试（登录状态已保留）")
	case transport.ErrVerify:
		return tr("服务端要求完成安全验证（验证码），请在软件内完成验证后重试")
	case transport.ErrProtocol:
		if te.Op == "continue" {
			// /chat/continue uses biz code 1 (and other protocol codes) for a
			// message the server will not resume; retrying the same button
			// would only loop, so point the user at regenerate instead.
			return tr("这条回答无法继续生成，请点击「重新生成」再试")
		}
		if te.Op == "pow_challenge" {
			return tr("人机验证（PoW）初始化失败，请稍后重试（登录状态已保留）")
		}
		if (te.Op == "regenerate" || te.Op == "edit_message") && te.Code == 1 {
			return tr("当前会话或消息已失效，请刷新对话后重试")
		}
		if te.Code == 1 {
			return tr("请求被服务端拒绝（业务码 1），可能触发了安全验证（验证码），请在软件内完成验证后重试")
		}
		if te.Code > 0 {
			return fmt.Sprintf(tr("请求被服务端拒绝（业务码 %d），请稍后重试"), te.Code)
		}
		return tr("请求被服务端拒绝，请稍后重试")
	case transport.ErrCanceled:
		return ""
	default:
		return tr("请求失败，请稍后重试")
	}
}

func sanitizeErr(err error) string {
	if te, ok := err.(*transport.Error); ok {
		if te.Verify || te.Kind == transport.ErrVerify {
			return tr("需要安全验证")
		}
		if msg := strings.TrimSpace(te.ServerMsg); msg != "" {
			switch te.Kind {
			case transport.ErrProtocol, transport.ErrRateLimit, transport.ErrServer, transport.ErrTimeout:
				return tr(msg)
			}
		}
		if te.Kind == transport.ErrNetwork {
			return tr("网络连接失败")
		}
		if te.Kind == transport.ErrTimeout {
			return tr("请求超时")
		}
		if te.Kind == transport.ErrRateLimit {
			return tr("请求过于频繁或触发风控校验")
		}
		if te.Kind == transport.ErrServer {
			if te.Status != 0 {
				return fmt.Sprintf(tr("服务端错误 %d"), te.Status)
			}
			return tr("服务端错误")
		}
		if te.Kind == transport.ErrAuth {
			return tr("登录已失效")
		}
		if te.Kind == transport.ErrPoW {
			return tr("人机验证失败")
		}
		return tr("请求被拒绝")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return tr("请求超时")
	}
	if errors.Is(err, context.Canceled) {
		return tr("已取消")
	}
	return tr("请求失败")
}

// isContinueRejected reports whether turnErr is the server refusing to resume
// a specific message (for example biz code 1 means INVALID_SESSION_ID on the
// continue endpoint). Retrying continue would repeat the same refusal.
func isContinueRejected(err error) bool {
	var te *transport.Error
	return errors.As(err, &te) && te.Op == "continue" && te.Kind == transport.ErrProtocol
}

// runSend creates the session when needed and consumes one completion stream.
func (s *Service) runSend(ctx context.Context, active *activeStream, prompt, parentID, modelType string, thinking, search bool, refFileIDs []string, preempt bool) {
	sessionID := active.sessionID
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[service] recovered stream panic: %v\n%s", r, debug.Stack())
			s.finalizeTurn(active, sessionID, fmt.Errorf("stream panic: %v", r))
		}
	}()
	// 1. A draft needs a server session first.
	if sessionID == "" {
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		sess, err := s.tr.CreateSession(cctx)
		cancel()
		if err != nil {
			s.finalizeTurn(active, sessionID, err)
			return
		}
		if sess.Title == "" {
			sess.Title = "新对话"
		}
		if sess.UpdatedAt == 0 {
			sess.UpdatedAt = model.NowMillis()
		}
		s.mu.Lock()
		list := s.msgs[""]
		delete(s.msgs, "")
		sessionID = sess.ID
		active.sessionID = sessionID
		s.msgs[sessionID] = list
		// Keep the user looking at the new conversation if they did not
		// navigate elsewhere while it was being created.
		if s.current == "" {
			s.current = sessionID
			s.rememberLastSessionLocked()
		}
		if !s.hasSessionLocked(sessionID) {
			s.sessions = append([]model.Session{sess}, s.sessions...)
			model.SortSessions(s.sessions)
		}
		s.mu.Unlock()
		if s.st != nil {
			_ = s.st.UpsertSessions([]model.Session{sess})
			s.persist(sessionID)
		}
		s.changed()
	}

	// 2. Start the stream. Complete itself returns immediately; the PoW and
	// SSE fetch run inside the returned stream.
	req := transport.CompletionRequest{
		SessionID:       sessionID,
		ParentMessageID: parentID,
		Prompt:          prompt,
		ModelType:       modelType,
		Thinking:        thinking,
		Search:          search,
		RefFileIDs:      refFileIDs,
		Preempt:         preempt,
	}
	stream, err := s.tr.Complete(ctx, req)
	if err != nil {
		s.finalizeTurn(active, sessionID, err)
		return
	}
	s.consumeStream(ctx, active, stream, sessionID)
}

// consumeStream consumes one live stream into the active assistant message.
func (s *Service) consumeStream(ctx context.Context, active *activeStream, stream transport.Stream, sessionID string) {
	s.mu.Lock()
	active.stream = stream
	assistID := active.assistLocalID
	stopped := active.stopped
	s.mu.Unlock()
	if stopped {
		go stream.Stop(context.Background())
	}

	// 3. Consume normalized events. Persist partial transcripts at most once
	// per 1.2s so the cache survives a crash without hammering SQLite.
	persistTick := time.NewTicker(1200 * time.Millisecond)
	defer persistTick.Stop()
	dirty := false
	var lastErr error
	events := stream.Events()
	for {
		select {
		case <-ctx.Done():
			if lastErr == nil {
				s.finalizeTurn(active, sessionID, nil)
			} else {
				s.finalizeTurn(active, sessionID, lastErr)
			}
			return
		case <-persistTick.C:
			if dirty {
				s.persist(sessionID)
				dirty = false
			}
		case ev, ok := <-events:
			if !ok {
				s.finalizeTurn(active, sessionID, lastErr)
				return
			}
			// The first stream event means the model has the prompt (memory
			// already read); clear the reading hint.
			s.mu.Lock()
			reading := s.memReading
			s.memReading = false
			s.mu.Unlock()
			if reading {
				s.changed()
			}
			switch ev.Kind {
			case transport.EvReady:
				s.mu.Lock()
				if ev.RequestID != "" && active.userLocalID != "" {
					s.rekeyMessageLocked(sessionID, active.userLocalID, ev.RequestID)
					active.userLocalID = ev.RequestID
				}
				if ev.ResponseID != "" {
					assistID = s.rekeyAssistantLocked(sessionID, assistID, ev.ResponseID, ev.RequestID)
					active.assistLocalID = assistID
					active.responseID = ev.ResponseID
				}
				s.mu.Unlock()
				dirty = true
			case transport.EvMeta:
				s.mu.Lock()
				if ev.MessageID != "" {
					assistID = s.rekeyAssistantLocked(sessionID, assistID, ev.MessageID, ev.ParentID)
					active.assistLocalID = assistID
					active.responseID = ev.MessageID
				}
				if m := s.findMessageLocked(sessionID, assistID); m != nil {
					if ev.ParentID != "" {
						m.ParentID = ev.ParentID
					}
					if len(ev.Fragments) > 0 {
						if active.continueMode && len(m.Fragments) > 0 {
							m.Fragments = mergeContinueFragments(m.Fragments, ev.Fragments)
						} else {
							m.Fragments = append([]model.Fragment(nil), ev.Fragments...)
						}
					}
				}
				s.mu.Unlock()
				dirty = true
				s.changed()
			case transport.EvFragMeta:
				idx := ev.Index
				if idx >= 0 {
					s.mu.Lock()
					if m := s.findMessageLocked(sessionID, assistID); m != nil {
						for len(m.Fragments) <= idx {
							m.Fragments = append(m.Fragments, model.Fragment{Type: model.FragResponse})
						}
						old := m.Fragments[idx]
						next := ev.Fragment
						// Metadata updates from the page intentionally omit the
						// growing content, which arrives through EvFrag deltas.
						if next.Content == "" {
							next.Content = old.Content
						}
						if next.Type == "" {
							next.Type = old.Type
						}
						m.Fragments[idx] = next
					}
					s.mu.Unlock()
					dirty = true
					s.changed()
				}
			case transport.EvFrag:
				s.mu.Lock()
				if m := s.findMessageLocked(sessionID, assistID); m != nil {
					applyFragment(m, ev)
				}
				s.mu.Unlock()
				dirty = true
				s.changed()
			case transport.EvTitle:
				if t := strings.TrimSpace(ev.Title); t != "" {
					s.mu.Lock()
					for i := range s.sessions {
						if s.sessions[i].ID == sessionID {
							s.sessions[i].Title = t
							s.sessions[i].UpdatedAt = model.NowMillis()
							break
						}
					}
					s.mu.Unlock()
					if s.st != nil {
						s.persistSession(sessionID)
					}
					s.changed()
				}
			case transport.EvHint:
				content := strings.TrimSpace(ev.Content)
				if content == "" {
					break
				}
				typ := strings.ToLower(strings.TrimSpace(ev.HintType))
				if typ == "" {
					typ = "warning"
				}
				reason := strings.TrimSpace(ev.Reason)
				// Purely informational hints stay transient; warnings and
				// errors are kept on the message so the answer itself shows
				// what the page reported and offers 继续生成.
				if typ == "info" && !model.FinishReasonIncomplete(reason) {
					s.SetNotice("info", content)
					break
				}
				s.mu.Lock()
				if m := s.findMessageLocked(sessionID, assistID); m != nil {
					m.Issue = content
					m.IssueKind = typ
					if model.FinishReasonIncomplete(reason) {
						m.FinishReason = reason
						active.finishReason = reason
					}
				}
				s.mu.Unlock()
				dirty = true
				s.changed()
			case transport.EvFinish:
				reason := strings.TrimSpace(ev.Reason)
				if reason == "" {
					break
				}
				s.mu.Lock()
				active.finishReason = reason
				if m := s.findMessageLocked(sessionID, assistID); m != nil && model.FinishReasonIncomplete(reason) {
					m.FinishReason = reason
				}
				s.mu.Unlock()
				dirty = true
				s.changed()
			case transport.EvError:
				lastErr = ev.Err
				s.mu.Lock()
				if m := s.findMessageLocked(sessionID, assistID); m != nil {
					m.Status = model.StatusError
					m.Error = errText(ev.Err)
				}
				if ev.Err != nil && transport.IsAuth(ev.Err) {
					s.auth.Status = model.AuthUnauthenticated
					s.auth.Checked = time.Now()
					s.auth.Detail = tr("生成时服务端返回登录失效")
					s.notice, s.noticeKind = tr("登录状态已失效，请重新登录。本地缓存仍保留。"), "auth"
				} else if ev.Err != nil && transport.NeedsVerifyPrompt(ev.Err) {
					s.markVerifyRequiredLocked(ev.Err)
				}
				s.mu.Unlock()
				s.changed()
			case transport.EvUsage:
				if len(ev.Usage) > 0 {
					s.mu.Lock()
					if m := s.findMessageLocked(sessionID, assistID); m != nil {
						m.UsageBreakdown = append([]byte(nil), ev.Usage...)
					}
					s.mu.Unlock()
					dirty = true
					s.changed()
				}
			case transport.EvTokens:
				s.mu.Lock()
				if m := s.findMessageLocked(sessionID, assistID); m != nil {
					m.AccumulatedTokenUsage = ev.Tokens
				}
				s.mu.Unlock()
				dirty = true
				s.changed()
			case transport.EvClose:
				// Close is the logical end; EvEnd follows when the reader closes.
			case transport.EvEnd:
				s.finalizeTurn(active, sessionID, lastErr)
				return
			}
		}
	}
}

// mergeContinueFragments reconciles an EvMeta snapshot from /chat/continue
// with the fragments already cached for an interrupted answer. Depending on
// the server path it may send the whole merged message, an unchanged prefix,
// or only the newly continue-generated suffix; none of them may lose text.
func mergeContinueFragments(old, incoming []model.Fragment) []model.Fragment {
	oldText := fragmentsPlainText(old)
	newText := fragmentsPlainText(incoming)
	switch {
	case oldText == "":
		return append([]model.Fragment(nil), incoming...)
	case newText == "" || strings.HasPrefix(oldText, newText):
		return old
	case strings.Contains(newText, oldText):
		return append([]model.Fragment(nil), incoming...)
	default:
		// Incoming looks like a delta: append its contents onto matching
		// fragments (by type/index) so existing text is preserved.
		out := append([]model.Fragment(nil), old...)
		for i, f := range incoming {
			idx := -1
			for j := range out {
				if out[j].Type == f.Type {
					idx = j
					break
				}
			}
			if idx < 0 && i < len(out) && out[i].Type == "" {
				idx = i
			}
			if idx < 0 {
				nf := f
				nf.Content = ""
				out = append(out, nf)
				idx = len(out) - 1
			}
			if f.Content != "" && !strings.HasSuffix(out[idx].Content, f.Content) {
				out[idx].Content += f.Content
			}
			if len(f.Queries) > 0 {
				out[idx].Queries = append(out[idx].Queries, f.Queries...)
			}
			if len(f.Results) > 0 {
				out[idx].Results = append(out[idx].Results, f.Results...)
			}
			if len(f.References) > 0 {
				out[idx].References = append(out[idx].References, f.References...)
			}
		}
		return out
	}
}

func fragmentsPlainText(frags []model.Fragment) string {
	var b strings.Builder
	for _, f := range frags {
		b.WriteString(f.Content)
	}
	return b.String()
}

// ContinueGeneration resumes a stopped/interrupted assistant answer using
// the official /api/v0/chat/continue endpoint. The existing text stays and
// new tokens are appended to the same message.
func (s *Service) ContinueGeneration(sessionID, assistantID string) bool {
	if strings.TrimSpace(sessionID) == "" || strings.TrimSpace(assistantID) == "" {
		return false
	}
	ct, ok := s.tr.(transport.Continuer)
	if !ok {
		s.SetNotice("warn", tr("当前连接不支持继续生成。"))
		return false
	}
	s.mu.Lock()
	if s.active != nil && s.active.running {
		s.mu.Unlock()
		return false
	}
	list := s.msgs[sessionID]
	idx := -1
	for i := range list {
		if list[i].ID == assistantID {
			idx = i
			break
		}
	}
	if idx < 0 || list[idx].Role != model.RoleAssistant || isLocalID(assistantID) {
		s.mu.Unlock()
		return false
	}
	m := &list[idx]
	prev := &continueSnapshot{
		status:       m.Status,
		err:          m.Error,
		finishReason: m.FinishReason,
		issue:        m.Issue,
		issueKind:    m.IssueKind,
		completed:    m.Completed,
	}
	m.Status = model.StatusStream
	m.Error = ""
	m.FinishReason = ""
	m.Issue = ""
	m.IssueKind = ""
	m.Completed = false
	ctx, cancel := context.WithCancel(context.Background())
	active := &activeStream{
		sessionID:     sessionID,
		assistLocalID: assistantID,
		cancel:        cancel,
		running:       true,
		continueMode:  true,
		contOld:       prev,
		startedAt:     time.Now(),
	}
	s.active = active
	s.notice, s.noticeKind = "", ""
	s.mu.Unlock()
	s.changed()
	go func() {
		stream, err := ct.Continue(ctx, transport.ContinueRequest{SessionID: sessionID, MessageID: assistantID})
		if err != nil {
			s.finalizeTurn(active, sessionID, err)
			return
		}
		s.consumeStream(ctx, active, stream, sessionID)
	}()
	return true
}

// applyFragment applies one frag event to the assistant message.
func applyFragment(m *model.Message, ev transport.StreamEvent) {
	idx := ev.Index
	if idx < 0 {
		idx = len(m.Fragments) - 1
	}
	if idx < 0 {
		idx = 0
	}
	typ := ev.FragTyp
	if typ == "" {
		if idx < len(m.Fragments) && m.Fragments[idx].Type != "" {
			typ = m.Fragments[idx].Type
		} else {
			typ = model.FragResponse
		}
	}
	for len(m.Fragments) <= idx {
		m.Fragments = append(m.Fragments, model.Fragment{Type: typ})
	}
	frag := &m.Fragments[idx]
	if frag.Type == "" {
		frag.Type = typ
	}
	if ev.Op == "append" {
		frag.Content += ev.Text
	} else {
		frag.Content = ev.Text
	}
}

// rekeyMessageLocked renames the local user message once the server sends its
// request message id.
func (s *Service) rekeyMessageLocked(sessionID, oldID, newID string) {
	if oldID == newID || newID == "" {
		return
	}
	list := s.msgs[sessionID]
	for i := range list {
		if list[i].ID == oldID {
			list[i].ID = newID
			// The assistant placeholder pointed at the local id.
			for j := range list {
				if list[j].ParentID == oldID {
					list[j].ParentID = newID
				}
			}
			return
		}
	}
}

// rekeyAssistantLocked renames the assistant placeholder to the server id.
func (s *Service) rekeyAssistantLocked(sessionID, oldID, newID, parentID string) string {
	if newID == "" || oldID == newID {
		return oldID
	}
	list := s.msgs[sessionID]
	for i := range list {
		if list[i].ID == oldID {
			list[i].ID = newID
			if parentID != "" {
				list[i].ParentID = parentID
			}
			return newID
		}
	}
	return oldID
}

func (s *Service) findMessageLocked(sessionID, id string) *model.Message {
	list := s.msgs[sessionID]
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}

func (s *Service) hasSessionLocked(id string) bool {
	for _, x := range s.sessions {
		if x.ID == id {
			return true
		}
	}
	return false
}

// finalizeTurn finishes the assistant placeholder with the right status,
// persists the transcript and releases the active slot.
func (s *Service) finalizeTurn(active *activeStream, sessionID string, turnErr error) {
	s.mu.Lock()
	assistID := active.assistLocalID
	m := s.findMessageLocked(sessionID, assistID)
	stopped := active.stopped
	startedAt := active.startedAt
	if startedAt.IsZero() {
		startedAt = time.Now()
	}
	rolledBack := false
	continueRejected := false
	if m != nil {
		if stopped {
			// User stopped or preempted the turn: keep it in the continuable
			// stopped state even if cancelling the stream produced an error.
			m.Status = model.StatusStopped
			if m.Error == "" || m.Error == "已停止生成" {
				m.Error = "已停止生成"
			}
		} else if turnErr != nil {
			if active.continueMode && isContinueRejected(turnErr) {
				// The server refused to resume this message. Usually it has
				// already finished the answer there and our local copy was a
				// stale partial, so keep the text untouched, restore the
				// pre-continue state and reconcile with server history after
				// unlocking instead of painting a protocol error over the
				// answer.
				continueRejected = true
				if c := active.contOld; c != nil {
					m.Status = c.status
					m.Error = c.err
					m.FinishReason = c.finishReason
					m.Issue = c.issue
					m.IssueKind = c.issueKind
					m.Completed = c.completed
				} else {
					m.Status = model.StatusStopped
					m.Error = ""
				}
			} else if m.Status != model.StatusError {
				m.Status = model.StatusError
				m.Error = errText(turnErr)
			}
			// A failed regenerate must never discard the answer it replaced:
			// when no new content arrived, restore the previous one in place.
			if active.regenOld != nil && strings.TrimSpace(m.Text()) == "" && strings.TrimSpace(m.Thinking()) == "" {
				old := active.regenOld
				m.Fragments = old.Fragments
				m.UsageBreakdown = old.UsageBreakdown
				m.AccumulatedTokenUsage = old.AccumulatedTokenUsage
				m.FinishReason = old.FinishReason
				m.Completed = old.Completed
				m.Issue = old.Issue
				m.IssueKind = old.IssueKind
				m.Status = model.StatusOK
				m.Error = ""
				m.AltAnswer = nil
				m.Previous = old.Previous
				rolledBack = true
			}
			if transport.NeedsVerifyPrompt(turnErr) && !transport.IsAuth(turnErr) {
				s.markVerifyRequiredLocked(turnErr)
				switch {
				case active.continueMode:
					s.pendingRetry = &pendingVerifyRetry{kind: "continue", sessionID: sessionID, assistID: active.assistLocalID}
				case active.regenOld != nil:
					s.pendingRetry = &pendingVerifyRetry{kind: "regenerate", sessionID: sessionID, assistID: active.assistLocalID}
				case (active.retryText != "" || len(active.retryAtts) > 0) && isLocalID(active.userLocalID):
					s.pendingRetry = &pendingVerifyRetry{
						sessionID: sessionID,
						userID:    active.userLocalID,
						assistID:  active.assistLocalID,
						text:      active.retryText,
						atts:      active.retryAtts,
					}
				}
			}
		} else if m.Status == model.StatusStream {
			m.Status = model.StatusOK
			m.Completed = true
			m.Error = ""
		}
		if !stopped && turnErr == nil && m.Status == model.StatusOK && model.FinishReasonIncomplete(active.finishReason) {
			m.FinishReason = active.finishReason
		}
	}
	if sessionID != "" {
		now := model.NowMillis()
		for i := range s.sessions {
			if s.sessions[i].ID == sessionID {
				s.sessions[i].UpdatedAt = now
				break
			}
		}
	}
	if s.active == active {
		s.active.running = false
	}
	endedAt := time.Now()
	s.lastStreamStartedAt = startedAt
	s.lastStreamEndedAt = endedAt
	s.lastStreamSession = sessionID
	s.lastStreamMsgID = ""
	if m != nil {
		s.lastStreamMsgID = m.ID
	}
	s.memReading = false
	var memRaw string
	if turnErr == nil && !stopped && m != nil && m.Status == model.StatusOK {
		// Capture the raw answer before hiding the ops block, then clean the
		// cached message so protocol markers never leak into display, copy,
		// export or the next turn's local context.
		memRaw = m.Text()
		stripAssistantMemoryOps(m)
	}
	var usageRec *model.UsageRecord
	if m != nil && sessionID != "" {
		usageRec = s.usageRecordLocked(sessionID, m)
	}
	stream := active.stream
	cancel := active.cancel
	heal := false
	if m != nil && sessionID != "" && !rolledBack && !stopped && (active.retryText != "" || len(active.retryAtts) > 0) {
		// A send that ended with local error placeholders next to an
		// established server transcript should resync so phantom bubbles do
		// not stay visible (and cannot corrupt later parent ids).
		heal = shouldHealAfterFailure(s.msgs[sessionID])
	}
	s.mu.Unlock()
	if usageRec != nil && s.st != nil {
		_ = s.st.UpsertUsageRecord(*usageRec)
	}
	if stream != nil {
		stream.Close()
	}
	if cancel != nil {
		cancel()
	}
	if sessionID != "" {
		s.persist(sessionID)
		s.persistSession(sessionID)
	}
	s.changed()
	if continueRejected {
		go s.healContinueRejected(sessionID, assistID, turnErr)
	}
	if rolledBack {
		if turnErr != nil && !transport.NeedsVerifyPrompt(turnErr) && !transport.IsAuth(turnErr) {
			s.SetNotice("warn", errText(turnErr))
		}
		return
	}
	if heal {
		go func(id string) {
			time.Sleep(800 * time.Millisecond)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			s.RefreshHistory(ctx, id, false)
		}(sessionID)
	}
	if strings.TrimSpace(memRaw) != "" {
		s.applyAssistantMemoryOps(memRaw)
	}
}

// healContinueRejected reconciles a refused /chat/continue with the server
// transcript. The server frequently rejects continue simply because the
// answer already finished there (our cached copy was a stale partial): one
// history fetch then shows the full answer the web shows. If the refreshed
// answer still needs continuing, it truly cannot be resumed, so the banner
// explains that and offers 重新生成 rather than a continue action that keeps
// failing.
func (s *Service) healContinueRejected(sessionID, assistID string, cause error) {
	if sessionID == "" || assistID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	s.RefreshHistory(ctx, sessionID, false)
	cancel()
	s.mu.Lock()
	if s.active != nil && s.active.running && s.active.sessionID == sessionID {
		s.mu.Unlock()
		return
	}
	m := s.findMessageLocked(sessionID, assistID)
	if m == nil || m.Role != model.RoleAssistant || !m.NeedsContinue() {
		s.mu.Unlock()
		return
	}
	msg := tr("这条回答当前无法继续生成，请点击「重新生成」再试。")
	m.Status = model.StatusError
	m.Error = msg
	m.Issue = msg
	m.IssueKind = "cannot_continue"
	s.mu.Unlock()
	if s.st != nil {
		s.persist(sessionID)
	}
	s.changed()
	_ = cause
}

// CancelMemoryAnalysis stops any in-flight background memory analysis; called
// on shutdown and logout.
func (s *Service) CancelMemoryAnalysis() {
	s.mu.Lock()
	cancel := s.memCancel
	s.memCancel = nil
	s.memAnalyzing = false
	s.memReading = false
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// usageRecordLocked builds a local daily-ledger record for a finished turn.
// Server usage_breakdown data is authoritative; otherwise a conservative
// local estimate is recorded. Must be called with s.mu held.
func (s *Service) usageRecordLocked(sessionID string, m *model.Message) *model.UsageRecord {
	if m == nil || m.Role != model.RoleAssistant {
		return nil
	}
	list := s.msgs[sessionID]
	var parent *model.Message
	for i := range list {
		if list[i].ID == m.ParentID && list[i].Role == model.RoleUser {
			parent = &list[i]
			break
		}
	}
	if parent == nil {
		for i := range list {
			if list[i].ID == m.ID {
				for j := i - 1; j >= 0; j-- {
					if list[j].Role == model.RoleUser {
						parent = &list[j]
						break
					}
				}
				break
			}
		}
	}
	tokens := int64(0)
	cost := 0.0
	var details []model.UsageDetail
	if u := model.ParseUsageBreakdown(m.UsageBreakdown); u != nil {
		t, c, d := model.UsageSummary(u)
		if t > 0 {
			tokens = t
		}
		if c > 0 {
			cost = c
		}
		if len(d) > 0 {
			details = d
		}
	}
	created := m.CreatedAt
	if created <= 0 {
		created = model.NowMillis()
	}
	when := time.UnixMilli(created)
	if tokens <= 0 {
		// No server breakdown: mirror the native modal's local estimate using
		// the paired user prompt and the assistant answer.
		inT, outT := model.TurnTokenCounts(m, parent)
		tokens, cost, details = model.LocalTurnTotals(inT, outT, when)
		if tokens <= 0 && strings.TrimSpace(m.Text()) == "" && m.Status != model.StatusOK {
			// Interrupted/empty turn: still keep a zero record so the turn is
			// counted exactly once.
			tokens, cost, details = 0, 0, nil
		}
	} else if cost <= 0 {
		c, d := model.LocalUsageEstimate(tokens, when)
		cost = c
		if len(details) == 0 {
			details = d
		}
	}
	title := ""
	for i := range s.sessions {
		if s.sessions[i].ID == sessionID {
			title = strings.TrimSpace(s.sessions[i].DisplayTitle())
			break
		}
	}
	prompt := ""
	if parent != nil {
		prompt = ledgerPromptText(parent.Text())
	}
	if title == "" || title == "新对话" {
		// Use the parent prompt as a readable label.
		if prompt != "" {
			r := []rune(prompt)
			if len(r) > 36 {
				promptTitle := string(r[:36]) + "…"
				title = promptTitle
			} else {
				title = prompt
			}
		}
	}
	if prompt == "" && parent != nil {
		prompt = ledgerPromptText(model.StripToneBlocks(parent.Text()))
	}
	if title == "" {
		title = "对话"
	}
	return &model.UsageRecord{
		MessageID: m.ID,
		SessionID: sessionID,
		Title:     title,
		Prompt:    prompt,
		Day:       when.Format("2006-01-02"),
		CreatedAt: created,
		Tokens:    tokens,
		CostCNY:   cost,
		Details:   details,
	}
}

// ledgerPromptText turns a sent user message into a compact one-line label:
// hidden protocol blocks and /-command template bodies are stripped so the
// ledger shows what the person actually typed, collapsed to one line and
// capped so rows stay readable.
func ledgerPromptText(raw string) string {
	plain := strings.TrimSpace(model.StripShortcutPromptBlocks(model.StripToneBlocks(raw)))
	if plain == "" {
		plain = strings.TrimSpace(model.StripToneBlocks(raw))
	}
	if plain == "" {
		return ""
	}
	plain = strings.Join(strings.Fields(plain), " ")
	r := []rune(plain)
	if len(r) > 180 {
		plain = string(r[:180]) + "…"
	}
	return plain
}

// UsagePromptFor resolves the sent user prompt for one assistant message,
// loading the session from the local store when it is not in memory. Used to
// backfill the prompt line on ledger rows recorded before 0.6.54.
func (s *Service) UsagePromptFor(sessionID, messageID string) string {
	if sessionID == "" || messageID == "" {
		return ""
	}
	s.mu.RLock()
	list := append([]model.Message(nil), s.msgs[sessionID]...)
	s.mu.RUnlock()
	if len(list) == 0 && s.st != nil {
		if loaded, err := s.st.LoadMessages(sessionID); err == nil {
			list = loaded
		}
	}
	var parent *model.Message
	for i := range list {
		if list[i].ID == messageID {
			if list[i].ParentID != "" {
				for j := range list {
					if list[j].ID == list[i].ParentID && list[j].Role == model.RoleUser {
						parent = &list[j]
						break
					}
				}
			}
			if parent == nil {
				for j := i - 1; j >= 0; j-- {
					if list[j].Role == model.RoleUser {
						parent = &list[j]
						break
					}
				}
			}
			break
		}
	}
	if parent == nil {
		return ""
	}
	return ledgerPromptText(parent.Text())
}

// usageRecordsForListLocked builds ledger records for every assistant turn
// in list. Must be called with s.mu held.
func (s *Service) usageRecordsForListLocked(sessionID string, list []model.Message) []model.UsageRecord {
	var out []model.UsageRecord
	for i := range list {
		m := &list[i]
		if m.Role != model.RoleAssistant || isLocalID(m.ID) {
			continue
		}
		if len(m.UsageBreakdown) == 0 && m.AccumulatedTokenUsage <= 0 && strings.TrimSpace(m.Text()) == "" {
			continue
		}
		if rec := s.usageRecordLocked(sessionID, m); rec != nil {
			out = append(out, *rec)
		}
	}
	return out
}

// backfillUsageFromMessages stores ledger rows for historical/cached turns
// that are missing, without overwriting turns already recorded live.
func (s *Service) backfillUsageFromMessages(sessionID string) {
	if s.st == nil || sessionID == "" {
		return
	}
	s.mu.RLock()
	list := append([]model.Message(nil), s.msgs[sessionID]...)
	s.mu.RUnlock()
	if len(list) == 0 {
		return
	}
	// Rebuild titles for old sessions from the same list.
	s.mu.Lock()
	recs := s.usageRecordsForListLocked(sessionID, list)
	s.mu.Unlock()
	for _, rec := range recs {
		_ = s.st.EnsureUsageRecord(rec)
	}
}

func indexOfMessage(list []model.Message, id string) int {
	for i := range list {
		if list[i].ID == id {
			return i
		}
	}
	return -1
}

// Stop cancels the active turn, if any. The stream is asked to stop and the
// page fetch is aborted; the assistant message becomes "已停止生成".
func (s *Service) Stop() {
	s.mu.Lock()
	a := s.active
	if a == nil || !a.running {
		s.mu.Unlock()
		return
	}
	a.stopped = true
	stream := a.stream
	cancel := a.cancel
	s.mu.Unlock()
	go func() {
		if stream != nil {
			ctx, c := context.WithTimeout(context.Background(), 3*time.Second)
			_ = stream.Stop(ctx)
			c()
		}
		if cancel != nil {
			cancel()
		}
	}()
}

func (s *Service) persist(sessionID string) {
	if s.st == nil {
		return
	}
	s.mu.RLock()
	list := append([]model.Message(nil), s.msgs[sessionID]...)
	s.mu.RUnlock()
	if sessionID == "" {
		return
	}
	_ = s.st.ReplaceMessages(sessionID, list)
}

func (s *Service) persistSession(sessionID string) {
	if s.st == nil {
		return
	}
	s.mu.RLock()
	var found *model.Session
	for i := range s.sessions {
		if s.sessions[i].ID == sessionID {
			x := s.sessions[i]
			found = &x
			break
		}
	}
	s.mu.RUnlock()
	if found != nil {
		_ = s.st.UpsertSessions([]model.Session{*found})
	}
}

// MessagesFor returns a copy of a session's messages (used by tests and
// diagnostics).
func (s *Service) MessagesFor(sessionID string) []model.Message {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := s.msgs[sessionID]
	out := make([]model.Message, len(list))
	for i, m := range list {
		out[i] = m.Clone()
	}
	return out
}

// Streaming reports whether a turn is running (any session).
func (s *Service) Streaming() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.active != nil && s.active.running
}

// maxReferenceMarker returns the largest N in [reference:N] text markers, or
// -1 when the text has none.
func maxReferenceMarker(text string) int {
	const marker = "[reference:"
	maxN := -1
	for i := 0; i < len(text); {
		j := strings.Index(text[i:], marker)
		if j < 0 {
			break
		}
		j += i + len(marker)
		k := j
		n := 0
		for k < len(text) && text[k] >= '0' && text[k] <= '9' {
			n = n*10 + int(text[k]-'0')
			k++
		}
		if k > j && k < len(text) && text[k] == ']' && n > maxN {
			maxN = n
		}
		i = k
	}
	return maxN
}

// messagesNeedRefRepair reports whether any cached answer cites an index
// outside its stored references table — the signature of the old streaming
// APPEND bug that kept only the last reference entry.
func messagesNeedRefRepair(list []model.Message) bool {
	for i := range list {
		m := &list[i]
		if m.Role != model.RoleAssistant {
			continue
		}
		for _, f := range m.Fragments {
			if f.Type != model.FragResponse && f.Type != model.FragTemplate {
				continue
			}
			if len(f.References) == 0 {
				continue
			}
			if maxReferenceMarker(f.Content) >= len(f.References) {
				return true
			}
		}
	}
	return false
}
