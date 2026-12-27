package service

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"deepmac/internal/model"
)

const (
	memoryAnalysisMaxNew = 5
	memoryAnalysisMaxOps = 12
	// memoryRememberedTTL is how long the inline status line shows
	// "已记住 N 条" before returning to its normal wording.
	memoryRememberedTTL = 3 * time.Second
	// memoryAutoMaxRunes keeps automatically distilled memories short and
	// plain; anything longer is usually pasted code or logs, not a fact.
	memoryAutoMaxRunes = 120
)

// memoryOp is one edit the background memory model asks for. Op is "add",
// "update" or "delete"; Target references an existing memory by text or
// 1-based index; Content carries the new text for add/update.
type memoryOp struct {
	Op      string
	Content string
	Target  string
}

var (
	// memoryCancelPrefixRe catches statements that only describe a
	// cancellation/retraction — those must never become new memories.
	memoryCancelPrefixRe = regexp.MustCompile(`^(?:(?:用户|我)(?:已经?|刚刚|刚才|现在)?(?:取消|撤销|撤回|忘记)(?:了)?|(?:用户|我)(?:已经?|刚刚|刚才)?(?:删除|删掉|移除|清除|放弃)(?:了)?(?:刚才|刚刚|之前|前面|上面|这条|这段|该条|记忆|记录|要求|偏好|信息|内容)|(?:取消|撤销|撤回|删除|删掉|清除|忘记|忽略)(?:刚才|刚刚|之前|前面|上面|这条|这段|该条|关于|记忆|记录|要求))`)
	memoryCancelPhrases  = []string{
		"用户已取消", "用户取消了", "用户撤销", "用户撤回", "用户撤销了", "用户撤回了",
		"取消刚才", "取消之前", "取消这条", "取消该记忆", "撤销刚才", "撤回刚才",
		"删除刚才", "删掉刚才", "忘记刚才", "清除刚才",
		"别记住", "不要记住", "不用记住", "不必记住", "无需记住", "不要记录", "别记录",
		"不用记了", "不用记这个", "不用记这条", "不用记它", "别记了", "不要记了",
		"不需要记住", "不需要记忆", "不用保存", "不要保存",
	}
	// memoryEphemeralRe rejects one-off / this-turn-only instructions that
	// should never be promoted to long-term memory.
	memoryEphemeralRe = regexp.MustCompile(`(?:本次|这次|这一轮|本轮|这条消息|这个回答|当前任务|上面的|下面的|刚才的)(?:回答|回复|问题|任务|消息|内容|请求)|^(?:用户)?(?:要求|希望|让)(?:你|助手)?(?:这次|这一轮|本次|当前|现在)?(?:用|以|把|将|写|生成|翻译|总结|解释|列出|简短|详细|简洁|用表格)|^(?:这|本)(?:次|轮).{0,10}(?:用|不要|别|简洁|简短|表格|列表|翻译|回答)`)
	// memoryCodeFenceRe / memoryCodeLineRe / memoryCodeWordRe / memoryCodePairRe
	// detect code, shell commands and markup that must never be stored or
	// shown as a plain-language memory.
	memoryCodeFenceRe = regexp.MustCompile("```|~~~|`")
	memoryCodeLineRe  = regexp.MustCompile(`(?m)^\s*(?:\$|>|#!|sudo\b|curl\b|wget\b|npm\b|npx\b|yarn\b|pnpm\b|git\b|docker\b|kubectl\b|cd\b|ls\b|cat\b|grep\b|sed\b|awk\b|echo\b|export\b|python3?\b|pip3?\b|node\b|brew\b|make\b|ssh\b|chmod\b|mkdir\b|rm\b|mv\b|cp\b)`)
	memoryCodeWordRe  = regexp.MustCompile(`\b(?:func|function|return|const|var|let|import|package|class|def|struct|interface|public|static|void|async|await|SELECT|INSERT|UPDATE|DELETE|CREATE|FROM|WHERE|JOIN)\b`)
	memoryCodePairRe  = regexp.MustCompile(`=>|->|::|\(\)|\w+\([^)]*\)\s*[{;]?|&&|\|\|`)
	memoryCodeCmdRe   = regexp.MustCompile(`\b(?:npm|npx|yarn|pnpm|curl|wget|git|docker|kubectl|sudo|pip3?|python3?|node|brew|make|ssh|chmod|mkdir|rm|mv|cp|ls|cat|grep|sed|awk|echo|export|cd)\s+[-\w./~]`)
)

// looksLikeCodeMemory reports whether s reads like code, a shell command,
// markup or a pasted log rather than a plain-language fact.
func looksLikeCodeMemory(s string) bool {
	t := strings.TrimSpace(s)
	if t == "" {
		return false
	}
	if memoryCodeFenceRe.MatchString(t) || memoryCodeLineRe.MatchString(t) ||
		memoryCodeWordRe.MatchString(t) || memoryCodePairRe.MatchString(t) ||
		memoryCodeCmdRe.MatchString(t) {
		return true
	}
	symbols := 0
	for _, r := range t {
		switch r {
		case '{', '}', '[', ']', '<', '>', ';', '=', '|', '\\', '$', '(', ')':
			symbols++
		}
	}
	return symbols >= 3
}

// MemoryLooksComplex reports whether a stored memory is code-like or otherwise
// too complex to show as plain text in the library.
func MemoryLooksComplex(s string) bool { return looksLikeCodeMemory(s) }

// MemoryDisplayText turns a stored memory into plain prose for the library
// view: fenced code blocks and code markers are stripped, markdown prefixes
// removed and whitespace collapsed into one flowing line. It returns "" when
// nothing readable remains.
func MemoryDisplayText(s string) string {
	t := strings.TrimSpace(s)
	if t == "" {
		return ""
	}
	for {
		i := strings.Index(t, "```")
		if i < 0 {
			break
		}
		j := strings.Index(t[i+3:], "```")
		if j < 0 {
			t = t[:i]
			break
		}
		t = t[:i] + " " + t[i+3+j+3:]
	}
	t = strings.ReplaceAll(t, "`", "")
	t = strings.TrimSpace(t)
	if looksLikeCodeMemory(t) {
		return ""
	}
	t = strings.NewReplacer("**", "", "__", "", "~~", "", "##", "", "#", "", ">", "").Replace(t)
	t = strings.TrimSpace(t)
	t = strings.TrimLeft(t, "-*•· ")
	t = strings.Join(strings.Fields(t), " ")
	if utf8.RuneCountInString(t) < 2 {
		return ""
	}
	return t
}

// isMemoryCancellation reports whether content merely narrates a cancellation
// or retraction and therefore must never be stored as a memory.
func isMemoryCancellation(s string) bool {
	t := strings.TrimSpace(s)
	if t == "" {
		return false
	}
	low := strings.ToLower(t)
	for _, p := range memoryCancelPhrases {
		if strings.Contains(low, p) {
			return true
		}
	}
	return memoryCancelPrefixRe.MatchString(t)
}

// isEphemeralMemory reports whether content looks like a one-off, this-turn
// instruction rather than a durable fact.
func isEphemeralMemory(s string) bool {
	t := strings.TrimSpace(s)
	if t == "" {
		return false
	}
	if memoryEphemeralRe.MatchString(t) {
		return true
	}
	// Questions and instructions addressed to the assistant are not facts
	// about the user.
	if strings.HasSuffix(t, "吗") || strings.HasSuffix(t, "？") || strings.HasSuffix(t, "?") {
		return true
	}
	return false
}

// validMemoryContent reports whether content may be stored as an automatic
// memory: plain, concise language only — code, commands and long pasted
// blocks are rejected.
func validMemoryContent(content string) (string, bool) {
	c := model.TrimMemoryContent(content)
	if c == "" {
		return "", false
	}
	if utf8.RuneCountInString(c) > memoryAutoMaxRunes || looksLikeCodeMemory(c) {
		return "", false
	}
	if isMemoryCancellation(c) || isEphemeralMemory(c) {
		return "", false
	}
	return c, true
}

// pruneInvalidAutoMemories removes automatic memories that the current rules
// reject (cancellation narration, one-off this-turn instructions, code or
// overly long content), cleaning up junk left by earlier versions. Manual
// memories are always kept.
func pruneInvalidAutoMemories(list []model.Memory) (kept, removed []model.Memory) {
	kept = make([]model.Memory, 0, len(list))
	for _, m := range list {
		if m.Source == model.MemorySourceAuto &&
			(utf8.RuneCountInString(strings.TrimSpace(m.Content)) > memoryAutoMaxRunes ||
				looksLikeCodeMemory(m.Content) || isMemoryCancellation(m.Content) || isEphemeralMemory(m.Content)) {
			removed = append(removed, m)
			continue
		}
		kept = append(kept, m)
	}
	return kept, removed
}

// memoryApplyResult summarizes what an automatic memory analysis changed.
type memoryApplyResult struct {
	Added   []model.Memory
	Updated []model.Memory
	Deleted []model.Memory
}

// memoryTargetIndex parses a numeric memory reference like "2", "#2", "记忆2"
// or "第2条".
func memoryTargetIndex(target string) (int, bool) {
	t := strings.TrimSpace(target)
	for _, p := range []string{"记忆", "#", "第"} {
		t = strings.TrimPrefix(t, p)
	}
	t = strings.TrimSuffix(strings.TrimSpace(t), "条")
	n, err := strconv.Atoi(strings.TrimSpace(t))
	if err != nil {
		return 0, false
	}
	return n, true
}

// resolveMemoryTargets pins index references from the model to the memory IDs
// shown in its prompt, so a concurrent change to the library can never make a
// delete/update hit the wrong item.
func resolveMemoryTargets(ops []memoryOp, ids []string) []memoryOp {
	if len(ids) == 0 {
		return ops
	}
	for i := range ops {
		if ops[i].Op != "delete" && ops[i].Op != "update" {
			continue
		}
		if n, ok := memoryTargetIndex(ops[i].Target); ok && n >= 1 && n <= len(ids) {
			ops[i].Target = ids[n-1]
		}
	}
	return ops
}

// matchMemoryLocked finds an existing memory by id, 1-based index or by text /
// keyword overlap. It also accepts natural-language wrappers like "关于X的记忆"
// and falls back to bigram similarity for paraphrased targets. Must hold s.mu.
func (s *Service) matchMemoryLocked(target string) int {
	t := strings.TrimSpace(target)
	if t == "" || len(s.memories) == 0 {
		return -1
	}
	for i, m := range s.memories {
		if m.ID == t {
			return i
		}
	}
	if n, ok := memoryTargetIndex(t); ok && n >= 1 && n <= len(s.memories) {
		return n - 1
	}
	key := memoryTargetKey(t)
	if key == "" {
		key = memoryKey(t)
	}
	if key == "" {
		return -1
	}
	for i, m := range s.memories {
		if memoryKey(m.Content) == key {
			return i
		}
	}
	best, bestScore := -1, 0
	for i, m := range s.memories {
		other := memoryKey(m.Content)
		if other == "" {
			continue
		}
		score := 0
		switch {
		case strings.Contains(other, key):
			score = utf8.RuneCountInString(key)
		case strings.Contains(key, other):
			score = utf8.RuneCountInString(other)
		}
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	if bestScore >= 2 {
		return best
	}
	bestFuzzy, bestFuzzyScore := -1, 0.0
	for i, m := range s.memories {
		if score := memorySimilarity(t, m.Content); score > bestFuzzyScore {
			bestFuzzy, bestFuzzyScore = i, score
		}
	}
	if bestFuzzyScore >= 0.45 {
		return bestFuzzy
	}
	return -1
}

// applyMemoryOps applies add/update/delete operations atomically and persists
// the changed items. It returns what changed so the caller can show a brief
// inline notice.
func (s *Service) applyMemoryOps(ops []memoryOp) memoryApplyResult {
	var res memoryApplyResult
	if len(ops) == 0 {
		return res
	}
	s.mu.Lock()
	if !s.settings.MemoryEnabled {
		s.mu.Unlock()
		return res
	}
	st := s.st
	now := model.NowMillis()
	var toSave []model.Memory
	var toDelete []string
	addLocked := func(content string) {
		if len(s.memories) >= model.MemoryMaxItems || len(res.Added) >= memoryAnalysisMaxNew {
			return
		}
		if s.memoryDuplicateLocked(content, "") {
			return
		}
		s.localSeq++
		m := model.Memory{
			ID:        fmt.Sprintf("mem-%d-%d", now, s.localSeq),
			Content:   content,
			Source:    model.MemorySourceAuto,
			CreatedAt: now,
			UpdatedAt: now,
		}
		s.memories = append([]model.Memory{m}, s.memories...)
		res.Added = append(res.Added, m)
		toSave = append(toSave, m)
	}
	for _, op := range ops {
		switch op.Op {
		case "delete":
			indices := s.deleteMemoryMatchesLocked(op.Target)
			if len(indices) == 0 {
				continue
			}
			removeIDs := make(map[string]bool, len(indices))
			removeIdx := make(map[int]bool, len(indices))
			for _, idx := range indices {
				if idx < 0 || idx >= len(s.memories) {
					continue
				}
				if id := s.memories[idx].ID; id != "" {
					removeIDs[id] = true
				} else {
					removeIdx[idx] = true
				}
			}
			kept := s.memories[:0]
			for i, m := range s.memories {
				if (m.ID != "" && removeIDs[m.ID]) || (m.ID == "" && removeIdx[i]) {
					res.Deleted = append(res.Deleted, m)
					if m.ID != "" {
						toDelete = append(toDelete, m.ID)
					}
					continue
				}
				kept = append(kept, m)
			}
			s.memories = kept
		case "update":
			content, ok := validMemoryContent(op.Content)
			if !ok {
				continue
			}
			idx := s.matchMemoryLocked(op.Target)
			if idx < 0 {
				addLocked(content)
				continue
			}
			id := s.memories[idx].ID
			if s.memories[idx].Content == content {
				continue
			}
			if s.memoryDuplicateLocked(content, id) {
				// The target was updated to something already stored: drop the
				// stale old entry instead of keeping two near-identical items.
				old := s.memories[idx]
				s.memories = append(s.memories[:idx], s.memories[idx+1:]...)
				res.Deleted = append(res.Deleted, old)
				toDelete = append(toDelete, old.ID)
				continue
			}
			s.memories[idx].Content = content
			s.memories[idx].UpdatedAt = now
			m := s.memories[idx]
			res.Updated = append(res.Updated, m)
			toSave = append(toSave, m)
		case "add":
			content, ok := validMemoryContent(op.Content)
			if !ok {
				continue
			}
			addLocked(content)
		}
	}
	s.mu.Unlock()
	if st != nil {
		for _, id := range toDelete {
			_ = st.DeleteMemory(id)
		}
		for _, m := range toSave {
			_ = st.SaveMemory(m)
		}
	}
	if len(res.Added)+len(res.Updated)+len(res.Deleted) > 0 {
		s.changed()
	}
	return res
}

// addAutoMemories stores model-distilled candidates as automatic memories,
// skipping duplicates and respecting the library cap.
func (s *Service) addAutoMemories(cands []string) []model.Memory {
	ops := make([]memoryOp, 0, len(cands))
	for _, c := range cands {
		ops = append(ops, memoryOp{Op: "add", Content: c})
	}
	return s.applyMemoryOps(ops).Added
}

// setMemoryNotice publishes the memory changes just applied so the inline
// status line can briefly show "已记住 N 条 / 已更新 N 条 / 已忘掉 N 条".
func (s *Service) setMemoryNotice(added, updated, deleted int) {
	if added <= 0 && updated <= 0 && deleted <= 0 {
		return
	}
	s.mu.Lock()
	s.memRemembered = added
	s.memUpdated = updated
	s.memForgotten = deleted
	s.memRememberedAt = time.Now()
	s.memNoticeSession = s.current
	s.memRememberedSeq++
	seq := s.memRememberedSeq
	s.mu.Unlock()
	s.changed()
	time.AfterFunc(memoryRememberedTTL, func() {
		s.mu.Lock()
		if s.memRememberedSeq == seq {
			s.memRemembered = 0
			s.memUpdated = 0
			s.memForgotten = 0
			s.memRememberedAt = time.Time{}
			s.memNoticeSession = ""
			s.mu.Unlock()
			s.changed()
			return
		}
		s.mu.Unlock()
	})
}

// setMemoryRemembered is kept for existing call sites/tests.
func (s *Service) setMemoryRemembered(n int) { s.setMemoryNotice(n, 0, 0) }
