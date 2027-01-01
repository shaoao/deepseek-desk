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
		return T("数据来源 ") + source + T(" · 更新于 ") + updated
	case source != "":
		return T("数据来源 ") + source
	case updated != "":
		return T("更新于 ") + updated
	default:
		return T("数据来自本次回答")
	}
}

func weatherText(code int) string {
	switch {
	case code == 0:
		return T("晴")
	case code == 1:
		return T("大部晴朗")
	case code == 2:
		return T("多云")
	case code == 3:
		return T("阴")
	case code == 45 || code == 48:
		return T("雾")
	case code >= 51 && code <= 57:
		return T("毛毛雨")
	case code >= 61 && code <= 67:
		return T("雨")
	case code >= 71 && code <= 77:
		return T("雪")
	case code >= 80 && code <= 82:
		return T("阵雨")
	case code == 85 || code == 86:
		return T("阵雪")
	case code >= 95:
		return T("雷暴")
	}
	return T("天气")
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
		return T("今天")
	}
	names := [...]string{T("周日"), T("周一"), T("周二"), T("周三"), T("周四"), T("周五"), T("周六")}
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

	card := ui.Column(c).Key("card:weather:"+e.key+":"+uiKey).FillWidth().Padding(20, 22, 18, 22).Gap(14).
		Background(rendererSurfaceColor(p)).Radius(22).
		Shadow(0, 12, 32, 0, rendererShadow(p)).Clip()
	if p.paper {
		card = handOutline(card, p, 22, 0xCA4F, handLineNormal)
	} else {
		card.Border(1, p.border)
	}
	if !rendererReduceMotion(c) {
		card.Transition(ui.ElementTransition{
			Duration: 260 * time.Millisecond, Ease: ui.EaseOut,
			Enter: &ui.Motion{Opacity: 0, Y: 8},
		})
	}
	top := ui.RGBA(77, 141, 246, 0.14)
	if !day || cur.Code >= 3 || cur.Code >= 51 {
		top = ui.RGBA(110, 125, 160, 0.12)
	}
	if p.dark {
		top = ui.RGBA(92, 132, 255, 0.13)
	}
	card.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: top, At: 0}, {Color: ui.Transparent, At: 0.78},
	}})
	card.Children(func() {
		// Hero row: location + condition on the left, big temperature and glyph.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Padding(0, 30, 0, 0).Children(func() {
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, spec.Location).FontSize(17).FontWeight(640).LetterSpacing(-0.25).TextColor(p.text).MaxLines(1)
				if region := strings.TrimSpace(spec.Region); region != "" && !strings.EqualFold(region, strings.TrimSpace(spec.Location)) {
					ui.Text(c, region).FontSize(11.5).TextColor(p.muted).MaxLines(1)
				}
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, weatherText(cur.Code)).FontSize(13).FontWeight(560).TextColor(p.text)
					ui.Text(c, T("· 体感 ")+weatherTemp(cur.Apparent)).FontSize(12).TextColor(p.muted)
				})
			})
			ui.Box(c).Size(86, 86).Draw(func(pt *ui.Painter, r ui.Rect) {
				drawWeatherGlyph(pt, r, cur.Code, day, p)
			})
			ui.Column(c).AlignItems(ui.End).Gap(2).Children(func() {
				ui.Text(c, weatherTemp(cur.Temperature)).FontSize(52).FontWeight(560).
					LetterSpacing(-2).LineHeight(1).TextColor(p.text)
				ui.Text(c, weatherUnitSymbol(unit)).FontSize(12).FontWeight(560).TextColor(p.muted)
			})
		})

		// Quiet metric rail.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Height(42).Children(func() {
			weatherMetric(c, p, T("湿度"), fmt.Sprintf("%d%%", cur.Humidity))
			weatherRailDivider(c, p)
			weatherMetric(c, p, T("风速"), fmt.Sprintf("%s %s", formatWeatherNum(cur.Wind), weatherWindUnit(unit)))
			weatherRailDivider(c, p)
			weatherMetric(c, p, T("体感"), weatherTemp(cur.Apparent))
		})

		if len(days) > 0 {
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			ui.Row(c).FillWidth().AlignItems(ui.Start).Children(func() {
				for i, d := range days {
					i, d := i, d
					ui.Column(c).Key("wday:" + strconv.Itoa(i)).Grow(1).Center().Gap(6).Children(func() {
						ui.Text(c, weatherWeekday(d.Date)).FontSize(11).FontWeight(540).TextColor(p.muted)
						ui.Box(c).Size(28, 28).Draw(func(pt *ui.Painter, r ui.Rect) {
							drawWeatherGlyph(pt, r, d.Code, true, p)
						})
						ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
							ui.Text(c, weatherTemp(d.Max)).FontSize(12.5).FontWeight(600).TextColor(p.text)
							ui.Text(c, weatherTemp(d.Min)).FontSize(12.5).TextColor(p.faint)
						})
					})
				}
			})
		}

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, weatherUpdatedLabel(spec.Source, cur.Time)).FontSize(10.5).TextColor(p.faint).MaxLines(1)
		})
	})
}

func weatherMetric(c *ui.Context, p palette, label, value string) {
	ui.Column(c).Grow(1).Center().Gap(2).Children(func() {
		ui.Text(c, label).FontSize(10.5).FontWeight(520).LetterSpacing(0.2).TextColor(p.faint)
		ui.Text(c, value).FontSize(13).FontWeight(580).TextColor(p.text)
	})
}

func weatherRailDivider(c *ui.Context, p palette) {
	ui.Box(c).Width(1).Height(26).Background(p.hairline)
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
	cloudCol := ui.RGBA(133, 143, 160, 0.92)
	rainCol := ui.Hex("#4d8df7")
	if p.dark {
		cloudCol = ui.RGBA(186, 194, 210, 0.86)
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
