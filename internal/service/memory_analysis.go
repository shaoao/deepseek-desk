package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"deepmac/internal/model"
	"deepmac/internal/transport"
)

const (
	memoryAnalysisTimeout   = 45 * time.Second
	memoryAnalysisMaxNew    = 3
	memoryAnalysisMaxOps    = 8
	memoryAnalysisPromptLen = 40
	memoryAnalysisUserLen   = 700
	memoryAnalysisAssistLen = 500
	memoryAnalysisOutRunes  = 320
	// memoryRememberedTTL is how long the inline status line shows
	// "已记住 N 条" before returning to its normal wording.
	memoryRememberedTTL = 3 * time.Second
	// memoryAutoMaxRunes keeps automatically distilled memories short and
	// plain; anything longer is usually pasted code or logs, not a fact.
	memoryAutoMaxRunes = 80
)

// memoryOp is one edit the background memory model asks for. Op is "add",
// "update" or "delete"; Target references an existing memory by text or
// 1-based index; Content carries the new text for add/update.
type memoryOp struct {
	Op      string
	Content string
	Target  string
}

// truncateRunes cuts s to at most n runes, adding an ellipsis when cut.
func truncateRunes(s string, n int) string {
	s = strings.TrimSpace(s)
	if n <= 0 || utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

// buildMemoryAnalysisPrompt builds the compact background prompt used to
// maintain the memory library after one completed exchange. It asks the model
// for explicit add/update/delete operations so a cancellation really removes
// the old memory instead of piling up a "user cancelled…" entry.
func buildMemoryAnalysisPrompt(existing []string, userText, assistText string) string {
	var b strings.Builder
	b.WriteString("你是一个后台长期记忆整理器，负责谨慎维护用户的长期记忆库：只保存以后对话仍然有用的稳定信息，并正确处理用户的更正、否定和取消。\n")
	b.WriteString("请阅读已有记忆和本轮对话，输出一个 JSON 操作数组。\n\n")
	b.WriteString("可以记住（仅限长期稳定信息）：\n")
	b.WriteString("- 用户明确表达的身份、职业、所在地、背景、长期目标；\n")
	b.WriteString("- 长期偏好：喜欢或讨厌的事物、沟通风格、语言、称呼；\n")
	b.WriteString("- 长期有效的使用要求（例如“以后回答都先给结论”）；\n")
	b.WriteString("- 常用的工具、技术栈、工作习惯。\n\n")
	b.WriteString("绝对不要记住：\n")
	b.WriteString("- 一次性的任务、临时问题、闲聊、助手回答的内容；\n")
	b.WriteString("- 只针对当前这一轮或当前任务的临时格式要求（例如“这次用表格”“回答短一点”“翻译这段”“总结一下”）；\n")
	b.WriteString("- 猜测或不确定的推断；\n")
	b.WriteString("- 取消、否定、撤回本身。例如用户说“取消”“算了，别记了”“不用记住这个”，绝不能生成“用户已取消…”这类记忆。\n\n")
	b.WriteString("操作规则：\n")
	b.WriteString("1. 新信息用 {\"op\":\"add\",\"content\":\"...\"}，每条一句话、简短明确，不超过 40 字；本轮最多 add 3 条，没有值得记住的就不要 add。\n")
	b.WriteString("2. 与已有记忆重复、含义相同或已被包含的信息不要再 add。\n")
	b.WriteString("3. 用户更正或推翻已有记忆时，用 {\"op\":\"update\",\"target\":\"已有记忆原文或编号\",\"content\":\"更正后的内容\"}，不要新增一条与原记忆冲突的内容。\n")
	b.WriteString("4. 用户取消、撤回或否定已有记忆时，用 {\"op\":\"delete\",\"target\":\"已有记忆原文或编号\"} 真正删除它，绝不要把取消这件事本身记成新记忆。target 可写已有记忆编号（如 \"2\"）或原文关键词。\n")
	b.WriteString("5. 已有记忆编号从 1 开始；只能引用下面列出的已有记忆。\n")
	b.WriteString("6. 只输出 JSON 数组，不要解释，不要 Markdown 代码块。没有操作就输出 []。\n\n")
	b.WriteString("输出示例：\n")
	b.WriteString("[{\"op\":\"add\",\"content\":\"喜欢喝美式咖啡，不加糖\"}]\n")
	b.WriteString("[{\"op\":\"delete\",\"target\":\"喜欢喝美式咖啡，不加糖\"}]\n")
	b.WriteString("[{\"op\":\"update\",\"target\":\"常用 VS Code\",\"content\":\"常用 GoLand 写 Go\"}]\n\n")
	if len(existing) > 0 {
		b.WriteString("已有记忆：\n")
		for i, m := range existing {
			b.WriteString(strconv.Itoa(i + 1))
			b.WriteString(". ")
			b.WriteString(truncateRunes(m, 70))
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}
	b.WriteString("本轮用户消息：\n")
	b.WriteString(truncateRunes(userText, memoryAnalysisUserLen))
	b.WriteString("\n\n本轮助手回答（节选）：\n")
	b.WriteString(truncateRunes(assistText, memoryAnalysisAssistLen))
	return b.String()
}

// rawMemoryOp mirrors the JSON object form accepted from the model.
type rawMemoryOp struct {
	Op      string `json:"op"`
	Action  string `json:"action"`
	Type    string `json:"type"`
	Content string `json:"content"`
	Text    string `json:"text"`
	Memory  string `json:"memory"`
	New     string `json:"new"`
	Target  string `json:"target"`
	Old     string `json:"old"`
	Query   string `json:"query"`
	Keyword string `json:"keyword"`
}

// parseMemoryAnalysis parses the model's reply into memory operations. It
// accepts a JSON array of strings (treated as adds) or objects, and falls
// back to one operation per line for models that ignore the format request.
func parseMemoryAnalysis(raw string) []memoryOp {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	if strings.HasPrefix(s, "```") {
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			s = s[i+1:]
		}
		s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "```"))
	}
	if i := strings.IndexByte(s, '['); i >= 0 {
		if j := strings.LastIndexByte(s, ']'); j > i {
			body := s[i : j+1]
			var items []json.RawMessage
			if err := json.Unmarshal([]byte(body), &items); err == nil {
				ops := make([]memoryOp, 0, len(items))
				for _, item := range items {
					var str string
					if err := json.Unmarshal(item, &str); err == nil {
						ops = append(ops, memoryOp{Op: "add", Content: str})
						continue
					}
					var o rawMemoryOp
					if err := json.Unmarshal(item, &o); err != nil {
						continue
					}
					content := firstNonEmpty(o.Content, o.Text, o.Memory, o.New)
					target := firstNonEmpty(o.Target, o.Old, o.Query, o.Keyword)
					op := firstNonEmpty(o.Op, o.Action, o.Type)
					ops = append(ops, memoryOp{Op: op, Content: content, Target: target})
				}
				return cleanMemoryOps(ops)
			}
		}
	}
	var ops []memoryOp
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		t = strings.TrimLeft(t, "-*•· ")
		t = strings.TrimLeft(t, "0123456789.、) ")
		t = strings.Trim(t, "\"'“”‘’` ")
		if t == "" || t == "[]" || t == "无" {
			continue
		}
		low := strings.ToLower(t)
		rest := ""
		hasColon := false
		if k := strings.IndexAny(t, ":："); k >= 0 {
			_, size := utf8.DecodeRuneInString(t[k:])
			rest = strings.TrimSpace(t[k+size:])
			hasColon = true
		}
		switch {
		case strings.HasPrefix(low, "delete:") || strings.HasPrefix(low, "delete：") ||
			strings.HasPrefix(t, "删除:") || strings.HasPrefix(t, "删除：") ||
			strings.HasPrefix(t, "忘记:") || strings.HasPrefix(t, "忘记："):
			if hasColon && rest != "" {
				ops = append(ops, memoryOp{Op: "delete", Target: rest})
			}
		case strings.HasPrefix(low, "update:") || strings.HasPrefix(low, "update：") ||
			strings.HasPrefix(t, "更新:") || strings.HasPrefix(t, "更新："):
			if hasColon {
				parts := memoryArrowRe.Split(rest, 2)
				if len(parts) == 2 {
					ops = append(ops, memoryOp{Op: "update", Target: parts[0], Content: parts[1]})
				}
			}
		default:
			for _, p := range []string{"记忆：", "记忆:", "新记忆：", "新记忆:", "add:", "add："} {
				if strings.HasPrefix(strings.ToLower(t), p) {
					t = strings.TrimSpace(t[len(p):])
					break
				}
			}
			if t != "" {
				ops = append(ops, memoryOp{Op: "add", Content: t})
			}
		}
	}
	return cleanMemoryOps(ops)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

// normalizeMemoryOp maps synonyms from the model onto add/update/delete.
func normalizeMemoryOp(op, content, target string) string {
	switch strings.ToLower(strings.TrimSpace(op)) {
	case "add", "new", "create", "remember", "insert", "新增", "添加", "记住":
		return "add"
	case "update", "replace", "edit", "modify", "change", "更新", "修改", "替换":
		return "update"
	case "delete", "remove", "forget", "drop", "cancel", "删除", "删掉", "移除", "取消", "忘记":
		return "delete"
	case "":
		if strings.TrimSpace(content) == "" && strings.TrimSpace(target) != "" {
			return "delete"
		}
		return "add"
	}
	return ""
}

var (
	memoryArrowRe = regexp.MustCompile(`\s*(?:->|=>|→)\s*`)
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

// cleanMemoryOps validates and dedupes parsed operations.
func cleanMemoryOps(in []memoryOp) []memoryOp {
	out := make([]memoryOp, 0, len(in))
	seenAdd := map[string]bool{}
	seenDel := map[string]bool{}
	adds := 0
	for _, raw := range in {
		op := normalizeMemoryOp(raw.Op, raw.Content, raw.Target)
		if op == "" {
			continue
		}
		target := strings.TrimSpace(raw.Target)
		switch op {
		case "add":
			content, ok := validMemoryContent(raw.Content)
			if !ok {
				continue
			}
			k := memoryKey(content)
			if seenAdd[k] || adds >= memoryAnalysisMaxNew {
				continue
			}
			seenAdd[k] = true
			adds++
			out = append(out, memoryOp{Op: "add", Content: content})
		case "update":
			content, ok := validMemoryContent(raw.Content)
			if !ok || target == "" {
				continue
			}
			out = append(out, memoryOp{Op: "update", Target: target, Content: content})
		case "delete":
			if target == "" {
				continue
			}
			k := memoryKey(target)
			if seenDel[k] {
				continue
			}
			seenDel[k] = true
			out = append(out, memoryOp{Op: "delete", Target: target})
		}
		if len(out) >= memoryAnalysisMaxOps {
			break
		}
	}
	return out
}

// maybeAnalyzeMemories distills durable facts from a finished exchange with a
// background completion in a hidden temporary session. The session is created
// on the server, kept out of the visible session list, and deleted as soon as
// the analysis ends. It never blocks the conversation and never runs twice at
// once.
func (s *Service) maybeAnalyzeMemories(userText, assistText string) {
	userText = strings.TrimSpace(userText)
	assistText = strings.TrimSpace(assistText)
	if utf8.RuneCountInString(userText) < 2 || assistText == "" {
		return
	}
	s.mu.Lock()
	if !s.settings.MemoryEnabled || !s.settings.MemoryAuto || s.memAnalyzing || s.tr == nil {
		s.mu.Unlock()
		return
	}
	if s.auth.Status == model.AuthUnauthenticated {
		s.mu.Unlock()
		return
	}
	existing := make([]string, 0, memoryAnalysisPromptLen)
	existingIDs := make([]string, 0, memoryAnalysisPromptLen)
	for i, m := range s.memories {
		if i >= memoryAnalysisPromptLen {
			break
		}
		if c := strings.TrimSpace(m.Content); c != "" {
			existing = append(existing, c)
			existingIDs = append(existingIDs, m.ID)
		}
	}
	tr := s.tr
	ctx, cancel := context.WithTimeout(context.Background(), memoryAnalysisTimeout)
	s.memAnalyzing = true
	s.memCancel = cancel
	s.mu.Unlock()
	s.changed()

	go func() {
		defer func() {
			cancel()
			s.mu.Lock()
			s.memAnalyzing = false
			s.memCancel = nil
			s.mu.Unlock()
			s.changed()
		}()

		sess, err := tr.CreateSession(ctx)
		if err != nil || sess.ID == "" {
			return
		}
		s.mu.Lock()
		// Never hide (or later delete) a session the user can already see;
		// a real server always hands out a fresh id here.
		if s.hasSessionLocked(sess.ID) || sess.ID == s.current {
			s.mu.Unlock()
			return
		}
		if s.hiddenSessions == nil {
			s.hiddenSessions = map[string]bool{}
		}
		s.hiddenSessions[sess.ID] = true
		s.mu.Unlock()
		// Always remove the temporary conversation, even if the analysis
		// failed or timed out, so the user's session list stays clean.
		defer func() {
			dctx, dcancel := context.WithTimeout(context.Background(), 12*time.Second)
			_ = tr.DeleteSession(dctx, sess.ID)
			dcancel()
			s.mu.Lock()
			delete(s.hiddenSessions, sess.ID)
			s.mu.Unlock()
		}()

		prompt := buildMemoryAnalysisPrompt(existing, userText, assistText)
		stream, err := tr.Complete(ctx, transport.CompletionRequest{
			SessionID: sess.ID,
			Prompt:    prompt,
			Thinking:  false,
			Search:    false,
		})
		if err != nil {
			return
		}
		defer stream.Close()

		var reply strings.Builder
		events := stream.Events()
		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-events:
				if !ok {
					goto done
				}
				switch ev.Kind {
				case transport.EvMeta:
					var snap strings.Builder
					for _, f := range ev.Fragments {
						if f.Type == model.FragResponse || f.Type == model.FragTemplate || f.Type == "" {
							snap.WriteString(f.Content)
						}
					}
					if snap.Len() > 0 {
						reply.Reset()
						reply.WriteString(snap.String())
					}
				case transport.EvFrag:
					if ev.FragTyp != "" && ev.FragTyp != model.FragResponse && ev.FragTyp != model.FragTemplate {
						continue
					}
					if ev.Op == "append" {
						reply.WriteString(ev.Text)
					} else {
						reply.Reset()
						reply.WriteString(ev.Text)
					}
				case transport.EvError:
					return
				case transport.EvClose, transport.EvEnd:
					goto done
				}
			}
		}
	done:
		ops := resolveMemoryTargets(parseMemoryAnalysis(reply.String()), existingIDs)
		if len(ops) == 0 {
			return
		}
		res := s.applyMemoryOps(ops)
		if n := len(res.Added); n > 0 {
			s.setMemoryRemembered(n)
		}
	}()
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
// keyword overlap. Must be called with s.mu held.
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
	key := memoryKey(t)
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
			idx := s.matchMemoryLocked(op.Target)
			if idx < 0 {
				continue
			}
			m := s.memories[idx]
			s.memories = append(s.memories[:idx], s.memories[idx+1:]...)
			res.Deleted = append(res.Deleted, m)
			toDelete = append(toDelete, m.ID)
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
			if s.memoryDuplicateLocked(content, id) || s.memories[idx].Content == content {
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

// setMemoryRemembered publishes how many memories were just stored; the
// inline status line shows "已记住 N 条" for memoryRememberedTTL and then
// returns to its normal wording.
func (s *Service) setMemoryRemembered(n int) {
	if n <= 0 {
		return
	}
	s.mu.Lock()
	s.memRemembered = n
	s.memRememberedAt = time.Now()
	s.memRememberedSeq++
	seq := s.memRememberedSeq
	s.mu.Unlock()
	s.changed()
	time.AfterFunc(memoryRememberedTTL, func() {
		s.mu.Lock()
		if s.memRememberedSeq == seq && s.memRemembered == n {
			s.memRemembered = 0
			s.memRememberedAt = time.Time{}
			s.mu.Unlock()
			s.changed()
			return
		}
		s.mu.Unlock()
	})
}
