package appui

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type chartSeries struct {
	Name string    `json:"name"`
	Data []float64 `json:"data"`
}

type chartLink struct {
	Source string  `json:"source"`
	Target string  `json:"target"`
	Value  float64 `json:"value"`
}

type chartSpec struct {
	Type   string        `json:"type"`
	Title  string        `json:"title"`
	Unit   string        `json:"unit"`
	Labels []string      `json:"labels"`
	Series []chartSeries `json:"series"`
	Nodes  []string      `json:"nodes"`
	Links  []chartLink   `json:"links"`
}

type chartHit struct {
	Index int
	X, Y  float32
	Valid bool
}

// chartParse validates the JSON schema strictly and returns a friendly error
// that is safe to show in the UI (never a stack trace).
func chartParse(source string) (*chartSpec, error) {
	dec := json.NewDecoder(strings.NewReader(source))
	dec.UseNumber()
	var raw map[string]json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("JSON 格式有误：%v", simplifyJSONErr(err))
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("内容为空，需要一个 JSON 对象")
	}
	var spec chartSpec
	if err := json.Unmarshal([]byte(source), &spec); err != nil {
		return nil, fmt.Errorf("字段类型不正确：%v", simplifyJSONErr(err))
	}
	spec.Type = strings.ToLower(strings.TrimSpace(spec.Type))
	switch spec.Type {
	case "bar", "line", "pie", "radar", "sankey":
	case "":
		return nil, fmt.Errorf("缺少 type 字段（可选 bar、line、pie、radar、sankey）")
	default:
		return nil, fmt.Errorf("不支持的图表类型 %q（可选 bar、line、pie、radar、sankey）", spec.Type)
	}
	if strings.TrimSpace(spec.Title) == "" {
		spec.Title = "数据图表"
	}
	if spec.Type == "sankey" {
		if len(spec.Nodes) < 2 {
			return nil, fmt.Errorf("桑基图至少需要 2 个 nodes")
		}
		if len(spec.Links) == 0 {
			return nil, fmt.Errorf("桑基图缺少 links")
		}
		seen := map[string]bool{}
		for _, n := range spec.Nodes {
			if strings.TrimSpace(n) == "" {
				return nil, fmt.Errorf("nodes 中存在空名称")
			}
			if seen[n] {
				return nil, fmt.Errorf("nodes 中存在重复名称 %q", n)
			}
			seen[n] = true
		}
		for i, l := range spec.Links {
			if !seen[l.Source] || !seen[l.Target] {
				return nil, fmt.Errorf("links[%d] 的 source 或 target 不在 nodes 中", i)
			}
			if l.Source == l.Target {
				return nil, fmt.Errorf("links[%d] 不能从节点指向自己", i)
			}
			if !(l.Value > 0) || math.IsInf(l.Value, 0) || math.IsNaN(l.Value) {
				return nil, fmt.Errorf("links[%d].value 必须大于 0", i)
			}
		}
		if len(spec.Links) > 200 {
			return nil, fmt.Errorf("桑基图连线过多（最多 200 条）")
		}
		return &spec, nil
	}
	if len(spec.Labels) == 0 {
		return nil, fmt.Errorf("缺少 labels（类别名称）")
	}
	if len(spec.Labels) > 120 {
		return nil, fmt.Errorf("labels 过多（最多 120 项）")
	}
	if len(spec.Series) == 0 {
		return nil, fmt.Errorf("缺少 series（数据系列）")
	}
	if len(spec.Series) > 12 {
		return nil, fmt.Errorf("series 过多（最多 12 组）")
	}
	for i := range spec.Labels {
		spec.Labels[i] = strings.TrimSpace(spec.Labels[i])
		if spec.Labels[i] == "" {
			spec.Labels[i] = "类别 " + strconv.Itoa(i+1)
		}
	}
	for si := range spec.Series {
		s := &spec.Series[si]
		if strings.TrimSpace(s.Name) == "" {
			s.Name = "系列 " + strconv.Itoa(si+1)
		}
		if len(s.Data) != len(spec.Labels) {
			return nil, fmt.Errorf("series[%d]（%s）的数据长度 %d 与 labels 长度 %d 不一致", si, s.Name, len(s.Data), len(spec.Labels))
		}
		for di, v := range s.Data {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("series[%d].data[%d] 不是有效数字", si, di)
			}
		}
	}
	if (spec.Type == "pie") && len(spec.Series) > 1 {
		return nil, fmt.Errorf("饼图只支持 1 组 series（当前 %d 组）", len(spec.Series))
	}
	return &spec, nil
}

func simplifyJSONErr(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "unexpected end of JSON input"):
		return "内容不完整"
	case strings.Contains(msg, "unexpected EOF"):
		return "内容不完整"
	case strings.Contains(msg, "invalid character"):
		return "出现了非法字符"
	case strings.Contains(msg, "cannot unmarshal"):
		parts := strings.SplitN(msg, "cannot unmarshal ", 2)
		if len(parts) == 2 {
			return "字段 " + strings.TrimSpace(parts[1])
		}
	}
	return "请检查括号、引号和逗号"
}

func (a *App) parseChartJob(key, source string) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[chart] recovered panic: %v\n%s", r, debug.Stack())
			a.rendererSetStatus(key, rendererErr, "图表数据解析失败，可点「让模型修复」重试")
		}
	}()
	spec, err := chartParse(source)
	if err != nil {
		a.rendererSetStatus(key, rendererErr, err.Error())
		return
	}
	a.rendererSetResult(key, func(e *rendererEntry) {
		e.status = rendererOK
		e.chart = spec
	})
}

func chartCSV(spec *chartSpec) string {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if spec.Type == "sankey" {
		_ = w.Write([]string{"source", "target", "value"})
		for _, l := range spec.Links {
			_ = w.Write([]string{l.Source, l.Target, strconv.FormatFloat(l.Value, 'f', -1, 64)})
		}
	} else {
		head := append([]string{"label"}, func() []string {
			out := make([]string, len(spec.Series))
			for i, s := range spec.Series {
				out[i] = s.Name
			}
			return out
		}()...)
		_ = w.Write(head)
		for i, label := range spec.Labels {
			row := []string{label}
			for _, s := range spec.Series {
				row = append(row, strconv.FormatFloat(s.Data[i], 'f', -1, 64))
			}
			_ = w.Write(row)
		}
	}
	w.Flush()
	return "\ufeff" + buf.String()
}

func chartPalette(dark bool) []ui.Color {
	if dark {
		return []ui.Color{
			ui.Hex("#0A84FF"), ui.Hex("#BF5AF2"), ui.Hex("#FF9F0A"),
			ui.Hex("#30D158"), ui.Hex("#FF375F"), ui.Hex("#40CBE0"),
			ui.Hex("#5E5CE6"), ui.Hex("#AC8E68"),
		}
	}
	return []ui.Color{
		ui.Hex("#007AFF"), ui.Hex("#AF52DE"), ui.Hex("#FF9500"),
		ui.Hex("#28A745"), ui.Hex("#FF2D55"), ui.Hex("#32ADE6"),
		ui.Hex("#5856D6"), ui.Hex("#8E8E93"),
	}
}

func chartActiveType(spec *chartSpec, st *rendererUIState) string {
	if spec.Type == "sankey" {
		return "sankey"
	}
	if st.chartType != "" {
		switch st.chartType {
		case "bar", "line", "pie", "radar":
			return st.chartType
		}
	}
	return spec.Type
}

func chartVisibleSeries(spec *chartSpec, st *rendererUIState) []int {
	var out []int
	for i := range spec.Series {
		if st.legendOff != nil && st.legendOff[i] {
			continue
		}
		out = append(out, i)
	}
	return out
}

func (a *App) renderChartPreview(c *ui.Context, p palette, st *rendererUIState, e *rendererEntry, expanded bool, uiKey string) {
	spec := e.chart
	if spec == nil || len(spec.Labels) == 0 && len(spec.Links) == 0 {
		ui.Column(c).FillWidth().Height(120).Center().Gap(6).Children(func() {
			ui.Icon(c, iconUsage).Size(18, 18).TextColor(p.faint)
			ui.Text(c, "暂无可绘制的数据").FontSize(12).TextColor(p.muted)
		})
		return
	}
	colors := chartPalette(p.dark)
	activeType := chartActiveType(spec, st)
	tone := colors[0]
	if len(spec.Series) > 0 && activeType != "pie" {
		tone = colors[0]
	}
	showLegend := !(activeType == "pie" && len(spec.Series) <= 1) && spec.Type != "sankey"

	card := ui.Column(c).Key("chart-card:"+e.key+":"+uiKey).FillWidth().Padding(18, 20, 14, 20).Gap(12)
	cardSurfaceStyle(card, p, tone)
	if !rendererReduceMotion(c) {
		card.Transition(ui.ElementTransition{
			Duration: 260 * time.Millisecond, Ease: ui.EaseOut,
			Enter: &ui.Motion{Opacity: 0, Y: 8},
		})
	}
	card.Children(func() {
		cardHeaderCustom(c, p, activeType, spec.Title, "", func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				if spec.Type != "sankey" {
					var types []string
					for _, t := range []string{"bar", "line", "pie", "radar"} {
						if t == "pie" && len(spec.Series) > 1 {
							continue
						}
						types = append(types, t)
					}
					if len(types) > 1 {
						seg := ui.Row(c).Height(30).Padding(3, 3, 3, 3).Gap(2).Radius(10).Background(p.surfaceHov).AlignItems(ui.Center)
						seg.Children(func() {
							for _, t := range types {
								t := t
								on := activeType == t
								btn := ui.Row(c).Key("ctype:" + t).Width(30).Height(24).Radius(8).
									AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
									Label(chartTypeName(t)).Tooltip("切换为" + chartTypeName(t) + "图").OnClick(func() {
									st.chartType = t
									st.hoverValid = false
									st.hoverIndex = -1
									a.redraw()
								})
								bgT := ui.Transparent
								fgT := p.muted
								if on {
									bgT = rendererSurfaceColor(p)
									fgT = tone
								} else if btn.Hovered() {
									bgT = p.surface.Alpha(0.55)
									fgT = p.text
								}
								sc := btn.AnimateTo("ct-press", pressScale(btn.Pressed()), motionPress)
								btn.Background(btn.AnimateColor("ct-bg", bgT, rendererHoverDur(c))).Scale(sc, sc)
								btn.Children(func() {
									ui.Icon(c, chartTypeIcon(t)).Size(13, 13).TextColor(fgT)
								})
							}
						})
					}
				}
				cardGhostAction(c, p, iconExpand, "放大", "放大查看图表", func() {
					a.openChartLightbox(e.key, spec, activeType, st.legendOff)
				})
			})
		})

		// Meta strip: unit + dataset size + chart kind.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(0, 2, 0, 2).Children(func() {
			if spec.Unit != "" {
				cardInfoChip(c, p, "单位", spec.Unit, tone)
			}
			meta := ""
			if spec.Type == "sankey" {
				meta = fmt.Sprintf("%d 个节点 · %d 条流向", len(spec.Nodes), len(spec.Links))
			} else {
				meta = fmt.Sprintf("%d 个分类 · %d 组数据 · %s图", len(spec.Labels), len(spec.Series), chartTypeName(activeType))
			}
			ui.Text(c, meta).FontSize(11.5).TextColor(p.faint)
		})

		// Legend pills; clicking toggles series visibility.
		if showLegend && len(spec.Series) > 0 {
			ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
				for i, s := range spec.Series {
					i, s := i, s
					off := st.legendOff != nil && st.legendOff[i]
					col := colors[i%len(colors)]
					btn := ui.Row(c).Key("clegend:"+strconv.Itoa(i)).Height(26).Padding(0, 10).Radius(13).
						AlignItems(ui.Center).Gap(7).Cursor(ui.CursorPointer).
						Background(p.surfaceHov.Alpha(ifFloat(off, 0.35, 0.75))).
						Label("图例：" + s.Name).Tooltip("点击显示或隐藏「" + s.Name + "」").OnClick(func() {
						if st.legendOff == nil {
							st.legendOff = map[int]bool{}
						}
						st.legendOff[i] = !st.legendOff[i]
						a.redraw()
					})
					if btn.Hovered() {
						btn.Background(p.surfaceHov)
					}
					btn.Children(func() {
						dot := ui.Box(c).Size(8, 8).Radius(4).Background(col)
						if off {
							dot.Opacity(0.25)
						}
						fg := p.text
						if off {
							fg = p.faint
						}
						ui.Text(c, s.Name).FontSize(11.5).FontWeight(540).TextColor(fg)
					})
				}
			})
		}

		height := float32(300)
		if expanded {
			height = 420
		}
		chartKey := "chart:" + e.key
		canvas := ui.Box(c).Key(chartKey+":"+uiKey).FillWidth().Height(height).Radius(14).
			Background(rendererSurfaceColor(p).Alpha(ifFloat(p.dark, 0.55, 0.75))).
			Border(1, p.hairline).Clip().
			Cursor(ui.CursorPointer).
			OnClick(func() { a.openChartLightbox(e.key, spec, activeType, st.legendOff) }).
			HandleInput(func(ev ui.InputEvent) bool {
				switch ev.Kind {
				case ui.InputPointerMove:
					if st.chartW > 0 && st.chartH > 0 {
						hit := chartHitTest(spec, activeType, st, st.chartW, st.chartH, ev.X, ev.Y)
						st.hoverX, st.hoverY = ev.X, ev.Y
						st.hoverIndex = hit.Index
						st.hoverValid = hit.Valid
						return true
					}
				}
				return false
			})
		canvas.Draw(func(pt *ui.Painter, r ui.Rect) {
			st.chartW, st.chartH = r.W, r.H
			chartDraw(pt, r, spec, activeType, st, colors, p)
		})

		// Bottom summary line only (no utility buttons cluttering the card).
		ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(4, 2, 0, 2).Children(func() {
			ui.Text(c, chartSummaryText(spec, activeType, st)).FontSize(11).TextColor(p.faint).MaxLines(1)
		})
	})
}

func chartTypeIcon(t string) *ui.SVG {
	switch t {
	case "bar":
		return iconBarChart
	case "line":
		return iconLineChart
	case "pie":
		return iconPieChart
	case "radar":
		return iconRadarGlyph
	}
	return iconLayers
}

func chartSummaryText(spec *chartSpec, t string, st *rendererUIState) string {
	unit := spec.Unit
	if spec.Type == "sankey" {
		sum := 0.0
		for _, l := range spec.Links {
			sum += l.Value
		}
		return fmt.Sprintf("首层流出合计 %s%s · 悬停连线可查看具体流量", formatChartNum(sum), unit)
	}
	vis := chartVisibleSeries(spec, st)
	if len(vis) == 0 {
		return "已在图例中隐藏全部系列 · 点击图例重新显示"
	}
	if t == "pie" {
		data := spec.Series[vis[0]].Data
		total := 0.0
		for _, v := range data {
			if v > 0 {
				total += v
			}
		}
		return fmt.Sprintf("共 %d 项分类 · 悬停色块查看占比，点击卡片可放大查看", len(data))
	}
	// Aggregate stats of the first visible series.
	s := spec.Series[vis[0]]
	if len(s.Data) == 0 {
		return ""
	}
	sum, mn, mx := 0.0, s.Data[0], s.Data[0]
	for _, v := range s.Data {
		sum += v
		if v < mn {
			mn = v
		}
		if v > mx {
			mx = v
		}
	}
	avg := sum / float64(len(s.Data))
	prefix := s.Name + " · "
	return fmt.Sprintf("%s均值 %s%s · 最高 %s%s · 最低 %s%s", prefix, formatChartNum(avg), unit, formatChartNum(mx), unit, formatChartNum(mn), unit)
}

func pickInt(cond bool, a, b int) int {
	if cond {
		return a
	}
	return b
}

func chartTypeName(t string) string {
	switch t {
	case "bar":
		return "柱状"
	case "line":
		return "折线"
	case "pie":
		return "饼图"
	case "radar":
		return "雷达"
	case "sankey":
		return "桑基"
	}
	return t
}

type chartBox struct {
	x, y, w, h float32
}

func chartTypeIconName(kind string) string { return kind }

func chartPlotBox(r ui.Rect, t string) chartBox {
	switch t {
	case "pie":
		return chartBox{r.X + 16, r.Y + 12, r.W - 32, r.H - 24}
	case "radar":
		return chartBox{r.X + 64, r.Y + 20, r.W - 128, r.H - 44}
	case "sankey":
		return chartBox{r.X + 18, r.Y + 18, r.W - 36, r.H - 36}
	default:
		return chartBox{r.X + 56, r.Y + 18, r.W - 78, r.H - 44}
	}
}

// chartTextWidth estimates the rendered width of s at the given font size so
// labels and tooltips can be centered or sized without measuring text.
func chartTextWidth(s string, size float32) float32 {
	var w float32
	for _, r := range s {
		if r > 0x2E80 {
			w += size
		} else {
			w += size * 0.56
		}
	}
	return w
}

func chartRange(spec *chartSpec, st *rendererUIState) (lo, hi float64) {
	first := true
	for _, si := range chartVisibleSeries(spec, st) {
		for _, v := range spec.Series[si].Data {
			if first {
				lo, hi, first = v, v, false
			} else {
				lo, hi = math.Min(lo, v), math.Max(hi, v)
			}
		}
	}
	if first {
		return 0, 1
	}
	if lo > 0 {
		lo = 0
	}
	if hi < 0 {
		hi = 0
	}
	if hi == lo {
		hi = lo + 1
	}
	// Pad the top slightly so peaks do not kiss the plot ceiling.
	span := hi - lo
	hi += span * 0.08
	if lo < 0 {
		lo -= span * 0.06
	}
	return lo, hi
}

func chartNiceTicks(lo, hi float64, n int) []float64 {
	if n < 2 {
		n = 2
	}
	span := hi - lo
	if span <= 0 {
		return nil
	}
	raw := span / float64(n)
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	norm := raw / mag
	step := mag
	switch {
	case norm > 5:
		step = 10 * mag
	case norm > 2:
		step = 5 * mag
	case norm > 1:
		step = 2 * mag
	}
	start := math.Ceil(lo/step) * step
	var ticks []float64
	for v := start; v <= hi+step*0.001; v += step {
		ticks = append(ticks, v)
		if len(ticks) > 12 {
			break
		}
	}
	return ticks
}

func chartY(v, lo, hi float64, box chartBox) float32 {
	if hi == lo {
		return box.y + box.h
	}
	return box.y + box.h - float32((v-lo)/(hi-lo))*box.h
}

func chartX(i, n int, box chartBox, band bool) float32 {
	if n <= 0 {
		return box.x
	}
	if band {
		return box.x + (float32(i)+0.5)/float32(n)*box.w
	}
	if n == 1 {
		return box.x + box.w/2
	}
	return box.x + float32(i)/float32(n-1)*box.w
}

func chartDraw(pt *ui.Painter, r ui.Rect, spec *chartSpec, t string, st *rendererUIState, colors []ui.Color, p palette) {
	if r.W < 20 || r.H < 20 {
		return
	}
	switch t {
	case "pie":
		chartDrawPie(pt, r, spec, st, colors, p)
	case "radar":
		chartDrawRadar(pt, r, spec, st, colors, p)
	case "sankey":
		chartDrawSankey(pt, r, spec, st, colors, p)
	default:
		chartDrawXY(pt, r, spec, t, st, colors, p)
	}
}

func chartGridColor(p palette) ui.Color {
	if p.dark {
		return ui.RGBA(255, 255, 255, 0.11)
	}
	return ui.RGBA(15, 23, 42, 0.09)
}

func chartDashedLine(pt *ui.Painter, x0, y0, x1, y1 float32, c ui.Color) {
	var path ui.Path
	path.MoveTo(x0, y0).LineTo(x1, y1).Dash(0, 3, 4).Cap(ui.RoundCap)
	pt.StrokePath(&path, 1, c)
}

func clampFloat64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func formatChartNum(v float64) string {
	if math.Abs(v) >= 1e6 || (math.Abs(v) > 0 && math.Abs(v) < 0.001) {
		return strconv.FormatFloat(v, 'g', 3, 64)
	}
	if math.Abs(v-math.Round(v)) < 1e-9 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func formatChartTick(v float64) string {
	av := math.Abs(v)
	if av >= 10000 {
		return strconv.FormatFloat(v/1000, 'f', 0, 64) + "k"
	}
	if math.Abs(v-math.Round(v)) < 1e-9 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strconv.FormatFloat(v, 'f', 1, 64)
}

func truncateText(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

func fillTopRoundBar(pt *ui.Painter, r ui.Rect, rad float32, g ui.LinearGradient, up bool) {
	if rad < 0 {
		rad = 0
	}
	if rad > r.W/2 {
		rad = r.W / 2
	}
	if rad > r.H {
		rad = r.H
	}
	var path ui.Path
	if up {
		path.MoveTo(r.X, r.Y+r.H)
		path.LineTo(r.X, r.Y+rad)
		path.QuadTo(r.X, r.Y, r.X+rad, r.Y)
		path.LineTo(r.X+r.W-rad, r.Y)
		path.QuadTo(r.X+r.W, r.Y, r.X+r.W, r.Y+rad)
		path.LineTo(r.X+r.W, r.Y+r.H)
	} else {
		path.MoveTo(r.X, r.Y)
		path.LineTo(r.X+r.W, r.Y)
		path.LineTo(r.X+r.W, r.Y+r.H-rad)
		path.QuadTo(r.X+r.W, r.Y+r.H, r.X+r.W-rad, r.Y+r.H)
		path.LineTo(r.X+rad, r.Y+r.H)
		path.QuadTo(r.X, r.Y+r.H, r.X, r.Y+r.H-rad)
	}
	path.Close()
	pt.FillPathGradient(&path, g)
}

// smoothLinePath builds a Catmull-Rom-inspired cubic path with monotonic X
// control points so curves never loop or overshoot horizontally.
func smoothLinePath(xs, ys []float32, closeToY *float32) ui.Path {
	var path ui.Path
	n := len(xs)
	if n == 0 {
		return path
	}
	path.MoveTo(xs[0], ys[0])
	for i := 0; i < n-1; i++ {
		dx := (xs[i+1] - xs[i]) / 3
		var y0, y3 float32 = ys[i], ys[i+1]
		var yPrev float32 = ys[0]
		if i > 0 {
			yPrev = ys[i-1]
		}
		_ = y0
		c1y := ys[i] + (y3-yPrev)/6
		yNext := ys[i+1]
		if i+2 < n {
			yNext = ys[i+2]
		}
		c2y := ys[i+1] - (yNext-ys[i])/6
		path.CubeTo(xs[i]+dx, c1y, xs[i+1]-dx, c2y, xs[i+1], ys[i+1])
	}
	if closeToY != nil && n >= 1 {
		path.LineTo(xs[n-1], *closeToY)
		path.LineTo(xs[0], *closeToY)
		path.Close()
	}
	return path
}

func drawChartRingDot(pt *ui.Painter, x, y, rad, ringW float32, c ui.Color, surface ui.Color) {
	pt.Fill(ui.Rect{X: x - rad, Y: y - rad, W: rad * 2, H: rad * 2}, c, rad)
	ir := rad - ringW
	if ir > 0 {
		pt.Fill(ui.Rect{X: x - ir, Y: y - ir, W: ir * 2, H: ir * 2}, surface, ir)
	}
}

func chartDrawXY(pt *ui.Painter, r ui.Rect, spec *chartSpec, t string, st *rendererUIState, colors []ui.Color, p palette) {
	box := chartPlotBox(r, t)
	lo, hi := chartRange(spec, st)
	ticks := chartNiceTicks(lo, hi, 4)
	surface := rendererSurfaceColor(p)
	hoverIdx := -1
	if st.hoverValid && st.hoverIndex >= 0 && st.hoverIndex < len(spec.Labels) {
		hoverIdx = st.hoverIndex
	}

	// Hover band behind the plot (Apple Health style).
	n := len(spec.Labels)
	if hoverIdx >= 0 && n > 0 {
		bandW := box.w / float32(n)
		bx := chartX(hoverIdx, n, box, t == "bar") - bandW/2
		if t != "bar" {
			bandW *= 0.8
			bx = chartX(hoverIdx, n, box, false) - bandW/2
		}
		pt.Fill(ui.Rect{X: bx, Y: box.y - 4, W: bandW, H: box.h + 8}, p.surfaceHov.Alpha(ifFloat(p.dark, 0.45, 0.55)), 8)
	}

	// Dashed grid + right-aligned Y tick labels (unit is shown once in header).
	for _, tv := range ticks {
		y := chartY(tv, lo, hi, box)
		isZero := math.Abs(tv) < 1e-9
		if isZero {
			pt.Line(box.x, y, box.x+box.w, y, 1.2, p.hairline)
		} else {
			chartDashedLine(pt, box.x, y, box.x+box.w, y, chartGridColor(p))
		}
		label := formatChartTick(tv)
		tw := chartTextWidth(label, 11)
		pt.Text(box.x-10-tw, y-7.5, label, 11, p.faint)
	}
	// Baseline.
	baseY := chartY(clampFloat64(0, lo, hi), lo, hi, box)
	if lo == 0 {
		baseY = box.y + box.h
	}

	// X labels: sample to avoid overlap.
	step := 1
	if n > 12 {
		step = int(math.Ceil(float64(n) / 12))
	}
	for i, label := range spec.Labels {
		if i%step != 0 && i != n-1 {
			continue
		}
		x := chartX(i, n, box, t == "bar")
		txt := truncateText(label, 6)
		pt.Text(x-chartTextWidth(txt, 11)/2, box.y+box.h+11, txt, 11, p.faint)
	}

	vis := chartVisibleSeries(spec, st)
	if len(vis) == 0 {
		pt.Text(r.X+r.W/2-60, r.Y+r.H/2, "已在图例中隐藏全部系列", 12, p.faint)
		return
	}

	if t == "bar" {
		groups := len(vis)
		groupW := box.w / float32(maxInt(n, 1))
		barW := groupW * 0.64 / float32(groups)
		if barW > 32 {
			barW = 32
		}
		if barW < 2 {
			barW = 2
		}
		for gi, si := range vis {
			s := spec.Series[si]
			c := colors[si%len(colors)]
			for i, v := range s.Data {
				cx := chartX(i, n, box, true) - groupW*0.64/2 + float32(gi)*barW + barW/2
				y := chartY(v, lo, hi, box)
				y0, y1 := math32Min(y, baseY), math32Max(y, baseY)
				if y1-y0 < 2 {
					y1 = y0 + 2
				}
				alpha := float32(1)
				if hoverIdx >= 0 && hoverIdx != i {
					alpha = 0.52
				}
				col := c.Alpha(alpha)
				g := ui.LinearGradient{Angle: 180, From: col.Mix(surface, ifFloat(p.dark, 0.12, 0.22)), To: col}
				up := v >= 0
				fillTopRoundBar(pt, ui.Rect{X: cx - barW/2, Y: y0, W: barW, H: y1 - y0}, 5, g, up)
			}
		}
	} else {
		for vi, si := range vis {
			s := spec.Series[si]
			c := colors[si%len(colors)]
			xs := make([]float32, len(s.Data))
			ys := make([]float32, len(s.Data))
			for i, v := range s.Data {
				xs[i] = chartX(i, n, box, false)
				ys[i] = chartY(v, lo, hi, box)
			}
			if vi == 0 && len(xs) > 1 {
				floorY := baseY
				area := smoothLinePath(xs, ys, &floorY)
				pt.FillPathGradient(&area, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: c.Alpha(ifFloat(p.dark, 0.22, 0.18)), At: 0},
					{Color: c.Alpha(0.01), At: 1},
				}})
			}
			line := smoothLinePath(xs, ys, nil)
			line.Cap(ui.RoundCap).Join(ui.RoundJoin)
			pt.StrokePath(&line, 2.6, c)
			for i := range xs {
				rad := float32(4.2)
				rw := float32(2.2)
				if hoverIdx == i {
					rad, rw = 6, 2.6
				}
				drawChartRingDot(pt, xs[i], ys[i], rad, rw, c, surface)
			}
		}
	}

	// Crosshair on hover + tooltip.
	if hoverIdx >= 0 {
		hiX := chartX(hoverIdx, n, box, t == "bar")
		var cp ui.Path
		cp.MoveTo(hiX, box.y-2).LineTo(hiX, box.y+box.h).Dash(0, 3, 3)
		pt.StrokePath(&cp, 1, p.muted.Alpha(0.55))
		drawChartTooltip(pt, r, hiX, box.y+6, spec, hoverIdx, vis, colors, p)
	}
}

func math32Min(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
func math32Max(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func drawChartTooltip(pt *ui.Painter, r ui.Rect, anchorX, y float32, spec *chartSpec, idx int, vis []int, colors []ui.Color, p palette) {
	title := ""
	if idx >= 0 && idx < len(spec.Labels) {
		title = spec.Labels[idx]
	}
	type rowT struct {
		name  string
		val   string
		color ui.Color
	}
	var rows []rowT
	for _, si := range vis {
		if idx < 0 || idx >= len(spec.Series[si].Data) {
			continue
		}
		rows = append(rows, rowT{spec.Series[si].Name, formatChartNum(spec.Series[si].Data[idx]) + spec.Unit, colors[si%len(colors)]})
	}
	if title == "" && len(rows) == 0 {
		return
	}
	rowH := float32(20)
	h := float32(14) + rowH*float32(len(rows))
	if title != "" {
		h += 22
	}
	nameColW := float32(0)
	valColW := float32(0)
	for _, row := range rows {
		if w := chartTextWidth(row.name, 12) + 18; w > nameColW {
			nameColW = w
		}
		if w := chartTextWidth(row.val, 12); w > valColW {
			valColW = w
		}
	}
	tw := chartTextWidth(title, 12.5)
	if tw > nameColW {
		nameColW = tw
	}
	w := nameColW + valColW + 30
	if w < 110 {
		w = 110
	}
	tx := anchorX + 14
	if tx+w > r.X+r.W-6 {
		tx = anchorX - w - 14
	}
	if tx < r.X+4 {
		tx = r.X + 4
	}
	ty := y
	if ty+h > r.Y+r.H-4 {
		ty = r.Y + r.H - h - 4
	}
	if ty < r.Y+4 {
		ty = r.Y + 4
	}
	boxRect := ui.Rect{X: tx, Y: ty, W: w, H: h}
	// Soft elevation shadow + crisp card.
	pt.Fill(ui.Rect{X: tx, Y: ty + 3, W: w, H: h}, ui.RGBA(0, 0, 0, ifFloat(p.dark, 0.35, 0.10)), 11)
	pt.Fill(boxRect, rendererSurfaceColor(p), 10)
	pt.Stroke(boxRect, p.borderStrong.Alpha(0.75), 10, 1)
	cy := ty + 10
	if title != "" {
		pt.Text(tx+11, cy, truncateText(title, 18), 12.5, p.text)
		cy += 22
	}
	for _, row := range rows {
		pt.Fill(ui.Rect{X: tx + 11, Y: cy + 5, W: 7, H: 7}, row.color, 3.5)
		pt.Text(tx+23, cy+1, truncateText(row.name, 14), 12, p.muted)
		pt.Text(tx+w-11-chartTextWidth(row.val, 12)-3, cy+1, row.val, 12, p.text)
		cy += rowH
	}
}

func chartPieGeom(r ui.Rect) (cx, cy, rOut, rIn, lx float32) {
	rOut = float32(math.Min(float64(r.H)*0.38, float64(r.W)*0.21))
	if rOut < 10 {
		rOut = 10
	}
	rIn = rOut * 0.63
	if r.W > 520 {
		cx = r.X + r.W*0.28
	} else {
		cx = r.X + r.W*0.26
	}
	cy = r.Y + r.H/2
	lx = cx + rOut + 34
	return
}

func donutSegmentPath(cx, cy, rOut, rIn float32, a0, a1 float64) ui.Path {
	var path ui.Path
	steps := int(math.Ceil((a1 - a0) / 0.07))
	if steps < 2 {
		steps = 2
	}
	for k := 0; k <= steps; k++ {
		a := a0 + (a1-a0)*float64(k)/float64(steps)
		x, y := cx+float32(math.Cos(a))*rOut, cy+float32(math.Sin(a))*rOut
		if k == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	for k := steps; k >= 0; k-- {
		a := a0 + (a1-a0)*float64(k)/float64(steps)
		path.LineTo(cx+float32(math.Cos(a))*rIn, cy+float32(math.Sin(a))*rIn)
	}
	path.Close()
	return path
}

func chartDrawPie(pt *ui.Painter, r ui.Rect, spec *chartSpec, st *rendererUIState, colors []ui.Color, p palette) {
	vis := chartVisibleSeries(spec, st)
	if len(vis) == 0 {
		return
	}
	si := vis[0]
	data := spec.Series[si].Data
	total := 0.0
	for _, v := range data {
		if v > 0 {
			total += v
		}
	}
	cx, cy, rOut, rIn, lx := chartPieGeom(r)
	if total <= 0 {
		pt.Text(r.X+r.W/2-36, r.Y+r.H/2, "数值需大于 0", 12, p.faint)
		return
	}
	hoverIdx := -1
	if st.hoverValid && st.hoverIndex >= 0 && st.hoverIndex < len(data) {
		hoverIdx = st.hoverIndex
	}
	start := -math.Pi / 2
	for i, v := range data {
		if v <= 0 {
			continue
		}
		sweep := v / total * 2 * math.Pi
		gap := math.Min(0.03, sweep*0.15)
		a0, a1 := start+gap/2, start+sweep-gap/2
		if a1 <= a0 {
			a0, a1 = start, start+sweep
		}
		ro, ri := rOut, rIn
		if hoverIdx == i {
			ro += 6
		}
		path := donutSegmentPath(cx, cy, ro, ri, a0, a1)
		alpha := float32(1)
		if hoverIdx >= 0 && hoverIdx != i {
			alpha = 0.42
		}
		c := colors[i%len(colors)].Alpha(alpha)
		g := ui.LinearGradient{Angle: 135, From: c.Mix(ui.Hex("#ffffff"), ifFloat(p.dark, 0.05, 0.16)), To: c}
		pt.FillPathGradient(&path, g)
		start += sweep
	}
	// Center metric.
	centerTitle := "总计"
	centerVal := formatChartNum(total)
	centerSub := ""
	if spec.Unit != "" && spec.Unit != "%" {
		centerSub = spec.Unit
	} else {
		centerSub = fmt.Sprintf("共 %d 项", len(data))
	}
	if hoverIdx >= 0 {
		centerTitle = truncateText(spec.Labels[hoverIdx], 8)
		centerVal = formatChartNum(data[hoverIdx])
		centerSub = fmt.Sprintf("%.1f%%", data[hoverIdx]/total*100)
	}
	ctW := chartTextWidth(centerTitle, 11.5)
	cvW := chartTextWidth(centerVal, 19)
	pt.Text(cx-ctW/2, cy-24, centerTitle, 11.5, p.muted)
	pt.Text(cx-cvW/2, cy-5, centerVal, 19, p.text)
	if centerSub != "" {
		csW := chartTextWidth(centerSub, 12)
		pt.Text(cx-csW/2, cy+17, centerSub, 12, p.accent)
	}

	// Right legend with aligned value and share columns.
	availH := r.H - 24
	rowH := float32(26)
	maxRows := int(availH / rowH)
	if maxRows < 1 {
		maxRows = 1
	}
	cols := 1
	if len(data) > maxRows && r.W > 560 {
		cols = 2
	}
	perCol := (len(data) + cols - 1) / cols
	legendW := r.X + r.W - lx - 16
	colW := legendW
	if cols == 2 {
		colW = legendW / 2
	}
	shown := 0
	for i, label := range spec.Labels {
		colIdx := i / perCol
		rowIdx := i % perCol
		if colIdx >= cols || shown >= maxRows*cols {
			break
		}
		shown++
		x0 := lx + float32(colIdx)*colW
		y0 := cy - float32(minInt(perCol, len(data))*int(rowH))/2 + float32(rowIdx)*rowH
		c := colors[i%len(colors)]
		pt.Fill(ui.Rect{X: x0, Y: y0 + 4, W: 9, H: 9}, c, 4.5)
		pct := ""
		val := ""
		if i < len(data) {
			pct = fmt.Sprintf("%.1f%%", data[i]/total*100)
			if strings.HasSuffix(pct, ".0%") {
				pct = fmt.Sprintf("%.0f%%", data[i]/total*100)
			}
			val = formatChartNum(data[i])
			if spec.Unit != "" {
				val += spec.Unit
			}
			if spec.Unit == "%" {
				pct = ""
			}
		}
		pctW := chartTextWidth(pct, 11.5)
		valW := chartTextWidth(val, 11.5)
		availLbl := colW - 22 - valW - pctW - 18
		pt.Text(x0+14, y0+2, truncateText(label, int(maxFloat32(3, availLbl/12))), 12, p.muted)
		pt.Text(x0+colW-12-valW-pctW-10, y0+2, val, 11.5, p.text)
		pt.Text(x0+colW-12-pctW, y0+2, pct, 11.5, p.faint)
	}
}

func maxFloat32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func chartDrawRadar(pt *ui.Painter, r ui.Rect, spec *chartSpec, st *rendererUIState, colors []ui.Color, p palette) {
	box := chartPlotBox(r, "radar")
	cx, cy := box.x+box.w/2, box.y+box.h/2
	radius := float32(math.Min(float64(box.w), float64(box.h))) / 2 * 0.80
	n := len(spec.Labels)
	if n < 3 {
		pt.Text(r.X+r.W/2-64, r.Y+r.H/2, "雷达图至少需要 3 个类别", 12, p.faint)
		return
	}
	_, hi := chartRange(spec, st)
	lo := 0.0
	if specHasNegative(spec) {
		lo, _ = chartRange(spec, st)
	}
	for ring := 1; ring <= 4; ring++ {
		rr := radius * float32(ring) / 4
		var path ui.Path
		for i := 0; i < n; i++ {
			a := -math.Pi/2 + float64(i)*2*math.Pi/float64(n)
			x, y := cx+float32(math.Cos(a))*rr, cy+float32(math.Sin(a))*rr
			if i == 0 {
				path.MoveTo(x, y)
			} else {
				path.LineTo(x, y)
			}
		}
		path.Close().Join(ui.RoundJoin)
		col := chartGridColor(p)
		if ring == 4 {
			col = p.hairline
		}
		pt.StrokePath(&path, 1, col)
	}
	hoverIdx := -1
	if st.hoverValid && st.hoverIndex >= 0 && st.hoverIndex < n {
		hoverIdx = st.hoverIndex
	}
	for i, label := range spec.Labels {
		a := -math.Pi/2 + float64(i)*2*math.Pi/float64(n)
		x, y := cx+float32(math.Cos(a))*radius, cy+float32(math.Sin(a))*radius
		pt.Line(cx, cy, x, y, 1, chartGridColor(p))
		txt := truncateText(label, 7)
		lx := cx + float32(math.Cos(a))*(radius+20) - chartTextWidth(txt, 11.5)/2
		ly := cy + float32(math.Sin(a))*(radius+18) - 7
		col := p.muted
		if hoverIdx == i {
			col = p.text
		}
		pt.Text(lx, ly, txt, 11.5, col)
	}
	for _, si := range chartVisibleSeries(spec, st) {
		s := spec.Series[si]
		var path ui.Path
		px := make([]float32, n)
		py := make([]float32, n)
		for i := 0; i < n; i++ {
			a := -math.Pi/2 + float64(i)*2*math.Pi/float64(n)
			frac := (s.Data[i] - lo) / math.Max(hi-lo, 1e-9)
			if frac < 0 {
				frac = 0
			}
			if frac > 1 {
				frac = 1
			}
			rr := radius * float32(frac)
			x, y := cx+float32(math.Cos(a))*rr, cy+float32(math.Sin(a))*rr
			px[i], py[i] = x, y
			if i == 0 {
				path.MoveTo(x, y)
			} else {
				path.LineTo(x, y)
			}
		}
		path.Close().Join(ui.RoundJoin)
		c := colors[si%len(colors)]
		pt.FillPath(&path, c.Alpha(ifFloat(p.dark, 0.20, 0.15)))
		pt.StrokePath(&path, 2.2, c)
		for i := 0; i < n; i++ {
			drawChartRingDot(pt, px[i], py[i], 4, 1.8, c, rendererSurfaceColor(p))
		}
	}
	if hoverIdx >= 0 {
		a := -math.Pi/2 + float64(hoverIdx)*2*math.Pi/float64(n)
		x, y := cx+float32(math.Cos(a))*radius, cy+float32(math.Sin(a))*radius
		pt.Line(cx, cy, x, y, 1.5, p.accent.Alpha(0.7))
		drawChartTooltip(pt, r, x, box.y+8, spec, hoverIdx, chartVisibleSeries(spec, st), colors, p)
	}
}

func specHasNegative(spec *chartSpec) bool {
	for _, s := range spec.Series {
		for _, v := range s.Data {
			if v < 0 {
				return true
			}
		}
	}
	return false
}

// ---- Sankey: uniform-scale layered layout with shared link geometry ----------

type sankeyLinkGeom struct {
	S, D       int
	X0, X1     float32
	Top0, Top1 float32 // top edge of the flow ribbon
	W          float32 // ribbon thickness
}

func chartSankeyLayout(spec *chartSpec, box chartBox) (nodes []string, nx, ny, nw, nh []float32, scale float32) {
	nodes = spec.Nodes
	n := len(nodes)
	idx := map[string]int{}
	outSum, inSum := make([]float64, n), make([]float64, n)
	for i, name := range nodes {
		idx[name] = i
	}
	for _, l := range spec.Links {
		outSum[idx[l.Source]] += l.Value
		inSum[idx[l.Target]] += l.Value
	}
	depth := make([]int, n)
	for pass := 0; pass < n; pass++ {
		changed := false
		for _, l := range spec.Links {
			s, d := idx[l.Source], idx[l.Target]
			if depth[d] < depth[s]+1 && depth[s]+1 < n {
				depth[d] = depth[s] + 1
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	maxD := 0
	for _, d := range depth {
		if d > maxD {
			maxD = d
		}
	}
	cols := maxD + 1
	if cols > 5 {
		cols = 5
	}
	nx = make([]float32, n)
	ny = make([]float32, n)
	nw = make([]float32, n)
	nh = make([]float32, n)
	countByCol := make([]int, cols)
	colVal := make([]float64, cols)
	for i := range nodes {
		d := depth[i]
		if d >= cols {
			d = cols - 1
		}
		countByCol[d]++
		nv := math.Max(outSum[i], inSum[i])
		if nv <= 0 {
			nv = 1
		}
		colVal[d] += nv
	}
	const gapY = float32(16)
	bestScale := float64(1e18)
	for d := 0; d < cols; d++ {
		if countByCol[d] == 0 || colVal[d] <= 0 {
			continue
		}
		avail := float64(box.h - gapY*float32(countByCol[d]-1))
		s := avail / colVal[d]
		if s < bestScale {
			bestScale = s
		}
	}
	if bestScale == float64(1e18) || bestScale <= 0 {
		bestScale = 1
	}
	scale = float32(bestScale)

	colTop := make([]float32, cols)
	colUsedH := make([]float32, cols)
	for i := range nodes {
		d := depth[i]
		if d >= cols {
			d = cols - 1
		}
		if cols == 1 {
			nx[i] = box.x + box.w/2 - 6
		} else {
			nx[i] = box.x + float32(d)*((box.w-10)/float32(cols-1))
		}
		nw[i] = 10
		nv := float32(math.Max(outSum[i], inSum[i]))
		if nv <= 0 {
			nv = 1
		}
		nh[i] = nv * scale
		if nh[i] < 6 {
			nh[i] = 6
		}
		colUsedH[d] += nh[i]
	}
	for d := 0; d < cols; d++ {
		totalH := colUsedH[d] + gapY*float32(maxInt(countByCol[d]-1, 0))
		colTop[d] = box.y + (box.h-totalH)/2
		if colTop[d] < box.y {
			colTop[d] = box.y
		}
	}
	posByCol := make([]int, cols)
	for i := range nodes {
		d := depth[i]
		if d >= cols {
			d = cols - 1
		}
		ny[i] = colTop[d] + gapY*float32(posByCol[d])
		colTop[d] += nh[i] // colTop now tracks cumulative heights precisely
		// Recompute exact position below using accumulated heights per column.
		posByCol[d]++
	}
	// Exact stacking pass (independent of integer gaps count).
	colCur := make([]float32, cols)
	for d := 0; d < cols; d++ {
		totalH := colUsedH[d] + gapY*float32(maxInt(countByCol[d]-1, 0))
		colCur[d] = box.y + (box.h-totalH)/2
		if colCur[d] < box.y {
			colCur[d] = box.y
		}
	}
	for i := range nodes {
		d := depth[i]
		if d >= cols {
			d = cols - 1
		}
		ny[i] = colCur[d]
		colCur[d] += nh[i] + gapY
	}
	return nodes, nx, ny, nw, nh, scale
}

func chartSankeyGeoms(spec *chartSpec, nx, ny, nw, nh []float32, scale float32, box chartBox) []sankeyLinkGeom {
	n := len(spec.Nodes)
	idx := map[string]int{}
	for i, name := range spec.Nodes {
		idx[name] = i
	}
	outCursor := make([]float32, n)
	inCursor := make([]float32, n)
	copy(outCursor, ny)
	copy(inCursor, ny)
	out := make([]sankeyLinkGeom, 0, len(spec.Links))
	for _, l := range spec.Links {
		s, d := idx[l.Source], idx[l.Target]
		w := float32(l.Value) * scale
		if w < 2 {
			w = 2
		}
		yTop0 := outCursor[s]
		outCursor[s] += w
		yTop1 := inCursor[d]
		inCursor[d] += w
		out = append(out, sankeyLinkGeom{
			S: s, D: d,
			X0: nx[s] + nw[s], X1: nx[d],
			Top0: yTop0, Top1: yTop1, W: w,
		})
	}
	return out
}

func bezier1D(p0, c1, c2, p3 float32, t float64) float32 {
	u := float32(1 - t)
	ft := float32(t)
	return u*u*u*p0 + 3*u*u*ft*c1 + 3*u*ft*ft*c2 + ft*ft*ft*p3
}

func (g sankeyLinkGeom) xAt(t float64) float32 {
	mx := g.X0 + (g.X1-g.X0)/2
	return bezier1D(g.X0, mx, mx, g.X1, t)
}

func (g sankeyLinkGeom) yTopAt(t float64) float32 {
	return bezier1D(g.Top0, g.Top0, g.Top1, g.Top1, t)
}

func chartDrawSankey(pt *ui.Painter, r ui.Rect, spec *chartSpec, st *rendererUIState, colors []ui.Color, p palette) {
	box := chartPlotBox(r, "sankey")
	nodes, nx, ny, nw, nh, scale := chartSankeyLayout(spec, box)
	geoms := chartSankeyGeoms(spec, nx, ny, nw, nh, scale, box)
	hoverLink := -1
	if st.hoverValid && st.hoverIndex >= 0 && st.hoverIndex < len(spec.Links) {
		hoverLink = st.hoverIndex
	}
	// Flow ribbons as exact offset polygons (no stroke-cap bulges).
	for li, g := range geoms {
		cs := colors[g.S%len(colors)]
		cd := colors[g.D%len(colors)]
		alpha := float32(0.30)
		if p.dark {
			alpha = 0.38
		}
		if hoverLink >= 0 {
			if hoverLink == li {
				alpha = 0.62
			} else {
				alpha = 0.10
			}
		}
		const steps = 32
		var poly ui.Path
		for k := 0; k <= steps; k++ {
			tt := float64(k) / steps
			x, y := g.xAt(tt), g.yTopAt(tt)
			if k == 0 {
				poly.MoveTo(x, y)
			} else {
				poly.LineTo(x, y)
			}
		}
		for k := steps; k >= 0; k-- {
			tt := float64(k) / steps
			poly.LineTo(g.xAt(tt), g.yTopAt(tt)+g.W)
		}
		poly.Close()
		grad := ui.LinearGradient{Angle: 90, From: cs.Alpha(alpha), To: cd.Alpha(alpha)}
		pt.FillPathGradient(&poly, grad)
	}
	// Node bars and labels on top.
	for i, n := range nodes {
		c := colors[i%len(colors)]
		pt.Fill(ui.Rect{X: nx[i], Y: ny[i], W: nw[i], H: nh[i]}, c, 4)
		txt := truncateText(n, 8)
		tw := chartTextWidth(txt, 11.5)
		if nx[i] > box.x+box.w*0.6 || nx[i]+nw[i]+tw+10 >= r.X+r.W-4 {
			pt.Text(nx[i]-tw-9, ny[i]+nh[i]/2-7, txt, 11.5, p.text)
		} else {
			pt.Text(nx[i]+nw[i]+9, ny[i]+nh[i]/2-7, txt, 11.5, p.text)
		}
	}
	if hoverLink >= 0 {
		g := geoms[hoverLink]
		mx, my := g.xAt(0.5), g.yTopAt(0.5)+g.W/2
		l := spec.Links[hoverLink]
		label := l.Source + " → " + l.Target
		tSpec := &chartSpec{Labels: []string{label}, Unit: spec.Unit, Series: []chartSeries{{Name: "流量", Data: []float64{l.Value}}}}
		drawChartTooltip(pt, r, mx, my-30, tSpec, 0, []int{0}, colors, p)
	}
}

func chartHitTest(spec *chartSpec, t string, st *rendererUIState, w, h float32, x, y float32) chartHit {
	r := ui.Rect{X: 0, Y: 0, W: w, H: h}
	switch t {
	case "pie":
		cx, cy, rOut, rIn, _ := chartPieGeom(r)
		dx, dy := x-cx, y-cy
		d2 := dx*dx + dy*dy
		if rOut <= 0 || d2 > (rOut+7)*(rOut+7) || d2 < (rIn-4)*(rIn-4) {
			return chartHit{Index: -1}
		}
		ang := math.Atan2(float64(dy), float64(dx)) + math.Pi/2
		if ang < 0 {
			ang += 2 * math.Pi
		}
		vis := chartVisibleSeries(spec, st)
		if len(vis) == 0 {
			return chartHit{Index: -1}
		}
		data := spec.Series[vis[0]].Data
		total := 0.0
		for _, v := range data {
			if v > 0 {
				total += v
			}
		}
		if total <= 0 {
			return chartHit{Index: -1}
		}
		acc := 0.0
		for i, v := range data {
			if v <= 0 {
				continue
			}
			frac := v / total * 2 * math.Pi
			if ang >= acc && ang < acc+frac {
				return chartHit{Index: i, Valid: true}
			}
			acc += frac
		}
		return chartHit{Index: -1}
	case "radar":
		box := chartPlotBox(r, t)
		cx, cy := box.x+box.w/2, box.y+box.h/2
		n := len(spec.Labels)
		if n < 3 {
			return chartHit{Index: -1}
		}
		ang := math.Atan2(float64(y-cy), float64(x-cx)) + math.Pi/2
		for ang < 0 {
			ang += 2 * math.Pi
		}
		idx := int(math.Round(ang / (2 * math.Pi / float64(n))))
		idx %= n
		return chartHit{Index: idx, Valid: true}
	case "sankey":
		box := chartPlotBox(r, t)
		if x < box.x || x > box.x+box.w || y < box.y || y > box.y+box.h {
			return chartHit{Index: -1}
		}
		_, nx, ny, nw, nh, scale := chartSankeyLayout(spec, box)
		geoms := chartSankeyGeoms(spec, nx, ny, nw, nh, scale, box)
		best := -1
		bestMargin := float32(-1)
		for li, g := range geoms {
			if x < g.X0 || x > g.X1 {
				continue
			}
			loT, hiT := 0.0, 1.0
			for it := 0; it < 18; it++ {
				mid := (loT + hiT) / 2
				if g.xAt(mid) < x {
					loT = mid
				} else {
					hiT = mid
				}
			}
			tt := (loT + hiT) / 2
			yt := g.yTopAt(tt)
			pad := float32(4)
			if y >= yt-pad && y <= yt+g.W+pad {
				margin := math32Min(y-(yt-pad), (yt+g.W+pad)-y)
				if margin > bestMargin {
					bestMargin = margin
					best = li
				}
			}
		}
		if best >= 0 {
			return chartHit{Index: best, Valid: true}
		}
		return chartHit{Index: -1}
	default:
		box := chartPlotBox(r, t)
		if x < box.x || x > box.x+box.w {
			return chartHit{Index: -1}
		}
		n := len(spec.Labels)
		if n == 0 {
			return chartHit{Index: -1}
		}
		var idx int
		if t == "bar" {
			idx = int((x - box.x) / box.w * float32(n))
		} else if n == 1 {
			idx = 0
		} else {
			idx = int(math.Round(float64((x - box.x) / box.w * float32(n-1))))
		}
		if idx < 0 {
			idx = 0
		}
		if idx >= n {
			idx = n - 1
		}
		return chartHit{Index: idx, Valid: true}
	}
}

func distToSegmentSq(px, py, x0, y0, x1, y1 float32) float32 {
	dx, dy := x1-x0, y1-y0
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		ex, ey := px-x0, py-y0
		return ex*ex + ey*ey
	}
	t := ((px-x0)*dx + (py-y0)*dy) / l2
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	ex, ey := px-(x0+t*dx), py-(y0+t*dy)
	return ex*ex + ey*ey
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
