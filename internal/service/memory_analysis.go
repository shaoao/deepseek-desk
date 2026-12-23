package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"deepmac/internal/model"
	"deepmac/internal/transport"
)

const (
	memoryAnalysisTimeout   = 45 * time.Second
	memoryAnalysisMaxNew    = 3
	memoryAnalysisPromptLen = 40
	memoryAnalysisUserLen   = 700
	memoryAnalysisAssistLen = 500
	memoryAnalysisOutRunes  = 320
)

// truncateRunes cuts s to at most n runes, adding an ellipsis when cut.
func truncateRunes(s string, n int) string {
	s = strings.TrimSpace(s)
	if n <= 0 || utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

// buildMemoryAnalysisPrompt builds the compact background prompt used to
// distill durable user facts from one completed exchange. It is kept short on
// purpose: only the newest memories, a truncated user message and a truncated
// answer are sent, so each analysis costs very few tokens.
func buildMemoryAnalysisPrompt(existing []string, userText, assistText string) string {
	var b strings.Builder
	b.WriteString("你是一个后台记忆整理器。请从下面这轮对话中，提炼值得长期记住的、关于用户的稳定信息（偏好、背景、身份、长期要求、常用工具或技术栈等）。\n")
	b.WriteString("规则：\n")
	b.WriteString("1. 只输出以后对话仍有用的事实，每条一句话、简洁明确，不超过 40 字。\n")
	b.WriteString("2. 忽略一次性的问题、临时任务、助手回答的内容和闲聊。\n")
	b.WriteString("3. 不要重复已有记忆；与已有记忆含义相同或包含的内容一律不要输出。\n")
	b.WriteString("4. 最多输出 3 条；没有值得记住的新信息就输出 []。\n")
	b.WriteString("5. 只输出一个 JSON 字符串数组，不要解释，不要 Markdown 代码块。\n\n")
	if len(existing) > 0 {
		b.WriteString("已有记忆：\n")
		for _, m := range existing {
			b.WriteString("- ")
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

// parseMemoryAnalysis parses the model's reply into candidate memory strings.
// It accepts a JSON array of strings or objects, and falls back to one item
// per line for models that ignore the format request.
func parseMemoryAnalysis(raw string) []string {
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
			var arr []string
			if err := json.Unmarshal([]byte(body), &arr); err == nil {
				return cleanMemoryCandidates(arr)
			}
			var objs []struct {
				Content string `json:"content"`
				Text    string `json:"text"`
				Memory  string `json:"memory"`
			}
			if err := json.Unmarshal([]byte(body), &objs); err == nil {
				out := make([]string, 0, len(objs))
				for _, o := range objs {
					switch {
					case o.Content != "":
						out = append(out, o.Content)
					case o.Text != "":
						out = append(out, o.Text)
					default:
						out = append(out, o.Memory)
					}
				}
				return cleanMemoryCandidates(out)
			}
		}
	}
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		t = strings.TrimLeft(t, "-*•· ")
		t = strings.TrimLeft(t, "0123456789.、) ")
		t = strings.Trim(t, "\"'“”‘’` ")
		for _, p := range []string{"记忆：", "记忆:", "新记忆：", "新记忆:"} {
			t = strings.TrimSpace(strings.TrimPrefix(t, p))
		}
		if t != "" && t != "[]" && t != "无" {
			lines = append(lines, t)
		}
	}
	return cleanMemoryCandidates(lines)
}

// cleanMemoryCandidates validates and dedupes parsed candidates.
func cleanMemoryCandidates(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, raw := range in {
		c := model.TrimMemoryContent(raw)
		if c == "" {
			continue
		}
		k := memoryKey(c)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, c)
		if len(out) >= memoryAnalysisMaxNew {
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
	for i, m := range s.memories {
		if i >= memoryAnalysisPromptLen {
			break
		}
		if c := strings.TrimSpace(m.Content); c != "" {
			existing = append(existing, c)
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
		cands := parseMemoryAnalysis(reply.String())
		if len(cands) == 0 {
			return
		}
		s.addAutoMemories(cands)
	}()
}

// addAutoMemories stores model-distilled candidates as automatic memories,
// skipping duplicates and respecting the library cap.
func (s *Service) addAutoMemories(cands []string) []model.Memory {
	if len(cands) == 0 {
		return nil
	}
	s.mu.Lock()
	if !s.settings.MemoryEnabled {
		s.mu.Unlock()
		return nil
	}
	var added []model.Memory
	now := model.NowMillis()
	for _, c := range cands {
		if len(s.memories) >= model.MemoryMaxItems || len(added) >= memoryAnalysisMaxNew {
			break
		}
		content := model.TrimMemoryContent(c)
		if content == "" || s.memoryDuplicateLocked(content, "") {
			continue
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
		added = append(added, m)
	}
	st := s.st
	s.mu.Unlock()
	if st != nil {
		for _, m := range added {
			_ = st.SaveMemory(m)
		}
	}
	if len(added) > 0 {
		s.changed()
	}
	return added
}
