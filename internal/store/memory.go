package store

import (
	"fmt"

	"deepmac/internal/model"
)

// LoadMemories returns the locally stored long-term memories, newest first.
func (s *Store) LoadMemories() ([]model.Memory, error) {
	rows, err := s.db.Query(`SELECT id, content, source, created_at, updated_at FROM memories ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("store: load memories: %w", err)
	}
	defer rows.Close()
	var out []model.Memory
	for rows.Next() {
		var m model.Memory
		if err := rows.Scan(&m.ID, &m.Content, &m.Source, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		if m.Source == "" {
			m.Source = model.MemorySourceManual
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SaveMemory inserts or updates one memory item.
func (s *Store) SaveMemory(m model.Memory) error {
	if m.ID == "" {
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO memories(id, content, source, created_at, updated_at)
		VALUES(?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET content=excluded.content, source=excluded.source, updated_at=excluded.updated_at`,
		m.ID, m.Content, m.Source, m.CreatedAt, m.UpdatedAt)
	if err != nil {
		return fmt.Errorf("store: save memory: %w", err)
	}
	return nil
}

// DeleteMemory removes one memory item.
func (s *Store) DeleteMemory(id string) error {
	_, err := s.db.Exec(`DELETE FROM memories WHERE id=?`, id)
	return err
}

// ReplaceMemories replaces the whole memory library in one transaction. It
// is used when restoring a backup.
func (s *Store) ReplaceMemories(list []model.Memory) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM memories`); err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO memories(id, content, source, created_at, updated_at) VALUES(?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, m := range list {
		if m.ID == "" {
			continue
		}
		if _, err := stmt.Exec(m.ID, m.Content, m.Source, m.CreatedAt, m.UpdatedAt); err != nil {
			return fmt.Errorf("store: replace memories: %w", err)
		}
	}
	return tx.Commit()
}

// ClearMemories removes every memory item.
func (s *Store) ClearMemories() error {
	_, err := s.db.Exec(`DELETE FROM memories`)
	return err
}

// LoadShortcuts returns the stored "/" commands ordered by name.
func (s *Store) LoadShortcuts() ([]model.Shortcut, error) {
	rows, err := s.db.Query(`SELECT name, title, body, created_at, updated_at FROM shortcuts ORDER BY created_at, name`)
	if err != nil {
		return nil, fmt.Errorf("store: load shortcuts: %w", err)
	}
	defer rows.Close()
	var out []model.Shortcut
	for rows.Next() {
		var c model.Shortcut
		if err := rows.Scan(&c.Name, &c.Title, &c.Body, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SaveShortcut inserts or updates one shortcut keyed by its trigger name.
func (s *Store) SaveShortcut(c model.Shortcut) error {
	if c.Name == "" {
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO shortcuts(name, title, body, created_at, updated_at)
		VALUES(?,?,?,?,?)
		ON CONFLICT(name) DO UPDATE SET title=excluded.title, body=excluded.body, updated_at=excluded.updated_at`,
		c.Name, c.Title, c.Body, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return fmt.Errorf("store: save shortcut: %w", err)
	}
	return nil
}

// DeleteShortcut removes one shortcut.
func (s *Store) DeleteShortcut(name string) error {
	_, err := s.db.Exec(`DELETE FROM shortcuts WHERE name=?`, name)
	return err
}

// ReplaceShortcuts replaces the whole shortcut set in one transaction.
func (s *Store) ReplaceShortcuts(list []model.Shortcut) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM shortcuts`); err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO shortcuts(name, title, body, created_at, updated_at) VALUES(?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, c := range list {
		if c.Name == "" {
			continue
		}
		if _, err := stmt.Exec(c.Name, c.Title, c.Body, c.CreatedAt, c.UpdatedAt); err != nil {
			return fmt.Errorf("store: replace shortcuts: %w", err)
		}
	}
	return tx.Commit()
}
