package appui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// ---- countdown (倒数日) ----------------------------------------------------

type cardCountdownEvent struct {
	Name  string `json:"name"`
	Date  string `json:"date"`
	Time  string `json:"time"`
	Start string `json:"start"`
	Note  string `json:"note"`
}

func countdownParseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02", "2006/01/02", "2006-1-2", "2006/1/2"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func countdownParseClock(s string) (int, int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, 0, false
	}
	for _, layout := range []string{"15:04", "15:4", "3:04 PM", "3:04PM"} {
		if t, err := time.Parse(layout, strings.ToUpper(s)); err == nil {
			return t.Hour(), t.Minute(), true
		}
	}
	return 0, 0, false
}

func countdownEventTime(ev cardCountdownEvent) (time.Time, bool) {
	t, ok := countdownParseDate(ev.Date)
	if !ok {
		return time.Time{}, false
	}
	if h, m, okc := countdownParseClock(ev.Time); okc {
		t = time.Date(t.Year(), t.Month(), t.Day(), h, m, 0, 0, time.Local)
	}
	return t, true
}

// countdownDays compares calendar dates in local time so "今天" stays 0 all day.
func countdownDays(now, target time.Time) int {
	ny, nm, nd := now.Date()
	ty, tm, td := target.Date()
	a := time.Date(ny, nm, nd, 0, 0, 0, 0, time.Local)
	b := time.Date(ty, tm, td, 0, 0, 0, 0, time.Local)
	return int(math.Round(b.Sub(a).Hours() / 24))
}

func countdownWeekdayCN(t time.Time) string {
	return [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[int(t.Weekday())]
}

func countdownDefaultIdx(events []cardCountdownEvent, now time.Time) int {
	best := 0
	bestRank := 1 << 30
	for i, ev := range events {
		t, ok := countdownEventTime(ev)
		if !ok {
			continue
		}
		d := countdownDays(now, t)
		rank := d + 100000
		if d >= 0 {
			rank = d
		}
		if rank < bestRank {
			bestRank = rank
			best = i
		}
	}
	return best
}

func countdownMetaText(days int) string {
	switch {
	case days > 0:
		return fmt.Sprintf(T("还有 %d 天"), days)
	case days == 0:
		return T("就是今天")
	default:
		return fmt.Sprintf(T("已过去 %d 天"), -days)
	}
}

func (a *App) renderCardCountdown(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	events := spec.CDEvents
	if len(events) == 0 {
		return
	}
	if st.vals == nil {
		st.vals = map[string]float64{}
	}
	now := time.Now()
	sel := -1
	if v, ok := st.vals["countdown:sel"]; ok {
		sel = int(v) - 1
	}
	if sel < 0 || sel >= len(events) {
		sel = countdownDefaultIdx(events, now)
	}
	ev := events[sel]
	target, ok := countdownEventTime(ev)
	if !ok {
		target, _ = countdownParseDate("2006-01-01")
	}
	days := countdownDays(now, target)
	cardTitleRow(c, p, spec.Title, countdownMetaText(days))

	// Hero: event info on the left, a big live day count on the right.
	hero := ui.Column(c).Key("cd-hero:"+strconv.Itoa(sel)).FillWidth().
		Padding(18, 18, 16, 18).Gap(12).Radius(18)
	heroBG := p.accent.Alpha(0.075)
	if p.paper {
		heroBG = p.noteButter.Alpha(0.46)
	}
	hero.Background(heroBG)
	if p.paper {
		handOutline(hero, p, 18, 0xCD01+uint32(sel), handLineNormal)
	}
	if !rendererReduceMotion(c) {
		hero.Transition(ui.ElementTransition{
			Animation: &ui.Animation{Duration: 340 * time.Millisecond, Ease: ui.EaseOut},
			Enter:     &ui.Motion{Opacity: 0, Y: 8, Scale: 0.985},
			Position:  true,
		})
	}
	hero.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Text(c, ev.Name).FontSize(17.5).FontWeight(650).LetterSpacing(-0.2).
					TextColor(p.text).MaxLines(2)
				dateLine := fmt.Sprintf("%d年%02d月%02d日 · %s", target.Year(), int(target.Month()), target.Day(), countdownWeekdayCN(target))
				if _, _, hasClock := countdownParseClock(ev.Time); hasClock {
					dateLine += " · " + strings.TrimSpace(ev.Time)
				}
				ui.Text(c, dateLine).FontSize(12).FontWeight(520).TextColor(p.muted).MaxLines(1)
				if strings.TrimSpace(ev.Note) != "" {
					ui.Text(c, ev.Note).FontSize(12.5).LineHeight(1.5).TextColor(p.muted).MaxLines(3)
				}
			})
			ui.Column(c).AlignItems(ui.End).Gap(3).Shrink(0).Children(func() {
				switch {
				case days > 0:
					ui.Text(c, T("还有")).FontSize(11).FontWeight(560).LetterSpacing(0.4).TextColor(p.muted)
				case days < 0:
					ui.Text(c, T("已过去")).FontSize(11).FontWeight(560).LetterSpacing(0.4).TextColor(p.muted)
				}
				if days == 0 {
					ui.Text(c, T("今天")).FontSize(34).FontWeight(670).LetterSpacing(-0.6).LineHeight(1.08).
						TextColor(p.accent)
					ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
						ui.Box(c).Size(6, 6).Radius(3).Background(p.accent)
						ui.Text(c, T("正当时")).FontSize(11.5).FontWeight(560).TextColor(p.muted)
					})
				} else {
					absDays := days
					if absDays < 0 {
						absDays = -absDays
					}
					raw := float32(absDays)
					shown := raw
					if !rendererReduceMotion(c) {
						shown = hero.AnimateTo("cd-num:"+strconv.Itoa(sel), raw,
							ui.Animation{Duration: 560 * time.Millisecond, Ease: ui.EaseOut})
					}
					ui.Row(c).AlignItems(ui.End).Gap(4).Children(func() {
						ui.Text(c, strconv.Itoa(int(math.Round(float64(shown))))).
							FontSize(46).FontWeight(660).LetterSpacing(-1.6).LineHeight(1.0).
							TextColor(p.accent)
						ui.Text(c, T("天")).FontSize(13).FontWeight(580).TextColor(p.muted).
							Margin(0, 0, 6, 0)
					})
				}
			})
		})
		if start, okS := countdownParseDate(ev.Start); okS && target.After(start) {
			frac := float32(now.Sub(start).Hours() / target.Sub(start).Hours())
			frac = clampFloat(frac, 0, 1)
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				bar := ui.Row(c).FillWidth().Height(6).Radius(3).Background(p.surface.Alpha(0.72)).Clip()
				w := frac
				if !rendererReduceMotion(c) {
					w = hero.AnimateTo("cd-bar:"+strconv.Itoa(sel), frac, ui.Animation{Duration: 520 * time.Millisecond, Ease: ui.EaseOut})
				}
				bar.Children(func() {
					if w > 0.002 {
						ui.Box(c).Height(6).WidthPercent(clampFloat(w, 0, 1) * 100).Radius(3).Background(p.accent)
					}
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, T("时间进度")).FontSize(10.5).TextColor(p.muted)
					ui.Spacer(c)
					ui.Text(c, fmt.Sprintf("%d%%", int(math.Round(float64(frac)*100)))).FontSize(10.5).FontWeight(560).TextColor(p.muted)
				})
			})
		}
	})

	if len(events) > 1 {
		if p.paper {
			handRule(c, p, 0xCD02)
		} else {
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		}
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			for i, it := range events {
				i, it := i, it
				t, okI := countdownEventTime(it)
				if !okI {
					continue
				}
				d := countdownDays(now, t)
				active := i == sel
				row := ui.Row(c).Key("cd-row:"+strconv.Itoa(i)).FillWidth().Height(42).Radius(11).
					AlignItems(ui.Center).Gap(9).Padding(0, 11, 0, 11).
					Cursor(ui.CursorPointer).Label(T("查看倒数日：") + it.Name).OnClick(func() {
					if st.vals == nil {
						st.vals = map[string]float64{}
					}
					st.vals["countdown:sel"] = float64(i + 1)
					a.cardStateSave(st.cardHash, st)
					a.redraw()
				})
				rowBG := ui.Transparent
				if active {
					rowBG = p.accent.Alpha(0.10)
				} else if row.Hovered() {
					rowBG = p.surfaceHov
				}
				row.Background(row.AnimateColor("cd-row-bg", rowBG, rendererHoverDur(c)))
				row.Children(func() {
					dotCol := p.faint
					if active {
						dotCol = p.accent
					}
					ui.Box(c).Size(7, 7).Radius(3.5).Background(dotCol).Shrink(0)
					ui.Text(c, it.Name).FontSize(13.5).FontWeight(ifElseInt(active, 600, 520)).
						TextColor(pick(active, p.text, p.text)).Grow(1).MaxLines(1)
					ui.Text(c, fmt.Sprintf("%d/%d", int(t.Month()), t.Day())).FontSize(11.5).TextColor(p.faint).Shrink(0)
					ui.Text(c, countdownMetaText(d)).FontSize(12).FontWeight(ifElseInt(active, 600, 520)).
						TextColor(pick(active, p.accent, p.muted)).Shrink(0)
				})
			}
		})
	}
}

// ---- palette (配色卡) -------------------------------------------------------

func normalizePaletteHex(s string) (string, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return "", false
	}
	if _, err := strconv.ParseUint(s, 16, 32); err != nil {
		return "", false
	}
	return "#" + strings.ToUpper(s), true
}

func hexRGB(hex string) (int, int, int) {
	hex = strings.TrimPrefix(hex, "#")
	v, _ := strconv.ParseUint(hex, 16, 32)
	return int(v >> 16 & 0xff), int(v >> 8 & 0xff), int(v & 0xff)
}

func (a *App) renderCardPalette(c *ui.Context, p palette, st *rendererUIState, spec *cardSpec) {
	colors := spec.Colors
	if len(colors) == 0 {
		return
	}
	cardTitleRow(c, p, spec.Title, fmt.Sprintf(T("%d 色 · 点击复制"), len(colors)))
	const maxCols = 5
	for rowStart := 0; rowStart < len(colors); rowStart += maxCols {
		rowEnd := rowStart + maxCols
		if rowEnd > len(colors) {
			rowEnd = len(colors)
		}
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
			for i := rowStart; i < rowEnd; i++ {
				i := i
				hex := colors[i]
				col := ui.Hex(hex)
				r, g, b := hexRGB(hex)
				copied := st.palettePick == i && !st.paletteAt.IsZero() && time.Since(st.paletteAt) < 1200*time.Millisecond
				if copied {
					c.After(1250 * time.Millisecond)
				}
				tile := ui.Column(c).Key("pal-tile:" + strconv.Itoa(i)).Grow(1).Basis(0).Gap(5).
					Cursor(ui.CursorPointer).Label(T("复制颜色 ") + hex).OnClick(func() {
					mygo.Clipboard.WriteText(hex)
					st.palettePick = i
					st.paletteAt = time.Now()
					at := st.paletteAt
					win := a.win
					time.AfterFunc(1300*time.Millisecond, func() {
						if win == nil || win.IsDestroyed() {
							return
						}
						win.Update(func() {
							if st.paletteAt.Equal(at) {
								st.paletteAt = time.Time{}
								a.redraw()
							}
						})
					})
					a.showToast(T("已复制 ") + hex)
					a.redraw()
				})
				if !rendererReduceMotion(c) {
					delay := time.Duration(i%maxCols) * 32 * time.Millisecond
					if rowStart > 0 {
						delay += 60 * time.Millisecond
					}
					tile.Transition(ui.ElementTransition{
						Animation: &ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut, Delay: delay},
						Enter:     &ui.Motion{Opacity: 0, Y: 8, Scale: 0.98},
						Position:  true,
					})
				}
				hovered, pressed := tile.Hovered(), tile.Pressed()
				lift := float32(0)
				if hovered && !pressed {
					lift = -2
				}
				if pressed {
					lift = 1
				}
				tile.Translate(0, tile.AnimateTo("pal-lift", lift, motionHover))
				tile.Children(func() {
					sw := ui.Column(c).Key("pal-sw:" + strconv.Itoa(i)).FillWidth().Height(76).Radius(14).
						Background(col).Clip()
					sc := sw.AnimateTo("pal-press", pressScale(pressed), motionPress)
					sw.Scale(sc, sc)
					if hovered || pressed {
						sw.Shadow(0, 8, 20, 0, ui.RGBA(0, 0, 0, 0.16))
					}
					if p.paper {
						handOutline(sw, p, 14, handSeed("pal:"+hex+strconv.Itoa(i)), handLineSoft)
					}
					sw.Children(func() {
						if copied {
							badge := ui.Row(c).Key("pal-copied:"+strconv.Itoa(i)).Absolute().Center().
								Height(26).Padding(0, 9).Radius(13).Gap(5).AlignItems(ui.Center).
								Background(ui.RGBA(20, 18, 16, 0.62))
							if !rendererReduceMotion(c) {
								badge.Transition(ui.ElementTransition{
									Duration: 200 * time.Millisecond, Ease: ui.EaseOut,
									Enter: &ui.Motion{Opacity: 0, Scale: 0.86, Y: 3},
								})
							}
							badge.Children(func() {
								appIcon(c, iconCheck, 12, ui.Hex("#FFFFFF"))
								ui.Text(c, T("已复制")).FontSize(11).FontWeight(600).TextColor(ui.Hex("#FFFFFF"))
							})
						}
					})
					ui.Row(c).AlignItems(ui.Center).Gap(5).FillWidth().Clip().Children(func() {
						ui.Box(c).Size(8, 8).Radius(4).Background(col).Border(1, p.border.Alpha(0.55)).Shrink(0)
						ui.Text(c, hex).FontSize(12).FontWeight(620).TextColor(p.text).MaxLines(1)
					})
					ui.Text(c, fmt.Sprintf("RGB %d %d %d", r, g, b)).FontSize(9.5).
						TextColor(p.faint).MaxLines(1)
				})
			}
			for i := rowEnd; i < rowStart+maxCols; i++ {
				ui.Box(c).Grow(1).Basis(0)
			}
		})
	}
	if strings.TrimSpace(spec.Note) != "" {
		ui.Text(c, spec.Note).FontSize(12).LineHeight(1.5).TextColor(p.muted).FillWidth()
	}
	if st.vals == nil {
		st.vals = map[string]float64{}
	}
}
