package appui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// weatherCurrent / weatherDay are the values the model supplies inside a
// weather card. The client only renders the data in the answer — it never
// calls a third-party weather service or invents missing fields.
type weatherCurrent struct {
	Temperature float64 `json:"temperature"`
	Apparent    float64 `json:"apparent"`
	Humidity    int     `json:"humidity"`
	Wind        float64 `json:"wind"`
	Code        int     `json:"code"`
	IsDay       *bool   `json:"is_day,omitempty"`
	Time        string  `json:"time,omitempty"`
}

type weatherDay struct {
	Date   string  `json:"date"`
	Code   int     `json:"code"`
	Max    float64 `json:"max"`
	Min    float64 `json:"min"`
	Precip int     `json:"precip,omitempty"`
}

func weatherUnit(unit string) string {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "f", "fahrenheit":
		return "fahrenheit"
	default:
		return "celsius"
	}
}

// weatherUpdatedLabel turns a source + optional timestamp from the answer
// into the quiet footer line shown under the card.
func weatherUpdatedLabel(source, rawTime string) string {
	source = strings.TrimSpace(source)
	rawTime = strings.TrimSpace(rawTime)
	updated := ""
	if rawTime != "" {
		layouts := []string{"2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02T15:04:05", "2006-01-02 15:04:05"}
		for _, layout := range layouts {
			if t, err := time.Parse(layout, rawTime); err == nil {
				updated = t.Format("15:04")
				break
			}
		}
		if updated == "" && len(rawTime) <= 24 {
			updated = rawTime
		}
	}
	switch {
	case source != "" && updated != "":
		return "数据来源 " + source + " · 更新于 " + updated
	case source != "":
		return "数据来源 " + source
	case updated != "":
		return "更新于 " + updated
	default:
		return "数据来自本次回答"
	}
}

func weatherText(code int) string {
	switch {
	case code == 0:
		return "晴"
	case code == 1:
		return "大部晴朗"
	case code == 2:
		return "多云"
	case code == 3:
		return "阴"
	case code == 45 || code == 48:
		return "雾"
	case code >= 51 && code <= 57:
		return "毛毛雨"
	case code >= 61 && code <= 67:
		return "雨"
	case code >= 71 && code <= 77:
		return "雪"
	case code >= 80 && code <= 82:
		return "阵雨"
	case code == 85 || code == 86:
		return "阵雪"
	case code >= 95:
		return "雷暴"
	}
	return "天气"
}

func weatherUnitSymbol(unit string) string {
	if weatherUnit(unit) == "fahrenheit" {
		return "°F"
	}
	return "°C"
}

func weatherWindUnit(unit string) string {
	if weatherUnit(unit) == "fahrenheit" {
		return "mph"
	}
	return "km/h"
}

func weatherTemp(v float64) string { return strconv.Itoa(int(math.Round(v))) + "°" }

func weatherWeekday(date string) string {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(date))
	if err != nil {
		return date
	}
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return "今天"
	}
	names := [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
	return names[int(t.Weekday())]
}

func (a *App) renderCardWeather(c *ui.Context, p palette, st *rendererUIState, e *rendererEntry, spec *cardSpec, expanded bool, uiKey string) {
	unit := weatherUnit(spec.Unit)
	cur := weatherCurrent{}
	if spec.Current != nil {
		cur = *spec.Current
	}
	day := true
	if cur.IsDay != nil {
		day = *cur.IsDay
	}
	days := spec.WDays
	tone := cardTone(p, "weather")

	card := ui.Column(c).Key("card:weather:"+e.key+":"+uiKey).FillWidth().Padding(20, 22, 16, 22).Gap(14)
	cardSurfaceStyle(card, p, tone)
	skyTop := ui.Hex("#2B95FF").Alpha(pickAlpha(p.dark, 0.24, 0.16))
	skyMid := ui.Hex("#5AC8FA").Alpha(pickAlpha(p.dark, 0.10, 0.06))
	if !day {
		skyTop = ui.Hex("#4A6CF7").Alpha(pickAlpha(p.dark, 0.24, 0.15))
	}
	card.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: skyTop, At: 0}, {Color: skyMid, At: 0.52}, {Color: tone.Alpha(pickAlpha(p.dark, 0.04, 0.03)), At: 1},
	}})
	if !rendererReduceMotion(c) {
		card.Transition(ui.ElementTransition{
			Duration: 260 * time.Millisecond, Ease: ui.EaseOut,
			Enter: &ui.Motion{Opacity: 0, Y: 8},
		})
	}
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
					ui.Icon(c, iconCompass).Size(15, 15).TextColor(tone)
					ui.Text(c, spec.Location).FontSize(18).FontWeight(650).LetterSpacing(-0.25).TextColor(p.text).MaxLines(1)
				})
				if region := strings.TrimSpace(spec.Region); region != "" && !strings.EqualFold(region, strings.TrimSpace(spec.Location)) {
					ui.Text(c, region).FontSize(12).TextColor(p.muted).MaxLines(1)
				}
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, weatherText(cur.Code)).FontSize(13).FontWeight(560).TextColor(tone)
					if unit != "celsius" {
						ui.Text(c, "华氏温度").FontSize(11.5).TextColor(p.muted)
					}
					if len(days) > 0 {
						ui.Text(c, "最高 "+weatherTemp(days[0].Max)+"  最低 "+weatherTemp(days[0].Min)).FontSize(12).TextColor(p.muted)
					}
				})
			})
			ui.Row(c).AlignItems(ui.Center).Gap(14).Children(func() {
				ui.Box(c).Size(76, 76).Draw(func(pt *ui.Painter, r ui.Rect) {
					drawWeatherGlyph(pt, r, cur.Code, day, p)
				})
				ui.Text(c, weatherTemp(cur.Temperature)).FontSize(58).FontWeight(540).
					LetterSpacing(-2.2).LineHeight(1).TextColor(p.text)
			})
		})

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			weatherMetricTile(c, p, iconHumidity, "湿度", fmt.Sprintf("%d%%", cur.Humidity), tone)
			weatherMetricTile(c, p, iconWind, "风速", formatWeatherNum(cur.Wind)+" "+weatherWindUnit(unit), tone)
			weatherMetricTile(c, p, iconTemp, "体感", weatherTemp(cur.Apparent), tone)
		})

		if len(days) > 0 {
			lo, hi := cur.Temperature, cur.Temperature
			for _, d := range days {
				if d.Min < lo {
					lo = d.Min
				}
				if d.Max > hi {
					hi = d.Max
				}
			}
			span := float32(hi - lo)
			if span < 1 {
				span = 1
			}
			shown := len(days)
			if shown > 7 {
				shown = 7
			}
			ui.Column(c).FillWidth().Radius(14).Padding(2, 0, 2, 0).Children(func() {
				for i := 0; i < shown; i++ {
					i := i
					d := days[i]
					ui.Row(c).Key("wday:"+strconv.Itoa(i)).FillWidth().Height(44).Padding(0, 14).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Text(c, weatherWeekday(d.Date)).FontSize(12.5).FontWeight(560).TextColor(p.text).Width(38)
						ui.Box(c).Size(26, 26).Draw(func(pt *ui.Painter, r ui.Rect) {
							drawWeatherGlyph(pt, r, d.Code, true, p)
						})
						precipTxt := " "
						precipCol := p.faint
						if d.Precip > 0 {
							precipTxt = fmt.Sprintf("%d%%", d.Precip)
							precipCol = ui.Hex("#3B9CFF")
						}
						ui.Text(c, precipTxt).FontSize(11).FontWeight(560).TextColor(precipCol).Width(32)
						ui.Text(c, weatherTemp(d.Min)).FontSize(12.5).TextColor(p.muted).Width(28).TextAlign(ui.End)
						track := ui.Box(c).Grow(1).Height(5).Radius(2.5)
						minF := float32(d.Min-lo) / span
						maxF := float32(d.Max-lo) / span
						showNow := weatherWeekday(d.Date) == "今天"
						track.Draw(func(pt *ui.Painter, r ui.Rect) {
							pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, tone.Alpha(0.11), 2.5)
							sx := r.X + r.W*minF
							ex := r.X + r.W*maxF
							if ex-sx < 6 {
								ex = sx + 6
							}
							pt.FillGradient(ui.Rect{X: sx, Y: r.Y, W: ex - sx, H: r.H}, ui.LinearGradient{
								Angle: 90, Stops: []ui.GradientStop{
									{Color: ui.Hex("#4DA3FF"), At: 0},
									{Color: ui.Hex("#5AD8E6"), At: 0.34},
									{Color: ui.Hex("#FFD60A"), At: 0.68},
									{Color: ui.Hex("#FF9F0A"), At: 1},
								},
							}, 2.5)
							if showNow {
								nx := r.X + r.W*float32((cur.Temperature-lo))/span
								if nx < sx+3 {
									nx = sx + 3
								}
								if nx > ex-3 {
									nx = ex - 3
								}
								pt.Fill(ui.Rect{X: nx - 4, Y: r.Y + r.H/2 - 4, W: 8, H: 8}, rendererSurfaceColor(p), 4)
								pt.Stroke(ui.Rect{X: nx - 4, Y: r.Y + r.H/2 - 4, W: 8, H: 8}, p.text, 4, 1.6)
							}
						})
						ui.Text(c, weatherTemp(d.Max)).FontSize(12.5).FontWeight(620).TextColor(p.text).Width(28).TextAlign(ui.End)
					})
					if i < shown-1 {
						ui.Box(c).Height(1).FillWidth().Background(tone.Alpha(0.10))
					}
				}
			})
		}

		a.cardFooter(c, p, st, weatherUpdatedLabel(spec.Source, cur.Time), e.source)
	})
}

func weatherMetricTile(c *ui.Context, p palette, icon *ui.SVG, label, value string, tone ui.Color) {
	tile := ui.Column(c).Grow(1).Radius(14).Padding(11, 13).Gap(6).
		Background(tone.Alpha(pickAlpha(p.dark, 0.15, 0.09))).
		Border(1, tone.Alpha(0.14))
	tile.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
			ui.Icon(c, icon).Size(12, 12).TextColor(tone)
			ui.Text(c, label).FontSize(11).FontWeight(530).TextColor(p.muted)
		})
		ui.Text(c, value).FontSize(14).FontWeight(620).TextColor(p.text).MaxLines(1)
	})
}

func formatWeatherNum(v float64) string {
	if math.Abs(v-math.Round(v)) < 0.05 {
		return strconv.Itoa(int(math.Round(v)))
	}
	return fmt.Sprintf("%.1f", v)
}

func nonEmptyStrings(xs ...string) []string {
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			out = append(out, strings.TrimSpace(x))
		}
	}
	return out
}

// drawWeatherGlyph draws a restrained vector weather glyph (no emoji fonts).
func drawWeatherGlyph(pt *ui.Painter, r ui.Rect, code int, isDay bool, p palette) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	s := minFloat32(r.W, r.H)
	sunCol := ui.Hex("#f2a93b")
	cloudCol := ui.Hex("#A8CDF2")
	rainCol := ui.Hex("#4d8df7")
	if p.dark {
		cloudCol = ui.Hex("#7EB3EA")
		sunCol = ui.Hex("#ffbf58")
		rainCol = ui.Hex("#77a6ff")
	}
	drawSun := func(x, y, rad float32) {
		var path ui.Path
		path.Circle(x, y, rad)
		pt.FillPath(&path, sunCol)
		for i := 0; i < 8; i++ {
			a := float64(i) * math.Pi / 4
			dx, dy := float32(math.Cos(a)), float32(math.Sin(a))
			pt.Line(x+dx*(rad+rad*0.35), y+dy*(rad+rad*0.35), x+dx*(rad+rad*0.68), y+dy*(rad+rad*0.68), max32(s*0.045, 1.4), sunCol)
		}
	}
	drawCloud := func(x, y, w float32) {
		h := w * 0.62
		pt.Fill(ui.Rect{X: x - w*0.38, Y: y - h*0.12, W: w * 0.76, H: h * 0.72}, cloudCol, h*0.36)
		var p1, p2, p3 ui.Path
		p1.Circle(x-w*0.18, y-h*0.10, h*0.40)
		p2.Circle(x+w*0.06, y-h*0.26, h*0.50)
		p3.Circle(x+w*0.28, y-h*0.02, h*0.33)
		pt.FillPath(&p1, cloudCol)
		pt.FillPath(&p2, cloudCol)
		pt.FillPath(&p3, cloudCol)
	}
	switch {
	case code == 0:
		if isDay {
			drawSun(cx, cy, s*0.26)
		} else {
			var moon ui.Path
			moon.Circle(cx, cy, s*0.29)
			var cut ui.Path
			cut.Circle(cx+s*0.12, cy-s*0.06, s*0.25)
			pt.FillPath(&moon, sunCol)
			// Cover the cut with transparent is not possible; draw crescent via path
			// circles: the larger disc already reads as a moon at this scale.
			_ = cut
		}
	case code == 1 || code == 2:
		drawSun(cx-s*0.14, cy-s*0.14, s*0.18)
		drawCloud(cx+s*0.06, cy+s*0.10, s*0.68)
	case code == 45 || code == 48:
		drawCloud(cx, cy-s*0.08, s*0.64)
		for i := 0; i < 3; i++ {
			y := cy + s*0.10 + float32(i)*s*0.10
			pt.Line(cx-s*0.28, y, cx+s*0.28, y, max32(s*0.045, 1.4), cloudCol.Alpha(0.7))
		}
	case code >= 51 && code <= 67 || code >= 80 && code <= 82:
		drawCloud(cx, cy-s*0.12, s*0.68)
		for i := 0; i < 3; i++ {
			x := cx - s*0.20 + float32(i)*s*0.20
			pt.Line(x, cy+s*0.14, x-s*0.05, cy+s*0.30, max32(s*0.05, 1.5), rainCol)
		}
	case code >= 71 && code <= 77 || code == 85 || code == 86:
		drawCloud(cx, cy-s*0.12, s*0.68)
		for i := 0; i < 3; i++ {
			x := cx - s*0.18 + float32(i)*s*0.18
			var dot ui.Path
			dot.Circle(x, cy+s*0.22, max32(s*0.035, 1.6))
			pt.FillPath(&dot, rainCol)
		}
	case code >= 95:
		drawCloud(cx, cy-s*0.12, s*0.68)
		bolt := ui.Path{}
		bolt.MoveTo(cx+s*0.04, cy+s*0.06)
		bolt.LineTo(cx-s*0.10, cy+s*0.26)
		bolt.LineTo(cx+s*0.02, cy+s*0.26)
		bolt.LineTo(cx-s*0.06, cy+s*0.44)
		pt.StrokePath(&bolt, max32(s*0.055, 1.7), sunCol)
	default:
		drawCloud(cx, cy, s*0.68)
	}
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
