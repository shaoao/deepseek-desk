package appui

import (
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// ---- wheel (转盘抽签) --------------------------------------------------------

func renderCardWheelWedge(cx, cy, r, a0, a1 float32) *ui.Path {
	p := &ui.Path{}
	p.MoveTo(cx, cy)
	p.LineTo(cx+r*float32(math.Cos(float64(a0))), cy+r*float32(math.Sin(float64(a0))))
	steps := 10
	for i := 1; i <= steps; i++ {
		a := a0 + (a1-a0)*float32(i)/float32(steps)
		p.LineTo(cx+r*float32(math.Cos(float64(a))), cy+r*float32(math.Sin(float64(a))))
	}
	p.LineTo(cx, cy)
	p.Close()
	return p
}

func (a *App) renderCardWheel(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	n := len(spec.Options)
	now := time.Now()
	rot := st.wheelRot
	if st.wheelSpin {
		t := float32(now.Sub(st.wheelStart)) / float32(maxInt(int(st.wheelDur), 1))
		if t < 0 {
			t = 0
		}
		if t >= 1 {
			t = 1
			st.wheelSpin = false
			rot = st.wheelRot
		} else {
			ease := 1 - float32(math.Pow(float64(1-t), 3.2))
			rot = st.wheelFrom + (st.wheelTo-st.wheelFrom)*ease
			c.After(16 * time.Millisecond)
		}
	}
	meta := "点击开始"
	if st.wheelSpin {
		meta = "转动中"
	} else if st.wheelDone {
		meta = "点击重转"
	}
	cardTitleRow(c, p, spec.Title, meta)

	wheelColors := []ui.Color{
		ui.Hex("#5B8DEF"), ui.Hex("#34C7A8"), ui.Hex("#F2A65A"), ui.Hex("#E86A92"),
		ui.Hex("#8E7CF3"), ui.Hex("#3FB6D9"), ui.Hex("#E3B54B"), ui.Hex("#6BCB77"),
		ui.Hex("#C084FC"), ui.Hex("#FB7185"), ui.Hex("#38BDF8"), ui.Hex("#A3E635"),
	}

	ui.Column(c).FillWidth().Center().Children(func() {
		stack := ui.Column(c).Key("wheel-stack").Width(236).Height(236)
		stack.Children(func() {
			canvas := ui.Box(c).Key("wheel-canvas").Absolute().Left(0).Top(0).Right(0).Bottom(0)
			canvas.Draw(func(pt *ui.Painter, r ui.Rect) {
				cx, cy := r.X+r.W/2, r.Y+r.H/2
				rad := float32(96)
				// Soft plate behind the sectors.
				pt.FillPath(new(ui.Path).Circle(cx, cy, rad+6), p.surfaceHov)
				if n <= 0 {
					return
				}
				seg := float32(360) / float32(n)
				for i := 0; i < n; i++ {
					a0 := float32(-90+i)*seg + rot + 0.8
					a1 := float32(-90+i+1)*seg + rot - 0.8
					col := wheelColors[i%len(wheelColors)]
					if p.dark {
						col = col.Alpha(0.88)
					}
					pt.FillPath(renderCardWheelWedge(cx, cy, rad, float32(math.Pi)*a0/180, float32(math.Pi)*a1/180), col)
				}
				// Thin outer ring for crispness.
				pt.StrokePath(new(ui.Path).Circle(cx, cy, rad), 1.5, p.border.Alpha(0.55))
				// Pointer at the top pointing into the wheel.
				ptr := &ui.Path{}
				ptr.MoveTo(cx-7, r.Y+2)
				ptr.LineTo(cx+7, r.Y+2)
				ptr.LineTo(cx, r.Y+20)
				ptr.Close()
				pt.FillPath(ptr, p.text)
				pt.FillPath(new(ui.Path).Circle(cx, r.Y+4, 3), p.bg)
			})
			hub := ui.Column(c).Absolute().Left(78).Top(78).Size(80, 80).Radius(40).
				Background(p.surface).Border(1, p.border).Center().Padding(8, 8, 8, 8).
				Shadow(0, 4, 14, 0, rendererShadow(p))
			hub.Children(func() {
				label := "抽签"
				if st.wheelSpin {
					label = "…"
				} else if st.wheelDone && st.wheelIndex >= 0 && st.wheelIndex < n {
					label = spec.Options[st.wheelIndex]
				}
				ui.Text(c, label).FontSize(13).FontWeight(640).LineHeight(1.35).TextColor(p.text).
					TextAlign(ui.Center).MaxLines(2).Selectable()
			})
		})
	})

	if st.wheelDone && !st.wheelSpin && st.wheelIndex >= 0 && st.wheelIndex < n {
		result := spec.Options[st.wheelIndex]
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			ui.Row(c).Height(32).Padding(0, 14).Radius(16).Background(p.accent.Alpha(0.12)).
				AlignItems(ui.Center).Gap(7).Children(func() {
				ui.Icon(c, iconSpark).Size(12, 12).TextColor(p.accent)
				ui.Text(c, "抽中「"+result+"」").FontSize(13).FontWeight(600).TextColor(p.accent).MaxLines(1)
			})
		})
	}

	ui.Row(c).FillWidth().Wrap().Justify(ui.Center).Gap(6).Children(func() {
		for i, opt := range spec.Options {
			selected := st.wheelDone && !st.wheelSpin && i == st.wheelIndex
			bg := p.surfaceHov
			fg := p.muted
			if selected {
				bg = p.accent.Alpha(0.14)
				fg = p.accent
			}
			ui.Row(c).Key("wheel-chip:"+strconv.Itoa(i)).Height(26).Padding(0, 10).Radius(13).
				Background(bg).AlignItems(ui.Center).Gap(5).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Background(pickColor(selected, p.accent, wheelColors[i%len(wheelColors)]))
				ui.Text(c, opt).FontSize(11.5).FontWeight(ifElseInt(selected, 600, 520)).TextColor(fg).MaxLines(1)
			})
		}
	})

	ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
		label := "开始抽签"
		if st.wheelDone {
			label = "再抽一次"
		}
		if st.wheelSpin {
			label = "转动中…"
		}
		if st.wheelSpin {
			ui.Row(c).Height(34).Padding(0, 18).Radius(17).Background(p.surfaceHov).
				AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(13).FontWeight(560).TextColor(p.muted)
			})
		} else {
			softButton(c, p, label, true, func() {
				idx := rand.Intn(n)
				seg := float64(360) / float64(n)
				cur := float64(st.wheelRot)
				base := -(float64(idx) + 0.5) * seg
				target := base
				turns := 360.0 * 5
				for target < cur+turns {
					target += 360
				}
				st.wheelFrom = float32(cur)
				st.wheelTo = float32(target)
				st.wheelRot = float32(target)
				st.wheelIndex = idx
				st.wheelDone = true
				st.wheelStart = time.Now()
				st.wheelDur = 2800 * time.Millisecond
				st.wheelSpin = true
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
		}
	})
}

// ---- mortgage (房贷计算) -----------------------------------------------------

func formatThousandsInt(v int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := strconv.FormatInt(v, 10)
	var out []byte
	for i, ch := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, ch)
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}

func cardAmountUnit(totalYuan float64, unit string) string {
	if unit == "元" {
		return formatThousandsInt(int64(math.Round(totalYuan))) + " 元"
	}
	return fmt.Sprintf("%.2f 万元", totalYuan/10000)
}

func cardMortgageSlider(c *ui.Context, p palette, key string, value *float64, lo, hi, step float64, label string, onChange func()) bool {
	s := ui.SliderBase(c.Key(key), value, lo, hi).Height(26).PaddingX(9).
		Cursor(ui.CursorPointer).Step(step).Label(label)
	s.Draw(func(pt *ui.Painter, r ui.Rect) {
		cy := r.Y + r.H/2
		x0 := r.X + 9
		w := r.W - 18
		if w <= 0 {
			return
		}
		frac := float32((*value - lo) / (hi - lo))
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		pt.Fill(ui.Rect{X: x0, Y: cy - 2, W: w, H: 4}, p.surfaceHov, 2)
		if frac > 0 {
			pt.Fill(ui.Rect{X: x0, Y: cy - 2, W: w * frac, H: 4}, p.accent, 2)
		}
		tx := x0 + w*frac
		pt.Fill(ui.Rect{X: tx - 9, Y: cy - 7, W: 18, H: 18}, rendererShadow(p), 9)
		pt.Fill(ui.Rect{X: tx - 9, Y: cy - 9, W: 18, H: 18}, ui.Hex("#ffffff"), 9)
		pt.Stroke(ui.Rect{X: tx - 9, Y: cy - 9, W: 18, H: 18}, p.accent.Alpha(0.55), 9, 1.5)
	})
	if s.Changed() {
		onChange()
		return true
	}
	return false
}

func (a *App) mortgageSliderRow(c *ui.Context, p palette, title, valueText, key string, v *float64, lo, hi, step float64, onChange func()) {
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(12.5).FontWeight(540).TextColor(p.muted).Grow(1)
			ui.Text(c, valueText).FontSize(13).FontWeight(620).TextColor(p.text)
		})
		if cardMortgageSlider(c, p, key, v, lo, hi, step, title, onChange) {
			a.redraw()
		}
	})
}

func (a *App) renderCardMortgage(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	if st.vals == nil {
		st.vals = map[string]float64{"loan": spec.Loan, "years": spec.Years, "rate": spec.Rate}
	}
	if _, ok := st.vals["loan"]; !ok {
		st.vals["loan"] = spec.Loan
	}
	if _, ok := st.vals["years"]; !ok {
		st.vals["years"] = spec.Years
	}
	if _, ok := st.vals["rate"]; !ok {
		st.vals["rate"] = spec.Rate
	}
	if st.mode != "元" && st.mode != "万元" {
		st.mode = spec.Unit
	}
	if st.mode == "" {
		st.mode = "万元"
	}
	loan := clampFloat(float32(st.vals["loan"]), 1, 10000)
	years := clampFloat(float32(st.vals["years"]), 1, 40)
	rate := clampFloat(float32(st.vals["rate"]), 0.05, 15)
	loanYuan := float64(loan) * 10000
	n := int(math.Round(float64(years) * 12))
	r := float64(rate) / 1200
	var monthly float64
	if r <= 0 {
		monthly = loanYuan / float64(n)
	} else {
		pow := math.Pow(1+r, float64(n))
		monthly = loanYuan * r * pow / (pow - 1)
	}
	total := monthly * float64(n)
	interest := total - loanYuan

	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Text(c, spec.Title).FontSize(16).FontWeight(630).LetterSpacing(-0.25).TextColor(p.text).Grow(1).MaxLines(1)
		seg := ui.Row(c).Height(26).Padding(2, 2, 2, 2).Radius(9).Background(p.surfaceHov).AlignItems(ui.Center).Gap(1)
		seg.Children(func() {
			for _, u := range []string{"万元", "元"} {
				u := u
				active := st.mode == u
				btn := ui.Row(c).Key("mtg-unit:"+u).Height(22).Padding(0, 9).Radius(7).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("金额单位 " + u).OnClick(func() {
					st.mode = u
					a.cardStateSave(st.cardHash, st)
					a.redraw()
				})
				bgT := ui.Transparent
				if active {
					bgT = p.accent
				} else if btn.Hovered() {
					bgT = p.surface
				}
				btn.Background(btn.AnimateColor("mtg-u-bg", bgT, rendererHoverDur(c)))
				btn.Children(func() {
					ui.Text(c, u).FontSize(11).FontWeight(560).LineHeight(1).
						TextColor(pickColor(active, p.inverseText, p.muted))
				})
			}
		})
	})

	// Hero result.
	ui.Column(c).FillWidth().Radius(16).Background(p.surfaceHov).Padding(16, 18, 16, 18).Gap(3).
		Border(1, p.hairline).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "每月月供").FontSize(11.5).FontWeight(540).TextColor(p.muted).Grow(1)
			ui.Text(c, "等额本息").FontSize(11).TextColor(p.faint)
		})
		ui.Row(c).AlignItems(ui.Baseline).Gap(5).Children(func() {
			ui.Text(c, "¥").FontSize(20).FontWeight(600).TextColor(p.accent)
			ui.Text(c, formatThousandsInt(int64(math.Round(monthly)))).FontSize(36).FontWeight(680).
				LetterSpacing(-1).LineHeight(1.1).TextColor(p.text)
			ui.Text(c, "/ 月").FontSize(12).FontWeight(540).TextColor(p.muted)
		})
		ui.Box(c).Height(1).FillWidth().Background(p.hairline).Margin(8, 0, 8, 0)
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			for _, m := range []struct{ k, v string }{
				{"总利息", cardAmountUnit(interest, st.mode)},
				{"还款总额", cardAmountUnit(total, st.mode)},
			} {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, m.k).FontSize(11).TextColor(p.faint)
					ui.Text(c, m.v).FontSize(13.5).FontWeight(600).TextColor(p.text).MaxLines(1)
				})
			}
		})
	})

	loanText := fmt.Sprintf("%.0f 万元", loan)
	if st.mode == "元" {
		loanText = formatThousandsInt(int64(math.Round(loanYuan))) + " 元"
	}
	loanVal := st.vals["loan"]
	a.mortgageSliderRow(c, p, "贷款金额", loanText, "mtg-loan", &loanVal, 10, 1000, 1, func() {
		st.vals["loan"] = math.Round(loanVal)
		a.cardStateSave(st.cardHash, st)
	})
	yearsVal := st.vals["years"]
	a.mortgageSliderRow(c, p, "贷款年限", fmt.Sprintf("%.0f 年 · %d 期", years, n), "mtg-years", &yearsVal, 1, 40, 1, func() {
		st.vals["years"] = math.Round(yearsVal)
		a.cardStateSave(st.cardHash, st)
	})
	rateVal := st.vals["rate"]
	a.mortgageSliderRow(c, p, "年利率", fmt.Sprintf("%.2f%%", rate), "mtg-rate", &rateVal, 0.5, 10, 0.05, func() {
		st.vals["rate"] = math.Round(rateVal*100) / 100
		a.cardStateSave(st.cardHash, st)
	})
}

// ---- word (单词卡片) ---------------------------------------------------------

func (a *App) renderCardWord(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec, expanded bool) {
	words := spec.Words
	if len(words) == 0 {
		return
	}
	if st.flashIndex < 0 || st.flashIndex >= len(words) {
		st.flashIndex = 0
	}
	if st.flashFlip == nil {
		st.flashFlip = map[int]bool{}
	}
	idx := st.flashIndex
	w := words[idx]
	revealed := st.flashFlip[idx]
	cardTitleRow(c, p, spec.Title, fmt.Sprintf("%d / %d", idx+1, len(words)))

	face := ui.Column(c).Key("word-face:"+strconv.Itoa(idx)+":"+strconv.Itoa(boolInt(revealed))).
		FillWidth().MinHeight(float32(ifElseInt(expanded, 230, 188))).Radius(18).
		Border(1, pickColor(revealed, p.accent.Alpha(0.24), p.hairline)).
		Background(p.surfaceHov).Padding(20, 22, 20, 22).Center().Gap(8).
		Cursor(ui.CursorPointer).Label("翻转单词卡片").OnClick(func() {
		st.flashFlip[idx] = !st.flashFlip[idx]
		a.cardStateSave(st.cardHash, st)
		a.redraw()
	})
	face.LinearGradient(ui.LinearGradient{Angle: 165, Stops: []ui.GradientStop{
		{Color: p.accent.Alpha(0.11), At: 0}, {Color: ui.Transparent, At: 0.68},
	}})
	if !rendererReduceMotion(c) {
		face.Transition(ui.ElementTransition{
			Duration: 180 * time.Millisecond, Ease: ui.EaseOut,
			Enter: &ui.Motion{Opacity: 0, Scale: 0.985}, Exit: &ui.Motion{Opacity: 0},
			ExitDuration: 110 * time.Millisecond, Position: true, Size: true,
		})
	}
	face.Children(func() {
		if strings.TrimSpace(w.Part) != "" || strings.TrimSpace(w.Phonetic) != "" {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				if strings.TrimSpace(w.Part) != "" {
					ui.Row(c).Height(22).Padding(0, 8).Radius(11).Background(p.accent.Alpha(0.13)).
						AlignItems(ui.Center).Children(func() {
						ui.Text(c, w.Part).FontSize(10.5).FontWeight(620).LineHeight(1).TextColor(p.accent)
					})
				}
				if strings.TrimSpace(w.Phonetic) != "" {
					ui.Text(c, w.Phonetic).FontSize(13).LetterSpacing(0.1).TextColor(p.muted)
				}
			})
		}
		ui.Text(c, w.Word).FontSize(32).FontWeight(680).LetterSpacing(-0.6).LineHeight(1.2).
			TextColor(p.text).TextAlign(ui.Center).Selectable()
		if revealed {
			ui.Box(c).Width(28).Height(2).Radius(1).Background(p.accent.Alpha(0.45)).Margin(2, 0, 2, 0)
			ui.Text(c, w.Meaning).FontSize(16).FontWeight(600).LineHeight(1.45).TextColor(p.text).
				TextAlign(ui.Center).Selectable()
			if strings.TrimSpace(w.Example) != "" {
				ui.Column(c).FillWidth().MaxWidth(520).Gap(3).Margin(4, 0, 0, 0).Children(func() {
					ui.Text(c, w.Example).FontSize(13).LineHeight(1.6).TextColor(p.muted).
						TextAlign(ui.Center).Selectable()
					if strings.TrimSpace(w.Translation) != "" {
						ui.Text(c, w.Translation).FontSize(12).LineHeight(1.55).TextColor(p.faint).
							TextAlign(ui.Center).Selectable()
					}
				})
			}
			if strings.TrimSpace(w.Note) != "" {
				ui.Row(c).FillWidth().MaxWidth(520).Radius(10).Background(p.accent.Alpha(0.08)).
					Padding(8, 10, 8, 10).Children(func() {
					ui.Text(c, w.Note).FontSize(11.5).LineHeight(1.55).TextColor(p.muted).Selectable()
				})
			}
		} else {
			ui.Row(c).Height(26).Padding(0, 11).Radius(13).Background(p.surface).
				Border(1, p.hairline).AlignItems(ui.Center).Gap(5).Margin(4, 0, 0, 0).Children(func() {
				ui.Icon(c, iconSpark).Size(11, 11).TextColor(p.accent)
				ui.Text(c, "点击卡片查看释义").FontSize(11.5).TextColor(p.muted)
			})
		}
	})

	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		cardCircleButton(c, p, iconChevron, "上一个单词", 180, idx > 0, func() {
			if st.flashIndex > 0 {
				wasRevealed := st.flashFlip[st.flashIndex]
				st.flashIndex--
				st.flashFlip[st.flashIndex] = wasRevealed
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			}
		})
		ui.Spacer(c)
		label := "显示释义"
		if revealed {
			label = "隐藏释义"
		}
		softButton(c, p, label, false, func() {
			st.flashFlip[idx] = !st.flashFlip[idx]
			a.cardStateSave(st.cardHash, st)
			a.redraw()
		})
		ui.Spacer(c)
		cardCircleButton(c, p, iconChevron, "下一个单词", 0, idx < len(words)-1, func() {
			if st.flashIndex < len(words)-1 {
				wasRevealed := st.flashFlip[st.flashIndex]
				st.flashIndex++
				st.flashFlip[st.flashIndex] = wasRevealed
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			}
		})
	})
}

// ---- tutorial (分步教程) -----------------------------------------------------

func (a *App) renderCardTutorial(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	if st.checks == nil {
		st.checks = map[int]bool{}
	}
	total := len(spec.TutorialSteps)
	done := 0
	current := -1
	for i := range spec.TutorialSteps {
		if st.checks[i] {
			done++
		} else if current < 0 {
			current = i
		}
	}
	cardTitleRow(c, p, spec.Title, fmt.Sprintf("%d / %d", done, total))
	cardProgressBar(c, p, float32(done)/float32(maxInt(total, 1)))
	if strings.TrimSpace(spec.Note) != "" {
		ui.Text(c, spec.Note).FontSize(12.5).LineHeight(1.55).TextColor(p.muted)
	}

	ui.Column(c).FillWidth().Gap(6).Children(func() {
		for i, step := range spec.TutorialSteps {
			i, step := i, step
			checked := st.checks[i]
			isCurrent := i == current
			row := ui.Column(c).Key("tut:"+strconv.Itoa(i)).FillWidth().Padding(10, 11, 10, 11).Radius(13).
				Border(1, pickColor(isCurrent, p.accent.Alpha(0.22), ui.Transparent)).
				Background(pickColor(isCurrent, p.accent.Alpha(0.06), ui.Transparent)).
				Cursor(ui.CursorPointer).Label(step.Title).OnClick(func() {
				st.checks[i] = !st.checks[i]
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
			if row.Hovered() && !isCurrent {
				row.Background(p.surfaceHov)
			}
			row.Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(11).Children(func() {
					badge := ui.Box(c).Size(24, 24).Radius(12).Center().
						Border(1, pickColor(checked, p.accent, pickColor(isCurrent, p.accent, p.borderStrong)))
					if checked {
						badge.Background(p.accent)
						badge.Children(func() {
							ui.Icon(c, iconCheck).Size(12, 12).TextColor(p.inverseText)
						})
					} else {
						badge.Children(func() {
							ui.Text(c, strconv.Itoa(i+1)).FontSize(11).FontWeight(650).
								TextColor(pickColor(isCurrent, p.accent, p.muted))
						})
					}
					ui.Column(c).Grow(1).Gap(4).Padding(1, 0, 0, 0).Children(func() {
						ui.Text(c, step.Title).FontSize(13.5).FontWeight(580).LineHeight(1.45).
							TextColor(pickColor(checked, p.faint, p.text))
						if strings.TrimSpace(step.Detail) != "" {
							ui.Text(c, step.Detail).FontSize(12.5).LineHeight(1.6).
								TextColor(pickColor(checked, p.faint, p.muted)).Selectable()
						}
						if strings.TrimSpace(step.Tip) != "" {
							ui.Row(c).FillWidth().Radius(9).Background(p.accent.Alpha(0.075)).
								Padding(7, 9, 7, 9).Gap(6).AlignItems(ui.Start).Children(func() {
								ui.Icon(c, iconSpark).Size(11, 11).TextColor(p.accent).Margin(2, 0, 0, 0)
								ui.Text(c, step.Tip).FontSize(11.5).LineHeight(1.55).TextColor(p.muted).Grow(1)
							})
						}
					})
				})
			})
		}
	})
	if done > 0 {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			softButton(c, p, "重置进度", false, func() {
				st.checks = map[int]bool{}
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
			ui.Spacer(c)
			if done == total {
				ui.Row(c).Height(26).Padding(0, 10).Radius(13).Background(p.ok.Alpha(0.12)).
					AlignItems(ui.Center).Gap(5).Children(func() {
					ui.Icon(c, iconCheck).Size(11, 11).TextColor(p.ok)
					ui.Text(c, "全部完成").FontSize(12).FontWeight(580).TextColor(p.ok)
				})
			}
		})
	}
}

// ---- command (命令一键复制) --------------------------------------------------

func cardCodeFont(p palette) string {
	if p.codeFont != "" {
		return p.codeFont
	}
	return "Menlo"
}

func (a *App) renderCardCommand(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	cardTitleRow(c, p, spec.Title, fmt.Sprintf("%d 条命令", len(spec.Commands)))
	// Theme-aware terminal surface: a quiet charcoal sheet in dark mode and a
	// soft gray sheet in light mode, so text selection keeps good contrast.
	shellBg := ui.Hex("#0f1014")
	shellText := ui.Hex("#f5f5f7")
	shellMuted := ui.Hex("#9898a3")
	shellLine := ui.RGBA(255, 255, 255, 0.08)
	rowHover := ui.RGBA(255, 255, 255, 0.055)
	btnBg := ui.RGBA(255, 255, 255, 0.07)
	btnHover := ui.RGBA(255, 255, 255, 0.14)
	if !p.dark {
		shellBg = ui.Hex("#f5f6f8")
		shellText = ui.Hex("#1d1d1f")
		shellMuted = ui.Hex("#6e6e73")
		shellLine = p.border
		rowHover = ui.RGBA(0, 0, 0, 0.045)
		btnBg = ui.RGBA(0, 0, 0, 0.04)
		btnHover = ui.RGBA(0, 0, 0, 0.085)
	}
	ui.Column(c).FillWidth().Radius(16).Background(shellBg).Border(1, shellLine).
		Padding(6, 6, 6, 6).Gap(1).Children(func() {
		for i, it := range spec.Commands {
			i, it := i, it
			copyKey := "cmd-" + st.cardHash + "-" + strconv.Itoa(i)
			copied := a.copiedID == copyKey
			row := ui.Column(c).Key("cmd-row:"+strconv.Itoa(i)).FillWidth().Padding(9, 11, 9, 9).Radius(11)
			if row.Hovered() {
				row.Background(rowHover)
			}
			row.Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						if strings.TrimSpace(it.Label) != "" {
							ui.Text(c, it.Label).FontSize(11).FontWeight(560).LetterSpacing(0.2).
								TextColor(shellMuted).MaxLines(1).Selectable().Cursor(ui.CursorText)
						}
						ui.Text(c, it.Cmd).Font(cardCodeFont(p)).FontSize(13).FontWeight(520).LineHeight(1.5).
							TextColor(shellText).Selectable().Cursor(ui.CursorText)
						if strings.TrimSpace(it.Note) != "" {
							ui.Text(c, it.Note).FontSize(11.5).LineHeight(1.5).TextColor(shellMuted).
								Selectable().Cursor(ui.CursorText)
						}
					})
					btn := ui.Box(c).Size(28, 28).Radius(8).Center().Cursor(ui.CursorPointer).
						Label("复制命令").Tooltip(pickText(copied, "已复制", "复制命令")).
						Border(1, shellLine)
					b := btnBg
					if copied {
						b = p.ok.Alpha(0.24)
					} else if btn.Hovered() {
						b = btnHover
					}
					btn.Background(btn.AnimateColor("cmd-copy-bg", b, rendererHoverDur(c)))
					btn.OnClick(func() {
						c.WriteClipboard(it.Cmd)
						a.copiedID = copyKey
						a.showToast("已复制命令")
						a.redraw()
					})
					btn.Children(func() {
						col := shellText
						if copied {
							col = p.ok
						}
						ui.Icon(c, pickIcon(copied, iconCheck, iconCopy)).Size(13, 13).TextColor(col)
					})
				})
			})
		}
	})
}
