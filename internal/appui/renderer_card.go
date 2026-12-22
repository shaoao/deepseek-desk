package appui

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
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
	Steps       []string           `json:"steps"`
	Days        []cardItineraryDay `json:"days"`
	Seconds     int                `json:"seconds"`
	Note        string             `json:"note"`
}

func cardParse(source string) (*cardSpec, error) {
	var spec cardSpec
	if err := json.Unmarshal([]byte(source), &spec); err != nil {
		return nil, fmt.Errorf("JSON 格式或字段类型有误：%s", simplifyJSONErr(err))
	}
	spec.Type = strings.ToLower(strings.TrimSpace(spec.Type))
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
		if len(spec.Options) < 2 || len(spec.Options) > 4 {
			return nil, fmt.Errorf("compare 需要 2–4 个 options")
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
		if len(spec.Ingredients) == 0 || len(spec.Steps) == 0 {
			return nil, fmt.Errorf("recipe 需要 ingredients 和 steps")
		}
		if len(spec.Ingredients) > 100 || len(spec.Steps) > 60 {
			return nil, fmt.Errorf("recipe 内容过多")
		}
	case "itinerary":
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
	default:
		return nil, fmt.Errorf("未知的卡片类型 %q（支持 quiz、flashcard、compare、recipe、itinerary、timer）", spec.Type)
	}
	if strings.TrimSpace(spec.Title) == "" {
		spec.Title = map[string]string{
			"quiz": "随堂测验", "flashcard": "记忆卡片", "compare": "方案对比",
			"recipe": "食谱", "itinerary": "行程", "timer": "计时器",
		}[spec.Type]
	}
	return &spec, nil
}

func (a *App) parseCardJob(key, source string) {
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
	QuizPick      map[int]int  `json:"quiz_pick,omitempty"`
	QuizDone      map[int]bool `json:"quiz_done,omitempty"`
	FlashFlip     map[int]bool `json:"flash_flip,omitempty"`
	FlashIndex    int          `json:"flash_index,omitempty"`
	Checks        map[int]bool `json:"checks,omitempty"`
	TimerRun      bool         `json:"timer_run,omitempty"`
	TimerEnd      int64        `json:"timer_end,omitempty"`
	TimerRemain   int          `json:"timer_remain,omitempty"`
	TimerNotified bool         `json:"timer_notified,omitempty"`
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
		st.cardLoaded = true
	}
	st.cardHash = e.key
	ui.Column(c).FillWidth().Padding(2, 14, 14, 14).Gap(10).Children(func() {
		// Card title row.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, spec.Title).FontSize(14).FontWeight(620).TextColor(p.text)
			ui.Spacer(c)
			switch spec.Type {
			case "quiz":
				done := len(st.quizDone)
				ui.Text(c, fmt.Sprintf("已完成 %d / %d", done, len(spec.Questions))).FontSize(11.5).TextColor(p.muted)
			case "flashcard":
				ui.Text(c, fmt.Sprintf("%d / %d", st.flashIndex+1, len(spec.Cards))).FontSize(11.5).TextColor(p.muted)
			case "timer":
				ui.Text(c, "到时发送系统通知").FontSize(11).TextColor(p.faint)
			}
		})
		switch spec.Type {
		case "quiz":
			a.renderCardQuiz(c, p, st, spec)
		case "flashcard":
			a.renderCardFlash(c, p, st, spec)
		case "compare":
			a.renderCardCompare(c, p, spec)
		case "recipe":
			a.renderCardRecipe(c, p, st, spec)
		case "itinerary":
			a.renderCardItinerary(c, p, spec)
		case "timer":
			a.renderCardTimer(c, p, st, spec)
		}
	})
}

func cardOptionRow(c *ui.Context, p palette, key, text string, bg, fg, border ui.Color, onClick func()) ui.Element {
	row := ui.Row(c).Key(key).FillWidth().Padding(9, 11, 9, 11).Radius(10).Gap(8).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(text).OnClick(onClick)
	bgC := row.AnimateColor("opt-bg", bg, rendererHoverDur(c))
	fgC := row.AnimateColor("opt-fg", fg, rendererHoverDur(c))
	bdC := row.AnimateColor("opt-bd", border, rendererHoverDur(c))
	row.Background(bgC).Border(1, bdC).Children(func() {
		ui.Text(c, text).FontSize(12.5).LineHeight(1.45).TextColor(fgC)
	})
	return row
}

func (a *App) renderCardQuiz(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	if st.quizPick == nil {
		st.quizPick = map[int]int{}
	}
	if st.quizDone == nil {
		st.quizDone = map[int]bool{}
	}
	for qi, q := range spec.Questions {
		qi, q := qi, q
		ui.Column(c).Key("quiz-q:"+strconv.Itoa(qi)).FillWidth().Padding(2, 0, 6, 0).Gap(6).Children(func() {
			ui.Text(c, fmt.Sprintf("%d. %s", qi+1, q.Q)).FontSize(12.5).FontWeight(560).
				LineHeight(1.5).TextColor(p.text)
			picked := st.quizPick[qi]
			done := st.quizDone[qi]
			for oi, opt := range q.Options {
				oi, opt := oi, opt
				bg, fg, bd := p.bg, p.text, p.border
				mark := ""
				if done {
					switch {
					case oi == q.Answer:
						bg, fg, bd = p.ok.Alpha(0.12), p.text, p.ok.Alpha(0.55)
						mark = "✓ "
					case oi == picked:
						bg, fg, bd = p.danger.Alpha(0.10), p.text, p.danger.Alpha(0.55)
						mark = "✕ "
					}
				}
				_ = cardOptionRow(c, p, "quiz-opt:"+strconv.Itoa(qi)+":"+strconv.Itoa(oi), mark+opt, bg, fg, bd, func() {
					if st.quizDone[qi] {
						return
					}
					st.quizPick[qi] = oi
					st.quizDone[qi] = true
					a.cardStateSave(st.cardHash, st)
					a.redraw()
				})
			}
			if done {
				ok := picked == q.Answer
				msg := "回答正确"
				col := p.ok
				if !ok {
					msg = fmt.Sprintf("回答错误，正确答案是：%s", q.Options[q.Answer])
					col = p.danger
				}
				ui.Column(c).FillWidth().Background(col.Alpha(0.08)).Radius(8).Padding(7, 10, 7, 10).Gap(3).Children(func() {
					ui.Text(c, msg).FontSize(11.5).FontWeight(560).TextColor(col)
					if strings.TrimSpace(q.Explain) != "" {
						ui.Text(c, q.Explain).FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
					}
				})
			}
		})
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		if len(st.quizDone) > 0 {
			softButton(c, p, "重新作答", false, func() {
				st.quizPick = map[int]int{}
				st.quizDone = map[int]bool{}
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
		}
		ui.Spacer(c)
		if len(st.quizDone) == len(spec.Questions) {
			ui.Text(c, "全部完成 🎉").FontSize(12).FontWeight(560).TextColor(p.ok)
		}
	})
}

func (a *App) renderCardFlash(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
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
	label := "点击查看背面"
	if flipped {
		text = cardData.Back
		label = "点击回到正面"
	}
	face := ui.Column(c).Key("flash-card").FillWidth().MinHeight(126).Background(p.codeBg).
		Border(1, p.border).Radius(14).Padding(18, 18, 18, 18).Center().Gap(8).
		Cursor(ui.CursorPointer).Label(label).OnClick(func() {
		st.flashFlip[idx] = !st.flashFlip[idx]
		a.cardStateSave(st.cardHash, st)
		a.redraw()
	})
	tr := ui.ElementTransition{Animation: &motionFade, Enter: &ui.Motion{Opacity: 0}, Position: true}
	if rendererReduceMotion(c) {
		tr.Animation = nil
	}
	face.Transition(tr)
	face.Children(func() {
		ui.Text(c, label).FontSize(10.5).TextColor(p.faint)
		ui.Text(c, text).FontSize(14).LineHeight(1.6).TextColor(p.text)
	})
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		softButton(c, p, "上一张", false, func() {
			if st.flashIndex > 0 {
				st.flashIndex--
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			}
		})
		ui.Spacer(c)
		for i := range spec.Cards {
			if len(spec.Cards) > 16 {
				break
			}
			dotCol := p.border
			if i == idx {
				dotCol = p.accent
			} else if st.flashFlip[i] {
				dotCol = p.muted
			}
			ui.Box(c).Width(6).Height(6).Radius(3).Background(dotCol)
		}
		ui.Spacer(c)
		softButton(c, p, "下一张", true, func() {
			if st.flashIndex < len(spec.Cards)-1 {
				st.flashIndex++
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			}
		})
	})
}

func (a *App) renderCardCompare(c *ui.Context, p palette, spec *cardSpec) {
	table := ui.Column(c).FillWidth().Border(1, p.border).Radius(12).Clip()
	table.Children(func() {
		// Header
		ui.Row(c).FillWidth().AlignItems(ui.Start).Background(p.surfaceHov).Padding(9, 10, 9, 10).Gap(10).Children(func() {
			ui.Text(c, "").Width(72).FontSize(11).TextColor(p.faint)
			for i, opt := range spec.Options {
				ui.Column(c).Key("cmp-h:" + strconv.Itoa(i)).Grow(1).Children(func() {
					ui.Text(c, opt).FontSize(12).FontWeight(620).LineHeight(1.45).TextColor(p.text)
				})
			}
		})
		for ri, row := range spec.Rows {
			ri, row := ri, row
			ui.Column(c).Key("cmp-r:" + strconv.Itoa(ri)).FillWidth().Children(func() {
				ui.Box(c).Height(1).FillWidth().Background(p.hairline)
				ui.Row(c).FillWidth().AlignItems(ui.Start).Padding(9, 10, 9, 10).Gap(10).Children(func() {
					ui.Column(c).Width(72).Children(func() {
						ui.Text(c, row.Label).FontSize(11.5).FontWeight(560).LineHeight(1.45).TextColor(p.muted)
					})
					for vi, val := range row.Values {
						ui.Column(c).Key("cmp-v:" + strconv.Itoa(ri) + ":" + strconv.Itoa(vi)).Grow(1).Children(func() {
							ui.Text(c, val).FontSize(12).LineHeight(1.5).TextColor(p.text)
						})
					}
				})
			})
		}
	})
}

func (a *App) renderCardRecipe(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	if st.checks == nil {
		st.checks = map[int]bool{}
	}
	if spec.Time != "" || spec.Servings != "" {
		ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
			for _, chip := range []struct{ k, v string }{{"时间", spec.Time}, {"份量", spec.Servings}} {
				if chip.v == "" {
					continue
				}
				ui.Row(c).Height(24).Padding(0, 9).Radius(12).AlignItems(ui.Center).Gap(4).
					Background(p.surfaceHov).Children(func() {
					ui.Text(c, chip.k).FontSize(10.5).TextColor(p.faint)
					ui.Text(c, chip.v).FontSize(11.5).FontWeight(540).TextColor(p.muted)
				})
			}
		})
	}
	ui.Column(c).FillWidth().Gap(1).Children(func() {
		ui.Text(c, "食材").FontSize(12).FontWeight(600).TextColor(p.muted)
		for i, ing := range spec.Ingredients {
			i, ing := i, ing
			checked := st.checks[i]
			row := ui.Row(c).Key("ing:"+strconv.Itoa(i)).FillWidth().Padding(6, 8, 6, 8).Radius(8).
				AlignItems(ui.Center).Gap(8).Cursor(ui.CursorPointer).OnClick(func() {
				st.checks[i] = !st.checks[i]
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
			bgT := ui.Transparent
			if row.Hovered() {
				bgT = p.surfaceHov
			}
			row.Background(row.AnimateColor("ing-bg", bgT, rendererHoverDur(c))).Children(func() {
				box := ui.Box(c).Size(14, 14).Radius(4).Border(1, p.borderStrong).Center()
				if checked {
					box.Background(p.accent)
					ui.Icon(c, iconCheck).Size(9, 9).TextColor(p.inverseText)
				}
				txt := ing.Name
				col := p.text
				if checked {
					col = p.faint
				}
				ui.Text(c, txt).FontSize(12.5).TextColor(col)
				ui.Spacer(c)
				ui.Text(c, ing.Amount).FontSize(12).TextColor(p.muted)
			})
		}
	})
	ui.Column(c).FillWidth().Gap(6).Padding(4, 0, 0, 0).Children(func() {
		ui.Text(c, "步骤").FontSize(12).FontWeight(600).TextColor(p.muted)
		for i, step := range spec.Steps {
			ui.Row(c).Key("step:" + strconv.Itoa(i)).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
				badge := ui.Box(c).Size(20, 20).Radius(10).Background(p.accent.Alpha(0.14)).Center()
				badge.Children(func() {
					ui.Text(c, strconv.Itoa(i+1)).FontSize(11).FontWeight(620).TextColor(p.accent)
				})
				ui.Column(c).Grow(1).Padding(0, 0, 0, 0).Children(func() {
					ui.Text(c, step).FontSize(12.5).LineHeight(1.55).TextColor(p.text)
				})
			})
		}
	})
}

func (a *App) renderCardItinerary(c *ui.Context, p palette, spec *cardSpec) {
	for di, day := range spec.Days {
		di, day := di, day
		ui.Column(c).Key("itin-day:" + strconv.Itoa(di)).FillWidth().Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Row(c).Height(22).Padding(0, 9).Radius(11).AlignItems(ui.Center).
					Background(p.accent.Alpha(0.14)).Children(func() {
					ui.Text(c, day.Day).FontSize(11).FontWeight(620).TextColor(p.accent)
				})
			})
			for ii, item := range day.Items {
				ii, item := ii, item
				ui.Row(c).Key("itin-item:" + strconv.Itoa(di) + ":" + strconv.Itoa(ii)).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
					ui.Column(c).Width(48).Padding(1, 0, 0, 0).Children(func() {
						ui.Text(c, item.Time).FontSize(11.5).FontWeight(560).TextColor(p.muted)
					})
					ui.Column(c).Grow(1).Gap(8).Children(func() {
						ui.Box(c).Size(8, 8).Radius(4).Background(p.accent).Margin(0, 0, 0, 1)
						ui.Column(c).FillWidth().Background(p.codeBg).Radius(10).Padding(9, 11, 9, 11).Gap(3).Children(func() {
							ui.Text(c, item.Title).FontSize(12.5).FontWeight(560).LineHeight(1.45).TextColor(p.text)
							if strings.TrimSpace(item.Note) != "" {
								ui.Text(c, item.Note).FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
							}
						})
					})
				})
			}
		})
	}
}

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
					Title: "计时结束 · " + spec.Title,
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
			c.After(250 * time.Millisecond)
		}
	}
	mm := remaining / 60
	ss := remaining % 60
	clock := fmt.Sprintf("%02d:%02d", mm, ss)
	finished := remaining == 0
	ui.Column(c).FillWidth().Center().Gap(10).Padding(8, 0, 8, 0).Children(func() {
		ui.Text(c, clock).FontSize(40).FontWeight(620).LetterSpacing(1).TextColor(p.text)
		if spec.Note != "" {
			ui.Text(c, spec.Note).FontSize(12).LineHeight(1.5).TextColor(p.muted)
		}
		if finished {
			ui.Text(c, "计时完成").FontSize(12).FontWeight(560).TextColor(p.ok)
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			label := "开始"
			if st.timerRun {
				label = "暂停"
			} else if finished {
				label = "重新开始"
			}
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
			softButton(c, p, "重置", false, func() {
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
