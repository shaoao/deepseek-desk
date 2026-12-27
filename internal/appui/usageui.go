package appui

import (
	"fmt"
	"strings"
	"time"

	"deepmac/internal/i18n"
	"deepmac/internal/model"

	"github.com/egoist/mygo/ui"
)

func (a *App) loadUsageLedger() {
	if a.store == nil {
		return
	}
	if days, err := a.store.LoadUsageDays(60); err == nil {
		a.usageDays = days
	}
	a.usageLoadedAt = time.Now()
}

func formatLedgerCost(v float64) string {
	if v <= 0 {
		return "¥0.00"
	}
	if v >= 1 {
		return fmt.Sprintf("¥%.2f", v)
	}
	if v >= 0.01 {
		return fmt.Sprintf("¥%.4f", v)
	}
	return fmt.Sprintf("¥%.6f", v)
}

func ledgerDayLabel(day string) string {
	t, err := time.ParseInLocation("2006-01-02", day, time.Local)
	if err != nil {
		return day
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	diff := int(today.Sub(t).Hours() / 24)
	switch diff {
	case 0:
		return T("今天")
	case 1:
		return T("昨天")
	default:
		if t.Year() == now.Year() {
			return t.Format("01/02")
		}
		return t.Format("2006/01/02")
	}
}

// renderUsageLedger draws today's totals plus expandable daily history inside
// Settings → Account. Everything is persisted locally in usage_ledger.
func (a *App) renderUsageLedger(c *ui.Context, p palette) {
	todayKey := time.Now().Format("2006-01-02")
	var today model.UsageDay
	for _, d := range a.usageDays {
		if d.Day == todayKey {
			today = d
			break
		}
	}

	// Today summary: a quiet hero card with three even metrics separated by
	// hairlines, a clean departure from the old stacked grey boxes.
	ui.Column(c).FillWidth().Background(p.surface).Border(1, p.border).Radius(14).
		Padding(16, 16, 14, 16).Gap(14).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, T("今日消耗")).FontSize(13).FontWeight(620).TextColor(p.text)
			ui.Text(c, "· "+ledgerFullDate(todayKey)).FontSize(11).TextColor(p.faint).Grow(1)
			badge := ui.Row(c).Height(22).Padding(0, 9).Radius(11).AlignItems(ui.Center).
				Background(p.accent.Alpha(0.12))
			badge.Children(func() {
				ui.Text(c, fmt.Sprintf(T("%d 轮"), today.Turns)).FontSize(11).FontWeight(560).TextColor(p.accent)
			})
		})

		// Three-column metric row with hairline dividers.
		ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
			a.ledgerMetric(c, p, "TOKENS", formatUsageThousands(today.Tokens), true)
			ui.Box(c).Width(1).Background(p.hairline).Margin(6, 0)
			a.ledgerMetric(c, p, T("金额"), formatLedgerCost(today.CostCNY), false)
			ui.Box(c).Width(1).Background(p.hairline).Margin(6, 0)
			a.ledgerMetric(c, p, T("对话数"), strconvItoa(today.Turns), false)
		})

		// Seven-day activity strip: a subtle bar for each recent day.
		if bars := a.ledgerBars(c, p, todayKey); len(bars) > 0 {
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, T("近 7 日")).FontSize(10.5).FontWeight(560).TextColor(p.faint).Grow(1)
					ui.Text(c, T("本地记录 · 自动保存")).FontSize(10).TextColor(p.faint)
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Children(func() {
					for _, b := range bars {
						ui.Column(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(4).Children(func() {
							ui.Box(c).FillWidth().Height(28).AlignItems(ui.End).Children(func() {
								ui.Box(c).FillWidth().Height(b.h).Radius(2).Background(b.color)
							})
							ui.Text(c, b.label).FontSize(9.5).TextColor(p.faint)
						})
					}
				})
			})
		}
	})

	// Daily history card: a calm header, then one refined day cell per date.
	// Each cell pairs a compact calendar tile with the day's totals; expanding
	// reveals an inset ledger panel with time pills and per-item detail rows.
	ui.Column(c).FillWidth().Background(p.surface).Border(1, p.border).Radius(14).
		Padding(10, 12, 12, 12).Gap(2).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(2, 4, 8, 4).Children(func() {
			tile := ui.Box(c).Size(32, 32).Radius(9).Center().Background(p.accent.Alpha(0.10)).Shrink(0)
			tile.Children(func() { ui.Icon(c, iconClock).Size(15, 15).TextColor(p.accent) })
			ui.Column(c).Grow(1).Gap(2).Clip().Children(func() {
				ui.Text(c, T("每日明细")).FontSize(13.5).FontWeight(650).TextColor(p.text)
				ui.Text(c, fmt.Sprintf(T("最近 %d 天 · 自动保存在本机"), len(a.usageDays))).
					FontSize(10.5).TextColor(p.faint).MaxLines(1)
			})
		})
		if len(a.usageDays) == 0 {
			ui.Column(c).FillWidth().Padding(14, 0, 10, 0).Gap(4).Children(func() {
				ui.Text(c, T("还没有消耗记录")).FontSize(12).FontWeight(540).TextColor(p.muted)
				ui.Text(c, T("完成一次回答后，这里会自动记录当日 Token 与金额明细。")).
					FontSize(11).LineHeight(1.5).TextColor(p.faint)
			})
			return
		}
		for i, d := range a.usageDays {
			d := d
			if i > 0 {
				div := ui.Row(c).FillWidth().Height(1).Children(func() {
					ui.Box(c).Width(48)
					ui.Box(c).Grow(1).Height(1).Background(p.hairline)
				})
				div.Opacity(0.9)
			}
			open := a.usageOpenDays[d.Day]
			row := ui.Column(c).Key("usage-day:"+d.Day).FillWidth().Padding(9, 8, 9, 8).Gap(7).
				Radius(12).Cursor(ui.CursorPointer).Label(T("展开 ") + d.Day + T(" 消耗明细")).
				OnClick(func() {
					if a.usageOpenDays == nil {
						a.usageOpenDays = map[string]bool{}
					}
					a.usageOpenDays[d.Day] = !open
					a.redraw()
				})
			hovered := row.Hovered()
			bgT := ui.Transparent
			if hovered {
				bgT = p.surfaceHov
			}
			row.Background(row.AnimateColor("uday-bg", bgT, motionHover))
			row.Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(11).Children(func() {
					a.ledgerDateTile(c, p, d.Day)
					ui.Column(c).Grow(1).Gap(2).Clip().Children(func() {
						ui.Text(c, ledgerDayTitle(d.Day)).FontSize(13).FontWeight(620).TextColor(p.text).
							MaxLines(1)
						ui.Text(c, fmt.Sprintf(T("%d 轮 · %s tokens"), d.Turns, formatUsageThousands(d.Tokens))).
							FontSize(10.5).TextColor(p.faint).MaxLines(1)
					})
					ui.Text(c, formatLedgerCost(d.CostCNY)).FontSize(13).FontWeight(650).TextColor(p.text)
					chevWrap := ui.Box(c).Size(24, 24).Radius(12).Center().Shrink(0).
						Background(p.surfaceHov)
					chevWrap.Children(func() {
						chev := ui.Icon(c, iconChevronD)
						rotTarget := float32(0)
						if open {
							rotTarget = 180
						}
						rot := chev.AnimateTo("uday-rot", rotTarget, motionHover)
						chev.Size(12, 12).TextColor(p.muted).Rotate(rot)
					})
				})
				if !open {
					return
				}
				// Inset ledger panel, aligned under the row's text column.
				ui.Row(c).FillWidth().Children(func() {
					ui.Box(c).Width(48).Shrink(0)
					panel := ui.Column(c).Grow(1).Background(p.sidebarSolid).Border(1, p.hairline).
						Radius(10).Padding(4, 10, 6, 10)
					panel.Children(func() {
						if len(d.Records) == 0 {
							ui.Text(c, T("当日暂无调用明细")).FontSize(10.5).TextColor(p.faint).
								Padding(7, 0, 9, 0)
							return
						}
						for ri, rec := range d.Records {
							rec := rec
							if ri > 0 {
								ui.Box(c).Height(1).FillWidth().Background(p.hairline)
							}
							ui.Column(c).FillWidth().Padding(7, 0, 7, 0).Gap(4).Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
									if rec.CreatedAt > 0 {
										pill := ui.Box(c).Padding(2, 6, 2, 6).Radius(6).
											Background(p.accent.Alpha(0.10)).Shrink(0)
										pill.Children(func() {
											ui.Text(c, time.UnixMilli(rec.CreatedAt).Format("15:04")).
												FontSize(9.5).FontWeight(620).TextColor(p.accent)
										})
									}
									title := strings.TrimSpace(rec.Title)
									if title == "" {
										title = T("未命名对话")
									}
									ui.Text(c, title).FontSize(11.5).FontWeight(540).TextColor(p.text).
										Grow(1).MaxLines(1)
									ui.Text(c, formatUsageThousands(rec.Tokens)+" tokens").
										FontSize(10.5).TextColor(p.faint).Shrink(0)
									ui.Text(c, formatLedgerCost(rec.CostCNY)).FontSize(11.5).FontWeight(620).
										TextColor(p.text).Shrink(0)
								})
								if len(rec.Details) == 0 {
									return
								}
								ui.Column(c).FillWidth().Gap(2).Padding(0, 0, 2, 0).Children(func() {
									for _, it := range rec.Details {
										label := strings.TrimSpace(it.Title)
										q := strings.TrimSpace(it.Quantity)
										cost := strings.TrimSpace(it.Cost)
										if label == "" && q == "" && cost == "" {
											continue
										}
										ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
											ui.Text(c, label).FontSize(10.5).TextColor(p.muted).Grow(1).MaxLines(1)
											if q != "" {
												ui.Text(c, withTwoDecimals(q)).FontSize(10).TextColor(p.faint).Shrink(0)
											}
											if cost != "" {
												ui.Text(c, cost).FontSize(10.5).FontWeight(540).
													TextColor(p.muted).Shrink(0)
											}
										})
									}
								})
							})
						}
					})
				})
			})
		}
	})
}

// ledgerDateTile draws the compact calendar chip on each daily row: weekday
// on top, big day number below, tinted with the accent for today.
func (a *App) ledgerDateTile(c *ui.Context, p palette, day string) {
	t, err := time.ParseInLocation("2006-01-02", day, time.Local)
	if err != nil {
		return
	}
	now := time.Now()
	isToday := t.Year() == now.Year() && t.Month() == now.Month() && t.Day() == now.Day()
	bg := p.sidebarSolid
	fg := p.text
	wk := p.faint
	if isToday {
		bg = p.accent.Alpha(0.12)
		fg = p.accent
		wk = p.accent
	} else if p.border != (ui.Color{}) {
		bg = p.surfaceHov
	}
	tile := ui.Box(c).Size(40, 40).Radius(11).Center().Shrink(0).Background(bg)
	if !isToday {
		tile.Border(1, p.hairline)
	}
	tile.Children(func() {
		ui.Column(c).AlignItems(ui.Center).Gap(0).Children(func() {
			ui.Text(c, ledgerWeekdayLabel(t.Weekday())).FontSize(8.5).FontWeight(620).TextColor(wk)
			ui.Text(c, strconvItoa(t.Day())).FontSize(14).FontWeight(680).TextColor(fg).LetterSpacing(-0.2)
		})
	})
}

func ledgerWeekdayLabel(w time.Weekday) string {
	names := []string{T("周日"), T("周一"), T("周二"), T("周三"), T("周四"), T("周五"), T("周六")}
	if int(w) >= 0 && int(w) < len(names) {
		return names[w]
	}
	return ""
}

// ledgerDayTitle gives detailed days a friendlier date heading while keeping
// 今天/昨天 for the two most recent anchors.
func ledgerDayTitle(day string) string {
	t, err := time.ParseInLocation("2006-01-02", day, time.Local)
	if err != nil {
		return day
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	diff := int(today.Sub(t).Hours() / 24)
	switch diff {
	case 0:
		return T("今天")
	case 1:
		return T("昨天")
	}
	if i18n.English() {
		if t.Year() == now.Year() {
			return t.Format("Jan 2")
		}
		return t.Format("Jan 2, 2006")
	}
	if t.Year() == now.Year() {
		return fmt.Sprintf("%d月%d日", int(t.Month()), t.Day())
	}
	return fmt.Sprintf("%d年%d月%d日", t.Year(), int(t.Month()), t.Day())
}

func ledgerFullDate(day string) string {
	t, err := time.ParseInLocation("2006-01-02", day, time.Local)
	if err != nil {
		return day
	}
	return t.Format(T("2006 年 01 月 02 日"))
}

type ledgerBar struct {
	h     float32
	label string
	color ui.Color
}

// ledgerBars builds a seven-day token activity strip. Heights are relative to
// the busiest of the recent days, so the shape reads at a glance.
func (a *App) ledgerBars(c *ui.Context, p palette, todayKey string) []ledgerBar {
	byDay := map[string]int64{}
	for _, d := range a.usageDays {
		byDay[d.Day] = d.Tokens
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	var days []time.Time
	var vals []int64
	var max int64
	for i := 6; i >= 0; i-- {
		d := today.AddDate(0, 0, -i)
		key := d.Format("2006-01-02")
		v := byDay[key]
		days = append(days, d)
		vals = append(vals, v)
		if v > max {
			max = v
		}
	}
	if max == 0 {
		return nil
	}
	bars := make([]ledgerBar, 0, len(days))
	for i, d := range days {
		h := float32(3)
		if vals[i] > 0 && max > 0 {
			h = float32(4 + 24*float64(vals[i])/float64(max))
		}
		label := d.Format("01/02")
		if i == len(days)-1 {
			label = T("今")
		}
		color := p.surfacePress
		if vals[i] > 0 {
			color = p.accent.Alpha(0.30 + 0.55*float32(vals[i])/float32(max))
		}
		bars = append(bars, ledgerBar{h: h, label: label, color: color})
	}
	return bars
}

// ledgerMetric draws one metric in the summary row: an uppercase label, a
// large value and a quiet caption. The first column is emphasized.
func (a *App) ledgerMetric(c *ui.Context, p palette, label, value string, primary bool) {
	ui.Column(c).Grow(1).Basis(0).Gap(4).Padding(2, 12).Children(func() {
		ui.Text(c, label).FontSize(10).FontWeight(640).LetterSpacing(0.6).TextColor(p.faint)
		size := float32(17)
		color := p.text
		if primary {
			size = 20
			color = p.accent
		}
		ui.Text(c, value).FontSize(size).FontWeight(660).TextColor(color).MaxLines(1)
	})
}
