package service

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"deepmac/internal/model"
)

var (
	memoryExplicitPrefixes = []string{"请你记住", "请帮我记住", "帮我记住", "麻烦记住", "请记住", "记一下", "记下", "记住"}
	memoryRememberEnRe     = regexp.MustCompile(`(?i)^(?:please\s+)?remember(?:\s+that)?[\s:,\-]+(.+)$`)
	memoryFactRes          = []*regexp.Regexp{
		regexp.MustCompile(`我(?:很|非常|特别|比较|平时|一般|通常|一直|最|也)?(?:喜欢|爱|讨厌|不喜欢|偏好|习惯|常用|热爱|从事|住在|来自)`),
		regexp.MustCompile(`我(?:是|叫|在).{1,20}(?:工程师|设计师|老师|医生|学生|律师|产品经理|开发者|程序员|作者|老板|自由职业|工作|上学|读|公司|团队|部门|岁)`),
		regexp.MustCompile(`我的.{1,12}(?:是|叫|在|为)`),
		regexp.MustCompile(`(?:以后|今后|接下来|之后|从现在起).{0,8}(?:都|一直|总是|尽量|不要|别|请|用|回答|回复|称呼)`),
		regexp.MustCompile(`我(?:希望|想要|需要|要求)你.{0,24}(?:记住|一直|总是|每次|以后|都|别|不要)`),
		regexp.MustCompile(`(?:回答|回复|解释|说明)(?:时|的时候)?.{0,8}(?:请)?(?:用|不要|别|尽量|简短|详细|中文|英文)`),
	}
	memoryFactEnRe = regexp.MustCompile(`(?i)\b(?:i am|i'm|i like|i love|i prefer|i hate|i work|i live|my name is|call me|from now on)\b`)
)

// Memories returns a copy of the stored long-term memories, newest first.
func (s *Service) Memories() []model.Memory {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Memory, len(s.memories))
	copy(out, s.memories)
	return out
}

// AddMemory stores a manually written memory. It returns the stored item and
// false when the content is empty, too short or duplicates an existing item.
func (s *Service) AddMemory(content string) (model.Memory, bool) {
	content = model.TrimMemoryContent(content)
	if content == "" {
		return model.Memory{}, false
	}
	s.mu.Lock()
	if s.memoryDuplicateLocked(content, "") {
		s.mu.Unlock()
		return model.Memory{}, false
	}
	if len(s.memories) >= model.MemoryMaxItems {
		s.mu.Unlock()
		return model.Memory{}, false
	}
	now := model.NowMillis()
	s.localSeq++
	m := model.Memory{
		ID:        fmt.Sprintf("mem-%d-%d", now, s.localSeq),
		Content:   content,
		Source:    model.MemorySourceManual,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.memories = append([]model.Memory{m}, s.memories...)
	st := s.st
	s.mu.Unlock()
	if st != nil {
		_ = st.SaveMemory(m)
	}
	s.changed()
	return m, true
}

// UpdateMemory edits the content of an existing memory.
func (s *Service) UpdateMemory(id, content string) bool {
	content = model.TrimMemoryContent(content)
	if content == "" {
		return false
	}
	s.mu.Lock()
	var updated model.Memory
	found := false
	for i := range s.memories {
		if s.memories[i].ID != id {
			continue
		}
		if s.memoryDuplicateLocked(content, id) {
			s.mu.Unlock()
			return false
		}
		s.memories[i].Content = content
		s.memories[i].UpdatedAt = model.NowMillis()
		updated = s.memories[i]
		found = true
		break
	}
	st := s.st
	s.mu.Unlock()
	if !found {
		return false
	}
	if st != nil {
		_ = st.SaveMemory(updated)
	}
	s.changed()
	return true
}

// DeleteMemory removes one memory by id.
func (s *Service) DeleteMemory(id string) bool {
	s.mu.Lock()
	found := false
	for i := range s.memories {
		if s.memories[i].ID == id {
			s.memories = append(s.memories[:i], s.memories[i+1:]...)
			found = true
			break
		}
	}
	st := s.st
	s.mu.Unlock()
	if !found {
		return false
	}
	if st != nil {
		_ = st.DeleteMemory(id)
	}
	s.changed()
	return true
}

// ClearMemories removes every stored memory.
func (s *Service) ClearMemories() {
	s.mu.Lock()
	if len(s.memories) == 0 {
		s.mu.Unlock()
		return
	}
	s.memories = nil
	st := s.st
	s.mu.Unlock()
	if st != nil {
		_ = st.ClearMemories()
	}
	s.changed()
}

// ReplaceMemories replaces the library with a restored backup and returns
// how many valid items were kept.
func (s *Service) ReplaceMemories(list []model.Memory) int {
	now := model.NowMillis()
	seen := map[string]bool{}
	out := make([]model.Memory, 0, len(list))
	for _, m := range list {
		content := model.TrimMemoryContent(m.Content)
		if content == "" {
			continue
		}
		key := memoryKey(content)
		if seen[key] {
			continue
		}
		seen[key] = true
		if m.ID == "" {
			m.ID = fmt.Sprintf("mem-%d-%d", now, len(out)+1)
		}
		if m.Source != model.MemorySourceAuto {
			m.Source = model.MemorySourceManual
		}
		if m.CreatedAt <= 0 {
			m.CreatedAt = now
		}
		if m.UpdatedAt <= 0 {
			m.UpdatedAt = m.CreatedAt
		}
		m.Content = content
		out = append(out, m)
		if len(out) >= model.MemoryMaxItems {
			break
		}
	}
	s.mu.Lock()
	s.memories = out
	st := s.st
	s.mu.Unlock()
	if st != nil {
		_ = st.ReplaceMemories(out)
	}
	s.changed()
	return len(out)
}

// memoryKey normalizes content for duplicate detection: case, trailing
// punctuation and an optional leading subject ("用户"/"我") are ignored so
// model-written and manual versions of the same fact dedupe cleanly.
func memoryKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimRight(s, "。.,，!！?？;； ")
	for _, p := range []string{"用户", "我"} {
		if strings.HasPrefix(s, p) {
			rest := strings.TrimSpace(strings.TrimPrefix(s, p))
			if utf8.RuneCountInString(rest) >= 2 {
				s = rest
			}
		}
	}
	return s
}

// memoryDuplicateLocked reports whether content duplicates a stored memory
// (optionally ignoring the item with id). One containing the other counts as
// a duplicate so the library does not accumulate near-identical lines.
func (s *Service) memoryDuplicateLocked(content, id string) bool {
	key := memoryKey(content)
	for _, m := range s.memories {
		if m.ID == id {
			continue
		}
		other := memoryKey(m.Content)
		if other == key {
			return true
		}
		if utf8.RuneCountInString(key) >= 6 && utf8.RuneCountInString(other) >= 6 &&
			(strings.Contains(other, key) || strings.Contains(key, other)) {
			return true
		}
	}
	return false
}

// extractMemoriesLocked pulls durable facts and explicit "记住…" requests out
// of the user's message and stores them. When auto is false only explicit
// requests are kept. Must be called with s.mu held; the returned items are
// already in s.memories and should be persisted by the caller after unlock.
func (s *Service) extractMemoriesLocked(text string, auto bool) []model.Memory {
	if !s.settings.MemoryEnabled {
		return nil
	}
	cands := extractMemoryCandidates(text, auto)
	if len(cands) == 0 {
		return nil
	}
	var added []model.Memory
	now := model.NowMillis()
	for _, c := range cands {
		if len(s.memories) >= model.MemoryMaxItems {
			break
		}
		c, ok := validMemoryContent(c)
		if !ok || s.memoryDuplicateLocked(c, "") {
			continue
		}
		s.localSeq++
		m := model.Memory{
			ID:        fmt.Sprintf("mem-%d-%d", now, s.localSeq),
			Content:   c,
			Source:    model.MemorySourceAuto,
			CreatedAt: now,
			UpdatedAt: now,
		}
		s.memories = append([]model.Memory{m}, s.memories...)
		added = append(added, m)
		if len(added) >= 3 {
			break
		}
	}
	return added
}

// memorySendBlockLocked returns the hidden memory block for the next outgoing
// message, or "" when memory is off, empty, or the previous user message
// already carried the identical block. Must be called with s.mu held.
func (s *Service) memorySendBlockLocked(list []model.Message) string {
	if !s.settings.MemoryEnabled || len(s.memories) == 0 {
		return ""
	}
	items := make([]string, 0, len(s.memories))
	for _, m := range s.memories {
		if c := strings.TrimSpace(m.Content); c != "" {
			items = append(items, c)
		}
	}
	block := model.MemoryBlock(items)
	if block == "" {
		return ""
	}
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].Role != model.RoleUser {
			continue
		}
		prev := ""
		for _, f := range list[i].Fragments {
			if f.Type == model.FragRequest {
				if v := model.ExtractMemoryBlocks(f.Content); v != "" {
					prev = v
				}
			}
		}
		if prev != "" && prev == block {
			return ""
		}
		break
	}
	return block
}

// splitMemorySentences splits a message into sentence-like pieces for
// extraction, keeping the text of each piece.
func splitMemorySentences(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool {
		switch r {
		case '。', '！', '？', '!', '?', '；', ';', '\n', '\r':
			return true
		}
		return false
	})
}

// explicitMemory extracts the content of a "记住…" / "remember …" request.
func explicitMemory(s string) string {
	s = strings.TrimSpace(s)
	for _, p := range memoryExplicitPrefixes {
		if strings.HasPrefix(s, p) {
			rest := strings.TrimSpace(strings.TrimPrefix(s, p))
			rest = strings.TrimLeft(rest, "：:，, ")
			return trimMemoryEdge(rest)
		}
	}
	if m := memoryRememberEnRe.FindStringSubmatch(s); len(m) == 2 {
		return trimMemoryEdge(m[1])
	}
	return ""
}

func trimMemoryEdge(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "“”\"'‘’` ")
	return strings.TrimSpace(s)
}

// looksLikeDurableFact reports whether a sentence states a durable preference
// or background fact about the user rather than a one-off request or question.
func looksLikeDurableFact(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	n := utf8.RuneCountInString(s)
	if n < 6 || n > 120 {
		return false
	}
	if strings.HasSuffix(s, "吗") || strings.HasSuffix(s, "么") {
		return false
	}
	if strings.HasPrefix(s, "你") || strings.HasPrefix(s, "为什么") || strings.HasPrefix(s, "怎么") || strings.HasPrefix(s, "什么") {
		return false
	}
	for _, re := range memoryFactRes {
		if re.MatchString(s) {
			return true
		}
	}
	if memoryFactEnRe.MatchString(s) && (strings.Contains(s, " I ") || strings.HasPrefix(s, "I ") || strings.Contains(strings.ToLower(s), "my ")) {
		return true
	}
	return false
}

// extractMemoryCandidates returns the memory items found in a user message:
// explicit "记住…" requests always, durable self-facts only when auto is on.
func extractMemoryCandidates(text string, auto bool) []string {
	// Slash-command templates are task instructions, never user facts.
	text = model.StripShortcutPromptBlocks(text)
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		c := model.TrimMemoryContent(s)
		if c == "" {
			return
		}
		k := memoryKey(c)
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, c)
	}
	// The whole message may be one explicit request with punctuation inside
	// (e.g. "记住：我住在杭州，喜欢喝美式。"), so check it before splitting.
	if c := explicitMemory(text); c != "" {
		add(c)
		return out
	}
	for _, sent := range splitMemorySentences(text) {
		s := strings.TrimSpace(sent)
		if s == "" {
			continue
		}
		if c := explicitMemory(s); c != "" {
			add(c)
			continue
		}
		if auto && looksLikeDurableFact(s) {
			add(s)
		}
	}
	return out
}
