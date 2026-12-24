package appui

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type cardQuizQuestion struct {
	Q       string   `json:"q"`
	Options []string `json:"options"`
	Answer  int      `json:"answer"`
	Explain string   `json:"explain"`
}
type cardFlashcard struct {
	Front string `json:"front"`
	Back  string `json:"back"`
}
type cardWord struct {
	Word        string `json:"word"`
	Phonetic    string `json:"phonetic"`
	Part        string `json:"part"`
	Meaning     string `json:"meaning"`
	Example     string `json:"example"`
	Translation string `json:"translation"`
	Note        string `json:"note"`
}
type cardTutorialStep struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Tip    string `json:"tip"`
}
type cardCompareRow struct {
	Label  string   `json:"label"`
	Values []string `json:"values"`
}
type cardIngredient struct {
	Name   string `json:"name"`
	Amount string `json:"amount"`
}
type cardItineraryItem struct {
	Time  string `json:"time"`
	Title string `json:"title"`
	Note  string `json:"note"`
}
type cardItineraryDay struct {
	Day   string              `json:"day"`
	Items []cardItineraryItem `json:"items"`
}
type cardStatItem struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Unit  string `json:"unit"`
	Note  string `json:"note"`
}

type cardChecklistItem struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

type cardRatingItem struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
	Max   float64 `json:"max"`
	Note  string  `json:"note"`
}

type cardTimelineEvent struct {
	Time   string `json:"time"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

type cardFaqItem struct {
	Q string `json:"q"`
	A string `json:"a"`
}

type cardBudgetItem struct {
	Label  string  `json:"label"`
	Amount float64 `json:"amount"`
	Note   string  `json:"note"`
}

type cardSpec struct {
	Type        string             `json:"type"`
	Title       string             `json:"title"`
	Questions   []cardQuizQuestion `json:"questions"`
	Cards       []cardFlashcard    `json:"cards"`
	Options     []string           `json:"options"`
	Rows        []cardCompareRow   `json:"rows"`
	Time        string             `json:"time"`
	Servings    string             `json:"servings"`
	Ingredients []cardIngredient   `json:"ingredients"`
	Steps       []string           `json:"-"`
	StepsRaw    json.RawMessage    `json:"steps"`
	Days        []cardItineraryDay `json:"-"`
	DaysRaw     json.RawMessage    `json:"days"`
	Seconds     int                `json:"seconds"`
	Note        string             `json:"note"`
	Location    string             `json:"location"`
	Region      string             `json:"region,omitempty"`
	Unit        string             `json:"unit"`

	// mortgage (loan in 万元)
	Loan  float64 `json:"loan"`
	Years float64 `json:"years"`
	Rate  float64 `json:"rate"`

	// word / vocab card (single word fields + optional deck)
	Word        string     `json:"word"`
	Phonetic    string     `json:"phonetic"`
	Part        string     `json:"part"`
	Meaning     string     `json:"meaning"`
	Example     string     `json:"example"`
	Translation string     `json:"translation"`
	Words       []cardWord `json:"words"`

	// tutorial
	TutorialSteps []cardTutorialStep `json:"-"`

	ItemsRaw  json.RawMessage     `json:"items"`
	Stats     []cardStatItem      `json:"-"`
	Checklist []cardChecklistItem `json:"-"`

	// poll: options (shared with compare/wheel) + optional initial votes
	Question string `json:"question"`
	Votes    []int  `json:"votes"`

	// rating / faq / budget reuse items
	Ratings []cardRatingItem `json:"-"`
	Faq     []cardFaqItem    `json:"-"`
	Budget  []cardBudgetItem `json:"-"`

	// timeline
	Events []cardTimelineEvent `json:"events"`

	// proscons
	Pros []string `json:"pros"`
	Cons []string `json:"cons"`

	Current *weatherCurrent `json:"current,omitempty"`
	WDays   []weatherDay    `json:"days_fallback,omitempty"`
	Source  string          `json:"source,omitempty"`
}

func cardParse(source string) (*cardSpec, error) {
	var spec cardSpec
	if err := json.Unmarshal([]byte(source), &spec); err != nil {
		return nil, fmt.Errorf("JSON 格式或字段类型有误：%s", simplifyJSONErr(err))
	}
	spec.Type = strings.ToLower(strings.TrimSpace(spec.Type))
	switch spec.Type {
	case "roulette", "lottery", "draw", "spin":
		spec.Type = "wheel"
	case "loan", "loan-calculator", "loan_calculator", "mortgage-calculator":
		spec.Type = "mortgage"
	case "vocab", "wordcard", "word-card", "word_card", "english":
		spec.Type = "word"
	case "guide", "howto", "how-to", "steps":
		spec.Type = "tutorial"
	case "vote", "voting":
		spec.Type = "poll"
	case "review", "stars", "score":
		spec.Type = "rating"
	case "roadmap", "milestones":
		spec.Type = "timeline"
	case "prosandcons", "pros-cons", "pros_cons":
		spec.Type = "proscons"
	case "qa", "q&a", "questions":
		spec.Type = "faq"
	case "expense", "expenses", "cost", "costs":
		spec.Type = "budget"
	}
	switch spec.Type {
	case "quiz":
		if len(spec.Questions) == 0 {
			return nil, fmt.Errorf("quiz 缺少 questions")
		}
		if len(spec.Questions) > 40 {
			return nil, fmt.Errorf("quiz 题目过多（最多 40 题）")
		}
		for i, q := range spec.Questions {
			if strings.TrimSpace(q.Q) == "" {
				return nil, fmt.Errorf("questions[%d] 缺少题目 q", i)
			}
			if len(q.Options) < 2 || len(q.Options) > 8 {
				return nil, fmt.Errorf("questions[%d].options 需要 2–8 个选项", i)
			}
			if q.Answer < 0 || q.Answer >= len(q.Options) {
				return nil, fmt.Errorf("questions[%d].answer 超出选项范围", i)
			}
		}
	case "flashcard":
		if len(spec.Cards) == 0 {
			return nil, fmt.Errorf("flashcard 缺少 cards")
		}
		if len(spec.Cards) > 200 {
			return nil, fmt.Errorf("flashcard 卡片过多（最多 200 张）")
		}
		for i, c := range spec.Cards {
			if strings.TrimSpace(c.Front) == "" || strings.TrimSpace(c.Back) == "" {
				return nil, fmt.Errorf("cards[%d] 需要同时有 front 和 back", i)
			}
		}
	case "compare":
		if len(spec.Options) < 2 || len(spec.Options) > 6 {
			return nil, fmt.Errorf("compare 需要 2–6 个 options")
		}
		if len(spec.Rows) == 0 {
			return nil, fmt.Errorf("compare 缺少 rows")
		}
		if len(spec.Rows) > 40 {
			return nil, fmt.Errorf("compare 行数过多（最多 40 行）")
		}
		for i, r := range spec.Rows {
			if len(r.Values) != len(spec.Options) {
				return nil, fmt.Errorf("rows[%d].values 长度 %d 与 options 长度 %d 不一致", i, len(r.Values), len(spec.Options))
			}
		}
	case "recipe":
		if len(spec.StepsRaw) > 0 {
			if err := json.Unmarshal(spec.StepsRaw, &spec.Steps); err != nil {
				return nil, fmt.Errorf("recipe.steps 格式有误：%s", simplifyJSONErr(err))
			}
		}
		if len(spec.Ingredients) == 0 || len(spec.Steps) == 0 {
			return nil, fmt.Errorf("recipe 需要 ingredients 和 steps")
		}
		if len(spec.Ingredients) > 100 || len(spec.Steps) > 60 {
			return nil, fmt.Errorf("recipe 内容过多")
		}
	case "itinerary":
		if len(spec.DaysRaw) == 0 {
			return nil, fmt.Errorf("itinerary 缺少 days")
		}
		if err := json.Unmarshal(spec.DaysRaw, &spec.Days); err != nil {
			return nil, fmt.Errorf("itinerary.days 格式有误：%s", simplifyJSONErr(err))
		}
		if len(spec.Days) == 0 {
			return nil, fmt.Errorf("itinerary 缺少 days")
		}
		if len(spec.Days) > 30 {
			return nil, fmt.Errorf("itinerary 天数过多（最多 30 天）")
		}
		for i, d := range spec.Days {
			if len(d.Items) == 0 {
				return nil, fmt.Errorf("days[%d] 缺少 items", i)
			}
		}
	case "timer":
		if spec.Seconds <= 0 {
			return nil, fmt.Errorf("timer.seconds 必须大于 0")
		}
		if spec.Seconds > 24*3600 {
			return nil, fmt.Errorf("timer.seconds 最大为 86400（24 小时）")
		}
	case "weather":
		if strings.TrimSpace(spec.Location) == "" {
			return nil, fmt.Errorf("weather 缺少 location（城市名）")
		}
		spec.Unit = strings.ToLower(strings.TrimSpace(spec.Unit))
		if spec.Unit == "" {
			spec.Unit = "celsius"
		}
		if spec.Unit != "celsius" && spec.Unit != "fahrenheit" && spec.Unit != "c" && spec.Unit != "f" {
			return nil, fmt.Errorf("weather.unit 仅支持 celsius 或 fahrenheit")
		}
		if spec.Current == nil {
			return nil, fmt.Errorf("weather 缺少 current（当前天气数据）")
		}
		if len(spec.DaysRaw) > 0 {
			if err := json.Unmarshal(spec.DaysRaw, &spec.WDays); err != nil {
				return nil, fmt.Errorf("weather.days 格式有误：%s", simplifyJSONErr(err))
			}
		}
		if len(spec.WDays) > 10 {
			return nil, fmt.Errorf("weather.days 最多 10 天")
		}
	case "stats":
		if len(spec.ItemsRaw) == 0 {
			return nil, fmt.Errorf("stats 缺少 items")
		}
		if err := json.Unmarshal(spec.ItemsRaw, &spec.Stats); err != nil {
			return nil, fmt.Errorf("stats.items 格式有误：%s", simplifyJSONErr(err))
		}
		if len(spec.Stats) == 0 || len(spec.Stats) > 12 {
			return nil, fmt.Errorf("stats.items 需要 1–12 项")
		}
		for i := range spec.Stats {
			spec.Stats[i].Label = strings.TrimSpace(spec.Stats[i].Label)
			spec.Stats[i].Value = strings.TrimSpace(spec.Stats[i].Value)
			if spec.Stats[i].Label == "" || spec.Stats[i].Value == "" {
				return nil, fmt.Errorf("stats.items[%d] 需要 label 和 value", i)
			}
		}
	case "checklist":
		if len(spec.ItemsRaw) == 0 {
			return nil, fmt.Errorf("checklist 缺少 items")
		}
		if err := json.Unmarshal(spec.ItemsRaw, &spec.Checklist); err != nil {
			return nil, fmt.Errorf("checklist.items 格式有误：%s", simplifyJSONErr(err))
		}
		if len(spec.Checklist) == 0 || len(spec.Checklist) > 100 {
			return nil, fmt.Errorf("checklist.items 需要 1–100 项")
		}
		for i := range spec.Checklist {
			spec.Checklist[i].Text = strings.TrimSpace(spec.Checklist[i].Text)
			if spec.Checklist[i].Text == "" {
				return nil, fmt.Errorf("checklist.items[%d] 缺少 text", i)
			}
		}
	case "wheel":
		if len(spec.Options) == 0 && len(spec.ItemsRaw) > 0 {
			_ = json.Unmarshal(spec.ItemsRaw, &spec.Options)
		}
		if len(spec.Options) < 2 || len(spec.Options) > 16 {
			return nil, fmt.Errorf("wheel.options 需要 2–16 个选项")
		}
		for i := range spec.Options {
			spec.Options[i] = strings.TrimSpace(spec.Options[i])
			if spec.Options[i] == "" {
				return nil, fmt.Errorf("wheel.options[%d] 不能为空", i)
			}
		}
	case "mortgage":
		if spec.Loan <= 0 {
			spec.Loan = 100
		}
		if spec.Years <= 0 {
			spec.Years = 30
		}
		if spec.Rate <= 0 {
			spec.Rate = 3.1
		}
		if spec.Loan > 10000 {
			spec.Loan = 10000
		}
		if spec.Years > 40 {
			spec.Years = 40
		}
		if spec.Years < 1 {
			spec.Years = 1
		}
		if spec.Rate > 15 {
			spec.Rate = 15
		}
		if spec.Rate < 0.05 {
			spec.Rate = 0.05
		}
		spec.Unit = strings.TrimSpace(spec.Unit)
		if spec.Unit != "元" && spec.Unit != "万元" {
			spec.Unit = "万元"
		}
	case "word":
		if len(spec.Words) == 0 && strings.TrimSpace(spec.Word) != "" {
			spec.Words = []cardWord{{
				Word: spec.Word, Phonetic: spec.Phonetic, Part: spec.Part, Meaning: spec.Meaning,
				Example: spec.Example, Translation: spec.Translation, Note: spec.Note,
			}}
		}
		if len(spec.Words) == 0 {
			return nil, fmt.Errorf("word 缺少 word 或 words")
		}
		if len(spec.Words) > 100 {
			return nil, fmt.Errorf("word 单词过多（最多 100 个）")
		}
		for i := range spec.Words {
			spec.Words[i].Word = strings.TrimSpace(spec.Words[i].Word)
			spec.Words[i].Meaning = strings.TrimSpace(spec.Words[i].Meaning)
			if spec.Words[i].Word == "" || spec.Words[i].Meaning == "" {
				return nil, fmt.Errorf("words[%d] 需要 word 和 meaning", i)
			}
		}
	case "tutorial":
		if len(spec.StepsRaw) > 0 {
			if err := json.Unmarshal(spec.StepsRaw, &spec.TutorialSteps); err != nil {
				spec.TutorialSteps = nil
				var strSteps []string
				if err2 := json.Unmarshal(spec.StepsRaw, &strSteps); err2 != nil {
					return nil, fmt.Errorf("tutorial.steps 格式有误：%s", simplifyJSONErr(err))
				}
				for _, st := range strSteps {
					spec.TutorialSteps = append(spec.TutorialSteps, cardTutorialStep{Title: st})
				}
			}
		}
		if len(spec.TutorialSteps) == 0 {
			return nil, fmt.Errorf("tutorial 缺少 steps")
		}
		if len(spec.TutorialSteps) > 30 {
			return nil, fmt.Errorf("tutorial 步骤过多（最多 30 步）")
		}
		for i := range spec.TutorialSteps {
			spec.TutorialSteps[i].Title = strings.TrimSpace(spec.TutorialSteps[i].Title)
			if spec.TutorialSteps[i].Title == "" {
				return nil, fmt.Errorf("steps[%d] 缺少 title", i)
			}
		}
	case "poll":
		spec.Question = strings.TrimSpace(spec.Question)
		if len(spec.Options) < 2 || len(spec.Options) > 12 {
			return nil, fmt.Errorf("poll.options 需要 2–12 个选项")
		}
		for i := range spec.Options {
			spec.Options[i] = strings.TrimSpace(spec.Options[i])
			if spec.Options[i] == "" {
				return nil, fmt.Errorf("poll.options[%d] 不能为空", i)
			}
		}
		if len(spec.Votes) > 0 && len(spec.Votes) != len(spec.Options) {
			return nil, fmt.Errorf("poll.votes 长度需要与 options 一致")
		}
		for _, v := range spec.Votes {
			if v < 0 {
				return nil, fmt.Errorf("poll.votes 不能为负数")
			}
		}
	case "rating":
		if len(spec.ItemsRaw) == 0 {
			return nil, fmt.Errorf("rating 缺少 items")
		}
		if err := json.Unmarshal(spec.ItemsRaw, &spec.Ratings); err != nil {
			return nil, fmt.Errorf("rating.items 格式有误：%s", simplifyJSONErr(err))
		}
		if len(spec.Ratings) == 0 || len(spec.Ratings) > 30 {
			return nil, fmt.Errorf("rating.items 需要 1–30 项")
		}
		for i := range spec.Ratings {
			it := &spec.Ratings[i]
			it.Name = strings.TrimSpace(it.Name)
			if it.Name == "" {
				return nil, fmt.Errorf("rating.items[%d] 缺少 name", i)
			}
			if it.Max <= 0 {
				it.Max = 5
			}
			if it.Max > 10 {
				it.Max = 10
			}
			if it.Score < 0 {
				it.Score = 0
			}
			if it.Score > it.Max {
				it.Score = it.Max
			}
		}
	case "timeline":
		if len(spec.Events) == 0 {
			return nil, fmt.Errorf("timeline 缺少 events")
		}
		if len(spec.Events) > 40 {
			return nil, fmt.Errorf("timeline 事件过多（最多 40 个）")
		}
		for i := range spec.Events {
			spec.Events[i].Title = strings.TrimSpace(spec.Events[i].Title)
			if spec.Events[i].Title == "" {
				return nil, fmt.Errorf("timeline.events[%d] 缺少 title", i)
			}
		}
	case "proscons":
		if len(spec.Pros)+len(spec.Cons) == 0 {
			return nil, fmt.Errorf("proscons 需要 pros 或 cons")
		}
		if len(spec.Pros) > 20 || len(spec.Cons) > 20 {
			return nil, fmt.Errorf("proscons 条目过多（最多各 20 条）")
		}
		for i := range spec.Pros {
			spec.Pros[i] = strings.TrimSpace(spec.Pros[i])
			if spec.Pros[i] == "" {
				return nil, fmt.Errorf("pros[%d] 不能为空", i)
			}
		}
		for i := range spec.Cons {
			spec.Cons[i] = strings.TrimSpace(spec.Cons[i])
			if spec.Cons[i] == "" {
				return nil, fmt.Errorf("cons[%d] 不能为空", i)
			}
		}
	case "faq":
		if len(spec.ItemsRaw) == 0 {
			return nil, fmt.Errorf("faq 缺少 items")
		}
		if err := json.Unmarshal(spec.ItemsRaw, &spec.Faq); err != nil {
			return nil, fmt.Errorf("faq.items 格式有误：%s", simplifyJSONErr(err))
		}
		if len(spec.Faq) == 0 || len(spec.Faq) > 30 {
			return nil, fmt.Errorf("faq.items 需要 1–30 项")
		}
		for i := range spec.Faq {
			spec.Faq[i].Q = strings.TrimSpace(spec.Faq[i].Q)
			spec.Faq[i].A = strings.TrimSpace(spec.Faq[i].A)
			if spec.Faq[i].Q == "" || spec.Faq[i].A == "" {
				return nil, fmt.Errorf("faq.items[%d] 需要 q 和 a", i)
			}
		}
	case "budget":
		if len(spec.ItemsRaw) == 0 {
			return nil, fmt.Errorf("budget 缺少 items")
		}
		if err := json.Unmarshal(spec.ItemsRaw, &spec.Budget); err != nil {
			return nil, fmt.Errorf("budget.items 格式有误：%s", simplifyJSONErr(err))
		}
		if len(spec.Budget) == 0 || len(spec.Budget) > 40 {
			return nil, fmt.Errorf("budget.items 需要 1–40 项")
		}
		for i := range spec.Budget {
			it := &spec.Budget[i]
			it.Label = strings.TrimSpace(it.Label)
			if it.Label == "" {
				return nil, fmt.Errorf("budget.items[%d] 缺少 label", i)
			}
			if math.IsNaN(it.Amount) || math.IsInf(it.Amount, 0) {
				return nil, fmt.Errorf("budget.items[%d].amount 不是有效数字", i)
			}
		}
		if strings.TrimSpace(spec.Unit) == "" {
			spec.Unit = "元"
		}
	default:
		return nil, fmt.Errorf("未知的卡片类型 %q（支持 quiz、flashcard、compare、recipe、itinerary、timer、weather、stats、checklist、wheel、mortgage、word、tutorial、poll、rating、timeline、proscons、faq、budget）", spec.Type)
	}
	if strings.TrimSpace(spec.Title) == "" {
		spec.Title = map[string]string{
			"quiz": "随堂测验", "flashcard": "记忆卡片", "compare": "方案对比",
			"recipe": "食谱", "itinerary": "行程", "timer": "计时器",
			"weather": "天气", "stats": "数据概览", "checklist": "清单",
			"wheel": "转盘抽签", "mortgage": "房贷计算", "word": "单词卡片",
			"tutorial": "分步教程", "poll": "投票", "rating": "评分",
			"timeline": "时间线", "proscons": "优缺点", "faq": "常见问题",
			"budget": "预算明细",
		}[spec.Type]
	}
	return &spec, nil
}

func (a *App) parseCardJob(key, source string) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[card] recovered panic: %v\n%s", r, debug.Stack())
			a.rendererSetStatus(key, rendererErr, "卡片数据解析失败，可点「让模型修复」重试")
		}
	}()
	spec, err := cardParse(source)
	if err != nil {
		a.rendererSetStatus(key, rendererErr, err.Error())
		return
	}
	a.rendererSetResult(key, func(e *rendererEntry) {
		e.status = rendererOK
		e.card = spec
	})
}

// ---- persistent card state ------------------------------------------------

type cardPersistState struct {
	QuizPick      map[int]int        `json:"quiz_pick,omitempty"`
	QuizDone      map[int]bool       `json:"quiz_done,omitempty"`
	FlashFlip     map[int]bool       `json:"flash_flip,omitempty"`
	FlashIndex    int                `json:"flash_index,omitempty"`
	Checks        map[int]bool       `json:"checks,omitempty"`
	TimerRun      bool               `json:"timer_run,omitempty"`
	TimerEnd      int64              `json:"timer_end,omitempty"`
	TimerRemain   int                `json:"timer_remain,omitempty"`
	TimerNotified bool               `json:"timer_notified,omitempty"`
	Vals          map[string]float64 `json:"vals,omitempty"`
	Mode          string             `json:"mode,omitempty"`
	WheelDone     bool               `json:"wheel_done,omitempty"`
	WheelIndex    int                `json:"wheel_index,omitempty"`
	WheelRot      float32            `json:"wheel_rot,omitempty"`
}

var cardStoreMu sync.Mutex

func (a *App) cardStorePath() string {
	if a.rend == nil {
		return ""
	}
	return filepath.Join(filepath.Dir(a.rend.promptPath), "card-state.json")
}

func (a *App) cardStateLoad(hash string) cardPersistState {
	var all map[string]cardPersistState
	cardStoreMu.Lock()
	defer cardStoreMu.Unlock()
	if b, err := os.ReadFile(a.cardStorePath()); err == nil {
		_ = json.Unmarshal(b, &all)
	}
	if all == nil {
		return cardPersistState{}
	}
	return all[hash]
}

func (a *App) cardStateSave(hash string, st *rendererUIState) {
	path := a.cardStorePath()
	if path == "" {
		return
	}
	cardStoreMu.Lock()
	defer cardStoreMu.Unlock()
	all := map[string]cardPersistState{}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &all)
	}
	all[hash] = cardPersistState{
		QuizPick: st.quizPick, QuizDone: st.quizDone, FlashFlip: st.flashFlip, FlashIndex: st.flashIndex,
		Checks: st.checks, TimerRun: st.timerRun, TimerEnd: st.timerEnd, TimerRemain: st.timerRemain, TimerNotified: st.timerNotified,
		Vals: st.vals, Mode: st.mode, WheelDone: st.wheelDone, WheelIndex: st.wheelIndex, WheelRot: st.wheelRot,
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if b, err := json.MarshalIndent(all, "", "  "); err == nil {
		tmp := path + ".tmp"
		if os.WriteFile(tmp, b, 0o644) == nil {
			_ = os.Rename(tmp, path)
		}
	}
}

func (a *App) resetCardState(hash string) {
	st := a.rend.uiState(hash)
	st.quizPick = nil
	st.quizDone = nil
	st.flashFlip = nil
	st.flashIndex = 0
	st.checks = nil
	st.timerRun = false
	st.timerEnd = 0
	st.timerRemain = 0
	st.timerNotified = false
	st.vals = nil
	st.mode = ""
	st.wheelDone = false
	st.wheelIndex = 0
	st.wheelRot = 0
	st.wheelSpin = false
	a.cardStateSave(hash, st)
}

// ---- preview UI ------------------------------------------------------------

func (a *App) renderCardPreview(c *ui.Context, p palette, st *rendererUIState, e *rendererEntry, expanded bool, uiKey string) {
	spec := e.card
	if spec == nil {
		a.rendererErrorCard(c, p, e.kind, e.source, "卡片数据为空", 0)
		return
	}
	if !st.cardLoaded {
		ps := a.cardStateLoad(e.key)
		st.quizPick, st.quizDone, st.flashFlip = ps.QuizPick, ps.QuizDone, ps.FlashFlip
		st.flashIndex, st.checks = ps.FlashIndex, ps.Checks
		st.timerRun, st.timerEnd, st.timerRemain, st.timerNotified = ps.TimerRun, ps.TimerEnd, ps.TimerRemain, ps.TimerNotified
		st.vals = ps.Vals
		st.mode = ps.Mode
		st.wheelDone, st.wheelIndex, st.wheelRot = ps.WheelDone, ps.WheelIndex, ps.WheelRot
		st.cardLoaded = true
	}
	st.cardHash = e.key
	if spec.Type == "weather" {
		a.renderCardWeather(c, p, st, e, spec, expanded, uiKey)
		return
	}
	card := ui.Column(c).Key("card:"+spec.Type+":"+e.key+":"+uiKey).FillWidth().
		Padding(18, 20, 16, 20).Gap(14)
	cardSurfaceStyle(card, p, cardTone(p, spec.Type))
	card.Transition(ui.ElementTransition{
		Duration: 260 * time.Millisecond, Ease: ui.EaseOut,
		Enter: &ui.Motion{Opacity: 0, Y: 8},
	})
	card.Children(func() {
		switch spec.Type {
		case "quiz":
			a.renderCardQuiz(c, p, st, spec)
		case "flashcard":
			a.renderCardFlash(c, p, st, spec, expanded)
		case "compare":
			a.renderCardCompare(c, p, spec)
		case "recipe":
			a.renderCardRecipe(c, p, st, spec)
		case "itinerary":
			a.renderCardItinerary(c, p, spec)
		case "timer":
			a.renderCardTimer(c, p, st, spec)
		case "stats":
			a.renderCardStats(c, p, spec)
		case "checklist":
			a.renderCardChecklist(c, p, st, spec)
		case "wheel":
			a.renderCardWheel(c, p, st, spec)
		case "mortgage":
			a.renderCardMortgage(c, p, st, spec)
		case "word":
			a.renderCardWord(c, p, st, spec, expanded)
		case "tutorial":
			a.renderCardTutorial(c, p, st, spec)
		case "poll":
			a.renderCardPoll(c, p, st, spec)
		case "rating":
			a.renderCardRating(c, p, st, spec)
		case "timeline":
			a.renderCardTimeline(c, p, spec)
		case "proscons":
			a.renderCardProsCons(c, p, spec)
		case "faq":
			a.renderCardFaq(c, p, st, spec)
		case "budget":
			a.renderCardBudget(c, p, spec)
		}
		a.cardFooter(c, p, st, cardFooterHint(spec.Type), e.source)
	})
}

func cardFooterHint(kind string) string {
	switch kind {
	case "quiz":
		return "点击选项作答 · 答题进度自动保存在本机"
	case "flashcard", "word":
		return "点击卡片翻转 · 左右箭头切换"
	case "recipe":
		return "点击食材可勾选备料状态"
	case "itinerary":
		return "时间安排仅供参考，可按实际节奏调整"
	case "timer":
		return "计时在后台继续 · 结束发送系统通知"
	case "checklist", "tutorial":
		return "点击条目更新进度 · 自动保存在本机"
	case "wheel":
		return "点击转盘开始随机抽取"
	case "mortgage":
		return "等额本息测算 · 结果仅供规划参考"
	case "poll":
		return "点击投票 · 再次点击取消投票"
	case "rating":
		return "点击星星评分 · 再次点击同一颗星清除"
	case "faq":
		return "点击问题展开或收起答案"
	case "compare":
		return ""
	case "stats":
		return ""
	case "timeline":
		return ""
	case "proscons":
		return ""
	case "budget":
		return "正数为支出 · 负数计为收入或冲减"
	case "weather":
		return "高低温区间为本地数据 · 色条越暖温度越高"
	default:
		return ""
	}
}

// cardTitleRow is kept for any custom heading that does not need an icon badge.
func cardTitleRow(c *ui.Context, p palette, title, meta string) {
	cardHeader(c, p, "", title, meta)
}

func cardProgressBar(c *ui.Context, p palette, frac float32) {
	cardProgressBarStyled(c, p, frac, p.accent)
}

// cardCircleButton renders a minimal circular icon button with hover/press
// feedback for card navigation.
func cardCircleButton(c *ui.Context, p palette, icon *ui.SVG, label string, rotate float32, enabled bool, onClick func()) {
	btn := ui.Box(c).Size(30, 30).Radius(15).Center().Cursor(ui.CursorPointer).Label(label).Tooltip(label)
	if !enabled {
		btn.Cursor(ui.CursorDefault).Opacity(0.35)
	} else {
		btn.OnClick(onClick)
	}
	bgT := ui.Transparent
	if enabled && btn.Hovered() {
		bgT = p.surfaceHov
	}
	sc := btn.AnimateTo("cbtn-press", pressScale(btn.Pressed()), motionPress)
	btn.Background(btn.AnimateColor("cbtn-bg", bgT, rendererHoverDur(c))).Scale(sc, sc)
	btn.Children(func() {
		col := p.muted
		if enabled && btn.Hovered() {
			col = p.text
		}
		ic := ui.Icon(c, icon).Size(13, 13).TextColor(col)
		if rotate != 0 {
			ic.Rotate(rotate)
		}
	})
}

// ---- quiz ------------------------------------------------------------------

func (a *App) renderCardQuiz(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	if st.quizPick == nil {
		st.quizPick = map[int]int{}
	}
	if st.quizDone == nil {
		st.quizDone = map[int]bool{}
	}
	doneCount, rightCount := 0, 0
	for qi := range spec.Questions {
		if st.quizDone[qi] {
			doneCount++
			if st.quizPick[qi] == spec.Questions[qi].Answer {
				rightCount++
			}
		}
	}
	meta := fmt.Sprintf("已答 %d / %d", doneCount, len(spec.Questions))
	if doneCount == len(spec.Questions) && len(spec.Questions) > 0 {
		meta = fmt.Sprintf("正确率 %.0f%%", float64(rightCount)/float64(len(spec.Questions))*100)
	}
	cardHeader(c, p, "quiz", spec.Title, meta)
	cardProgressBarStyled(c, p, float32(doneCount)/float32(maxInt(len(spec.Questions), 1)), cardTone(p, "quiz"))

	for qi, q := range spec.Questions {
		qi, q := qi, q
		ui.Column(c).Key("quiz-q:"+strconv.Itoa(qi)).FillWidth().Gap(8).Padding(4, 0, 4, 0).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
				badge := ui.Box(c).Size(24, 24).Radius(8).Center().Shrink(0).
					Background(cardTone(p, "quiz").Alpha(0.12))
				badge.Children(func() {
					ui.Text(c, strconv.Itoa(qi+1)).FontSize(12).FontWeight(680).TextColor(cardTone(p, "quiz"))
				})
				ui.Text(c, q.Q).FontSize(14.5).FontWeight(600).LineHeight(1.5).LetterSpacing(-0.1).
					TextColor(p.text).Grow(1)
			})
			for oi, opt := range q.Options {
				oi, opt := oi, opt
				picked, hasPicked := st.quizPick[qi]
				done := st.quizDone[qi]
				correct := oi == q.Answer
				selected := hasPicked && picked == oi
				bg := rendererSurfaceColor(p)
				fg := p.text
				bd := p.hairline
				switch {
				case done && correct:
					bg, bd = p.ok.Alpha(0.10), p.ok.Alpha(0.36)
				case done && selected && !correct:
					bg, bd = p.danger.Alpha(0.09), p.danger.Alpha(0.38)
				case done:
					bg, fg, bd = p.surfaceHov.Alpha(0.5), p.faint, p.hairline
				}
				row := ui.Row(c).Key("quiz-opt:"+strconv.Itoa(qi)+":"+strconv.Itoa(oi)).FillWidth().
					Padding(10, 12, 10, 12).Radius(12).Gap(10).AlignItems(ui.Center).
					Cursor(ui.CursorPointer).Label(opt)
				if !done {
					row.OnClick(func() {
						st.quizPick[qi] = oi
						st.quizDone[qi] = true
						a.cardStateSave(st.cardHash, st)
						a.redraw()
					})
					if row.Hovered() {
						bg = p.surfaceHov
						bd = p.borderStrong
					}
				} else {
					row.Cursor(ui.CursorDefault)
				}
				sc := row.AnimateTo("q-press", pressScale(row.Pressed()), motionPress)
				row.Scale(sc, sc).Background(row.AnimateColor("q-bg", bg, rendererHoverDur(c))).
					Border(1, row.AnimateColor("q-bd", bd, rendererHoverDur(c)))
				row.Children(func() {
					marker := ui.Box(c).Size(24, 24).Radius(8).Center().Shrink(0).
						Border(1, pickColor(done && correct, p.ok.Alpha(0.5), p.border)).Background(p.surfaceHov.Alpha(0.6))
					if selected || (done && correct) {
						marker.Background(pickColor(done && correct, p.ok, pickColor(done, p.danger, p.accent))).
							Border(1, pickColor(done && correct, p.ok, pickColor(done, p.danger, p.accent)))
					}
					marker.Children(func() {
						letterCol := p.muted
						if selected || (done && correct) {
							letterCol = ui.Hex("#ffffff")
						}
						ui.Text(c, string(rune('A'+oi))).FontSize(11.5).FontWeight(660).TextColor(letterCol)
					})
					ui.Text(c, opt).FontSize(13.5).LineHeight(1.5).TextColor(pickColor(done && !correct && !selected, p.faint, fg)).Grow(1)
					if done && correct {
						ui.Icon(c, iconCheck).Size(15, 15).TextColor(p.ok)
					} else if done && selected && !correct {
						ui.Icon(c, iconX).Size(14, 14).TextColor(p.danger)
					}
				})
			}
			if st.quizDone[qi] {
				picked := st.quizPick[qi]
				ok := picked == q.Answer
				col := pickColor(ok, p.ok, p.danger)
				msg := "回答正确，掌握得很好"
				if !ok {
					msg = fmt.Sprintf("正确答案：%s · %s", string(rune('A'+q.Answer)), q.Options[q.Answer])
				}
				ex := ui.Column(c).FillWidth().Background(col.Alpha(0.08)).Border(1, col.Alpha(0.16)).
					Radius(12).Padding(10, 12, 10, 12).Gap(4)
				if !rendererReduceMotion(c) {
					ex.Transition(ui.ElementTransition{Duration: 200 * time.Millisecond, Ease: ui.EaseOut,
						Enter: &ui.Motion{Opacity: 0, Y: -4}})
				}
				ex.Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						ic := iconCheck
						if !ok {
							ic = iconAlert
						}
						ui.Icon(c, ic).Size(13, 13).TextColor(col)
						ui.Text(c, msg).FontSize(12.5).FontWeight(600).TextColor(col)
					})
					if strings.TrimSpace(q.Explain) != "" {
						ui.Text(c, q.Explain).FontSize(12.5).LineHeight(1.6).TextColor(p.muted).Margin(2, 0, 0, 0)
					}
				})
			}
		})
	}
	if doneCount > 0 {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			softButton(c, p, "重新作答", false, func() {
				st.quizPick = map[int]int{}
				st.quizDone = map[int]bool{}
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
			ui.Spacer(c)
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Icon(c, iconCheck).Size(12, 12).TextColor(p.ok)
				ui.Text(c, fmt.Sprintf("已答对 %d / %d 题", rightCount, doneCount)).FontSize(12).FontWeight(570).TextColor(p.ok)
			})
		})
	}
}

// ---- flashcard -------------------------------------------------------------

func (a *App) renderCardFlash(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec, expanded bool) {
	if len(spec.Cards) == 0 {
		return
	}
	if st.flashIndex < 0 || st.flashIndex >= len(spec.Cards) {
		st.flashIndex = 0
	}
	if st.flashFlip == nil {
		st.flashFlip = map[int]bool{}
	}
	idx := st.flashIndex
	cardData := spec.Cards[idx]
	flipped := st.flashFlip[idx]
	text := cardData.Front
	caption := "正面 · 问题"
	hint := "点击卡片查看背面答案"
	if flipped {
		text = cardData.Back
		caption = "背面 · 答案"
		hint = "点击返回正面"
	}
	cardHeader(c, p, "flashcard", spec.Title, fmt.Sprintf("%d / %d", idx+1, len(spec.Cards)))

	face := ui.Column(c).Key("flash-face:"+strconv.Itoa(idx)+":"+strconv.Itoa(boolInt(flipped))).
		FillWidth().MinHeight(float32(ifElseInt(expanded, 230, 180))).Radius(18).Border(1, p.hairline).
		Padding(22, 24, 22, 24).Center().Gap(12).
		Cursor(ui.CursorPointer).Label("翻转卡片").OnClick(func() {
		st.flashFlip[idx] = !st.flashFlip[idx]
		a.cardStateSave(st.cardHash, st)
		a.redraw()
	})
	face.LinearGradient(ui.LinearGradient{Angle: 155, Stops: []ui.GradientStop{
		{Color: cardTone(p, "flashcard").Alpha(ifFloat(flipped, 0.13, 0.09)), At: 0},
		{Color: p.surfaceHov.Alpha(0.6), At: 1},
	}})
	sc := face.AnimateTo("flash-press", pressScale(face.Pressed()), motionPress)
	face.Scale(sc, sc)
	if !rendererReduceMotion(c) {
		face.Transition(ui.ElementTransition{
			Duration: 200 * time.Millisecond, Ease: ui.EaseOut,
			Enter: &ui.Motion{Opacity: 0, Scale: 0.985}, Exit: &ui.Motion{Opacity: 0},
			ExitDuration: 90 * time.Millisecond, Position: true, Size: true,
		})
	}
	face.Children(func() {
		pill := ui.Row(c).Height(22).Padding(0, 9).Radius(11).AlignItems(ui.Center).
			Background(cardTone(p, "flashcard").Alpha(0.12))
		pill.Children(func() {
			ui.Text(c, caption).FontSize(10.5).FontWeight(600).TextColor(cardTone(p, "flashcard"))
		})
		ui.Text(c, text).FontSize(ifFloat(flipped, 16, 19)).FontWeight(ifElseInt(flipped, 550, 640)).
			LineHeight(1.6).LetterSpacing(-0.1).TextColor(p.text).TextAlign(ui.Center).Selectable()
		ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
			ui.Icon(c, iconRefresh).Size(11, 11).TextColor(p.faint)
			ui.Text(c, hint).FontSize(11).TextColor(p.faint)
		})
	})
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		cardCircleButton(c, p, iconChevron, "上一张", 180, idx > 0, func() {
			if st.flashIndex > 0 {
				st.flashIndex--
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			}
		})
		ui.Spacer(c)
		if len(spec.Cards) <= 16 {
			for i := range spec.Cards {
				i := i
				targetW := float32(6)
				if i == idx {
					targetW = 20
				}
				b := ui.Box(c).Height(6).Radius(3)
				bw := b.AnimateTo("fdot-w", targetW, rendererHoverDur(c))
				col := p.borderStrong
				if i == idx {
					col = cardTone(p, "flashcard")
				} else if st.flashFlip[i] {
					col = p.muted
				}
				b.Width(bw).Background(b.AnimateColor("fdot-c", col, rendererHoverDur(c)))
			}
		} else {
			ui.Text(c, fmt.Sprintf("第 %d 张", idx+1)).FontSize(11).TextColor(p.faint)
		}
		ui.Spacer(c)
		cardCircleButton(c, p, iconChevron, "下一张", 0, idx < len(spec.Cards)-1, func() {
			if st.flashIndex < len(spec.Cards)-1 {
				st.flashIndex++
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			}
		})
	})
}

// ifElseInt picks a when cond is true.
func ifElseInt(cond bool, a, b int) int {
	if cond {
		return a
	}
	return b
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---- compare ---------------------------------------------------------------

func (a *App) renderCardCompare(c *ui.Context, p palette, spec *cardSpec) {
	cardHeader(c, p, "compare", spec.Title, fmt.Sprintf("%d 维度 × %d 方案", len(spec.Rows), len(spec.Options)))
	labelW := float32(88)
	gap := float32(10)
	padX := float32(14)
	headSz := float32(13)
	cellSz := float32(12.5)
	labelSz := float32(12)
	if len(spec.Options) >= 5 {
		labelW, gap, padX = 64, 8, 10
		headSz, cellSz, labelSz = 11.5, 11.5, 11
	}
	table := ui.Column(c).FillWidth().Border(1, p.hairline).Radius(16).Clip()
	table.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Background(cardTone(p, "compare").Alpha(0.09)).
			Padding(11, padX, 11, padX).Gap(gap).Children(func() {
			ui.Text(c, "对比维度").FontSize(labelSz).FontWeight(560).TextColor(p.muted).Width(labelW)
			for i, opt := range spec.Options {
				i, opt := i, opt
				ui.Column(c).Key("cmp-h:" + strconv.Itoa(i)).Grow(1).Basis(0).Children(func() {
					pill := ui.Row(c).Height(28).Padding(0, 9).Radius(9).AlignItems(ui.Center).Shrink(0).
						Background(rendererSurfaceColor(p)).Border(1, cardTone(p, "compare").Alpha(0.16))
					pill.Children(func() {
						ui.Text(c, opt).FontSize(headSz).FontWeight(620).LineHeight(1.3).
							TextColor(cardTone(p, "compare")).MaxLines(1)
					})
				})
			}
		})
		for ri, row := range spec.Rows {
			ri, row := ri, row
			ui.Column(c).Key("cmp-r:" + strconv.Itoa(ri)).FillWidth().Children(func() {
				ui.Box(c).Height(1).FillWidth().Background(p.hairline)
				bg := ui.Transparent
				if ri%2 == 1 {
					bg = p.surfaceHov.Alpha(0.35)
				}
				ui.Row(c).FillWidth().AlignItems(ui.Start).Background(bg).
					Padding(12, padX, 12, padX).Gap(gap).Children(func() {
					ui.Text(c, row.Label).FontSize(labelSz).FontWeight(560).LineHeight(1.5).
						TextColor(p.muted).Width(labelW)
					for vi, val := range row.Values {
						ui.Column(c).Key("cmp-v:" + strconv.Itoa(ri) + ":" + strconv.Itoa(vi)).Grow(1).Basis(0).Children(func() {
							ui.Text(c, val).FontSize(cellSz).LineHeight(1.6).TextColor(p.text).Selectable()
						})
					}
				})
			})
		}
	})
}

// ---- recipe ----------------------------------------------------------------

func (a *App) renderCardRecipe(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	if st.checks == nil {
		st.checks = map[int]bool{}
	}
	ready := 0
	for i := range spec.Ingredients {
		if st.checks[i] {
			ready++
		}
	}
	meta := fmt.Sprintf("%d 步做法", len(spec.Steps))
	if len(spec.Ingredients) > 0 {
		meta = fmt.Sprintf("食材 %d/%d 已备", ready, len(spec.Ingredients))
	}
	cardHeader(c, p, "recipe", spec.Title, meta)
	if spec.Time != "" || spec.Servings != "" {
		ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
			for _, chip := range []struct {
				k, v string
				ic   *ui.SVG
			}{
				{"时间", spec.Time, iconClock}, {"份量", spec.Servings, iconUser},
			} {
				if chip.v == "" {
					continue
				}
				ui.Row(c).Height(28).Padding(0, 11).Radius(14).AlignItems(ui.Center).Gap(6).
					Background(p.surfaceHov).Children(func() {
					ui.Icon(c, chip.ic).Size(12, 12).TextColor(p.muted)
					ui.Text(c, chip.v).FontSize(12).FontWeight(560).TextColor(p.text)
				})
			}
		})
	}
	if len(spec.Ingredients) > 0 {
		ui.Column(c).FillWidth().Gap(7).Children(func() {
			cardSectionCaption(c, p, "食材准备")
			grp := ui.Column(c).FillWidth().Border(1, p.hairline).Radius(14).Clip()
			grp.Children(func() {
				for i, ing := range spec.Ingredients {
					i, ing := i, ing
					checked := st.checks[i]
					row := ui.Row(c).Key("ing:"+strconv.Itoa(i)).FillWidth().Padding(10, 12, 10, 12).
						AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer).Label(ing.Name).OnClick(func() {
						st.checks[i] = !checked
						a.cardStateSave(st.cardHash, st)
						a.redraw()
					})
					bgT := rendererSurfaceColor(p)
					if row.Hovered() {
						bgT = p.surfaceHov
					}
					row.Background(row.AnimateColor("ing-bg", bgT, rendererHoverDur(c))).Children(func() {
						if i > 0 {
							// Divider drawn as sibling below? Keep border on non-first via Margin overlay avoided.
						}
						box := ui.Box(c).Size(20, 20).Radius(10).Border(1, pickColor(checked, p.ok, p.borderStrong)).Center()
						if checked {
							box.Background(p.ok).Border(1, p.ok)
							box.Children(func() {
								ui.Icon(c, iconCheck).Size(11, 11).TextColor(ui.Hex("#ffffff"))
							})
						}
						t := ui.Text(c, ing.Name).FontSize(13.5).TextColor(pickColor(checked, p.faint, p.text)).Grow(1)
						if checked {
							t.Strikethrough().DecorationColor(p.faint)
						}
						amt := ui.Row(c).Height(24).Padding(0, 8).Radius(8).AlignItems(ui.Center).
							Background(p.surfaceHov)
						amt.Children(func() {
							ui.Text(c, ing.Amount).FontSize(12).FontWeight(560).TextColor(p.muted)
						})
					})
					if i < len(spec.Ingredients)-1 {
						ui.Box(c).Height(1).FillWidth().Background(p.hairline).Margin(0, 12, 0, 12)
					}
				}
			})
		})
	}
	if len(spec.Steps) > 0 {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			cardSectionCaption(c, p, "制作步骤")
			for i, step := range spec.Steps {
				step := step
				ui.Row(c).Key("step:" + strconv.Itoa(i)).FillWidth().AlignItems(ui.Start).Gap(12).Children(func() {
					ui.Column(c).AlignItems(ui.Center).Width(26).Children(func() {
						badge := ui.Column(c).Size(26, 26).Radius(13).Center().
							Background(cardTone(p, "recipe").Alpha(0.12))
						badge.Children(func() {
							ui.Text(c, strconv.Itoa(i+1)).FontSize(12).FontWeight(660).TextColor(cardTone(p, "recipe"))
						})
						if i < len(spec.Steps)-1 {
							ui.Box(c).Width(2).Height(22).Background(p.hairline).Margin(3, 0, 0, 0)
						}
					})
					ui.Column(c).Grow(1).Padding(2, 0, 2, 0).Children(func() {
						ui.Text(c, step).FontSize(13.5).LineHeight(1.65).TextColor(p.text).Selectable()
					})
				})
			}
		})
	}
}

func cardSectionCaption(c *ui.Context, p palette, text string) {
	ui.Text(c, text).FontSize(11.5).FontWeight(620).LetterSpacing(0.3).TextColor(p.muted).Padding(0, 2, 4, 2)
}

// ---- itinerary -------------------------------------------------------------

func (a *App) renderCardItinerary(c *ui.Context, p palette, spec *cardSpec) {
	totalItems := 0
	for _, d := range spec.Days {
		totalItems += len(d.Items)
	}
	cardHeader(c, p, "itinerary", spec.Title, fmt.Sprintf("%d 天 · %d 项安排", len(spec.Days), totalItems))
	tone := cardTone(p, "itinerary")
	for di, day := range spec.Days {
		di, day := di, day
		ui.Column(c).Key("itin-day:" + strconv.Itoa(di)).FillWidth().Gap(4).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(4, 0, 6, 0).Children(func() {
				pill := ui.Row(c).Height(26).Padding(0, 10).Radius(9).AlignItems(ui.Center).Gap(5).
					Background(tone.Alpha(0.12))
				pill.Children(func() {
					ui.Icon(c, iconCalendar).Size(12, 12).TextColor(tone)
					ui.Text(c, day.Day).FontSize(12).FontWeight(620).TextColor(tone)
				})
				ui.Text(c, fmt.Sprintf("%d 项", len(day.Items))).FontSize(11).TextColor(p.faint)
				ui.Box(c).Height(1).Grow(1).Background(p.hairline)
			})
			for ii, item := range day.Items {
				ii, item := ii, item
				ui.Row(c).Key("itin-item:" + strconv.Itoa(di) + ":" + strconv.Itoa(ii)).FillWidth().
					AlignItems(ui.Stretch).Gap(12).Children(func() {
					ui.Column(c).AlignItems(ui.End).Width(48).Padding(8, 0, 0, 0).Children(func() {
						ui.Text(c, item.Time).FontSize(12).FontWeight(600).TextColor(p.text)
					})
					rail := ui.Column(c).AlignItems(ui.Center).Width(12).Shrink(0)
					rail.Children(func() {
						ui.Box(c).Size(10, 10).Radius(5).Border(2.5, tone).
							Background(rendererSurfaceColor(p)).Margin(10, 0, 2, 0)
						if ii < len(day.Items)-1 {
							ui.Box(c).Width(2).Grow(1).Background(p.hairline)
						}
					})
					ui.Column(c).Grow(1).Gap(3).Padding(8, 12, 9, 12).Radius(12).Margin(0, 0, 8, 0).
						Background(p.surfaceHov.Alpha(0.55)).Children(func() {
						ui.Text(c, item.Title).FontSize(13.5).FontWeight(600).LineHeight(1.45).TextColor(p.text)
						if strings.TrimSpace(item.Note) != "" {
							ui.Text(c, item.Note).FontSize(12).LineHeight(1.55).TextColor(p.muted)
						}
					})
				})
			}
		})
	}
}

// ---- timer -----------------------------------------------------------------

func (a *App) renderCardTimer(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	if st.vals == nil {
		st.vals = map[string]float64{}
	}
	totalSec := spec.Seconds
	if v, ok := st.vals["timer:total"]; ok && v >= 5 {
		totalSec = int(v)
	}
	if totalSec <= 0 {
		totalSec = 300
	}
	now := time.Now().UnixMilli()
	remaining := totalSec
	if st.timerRemain > 0 {
		remaining = st.timerRemain
	}
	if st.timerRun && st.timerEnd > 0 {
		rem := int(math.Ceil(float64(st.timerEnd-now) / 1000))
		if rem < 0 {
			rem = 0
		}
		remaining = rem
		if remaining == 0 {
			st.timerRun = false
			if !st.timerNotified {
				st.timerNotified = true
				a.cardStateSave(st.cardHash, st)
				n := mygo.NewNotification(mygo.NotificationOptions{
					Title: "计时结束 · " + defaultCardTitle("timer"),
					Body: "时间到了" + func() string {
						if spec.Note != "" {
							return "：" + spec.Note
						}
						return ""
					}(),
				})
				go func() { _ = n.Show() }()
			}
		} else {
			c.After(200 * time.Millisecond)
		}
	}
	tone := cardTone(p, "timer")
	if remaining == 0 {
		tone = p.ok
	}
	clock := fmt.Sprintf("%02d:%02d", remaining/60, remaining%60)
	finished := remaining == 0
	frac := float32(remaining) / float32(maxInt(totalSec, 1))
	status := "准备就绪"
	if st.timerRun {
		status = "计时进行中"
	} else if finished {
		status = "计时完成"
	} else if st.timerRemain > 0 && remaining < totalSec {
		status = "已暂停"
	}
	cardHeader(c, p, "timer", spec.Title, status)

	ui.Row(c).FillWidth().Justify(ui.Center).Wrap().Gap(6).Children(func() {
		for _, mins := range []int{1, 3, 5, 10, 25} {
			mins := mins
			active := totalSec == mins*60
			btn := ui.Row(c).Height(28).Padding(0, 11).Radius(14).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Label(fmt.Sprintf("%d 分钟预设", mins)).OnClick(func() {
				st.timerRun = false
				st.timerEnd = 0
				st.timerRemain = mins * 60
				st.timerNotified = false
				st.vals["timer:total"] = float64(mins * 60)
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
			bgT := p.surfaceHov
			fgT := p.muted
			if active {
				bgT, fgT = tone.Alpha(0.14), tone
			} else if btn.Hovered() {
				bgT = p.surfacePress
			}
			btn.Background(btn.AnimateColor("tp-bg", bgT, rendererHoverDur(c)))
			btn.Children(func() {
				ui.Text(c, fmt.Sprintf("%d 分钟", mins)).FontSize(11.5).FontWeight(570).TextColor(fgT)
			})
		}
	})

	ui.Column(c).FillWidth().Center().Padding(4, 0, 4, 0).Children(func() {
		stack := ui.Column(c).Key("timer-stack").Width(206).Height(206)
		stack.Children(func() {
			ring := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
			ring.Draw(func(pt *ui.Painter, r ui.Rect) {
				cx, cy := r.X+r.W/2, r.Y+r.H/2
				rad := minFloat32(r.W, r.H)/2 - 9
				var track ui.Path
				track.Circle(cx, cy, rad).Cap(ui.RoundCap)
				pt.StrokePath(&track, 8, p.surfaceHov)
				if frac > 0 {
					var arc ui.Path
					arc.Circle(cx, cy, rad).Cap(ui.RoundCap)
					pt.StrokePathGradient(arc.Trim(0, frac), 8, ui.LinearGradient{
						From: tone.Mix(ui.Hex("#ffffff"), 0.25), To: tone, Angle: 90,
					})
				}
			})
			center := ui.Column(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().Gap(6)
			center.Children(func() {
				ui.Text(c, clock).FontSize(46).FontWeight(620).LetterSpacing(-1).LineHeight(1).TextColor(p.text)
				ui.Text(c, status).FontSize(11.5).FontWeight(560).TextColor(tone)
				if spec.Note != "" {
					ui.Text(c, spec.Note).FontSize(11).LineHeight(1.4).TextColor(p.faint).MaxLines(2).TextAlign(ui.Center).Padding(0, 10, 0, 10)
				}
			})
		})
	})
	ui.Column(c).FillWidth().Center().Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			label := "开始计时"
			ic := iconPlay
			if st.timerRun {
				label = "暂停"
			} else if finished {
				label = "重新开始"
			} else if remaining < totalSec {
				label = "继续计时"
			}
			btn := ui.Row(c).Height(36).Padding(0, 20).Radius(18).AlignItems(ui.Center).Gap(7).
				Cursor(ui.CursorPointer).Label(label).OnClick(func() {
				if st.timerRun {
					st.timerRun = false
					st.timerRemain = remaining
					st.timerEnd = 0
				} else {
					if remaining <= 0 {
						remaining = totalSec
					}
					st.timerRun = true
					st.timerNotified = false
					st.timerRemain = 0
					st.timerEnd = time.Now().UnixMilli() + int64(remaining)*1000
				}
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
			bbg := btn.AnimateColor("tm-b", pickColor(btn.Hovered(), p.accentHover, p.accent), rendererHoverDur(c))
			sc := btn.AnimateTo("tm-p", pressScale(btn.Pressed()), motionPress)
			btn.Background(bbg).Scale(sc, sc)
			btn.Children(func() {
				ui.Icon(c, ic).Size(12, 12).TextColor(ui.Hex("#ffffff"))
				ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(ui.Hex("#ffffff"))
			})
			cardGhostAction(c, p, iconRefresh, "重置", "重置计时", func() {
				st.timerRun = false
				st.timerEnd = 0
				st.timerNotified = false
				st.timerRemain = totalSec
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
		})
	})
}

// ---- stats -----------------------------------------------------------------

func (a *App) renderCardStats(c *ui.Context, p palette, spec *cardSpec) {
	n := len(spec.Stats)
	cols := 2
	if n == 1 {
		cols = 1
	} else if n >= 6 && n%3 == 0 {
		cols = 3
	}
	cardHeader(c, p, "stats", spec.Title, fmt.Sprintf("%d 项指标", n))
	rows := (n + cols - 1) / cols
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		for r := 0; r < rows; r++ {
			r := r
			ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(10).Children(func() {
				for cc := 0; cc < cols; cc++ {
					idx := r*cols + cc
					if idx >= n {
						ui.Box(c).Grow(1)
						continue
					}
					it := spec.Stats[idx]
					tone := cardTone(p, "stats")
					noteCol := p.faint
					if strings.Contains(it.Note, "+") || strings.Contains(it.Note, "增长") || strings.Contains(it.Note, "上升") {
						noteCol = p.ok
					} else if strings.Contains(it.Note, "-") || strings.Contains(it.Note, "下降") {
						noteCol = p.danger
					}
					cell := ui.Column(c).Key("stat:"+strconv.Itoa(idx)).Grow(1).Basis(0).Gap(5).
						Padding(13, 14, 13, 14).Radius(14).Background(p.surfaceHov.Alpha(0.65)).
						Border(1, p.hairline)
					cell.Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Box(c).Size(6, 6).Radius(3).Background(tone)
							ui.Text(c, it.Label).FontSize(11.5).FontWeight(550).TextColor(p.muted).Grow(1).MaxLines(1)
						})
						ui.Row(c).AlignItems(ui.Baseline).Gap(4).Children(func() {
							ui.Text(c, it.Value).FontSize(28).FontWeight(660).LetterSpacing(-0.6).LineHeight(1.1).TextColor(p.text)
							if strings.TrimSpace(it.Unit) != "" {
								ui.Text(c, it.Unit).FontSize(12).FontWeight(560).TextColor(p.muted)
							}
						})
						if strings.TrimSpace(it.Note) != "" {
							ui.Text(c, it.Note).FontSize(11).FontWeight(520).LineHeight(1.4).TextColor(noteCol).MaxLines(2)
						}
					})
				}
			})
		}
	})
}

// ---- checklist -------------------------------------------------------------

func (a *App) renderCardChecklist(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	if st.checks == nil {
		loaded := map[int]bool{}
		for i, it := range spec.Checklist {
			if it.Done {
				loaded[i] = true
			}
		}
		st.checks = loaded
	}
	done := 0
	for i := range spec.Checklist {
		if st.checks[i] {
			done++
		}
	}
	frac := float32(done) / float32(maxInt(len(spec.Checklist), 1))
	cardHeader(c, p, "checklist", spec.Title, fmt.Sprintf("已完成 %d/%d", done, len(spec.Checklist)))
	cardProgressBarStyled(c, p, frac, cardTone(p, "checklist"))

	ui.Column(c).FillWidth().Border(1, p.hairline).Radius(14).Clip().Children(func() {
		for i, it := range spec.Checklist {
			i, it := i, it
			checked := st.checks[i]
			row := ui.Row(c).Key("chk:"+strconv.Itoa(i)).FillWidth().Padding(11, 12, 11, 12).
				AlignItems(ui.Center).Gap(11).Cursor(ui.CursorPointer).Label(it.Text).OnClick(func() {
				st.checks[i] = !checked
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
			bgT := rendererSurfaceColor(p)
			if row.Hovered() {
				bgT = p.surfaceHov
			}
			row.Background(row.AnimateColor("chk-bg", bgT, rendererHoverDur(c))).Children(func() {
				box := ui.Box(c).Size(22, 22).Radius(11).Border(1.5, pickColor(checked, cardTone(p, "checklist"), p.borderStrong)).Center()
				if checked {
					box.Background(cardTone(p, "checklist")).Border(1.5, cardTone(p, "checklist"))
					box.Children(func() {
						chk := ui.Icon(c, iconCheck).Size(12, 12).TextColor(ui.Hex("#ffffff"))
						if !rendererReduceMotion(c) {
							chk.Transition(ui.ElementTransition{Duration: 160 * time.Millisecond, Ease: ui.EaseOut,
								Enter: &ui.Motion{Scale: 0.4, Opacity: 0}})
						}
					})
				}
				t := ui.Text(c, it.Text).FontSize(13.5).LineHeight(1.5).
					TextColor(pickColor(checked, p.faint, p.text)).Grow(1)
				if checked {
					t.Strikethrough().DecorationColor(p.faint)
				}
			})
			if i < len(spec.Checklist)-1 {
				ui.Box(c).Height(1).FillWidth().Background(p.hairline).Margin(0, 45, 0, 12)
			}
		}
	})
	if done > 0 {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			cardGhostAction(c, p, iconRefresh, "清空勾选", "清空所有勾选", func() {
				st.checks = map[int]bool{}
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
			ui.Spacer(c)
			if done == len(spec.Checklist) {
				cardInfoChip(c, p, "", "✓ 全部完成", p.ok)
			} else {
				ui.Text(c, fmt.Sprintf("完成度 %.0f%%", frac*100)).FontSize(11.5).FontWeight(560).TextColor(p.muted)
			}
		})
	}
}
