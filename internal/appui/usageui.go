package appui

import (
	"fmt"
	"strings"
	"time"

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
			a.ledgerMetric(c, p, "TOKENS", formatUsageThousands(today.Tokens), T("今日累计"), true)
			ui.Box(c).Width(1).Background(p.hairline).Margin(6, 0)
			a.ledgerMetric(c, p, T("金额"), formatLedgerCost(today.CostCNY), T("官方明细 / 估算"), false)
			ui.Box(c).Width(1).Background(p.hairline).Margin(6, 0)
			a.ledgerMetric(c, p, T("对话数"), strconvItoa(today.Turns), T("今日轮次"), false)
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

	// Daily history card.
	ui.Column(c).FillWidth().Background(p.surface).Border(1, p.border).Radius(14).
		Padding(12, 16, 10, 16).Gap(4).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, T("每日明细")).FontSize(13).FontWeight(620).TextColor(p.text).Grow(1)
			ui.Text(c, T("点击展开")).FontSize(10.5).TextColor(p.faint)
		})
		if len(a.usageDays) == 0 {
			ui.Column(c).FillWidth().Padding(14, 0, 10, 0).Gap(4).Children(func() {
				ui.Text(c, T("还没有消耗记录")).FontSize(12).FontWeight(540).TextColor(p.muted)
				ui.Text(c, T("完成一次回答后，这里会自动记录当日 Token 与金额明细。")).
					FontSize(11).LineHeight(1.5).TextColor(p.faint)
			})
			return
		}
		for _, d := range a.usageDays {
			d := d
			open := a.usageOpenDays[d.Day]
			row := ui.Column(c).Key("usage-day:"+d.Day).FillWidth().Padding(9, 0, 9, 0).Gap(6).
				Cursor(ui.CursorPointer).Label(T("展开 ") + d.Day + T(" 消耗明细")).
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
			row.Background(row.AnimateColor("uday-bg", bgT, motionHover)).Radius(9)
			row.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, ledgerDayLabel(d.Day)).FontSize(12.5).FontWeight(560).TextColor(p.text)
						ui.Text(c, fmt.Sprintf(T("%d 轮 · %s tokens"), d.Turns, formatUsageThousands(d.Tokens))).
							FontSize(10.5).TextColor(p.faint)
					})
					ui.Text(c, formatLedgerCost(d.CostCNY)).FontSize(12.5).FontWeight(600).TextColor(p.text)
					chev := ui.Icon(c, iconChevronD)
					rotTarget := float32(0)
					if open {
						rotTarget = 180
					}
					rot := chev.AnimateTo("uday-rot", rotTarget, motionHover)
					chev.Size(12, 12).TextColor(p.faint).Rotate(rot)
				})
				if !open {
					return
				}
				ui.Box(c).Height(1).FillWidth().Background(p.hairline)
				for _, rec := range d.Records {
					rec := rec
					ui.Column(c).FillWidth().Padding(3, 2, 6, 2).Gap(3).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
							tm := ""
							if rec.CreatedAt > 0 {
								tm = time.UnixMilli(rec.CreatedAt).Format("15:04") + " · "
							}
							ui.Text(c, tm+rec.Title).FontSize(11.5).FontWeight(500).TextColor(p.muted).
								Grow(1).MaxLines(1)
							ui.Text(c, formatUsageThousands(rec.Tokens)+".00 tokens").
								FontSize(11).TextColor(p.muted)
							ui.Text(c, formatLedgerCost(rec.CostCNY)).FontSize(11).FontWeight(540).TextColor(p.text)
						})
						if len(rec.Details) > 0 {
							parts := make([]string, 0, len(rec.Details))
							for _, it := range rec.Details {
								label := strings.TrimSpace(it.Title)
								q := strings.TrimSpace(it.Quantity)
								cost := strings.TrimSpace(it.Cost)
								seg := ""
								if label != "" {
									seg = label
								}
								if q != "" {
									if seg != "" {
										seg += " "
									}
									seg += withTwoDecimals(q)
								}
								if cost != "" {
									if seg != "" {
										seg += " · "
									}
									seg += cost
								}
								if seg != "" {
									parts = append(parts, seg)
								}
							}
							if len(parts) > 0 {
								ui.Text(c, strings.Join(parts, "  |  ")).FontSize(10.5).
									LineHeight(1.5).TextColor(p.faint)
							}
						}
					})
				}
			})
		}
	})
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
func (a *App) ledgerMetric(c *ui.Context, p palette, label, value, sub string, primary bool) {
	ui.Column(c).Grow(1).Basis(0).Gap(4).Padding(2, 12).Children(func() {
		ui.Text(c, label).FontSize(10).FontWeight(640).LetterSpacing(0.6).TextColor(p.faint)
		size := float32(17)
		color := p.text
		if primary {
			size = 20
			color = p.accent
		}
		ui.Text(c, value).FontSize(size).FontWeight(660).TextColor(color).MaxLines(1)
		ui.Text(c, sub).FontSize(10).TextColor(p.faint)
	})
}
