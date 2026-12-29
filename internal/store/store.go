// Package store is DeepMac's local cache: sessions, messages and non-sensitive
// settings in a pure-Go SQLite database. It never stores cookies, tokens,
// headers or account profile fields.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"deepmac/internal/model"

	_ "modernc.org/sqlite"
)

// Store wraps one SQLite database.
type Store struct {
	db *sql.DB
}

// Open opens (creating if needed) the cache database at path.
func Open(path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("store: empty path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("store: create dir: %w", err)
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(4000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open: %w", err)
	}
	// One connection keeps writes ordered and avoids SQLITE_BUSY churn; the
	// cache workload is tiny (UI thread reads snapshots, service writes).
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func migrate(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS sessions (
			id TEXT PRIMARY KEY,
			title TEXT NOT NULL DEFAULT '',
			updated_at INTEGER NOT NULL DEFAULT 0,
			pinned INTEGER NOT NULL DEFAULT 0,
			model_type TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS messages (
			session_id TEXT NOT NULL,
			id TEXT NOT NULL,
			parent_id TEXT NOT NULL DEFAULT '',
			role TEXT NOT NULL,
			status TEXT NOT NULL,
			fragments TEXT NOT NULL,
			created_at INTEGER NOT NULL DEFAULT 0,
			error TEXT NOT NULL DEFAULT '',
			meta TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (session_id, id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_order ON messages(session_id, created_at)`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS usage_ledger (
			message_id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL DEFAULT '',
			prompt TEXT NOT NULL DEFAULT '',
			day TEXT NOT NULL,
			created_at INTEGER NOT NULL DEFAULT 0,
			tokens INTEGER NOT NULL DEFAULT 0,
			cost_cny REAL NOT NULL DEFAULT 0,
			details TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_usage_day ON usage_ledger(day, created_at)`,
		`CREATE TABLE IF NOT EXISTS generation_stats (
			message_id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			speed REAL NOT NULL DEFAULT 0,
			tokens INTEGER NOT NULL DEFAULT 0,
			elapsed REAL NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_genstat_created ON generation_stats(created_at)`,
		`CREATE TABLE IF NOT EXISTS shared_links (
			id TEXT PRIMARY KEY,
			title TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS memories (
			id TEXT PRIMARY KEY,
			content TEXT NOT NULL,
			source TEXT NOT NULL DEFAULT 'manual',
			created_at INTEGER NOT NULL DEFAULT 0,
			updated_at INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_memories_created ON memories(created_at)`,
		`CREATE TABLE IF NOT EXISTS shortcuts (
			name TEXT PRIMARY KEY,
			title TEXT NOT NULL DEFAULT '',
			body TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL DEFAULT 0,
			updated_at INTEGER NOT NULL DEFAULT 0
		)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return fmt.Errorf("store: migrate: %w", err)
		}
	}
	// Older caches predate the meta column; add it in place (ignore the
	// duplicate-column error when it already exists).
	_, _ = db.Exec(`ALTER TABLE messages ADD COLUMN meta TEXT NOT NULL DEFAULT ''`)
	_, _ = db.Exec(`ALTER TABLE usage_ledger ADD COLUMN prompt TEXT NOT NULL DEFAULT ''`)
	// Generation samples are kept for 7 days; expired rows are removed on
	// every open so a restart never carries stale statistics forward.
	_, _ = db.Exec(`DELETE FROM generation_stats WHERE created_at < ?`,
		time.Now().AddDate(0, 0, -model.GenerationStatDays).UnixMilli())
	return nil
}

// messageMeta is the extra per-message metadata persisted alongside the
// fragments (server feedback, regeneration/edit permissions, usage).
type messageMeta struct {
	Feedback              string           `json:"feedback,omitempty"`
	BanEdit               bool             `json:"ban_edit,omitempty"`
	BanRegenerate         bool             `json:"ban_regenerate,omitempty"`
	AccumulatedTokenUsage int64            `json:"accumulated_token_usage,omitempty"`
	UsageBreakdown        json.RawMessage  `json:"usage_breakdown,omitempty"`
	ThinkingEnabled       bool             `json:"thinking_enabled,omitempty"`
	SearchEnabled         bool             `json:"search_enabled,omitempty"`
	SearchTriggered       bool             `json:"search_triggered,omitempty"`
	FinishReason          string           `json:"finish_reason,omitempty"`
	Issue                 string           `json:"issue,omitempty"`
	IssueKind             string           `json:"issue_kind,omitempty"`
	Completed             bool             `json:"completed,omitempty"`
	AltAnswer             *model.Message   `json:"alt_answer,omitempty"`
	Previous              []*model.Message `json:"previous,omitempty"`
}

func encodeMeta(m model.Message) string {
	mm := messageMeta{
		Feedback: m.Feedback, BanEdit: m.BanEdit, BanRegenerate: m.BanRegenerate,
		AccumulatedTokenUsage: m.AccumulatedTokenUsage, UsageBreakdown: m.UsageBreakdown,
		ThinkingEnabled: m.ThinkingEnabled, SearchEnabled: m.SearchEnabled, SearchTriggered: m.SearchTriggered,
		FinishReason: m.FinishReason, Issue: m.Issue, IssueKind: m.IssueKind, Completed: m.Completed,
		AltAnswer: m.AltAnswer, Previous: m.Previous,
	}
	if mm.Feedback == "" && !mm.BanEdit && !mm.BanRegenerate && mm.AccumulatedTokenUsage == 0 &&
		len(mm.UsageBreakdown) == 0 && !mm.ThinkingEnabled && !mm.SearchEnabled && !mm.SearchTriggered &&
		mm.FinishReason == "" && mm.Issue == "" && mm.IssueKind == "" && !mm.Completed &&
		mm.AltAnswer == nil && len(mm.Previous) == 0 {
		return ""
	}
	b, err := json.Marshal(mm)
	if err != nil {
		return ""
	}
	return string(b)
}

func decodeMeta(raw string, m *model.Message) {
	if raw == "" {
		return
	}
	var mm messageMeta
	if json.Unmarshal([]byte(raw), &mm) != nil {
		return
	}
	m.Feedback = mm.Feedback
	m.BanEdit = mm.BanEdit
	m.BanRegenerate = mm.BanRegenerate
	m.AccumulatedTokenUsage = mm.AccumulatedTokenUsage
	m.UsageBreakdown = mm.UsageBreakdown
	m.ThinkingEnabled = mm.ThinkingEnabled
	m.SearchEnabled = mm.SearchEnabled
	m.SearchTriggered = mm.SearchTriggered
	m.FinishReason = mm.FinishReason
	m.Issue = mm.Issue
	m.IssueKind = mm.IssueKind
	m.Completed = mm.Completed
	m.AltAnswer = mm.AltAnswer
	m.Previous = mm.Previous
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// LoadSessions returns cached sessions in display order.
func (s *Store) LoadSessions() ([]model.Session, error) {
	rows, err := s.db.Query(`SELECT id, title, updated_at, pinned, model_type, created_at FROM sessions`)
	if err != nil {
		return nil, fmt.Errorf("store: load sessions: %w", err)
	}
	defer rows.Close()
	var out []model.Session
	for rows.Next() {
		var x model.Session
		var pinned int
		if err := rows.Scan(&x.ID, &x.Title, &x.UpdatedAt, &pinned, &x.ModelType, &x.CreatedAt); err != nil {
			return nil, err
		}
		x.Pinned = pinned != 0
		x.FromCache = true
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// UpsertSessions writes sessions and returns nothing; order is decided by the
// caller via SortSessions.
func (s *Store) UpsertSessions(list []model.Session) error {
	if len(list) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO sessions(id, title, updated_at, pinned, model_type, created_at)
		VALUES(?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
			title=excluded.title,
			updated_at=excluded.updated_at,
			pinned=excluded.pinned,
			model_type=CASE WHEN excluded.model_type<>'' THEN excluded.model_type ELSE sessions.model_type END`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, x := range list {
		if x.ID == "" {
			continue
		}
		if _, err := stmt.Exec(x.ID, x.Title, x.UpdatedAt, boolInt(x.Pinned), x.ModelType, x.CreatedAt); err != nil {
			return fmt.Errorf("store: upsert session: %w", err)
		}
	}
	return tx.Commit()
}

// DeleteSession removes a session and its messages.
func (s *Store) DeleteSession(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM messages WHERE session_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM sessions WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// LoadMessages returns messages of a session in chronological order.
func (s *Store) LoadMessages(sessionID string) ([]model.Message, error) {
	rows, err := s.db.Query(`SELECT id, parent_id, role, status, fragments, created_at, error, meta
		FROM messages WHERE session_id=? ORDER BY rowid`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("store: load messages: %w", err)
	}
	defer rows.Close()
	var out []model.Message
	for rows.Next() {
		var m model.Message
		var role, status, frags, errText, meta string
		if err := rows.Scan(&m.ID, &m.ParentID, &role, &status, &frags, &m.CreatedAt, &errText, &meta); err != nil {
			return nil, err
		}
		m.Role = model.Role(role)
		m.Status = model.Status(status)
		m.Error = errText
		if err := json.Unmarshal([]byte(frags), &m.Fragments); err != nil {
			m.Fragments = nil
		}
		decodeMeta(meta, &m)
		out = append(out, m)
	}
	return out, rows.Err()
}

// SaveMessage inserts or updates one message.
func (s *Store) SaveMessage(sessionID string, m model.Message) error {
	frags, err := json.Marshal(m.Fragments)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO messages(session_id, id, parent_id, role, status, fragments, created_at, error, meta)
		VALUES(?,?,?,?,?,?,?,?,?)
		ON CONFLICT(session_id, id) DO UPDATE SET
			parent_id=excluded.parent_id, role=excluded.role, status=excluded.status,
			fragments=excluded.fragments, error=excluded.error, meta=excluded.meta`,
		sessionID, m.ID, m.ParentID, string(m.Role), string(m.Status), string(frags), m.CreatedAt, m.Error, encodeMeta(m))
	if err != nil {
		return fmt.Errorf("store: save message: %w", err)
	}
	return nil
}

// ReplaceMessages replaces the stored transcript of a session (used after a
// full history refresh from the server).
func (s *Store) ReplaceMessages(sessionID string, msgs []model.Message) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM messages WHERE session_id=?`, sessionID); err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO messages(session_id, id, parent_id, role, status, fragments, created_at, error, meta)
		VALUES(?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, m := range msgs {
		frags, _ := json.Marshal(m.Fragments)
		if _, err := stmt.Exec(sessionID, m.ID, m.ParentID, string(m.Role), string(m.Status), string(frags), m.CreatedAt, m.Error, encodeMeta(m)); err != nil {
			return fmt.Errorf("store: replace messages: %w", err)
		}
	}
	return tx.Commit()
}

// LoadSettings reads settings or returns defaults when none are stored.
func (s *Store) LoadSettings() model.Settings {
	set := model.DefaultSettings()
	var raw string
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key='settings'`).Scan(&raw); err != nil {
		return set
	}
	if err := json.Unmarshal([]byte(raw), &set); err != nil {
		return model.DefaultSettings()
	}
	set.Normalize()
	return set
}

// SaveSettings stores settings as JSON.
func (s *Store) SaveSettings(set model.Settings) error {
	b, err := json.Marshal(set)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO settings(key, value) VALUES('settings', ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, string(b))
	return err
}

// GetMeta reads a small metadata value.
func (s *Store) GetMeta(key string) string {
	var v string
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, "meta:"+key).Scan(&v); err != nil {
		return ""
	}
	return v
}

// SetMeta writes a small metadata value.
func (s *Store) SetMeta(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, "meta:"+key, value)
	return err
}

// PruneOldMessages deletes messages of sessions not seen since the cutoff. It
// is not called yet; kept for cache housekeeping.
func (s *Store) PruneOldMessages(cutoff time.Time) error {
	_, err := s.db.Exec(`DELETE FROM messages WHERE session_id IN (SELECT id FROM sessions WHERE updated_at < ?)`, cutoff.UnixMilli())
	return err
}

// ClearAll removes every cached session, message and setting. Used by the
// explicit logout action.
func (s *Store) ClearAll() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{`DELETE FROM messages`, `DELETE FROM sessions`, `DELETE FROM settings`, `DELETE FROM usage_ledger`} {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UpsertUsageRecord inserts or updates one completed turn in the local daily
// usage ledger. Records are keyed by assistant message ID so regeneration
// updates the same entry instead of double-counting.
func (s *Store) UpsertUsageRecord(r model.UsageRecord) error {
	if r.MessageID == "" || r.Day == "" {
		return nil
	}
	raw := ""
	if len(r.Details) > 0 {
		if b, err := json.Marshal(r.Details); err == nil {
			raw = string(b)
		}
	}
	_, err := s.db.Exec(`INSERT INTO usage_ledger(message_id, session_id, title, prompt, day, created_at, tokens, cost_cny, details)
		VALUES(?,?,?,?,?,?,?,?,?)
		ON CONFLICT(message_id) DO UPDATE SET
			session_id=excluded.session_id,
			title=excluded.title,
			prompt=CASE WHEN excluded.prompt<>'' THEN excluded.prompt ELSE usage_ledger.prompt END,
			day=excluded.day,
			created_at=excluded.created_at,
			tokens=excluded.tokens,
			cost_cny=excluded.cost_cny,
			details=excluded.details`,
		r.MessageID, r.SessionID, r.Title, r.Prompt, r.Day, r.CreatedAt, r.Tokens, r.CostCNY, raw)
	return err
}

// EnsureUsageRecord inserts a ledger record when that assistant message has
// no record yet. If an existing record was only a local estimate (or empty)
// and the incoming one carries real server usage, it upgrades that record.
// Accurate live-recorded turns are never overwritten.
func (s *Store) EnsureUsageRecord(r model.UsageRecord) error {
	if r.MessageID == "" || r.Day == "" {
		return nil
	}
	raw := ""
	if len(r.Details) > 0 {
		if b, err := json.Marshal(r.Details); err == nil {
			raw = string(b)
		}
	}
	var oldDetails string
	var oldTokens int64
	err := s.db.QueryRow(`SELECT details, tokens FROM usage_ledger WHERE message_id = ?`, r.MessageID).Scan(&oldDetails, &oldTokens)
	if err != nil {
		_, err = s.db.Exec(`INSERT INTO usage_ledger(message_id, session_id, title, prompt, day, created_at, tokens, cost_cny, details)
			VALUES(?,?,?,?,?,?,?,?,?)
			ON CONFLICT(message_id) DO NOTHING`,
			r.MessageID, r.SessionID, r.Title, r.Prompt, r.Day, r.CreatedAt, r.Tokens, r.CostCNY, raw)
		return err
	}
	if r.Prompt != "" {
		_, _ = s.db.Exec(`UPDATE usage_ledger SET prompt=? WHERE message_id=? AND prompt=''`, r.Prompt, r.MessageID)
	}
	oldEstimated := strings.Contains(oldDetails, "本地估算") || oldTokens <= 0
	newEstimated := strings.Contains(raw, "本地估算") || r.Tokens <= 0
	if oldEstimated && !newEstimated {
		_, err = s.db.Exec(`UPDATE usage_ledger SET session_id=?, title=?, prompt=CASE WHEN ?<>'' THEN ? ELSE prompt END, day=?, created_at=?, tokens=?, cost_cny=?, details=? WHERE message_id=?`,
			r.SessionID, r.Title, r.Prompt, r.Prompt, r.Day, r.CreatedAt, r.Tokens, r.CostCNY, raw, r.MessageID)
		return err
	}
	return nil
}

// UpdateUsagePrompt backfills the sent-prompt text on an older ledger row.
func (s *Store) UpdateUsagePrompt(messageID, prompt string) error {
	if messageID == "" || prompt == "" {
		return nil
	}
	_, err := s.db.Exec(`UPDATE usage_ledger SET prompt=? WHERE message_id=? AND prompt=''`, prompt, messageID)
	return err
}

// LoadUsageDays returns the local usage ledger grouped by day, newest first.
// limitDays <= 0 loads all recorded days.
func (s *Store) LoadUsageDays(limitDays int) ([]model.UsageDay, error) {
	rows, err := s.db.Query(`SELECT message_id, session_id, title, prompt, day, created_at, tokens, cost_cny, details
		FROM usage_ledger ORDER BY day DESC, created_at DESC LIMIT 5000`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.UsageDay
	byDay := map[string]int{}
	for rows.Next() {
		var r model.UsageRecord
		var details string
		if err := rows.Scan(&r.MessageID, &r.SessionID, &r.Title, &r.Prompt, &r.Day, &r.CreatedAt, &r.Tokens, &r.CostCNY, &details); err != nil {
			return nil, err
		}
		if details != "" {
			_ = json.Unmarshal([]byte(details), &r.Details)
		}
		idx, ok := byDay[r.Day]
		if !ok {
			idx = len(out)
			byDay[r.Day] = idx
			out = append(out, model.UsageDay{Day: r.Day})
		}
		d := &out[idx]
		d.Tokens += r.Tokens
		d.CostCNY += r.CostCNY
		d.Turns++
		d.Records = append(d.Records, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if limitDays > 0 && len(out) > limitDays {
		out = out[:limitDays]
	}
	return out, nil
}

// UpsertGenerationStat saves the final live-generation numbers of one turn.
func (s *Store) UpsertGenerationStat(g model.GenerationStat) error {
	if g.MessageID == "" || g.CreatedAt <= 0 {
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO generation_stats(message_id, session_id, created_at, speed, tokens, elapsed)
		VALUES(?,?,?,?,?,?)
		ON CONFLICT(message_id) DO UPDATE SET
			session_id=excluded.session_id,
			created_at=excluded.created_at,
			speed=excluded.speed,
			tokens=excluded.tokens,
			elapsed=excluded.elapsed`,
		g.MessageID, g.SessionID, g.CreatedAt, g.Speed, g.Tokens, g.Elapsed)
	return err
}

// LoadGenerationStats returns non-expired generation samples keyed by message
// id. Rows older than the retention window are deleted on load, so the local
// cache never grows without bound.
func (s *Store) LoadGenerationStats() (map[string]model.GenerationStat, error) {
	cutoff := time.Now().AddDate(0, 0, -model.GenerationStatDays).UnixMilli()
	if _, err := s.db.Exec(`DELETE FROM generation_stats WHERE created_at < ?`, cutoff); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT message_id, session_id, created_at, speed, tokens, elapsed FROM generation_stats`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]model.GenerationStat{}
	for rows.Next() {
		var g model.GenerationStat
		if err := rows.Scan(&g.MessageID, &g.SessionID, &g.CreatedAt, &g.Speed, &g.Tokens, &g.Elapsed); err != nil {
			return nil, err
		}
		out[g.MessageID] = g
	}
	return out, rows.Err()
}

// UpsertSharedLink records a share created from the app for the settings list.
func (s *Store) UpsertSharedLink(l model.SharedLink) error {
	if l.ID == "" {
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO shared_links(id, title, created_at) VALUES(?,?,?)
		ON CONFLICT(id) DO UPDATE SET title=excluded.title, created_at=excluded.created_at`,
		l.ID, l.Title, l.CreatedAt)
	return err
}

// LoadSharedLinks returns locally recorded shares, newest first.
func (s *Store) LoadSharedLinks() ([]model.SharedLink, error) {
	rows, err := s.db.Query(`SELECT id, title, created_at FROM shared_links ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.SharedLink
	for rows.Next() {
		var l model.SharedLink
		if err := rows.Scan(&l.ID, &l.Title, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// DeleteSharedLink removes one local share record. It does not revoke the
// server-side link.
func (s *Store) DeleteSharedLink(id string) error {
	_, err := s.db.Exec(`DELETE FROM shared_links WHERE id=?`, id)
	return err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
