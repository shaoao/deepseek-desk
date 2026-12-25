package appui

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
)

// ---- poll ------------------------------------------------------------------

// renderCardPoll shows a single-choice poll. Votes may be supplied by the model
// (counts) or start empty; clicking an option adds the user's vote locally and
// clicking it again withdraws it. The choice persists with the card state.
func (a *App) renderCardPoll(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	if st.vals == nil {
		st.vals = map[string]float64{}
	}
	pick := -1
	if v, ok := st.vals["poll:pick"]; ok {
		pick = int(v) - 1
	}
	if pick >= len(spec.Options) {
		pick = -1
	}
	counts := make([]int, len(spec.Options))
	total := 0
	for i := range spec.Options {
		if i < len(spec.Votes) {
			counts[i] = spec.Votes[i]
		}
		if i == pick {
			counts[i]++
		}
		total += counts[i]
	}
	meta := T("点击选项投票")
	if total > 0 {
		meta = strconvItoa(total) + T(" 票")
	}
	cardTitleRow(c, p, spec.Title, meta)
	if spec.Question != "" {
		ui.Text(c, spec.Question).FontSize(14).FontWeight(560).LineHeight(1.5).
			TextColor(p.text).FillWidth()
	}
	ui.Column(c).FillWidth().Gap(7).Children(func() {
		for i, opt := range spec.Options {
			i, opt := i, opt
			frac := float32(0)
			if total > 0 {
				frac = float32(counts[i]) / float32(total)
			}
			picked := i == pick
			row := ui.Box(c).Key("poll:" + strconvItoa(i)).FillWidth().Height(40).Radius(11).
				Clip().Cursor(ui.CursorPointer).Label(opt).OnClick(func() {
				if pick == i {
					delete(st.vals, "poll:pick")
				} else {
					st.vals["poll:pick"] = float64(i + 1)
				}
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
			bgT := p.surfaceHov
			if picked {
				bgT = p.accent.Alpha(0.16)
			} else if row.Hovered() {
				bgT = p.surfacePress
			}
			row.Background(row.AnimateColor("poll-bg", bgT, rendererHoverDur(c)))
			row.Children(func() {
				if frac > 0 {
					ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).
						WidthPercent(frac * 100).
						Background(pickColor(picked, p.accent.Alpha(0.26), p.accent.Alpha(0.14))).
						IgnoreInput(true)
				}
				ui.Row(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).
					AlignItems(ui.Center).Padding(0, 12, 0, 12).Gap(8).IgnoreInput(true).Children(func() {
					if picked {
						ui.Icon(c, iconCheck).Size(12, 12).TextColor(p.accent)
					}
					ui.Text(c, opt).FontSize(13.5).FontWeight(540).TextColor(p.text).Grow(1).MaxLines(1)
					if total > 0 {
						ui.Text(c, fmt.Sprintf("%d%%", int(math.Round(float64(frac)*100)))).
							FontSize(12).FontWeight(560).TextColor(p.muted)
						ui.Text(c, strconvItoa(counts[i])+T(" 票")).FontSize(11).TextColor(p.faint)
					}
				})
			})
		}
	})
}

// ---- rating ----------------------------------------------------------------

// renderCardRating shows a star rating list; clicking a star updates the score
// locally and clicking the current star clears it.
func (a *App) renderCardRating(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	if st.vals == nil {
		st.vals = map[string]float64{}
	}
	avg, scored := 0.0, 0
	for i, it := range spec.Ratings {
		sc := it.Score
		if v, ok := st.vals["rate:"+strconvItoa(i)]; ok {
			sc = v
		}
		avg += sc
		if sc > 0 {
			scored++
		}
	}
	meta := fmt.Sprintf(T("%d 项评分"), len(spec.Ratings))
	if scored > 0 {
		meta = fmt.Sprintf(T("平均 %.1f"), avg/float64(len(spec.Ratings)))
	}
	cardTitleRow(c, p, spec.Title, meta)
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		for i, it := range spec.Ratings {
			i, it := i, it
			sc := it.Score
			if v, ok := st.vals["rate:"+strconvItoa(i)]; ok {
				sc = v
			}
			maxStars := int(math.Round(it.Max))
			if maxStars < 1 {
				maxStars = 5
			}
			if maxStars > 10 {
				maxStars = 10
			}
			row := ui.Column(c).Key("rate-row:"+strconvItoa(i)).FillWidth().
				Padding(9, 8, 9, 8).Radius(11)
			bgT := ui.Transparent
			if row.Hovered() {
				bgT = p.surfaceHov
			}
			row.Background(row.AnimateColor("rate-bg", bgT, rendererHoverDur(c)))
			row.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, it.Name).FontSize(13.5).FontWeight(540).TextColor(p.text).Grow(1).MaxLines(1)
					ui.Text(c, fmt.Sprintf("%.1f / %d", sc, maxStars)).FontSize(11.5).FontWeight(540).TextColor(p.muted)
				})
				ui.Row(c).AlignItems(ui.Center).Gap(2).Children(func() {
					for s := 0; s < maxStars; s++ {
						s := s
						filled := float64(s) < sc
						star := ui.Box(c).Key("star:"+strconvItoa(i)+":"+strconvItoa(s)).
							Size(22, 22).Radius(6).Center().Cursor(ui.CursorPointer).
							Label(it.Name + T(" 评分")).Tooltip(strconvItoa(s+1) + T(" 星")).OnClick(func() {
							if sc == float64(s+1) {
								delete(st.vals, "rate:"+strconvItoa(i))
							} else {
								st.vals["rate:"+strconvItoa(i)] = float64(s + 1)
							}
							a.cardStateSave(st.cardHash, st)
							a.redraw()
						})
						sb := ui.Transparent
						if star.Hovered() {
							sb = p.surfacePress
						}
						star.Background(star.AnimateColor("star-bg", sb, rendererHoverDur(c)))
						star.Children(func() {
							icon, col := iconStar, p.faint
							if filled {
								icon, col = iconStarFill, p.warn
							}
							ui.Icon(c, icon).Size(14, 14).TextColor(col)
						})
					}
					if it.Note != "" {
						ui.Text(c, it.Note).FontSize(11.5).TextColor(p.faint).Grow(1).MaxLines(1).Margin(6, 0, 0, 0)
					}
				})
			})
		}
	})
}

// ---- timeline --------------------------------------------------------------

// renderCardTimeline shows a vertical timeline of events: a quiet rail with
// ring nodes, time chips and title + detail on the right. The newest node
// (first event) carries a soft accent halo so the eye lands on it first.
func (a *App) renderCardTimeline(c *ui.Context, p palette, spec *cardSpec) {
	cardTitleRow(c, p, spec.Title, strconvItoa(len(spec.Events))+T(" 个节点"))
	n := len(spec.Events)
	if n == 0 {
		return
	}
	ui.Column(c).FillWidth().Padding(0, 2, 0, 0).Children(func() {
		for i, ev := range spec.Events {
			i, ev := i, ev
			last := i == n-1
			row := ui.Row(c).Key("tl:" + strconvItoa(i)).FillWidth().AlignItems(ui.Start)
			if last {
				row.Padding(0, 0, 2, 28)
			} else {
				row.Padding(0, 0, 14, 28)
			}
			row.Draw(func(pt *ui.Painter, r ui.Rect) {
				cx := r.X + 9
				dy := r.Y + 11
				// Track: the first row starts at its node, the last ends there,
				// middle rows run edge to edge so the rail reads as one line.
				y0, y1 := r.Y, r.Y+r.H
				if i == 0 {
					y0 = dy
				}
				if last {
					y1 = dy
				}
				if y1 > y0+0.5 {
					pt.Fill(ui.Rect{X: cx - 0.75, Y: y0, W: 1.5, H: y1 - y0},
						p.accent.Alpha(0.20), 0.75)
				}
				if i == 0 {
					// Newest node: accent core with a soft halo.
					pt.FillPath(new(ui.Path).Circle(cx, dy, 8.5), p.accent.Alpha(0.10))
					pt.FillPath(new(ui.Path).Circle(cx, dy, 4.6), p.accent)
					pt.FillPath(new(ui.Path).Circle(cx, dy, 1.9), p.surface)
				} else {
					pt.FillPath(new(ui.Path).Circle(cx, dy, 4.6), p.surface)
					pt.StrokePath(new(ui.Path).Circle(cx, dy, 4.2), 1.5, p.accent.Alpha(0.50))
					pt.FillPath(new(ui.Path).Circle(cx, dy, 1.9), p.accent.Alpha(0.80))
				}
			})
			row.Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						if ev.Time != "" {
							ui.Row(c).Height(21).Padding(0, 8).Radius(7).
								Background(p.accent.Alpha(0.10)).AlignItems(ui.Center).
								Children(func() {
									ui.Text(c, ev.Time).FontSize(11).FontWeight(600).
										LetterSpacing(0.2).TextColor(p.accent).MaxLines(1)
								})
						}
						ui.Text(c, ev.Title).FontSize(13.5).FontWeight(560).
							TextColor(p.text).Grow(1)
					})
					if ev.Detail != "" {
						ui.Text(c, ev.Detail).FontSize(12).LineHeight(1.55).
							TextColor(p.muted).FillWidth()
					}
				})
			})
		}
	})
}

// ---- proscons --------------------------------------------------------------

// renderCardProsCons shows two balanced columns: 优点 on the left with a soft
// green tint, 缺点 on the right with a soft red tint.
func (a *App) renderCardProsCons(c *ui.Context, p palette, spec *cardSpec) {
	cardTitleRow(c, p, spec.Title, "")
	ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
		col := func(title string, items []string, icon *ui.SVG, tone ui.Color, iconColor ui.Color) {
			ui.Column(c).Grow(1).Background(tone.Alpha(0.08)).Radius(14).
				Padding(12, 12, 12, 12).Gap(7).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
					ui.Icon(c, icon).Size(12, 12).TextColor(iconColor)
					ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(iconColor)
				})
				if len(items) == 0 {
					ui.Text(c, "—").FontSize(12).TextColor(p.faint)
				}
				for _, it := range items {
					ui.Row(c).AlignItems(ui.Start).Gap(6).Children(func() {
						dot := ui.Box(c).Size(4, 4).Radius(2).Background(iconColor.Alpha(0.6)).Shrink(0)
						dot.Margin(6, 0, 0, 0)
						ui.Text(c, it).FontSize(12.5).LineHeight(1.55).TextColor(p.text).Grow(1)
					})
				}
			})
		}
		col(T("优点"), spec.Pros, iconCheck, p.ok, p.ok)
		col(T("缺点"), spec.Cons, iconX, p.danger, p.danger)
	})
}

// ---- faq -------------------------------------------------------------------

// renderCardFaq shows a quiet accordion of questions; clicking a row reveals
// its answer with a small chevron rotation.
func (a *App) renderCardFaq(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	if st.faqOpen == nil {
		st.faqOpen = map[int]bool{}
	}
	cardTitleRow(c, p, spec.Title, strconvItoa(len(spec.Faq))+T(" 个问题"))
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		for i, it := range spec.Faq {
			i, it := i, it
			open := st.faqOpen[i]
			row := ui.Column(c).Key("faq:" + strconvItoa(i)).FillWidth().Radius(11)
			row.Padding(10, 10, 10, 10)
			bgT := ui.Transparent
			if row.Hovered() || open {
				bgT = p.surfaceHov
			}
			row.Background(row.AnimateColor("faq-bg", bgT, rendererHoverDur(c)))
			row.Children(func() {
				hdr := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).
					Cursor(ui.CursorPointer).Label(it.Q).OnClick(func() {
					st.faqOpen[i] = !open
					a.redraw()
				})
				hdr.Children(func() {
					ui.Text(c, it.Q).FontSize(13.5).FontWeight(560).LineHeight(1.5).
						TextColor(p.text).Grow(1)
					chev := ui.Icon(c, iconChevron)
					rot := float32(0)
					if open {
						rot = 90
					}
					chev.Size(12, 12).TextColor(p.faint).Rotate(chev.AnimateTo("faq-rot", rot, rendererHoverDur(c)))
				})
				if open {
					ui.Text(c, it.A).FontSize(12.5).LineHeight(1.65).TextColor(p.muted).
						FillWidth().Selectable().Margin(6, 0, 0, 0)
				}
			})
		}
	})
}

// ---- budget ----------------------------------------------------------------

// cardMoney formats an amount with thousands separators and the card's unit.
func cardMoney(v float64, unit string) string {
	neg := v < 0
	a := math.Abs(v)
	var num string
	if math.Abs(a-math.Round(a)) < 0.005 {
		num = formatThousandsInt(int64(math.Round(a)))
	} else {
		num = fmt.Sprintf("%.2f", a)
	}
	if neg {
		num = "-" + num
	}
	if unit == "" || unit == "元" || unit == "¥" || unit == "￥" {
		return "¥" + num
	}
	return num + " " + unit
}

// renderCardBudget shows a simple budget/expense breakdown with a total and
// proportional bars.
func (a *App) renderCardBudget(c *ui.Context, p palette, spec *cardSpec) {
	total := 0.0
	maxAbs := 0.0
	for _, it := range spec.Budget {
		total += it.Amount
		if v := math.Abs(it.Amount); v > maxAbs {
			maxAbs = v
		}
	}
	cardTitleRow(c, p, spec.Title, T("合计 ")+cardMoney(total, spec.Unit))
	ui.Column(c).FillWidth().Gap(9).Children(func() {
		for i, it := range spec.Budget {
			i, it := i, it
			frac := float32(0)
			if maxAbs > 0 {
				frac = float32(math.Abs(it.Amount) / maxAbs)
			}
			ui.Column(c).Key("bud:" + strconvItoa(i)).FillWidth().Gap(5).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, it.Label).FontSize(13).FontWeight(520).TextColor(p.text).Grow(1).MaxLines(1)
					if it.Note != "" {
						ui.Text(c, it.Note).FontSize(11).TextColor(p.faint).MaxLines(1)
					}
					ui.Text(c, cardMoney(it.Amount, spec.Unit)).FontSize(13).FontWeight(580).
						TextColor(pickColor(it.Amount < 0, p.danger, p.text))
				})
				bar := ui.Row(c).FillWidth().Height(6).Radius(3).Background(p.surfaceHov).Clip()
				bar.Children(func() {
					col := p.accent
					if it.Amount < 0 {
						col = p.danger
					}
					ui.Box(c).WidthPercent(frac * 100).Height(6).Radius(3).
						Background(col.Alpha(0.75)).IgnoreInput(true)
				})
			})
		}
	})
}
