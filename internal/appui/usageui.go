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
		if a.svc != nil {
			for di := range days {
				for ri := range days[di].Records {
					rec := &days[di].Records[ri]
					if strings.TrimSpace(rec.Prompt) != "" || rec.SessionID == "" {
						continue
					}
					if prompt := a.svc.UsagePromptFor(rec.SessionID, rec.MessageID); prompt != "" {
						rec.Prompt = prompt
						_ = a.store.UpdateUsagePrompt(rec.MessageID, prompt)
					}
				}
			}
		}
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
// The layout follows macOS Settings: generous symmetric insets, one calm
// primary value per row and secondary facts tucked into a quiet caption.
func (a *App) renderUsageLedger(c *ui.Context, p palette) {
	todayKey := time.Now().Format("2006-01-02")
	var today model.UsageDay
	for _, d := range a.usageDays {
		if d.Day == todayKey {
			today = d
			break
		}
	}

	// Today summary: a quiet hero card with three evenly centered metrics.
	todayCard := ui.Column(c).FillWidth().Background(p.surface).Radius(16).
		Padding(18, 18, 18, 18).Gap(16)
	if p.paper {
		todayCard.Background(p.bg)
		handOutline(todayCard, p, 16, 0x0D1, handLineNormal)
	} else {
		todayCard.Border(1, p.hairline)
	}
	todayCard.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("今日消耗")).FontSize(14).FontWeight(620).TextColor(p.text)
			ui.Spacer(c)
			ui.Text(c, ledgerFullDate(todayKey)).FontSize(11).TextColor(p.faint)
		})
		ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
			a.ledgerMetric(c, p, "TOKENS", formatUsageThousands(today.Tokens), true)
			ui.Box(c).Width(1).Background(p.hairline).Margin(2, 0)
			a.ledgerMetric(c, p, T("金额"), formatLedgerCost(today.CostCNY), false)
			ui.Box(c).Width(1).Background(p.hairline).Margin(2, 0)
			a.ledgerMetric(c, p, T("对话数"), strconvItoa(today.Turns), false)
		})
		if bars := a.ledgerBars(c, p, todayKey); len(bars) > 0 {
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Text(c, T("近 7 日")).FontSize(11).FontWeight(560).TextColor(p.faint)
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					for _, b := range bars {
						ui.Column(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Box(c).FillWidth().Height(30).AlignItems(ui.End).Children(func() {
								ui.Box(c).FillWidth().Height(b.h).Radius(3).Background(b.color)
							})
							ui.Text(c, b.label).FontSize(9.5).TextColor(p.faint)
						})
					}
				})
			})
		}
	})

	// Daily history: a single flat card. Every row uses the same 18pt left and
	// right insets, a clear two-line hierarchy and nothing else competing for
	// attention. Expanding reveals one airy line per request, never a dense
	// nested table.
	histCard := ui.Column(c).FillWidth().Background(p.surface).Radius(16).Padding(0)
	if p.paper {
		histCard.Background(p.bg)
		handOutline(histCard, p, 16, 0x0D2, handLineNormal)
	} else {
		histCard.Border(1, p.hairline)
	}
	histCard.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(18, 18, 12, 18).Children(func() {
			ui.Text(c, T("每日明细")).FontSize(14).FontWeight(620).TextColor(p.text).Grow(1)
			if len(a.usageDays) > 0 {
				ui.Text(c, fmt.Sprintf(T("最近 %d 天"), len(a.usageDays))).
					FontSize(11).TextColor(p.faint)
			}
		})
		if len(a.usageDays) == 0 {
			ui.Column(c).FillWidth().Padding(0, 18, 20, 18).Gap(5).Children(func() {
				ui.Text(c, T("还没有消耗记录")).FontSize(13).FontWeight(540).TextColor(p.muted)
				ui.Text(c, T("完成一次回答后，这里会自动记录当日 Token 与金额明细。")).
					FontSize(11.5).LineHeight(1.55).TextColor(p.faint)
			})
			return
		}
		for i, d := range a.usageDays {
			d := d
			if i > 0 {
				ui.Row(c).FillWidth().Padding(0, 18, 0, 18).Children(func() {
					ui.Box(c).FillWidth().Height(1).Background(p.hairline)
				})
			}
			open := a.usageOpenDays[d.Day]
			row := ui.Column(c).Key("usage-day:" + d.Day).FillWidth().
				Padding(0).Cursor(ui.CursorPointer).
				Label(T("展开 ") + d.Day + T(" 消耗明细")).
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
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).
					Padding(14, 18, 14, 18).Children(func() {
					ui.Column(c).Grow(1).Gap(4).Clip().Children(func() {
						ui.Text(c, ledgerDayTitle(d.Day)).FontSize(14).FontWeight(600).
							TextColor(p.text).MaxLines(1)
						ui.Text(c, ledgerDaySubtitle(d.Day, d)).
							FontSize(11.5).TextColor(p.faint).MaxLines(1)
					})
					ui.Column(c).AlignItems(ui.End).Gap(4).Shrink(0).Children(func() {
						ui.Text(c, formatLedgerCost(d.CostCNY)).FontSize(14).FontWeight(620).
							TextColor(p.text).MaxLines(1)
						ui.Text(c, formatUsageThousands(d.Tokens)+" tokens").
							FontSize(11).TextColor(p.faint).MaxLines(1)
					})
					chev := appIcon(c, iconChevronD, 11, p.faint)
					rotTarget := float32(0)
					if open {
						rotTarget = 180
					}
					rot := chev.AnimateTo("uday-rot", rotTarget, motionHover)
					chev.Rotate(rot)
				})
				if !open {
					return
				}
				ui.Column(c).FillWidth().Background(p.sidebarSolid).
					Padding(4, 18, 10, 18).Children(func() {
					if len(d.Records) == 0 {
						ui.Text(c, T("当日暂无调用明细")).FontSize(12).TextColor(p.faint).
							Padding(8, 0, 8, 0)
						return
					}
					for ri, rec := range d.Records {
						rec := rec
						if ri > 0 {
							ui.Box(c).Height(1).FillWidth().Background(p.hairline)
						}
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).
							Padding(10, 0, 10, 0).Children(func() {
							timeLabel := ""
							if rec.CreatedAt > 0 {
								timeLabel = time.UnixMilli(rec.CreatedAt).Format("15:04")
							}
							if timeLabel != "" {
								ui.Text(c, timeLabel).FontSize(11).TextColor(p.faint).
									Width(38).Shrink(0)
							}
							label := strings.TrimSpace(rec.Prompt)
							if label == "" {
								label = strings.TrimSpace(rec.Title)
							}
							if label == "" {
								label = T("未命名对话")
							}
							ui.Text(c, label).FontSize(12.5).TextColor(p.text).
								Grow(1).MaxLines(1)
							ui.Text(c, formatLedgerCost(rec.CostCNY)).FontSize(12.5).
								FontWeight(560).TextColor(p.text).Shrink(0)
						})
					}
				})
			})
		}
	})
}

// ledgerDaySubtitle pairs the calendar date and weekday with the turn count so
// the main row can stay on one clean line.
func ledgerDaySubtitle(day string, d model.UsageDay) string {
	t, err := time.ParseInLocation("2006-01-02", day, time.Local)
	if err != nil {
		return fmt.Sprintf(T("%d 轮"), d.Turns)
	}
	date := fmt.Sprintf("%d月%d日", int(t.Month()), t.Day())
	if i18n.English() {
		date = t.Format("Jan 2")
	}
	return fmt.Sprintf("%s · %s · %s", date, ledgerWeekdayLabel(t.Weekday()), fmt.Sprintf(T("%d 轮"), d.Turns))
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
	ui.Column(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(5).Children(func() {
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
