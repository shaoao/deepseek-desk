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
		return "今天 · " + t.Format("01月02日")
	case 1:
		return "昨天 · " + t.Format("01月02日")
	default:
		if t.Year() == now.Year() {
			return t.Format("01月02日")
		}
		return t.Format("2006年01月02日")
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
	// Today summary card.
	ui.Column(c).FillWidth().Background(p.bg).Border(1, p.border).Radius(14).
		Padding(14, 16).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "今日消耗").FontSize(12.5).FontWeight(580).TextColor(p.text)
				ui.Text(c, ledgerDayLabel(todayKey)+" · 本地记录").FontSize(11).TextColor(p.faint)
			})
			badge := ui.Row(c).Height(24).Padding(0, 9).Radius(7).AlignItems(ui.Center).
				Background(p.accent.Alpha(0.12))
			badge.Children(func() {
				ui.Text(c, fmt.Sprintf("%d 轮对话", today.Turns)).FontSize(11).FontWeight(560).TextColor(p.accent)
			})
		})
		ui.Row(c).Gap(10).AlignItems(ui.Stretch).Children(func() {
			a.ledgerMetric(c, p, "总消耗 tokens", formatUsageThousands(today.Tokens)+".00", "今日累计")
			a.ledgerMetric(c, p, "消耗总金额", formatLedgerCost(today.CostCNY), "按官方明细/估算")
		})
	})

	// Daily history card.
	ui.Column(c).FillWidth().Background(p.bg).Border(1, p.border).Radius(14).
		Padding(12, 16, 10, 16).Gap(4).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "每日消耗记录").FontSize(12.5).FontWeight(580).TextColor(p.text).Grow(1)
			ui.Text(c, "本地保存 · 点击展开明细").FontSize(10.5).TextColor(p.faint)
		})
		if len(a.usageDays) == 0 {
			ui.Column(c).FillWidth().Padding(12, 0, 8, 0).Gap(3).Children(func() {
				ui.Text(c, "还没有消耗记录").FontSize(12).FontWeight(540).TextColor(p.muted)
				ui.Text(c, "完成一次回答后，这里会自动记录当日 Token 与金额明细。").
					FontSize(11).LineHeight(1.5).TextColor(p.faint)
			})
			return
		}
		for _, d := range a.usageDays {
			d := d
			open := a.usageOpenDays[d.Day]
			row := ui.Column(c).Key("usage-day:"+d.Day).FillWidth().Padding(8, 0, 8, 0).Gap(6).
				Cursor(ui.CursorPointer).Label("展开 " + d.Day + " 消耗明细").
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
			row.Background(row.AnimateColor("uday-bg", bgT, motionHover)).Radius(8)
			row.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, ledgerDayLabel(d.Day)).FontSize(12.5).FontWeight(540).TextColor(p.text)
						ui.Text(c, fmt.Sprintf("%d 轮 · %s tokens", d.Turns, formatUsageThousands(d.Tokens))).
							FontSize(10.5).TextColor(p.faint)
					})
					ui.Text(c, formatLedgerCost(d.CostCNY)).FontSize(12.5).FontWeight(560).TextColor(p.text)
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
					ui.Column(c).FillWidth().Padding(2, 2, 6, 2).Gap(3).Children(func() {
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

func (a *App) ledgerMetric(c *ui.Context, p palette, label, value, sub string) {
	ui.Column(c).Grow(1).Basis(0).Gap(4).Padding(10, 12).Radius(10).
		Background(p.surfaceHov).Clip().Children(func() {
		ui.Text(c, label).FontSize(10.5).TextColor(p.faint)
		ui.Text(c, value).FontSize(17).FontWeight(640).TextColor(p.text).MaxLines(1)
		ui.Text(c, sub).FontSize(10).TextColor(p.faint)
	})
}
