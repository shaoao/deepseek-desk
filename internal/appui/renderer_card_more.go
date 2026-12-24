package appui

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// ---- poll (投票) -------------------------------------------------------------

// renderCardPoll shows a single-choice poll with Apple-style rounded progress
// tracks, aligned vote columns and persistent local selection.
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
	meta := "点击投票"
	if total > 0 {
		meta = strconvItoa(total) + " 票"
	}
	cardHeader(c, p, "poll", spec.Title, meta)
	tone := cardTone(p, "poll")
	if spec.Question != "" {
		qb := ui.Column(c).FillWidth().Radius(12).Padding(11, 13, 11, 13).
			Background(tone.Alpha(0.08)).Border(1, tone.Alpha(0.14))
		qb.Children(func() {
			ui.Text(c, spec.Question).FontSize(14).FontWeight(620).LineHeight(1.5).
				TextColor(p.text).FillWidth()
		})
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		for i, opt := range spec.Options {
			i, opt := i, opt
			frac := float32(0)
			if total > 0 {
				frac = float32(counts[i]) / float32(total)
			}
			picked := i == pick
			row := ui.Box(c).Key("poll:" + strconvItoa(i)).FillWidth().Height(46).Radius(13).
				Clip().Cursor(ui.CursorPointer).Label(opt).OnClick(func() {
				if pick == i {
					delete(st.vals, "poll:pick")
				} else {
					st.vals["poll:pick"] = float64(i + 1)
				}
				a.cardStateSave(st.cardHash, st)
				a.redraw()
			})
			bgT := p.surfaceHov.Alpha(0.75)
			bdT := p.hairline
			if picked {
				bgT = tone.Alpha(0.11)
				bdT = tone.Alpha(0.32)
			} else if row.Hovered() {
				bgT = p.surfaceHov
				bdT = p.border
			}
			sc := row.AnimateTo("poll-press", pressScale(row.Pressed()), motionPress)
			row.Border(1, row.AnimateColor("poll-bd", bdT, rendererHoverDur(c))).
				Background(row.AnimateColor("poll-bg", bgT, rendererHoverDur(c))).Scale(sc, sc)
			row.Children(func() {
				barW := row.AnimateTo("poll-w", frac, ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut})
				ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).WidthPercent(barW * 100).
					LinearGradient(ui.LinearGradient{Angle: 90, From: tone.Alpha(0.06), To: tone.Alpha(0.18)}).
					IgnoreInput(true)
				ui.Row(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).
					AlignItems(ui.Center).Padding(0, 12, 0, 12).Gap(8).IgnoreInput(true).Children(func() {
					circle := ui.Box(c).Size(20, 20).Radius(10).Center().Shrink(0).
						Border(1.5, pickColor(picked, tone, p.borderStrong))
					if picked {
						circle.Background(tone).Border(1.5, tone)
						circle.Children(func() {
							ui.Icon(c, iconCheck).Size(11, 11).TextColor(ui.Hex("#ffffff"))
						})
					}
					ui.Text(c, opt).FontSize(13.5).FontWeight(pickInt(picked, 620, 540)).TextColor(p.text).Grow(1).MaxLines(1)
					if total > 0 {
						ui.Text(c, strconvItoa(counts[i])+" 票").FontSize(11).TextColor(p.faint).Width(40).TextAlign(ui.End)
						ui.Text(c, fmt.Sprintf("%.0f%%", math.Round(float64(frac)*100))).
							FontSize(12.5).FontWeight(620).TextColor(pickColor(picked, tone, p.text)).Width(36).TextAlign(ui.End)
					}
				})
			})
		}
	})
	if pick >= 0 && pick < len(spec.Options) {
		ui.Text(c, "已投给「"+spec.Options[pick]+"」· 再次点击可撤回").FontSize(11).TextColor(p.faint).Padding(0, 2, 0, 0)
	}
}

// ---- rating (评分) -----------------------------------------------------------

func (a *App) renderCardRating(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	if st.vals == nil {
		st.vals = map[string]float64{}
	}
	avg, scored, sum := 0.0, 0, 0.0
	for i, it := range spec.Ratings {
		sc := it.Score
		if v, ok := st.vals["rate:"+strconvItoa(i)]; ok {
			sc = v
		}
		sum += sc
		if sc > 0 {
			scored++
		}
	}
	avg = sum / float64(maxInt(len(spec.Ratings), 1))
	meta := fmt.Sprintf("%d 项评分", len(spec.Ratings))
	if len(spec.Ratings) > 0 {
		meta = fmt.Sprintf("平均 %.1f 分", avg)
	}
	cardHeader(c, p, "rating", spec.Title, meta)
	tone := cardTone(p, "rating")

	hero := ui.Column(c).FillWidth().Radius(14).Padding(12, 14, 12, 14).
		Background(tone.Alpha(0.09)).Border(1, tone.Alpha(0.14))
	hero.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, fmt.Sprintf("%.1f", avg)).FontSize(32).FontWeight(680).LetterSpacing(-0.8).TextColor(p.text)
			ui.Column(c).Gap(3).Children(func() {
				ui.Row(c).Gap(2).Children(func() {
					for s := 0; s < 5; s++ {
						ic, col := iconStar, p.borderStrong
						if avg >= float64(s)+0.5 {
							ic, col = iconStarFill, tone
						}
						ui.Icon(c, ic).Size(14, 14).TextColor(col)
					}
				})
				ui.Text(c, fmt.Sprintf("%d 个评分项 · %d 项已打分", len(spec.Ratings), scored)).FontSize(11).TextColor(p.muted)
			})
		})
	})

	ui.Column(c).FillWidth().Gap(6).Children(func() {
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
				Padding(10, 12, 10, 12).Radius(13).Border(1, p.hairline).Gap(7)
			bgT := rendererSurfaceColor(p)
			if row.Hovered() {
				bgT = p.surfaceHov.Alpha(0.6)
			}
			row.Background(row.AnimateColor("rate-bg", bgT, rendererHoverDur(c)))
			row.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, it.Name).FontSize(13.5).FontWeight(580).TextColor(p.text).Grow(1).MaxLines(2)
					pill := ui.Row(c).Height(22).Padding(0, 8).Radius(11).AlignItems(ui.Center).
						Background(tone.Alpha(0.11))
					pill.Children(func() {
						ui.Text(c, fmt.Sprintf("%.1f / %d", sc, maxStars)).FontSize(11).FontWeight(620).TextColor(tone)
					})
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(2).Children(func() {
					for s := 0; s < maxStars; s++ {
						s := s
						filled := float64(s) < sc
						star := ui.Box(c).Key("star:"+strconvItoa(i)+":"+strconvItoa(s)).
							Size(28, 26).Radius(8).Center().Cursor(ui.CursorPointer).
							Label(it.Name + " 评分").Tooltip(strconvItoa(s+1) + " 星").OnClick(func() {
							if sc == float64(s+1) {
								delete(st.vals, "rate:"+strconvItoa(i))
							} else {
								st.vals["rate:"+strconvItoa(i)] = float64(s + 1)
							}
							a.cardStateSave(st.cardHash, st)
							a.redraw()
						})
						scAnim := star.AnimateTo("star-sc", ifFloat(star.Hovered(), 1.12, 1), motionHover)
						star.Scale(scAnim, scAnim)
						star.Children(func() {
							icon, col := iconStar, p.borderStrong
							if filled {
								icon, col = iconStarFill, tone
							}
							ui.Icon(c, icon).Size(18, 18).TextColor(col)
						})
					}
					if it.Note != "" {
						ui.Text(c, it.Note).FontSize(11.5).TextColor(p.faint).Grow(1).MaxLines(1).Margin(6, 0, 0, 0).TextAlign(ui.End)
					}
				})
			})
		}
	})
}

// ---- timeline (时间线) -------------------------------------------------------

func (a *App) renderCardTimeline(c *ui.Context, p palette, spec *cardSpec) {
	cardHeader(c, p, "timeline", spec.Title, strconvItoa(len(spec.Events))+" 个节点")
	tone := cardTone(p, "timeline")
	ui.Column(c).FillWidth().Padding(2, 0, 2, 2).Children(func() {
		for i, ev := range spec.Events {
			i, ev := i, ev
			ui.Row(c).Key("tl:" + strconvItoa(i)).FillWidth().AlignItems(ui.Stretch).Gap(13).Children(func() {
				rail := ui.Column(c).AlignItems(ui.Center).Width(18).Shrink(0)
				rail.Children(func() {
					ring := ui.Box(c).Size(18, 18).Radius(9).Center().Background(tone.Alpha(0.16)).Margin(3, 0, 0, 0)
					ring.Children(func() {
						ui.Box(c).Size(8, 8).Radius(4).Background(tone)
					})
					if i < len(spec.Events)-1 {
						ui.Box(c).Width(2).Grow(1).Background(p.hairline).Margin(3, 0, 0, 0)
					}
				})
				body := ui.Column(c).Grow(1).Gap(4).Padding(1, 0, 2, 0).Margin(0, 0, 14, 0)
				if i == len(spec.Events)-1 {
					body.Margin(1, 0, 0, 0)
				}
				body.Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
						if ev.Time != "" {
							pill := ui.Row(c).Height(22).Padding(0, 8).Radius(7).AlignItems(ui.Center).
								Background(tone.Alpha(0.1))
							pill.Children(func() {
								ui.Text(c, ev.Time).FontSize(11).FontWeight(600).TextColor(tone).MaxLines(1)
							})
						}
						ui.Text(c, ev.Title).FontSize(14).FontWeight(610).LineHeight(1.4).TextColor(p.text)
					})
					if ev.Detail != "" {
						ui.Text(c, ev.Detail).FontSize(12.5).LineHeight(1.6).TextColor(p.muted).FillWidth()
					}
				})
			})
		}
	})
}

// ---- proscons (优缺点) -------------------------------------------------------

func (a *App) renderCardProsCons(c *ui.Context, p palette, spec *cardSpec) {
	cardHeader(c, p, "proscons", spec.Title, fmt.Sprintf("%d 优点 · %d 缺点", len(spec.Pros), len(spec.Cons)))
	ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(10).Children(func() {
		col := func(title string, items []string, icon *ui.SVG, tone ui.Color) {
			colEl := ui.Column(c).Grow(1).Basis(0).Background(tone.Alpha(ifFloat(p.dark, 0.11, 0.07))).
				Border(1, tone.Alpha(0.16)).Radius(16).Padding(13, 13, 13, 13).Gap(9)
			colEl.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
					badge := ui.Box(c).Size(24, 24).Radius(8).Center().Background(tone.Alpha(0.15))
					badge.Children(func() {
						ui.Icon(c, icon).Size(13, 13).TextColor(tone)
					})
					ui.Text(c, title).FontSize(13).FontWeight(640).TextColor(tone).Grow(1)
					ui.Text(c, strconvItoa(len(items))).FontSize(12).FontWeight(620).TextColor(tone.Alpha(0.75))
				})
				ui.Box(c).Height(1).FillWidth().Background(tone.Alpha(0.14))
				if len(items) == 0 {
					ui.Text(c, "暂无").FontSize(12).TextColor(p.faint).Padding(4, 0, 4, 0)
				}
				for _, it := range items {
					ui.Row(c).AlignItems(ui.Start).Gap(7).Children(func() {
						ui.Icon(c, icon).Size(12, 12).TextColor(tone).Margin(4, 0, 0, 0).Shrink(0)
						ui.Text(c, it).FontSize(12.5).LineHeight(1.58).TextColor(p.text).Grow(1)
					})
				}
			})
		}
		col("优点", spec.Pros, iconCheck, p.ok)
		col("缺点", spec.Cons, iconX, p.danger)
	})
}

// ---- faq (常见问题) ----------------------------------------------------------

func (a *App) renderCardFaq(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	if st.faqOpen == nil {
		st.faqOpen = map[int]bool{}
	}
	cardHeaderCustom(c, p, "faq", spec.Title, strconvItoa(len(spec.Faq))+" 个问题", func() {
		cardGhostAction(c, p, iconChevronD, "展开/收起", "展开或收起全部问题", func() {
			allOpen := len(spec.Faq) > 0
			for i := range spec.Faq {
				if !st.faqOpen[i] {
					allOpen = false
					break
				}
			}
			for i := range spec.Faq {
				st.faqOpen[i] = !allOpen
			}
			a.redraw()
		})
	})
	tone := cardTone(p, "faq")
	ui.Column(c).FillWidth().Gap(7).Children(func() {
		for i, it := range spec.Faq {
			i, it := i, it
			open := st.faqOpen[i]
			row := ui.Column(c).Key("faq:"+strconvItoa(i)).FillWidth().Radius(13).Clip().
				Border(1, pickColor(open, tone.Alpha(0.24), p.hairline)).
				Background(pickColor(open, tone.Alpha(0.05), rendererSurfaceColor(p)))
			row.Children(func() {
				hdr := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).
					Padding(11, 12, 11, 12).Cursor(ui.CursorPointer).Label(it.Q).OnClick(func() {
					st.faqOpen[i] = !open
					a.redraw()
				})
				hdr.Children(func() {
					qb := ui.Box(c).Size(24, 24).Radius(8).Center().Background(tone.Alpha(0.11))
					qb.Children(func() {
						ui.Text(c, "Q").FontSize(11.5).FontWeight(700).TextColor(tone)
					})
					ui.Text(c, it.Q).FontSize(13.5).FontWeight(590).LineHeight(1.5).
						TextColor(p.text).Grow(1)
					chev := ui.Icon(c, iconChevron)
					rot := float32(0)
					if open {
						rot = 90
					}
					chev.Size(13, 13).TextColor(p.faint).Rotate(chev.AnimateTo("faq-rot", rot, rendererHoverDur(c)))
				})
				if open {
					ans := ui.Column(c).FillWidth().Padding(0, 14, 12, 14).Children(func() {
						inner := ui.Column(c).FillWidth().Padding(9, 11, 9, 11).Radius(10).
							Background(p.surfaceHov.Alpha(0.65)).BorderWidth(0, 0, 0, 2).BorderColor(tone.Alpha(0.5))
						inner.Children(func() {
							ui.Text(c, it.A).FontSize(12.5).LineHeight(1.65).TextColor(p.muted).
								FillWidth().Selectable()
						})
					})
					if !rendererReduceMotion(c) {
						ans.Transition(ui.ElementTransition{Duration: 180 * time.Millisecond, Ease: ui.EaseOut,
							Enter: &ui.Motion{Opacity: 0, Y: -4}})
					}
				}
			})
		}
	})
}

// ---- budget (预算明细) -------------------------------------------------------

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

func (a *App) renderCardBudget(c *ui.Context, p palette, spec *cardSpec) {
	unit := spec.Unit
	if unit == "" {
		unit = "元"
	}
	total, outSum, inSum := 0.0, 0.0, 0.0
	for _, it := range spec.Budget {
		total += it.Amount
		if it.Amount >= 0 {
			outSum += it.Amount
		} else {
			inSum += -it.Amount
		}
	}
	cardHeader(c, p, "budget", spec.Title, fmt.Sprintf("%d 项明细", len(spec.Budget)))
	tone := cardTone(p, "budget")

	hero := ui.Column(c).FillWidth().Radius(16).Padding(14, 16, 14, 16).Gap(10).
		Border(1, tone.Alpha(0.16))
	hero.LinearGradient(ui.LinearGradient{Angle: 135, From: tone.Alpha(0.12), To: p.surfaceHov.Alpha(0.6)})
	hero.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.End).Children(func() {
			ui.Column(c).Gap(3).Children(func() {
				ui.Text(c, "净支出合计").FontSize(11.5).FontWeight(550).TextColor(p.muted)
				ui.Text(c, cardMoney(total, unit)).FontSize(30).FontWeight(680).LetterSpacing(-0.8).TextColor(p.text)
			})
			ui.Spacer(c)
			ui.Column(c).AlignItems(ui.End).Gap(4).Children(func() {
				ui.Text(c, "支出 "+cardMoney(outSum, unit)).FontSize(11.5).FontWeight(540).TextColor(p.muted)
				ui.Text(c, "收入/冲减 "+cardMoney(inSum, unit)).FontSize(11.5).FontWeight(540).TextColor(p.ok)
			})
		})
		if outSum > 0 {
			ui.Row(c).FillWidth().Height(8).Radius(4).Clip().Children(func() {
				drawn := float32(0)
				for i, it := range spec.Budget {
					if it.Amount <= 0 {
						continue
					}
					pct := float32(it.Amount / outSum * 100)
					if pct <= 0 {
						continue
					}
					drawn += pct
					col := chartPalette(p.dark)[i%len(chartPalette(p.dark))]
					ui.Box(c).WidthPercent(pct).Height(8).Background(col).IgnoreInput(true)
				}
				if drawn < 99.5 {
					ui.Box(c).Grow(1).Height(8).Background(p.hairline)
				}
			})
		}
	})

	ui.Column(c).FillWidth().Gap(11).Children(func() {
		colors := chartPalette(p.dark)
		for i, it := range spec.Budget {
			i, it := i, it
			frac := float32(0)
			if outSum > 0 && it.Amount > 0 {
				frac = clampFloat(float32(it.Amount/outSum), 0, 1)
			}
			col := colors[i%len(colors)]
			if it.Amount < 0 {
				col = p.ok
			}
			ui.Column(c).Key("bud:" + strconvItoa(i)).FillWidth().Gap(5).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Box(c).Size(8, 8).Radius(3).Background(col).Shrink(0)
					ui.Text(c, it.Label).FontSize(13).FontWeight(540).TextColor(p.text).MaxLines(1)
					if it.Note != "" {
						ui.Text(c, it.Note).FontSize(11).TextColor(p.faint).Grow(1).MaxLines(1).TextAlign(ui.End)
					} else {
						ui.Spacer(c)
					}
					amtCol := p.text
					if it.Amount < 0 {
						amtCol = p.ok
					}
					ui.Text(c, cardMoney(it.Amount, unit)).FontSize(13).FontWeight(620).TextColor(amtCol)
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					bar := ui.Row(c).Grow(1).Height(5).Radius(3).Background(p.surfaceHov).Clip()
					bar.Children(func() {
						if frac > 0 {
							ui.Box(c).WidthPercent(frac * 100).Height(5).Radius(3).
								Background(col.Alpha(0.78)).IgnoreInput(true)
						}
					})
					if outSum > 0 {
						ui.Text(c, fmt.Sprintf("%.0f%%", frac*100)).FontSize(10.5).TextColor(p.faint).Width(30).TextAlign(ui.End)
					}
				})
			})
		}
	})
}
