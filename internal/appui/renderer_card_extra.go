package appui

import (
	"fmt"
	"math"
	"math/rand"
	"os/exec"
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
	if n == 0 {
		return
	}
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
			// Long, smooth deceleration to rest — no overshoot, and a
			// 120Hz frame request so the pointer stays glued to the rim.
			ease := 1 - float32(math.Pow(float64(1-t), 4.2))
			rot = st.wheelFrom + (st.wheelTo-st.wheelFrom)*ease
			c.After(8 * time.Millisecond)
		}
	}
	meta := "点击开始"
	if st.wheelSpin {
		meta = "转动中"
	} else if st.wheelDone {
		meta = "点击重转"
	}
	cardHeader(c, p, spec.Type, spec.Title, meta)

	wheelColors := []ui.Color{
		ui.Hex("#007AFF"), ui.Hex("#30B0C7"), ui.Hex("#FF9F0A"), ui.Hex("#FF375F"),
		ui.Hex("#AF52DE"), ui.Hex("#32D74B"), ui.Hex("#5E5CE6"), ui.Hex("#64D2FF"),
		ui.Hex("#FF6482"), ui.Hex("#BF5AF2"), ui.Hex("#FFD60A"), ui.Hex("#28C76F"),
	}

	spin := func() {
		if st.wheelSpin || n == 0 {
			return
		}
		idx := rand.Intn(n)
		if n > 1 && st.wheelDone && idx == st.wheelIndex {
			idx = (st.wheelIndex + 1 + rand.Intn(n-1)) % n
		}
		seg := float64(360) / float64(n)
		cur := float64(st.wheelRot)
		base := -(float64(idx) + 0.5) * seg
		target := base
		turns := 360.0 * 6
		for target < cur+turns {
			target += 360
		}
		st.wheelFrom = float32(cur)
		st.wheelTo = float32(target)
		st.wheelRot = float32(target)
		st.wheelIndex = idx
		st.wheelDone = true
		st.wheelStart = time.Now()
		st.wheelDur = 3200 * time.Millisecond
		st.wheelSpin = true
		a.cardStateSave(st.cardHash, st)
		a.redraw()
	}

	ui.Column(c).FillWidth().Center().Children(func() {
		const wheelSize float32 = 252
		stack := ui.Column(c).Key("wheel-stack").Width(wheelSize).Height(wheelSize).
			Cursor(ui.CursorPointer).Label("转盘，点击开始抽签").OnClick(spin)
		stack.Children(func() {
			canvas := ui.Box(c).Key("wheel-canvas").Absolute().Left(0).Top(0).Right(0).Bottom(0)
			canvas.Draw(func(pt *ui.Painter, r ui.Rect) {
				cx, cy := r.X+r.W/2, r.Y+r.H/2
				rad := float32(99)
				// Layered plate: a quiet rim and shadow ring under the
				// sectors, with the card surface showing through the gaps as
				// crisp separators.
				pt.FillPath(new(ui.Path).Circle(cx, cy, rad+11), p.border.Alpha(0.10))
				pt.FillPath(new(ui.Path).Circle(cx, cy, rad+8), p.border.Alpha(0.16))
				pt.FillPath(new(ui.Path).Circle(cx, cy, rad+4), p.surfaceHov)
				pt.FillPath(new(ui.Path).Circle(cx, cy, rad+1), p.surface)

				// Dial ticks around the rim.
				for k := 0; k < 24; k++ {
					a0 := float64(k)*15*math.Pi/180 - math.Pi/2
					inner, outer := rad+4, rad+6.2
					if k%6 == 0 {
						inner, outer = rad+3.5, rad+8
					}
					x0 := cx + float32(math.Cos(a0))*inner
					y0 := cy + float32(math.Sin(a0))*inner
					x1 := cx + float32(math.Cos(a0))*outer
					y1 := cy + float32(math.Sin(a0))*outer
					tick := &ui.Path{}
					tick.MoveTo(x0, y0)
					tick.LineTo(x1, y1)
					pt.StrokePath(tick, 1.1, p.borderStrong.Alpha(0.55))
				}

				seg := float32(360) / float32(n)
				for i := 0; i < n; i++ {
					a0 := float32(-90+i)*seg + rot + 1.1
					a1 := float32(-90+i+1)*seg + rot - 1.1
					col := wheelColors[i%len(wheelColors)]
					if p.dark {
						col = col.Alpha(0.92)
					}
					pt.FillPath(renderCardWheelWedge(cx, cy, rad, float32(math.Pi)*a0/180, float32(math.Pi)*a1/180), col)
				}
				// Soft glass sheen: lighter top-left, deeper bottom-right.
				pt.FillPathGradient(new(ui.Path).Circle(cx, cy, rad), ui.LinearGradient{
					Angle: 135,
					Stops: []ui.GradientStop{
						{Color: ui.Hex("#FFFFFF").Alpha(ifElseBool(p.dark, 0.10, 0.20)), At: 0},
						{Color: ui.Hex("#FFFFFF").Alpha(0), At: 0.48},
						{Color: ui.Hex("#000000").Alpha(ifElseBool(p.dark, 0.12, 0.05)), At: 1},
					},
				})
				pt.StrokePath(new(ui.Path).Circle(cx, cy, rad), 1.0, p.border.Alpha(0.45))
				pt.StrokePath(new(ui.Path).Circle(cx, cy, rad+4), 1.0, p.borderStrong.Alpha(0.45))

				// Pointer: a small accent pin whose tip rests just inside the
				// rim, drawn with a soft offset shadow.
				pin := func(dy float32, col ui.Color, dot bool) {
					tipY := cy - rad + 10 + dy
					baseY := cy - rad - 9 + dy
					pt.FillPath(new(ui.Path).Circle(cx, baseY, 6), col)
					tri := &ui.Path{}
					tri.MoveTo(cx-5.2, baseY+2)
					tri.LineTo(cx+5.2, baseY+2)
					tri.LineTo(cx, tipY)
					tri.Close()
					pt.FillPath(tri, col)
					if dot {
						pt.FillPath(new(ui.Path).Circle(cx, baseY, 2.3), p.surface)
					}
				}
				pin(2.2, ui.Hex("#000000").Alpha(ifElseBool(p.dark, 0.30, 0.16)), false)
				pin(0, p.accent, true)
			})

			hub := ui.Column(c).Key("wheel-hub").Absolute().Left(84).Top(84).Size(84, 84).Radius(42).
				Background(p.surface).Border(1.2, p.borderStrong).Center().Padding(8, 10, 8, 10).
				Shadow(0, 5, 16, 0, rendererShadow(p))
			hub.Children(func() {
				if st.wheelSpin {
					ui.Column(c).AlignItems(ui.Center).Gap(3).Children(func() {
						ui.Text(c, "抽签中").FontSize(12).FontWeight(600).TextColor(p.muted).TextAlign(ui.Center)
						ui.Row(c).Gap(3).Children(func() {
							for dot := 0; dot < 3; dot++ {
								// A quiet three-dot pulse tied to the spin clock;
								// no extra timers or layout changes.
								t := float64(now.Sub(st.wheelStart)) / float64(time.Second)
								phase := math.Mod(t*2.2+float64(dot)*0.24, 1.0)
								alpha := 0.25 + 0.6*math.Sin(math.Pi*phase)*math.Sin(math.Pi*phase)
								ui.Box(c).Size(4, 4).Radius(2).Background(p.accent.Alpha(float32(alpha)))
							}
						})
					})
				} else if st.wheelDone && st.wheelIndex >= 0 && st.wheelIndex < n {
					ui.Column(c).AlignItems(ui.Center).Gap(2).Children(func() {
						ui.Text(c, "已抽中").FontSize(10.5).FontWeight(560).LetterSpacing(0.5).
							TextColor(p.faint).TextAlign(ui.Center)
						ui.Text(c, spec.Options[st.wheelIndex]).FontSize(14).FontWeight(660).LineHeight(1.28).
							TextColor(p.text).TextAlign(ui.Center).MaxLines(2).Selectable()
					})
				} else {
					ui.Text(c, "抽签").FontSize(14).FontWeight(650).TextColor(p.text).TextAlign(ui.Center)
				}
			})
		})
	})

	if st.wheelDone && !st.wheelSpin && st.wheelIndex >= 0 && st.wheelIndex < n {
		result := spec.Options[st.wheelIndex]
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			box := ui.Row(c).Key("wheel-result:"+result).Height(38).Padding(0, 18).Radius(19).
				Background(cardTone(p, "wheel").Alpha(0.11)).Border(1, cardTone(p, "wheel").Alpha(0.24)).
				AlignItems(ui.Center).Gap(7)
			if !rendererReduceMotion(c) {
				box.Transition(ui.ElementTransition{Duration: 260 * time.Millisecond, Ease: ui.EaseOut,
					Enter: &ui.Motion{Opacity: 0, Scale: 0.9, Y: 4}})
			}
			box.Children(func() {
				ui.Icon(c, iconSpark).Size(13, 13).TextColor(cardTone(p, "wheel"))
				ui.Text(c, "抽中「"+result+"」").FontSize(13.5).FontWeight(640).TextColor(cardTone(p, "wheel")).MaxLines(1)
			})
		})
	}

	ui.Row(c).FillWidth().Wrap().Justify(ui.Center).Gap(7).Children(func() {
		for i, opt := range spec.Options {
			selected := st.wheelDone && !st.wheelSpin && i == st.wheelIndex
			bg := p.surface
			fg := p.muted
			bd := p.border
			if selected {
				bg = p.accent.Alpha(0.12)
				fg = p.accent
				bd = p.accent.Alpha(0.30)
			}
			ui.Row(c).Key("wheel-chip:"+strconv.Itoa(i)).Height(28).Padding(0, 11).Radius(14).
				Background(bg).Border(1, bd).AlignItems(ui.Center).Gap(6).Children(func() {
				if selected {
					ui.Box(c).Size(7, 7).Radius(3.5).Background(wheelColors[i%len(wheelColors)]).
						Border(1, p.accent.Alpha(0.35))
				} else {
					ui.Box(c).Size(6, 6).Radius(3).Background(wheelColors[i%len(wheelColors)].Alpha(0.85))
				}
				ui.Text(c, opt).FontSize(12).FontWeight(ifElseInt(selected, 620, 520)).TextColor(fg).MaxLines(1)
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
			ui.Row(c).Height(36).Padding(0, 20).Radius(18).Background(p.surfaceHov).
				AlignItems(ui.Center).Gap(7).Children(func() {
				ui.Icon(c, iconRefresh).Size(12, 12).TextColor(p.muted)
				ui.Text(c, label).FontSize(13).FontWeight(560).TextColor(p.muted)
			})
		} else {
			softButtonLarge(c, p, label, iconCompass, spin)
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

	cardHeaderCustom(c, p, "mortgage", spec.Title, "", func() {
		seg := ui.Row(c).Height(28).Padding(2, 2, 2, 2).Radius(9).Background(p.surfaceHov).AlignItems(ui.Center).Gap(1)
		seg.Children(func() {
			for _, u := range []string{"万元", "元"} {
				u := u
				active := st.mode == u
				btn := ui.Row(c).Key("mtg-unit:"+u).Height(24).Padding(0, 10).Radius(7).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("金额单位 " + u).OnClick(func() {
					st.mode = u
					a.cardStateSave(st.cardHash, st)
					a.redraw()
				})
				bgT := ui.Transparent
				fgT := p.muted
				if active {
					bgT = rendererSurfaceColor(p)
					fgT = cardTone(p, "mortgage")
				} else if btn.Hovered() {
					bgT = p.surface.Alpha(0.7)
				}
				btn.Background(btn.AnimateColor("mtg-u-bg", bgT, rendererHoverDur(c))).
					Border(1, pickColor(active, p.hairline, ui.Transparent))
				btn.Children(func() {
					ui.Text(c, u).FontSize(11.5).FontWeight(600).LineHeight(1).TextColor(fgT)
				})
			}
		})
	})

	mt := cardTone(p, "mortgage")
	ui.Column(c).FillWidth().Radius(16).Padding(16, 18, 16, 18).Gap(10).
		Border(1, mt.Alpha(0.18)).Background(mt.Alpha(0.05)).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "每月月供").FontSize(11.5).FontWeight(560).TextColor(p.muted).Grow(1)
			ui.Text(c, "等额本息 · 共 "+strconv.Itoa(n)+" 期").FontSize(11).TextColor(p.faint)
		})
		ui.Row(c).AlignItems(ui.Baseline).Gap(4).Children(func() {
			ui.Text(c, "¥").FontSize(22).FontWeight(620).TextColor(mt)
			ui.Text(c, formatThousandsInt(int64(math.Round(monthly)))).FontSize(38).FontWeight(680).
				LetterSpacing(-1.1).LineHeight(1.05).TextColor(p.text)
			ui.Text(c, "/ 月").FontSize(12).FontWeight(540).TextColor(p.muted)
		})
		ui.Row(c).FillWidth().Height(8).Radius(4).Clip().Children(func() {
			pctInterest := float32(interest / math.Max(total, 1) * 100)
			ui.Box(c).WidthPercent(100 - pctInterest).Height(8).Background(mt.Alpha(0.30))
			ui.Box(c).Grow(1).Height(8).Background(mt.Alpha(0.88))
		})
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			for _, m := range []struct {
				k, v   string
				accent bool
			}{
				{"总利息", cardAmountUnit(interest, st.mode), true},
				{"还款总额", cardAmountUnit(total, st.mode), false},
				{"本金", cardAmountUnit(loanYuan, st.mode), false},
			} {
				ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
						col := mt.Alpha(0.22)
						if m.accent {
							col = mt.Alpha(0.85)
						}
						ui.Box(c).Size(6, 6).Radius(3).Background(col)
						ui.Text(c, m.k).FontSize(11).TextColor(p.faint)
					})
					ui.Text(c, m.v).FontSize(12.5).FontWeight(620).TextColor(p.text).MaxLines(1)
				})
			}
		})
	})

	loanText := fmt.Sprintf("%.0f 万元", loan)
	if st.mode == "元" {
		loanText = formatThousandsInt(int64(math.Round(loanYuan))) + " 元"
	}
	loanVal := st.vals["loan"]
	loLoan, hiLoan, stepLoan := 10.0, 1000.0, 1.0
	if st.mode == "元" {
		loanVal = loanVal * 10000
		loLoan, hiLoan, stepLoan = 100000, 20000000, 50000
	}
	a.mortgageSliderRow(c, p, "贷款金额", loanText, "mtg-loan", &loanVal, loLoan, hiLoan, stepLoan, func() {
		if st.mode == "元" {
			st.vals["loan"] = math.Round(loanVal/1000) / 10
		} else {
			st.vals["loan"] = math.Round(loanVal)
		}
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

func (a *App) speakWord(text string) {
	word := strings.TrimSpace(text)
	if word == "" {
		return
	}
	go func() {
		if err := exec.Command("/usr/bin/say", word).Start(); err != nil {
			_ = exec.Command("/usr/bin/env", "say", word).Start()
		}
	}()
}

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
	cardHeaderCustom(c, p, "word", spec.Title, fmt.Sprintf("%d / %d", idx+1, len(words)), func() {
		cardCircleButton(c, p, iconVolume, "朗读单词发音", 0, true, func() { a.speakWord(w.Word) })
	})

	tone := cardTone(p, "word")
	face := ui.Column(c).Key("word-face:"+strconv.Itoa(idx)+":"+strconv.Itoa(boolInt(revealed))).
		FillWidth().MinHeight(float32(ifElseInt(expanded, 240, 200))).Radius(18).
		Border(1, pickColor(revealed, tone.Alpha(0.24), p.hairline)).
		Padding(20, 22, 20, 22).Center().Gap(10).
		Cursor(ui.CursorPointer).Label("翻转单词卡片").OnClick(func() {
		st.flashFlip[idx] = !st.flashFlip[idx]
		a.cardStateSave(st.cardHash, st)
		a.redraw()
	})
	face.LinearGradient(ui.LinearGradient{Angle: 160, Stops: []ui.GradientStop{
		{Color: tone.Alpha(ifFloat(revealed, 0.12, 0.07)), At: 0},
		{Color: p.surfaceHov.Alpha(0.65), At: 1},
	}})
	sc := face.AnimateTo("word-press", pressScale(face.Pressed()), motionPress)
	face.Scale(sc, sc)
	if !rendererReduceMotion(c) {
		face.Transition(ui.ElementTransition{
			Duration: 200 * time.Millisecond, Ease: ui.EaseOut,
			Enter: &ui.Motion{Opacity: 0, Scale: 0.985}, Exit: &ui.Motion{Opacity: 0},
			ExitDuration: 90 * time.Millisecond, Position: true, Size: true,
		})
	}
	face.Children(func() {
		if strings.TrimSpace(w.Part) != "" || strings.TrimSpace(w.Phonetic) != "" {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				if strings.TrimSpace(w.Part) != "" {
					ui.Row(c).Height(22).Padding(0, 8).Radius(7).Background(tone.Alpha(0.13)).
						AlignItems(ui.Center).Children(func() {
						ui.Text(c, w.Part).FontSize(11).FontWeight(640).TextColor(tone)
					})
				}
				if strings.TrimSpace(w.Phonetic) != "" {
					ui.Text(c, w.Phonetic).FontSize(13).LetterSpacing(0.1).TextColor(p.muted).Selectable()
				}
			})
		}
		ui.Text(c, w.Word).FontSize(34).FontWeight(700).LetterSpacing(-0.8).LineHeight(1.15).
			TextColor(p.text).TextAlign(ui.Center).Selectable()
		ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
			ui.Icon(c, iconVolume).Size(11, 11).TextColor(p.faint)
			ui.Text(c, "点右上角喇叭可朗读发音").FontSize(11).TextColor(p.faint)
		})
		if revealed {
			ui.Box(c).Width(32).Height(2).Radius(1).Background(tone.Alpha(0.5)).Margin(2, 0, 2, 0)
			ui.Text(c, w.Meaning).FontSize(17).FontWeight(640).LineHeight(1.45).TextColor(p.text).
				TextAlign(ui.Center).Selectable()
			if strings.TrimSpace(w.Example) != "" {
				ui.Column(c).FillWidth().MaxWidth(540).Gap(4).Margin(4, 0, 0, 0).
					Padding(9, 12, 9, 12).Radius(10).Background(p.surfaceHov.Alpha(0.7)).Children(func() {
					ui.Text(c, "“"+w.Example+"”").FontSize(13).LineHeight(1.55).TextColor(p.text).
						TextAlign(ui.Center).Selectable()
					if strings.TrimSpace(w.Translation) != "" {
						ui.Text(c, w.Translation).FontSize(12).LineHeight(1.55).TextColor(p.muted).
							TextAlign(ui.Center).Selectable()
					}
				})
			}
			if strings.TrimSpace(w.Note) != "" {
				ui.Row(c).FillWidth().MaxWidth(540).Radius(10).Background(tone.Alpha(0.09)).
					Padding(8, 11, 8, 11).Gap(6).AlignItems(ui.Start).Children(func() {
					ui.Icon(c, iconSpark).Size(12, 12).TextColor(tone).Margin(2, 0, 0, 0)
					ui.Text(c, w.Note).FontSize(11.5).LineHeight(1.55).TextColor(p.muted).Grow(1).Selectable()
				})
			}
		} else {
			ui.Row(c).Height(26).Padding(0, 11).Radius(13).Background(rendererSurfaceColor(p)).
				Border(1, p.hairline).AlignItems(ui.Center).Gap(5).Margin(2, 0, 0, 0).Children(func() {
				ui.Icon(c, iconSpark).Size(11, 11).TextColor(tone)
				ui.Text(c, "点击卡片查看释义与例句").FontSize(11.5).TextColor(p.muted)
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
		softButton(c, p, label, true, func() {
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
	cardHeader(c, p, spec.Type, spec.Title, fmt.Sprintf("已完成 %d/%d", done, total))
	cardProgressBarStyled(c, p, float32(done)/float32(maxInt(total, 1)), cardTone(p, "tutorial"))
	if strings.TrimSpace(spec.Note) != "" {
		ui.Text(c, spec.Note).FontSize(12.5).LineHeight(1.55).TextColor(p.muted)
	}

	ui.Column(c).FillWidth().Gap(6).Children(func() {
		for i, step := range spec.TutorialSteps {
			i, step := i, step
			checked := st.checks[i]
			isCurrent := i == current
			row := ui.Column(c).Key("tut:"+strconv.Itoa(i)).FillWidth().Padding(10, 11, 10, 11).Radius(13).
				Border(1, pickColor(isCurrent, cardTone(p, "tutorial").Alpha(0.22), ui.Transparent)).
				Background(pickColor(isCurrent, cardTone(p, "tutorial").Alpha(0.06), ui.Transparent)).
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
						Border(1, pickColor(checked, cardTone(p, "tutorial"), pickColor(isCurrent, cardTone(p, "tutorial"), p.borderStrong)))
					if checked {
						badge.Background(cardTone(p, "tutorial"))
						badge.Children(func() {
							ui.Icon(c, iconCheck).Size(12, 12).TextColor(p.inverseText)
						})
					} else {
						badge.Children(func() {
							ui.Text(c, strconv.Itoa(i+1)).FontSize(11).FontWeight(650).
								TextColor(pickColor(isCurrent, cardTone(p, "tutorial"), p.muted))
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
							ui.Row(c).FillWidth().Radius(9).Background(cardTone(p, "tutorial").Alpha(0.075)).
								Padding(7, 9, 7, 9).Gap(6).AlignItems(ui.Start).Children(func() {
								ui.Icon(c, iconSpark).Size(11, 11).TextColor(cardTone(p, "tutorial")).Margin(2, 0, 0, 0)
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

func ifElseBool(cond bool, a, b float32) float32 {
	if cond {
		return a
	}
	return b
}
