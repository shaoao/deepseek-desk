package service

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"deepmac/internal/model"
)

var trailingCommaRe = regexp.MustCompile(`,(\s*[}\]])`)

// memoryOpsTaskBlockLocked returns the hidden memory maintenance instruction to
// append after the user's text. It is only injected when long-term memory is on.
// With auto off the model only acts on explicit remember/update/forget requests.
// Must be called with s.mu held.
func (s *Service) memoryOpsTaskBlockLocked() string {
	if !s.settings.MemoryEnabled {
		return ""
	}
	return model.MemoryOpsTaskBlock(s.settings.MemoryAuto)
}

// parseAssistantMemoryOps reads the memory ops payload the main model appended
// to the end of its answer. It is deliberately tolerant of common JSON shapes
// (ops array, operations array, add/update/delete maps, single op object),
// while still requiring valid JSON.
func parseAssistantMemoryOps(raw string) []memoryOp {
	payload, ok := model.ExtractMemoryOpsPayload(raw)
	if !ok {
		return nil
	}
	payload = cleanJSONPayload(payload)
	if payload == "" {
		return nil
	}
	var root any
	dec := json.NewDecoder(strings.NewReader(payload))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		// Best effort: trim prose around the outermost JSON object/array and
		// tolerate a trailing comma left by a model.
		j := outermostJSON(payload)
		if j == "" {
			return nil
		}
		j = trailingCommaRe.ReplaceAllString(j, "$1")
		if err := json.Unmarshal([]byte(j), &root); err != nil {
			return nil
		}
	}
	ops := decodeMemoryOpsRoot(root)
	if len(ops) > memoryAnalysisMaxOps {
		ops = ops[:memoryAnalysisMaxOps]
	}
	return normalizeMemoryOps(ops)
}

func cleanJSONPayload(p string) string {
	p = strings.TrimSpace(p)
	// Strip a fenced block inside the markers if the model added one.
	if strings.HasPrefix(p, "```") {
		if nl := strings.IndexByte(p, '\n'); nl >= 0 {
			p = p[nl+1:]
		} else {
			p = strings.TrimPrefix(p, "```")
		}
	}
	p = strings.TrimSpace(p)
	if strings.HasSuffix(p, "```") {
		p = strings.TrimSpace(p[:len(p)-3])
	}
	return strings.TrimSpace(p)
}

func outermostJSON(p string) string {
	i := strings.IndexAny(p, "{[")
	if i < 0 {
		return ""
	}
	open := p[i]
	closeCh := byte('}')
	if open == '[' {
		closeCh = ']'
	}
	j := strings.LastIndexByte(p, closeCh)
	if j <= i {
		return ""
	}
	return strings.TrimSpace(p[i : j+1])
}

func decodeMemoryOpsRoot(root any) []memoryOp {
	switch v := root.(type) {
	case []any:
		var out []memoryOp
		for _, item := range v {
			out = append(out, decodeMemoryOpsValue(item, "")...)
		}
		return out
	case map[string]any:
		// A single op object: {"op":"add","content":"..."}.
		if opNameFold(v, "op", "action", "type", "kind") != "" {
			return decodeMemoryOpsValue(v, "")
		}
		var out []memoryOp
		// Canonical shape: {"ops":[...]}; accept common aliases.
		for _, key := range []string{"ops", "operations", "actions", "memory_ops", "updates"} {
			if raw, ok := getFold(v, key); ok {
				switch list := raw.(type) {
				case []any:
					for _, item := range list {
						out = append(out, decodeMemoryOpsValue(item, "")...)
					}
				case map[string]any:
					for k, item := range list {
						// e.g. {"ops":{"delete":"..."}} is unusual; treat k as op name.
						out = append(out, decodeMemoryOpsValue(item, k)...)
					}
				}
			}
		}
		// Shorthand groups: {"add":[...], "update":[...], "delete":[...]}.
		for _, section := range []string{"add", "delete", "remove", "forget", "update"} {
			raw, ok := getFold(v, section)
			if !ok {
				continue
			}
			out = append(out, decodeMemorySection(section, raw)...)
		}
		return out
	}
	return nil
}

func decodeMemorySection(section string, raw any) []memoryOp {
	op := normalizeMemoryOpName(section)
	switch v := raw.(type) {
	case string:
		if op == "delete" || op == "update" {
			return []memoryOp{{Op: op, Target: strings.TrimSpace(v)}}
		}
		return []memoryOp{{Op: op, Content: strings.TrimSpace(v)}}
	case []any:
		var out []memoryOp
		for _, item := range v {
			out = append(out, decodeMemoryOpsValue(item, section)...)
		}
		return out
	case map[string]any:
		// Update can be an object mapping old text to new text.
		if op == "update" {
			keys := make([]string, 0, len(v))
			for k := range v {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			var out []memoryOp
			for _, k := range keys {
				if s, ok := v[k].(string); ok {
					out = append(out, memoryOp{Op: "update", Target: k, Content: s})
				} else {
					out = append(out, decodeMemoryOpsValue(v[k], "update")...)
				}
			}
			return out
		}
		return decodeMemoryOpsValue(v, section)
	}
	return nil
}

func decodeMemoryOpsValue(v any, forced string) []memoryOp {
	switch item := v.(type) {
	case string:
		s := strings.TrimSpace(item)
		if s == "" {
			return nil
		}
		if forced == "" {
			// "add: xxx" / "delete: xxx" line style.
			if idx := strings.IndexAny(s, ":："); idx > 0 {
				head := normalizeMemoryOpName(s[:idx])
				if head != "" {
					return []memoryOp{{Op: head, Content: strings.TrimSpace(s[idx+1:])}}
				}
			}
			return nil
		}
		if forced == "delete" {
			return []memoryOp{{Op: "delete", Target: s}}
		}
		return []memoryOp{{Op: forced, Content: s}}
	case map[string]any:
		op := normalizeMemoryOpName(opNameFold(item, "op", "action", "type", "kind"))
		if op == "" {
			op = normalizeMemoryOpName(forced)
		}
		content := firstStringFold(item, "content", "text", "value", "memory", "fact", "info", "new", "new_content")
		target := firstStringFold(item, "target", "old", "old_content", "match", "id", "name", "key", "keyword", "query")
		if op == "" {
			// Single-key object like {"add":"..."} or {"delete":"..."}.
			for _, k := range []string{"add", "update", "replace", "delete", "remove", "forget"} {
				if inner, ok := getFold(item, k); ok {
					return decodeMemorySection(k, inner)
				}
			}
		}
		if op == "" {
			return nil
		}
		op = normalizeMemoryOpName(op)
		if op == "add" {
			return []memoryOp{{Op: "add", Content: content}}
		}
		if op == "update" {
			if target == "" {
				target = firstStringFold(item, "from", "source")
			}
			if content == "" {
				content = firstStringFold(item, "content", "text", "value", "memory", "new", "new_content")
			}
			return []memoryOp{{Op: "update", Target: target, Content: content}}
		}
		if op == "delete" {
			if target == "" {
				target = content
			}
			return []memoryOp{{Op: "delete", Target: target}}
		}
	}
	return nil
}

func normalizeMemoryOpName(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "add", "create", "remember", "store", "insert", "new", "save":
		return "add"
	case "update", "replace", "modify", "change", "edit", "correct", "set":
		return "update"
	case "delete", "remove", "forget", "drop", "erase", "clear", "del":
		return "delete"
	}
	return ""
}

func getFold(m map[string]any, key string) (any, bool) {
	for k, v := range m {
		if strings.EqualFold(k, key) {
			return v, true
		}
	}
	return nil, false
}

func opNameFold(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := getFold(m, k); ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return s
			}
		}
	}
	return ""
}

func firstStringFold(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := getFold(m, k); ok {
			switch x := v.(type) {
			case string:
				if s := strings.TrimSpace(x); s != "" {
					return s
				}
			case json.Number:
				return x.String()
			}
		}
	}
	return ""
}

// normalizeMemoryOps trims, dedupes and filters raw model operations before
// they touch the library.
func normalizeMemoryOps(ops []memoryOp) []memoryOp {
	out := make([]memoryOp, 0, len(ops))
	seen := map[string]bool{}
	for _, op := range ops {
		op.Op = normalizeMemoryOpName(op.Op)
		op.Content = cleanModelMemoryText(op.Content)
		op.Target = cleanModelMemoryTarget(op.Target)
		if op.Op == "" {
			continue
		}
		if op.Op == "delete" && op.Target == "" && op.Content != "" {
			op.Target = op.Content
			op.Content = ""
		}
		if op.Op == "add" && op.Content == "" {
			continue
		}
		if op.Op == "update" && (op.Content == "" || op.Target == "" && op.Content == "") {
			continue
		}
		key := op.Op + "\x00" + op.Target + "\x00" + op.Content
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, op)
		if len(out) >= memoryAnalysisMaxOps {
			break
		}
	}
	return out
}

func cleanModelMemoryText(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "`\"“”")
	s = strings.TrimLeft(s, "-–—*•· ")
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimSpace(s)
}

func cleanModelMemoryTarget(s string) string {
	s = strings.TrimSpace(s)
	if s == "*" {
		return s
	}
	s = strings.Trim(s, "`\"“”「」『』《》")
	s = strings.TrimLeft(s, "-–—•· ")
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimSpace(s)
}

// memoryTargetIsAll reports whether target asks to remove every memory.
func memoryTargetIsAll(target string) bool {
	t := strings.ToLower(strings.TrimSpace(target))
	switch t {
	case "*", "all", "everything", "全部", "所有", "全部记忆", "所有记忆", "清空全部记忆", "清空所有记忆", "所有记忆都删掉", "我的记忆", "记忆都删掉", "一切记忆", "全部记忆都删掉":
		return true
	}
	if strings.Contains(t, "记忆") {
		for _, all := range []string{"所有", "全部", "一切", "都删", "清空", "都忘"} {
			if strings.Contains(t, all) {
				return true
			}
		}
	}
	return false
}

// memoryTargetKey normalizes a natural-language target such as
// "关于新疆的记忆" into a keyword for lexical matching.
func memoryTargetKey(target string) string {
	t := strings.TrimSpace(target)
	t = strings.Trim(t, "「」『』《》\"“”‘’`")
	if t == "" {
		return ""
	}
	prefixes := []string{"关于", "有关", "所有", "全部", "那些", "删掉", "删除", "忘掉", "忘记", "别记", "不要记"}
	suffixes := []string{"的记忆", "记忆", "这条", "那条", "这一条", "那一条", "这件事", "的内容", "的信息", "的记录"}
	for changed := true; changed; {
		changed = false
		for _, p := range prefixes {
			if strings.HasPrefix(t, p) && utf8.RuneCountInString(strings.TrimPrefix(t, p)) >= 2 {
				t = strings.TrimSpace(strings.TrimPrefix(t, p))
				changed = true
			}
		}
		for _, sf := range suffixes {
			if strings.HasSuffix(t, sf) && utf8.RuneCountInString(strings.TrimSuffix(t, sf)) >= 2 {
				t = strings.TrimSpace(strings.TrimSuffix(t, sf))
				changed = true
			}
		}
	}
	return memoryKey(t)
}

// memoryBigrams returns character bigrams for fuzzy matching Chinese/English
// short facts; single-rune strings fall back to the rune itself.
func memoryBigrams(s string) map[string]bool {
	r := []rune(strings.ToLower(strings.TrimSpace(s)))
	out := map[string]bool{}
	if len(r) == 0 {
		return out
	}
	if len(r) == 1 {
		out[string(r)] = true
		return out
	}
	for i := 0; i+1 < len(r); i++ {
		out[string(r[i:i+2])] = true
	}
	return out
}

func memorySimilarity(a, b string) float64 {
	ba, bb := memoryBigrams(a), memoryBigrams(b)
	if len(ba) == 0 || len(bb) == 0 {
		return 0
	}
	inter := 0
	for g := range ba {
		if bb[g] {
			inter++
		}
	}
	return float64(2*inter) / float64(len(ba)+len(bb))
}

// deleteMemoryMatchesLocked resolves a model delete target to every matching
// memory. It supports "*" (all), ids, 1-based indexes, exact/substring text and
// a fuzzy bigram fallback for paraphrased targets. Must hold s.mu.
func (s *Service) deleteMemoryMatchesLocked(target string) []int {
	t := strings.TrimSpace(target)
	if t == "" || len(s.memories) == 0 {
		return nil
	}
	if memoryTargetIsAll(t) {
		out := make([]int, len(s.memories))
		for i := range s.memories {
			out[i] = i
		}
		return out
	}
	for i, m := range s.memories {
		if m.ID == t {
			return []int{i}
		}
	}
	if n, ok := memoryTargetIndex(t); ok && n >= 1 && n <= len(s.memories) {
		return []int{n - 1}
	}
	key := memoryTargetKey(t)
	if key == "" {
		key = memoryKey(t)
	}
	if key == "" {
		return nil
	}
	var hits []int
	for i, m := range s.memories {
		other := memoryKey(m.Content)
		if other == "" {
			continue
		}
		if other == key || strings.Contains(other, key) {
			hits = append(hits, i)
			continue
		}
		if utf8.RuneCountInString(other) >= 2 && strings.Contains(key, other) {
			hits = append(hits, i)
		}
	}
	if len(hits) > 0 {
		return hits
	}
	// Paraphrased target: keep only strong matches, best first, to avoid
	// wiping unrelated memories on a loose phrase.
	type scored struct {
		idx   int
		score float64
	}
	var cands []scored
	for i, m := range s.memories {
		if score := memorySimilarity(t, m.Content); score >= 0.45 {
			cands = append(cands, scored{idx: i, score: score})
		}
	}
	if len(cands) == 0 {
		return nil
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].score > cands[j].score })
	limit := len(cands)
	if limit > 5 {
		limit = 5
	}
	out := make([]int, 0, limit)
	for _, c := range cands[:limit] {
		out = append(out, c.idx)
	}
	return out
}

// applyAssistantMemoryOps parses and applies the hidden memory block from a
// finished assistant answer, then publishes the brief bottom status line.
func (s *Service) applyAssistantMemoryOps(raw string) memoryApplyResult {
	ops := parseAssistantMemoryOps(raw)
	if len(ops) == 0 {
		return memoryApplyResult{}
	}
	res := s.applyMemoryOps(ops)
	if len(res.Added)+len(res.Updated)+len(res.Deleted) > 0 {
		s.setMemoryNotice(len(res.Added), len(res.Updated), len(res.Deleted))
	}
	return res
}

// stripAssistantMemoryOps removes the hidden memory block from assistant
// fragments before the transcript is cached, while keeping the visible answer.
func stripAssistantMemoryOps(m *model.Message) {
	if m == nil {
		return
	}
	for i := range m.Fragments {
		f := &m.Fragments[i]
		if f.Type != model.FragResponse && f.Type != model.FragTemplate {
			continue
		}
		if !strings.Contains(f.Content, "deepmac:memops") &&
			!strings.Contains(f.Content, model.MemoryOpsTagOpen) &&
			!strings.Contains(f.Content, "```memory") &&
			!strings.Contains(f.Content, "```dm-memory") &&
			!strings.Contains(f.Content, "```memory-ops") &&
			!strings.Contains(f.Content, "```memops") {
			continue
		}
		cleaned := model.StripMemoryOpsBlocks(f.Content)
		f.Content = strings.TrimRight(cleaned, " \t\r\n")
	}
}
