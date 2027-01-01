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

	// timeline / countdown share the raw "events" field and decode by type.
	Events    []cardTimelineEvent  `json:"-"`
	EventsRaw json.RawMessage      `json:"events"`
	CDEvents  []cardCountdownEvent `json:"-"`

	// countdown single-event fields.
	Name  string `json:"name"`
	Date  string `json:"date"`
	Start string `json:"start"`

	// proscons
	Pros []string `json:"pros"`
	Cons []string `json:"cons"`

	// palette: list of hex colors.
	Colors []string `json:"colors"`

	// html: custom component rendered by an inline sandboxed WebView.
	HTML   string  `json:"html"`
	Height float64 `json:"height"`

	Current *weatherCurrent `json:"current,omitempty"`
	WDays   []weatherDay    `json:"days_fallback,omitempty"`
	Source  string          `json:"source,omitempty"`
}

func cardParse(source string) (*cardSpec, error) {
	var spec cardSpec
	if err := json.Unmarshal([]byte(repairJSONSource(source)), &spec); err != nil {
		return nil, errf("JSON 格式或字段类型有误：%s", simplifyJSONErr(err))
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
	case "custom", "component", "html-component", "html_component", "custom-html", "widget":
		spec.Type = "html"
	case "countdown", "count-down", "days-until", "anniversary", "day-counter":
		spec.Type = "countdown"
	case "palette", "color-palette", "color_palette", "colors", "swatch", "swatches":
		spec.Type = "palette"
	}
	switch spec.Type {
	case "quiz":
		if len(spec.Questions) == 0 {
			return nil, errf("quiz 缺少 questions")
		}
		if len(spec.Questions) > 40 {
			return nil, errf("quiz 题目过多（最多 40 题）")
		}
		for i, q := range spec.Questions {
			if strings.TrimSpace(q.Q) == "" {
				return nil, errf("questions[%d] 缺少题目 q", i)
			}
			if len(q.Options) < 2 || len(q.Options) > 8 {
				return nil, errf("questions[%d].options 需要 2–8 个选项", i)
			}
			if q.Answer < 0 || q.Answer >= len(q.Options) {
				return nil, errf("questions[%d].answer 超出选项范围", i)
			}
		}
	case "flashcard":
		if len(spec.Cards) == 0 {
			return nil, errf("flashcard 缺少 cards")
		}
		if len(spec.Cards) > 200 {
			return nil, errf("flashcard 卡片过多（最多 200 张）")
		}
		for i, c := range spec.Cards {
			if strings.TrimSpace(c.Front) == "" || strings.TrimSpace(c.Back) == "" {
				return nil, errf("cards[%d] 需要同时有 front 和 back", i)
			}
		}
	case "compare":
		if len(spec.Options) < 2 || len(spec.Options) > 6 {
			return nil, errf("compare 需要 2–6 个 options")
		}
		if len(spec.Rows) == 0 {
			return nil, errf("compare 缺少 rows")
		}
		if len(spec.Rows) > 40 {
			return nil, errf("compare 行数过多（最多 40 行）")
		}
		for i, r := range spec.Rows {
			if len(r.Values) != len(spec.Options) {
				return nil, errf("rows[%d].values 长度 %d 与 options 长度 %d 不一致", i, len(r.Values), len(spec.Options))
			}
		}
	case "recipe":
		if len(spec.StepsRaw) > 0 {
			if err := json.Unmarshal(spec.StepsRaw, &spec.Steps); err != nil {
				return nil, errf("recipe.steps 格式有误：%s", simplifyJSONErr(err))
			}
		}
		if len(spec.Ingredients) == 0 || len(spec.Steps) == 0 {
			return nil, errf("recipe 需要 ingredients 和 steps")
		}
		if len(spec.Ingredients) > 100 || len(spec.Steps) > 60 {
			return nil, errf("recipe 内容过多")
		}
	case "itinerary":
		if len(spec.DaysRaw) == 0 {
			return nil, errf("itinerary 缺少 days")
		}
		if err := json.Unmarshal(spec.DaysRaw, &spec.Days); err != nil {
			return nil, errf("itinerary.days 格式有误：%s", simplifyJSONErr(err))
		}
		if len(spec.Days) == 0 {
			return nil, errf("itinerary 缺少 days")
		}
		if len(spec.Days) > 30 {
			return nil, errf("itinerary 天数过多（最多 30 天）")
		}
		for i, d := range spec.Days {
			if len(d.Items) == 0 {
				return nil, errf("days[%d] 缺少 items", i)
			}
		}
	case "timer":
		if spec.Seconds <= 0 {
			return nil, errf("timer.seconds 必须大于 0")
		}
		if spec.Seconds > 24*3600 {
			return nil, errf("timer.seconds 最大为 86400（24 小时）")
		}
	case "weather":
		if strings.TrimSpace(spec.Location) == "" {
			return nil, errf("weather 缺少 location（城市名）")
		}
		spec.Unit = strings.ToLower(strings.TrimSpace(spec.Unit))
		if spec.Unit == "" {
			spec.Unit = "celsius"
		}
		if spec.Unit != "celsius" && spec.Unit != "fahrenheit" && spec.Unit != "c" && spec.Unit != "f" {
			return nil, errf("weather.unit 仅支持 celsius 或 fahrenheit")
		}
		if spec.Current == nil {
			return nil, errf("weather 缺少 current（当前天气数据）")
		}
		if len(spec.DaysRaw) > 0 {
			if err := json.Unmarshal(spec.DaysRaw, &spec.WDays); err != nil {
				return nil, errf("weather.days 格式有误：%s", simplifyJSONErr(err))
			}
		}
		if len(spec.WDays) > 10 {
			return nil, errf("weather.days 最多 10 天")
		}
	case "stats":
		if len(spec.ItemsRaw) == 0 {
			return nil, errf("stats 缺少 items")
		}
		if err := json.Unmarshal(spec.ItemsRaw, &spec.Stats); err != nil {
			return nil, errf("stats.items 格式有误：%s", simplifyJSONErr(err))
		}
		if len(spec.Stats) == 0 || len(spec.Stats) > 12 {
			return nil, errf("stats.items 需要 1–12 项")
		}
		for i := range spec.Stats {
			spec.Stats[i].Label = strings.TrimSpace(spec.Stats[i].Label)
			spec.Stats[i].Value = strings.TrimSpace(spec.Stats[i].Value)
			if spec.Stats[i].Label == "" || spec.Stats[i].Value == "" {
				return nil, errf("stats.items[%d] 需要 label 和 value", i)
			}
		}
	case "checklist":
		if len(spec.ItemsRaw) == 0 {
			return nil, errf("checklist 缺少 items")
		}
		if err := json.Unmarshal(spec.ItemsRaw, &spec.Checklist); err != nil {
			return nil, errf("checklist.items 格式有误：%s", simplifyJSONErr(err))
		}
		if len(spec.Checklist) == 0 || len(spec.Checklist) > 100 {
			return nil, errf("checklist.items 需要 1–100 项")
		}
		for i := range spec.Checklist {
			spec.Checklist[i].Text = strings.TrimSpace(spec.Checklist[i].Text)
			if spec.Checklist[i].Text == "" {
				return nil, errf("checklist.items[%d] 缺少 text", i)
			}
		}
	case "wheel":
		if len(spec.Options) == 0 && len(spec.ItemsRaw) > 0 {
			_ = json.Unmarshal(spec.ItemsRaw, &spec.Options)
		}
		if len(spec.Options) < 2 || len(spec.Options) > 16 {
			return nil, errf("wheel.options 需要 2–16 个选项")
		}
		for i := range spec.Options {
			spec.Options[i] = strings.TrimSpace(spec.Options[i])
			if spec.Options[i] == "" {
				return nil, errf("wheel.options[%d] 不能为空", i)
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
			return nil, errf("word 缺少 word 或 words")
		}
		if len(spec.Words) > 100 {
			return nil, errf("word 单词过多（最多 100 个）")
		}
		for i := range spec.Words {
			spec.Words[i].Word = strings.TrimSpace(spec.Words[i].Word)
			spec.Words[i].Meaning = strings.TrimSpace(spec.Words[i].Meaning)
			if spec.Words[i].Word == "" || spec.Words[i].Meaning == "" {
				return nil, errf("words[%d] 需要 word 和 meaning", i)
			}
		}
	case "tutorial":
		if len(spec.StepsRaw) > 0 {
			if err := json.Unmarshal(spec.StepsRaw, &spec.TutorialSteps); err != nil {
				spec.TutorialSteps = nil
				var strSteps []string
				if err2 := json.Unmarshal(spec.StepsRaw, &strSteps); err2 != nil {
					return nil, errf("tutorial.steps 格式有误：%s", simplifyJSONErr(err))
				}
				for _, st := range strSteps {
					spec.TutorialSteps = append(spec.TutorialSteps, cardTutorialStep{Title: st})
				}
			}
		}
		if len(spec.TutorialSteps) == 0 {
			return nil, errf("tutorial 缺少 steps")
		}
		if len(spec.TutorialSteps) > 30 {
			return nil, errf("tutorial 步骤过多（最多 30 步）")
		}
		for i := range spec.TutorialSteps {
			spec.TutorialSteps[i].Title = strings.TrimSpace(spec.TutorialSteps[i].Title)
			if spec.TutorialSteps[i].Title == "" {
				return nil, errf("steps[%d] 缺少 title", i)
			}
		}
	case "poll":
		spec.Question = strings.TrimSpace(spec.Question)
		if len(spec.Options) < 2 || len(spec.Options) > 12 {
			return nil, errf("poll.options 需要 2–12 个选项")
		}
		for i := range spec.Options {
			spec.Options[i] = strings.TrimSpace(spec.Options[i])
			if spec.Options[i] == "" {
				return nil, errf("poll.options[%d] 不能为空", i)
			}
		}
		if len(spec.Votes) > 0 && len(spec.Votes) != len(spec.Options) {
			return nil, errf("poll.votes 长度需要与 options 一致")
		}
		for _, v := range spec.Votes {
			if v < 0 {
				return nil, errf("poll.votes 不能为负数")
			}
		}
	case "rating":
		if len(spec.ItemsRaw) == 0 {
			return nil, errf("rating 缺少 items")
		}
		if err := json.Unmarshal(spec.ItemsRaw, &spec.Ratings); err != nil {
			return nil, errf("rating.items 格式有误：%s", simplifyJSONErr(err))
		}
		if len(spec.Ratings) == 0 || len(spec.Ratings) > 30 {
			return nil, errf("rating.items 需要 1–30 项")
		}
		for i := range spec.Ratings {
			it := &spec.Ratings[i]
			it.Name = strings.TrimSpace(it.Name)
			if it.Name == "" {
				return nil, errf("rating.items[%d] 缺少 name", i)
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
		if len(spec.EventsRaw) == 0 {
			return nil, errf("timeline 缺少 events")
		}
		if err := json.Unmarshal(spec.EventsRaw, &spec.Events); err != nil {
			return nil, errf("timeline.events 格式有误：%s", simplifyJSONErr(err))
		}
		if len(spec.Events) == 0 {
			return nil, errf("timeline 缺少 events")
		}
		if len(spec.Events) > 40 {
			return nil, errf("timeline 事件过多（最多 40 个）")
		}
		for i := range spec.Events {
			spec.Events[i].Title = strings.TrimSpace(spec.Events[i].Title)
			if spec.Events[i].Title == "" {
				return nil, errf("timeline.events[%d] 缺少 title", i)
			}
		}
	case "proscons":
		if len(spec.Pros)+len(spec.Cons) == 0 {
			return nil, errf("proscons 需要 pros 或 cons")
		}
		if len(spec.Pros) > 20 || len(spec.Cons) > 20 {
			return nil, errf("proscons 条目过多（最多各 20 条）")
		}
		for i := range spec.Pros {
			spec.Pros[i] = strings.TrimSpace(spec.Pros[i])
			if spec.Pros[i] == "" {
				return nil, errf("pros[%d] 不能为空", i)
			}
		}
		for i := range spec.Cons {
			spec.Cons[i] = strings.TrimSpace(spec.Cons[i])
			if spec.Cons[i] == "" {
				return nil, errf("cons[%d] 不能为空", i)
			}
		}
	case "faq":
		if len(spec.ItemsRaw) == 0 {
			return nil, errf("faq 缺少 items")
		}
		if err := json.Unmarshal(spec.ItemsRaw, &spec.Faq); err != nil {
			return nil, errf("faq.items 格式有误：%s", simplifyJSONErr(err))
		}
		if len(spec.Faq) == 0 || len(spec.Faq) > 30 {
			return nil, errf("faq.items 需要 1–30 项")
		}
		for i := range spec.Faq {
			spec.Faq[i].Q = strings.TrimSpace(spec.Faq[i].Q)
			spec.Faq[i].A = strings.TrimSpace(spec.Faq[i].A)
			if spec.Faq[i].Q == "" || spec.Faq[i].A == "" {
				return nil, errf("faq.items[%d] 需要 q 和 a", i)
			}
		}
	case "budget":
		if len(spec.ItemsRaw) == 0 {
			return nil, errf("budget 缺少 items")
		}
		if err := json.Unmarshal(spec.ItemsRaw, &spec.Budget); err != nil {
			return nil, errf("budget.items 格式有误：%s", simplifyJSONErr(err))
		}
		if len(spec.Budget) == 0 || len(spec.Budget) > 40 {
			return nil, errf("budget.items 需要 1–40 项")
		}
		for i := range spec.Budget {
			it := &spec.Budget[i]
			it.Label = strings.TrimSpace(it.Label)
			if it.Label == "" {
				return nil, errf("budget.items[%d] 缺少 label", i)
			}
			if math.IsNaN(it.Amount) || math.IsInf(it.Amount, 0) {
				return nil, errf("budget.items[%d].amount 不是有效数字", i)
			}
		}
		if strings.TrimSpace(spec.Unit) == "" {
			spec.Unit = "元"
		}
	case "countdown":
		if len(spec.EventsRaw) > 0 && strings.TrimSpace(string(spec.EventsRaw)) != "null" {
			if err := json.Unmarshal(spec.EventsRaw, &spec.CDEvents); err != nil {
				return nil, errf("countdown.events 格式有误：%s", simplifyJSONErr(err))
			}
		}
		if len(spec.CDEvents) == 0 && strings.TrimSpace(spec.Date) != "" {
			spec.CDEvents = []cardCountdownEvent{{
				Name: strings.TrimSpace(spec.Name), Date: strings.TrimSpace(spec.Date),
				Time: strings.TrimSpace(spec.Time), Start: strings.TrimSpace(spec.Start), Note: strings.TrimSpace(spec.Note),
			}}
		}
		if len(spec.CDEvents) == 0 {
			return nil, errf("countdown 缺少 date 或 events")
		}
		if len(spec.CDEvents) > 12 {
			return nil, errf("countdown 事件过多（最多 12 个）")
		}
		for i := range spec.CDEvents {
			ev := &spec.CDEvents[i]
			ev.Name = strings.TrimSpace(ev.Name)
			ev.Date = strings.TrimSpace(ev.Date)
			ev.Time = strings.TrimSpace(ev.Time)
			ev.Start = strings.TrimSpace(ev.Start)
			ev.Note = strings.TrimSpace(ev.Note)
			if ev.Name == "" {
				if len(spec.CDEvents) == 1 && strings.TrimSpace(spec.Title) != "" {
					ev.Name = strings.TrimSpace(spec.Title)
				} else {
					ev.Name = T("重要日子")
				}
			}
			if len(spec.CDEvents) == 1 && ev.Start == "" && strings.TrimSpace(spec.Start) != "" {
				ev.Start = strings.TrimSpace(spec.Start)
			}
			if len(spec.CDEvents) == 1 && ev.Note == "" && strings.TrimSpace(spec.Note) != "" {
				ev.Note = strings.TrimSpace(spec.Note)
			}
			t, ok := countdownParseDate(ev.Date)
			if !ok {
				return nil, errf("countdown 日期格式应为 YYYY-MM-DD：%s", ev.Date)
			}
			ev.Date = t.Format("2006-01-02")
			if ev.Time != "" {
				if h, m, okc := countdownParseClock(ev.Time); okc {
					ev.Time = fmt.Sprintf("%02d:%02d", h, m)
				} else {
					return nil, errf("countdown 时间格式应为 HH:MM：%s", ev.Time)
				}
			}
			if ev.Start != "" {
				st, okS := countdownParseDate(ev.Start)
				if !okS {
					return nil, errf("countdown 起始日期格式应为 YYYY-MM-DD：%s", ev.Start)
				}
				ev.Start = st.Format("2006-01-02")
			}
		}
	case "palette":
		if len(spec.Colors) < 1 || len(spec.Colors) > 12 {
			return nil, errf("palette.colors 需要 1–12 个颜色")
		}
		for i := range spec.Colors {
			hex, ok := normalizePaletteHex(spec.Colors[i])
			if !ok {
				return nil, errf("palette.colors[%d] 不是有效十六进制色值：%s", i, spec.Colors[i])
			}
			spec.Colors[i] = hex
		}
	case "html":
		spec.HTML = stripHTMLCardFence(spec.HTML)
		if strings.TrimSpace(spec.HTML) == "" {
			return nil, errf("html 缺少 html 字段（请提供自包含的 HTML/CSS/JS 组件片段）")
		}
		if len(spec.HTML) > 160*1024 {
			return nil, errf("html 组件代码过长（最多 160KB）")
		}
		if spec.Height <= 0 {
			spec.Height = 260
		}
		if spec.Height < 120 {
			spec.Height = 120
		}
		if spec.Height > 1200 {
			spec.Height = 1200
		}
	default:
		return nil, errf("未知的卡片类型 %q（支持 quiz、flashcard、compare、recipe、itinerary、timer、weather、stats、checklist、wheel、mortgage、word、tutorial、poll、rating、timeline、proscons、faq、budget、countdown、palette、html）", spec.Type)
	}
	if strings.TrimSpace(spec.Title) == "" {
		spec.Title = map[string]string{
			"quiz": T("随堂测验"), "flashcard": T("记忆卡片"), "compare": T("方案对比"),
			"recipe": T("食谱"), "itinerary": T("行程"), "timer": T("计时器"),
			"weather": T("天气"), "stats": T("数据概览"), "checklist": T("清单"),
			"wheel": T("转盘抽签"), "mortgage": T("房贷计算"), "word": T("单词卡片"),
			"tutorial": T("分步教程"), "poll": T("投票"), "rating": T("评分"),
			"timeline": T("时间线"), "proscons": T("优缺点"), "faq": T("常见问题"),
			"budget": T("预算明细"), "countdown": T("倒数日"), "palette": T("配色卡"),
			"html": T("自定义组件"),
		}[spec.Type]
	}
	return &spec, nil
}

func (a *App) parseCardJob(key, source string) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[card] recovered panic: %v\n%s", r, debug.Stack())
			a.rendererSetStatus(key, rendererErr, T("卡片数据解析失败，可点「让模型修复」重试"))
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
	QuizIndex     int                `json:"quiz_index,omitempty"`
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
		QuizPick: st.quizPick, QuizDone: st.quizDone, QuizIndex: st.quizIndex, FlashFlip: st.flashFlip, FlashIndex: st.flashIndex,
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
	st.quizIndex = 0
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
		a.rendererErrorCard(c, p, e.kind, e.source, T("卡片数据为空"), 0)
		return
	}
	if !st.cardLoaded {
		ps := a.cardStateLoad(e.key)
		st.quizPick, st.quizDone, st.quizIndex, st.flashFlip = ps.QuizPick, ps.QuizDone, ps.QuizIndex, ps.FlashFlip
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
	// HTML components paint their own single-layer frame (heading + sandbox
	// inside one card); wrapping them in the generic card frame would produce
	// three nested borders.
	if spec.Type == "html" {
		a.renderCardHTML(c, p, spec, e, uiKey)
		return
	}
	card := ui.Column(c).Key("card:"+spec.Type+":"+e.key+":"+uiKey).FillWidth().
		Padding(20, 22, 20, 22).Gap(14)
	rendererCardFrame(card, p, 22).Clip()
	if !rendererReduceMotion(c) {
		card.Transition(ui.ElementTransition{
			Duration: 260 * time.Millisecond, Ease: ui.EaseOut,
			Enter: &ui.Motion{Opacity: 0, Y: 8},
		})
	}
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
		case "countdown":
			a.renderCardCountdown(c, p, st, spec)
		case "palette":
			a.renderCardPalette(c, p, st, spec)
		case "html":
			a.renderCardHTML(c, p, spec, e, uiKey)
		}
	})
}

// cardTitleRow is the quiet in-card heading: title left, live status right.
func cardTitleRow(c *ui.Context, p palette, title, meta string) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(0, 32, 0, 0).Children(func() {
		ui.Text(c, title).FontSize(16).FontWeight(630).LetterSpacing(-0.25).TextColor(p.text).Grow(1).MaxLines(1)
		if meta != "" {
			ui.Text(c, meta).FontSize(11.5).FontWeight(520).TextColor(p.muted)
		}
	})
}

func cardProgressBar(c *ui.Context, p palette, frac float32) {
	frac = clampFloat(frac, 0, 1)
	row := ui.Row(c).FillWidth().Height(3).Radius(2).Background(p.surfaceHov).Clip()
	w := row.AnimateTo("pbar", frac, ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut})
	row.Children(func() {
		if w > 0.002 {
			ui.Box(c).Height(3).WidthPercent(w * 100).Background(p.accent).Radius(2)
		}
	})
}

// cardCircleButton renders a minimal circular icon button with hover/press
// feedback for card navigation.
func cardCircleButton(c *ui.Context, p palette, icon *iconDef, label string, rotate float32, enabled bool, onClick func()) {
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
		ic := appIcon(c, icon, 13, col)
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
	total := len(spec.Questions)
	if total == 0 {
		return
	}
	doneCount := len(st.quizDone)
	if st.quizIndex < 0 || st.quizIndex >= total {
		st.quizIndex = 0
	}
	idx := st.quizIndex
	cardTitleRow(c, p, spec.Title, fmt.Sprintf("%d / %d", doneCount, total))
	cardProgressBar(c, p, float32(doneCount)/float32(maxInt(total, 1)))

	drawQuestion := func(qi int) {
		q := spec.Questions[qi]
		ui.Column(c).Key("quiz-q:"+strconv.Itoa(qi)).FillWidth().Gap(8).Padding(2, 0, 2, 0).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(9).Children(func() {
				num := ui.Box(c).Size(21, 21).Radius(7).Center().Background(p.accent.Alpha(0.12))
				num.Children(func() {
					ui.Text(c, strconv.Itoa(qi+1)).FontSize(11).FontWeight(650).TextColor(p.accent)
				})
				ui.Text(c, q.Q).FontSize(14).FontWeight(580).LineHeight(1.55).LetterSpacing(-0.05).
					TextColor(p.text).Grow(1)
			})
			for oi, opt := range q.Options {
				oi, opt := oi, opt
				picked, hasPicked := st.quizPick[qi]
				done := st.quizDone[qi]
				correct := oi == q.Answer
				selected := hasPicked && picked == oi
				bg := ui.Transparent
				fg := p.text
				bd := p.hairline
				switch {
				case done && correct:
					bg, bd = p.ok.Alpha(0.11), p.ok.Alpha(0.42)
				case done && selected && !correct:
					bg, bd = p.danger.Alpha(0.10), p.danger.Alpha(0.42)
				case done:
					fg = p.faint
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
						bd = p.border
					}
				} else {
					row.Cursor(ui.CursorDefault)
				}
				sc := row.AnimateTo("q-press", pressScale(row.Pressed()), motionPress)
				row.Scale(sc, sc).Background(row.AnimateColor("q-bg", bg, rendererHoverDur(c))).
					Border(1, row.AnimateColor("q-bd", bd, rendererHoverDur(c)))
				row.Children(func() {
					// Letter marker keeps options scannable without heavy chrome.
					marker := ui.Box(c).Size(20, 20).Radius(10).Center()
					if p.paper {
						handOutline(marker, p, 10, 0xCA72, handLineNormal)
					} else {
						marker.Border(1, pickColor(done && correct, p.ok.Alpha(0.6), p.borderStrong))
					}
					if selected {
						marker.Background(pickColor(done && correct, p.ok, pickColor(done, p.danger, p.accent)))
					}
					marker.Children(func() {
						letterCol := p.faint
						if selected {
							letterCol = p.inverseText
						} else if done && correct {
							letterCol = p.ok
						}
						ui.Text(c, string(rune('A'+oi))).FontSize(10).FontWeight(640).TextColor(letterCol)
					})
					ui.Text(c, opt).FontSize(13).LineHeight(1.5).TextColor(pickColor(done && !correct && !selected, p.faint, fg)).Grow(1)
					if done && correct {
						appIcon(c, iconCheck, 14, p.ok)
					} else if done && selected && !correct {
						appIcon(c, iconX, 13, p.danger)
					}
				})
			}
			if st.quizDone[qi] {
				picked := st.quizPick[qi]
				ok := picked == q.Answer
				col := pickColor(ok, p.ok, p.danger)
				msg := T("回答正确")
				if !ok {
					msg = fmt.Sprintf(T("正确答案是 %s · %s"), string(rune('A'+q.Answer)), q.Options[q.Answer])
				}
				ui.Column(c).FillWidth().Background(col.Alpha(0.075)).Radius(12).
					Padding(10, 12, 10, 12).Gap(3).Children(func() {
					ui.Text(c, msg).FontSize(12).FontWeight(580).TextColor(col)
					if strings.TrimSpace(q.Explain) != "" {
						ui.Text(c, q.Explain).FontSize(12).LineHeight(1.55).TextColor(p.muted)
					}
				})
			}
		})
	}

	if total == 1 {
		drawQuestion(0)
	} else {
		// One question per page, flipped with the arrow buttons below.
		page := ui.Column(c).Key("quiz-page:" + strconv.Itoa(idx)).FillWidth()
		if !rendererReduceMotion(c) {
			page.Transition(ui.ElementTransition{
				Duration: 180 * time.Millisecond, Ease: ui.EaseOut,
				Enter: &ui.Motion{Opacity: 0, Y: 6}, Exit: &ui.Motion{Opacity: 0},
				ExitDuration: 110 * time.Millisecond, Position: true, Size: true,
			})
		}
		page.Children(func() {
			drawQuestion(idx)
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			cardCircleButton(c, p, iconChevron, T("上一题"), 180, idx > 0, func() {
				if st.quizIndex > 0 {
					st.quizIndex--
					a.cardStateSave(st.cardHash, st)
					a.redraw()
				}
			})
			ui.Spacer(c)
			if total <= 16 {
				for i := 0; i < total; i++ {
					dotCol := p.border
					if i == idx {
						dotCol = p.accent
					} else if st.quizDone[i] {
						dotCol = p.muted
					}
					ui.Box(c).Width(6).Height(6).Radius(3).Background(dotCol)
				}
			}
			ui.Spacer(c)
			cardCircleButton(c, p, iconChevron, T("下一题"), 0, idx < total-1, func() {
				if st.quizIndex < total-1 {
					st.quizIndex++
					a.cardStateSave(st.cardHash, st)
					a.redraw()
				}
			})
		})
	}
	if doneCount > 0 {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			softButton(c, p, T("重新作答"), false, func() {
				st.quizPick = map[int]int{}
				st.quizDone = map[int]bool{}
				st.quizIndex = 0
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
			ui.Spacer(c)
			if doneCount == total {
				ui.Text(c, T("全部完成")).FontSize(12).FontWeight(580).TextColor(p.ok)
			}
		})
	}
}

// ---- flashcard -------------------------------------------------------------

func (a *App) renderCardFlash(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec, expanded bool) {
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
	caption := T("正面")
	if flipped {
		text = cardData.Back
		caption = T("背面")
	}
	cardTitleRow(c, p, spec.Title, fmt.Sprintf("%d / %d", idx+1, len(spec.Cards)))

	face := ui.Column(c).Key("flash-face:"+strconv.Itoa(idx)+":"+strconv.Itoa(boolInt(flipped))).
		FillWidth().MinHeight(float32(ifElseInt(expanded, 220, 168))).Radius(16).
		Background(p.surfaceHov).Padding(22, 24, 22, 24).Center().Gap(10).
		Cursor(ui.CursorPointer).Label(T("翻转卡片"))
	if p.paper {
		face.Background(p.noteButter.Alpha(0.55))
		handOutline(face, p, 16, 0xCA50, handLineNormal)
	} else {
		face.Border(1, p.hairline)
	}
	face.OnClick(func() {
		st.flashFlip[idx] = !st.flashFlip[idx]
		a.cardStateSave(st.cardHash, st)
		a.redraw()
	})
	face.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: p.accent.Alpha(0.07), At: 0}, {Color: ui.Transparent, At: 0.72},
	}})
	if !rendererReduceMotion(c) {
		face.Transition(ui.ElementTransition{
			Duration: 180 * time.Millisecond, Ease: ui.EaseOut,
			Enter: &ui.Motion{Opacity: 0, Scale: 0.985}, Exit: &ui.Motion{Opacity: 0},
			ExitDuration: 110 * time.Millisecond, Position: true, Size: true,
		})
	}
	face.Children(func() {
		ui.Text(c, caption).FontSize(10.5).FontWeight(580).LetterSpacing(0.6).TextColor(p.accent.Alpha(0.85))
		ui.Text(c, text).FontSize(17).LineHeight(1.55).LetterSpacing(-0.1).TextColor(p.text).TextAlign(ui.Center)
		ui.Text(c, T("点击翻转")).FontSize(10.5).TextColor(p.faint)
	})
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		cardCircleButton(c, p, iconChevron, T("上一张"), 180, idx > 0, func() {
			if st.flashIndex > 0 {
				st.flashIndex--
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			}
		})
		ui.Spacer(c)
		if len(spec.Cards) <= 16 {
			for i := range spec.Cards {
				dotCol := p.border
				if i == idx {
					dotCol = p.accent
				} else if st.flashFlip[i] {
					dotCol = p.muted
				}
				ui.Box(c).Width(6).Height(6).Radius(3).Background(dotCol)
			}
		}
		ui.Spacer(c)
		cardCircleButton(c, p, iconChevron, T("下一张"), 0, idx < len(spec.Cards)-1, func() {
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
	cardTitleRow(c, p, spec.Title, fmt.Sprintf(T("%d 项对比"), len(spec.Rows)))
	// Wide comparisons (5–6 columns) tighten gutters and type slightly so all
	// columns remain legible instead of overflowing or wrapping every word.
	labelW := float32(82)
	gap := float32(12)
	padX := float32(14)
	headSz := float32(13)
	cellSz := float32(12.5)
	labelSz := float32(12)
	if len(spec.Options) >= 5 {
		labelW, gap, padX = 60, 8, 10
		headSz, cellSz, labelSz = 11.5, 11.5, 11
	}
	table := ui.Column(c).FillWidth().Radius(14).Clip()
	if p.paper {
		handOutline(table, p, 14, 0xCA51, handLineNormal)
	} else {
		table.Border(1, p.hairline)
	}
	table.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Background(p.surfaceHov).
			Padding(11, padX, 11, padX).Gap(gap).Children(func() {
			ui.Text(c, T("对比项")).FontSize(labelSz).FontWeight(520).TextColor(p.faint).Width(labelW)
			for i, opt := range spec.Options {
				ui.Column(c).Key("cmp-h:" + strconv.Itoa(i)).Grow(1).Basis(0).Children(func() {
					ui.Text(c, opt).FontSize(headSz).FontWeight(630).LetterSpacing(-0.1).LineHeight(1.4).TextColor(p.text)
				})
			}
		})
		for ri, row := range spec.Rows {
			ri, row := ri, row
			ui.Column(c).Key("cmp-r:" + strconv.Itoa(ri)).FillWidth().Children(func() {
				ui.Box(c).Height(1).FillWidth().Background(p.hairline)
				body := ui.Row(c).Key("cmp-row:"+strconv.Itoa(ri)).FillWidth().AlignItems(ui.Start).
					Padding(11, padX, 11, padX).Gap(gap)
				bgT := ui.Transparent
				if body.Hovered() {
					bgT = p.surfaceHov.Alpha(0.55)
				}
				body.Background(body.AnimateColor("cmp-bg", bgT, rendererHoverDur(c)))
				body.Children(func() {
					ui.Column(c).Width(labelW).Children(func() {
						ui.Text(c, row.Label).FontSize(labelSz).FontWeight(550).LineHeight(1.45).TextColor(p.muted)
					})
					for vi, val := range row.Values {
						ui.Column(c).Key("cmp-v:" + strconv.Itoa(ri) + ":" + strconv.Itoa(vi)).Grow(1).Basis(0).Children(func() {
							ui.Text(c, val).FontSize(cellSz).LineHeight(1.55).TextColor(p.text)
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
	cardTitleRow(c, p, spec.Title, "")
	if spec.Time != "" || spec.Servings != "" {
		ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
			for _, chip := range []struct{ k, v string }{{T("时间"), spec.Time}, {T("份量"), spec.Servings}} {
				if chip.v == "" {
					continue
				}
				ui.Row(c).Height(26).Padding(0, 10).Radius(13).AlignItems(ui.Center).Gap(5).
					Background(p.surfaceHov).Children(func() {
					ui.Text(c, chip.k).FontSize(10.5).TextColor(p.faint)
					ui.Text(c, chip.v).FontSize(11.5).FontWeight(560).TextColor(p.text)
				})
			}
		})
	}
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		cardSectionCaption(c, p, T("食材"))
		for i, ing := range spec.Ingredients {
			i, ing := i, ing
			checked := st.checks[i]
			row := ui.Row(c).Key("ing:"+strconv.Itoa(i)).FillWidth().Padding(7, 8, 7, 8).Radius(10).
				AlignItems(ui.Center).Gap(9).Cursor(ui.CursorPointer).Label(ing.Name).OnClick(func() {
				st.checks[i] = !st.checks[i]
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
			bgT := ui.Transparent
			if row.Hovered() {
				bgT = p.surfaceHov
			}
			row.Background(row.AnimateColor("ing-bg", bgT, rendererHoverDur(c))).Children(func() {
				box := ui.Box(c).Size(17, 17).Radius(9).Center()
				if p.paper {
					style := handLineNormal
					if checked {
						style = handLineAccent
					}
					handOutline(box, p, 9, handSeed("ing:"+ing.Name), style)
				} else {
					box.Border(1, pickColor(checked, p.accent, p.borderStrong))
				}
				if checked {
					box.Background(p.accent)
					box.Children(func() {
						appIcon(c, iconCheck, 10, p.inverseText)
					})
				}
				ui.Text(c, ing.Name).FontSize(13).TextColor(pickColor(checked, p.faint, p.text)).Grow(1)
				ui.Text(c, ing.Amount).FontSize(12).FontWeight(520).TextColor(p.muted)
			})
		}
	})
	ui.Column(c).FillWidth().Gap(9).Children(func() {
		cardSectionCaption(c, p, T("步骤"))
		for i, step := range spec.Steps {
			ui.Row(c).Key("step:" + strconv.Itoa(i)).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
				badge := ui.Box(c).Size(22, 22).Radius(11).Background(p.accent.Alpha(0.12)).Center()
				badge.Children(func() {
					ui.Text(c, strconv.Itoa(i+1)).FontSize(11).FontWeight(650).TextColor(p.accent)
				})
				ui.Column(c).Grow(1).Children(func() {
					ui.Text(c, step).FontSize(13).LineHeight(1.6).TextColor(p.text)
				})
			})
		}
	})
}

func cardSectionCaption(c *ui.Context, p palette, text string) {
	ui.Text(c, text).FontSize(11).FontWeight(600).LetterSpacing(0.4).TextColor(p.faint).Padding(0, 2, 4, 2)
}

// ---- itinerary -------------------------------------------------------------

func (a *App) renderCardItinerary(c *ui.Context, p palette, spec *cardSpec) {
	cardTitleRow(c, p, spec.Title, fmt.Sprintf(T("%d 天"), len(spec.Days)))
	for di, day := range spec.Days {
		di, day := di, day
		ui.Column(c).Key("itin-day:" + strconv.Itoa(di)).FillWidth().Gap(2).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(0, 0, 4, 0).Children(func() {
				ui.Row(c).Height(24).Padding(0, 10).Radius(12).AlignItems(ui.Center).
					Background(p.accent.Alpha(0.12)).Children(func() {
					ui.Text(c, day.Day).FontSize(11.5).FontWeight(620).TextColor(p.accent)
				})
				ui.Box(c).Height(1).Grow(1).Background(p.hairline)
			})
			for ii, item := range day.Items {
				ii, item := ii, item
				row := ui.Column(c).Key("itin-item:" + strconv.Itoa(di) + ":" + strconv.Itoa(ii)).FillWidth()
				row.Children(func() {
					if ii > 0 {
						ui.Box(c).Height(1).FillWidth().Background(p.hairline).Margin(0, 0, 0, 52)
					}
					ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(12).Padding(10, 0, 10, 0).Children(func() {
						ui.Column(c).Width(40).Padding(1, 0, 0, 0).Children(func() {
							ui.Text(c, item.Time).FontSize(11.5).FontWeight(580).TextColor(p.muted)
						})
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							ui.Text(c, item.Title).FontSize(13.5).FontWeight(570).LineHeight(1.45).TextColor(p.text)
							if strings.TrimSpace(item.Note) != "" {
								ui.Text(c, item.Note).FontSize(12).LineHeight(1.55).TextColor(p.muted)
							}
						})
					})
				})
			}
		})
	}
}

// ---- timer -----------------------------------------------------------------

func (a *App) renderCardTimer(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	now := time.Now().UnixMilli()
	remaining := spec.Seconds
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
					Title: T("计时结束 · ") + spec.Title,
					Body: T("时间到了") + func() string {
						if spec.Note != "" {
							return "：" + spec.Note
						}
						return ""
					}(),
				})
				go func() { _ = n.Show() }()
			}
		} else {
			c.After(250 * time.Millisecond)
		}
	}
	mm := remaining / 60
	ss := remaining % 60
	clock := fmt.Sprintf("%02d:%02d", mm, ss)
	finished := remaining == 0
	frac := float32(remaining) / float32(maxInt(spec.Seconds, 1))
	cardTitleRow(c, p, spec.Title, T("系统通知"))

	ui.Column(c).FillWidth().Center().Padding(4, 0, 4, 0).Children(func() {
		stack := ui.Column(c).Key("timer-stack").Width(196).Height(196)
		stack.Children(func() {
			ring := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
			ring.Draw(func(pt *ui.Painter, r ui.Rect) {
				cx, cy := r.X+r.W/2, r.Y+r.H/2
				rad := minFloat32(r.W, r.H)/2 - 5
				var track ui.Path
				track.Circle(cx, cy, rad)
				pt.StrokePath(&track, 5, p.surfaceHov)
				if frac > 0 {
					var arc ui.Path
					arc.Circle(cx, cy, rad)
					col := p.accent
					if st.timerRun {
						col = p.accent
					} else if finished {
						col = p.ok
					} else {
						col = p.accent.Alpha(0.65)
					}
					pt.StrokePath(arc.Trim(0, frac), 5, col)
				}
			})
			center := ui.Column(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().Gap(5)
			center.Children(func() {
				ui.Text(c, clock).FontSize(44).FontWeight(600).LetterSpacing(-0.8).LineHeight(1).TextColor(p.text)
				if finished {
					ui.Text(c, T("计时完成")).FontSize(12).FontWeight(580).TextColor(p.ok)
				} else if spec.Note != "" {
					ui.Text(c, spec.Note).FontSize(11.5).LineHeight(1.45).TextColor(p.muted).MaxLines(2).TextAlign(ui.Center)
				}
			})
		})
	})
	ui.Column(c).FillWidth().Center().Gap(10).Children(func() {
		label := T("开始")
		if st.timerRun {
			label = T("暂停")
		} else if finished {
			label = T("重新开始")
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			softButton(c, p, label, true, func() {
				if st.timerRun {
					st.timerRun = false
					st.timerRemain = remaining
					st.timerEnd = 0
				} else {
					if remaining <= 0 {
						remaining = spec.Seconds
					}
					st.timerRun = true
					st.timerNotified = false
					st.timerRemain = 0
					st.timerEnd = time.Now().UnixMilli() + int64(remaining)*1000
				}
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
			softButton(c, p, T("重置"), false, func() {
				st.timerRun = false
				st.timerEnd = 0
				st.timerRemain = 0
				st.timerNotified = false
				a.resetCardState(st.cardHash)
				st.cardLoaded = true
				a.redraw()
			})
		})
	})
}

// ---- stats -----------------------------------------------------------------

func (a *App) renderCardStats(c *ui.Context, p palette, spec *cardSpec) {
	cardTitleRow(c, p, spec.Title, fmt.Sprintf(T("%d 项指标"), len(spec.Stats)))
	n := len(spec.Stats)
	cols := 1
	if n > 1 {
		cols = 2
	}
	rows := (n + cols - 1) / cols
	ui.Column(c).FillWidth().Children(func() {
		for r := 0; r < rows; r++ {
			if r > 0 {
				ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			}
			ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
				for cc := 0; cc < cols; cc++ {
					idx := r*cols + cc
					if idx >= n {
						ui.Box(c).Grow(1)
						continue
					}
					if cc > 0 {
						ui.Box(c).Width(1).Background(p.hairline)
					}
					it := spec.Stats[idx]
					cell := ui.Column(c).Key("stat:"+strconv.Itoa(idx)).Grow(1).Gap(4).
						Padding(14, 14, 14, 14)
					cell.Children(func() {
						ui.Text(c, it.Label).FontSize(11.5).FontWeight(540).LetterSpacing(0.1).TextColor(p.muted)
						ui.Row(c).AlignItems(ui.Baseline).Gap(4).Children(func() {
							ui.Text(c, it.Value).FontSize(30).FontWeight(640).LetterSpacing(-0.7).LineHeight(1.1).TextColor(p.text)
							if strings.TrimSpace(it.Unit) != "" {
								ui.Text(c, it.Unit).FontSize(12).FontWeight(560).TextColor(p.muted)
							}
						})
						if strings.TrimSpace(it.Note) != "" {
							ui.Text(c, it.Note).FontSize(11.5).LineHeight(1.45).TextColor(p.faint)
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
	cardTitleRow(c, p, spec.Title, fmt.Sprintf("%d / %d", done, len(spec.Checklist)))
	cardProgressBar(c, p, float32(done)/float32(maxInt(len(spec.Checklist), 1)))

	ui.Column(c).FillWidth().Gap(2).Children(func() {
		for i, it := range spec.Checklist {
			i, it := i, it
			checked := st.checks[i]
			row := ui.Row(c).Key("chk:"+strconv.Itoa(i)).FillWidth().Padding(9, 8, 9, 8).Radius(11).
				AlignItems(ui.Center).Gap(11).Cursor(ui.CursorPointer).Label(it.Text).OnClick(func() {
				st.checks[i] = !checked
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
			bgT := ui.Transparent
			if row.Hovered() {
				bgT = p.surfaceHov
			}
			row.Background(row.AnimateColor("chk-bg", bgT, rendererHoverDur(c))).Children(func() {
				box := ui.Box(c).Size(19, 19).Radius(10).Center()
				if p.paper {
					style := handLineNormal
					if checked {
						style = handLineAccent
					}
					handOutline(box, p, 10, handSeed("chk:"+it.Text), style)
				} else {
					box.Border(1, pickColor(checked, p.accent, p.borderStrong))
				}
				if checked {
					box.Background(p.accent)
					box.Children(func() {
						appIcon(c, iconCheck, 11, p.inverseText)
					})
				}
				ui.Text(c, it.Text).FontSize(13.5).LineHeight(1.5).TextColor(pickColor(checked, p.faint, p.text)).Grow(1)
			})
		}
	})
	if done > 0 {
		ui.Row(c).FillWidth().Children(func() {
			softButton(c, p, T("清空勾选"), false, func() {
				st.checks = map[int]bool{}
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
			ui.Spacer(c)
			if done == len(spec.Checklist) {
				ui.Text(c, T("全部完成")).FontSize(12).FontWeight(580).TextColor(p.ok)
			}
		})
	}
}
