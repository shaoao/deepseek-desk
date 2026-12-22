package appui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// weatherCurrent / weatherDay are also the optional offline fallback schema
// accepted inside a weather card. Live data always comes from Open-Meteo.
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
	Precip int     `json:"precip"`
}

type weatherData struct {
	Location   string
	Region     string
	Country    string
	Lat, Lon   float64
	Unit       string
	Current    weatherCurrent
	Days       []weatherDay
	FetchedAt  time.Time
	Live       bool
	SourceNote string
}

type weatherCacheEntry struct {
	data      *weatherData
	err       string
	fetchedAt time.Time
}

const weatherCacheTTL = 10 * time.Minute

func weatherCacheKey(location, unit string) string {
	return strings.ToLower(strings.TrimSpace(location)) + "|" + weatherUnit(unit)
}

func weatherUnit(unit string) string {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "f", "fahrenheit":
		return "fahrenheit"
	default:
		return "celsius"
	}
}

// weatherEnsure starts a background fetch for the location when the cache is
// empty or stale. The card re-renders quietly when the request finishes.
func (a *App) weatherEnsure(location, unit string) {
	r := a.rend
	if r == nil || strings.TrimSpace(location) == "" {
		return
	}
	key := weatherCacheKey(location, unit)
	r.weatherMu.Lock()
	entry := r.weather[key]
	fresh := entry != nil && entry.err == "" && time.Since(entry.fetchedAt) < weatherCacheTTL
	busy := r.weatherBusy[key]
	if !fresh && !busy {
		r.weatherBusy[key] = true
	}
	r.weatherMu.Unlock()
	if fresh || busy {
		return
	}
	go func() {
		data, err := fetchWeatherData(location, unit)
		r.weatherMu.Lock()
		delete(r.weatherBusy, key)
		if err != nil {
			// Keep a previous successful payload if one exists.
			if old := r.weather[key]; old != nil && old.err == "" {
				old.fetchedAt = time.Now()
			} else {
				r.weather[key] = &weatherCacheEntry{err: err.Error(), fetchedAt: time.Now()}
			}
		} else {
			r.weather[key] = &weatherCacheEntry{data: data, fetchedAt: time.Now()}
		}
		r.weatherMu.Unlock()
		a.redraw()
	}()
}

// weatherForceRefresh clears the entry and refetches immediately (retry).
func (a *App) weatherForceRefresh(location, unit string) {
	r := a.rend
	if r == nil {
		return
	}
	key := weatherCacheKey(location, unit)
	r.weatherMu.Lock()
	delete(r.weather, key)
	delete(r.weatherBusy, key)
	r.weatherMu.Unlock()
	a.weatherEnsure(location, unit)
	a.redraw()
}

func (a *App) weatherLookup(location, unit string) *weatherCacheEntry {
	r := a.rend
	if r == nil {
		return nil
	}
	key := weatherCacheKey(location, unit)
	r.weatherMu.Lock()
	defer r.weatherMu.Unlock()
	entry := r.weather[key]
	if entry == nil {
		return nil
	}
	cp := *entry
	return &cp
}

var weatherHTTPClient = &http.Client{Timeout: 15 * time.Second}

func fetchWeatherData(location, unit string) (*weatherData, error) {
	loc := strings.TrimSpace(location)
	if loc == "" {
		return nil, fmt.Errorf("缺少城市名")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// 1. Geocode the city name (Chinese or English) to coordinates.
	searchURL := "https://geocoding-api.open-meteo.com/v1/search?name=" + url.QueryEscape(loc) +
		"&count=1&language=zh&format=json"
	var geo struct {
		Results []struct {
			Name      string  `json:"name"`
			Country   string  `json:"country"`
			Admin1    string  `json:"admin1"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	if err := weatherGetJSON(ctx, searchURL, &geo); err != nil {
		return nil, fmt.Errorf("无法解析城市「%s」", loc)
	}
	if len(geo.Results) == 0 {
		return nil, fmt.Errorf("未找到城市「%s」", loc)
	}
	place := geo.Results[0]

	unitNorm := weatherUnit(unit)
	tempParam := "celsius"
	windParam := "kmh"
	if unitNorm == "fahrenheit" {
		tempParam = "fahrenheit"
		windParam = "mph"
	}
	// 2. Fetch current conditions and a five-day outlook from Open-Meteo.
	forecastURL := fmt.Sprintf("https://api.open-meteo.com/v1/forecast?latitude=%.4f&longitude=%.4f"+
		"&current=temperature_2m,relative_humidity_2m,apparent_temperature,is_day,weather_code,wind_speed_10m"+
		"&daily=weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max"+
		"&timezone=auto&forecast_days=5&temperature_unit=%s&wind_speed_unit=%s",
		place.Latitude, place.Longitude, tempParam, windParam)
	var raw struct {
		Current struct {
			Time     string  `json:"time"`
			Temp     float64 `json:"temperature_2m"`
			Humidity float64 `json:"relative_humidity_2m"`
			Apparent float64 `json:"apparent_temperature"`
			IsDay    int     `json:"is_day"`
			Code     int     `json:"weather_code"`
			Wind     float64 `json:"wind_speed_10m"`
		} `json:"current"`
		Daily struct {
			Time   []string   `json:"time"`
			Code   []int      `json:"weather_code"`
			Max    []float64  `json:"temperature_2m_max"`
			Min    []float64  `json:"temperature_2m_min"`
			Precip []*float64 `json:"precipitation_probability_max"`
		} `json:"daily"`
	}
	if err := weatherGetJSON(ctx, forecastURL, &raw); err != nil {
		return nil, fmt.Errorf("暂时无法获取「%s」的实时天气", place.Name)
	}
	day := raw.Current.IsDay == 1
	out := &weatherData{
		Location: place.Name,
		Region:   place.Admin1,
		Country:  place.Country,
		Lat:      place.Latitude, Lon: place.Longitude,
		Unit: unitNorm,
		Current: weatherCurrent{
			Temperature: raw.Current.Temp,
			Apparent:    raw.Current.Apparent,
			Humidity:    int(math.Round(raw.Current.Humidity)),
			Wind:        raw.Current.Wind,
			Code:        raw.Current.Code,
			IsDay:       &day,
			Time:        raw.Current.Time,
		},
		FetchedAt:  time.Now(),
		Live:       true,
		SourceNote: "Open-Meteo",
	}
	for i := 0; i < len(raw.Daily.Time) && i < 5; i++ {
		wd := weatherDay{Date: raw.Daily.Time[i]}
		if i < len(raw.Daily.Code) {
			wd.Code = raw.Daily.Code[i]
		}
		if i < len(raw.Daily.Max) {
			wd.Max = raw.Daily.Max[i]
		}
		if i < len(raw.Daily.Min) {
			wd.Min = raw.Daily.Min[i]
		}
		if i < len(raw.Daily.Precip) && raw.Daily.Precip[i] != nil {
			wd.Precip = int(math.Round(*raw.Daily.Precip[i]))
		}
		out.Days = append(out.Days, wd)
	}
	return out, nil
}

func weatherGetJSON(ctx context.Context, rawURL string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "DeepMac/1.0")
	req.Header.Set("Accept", "application/json")
	resp, err := weatherHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("weather http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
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
	a.weatherEnsure(spec.Location, unit)
	entry := a.weatherLookup(spec.Location, unit)
	var data *weatherData
	var loadErr string
	if entry != nil {
		data = entry.data
		loadErr = entry.err
	}

	// Offline fallback provided in the card JSON (always labelled as sample).
	// Only show it after the live request has actually failed, never while it
	// is still in flight — otherwise stale sample numbers masquerade as live.
	if data == nil && loadErr != "" && spec.Current != nil {
		day := true
		if spec.Current.IsDay != nil {
			day = *spec.Current.IsDay
		}
		cur := *spec.Current
		cur.IsDay = &day
		data = &weatherData{
			Location: spec.Location, Unit: unit, Current: cur, Days: spec.WDays,
			FetchedAt: time.Now(), Live: false,
			SourceNote: "离线示例 · 非实时",
		}
		loadErr = ""
	}

	card := ui.Column(c).Key("card:weather:"+e.key+":"+uiKey).FillWidth().Padding(20, 22, 18, 22).Gap(14).
		Background(rendererSurfaceColor(p)).Border(1, p.border).Radius(22).
		Shadow(0, 12, 32, 0, rendererShadow(p)).Clip()
	if data != nil {
		day := true
		if data.Current.IsDay != nil {
			day = *data.Current.IsDay
		}
		top := ui.RGBA(77, 141, 246, 0.14)
		if !day || data.Current.Code >= 3 || data.Current.Code >= 51 {
			top = ui.RGBA(110, 125, 160, 0.12)
		}
		if p.dark {
			top = ui.RGBA(92, 132, 255, 0.13)
		}
		card.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: top, At: 0}, {Color: ui.Transparent, At: 0.78},
		}})
	}
	card.Children(func() {
		if data == nil {
			a.renderWeatherLoading(c, p, spec.Location, unit, loadErr)
			return
		}
		day := true
		if data.Current.IsDay != nil {
			day = *data.Current.IsDay
		}
		// Hero row: location + condition on the left, big temperature and glyph.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, data.Location).FontSize(17).FontWeight(640).LetterSpacing(-0.25).TextColor(p.text).MaxLines(1)
				sub := strings.TrimSpace(strings.Join(nonEmptyStrings(data.Region, data.Country), " · "))
				if sub != "" && !strings.EqualFold(sub, data.Location) {
					ui.Text(c, sub).FontSize(11.5).TextColor(p.muted).MaxLines(1)
				}
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, weatherText(data.Current.Code)).FontSize(13).FontWeight(560).TextColor(p.text)
					ui.Text(c, "· 体感 "+weatherTemp(data.Current.Apparent)).FontSize(12).TextColor(p.muted)
				})
			})
			ui.Box(c).Size(86, 86).Draw(func(pt *ui.Painter, r ui.Rect) {
				drawWeatherGlyph(pt, r, data.Current.Code, day, p)
			})
			ui.Column(c).AlignItems(ui.End).Gap(2).Children(func() {
				ui.Text(c, weatherTemp(data.Current.Temperature)).FontSize(52).FontWeight(560).
					LetterSpacing(-2).LineHeight(1).TextColor(p.text)
				ui.Text(c, weatherUnitSymbol(data.Unit)).FontSize(12).FontWeight(560).TextColor(p.muted)
			})
		})

		// Quiet metric rail.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Height(42).Children(func() {
			weatherMetric(c, p, "湿度", fmt.Sprintf("%d%%", data.Current.Humidity))
			weatherRailDivider(c, p)
			weatherMetric(c, p, "风速", fmt.Sprintf("%s %s", formatWeatherNum(data.Current.Wind), weatherWindUnit(data.Unit)))
			weatherRailDivider(c, p)
			weatherMetric(c, p, "体感", weatherTemp(data.Current.Apparent))
		})

		if len(data.Days) > 0 {
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			ui.Row(c).FillWidth().AlignItems(ui.Start).Children(func() {
				for i, d := range data.Days {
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

		// Source + update time keep the data honest and verifiable.
		src := data.SourceNote
		if data.Live {
			updated := data.FetchedAt.Format("15:04")
			if data.Current.Time != "" {
				if t, err := time.Parse("2006-01-02T15:04", data.Current.Time); err == nil {
					updated = t.Format("15:04")
				}
			}
			src = fmt.Sprintf("数据来源 %s · 更新于 %s", data.SourceNote, updated)
		}
		if loadErr != "" && !data.Live {
			src += " · 实时数据暂不可用"
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, src).FontSize(10.5).TextColor(p.faint).MaxLines(1)
			ui.Spacer(c)
			if !data.Live {
				softButton(c, p, "重试", false, func() {
					a.weatherForceRefresh(spec.Location, unit)
				})
			} else {
				refresh := ui.Box(c).Size(22, 22).Radius(11).Center().Cursor(ui.CursorPointer).
					Label("刷新天气").Tooltip("刷新实况天气").OnClick(func() {
					a.weatherForceRefresh(spec.Location, unit)
				})
				bgT := ui.Transparent
				if refresh.Hovered() {
					bgT = p.surfaceHov
				}
				refresh.Background(refresh.AnimateColor("wx-ref-bg", bgT, rendererHoverDur(c))).Children(func() {
					ui.Icon(c, iconRefresh).Size(11, 11).TextColor(p.faint)
				})
			}
		})
	})
}

func (a *App) renderWeatherLoading(c *ui.Context, p palette, location, unit, errMsg string) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Column(c).Grow(1).Gap(4).Children(func() {
			ui.Text(c, location).FontSize(17).FontWeight(640).LetterSpacing(-0.25).TextColor(p.text).MaxLines(1)
			if errMsg != "" {
				ui.Text(c, "暂时无法获取实时天气，稍后会自动重试").FontSize(11.5).TextColor(p.muted)
			} else {
				ui.Text(c, "正在获取实时天气…").FontSize(11.5).TextColor(p.muted)
			}
		})
		if errMsg == "" {
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				for i := 0; i < 3; i++ {
					breathingDot(c, p, 5, 5, time.Duration(i)*160*time.Millisecond, p.faint)
				}
			})
		}
		softButton(c, p, "重试", false, func() { a.weatherForceRefresh(location, unit) })
	})
	ui.Box(c).Height(1).FillWidth().Background(p.hairline)
	ui.Row(c).FillWidth().Gap(10).Children(func() {
		for i := 0; i < 5; i++ {
			col := ui.Column(c).Grow(1).Center().Gap(8)
			col.Children(func() {
				ui.Box(c).Width(28).Height(10).Radius(5).Background(p.surfaceHov)
				ui.Box(c).Size(28, 28).Radius(14).Background(p.surfaceHov)
				ui.Box(c).Width(38).Height(10).Radius(5).Background(p.surfaceHov)
			})
		}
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
