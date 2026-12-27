package service

import (
	"encoding/json"
	"errors"
	"strings"

	"deepmac/internal/model"
)

// Shortcuts returns a copy of the stored "/" commands.
func (s *Service) Shortcuts() []model.Shortcut {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Shortcut, len(s.shortcuts))
	copy(out, s.shortcuts)
	return out
}

// SaveShortcut adds a new shortcut (origName == "") or updates the one named
// origName, renaming it to name when the trigger changed.
func (s *Service) SaveShortcut(origName, name, title, body string) (model.Shortcut, error) {
	name = model.NormalizeShortcutName(name)
	if !model.ValidShortcutName(name) {
		return model.Shortcut{}, errors.New(tr("名称需为 1–24 个字符，且不能包含空格、/ 或 @"))
	}
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if body == "" {
		return model.Shortcut{}, errors.New(tr("指令内容不能为空"))
	}
	if len([]rune(body)) > model.ShortcutBodyMax {
		return model.Shortcut{}, errors.New(tr("指令内容过长"))
	}
	if title == "" {
		title = name
	}
	now := model.NowMillis()
	s.mu.Lock()
	idx := -1
	for i := range s.shortcuts {
		if s.shortcuts[i].Name == origName && origName != "" {
			idx = i
		} else if s.shortcuts[i].Name == name && s.shortcuts[i].Name != origName {
			s.mu.Unlock()
			return model.Shortcut{}, errors.New(tr("已存在同名的指令"))
		}
	}
	var out model.Shortcut
	if idx >= 0 {
		old := s.shortcuts[idx]
		out = model.Shortcut{Name: name, Title: title, Body: body, CreatedAt: old.CreatedAt, UpdatedAt: now}
		if name != origName {
			s.shortcuts = append(s.shortcuts[:idx], s.shortcuts[idx+1:]...)
			s.shortcuts = append(s.shortcuts, out)
		} else {
			s.shortcuts[idx] = out
		}
	} else {
		if len(s.shortcuts) >= 100 {
			s.mu.Unlock()
			return model.Shortcut{}, errors.New(tr("最多保存 100 条指令"))
		}
		out = model.Shortcut{Name: name, Title: title, Body: body, CreatedAt: now, UpdatedAt: now}
		s.shortcuts = append(s.shortcuts, out)
	}
	var recentJSON string
	if idx >= 0 && name != origName && origName != "" {
		for i, r := range s.recentShortcuts {
			if r == origName {
				s.recentShortcuts[i] = name
			}
		}
		recentJSON = s.recentJSONLocked()
	}
	st := s.st
	s.mu.Unlock()
	if st != nil {
		if idx >= 0 && name != origName {
			_ = st.DeleteShortcut(origName)
		}
		_ = st.SaveShortcut(out)
		if recentJSON != "" {
			_ = st.SetMeta("shortcuts_recent", recentJSON)
		}
	}
	s.changed()
	return out, nil
}

// DeleteShortcut removes the shortcut with the given trigger name.
func (s *Service) DeleteShortcut(name string) bool {
	s.mu.Lock()
	found := false
	for i := range s.shortcuts {
		if s.shortcuts[i].Name == name {
			s.shortcuts = append(s.shortcuts[:i], s.shortcuts[i+1:]...)
			found = true
			break
		}
	}
	var recentJSON string
	if found {
		for i, r := range s.recentShortcuts {
			if r == name {
				s.recentShortcuts = append(s.recentShortcuts[:i], s.recentShortcuts[i+1:]...)
				recentJSON = s.recentJSONLocked()
				break
			}
		}
	}
	st := s.st
	s.mu.Unlock()
	if !found {
		return false
	}
	if st != nil {
		_ = st.DeleteShortcut(name)
		if recentJSON != "" {
			_ = st.SetMeta("shortcuts_recent", recentJSON)
		}
	}
	s.changed()
	return true
}

// MarkShortcutUsed records the most recently accepted "/" command. Only the
// four newest distinct names are kept so the panel can pin them up front.
func (s *Service) MarkShortcutUsed(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	s.mu.Lock()
	out := make([]string, 0, 4)
	out = append(out, name)
	for _, n := range s.recentShortcuts {
		if n == name || len(out) >= 4 {
			continue
		}
		out = append(out, n)
	}
	s.recentShortcuts = out
	recentJSON := s.recentJSONLocked()
	st := s.st
	s.mu.Unlock()
	if st != nil {
		_ = st.SetMeta("shortcuts_recent", recentJSON)
	}
	s.changed()
}

func (s *Service) recentJSONLocked() string {
	if len(s.recentShortcuts) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(s.recentShortcuts)
	return string(b)
}

// ResetShortcuts restores the built-in "/" commands, keeping any user-defined
// shortcut whose name does not clash.
func (s *Service) ResetShortcuts() {
	now := model.NowMillis()
	s.mu.Lock()
	byName := map[string]model.Shortcut{}
	for _, c := range s.shortcuts {
		byName[c.Name] = c
	}
	for i, d := range model.DefaultShortcuts() {
		if _, ok := byName[d.Name]; !ok {
			d.CreatedAt, d.UpdatedAt = now+int64(i), now
			s.shortcuts = append(s.shortcuts, d)
		}
	}
	out := make([]model.Shortcut, len(s.shortcuts))
	copy(out, s.shortcuts)
	st := s.st
	s.mu.Unlock()
	if st != nil {
		_ = st.ReplaceShortcuts(out)
	}
	s.changed()
}
