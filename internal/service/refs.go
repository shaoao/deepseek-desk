package service

import (
	"context"
	"strings"
	"unicode/utf8"

	"deepmac/internal/model"
)

// SessionRef returns a compact plain-text excerpt of a conversation for an
// @-mention reference. Hidden prompt blocks are stripped so only what a
// person saw is referenced.
func (s *Service) SessionRef(id string) (model.RefSession, bool) {
	if id == "" {
		return model.RefSession{}, false
	}
	s.mu.RLock()
	title := ""
	for _, x := range s.sessions {
		if x.ID == id {
			title = x.Title
			break
		}
	}
	list, ok := s.msgs[id]
	st := s.st
	s.mu.RUnlock()
	if !ok && st != nil {
		if loaded, err := st.LoadMessages(id); err == nil {
			list = normalizeMessages(loaded)
		}
	}
	if len(list) == 0 {
		return model.RefSession{}, false
	}
	text := conversationExcerpt(list, 6000)
	if text == "" {
		return model.RefSession{}, false
	}
	if title == "" {
		title = tr("未命名会话")
	}
	return model.RefSession{Title: title, Text: text}, true
}

// FetchSessionRef returns an excerpt for @-mentioning a conversation,
// falling back to the server's history when the conversation is not cached
// locally yet. It is safe to call from a background goroutine.
func (s *Service) FetchSessionRef(ctx context.Context, id string) (model.RefSession, bool) {
	if ref, ok := s.SessionRef(id); ok {
		return ref, true
	}
	if id == "" || s.tr == nil {
		return model.RefSession{}, false
	}
	hist, err := s.tr.FetchHistory(ctx, id)
	if err != nil || len(hist.Messages) == 0 {
		return model.RefSession{}, false
	}
	text := conversationExcerpt(normalizeMessages(hist.Messages), 6000)
	if text == "" {
		return model.RefSession{}, false
	}
	title := ""
	s.mu.RLock()
	for _, x := range s.sessions {
		if x.ID == id {
			title = x.Title
			break
		}
	}
	s.mu.RUnlock()
	if title == "" {
		title = hist.Session.Title
	}
	if title == "" {
		title = tr("未命名会话")
	}
	return model.RefSession{Title: title, Text: text}, true
}

// conversationExcerpt renders the last turns of a conversation as plain text,
// trimmed to maxRunes from the start so the most recent context is kept.
func conversationExcerpt(list []model.Message, maxRunes int) string {
	const perMsgRunes = 1200
	var parts []string
	for _, m := range list {
		visible := strings.TrimSpace(model.StripToneBlocks(m.Text()))
		if visible == "" {
			continue
		}
		if r := []rune(visible); len(r) > perMsgRunes {
			visible = string(r[:perMsgRunes]) + "…"
		}
		role := "用户"
		if m.Role == model.RoleAssistant {
			role = "助手"
		}
		parts = append(parts, role+"："+visible)
	}
	// Keep the most recent turns within the budget.
	out := ""
	for i := len(parts) - 1; i >= 0; i-- {
		cand := parts[i]
		if out != "" {
			cand = cand + "\n" + out
		}
		if utf8.RuneCountInString(cand) > maxRunes {
			break
		}
		out = cand
	}
	if out == "" && len(parts) > 0 {
		if r := []rune(parts[len(parts)-1]); len(r) > maxRunes {
			out = string(r[:maxRunes]) + "…"
		} else {
			out = parts[len(parts)-1]
		}
	}
	return out
}
