package service

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"deepmac/internal/model"
)

// Local memory distillation.
//
// Earlier builds distilled memories by creating a hidden server-side
// conversation and asking the model for JSON operations. That produced extra
// create/complete/delete traffic on every answered turn, which is exactly the
// automation pattern risk control watches for. Everything below runs locally
// with deterministic rules: split the user's message into clauses, classify
// each clause into a memory slot, rewrite it into a short canonical phrase,
// then reconcile it with the existing library (update a changed slot, drop a
// negated item, skip duplicates, append genuinely new facts).

const (
	// memoryDistillMaxRunes is the target upper bound for one distilled fact.
	memoryDistillMaxRunes = 44
	// memorySimilarityUpdate is the similarity above which two facts in the
	// same non-unique slot are considered the same thing.
	memorySimilarityUpdate = 0.58
)

// Memory slots. "Unique" slots keep exactly one value: a newer value replaces
// the older one instead of piling up conflicting lines.
const (
	slotName     = "name"
	slotLocation = "location"
	slotWork     = "workplace"
	slotJob      = "job"
	slotLanguage = "language"
	slotLike     = "like"
	slotDislike  = "dislike"
	slotHabit    = "habit"
	slotTool     = "tool"
	slotGoal     = "goal"
	slotStyle    = "style"
	slotGeneral  = "general"
)

func isUniqueMemorySlot(slot string) bool {
	switch slot {
	case slotName, slotLocation, slotWork, slotJob, slotLanguage:
		return true
	}
	return false
}

func isSwitchMemorySlot(slot string) bool {
	return slot == slotTool
}

// memFact is one distilled, human-readable fact and the slot it belongs to.
type memFact struct {
	Slot string
	Text string
	// Replace marks a phrasing such as "改用 GoLand" that replaces the
	// previous value of a non-unique slot (tools/editors).
	Replace bool
}

var (
	memorySentenceSplitRe = regexp.MustCompile(`[。！？!?；;\n\r]+`)
	memoryCommaSplitRe    = regexp.MustCompile(`[，,]+`)
	memoryTrailParticleRe = regexp.MustCompile(`[啊呀呢吧哦哈啦嘛呗~～]+$`)
	memoryNoisePrefixRe   = regexp.MustCompile(`^(?:嗯+|啊+|呃+|那个|就是|其实|对了|然后|所以|另外|还有|顺便(?:说|提)?(?:一下)?|说实话|老实说|不瞒你说|我觉得|我发现|我想说|跟你说|告诉你|是这样的|话说)[，,：:、\s]*`)

	// Questions and requests to the assistant are never memories.
	memoryQuestionRe  = regexp.MustCompile(`(?:吗|呢|么|嘛)\s*$|[?？]\s*$|^(?:为什么|怎么|怎样|如何|什么|哪|是否|能不能|可不可以|要不要|有没有|是不是)`)
	memoryAssistAskRe = regexp.MustCompile(`^(?:请(?:你|您|帮我|帮忙)?|帮我|帮忙|麻烦|通过|先|再|给我|替我|可以帮|写(?:一个|一份|个|段)?|生成|翻译|总结|解释|列出|优化|改(?:一下|成)?|修复|分析|推荐|介绍|告诉|教|展示|制作|画|设计|整理|提取|比较|对比|转换|润色|改写|扩写|缩写|续写|检查|审阅|评价|点评)`)

	reLeadSubject   = regexp.MustCompile(`^(?:本人|咱们|咱|我)`)
	reCancelAsk     = regexp.MustCompile(`(?:请|麻烦|你)?(?:帮我|帮忙)?(?:忘掉|忘记|删掉|删除|取消|撤销|撤回|移除|别再?记(?:住|得|下|录)?|不要记(?:住|得|下|录)?|不用记(?:住|得|下|录)?|不必记|不需要记(?:住|录)?|别记录)(.*)$`)
	reCancelPrefix  = regexp.MustCompile(`^(?:忘掉|忘记|删掉|删除|取消|撤销|撤回|移除|别记|不要记|不用记|不必记|不再记|不需要记)`)
	reLangPref      = regexp.MustCompile(`(中文|汉语|英文|英语)`)
	reAskAnswerWord = regexp.MustCompile(`(回答|回复|交流|沟通|输出|表达|说话)`)
	reStyleKeyword  = regexp.MustCompile(`(简洁|简短|详细|结论|表格|列表|分点|段落|口语|正式|幽默|严谨|举例|代码|引用|语气|风格|格式|字数|长度|emoji|表情|先给|不要|别)`)
	reJobWord       = regexp.MustCompile(`(工程师|设计师|老师|医生|学生|律师|产品经理|程序员|开发者|作者|老板|自由职业|运营|会计|摄影师|画家|作家|音乐人|运动员|科研|研究生|博士|硕士|本科|护士|销售|架构师|测试|运维|前端|后端|全栈|算法|数据|研发|公务员|创业者|产品|设计|市场|人事|财务|咨询|顾问|教练|编辑|记者|主播|博主|UP主|上班族)`)
	reAllergy       = regexp.MustCompile(`^对(.{1,20}?)过敏$`)
	reNameIs        = regexp.MustCompile(`^我?的?(?:名字|姓名|全名|英文名|昵称)(?:是|叫)(.{1,16})$`)
	reNameCall      = regexp.MustCompile(`^(?:你|您)?(?:可以|直接|就)?叫我(.{1,16})$`)
	reNameCallPlain = regexp.MustCompile(`^我叫(.{1,8})$`)
	reNameCallBare  = regexp.MustCompile(`^(?:可以|直接|就)?叫(.{1,8})$`)
	reLive          = regexp.MustCompile(`^(?:现在|目前|一直|也|就)?(?:住在|居住在|定居在?|生活在|安家在)(.{1,24})$`)
	reWorkAt        = regexp.MustCompile(`^(?:现在|目前|也)?在(.{1,16}?)(?:工作|生活|上班|读书|上学|念书)$`)
	reFrom          = regexp.MustCompile(`^(?:来自|老家是?|老家在|家乡是?|家乡在)(.{1,16})$`)
	reJobIs         = regexp.MustCompile(`^(?:职业|工作)(?:是|为)(.{1,20})$`)
	reJob           = regexp.MustCompile(`^(?:也|其实|现在|目前|就)?(?:是|当|做|从事|干)(?:一名|一个|位|个)?(.{1,20})$`)
	reDislike       = regexp.MustCompile(`^(?:平时|一般|通常|一直|也|还|真的|确实|个人|很|超|超级|特别|非常|最|比较|极其|完全|一点也?|向来|实在|蛮|挺)?(?:不再喜欢|不再爱|不喜欢|不太喜欢|不爱|讨厌|反感|受不了|厌恶|痛恨|忌口|抗拒)(.+)$`)
	reNoEat         = regexp.MustCompile(`^(?:从来)?(?:不吃|不喝|不碰|不能吃|不能喝|吃不了|喝不了|碰不得|不沾)(.+)$`)
	reStopUse       = regexp.MustCompile(`^(?:现在|以后|已经)?(?:不用|不再用|不再使用|不再写)(.+)$`)
	reLike          = regexp.MustCompile(`^(?:平时|一般|通常|一直|一向|从小|也|还|真的|确实|个人|很|超|超级|特别|非常|挺|蛮|最|比较|极其|十分|太|好)*?(?:喜欢|热爱|偏爱|钟爱|迷上了|痴迷于|爱好是|爱)(.+)$`)
	reSwitch        = regexp.MustCompile(`^(?:改用|换成|改成|换用|以后用|以后改用|现在用|现在改用)(.+)$`)
	reGoal          = regexp.MustCompile(`^(?:我的?)?(?:目标(?:是|为)?|打算|计划|准备|希望|想要|想学|想转|想考|正在学|在学|学的是|正在准备|备考)(.+)$`)
	reStyleReq      = regexp.MustCompile(`^(?:以后|今后|之后|接下来|从现在起|从现在开始|回答时|回答的时候|回复时|回复的时候|每次回答|回答|回复)(.+)$`)
	reHabit         = regexp.MustCompile(`^(每天|每周|每晚|每早|每年|平时|一般|通常|经常|常常|总是|一向|习惯|长期|一直|有时|偶尔|固定)(.+)$`)
	reTool          = regexp.MustCompile(`^(常用|平时用|一般用|通常用|主要用|使用|习惯用|一直用|经常用|用|平时写|主要写|平时在|写|开发|编程)(.+)$`)
	reHave          = regexp.MustCompile(`^(?:养了|养着|有一只|有个|有一个|家里有)(.+)$`)
)

// distillMemoriesLocal turns one user message into memory operations using
// only local rules. It never touches the network and never depends on the
// assistant's reply: facts are stated by the user.
func distillMemoriesLocal(userText string, existing []model.Memory) []memoryOp {
	text := model.StripToneBlocks(userText)
	text = stripMemoryNoiseBlocks(text)
	if strings.TrimSpace(text) == "" {
		return nil
	}
	var ops []memoryOp
	deleted := map[string]bool{}

	// 1. Forget/cancel requests and explicit negations of known items.
	for _, sent := range memorySentenceSplitRe.Split(text, -1) {
		sent = strings.TrimSpace(sent)
		if sent == "" {
			continue
		}
		content := sent
		if em := explicitMemory(sent); em != "" {
			content = em
		}
		for _, clause := range splitMemoryClauses(content) {
			clause = strings.TrimSpace(clause)
			if clause == "" {
				continue
			}
			if handled, dels := memoryCancellationTargets(clause, existing, deleted); handled {
				for _, e := range dels {
					deleted[e.ID] = true
					ops = append(ops, memoryOp{Op: "delete", Target: e.ID})
				}
				continue
			}
			for _, e := range negatedExistingTargets(clause, existing, deleted) {
				deleted[e.ID] = true
				ops = append(ops, memoryOp{Op: "delete", Target: e.ID})
			}
		}
	}

	// 2. Extract facts from each sentence/clause.
	var facts []memFact
	for _, sent := range memorySentenceSplitRe.Split(text, -1) {
		sent = strings.TrimSpace(sent)
		if sent == "" {
			continue
		}
		explicit := false
		content := sent
		if em := explicitMemory(sent); em != "" {
			explicit = true
			content = em
		}
		for _, clause := range splitMemoryClauses(content) {
			if strings.TrimSpace(clause) == "" {
				continue
			}
			facts = append(facts, extractFactsFromClause(clause, explicit)...)
		}
	}

	// 3. Reconcile facts with the library.
	seenAdd := map[string]bool{}
	for _, f := range facts {
		ops = append(ops, mergeFactOps(f, existing, deleted, seenAdd)...)
	}
	if len(ops) > memoryAnalysisMaxOps {
		ops = ops[:memoryAnalysisMaxOps]
	}
	return ops
}

// stripMemoryNoiseBlocks removes fenced code, inline code and bare URLs so
// pasted blocks never turn into memories.
func stripMemoryNoiseBlocks(text string) string {
	var out strings.Builder
	rest := text
	for {
		i := strings.Index(rest, "```")
		if i < 0 {
			out.WriteString(rest)
			break
		}
		out.WriteString(rest[:i])
		j := strings.Index(rest[i+3:], "```")
		if j < 0 {
			break
		}
		rest = rest[i+3+j+3:]
	}
	cleaned := out.String()
	cleaned = memoryInlineCodeRe.ReplaceAllString(cleaned, "")
	cleaned = memoryURLRe.ReplaceAllString(cleaned, "")
	return cleaned
}

var (
	memoryInlineCodeRe = regexp.MustCompile("`[^`]*`")
	memoryURLRe        = regexp.MustCompile(`https?://\S+`)
)

// splitMemoryClauses splits a sentence on commas, but only keeps a comma as a
// boundary when the right-hand side opens a new fact. A trailing qualifier
// such as "，不加糖" stays attached to the fact before it.
func splitMemoryClauses(sentence string) []string {
	parts := memoryCommaSplitRe.Split(sentence, -1)
	if len(parts) <= 1 {
		return parts
	}
	out := []string{strings.TrimSpace(parts[0])}
	for _, p := range parts[1:] {
		t := strings.TrimSpace(p)
		if t == "" {
			continue
		}
		if startsFactClause(t) {
			out = append(out, t)
		} else {
			out[len(out)-1] = out[len(out)-1] + "，" + t
		}
	}
	return out
}

var memoryFactStarters = []string{
	"我", "本人", "咱们", "平时", "一般", "通常", "一直", "现在", "目前", "喜欢", "不喜欢", "不爱", "讨厌",
	"反感", "受不了", "每天", "每周", "每晚", "每早", "常用", "使用", "主要", "住在", "居住在",
	"来自", "老家", "家乡", "在", "是", "做", "从事", "干", "以后", "今后", "之后", "从现在",
	"目标", "打算", "计划", "准备", "希望", "想要", "想学", "想转", "想考", "在学", "学的是",
	"戒掉", "改用", "换成", "改成", "不要", "别", "对", "不吃", "不喝", "不碰", "不能吃",
	"不能喝", "养了", "养着", "有", "习惯", "经常", "总是", "偶尔", "有时", "回答", "回复",
	"也", "还", "其实", "不过", "但是",
}

func startsFactClause(t string) bool {
	for _, p := range memoryFactStarters {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	low := strings.ToLower(t)
	return strings.HasPrefix(low, "i ") || strings.HasPrefix(low, "my ") || strings.HasPrefix(low, "call me") || strings.HasPrefix(low, "remember")
}

// cleanMemoryClause trims chat filler, listing bullets and trailing particles.
func cleanMemoryClause(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimLeft(s, "-*•·> ")
	s = strings.Join(strings.Fields(s), " ")
	for {
		n := memoryNoisePrefixRe.ReplaceAllString(s, "")
		if n == s {
			break
		}
		s = strings.TrimSpace(n)
	}
	s = strings.TrimRight(s, "，,。.；;：:、 ")
	for {
		n := memoryTrailParticleRe.ReplaceAllString(s, "")
		n = strings.TrimRight(n, "，,。.；;：:、 ")
		if n == s {
			break
		}
		s = n
	}
	return strings.TrimSpace(s)
}

// stripLeadingSubject removes a leading "我" (but keeps "我的…" intact so
// patterns such as "我的名字是…" still see it).
func stripLeadingSubject(s string) string {
	for _, p := range []string{"本人", "咱们", "咱", "我"} {
		if !strings.HasPrefix(s, p) {
			continue
		}
		rest := s[len(p):]
		if p == "我" && strings.HasPrefix(rest, "的") {
			return s
		}
		return strings.TrimSpace(rest)
	}
	return s
}

func isMostlyASCII(s string) bool {
	hasASCII := false
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return false
		}
		if r <= unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			hasASCII = true
		}
	}
	return hasASCII
}

// extractFactsFromClause maps one clause to zero or more canonical facts.
func extractFactsFromClause(raw string, explicit bool) []memFact {
	c := cleanMemoryClause(raw)
	if c == "" {
		return nil
	}
	if looksLikeCodeMemory(c) || isMemoryCancellation(c) || looksLikeCancelRequest(c) {
		return nil
	}
	if !explicit {
		if isQuestionClause(c) || isAssistantRequest(c) || isEphemeralMemory(c) {
			return nil
		}
	}
	if utf8.RuneCountInString(c) > 180 {
		return nil
	}
	if isMostlyASCII(c) {
		return extractEnglishFact(c, explicit)
	}
	body := stripLeadingSubject(c)
	if strings.HasPrefix(body, "我的") {
		body = strings.TrimSpace(strings.TrimPrefix(body, "我的"))
	}
	if body == "" {
		return nil
	}
	emit := func(slot, text string) []memFact {
		if text = finalizeMemoryText(text); text == "" {
			return nil
		}
		return []memFact{{Slot: slot, Text: text}}
	}

	// Language of replies is its own unique slot.
	if m := reLangPref.FindStringSubmatch(body); len(m) > 0 && reAskAnswerWord.MatchString(body) {
		lang := "中文"
		if m[1] == "英文" || m[1] == "英语" {
			lang = "英文"
		}
		return emit(slotLanguage, "用"+lang+"回答")
	}
	// Allergy.
	if m := reAllergy.FindStringSubmatch(body); len(m) > 0 {
		return emit(slotDislike, "对"+strings.TrimSpace(m[1])+"过敏")
	}
	// Name / how to address the user.
	if m := reNameIs.FindStringSubmatch(body); len(m) > 0 {
		return emit(slotName, joinFactPhrase("名字是", cleanNameValue(m[1])))
	}
	if m := reNameCall.FindStringSubmatch(body); len(m) > 0 {
		return emit(slotName, joinFactPhrase("叫", cleanNameValue(m[1])))
	}
	if m := reNameCallBare.FindStringSubmatch(body); len(m) > 0 && looksLikeName(m[1]) {
		return emit(slotName, joinFactPhrase("叫", cleanNameValue(m[1])))
	}
	if m := reNameCallPlain.FindStringSubmatch(c); len(m) > 0 && looksLikeName(m[1]) {
		return emit(slotName, joinFactPhrase("叫", cleanNameValue(m[1])))
	}
	// Location.
	if m := reLive.FindStringSubmatch(body); len(m) > 0 {
		return emit(slotLocation, joinFactPhrase("住在", m[1]))
	}
	if m := reWorkAt.FindStringSubmatch(body); len(m) > 0 {
		place := strings.TrimSpace(m[1])
		if !strings.ContainsAny(place, "写了看用学想正干搞做在") {
			return emit(slotWork, joinFactPhrase("在", place)+"工作")
		}
	}
	if m := reFrom.FindStringSubmatch(body); len(m) > 0 {
		return emit(slotLocation, joinFactPhrase("来自", m[1]))
	}
	// Job / identity.
	if m := reJobIs.FindStringSubmatch(body); len(m) > 0 {
		return emit(slotJob, jobMemoryText(m[1]))
	}
	if m := reJob.FindStringSubmatch(body); len(m) > 0 && reJobWord.MatchString(m[1]) {
		return emit(slotJob, jobMemoryText(m[1]))
	}
	// Dislike / things avoided.
	if m := reDislike.FindStringSubmatch(body); len(m) > 0 {
		verb := strings.TrimSpace(m[0][:len(m[0])-len(m[1])])
		return emit(slotDislike, joinFactPhrase(normalizeNegVerb(verb), trimObjectTail(m[1])))
	}
	if m := reNoEat.FindStringSubmatch(body); len(m) > 0 {
		verb := m[0][:len(m[0])-len(m[1])]
		return emit(slotDislike, joinFactPhrase(strings.TrimSpace(verb), trimObjectTail(m[1])))
	}
	if m := reStopUse.FindStringSubmatch(body); len(m) > 0 {
		return emit(slotDislike, joinFactPhrase("不用", trimObjectTail(m[1])))
	}
	// Likes.
	if m := reLike.FindStringSubmatch(body); len(m) > 0 {
		return emit(slotLike, joinFactPhrase("喜欢", trimObjectTail(m[1])))
	}
	// Switching tools replaces the previous tool value.
	if m := reSwitch.FindStringSubmatch(body); len(m) > 0 {
		fs := emit(slotTool, joinFactPhrase("常用", trimObjectTail(m[1])))
		if len(fs) > 0 {
			fs[0].Replace = true
		}
		return fs
	}
	// Goals.
	if m := reGoal.FindStringSubmatch(body); len(m) > 0 {
		verb := body[:len(body)-len(m[1])]
		obj := strings.TrimSpace(m[1])
		switch {
		case strings.HasPrefix(verb, "目标"):
			return emit(slotGoal, joinFactPhrase("目标是", obj))
		case strings.HasPrefix(verb, "在学"), strings.HasPrefix(verb, "正在学"), strings.HasPrefix(verb, "学的是"):
			return emit(slotGoal, joinFactPhrase("在学", obj))
		case strings.HasPrefix(verb, "想学"):
			return emit(slotGoal, joinFactPhrase("想学", obj))
		default:
			return emit(slotGoal, joinFactPhrase(strings.TrimSuffix(strings.TrimSpace(verb), "的"), obj))
		}
	}
	// Answer style preferences.
	if m := reStyleReq.FindStringSubmatch(body); len(m) > 0 && reStyleKeyword.MatchString(m[1]) {
		return emit(slotStyle, normalizeStylePhrase(c))
	}
	// Habits.
	if m := reHabit.FindStringSubmatch(body); len(m) > 0 && !reDislike.MatchString(body) && !reTool.MatchString(body) {
		return emit(slotHabit, joinFactPhrase(strings.TrimSpace(m[1]), strings.TrimSpace(m[2])))
	}
	// Tools / stack.
	if m := reTool.FindStringSubmatch(body); len(m) > 0 {
		verb, obj := m[1], trimObjectTail(m[2])
		if utf8.RuneCountInString(obj) >= 2 {
			if strings.Contains(verb, "用") {
				return emit(slotTool, joinFactPhrase("常用", obj))
			}
			return emit(slotTool, joinFactPhrase(verb, obj))
		}
	}
	// Pets / possessions.
	if m := reHave.FindStringSubmatch(body); len(m) > 0 {
		prefix := body[:len(body)-len(m[1])]
		return emit(slotGeneral, joinFactPhrase(strings.TrimSpace(prefix), strings.TrimSpace(m[1])))
	}
	// Explicit "记住…" accepts plain facts that have no special pattern.
	if explicit {
		return emit(slotOf(body), body)
	}
	// Fallback: a durable statement recognised by the fact patterns.
	if looksLikeDurableFact(c) {
		slot := slotOf(body)
		if slot != slotGeneral {
			return emit(slot, body)
		}
	}
	return nil
}

// extractEnglishFact keeps short English self-statements verbatim, which is
// already concise, but classifies their slot for conflict handling.
func extractEnglishFact(c string, explicit bool) []memFact {
	if !explicit {
		if isQuestionClause(c) || isAssistantRequest(c) || isEphemeralMemory(c) {
			return nil
		}
	}
	text := finalizeMemoryText(c)
	if text == "" {
		return nil
	}
	low := strings.ToLower(c)
	slot := slotGeneral
	switch {
	case strings.HasPrefix(low, "my name is"), strings.HasPrefix(low, "call me"):
		slot = slotName
	case strings.Contains(low, "i like"), strings.Contains(low, "i love"), strings.Contains(low, "i prefer"), strings.Contains(low, "i enjoy"):
		slot = slotLike
	case strings.Contains(low, "i don't like"), strings.Contains(low, "i hate"), strings.Contains(low, "i dislike"):
		slot = slotDislike
	case strings.Contains(low, "i live in"):
		slot = slotLocation
	case strings.Contains(low, "i am a"), strings.Contains(low, "i am an"), strings.Contains(low, "i work"):
		slot = slotJob
	case strings.Contains(low, "from now on"), strings.Contains(low, "always answer"):
		slot = slotStyle
	}
	return []memFact{{Slot: slot, Text: text}}
}

func isQuestionClause(c string) bool {
	return memoryQuestionRe.MatchString(strings.TrimSpace(c))
}

func isAssistantRequest(c string) bool {
	return memoryAssistAskRe.MatchString(strings.TrimSpace(c))
}

func looksLikeCancelRequest(c string) bool {
	return reCancelPrefix.MatchString(strings.TrimSpace(c)) || isMemoryCancellation(c)
}

func normalizeNegVerb(v string) string {
	v = strings.TrimSpace(v)
	switch {
	case strings.Contains(v, "不再喜欢") || strings.Contains(v, "不再爱"):
		return "不喜欢"
	case strings.Contains(v, "不喜欢") || strings.Contains(v, "不太喜欢") || strings.Contains(v, "不爱"):
		return "不喜欢"
	}
	for _, p := range []string{"平时", "一般", "通常", "一直", "也", "还", "真的", "确实", "个人", "很", "超", "超级", "特别", "非常", "最", "比较", "极其", "完全", "一点也", "一点", "向来", "实在", "蛮", "挺"} {
		v = strings.TrimPrefix(v, p)
	}
	if strings.Contains(v, "讨厌") {
		return "讨厌"
	}
	if strings.Contains(v, "反感") {
		return "反感"
	}
	if strings.Contains(v, "受不了") {
		return "受不了"
	}
	if strings.Contains(v, "厌恶") {
		return "厌恶"
	}
	if strings.Contains(v, "痛恨") {
		return "痛恨"
	}
	if strings.Contains(v, "抗拒") {
		return "抗拒"
	}
	if strings.Contains(v, "忌口") {
		return "忌口"
	}
	return "不喜欢"
}

// trimObjectTail removes trailing particles from an extracted object phrase.
func trimObjectTail(s string) string {
	s = strings.TrimSpace(s)
	for _, suffix := range []string{"了", "啦", "吧", "呀", "呢", "哦"} {
		s = strings.TrimSuffix(s, suffix)
	}
	return strings.TrimSpace(s)
}

// joinFactPhrase glues a Chinese predicate to its object, inserting a space
// when the object starts with an ASCII letter or digit ("常用 VS Code").
func joinFactPhrase(prefix, rest string) string {
	prefix = strings.TrimSpace(prefix)
	rest = strings.TrimSpace(rest)
	if prefix == "" {
		return rest
	}
	if rest == "" {
		return prefix
	}
	pr, rr := []rune(prefix), []rune(rest)
	if pr[len(pr)-1] > unicode.MaxASCII {
		first := rr[0]
		if first <= unicode.MaxASCII && (unicode.IsLetter(first) || unicode.IsDigit(first)) {
			return prefix + " " + rest
		}
	}
	return prefix + rest
}

func cleanNameValue(v string) string {
	v = strings.TrimSpace(v)
	v = strings.Trim(v, "“”\"'‘’ ")
	for _, suffix := range []string{"就行", "就好", "就可以", "好了", "吧", "啊", "呀"} {
		v = strings.TrimSuffix(v, suffix)
	}
	return strings.TrimSpace(v)
}

func looksLikeName(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" || utf8.RuneCountInString(v) > 8 {
		return false
	}
	if strings.ContainsAny(v, "了的过着在去想也要会能可帮写做给发看买吃喝") {
		return false
	}
	return true
}

func jobMemoryText(raw string) string {
	j := strings.TrimSpace(raw)
	for _, p := range []string{"一名", "一个", "位", "个", "一名", "做", "干", "搞", "当"} {
		j = strings.TrimPrefix(j, p)
	}
	j = strings.TrimSuffix(j, "的")
	j = strings.TrimSuffix(j, "这一行")
	j = strings.TrimSuffix(j, "行业")
	j = strings.TrimSuffix(j, "工作")
	if j == "" {
		return ""
	}
	if strings.Contains(j, "学生") || strings.Contains(j, "研究生") || strings.Contains(j, "博士") || strings.Contains(j, "硕士") || strings.Contains(j, "本科") {
		return "身份是" + j
	}
	return "职业是" + j
}

func normalizeStylePhrase(c string) string {
	s := strings.TrimSpace(c)
	s = strings.TrimPrefix(s, "我")
	for _, p := range []string{"以后", "今后", "之后", "接下来", "从现在起", "从现在开始"} {
		s = strings.TrimPrefix(s, p)
	}
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "都") {
		s = strings.TrimPrefix(s, "都")
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// "回答时用中文" → "回答用中文" reads more cleanly.
	s = strings.ReplaceAll(s, "的时候", "")
	if strings.HasPrefix(s, "用中文") {
		s = "回答" + s
	}
	if strings.HasPrefix(s, "用英文") || strings.HasPrefix(s, "用英语") {
		s = "回答" + s
	}
	return s
}

// finalizeMemoryText trims and caps one distilled phrase.
func finalizeMemoryText(s string) string {
	s = cleanMemoryClause(s)
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > memoryDistillMaxRunes {
		r := []rune(s)
		s = strings.TrimRight(string(r[:memoryDistillMaxRunes]), "，,、;；:： ")
	}
	return s
}

// memoryCancellationTargets handles explicit "忘掉/删掉/别记了" requests.
// It always reports handled so a cancellation sentence is never stored, and
// returns the existing memories it deletes.
func memoryCancellationTargets(clause string, existing []model.Memory, deleted map[string]bool) (bool, []model.Memory) {
	c := cleanMemoryClause(clause)
	body := stripLeadingSubject(c)
	if body == "" {
		return false, nil
	}
	m := reCancelAsk.FindStringSubmatch(body)
	if len(m) == 0 {
		if reCancelPrefix.MatchString(body) {
			return true, nil
		}
		return false, nil
	}
	target := strings.TrimSpace(m[1])
	target = strings.Trim(target, "，。,.!！?？ ")
	for _, suffix := range []string{"这件事", "这种记忆", "这个记忆", "这条记忆", "这条记录", "这个记录", "那条", "这条", "那句", "吧", "了"} {
		target = strings.TrimSuffix(target, suffix)
	}
	target = strings.TrimSpace(target)
	if isGenericCancelTarget(target) {
		// "忘掉刚才说的" deletes the newest automatic memory.
		for _, e := range existing {
			if deleted[e.ID] || e.Source != model.MemorySourceAuto {
				continue
			}
			return true, []model.Memory{e}
		}
		return true, nil
	}
	var out []model.Memory
	for _, e := range existing {
		if deleted[e.ID] {
			continue
		}
		if memoryTargetMatches(target, e.Content) {
			out = append(out, e)
		}
	}
	return true, out
}

func isGenericCancelTarget(t string) bool {
	t = strings.TrimSpace(t)
	if t == "" {
		return true
	}
	switch t {
	case "这个", "那个", "这条", "这段", "它", "这些", "刚才", "刚才的", "刚刚", "刚刚的",
		"之前", "之前的", "前面", "前面的", "上面", "上面说的", "记忆", "要求", "偏好",
		"信息", "内容", "记录", "这条要求", "这个要求", "这个偏好", "这条偏好",
		"刚才说的", "刚才那句", "刚刚说的", "关于我的", "我的偏好":
		return true
	}
	return strings.HasPrefix(t, "刚才") || strings.HasPrefix(t, "刚刚") || strings.HasPrefix(t, "之前") || strings.HasPrefix(t, "前面")
}

// memoryTargetMatches checks whether a forget-request target refers to an
// existing memory: substring containment or a shared 2+ rune sequence.
func memoryTargetMatches(target, content string) bool {
	nt, nc := memoryNormText(target), memoryNormText(content)
	if nt == "" || nc == "" {
		return false
	}
	if strings.Contains(nc, nt) || strings.Contains(nt, nc) {
		return true
	}
	// Compare against the object of a positive memory ("喜欢喝咖啡" → "喝咖啡").
	if obj, _, ok := memoryPolarityObject(content); ok {
		no := memoryNormText(obj)
		if len([]rune(no)) >= 2 && (strings.Contains(nt, no) || strings.Contains(no, nt)) {
			return true
		}
		if longestCommonRunes(nt, nc) >= 4 {
			return true
		}
	}
	return longestCommonRunes(nt, nc) >= 2 && utf8.RuneCountInString(nt) <= 6
}

// negatedExistingTargets finds positive memories contradicted by a negative
// statement ("我不喜欢喝咖啡了" deletes "喜欢喝咖啡").
func negatedExistingTargets(clause string, existing []model.Memory, deleted map[string]bool) []model.Memory {
	body := stripLeadingSubject(cleanMemoryClause(clause))
	if body == "" || !hasNegationMarker(body) {
		return nil
	}
	var out []model.Memory
	for _, e := range existing {
		if deleted[e.ID] {
			continue
		}
		obj, neg, ok := memoryPolarityObject(e.Content)
		if !ok || neg {
			continue
		}
		no := memoryNormText(obj)
		if utf8.RuneCountInString(no) < 2 {
			continue
		}
		nb := memoryNormText(body)
		if strings.Contains(nb, no) {
			out = append(out, e)
			continue
		}
		// Same object after removing the predicate from the clause.
		if clauseObjectMatches(nb, no) {
			out = append(out, e)
		}
	}
	return out
}

func hasNegationMarker(body string) bool {
	for _, w := range []string{"不喜欢", "不爱", "讨厌", "反感", "受不了", "厌恶", "痛恨", "不吃", "不喝", "不碰", "不能吃", "不能喝", "不用", "不再", "戒掉", "戒了", "停止", "不常", "少喝", "少吃"} {
		if strings.Contains(body, w) {
			return true
		}
	}
	return strings.HasSuffix(body, "不了")
}

// clauseObjectMatches reports whether the negated clause mentions the same
// object as the existing positive memory after a light normalization.
func clauseObjectMatches(clauseNorm, objNorm string) bool {
	// Strip common negation verbs from the clause, then test containment of
	// the object's tail (often "喝咖啡", "写Go" etc.).
	if len([]rune(objNorm)) < 2 {
		return false
	}
	objTail := objNorm
	if r := []rune(objNorm); len(r) > 2 {
		objTail = string(r[len(r)-2:])
	}
	// A two-rune tail alone is too weak unless the whole clause is short.
	if !strings.Contains(clauseNorm, objNorm) && !(len([]rune(clauseNorm)) <= 12 && strings.Contains(clauseNorm, objTail)) {
		return false
	}
	return true
}

// memoryPolarityObject splits a canonical positive memory into its object.
func memoryPolarityObject(content string) (obj string, neg bool, ok bool) {
	c := memoryNormText(content)
	if c == "" {
		return "", false, false
	}
	type prefix struct {
		p   string
		neg bool
	}
	prefixes := []prefix{
		{"不喜欢", true}, {"不再喜欢", true}, {"不喜欢", true}, {"不爱", true},
		{"讨厌", true}, {"反感", true}, {"受不了", true}, {"厌恶", true}, {"痛恨", true},
		{"不吃", true}, {"不喝", true}, {"不碰", true}, {"不用", true}, {"对", false},
		{"喜欢", false}, {"热爱", false}, {"偏爱", false}, {"钟爱", false}, {"爱", false},
		{"常用", false}, {"使用", false}, {"习惯", false}, {"每天", false}, {"每周", false},
		{"平时", false}, {"一般", false}, {"通常", false}, {"经常", false}, {"总是", false},
		{"住在", false}, {"居住在", false}, {"来自", false}, {"在", false},
		{"职业是", false}, {"身份是", false}, {"目标是", false}, {"名字是", false}, {"叫", false},
	}
	for _, pr := range prefixes {
		if !strings.HasPrefix(c, pr.p) {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(c, pr.p))
		if utf8.RuneCountInString(rest) < 2 {
			continue
		}
		if pr.p == "对" {
			// "对花生过敏" is a dislike already; no polarity flip.
			return "", false, false
		}
		return rest, pr.neg, true
	}
	return "", false, false
}

// mergeFactOps reconciles one fact with existing memories.
func mergeFactOps(f memFact, existing []model.Memory, deleted map[string]bool, seenAdd map[string]bool) []memoryOp {
	text := finalizeMemoryText(f.Text)
	if text == "" {
		return nil
	}
	key := memoryKey(text)
	if key == "" {
		return nil
	}
	var ops []memoryOp

	// Already known? Same text, or an existing memory already covers it.
	for _, e := range existing {
		if deleted[e.ID] {
			continue
		}
		ek := memoryKey(e.Content)
		ne, nt := memoryNormText(e.Content), memoryNormText(text)
		if ek == key || ne == nt {
			// A refinement that only drops a leading "我" replaces the old one.
			if e.Content != text && strings.TrimPrefix(ne, "我") == nt {
				ops = append(ops, memoryOp{Op: "update", Target: e.ID, Content: text})
				return ops
			}
			return nil
		}
		if strings.Contains(ek, key) || strings.Contains(ne, nt) {
			return nil // existing is at least as detailed
		}
		if strings.Contains(nt, ne) && utf8.RuneCountInString(text) > utf8.RuneCountInString(e.Content)+1 &&
			!memoryObjectOpposes(text, e.Content) {
			ops = append(ops, memoryOp{Op: "update", Target: e.ID, Content: text})
			return ops
		}
	}

	// Switching tools ("改用 X") drops the prior tool entries.
	if f.Replace && isSwitchMemorySlot(f.Slot) {
		for _, e := range existing {
			if deleted[e.ID] || memorySlotOf(e.Content) != f.Slot {
				continue
			}
			if strings.Contains(memoryNormText(text), memoryNormText(e.Content)) || strings.Contains(memoryNormText(e.Content), memoryNormText(text)) {
				continue
			}
			ops = append(ops, memoryOp{Op: "delete", Target: e.ID})
			deleted[e.ID] = true
		}
	}

	// A slot that holds one value updates its existing line in place.
	if isUniqueMemorySlot(f.Slot) {
		for _, e := range existing {
			if deleted[e.ID] || memorySlotOf(e.Content) != f.Slot {
				continue
			}
			if memoryKey(e.Content) == key {
				return ops
			}
			ops = append(ops, memoryOp{Op: "update", Target: e.ID, Content: text})
			return ops
		}
	}

	// Compare with the most similar existing memory.
	bestIdx, bestSim := -1, 0.0
	for i, e := range existing {
		if deleted[e.ID] {
			continue
		}
		sim := memoryTextSimilarity(text, e.Content)
		if sim > bestSim {
			bestSim, bestIdx = sim, i
		}
	}
	if bestIdx >= 0 {
		e := existing[bestIdx]
		if memoryObjectOpposes(text, e.Content) {
			ops = append(ops, memoryOp{Op: "delete", Target: e.ID})
			deleted[e.ID] = true
			if len(ops) == 0 || !seenAdd[key] {
				seenAdd[key] = true
				return append(ops, memoryOp{Op: "add", Content: text})
			}
			return ops
		}
		// New phrasing carries more detail than the old one.
		if strings.Contains(memoryNormText(text), memoryNormText(e.Content)) &&
			utf8.RuneCountInString(text) > utf8.RuneCountInString(e.Content)+1 {
			ops = append(ops, memoryOp{Op: "update", Target: e.ID, Content: text})
			return ops
		}
		if bestSim >= memorySimilarityUpdate {
			return ops
		}
	}
	if seenAdd[key] {
		return ops
	}
	seenAdd[key] = true
	return append(ops, memoryOp{Op: "add", Content: text})
}

// memoryObjectOpposes reports whether a and b describe opposite preferences
// for the same object ("喜欢喝美式" vs "不喜欢喝美式").
func memoryObjectOpposes(a, b string) bool {
	oa, na, oka := memoryPolarityObject(a)
	ob, nb, okb := memoryPolarityObject(b)
	if !oka || !okb || na == nb {
		return false
	}
	ka, kb := memoryNormText(oa), memoryNormText(ob)
	if ka == "" || kb == "" {
		return false
	}
	if ka == kb {
		return true
	}
	shorter, longer := ka, kb
	if len([]rune(shorter)) > len([]rune(longer)) {
		shorter, longer = longer, shorter
	}
	if len([]rune(shorter)) >= 2 && strings.Contains(longer, shorter) {
		return true
	}
	return memoryTextSimilarity(ka, kb) >= 0.6
}

// memorySlotOf classifies any stored or distilled phrase into a slot.
func memorySlotOf(content string) string {
	c := memoryNormText(content)
	if c == "" {
		return slotGeneral
	}
	low := strings.ToLower(c)
	containsAny := func(list ...string) bool {
		for _, p := range list {
			if strings.Contains(c, p) {
				return true
			}
		}
		return false
	}
	switch {
	case strings.Contains(c, "过敏"):
		return slotDislike
	case strings.HasPrefix(c, "名字是") || strings.HasPrefix(c, "我的名字") || strings.HasPrefix(c, "我的姓名") || strings.HasPrefix(c, "叫") || strings.HasPrefix(c, "称呼为") || strings.HasPrefix(low, "mynameis") || strings.HasPrefix(low, "callme"):
		return slotName
	case strings.HasPrefix(c, "在") && strings.HasSuffix(c, "工作"):
		return slotWork
	case strings.HasPrefix(c, "住在") || strings.HasPrefix(c, "来自") || strings.HasPrefix(c, "老家") || strings.HasPrefix(c, "家乡") || strings.Contains(low, "ilivein"):
		return slotLocation
	case strings.HasPrefix(c, "职业是") || strings.HasPrefix(c, "身份是") || reJobWord.MatchString(c):
		return slotJob
	case containsAny("中文回答", "英文回答", "英语回答", "用中文", "用英文", "用英语"):
		return slotLanguage
	case strings.HasPrefix(c, "不喜欢") || strings.HasPrefix(c, "不爱") || strings.HasPrefix(c, "讨厌") || strings.HasPrefix(c, "反感") || strings.HasPrefix(c, "受不了") || strings.HasPrefix(c, "厌恶") || strings.HasPrefix(c, "痛恨") || strings.HasPrefix(c, "忌口") || strings.HasPrefix(c, "不吃") || strings.HasPrefix(c, "不喝") || strings.HasPrefix(c, "不碰") || strings.HasPrefix(c, "不用") || strings.HasPrefix(c, "不能吃") || strings.HasPrefix(c, "不能喝"):
		return slotDislike
	case strings.HasPrefix(c, "喜欢") || strings.HasPrefix(c, "热爱") || strings.HasPrefix(c, "偏爱") || strings.HasPrefix(c, "钟爱") || strings.HasPrefix(low, "ilike") || strings.HasPrefix(low, "ilove") || strings.HasPrefix(low, "iprefer"):
		return slotLike
	case strings.HasPrefix(c, "每天") || strings.HasPrefix(c, "每周") || strings.HasPrefix(c, "每晚") || strings.HasPrefix(c, "每早") || strings.HasPrefix(c, "平时") || strings.HasPrefix(c, "一般") || strings.HasPrefix(c, "通常") || strings.HasPrefix(c, "经常") || strings.HasPrefix(c, "总是") || strings.HasPrefix(c, "习惯") || strings.HasPrefix(c, "偶尔") || strings.HasPrefix(c, "有时"):
		return slotHabit
	case strings.HasPrefix(c, "常用") || strings.HasPrefix(c, "使用") || strings.HasPrefix(c, "用") || strings.HasPrefix(c, "写") || strings.HasPrefix(c, "主要写") || strings.HasPrefix(c, "平时写") || strings.HasPrefix(c, "开发") || strings.HasPrefix(c, "编程"):
		return slotTool
	case strings.HasPrefix(c, "目标是") || strings.HasPrefix(c, "打算") || strings.HasPrefix(c, "计划") || strings.HasPrefix(c, "准备") || strings.HasPrefix(c, "想学") || strings.HasPrefix(c, "在学") || strings.HasPrefix(c, "正在准备") || strings.HasPrefix(c, "备考"):
		return slotGoal
	case containsAny("回答", "回复", "语气", "风格", "格式", "结论", "表格", "分点", "简洁", "简短", "详细", "字数", "先给", "举例"):
		if containsAny("以后", "回答", "回复", "语气", "风格", "格式") {
			return slotStyle
		}
		return slotGeneral
	}
	return slotGeneral
}

func slotOf(content string) string { return memorySlotOf(content) }

// memoryTextSimilarity compares two phrases by rune bigram Jaccard.
func memoryTextSimilarity(a, b string) float64 {
	ra, rb := []rune(memoryNormText(a)), []rune(memoryNormText(b))
	if len(ra) == 0 || len(rb) == 0 {
		return 0
	}
	if string(ra) == string(rb) {
		return 1
	}
	sa, sb := runeBigrams(ra), runeBigrams(rb)
	if len(sa) == 0 || len(sb) == 0 {
		return 0
	}
	inter := 0
	for k := range sa {
		if sb[k] {
			inter++
		}
	}
	union := len(sa) + len(sb) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func runeBigrams(r []rune) map[string]bool {
	out := map[string]bool{}
	if len(r) == 1 {
		out[string(r)] = true
		return out
	}
	for i := 0; i+1 < len(r); i++ {
		out[string(r[i:i+2])] = true
	}
	return out
}

// memoryNormText lowercases and strips punctuation/spaces for comparisons.
func memoryNormText(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// longestCommonRunes returns the length in runes of the longest common
// contiguous substring of a and b.
func longestCommonRunes(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 || len(rb) == 0 {
		return 0
	}
	prev := make([]int, len(rb)+1)
	best := 0
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		for j := 1; j <= len(rb); j++ {
			if ra[i-1] == rb[j-1] {
				cur[j] = prev[j-1] + 1
				if cur[j] > best {
					best = cur[j]
				}
			}
		}
		prev = cur
	}
	return best
}
