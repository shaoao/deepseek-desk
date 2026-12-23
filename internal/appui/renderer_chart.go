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
			ui.Hex("#6d8bff"), ui.Hex("#45dfca"), ui.Hex("#ffa554"),
			ui.Hex("#ff8ac4"), ui.Hex("#c084fc"), ui.Hex("#62e792"),
		}
	}
	return []ui.Color{
		ui.Hex("#4d6bfe"), ui.Hex("#0d9488"), ui.Hex("#e07a2f"),
		ui.Hex("#d6558a"), ui.Hex("#8b5cf6"), ui.Hex("#2e9e5b"),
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
	dark := p.dark
	colors := chartPalette(dark)
	activeType := chartActiveType(spec, st)
	showLegend := !(activeType == "pie" && len(spec.Series) <= 1) && spec.Type != "sankey"

	card := ui.Column(c).Key("chart-card:"+e.key+":"+uiKey).FillWidth().Padding(18, 20, 14, 20).Gap(10)
	rendererCardFrame(card, p, 20)
	card.Children(func() {
		// Quiet header: title on the left, segmented type switcher on the right.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, spec.Title).FontSize(15.5).FontWeight(620).LetterSpacing(-0.2).TextColor(p.text)
				if spec.Unit != "" {
					ui.Text(c, "单位 · "+spec.Unit).FontSize(11).LetterSpacing(0.1).TextColor(p.faint)
				}
			})
			ui.Spacer(c)
			if spec.Type != "sankey" {
				var types []string
				for _, t := range []string{"bar", "line", "pie", "radar"} {
					if t == "pie" && len(spec.Series) > 1 {
						continue
					}
					types = append(types, t)
				}
				if len(types) > 1 {
					seg := ui.Row(c).Padding(2).Gap(1).Radius(10).Background(p.surfaceHov)
					seg.Children(func() {
						for _, t := range types {
							t := t
							on := activeType == t
							btn := ui.Row(c).Key("ctype:"+t).Height(24).Padding(0, 9).Radius(8).
								AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(chartTypeName(t)).OnClick(func() {
								st.chartType = t
								st.hoverValid = false
								a.redraw()
							})
							bgT := ui.Transparent
							fgT := p.muted
							if on {
								bgT = rendererSurfaceColor(p)
								fgT = p.text
							} else if btn.Hovered() {
								bgT = p.surface.Alpha(0.55)
								fgT = p.text
							}
							sc := btn.AnimateTo("ct-press", pressScale(btn.Pressed()), motionPress)
							btn.Background(btn.AnimateColor("ct-bg", bgT, rendererHoverDur(c))).Scale(sc, sc)
							btn.Children(func() {
								ui.Text(c, chartTypeName(t)).FontSize(11).FontWeight(pickInt(on, 600, 520)).TextColor(fgT)
							})
						}
					})
				}
			}
			exp := ui.Box(c).Key("chart-expand:"+e.key).Size(28, 28).Radius(8).Center().
				Cursor(ui.CursorPointer).Tooltip("放大查看").Label("放大查看").
				OnClick(func() { a.openChartLightbox(e.key, spec, activeType, st.legendOff) })
			ebg := ui.Transparent
			if exp.Hovered() {
				ebg = p.surfaceHov
			}
			exp.Background(exp.AnimateColor("ce-bg", ebg, rendererHoverDur(c))).Children(func() {
				ui.Icon(c, iconExpand).Size(13, 13).TextColor(p.muted)
			})
		})

		// Borderless legend; clicking a series toggles it without visual noise.
		if showLegend && len(spec.Series) > 0 {
			ui.Row(c).FillWidth().Wrap().Gap(4).Children(func() {
				for i, s := range spec.Series {
					i, s := i, s
					off := st.legendOff != nil && st.legendOff[i]
					btn := ui.Row(c).Key("clegend:"+strconv.Itoa(i)).Height(24).Padding(0, 7).Radius(8).
						AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer).
						Label("图例：" + s.Name).OnClick(func() {
						if st.legendOff == nil {
							st.legendOff = map[int]bool{}
						}
						st.legendOff[i] = !st.legendOff[i]
						a.redraw()
					})
					bgT := ui.Transparent
					if btn.Hovered() {
						bgT = p.surfaceHov
					}
					btn.Background(btn.AnimateColor("lg-bg", bgT, rendererHoverDur(c))).Children(func() {
						dot := ui.Box(c).Size(7, 7).Radius(4).Background(colors[i%len(colors)])
						if off {
							dot.Opacity(0.28)
						}
						col := p.muted
						if off {
							col = p.faint
						}
						ui.Text(c, s.Name).FontSize(11.5).FontWeight(520).TextColor(col)
					})
				}
			})
		}

		height := float32(300)
		if expanded {
			height = 420
		}
		chartKey := "chart:" + e.key
		ui.Box(c).Key(chartKey + ":" + uiKey).FillWidth().Height(height).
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
			}).Draw(func(pt *ui.Painter, r ui.Rect) {
			st.chartW, st.chartH = r.W, r.H
			chartDraw(pt, r, spec, activeType, st, colors, p)
		})
	})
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

func chartPlotBox(r ui.Rect, t string) chartBox {
	switch t {
	case "pie":
		return chartBox{r.X + 16, r.Y + 12, r.W - 32, r.H - 24}
	case "radar":
		return chartBox{r.X + 62, r.Y + 16, r.W - 124, r.H - 38}
	case "sankey":
		return chartBox{r.X + 24, r.Y + 14, r.W - 48, r.H - 28}
	default:
		return chartBox{r.X + 58, r.Y + 16, r.W - 78, r.H - 40}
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

// chartRange returns the value domain across visible series.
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
	return lo, hi
}

func chartNiceTicks(lo, hi float64, n int) []float64 {
	if n < 2 {
		n = 2
	}
	span := hi - lo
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
	case "line":
		chartDrawXY(pt, r, spec, t, st, colors, p)
	default:
		chartDrawXY(pt, r, spec, t, st, colors, p)
	}
}

func chartGridColor(p palette) ui.Color { return p.hairline }

func chartDrawXY(pt *ui.Painter, r ui.Rect, spec *chartSpec, t string, st *rendererUIState, colors []ui.Color, p palette) {
	box := chartPlotBox(r, t)
	lo, hi := chartRange(spec, st)
	ticks := chartNiceTicks(lo, hi, 5)
	// Grid + Y tick labels.
	for _, tv := range ticks {
		y := chartY(tv, lo, hi, box)
		pt.Line(box.x, y, box.x+box.w, y, 1, chartGridColor(p))
		label := formatChartNum(tv)
		if spec.Unit != "" {
			label += spec.Unit
		}
		pt.Text(r.X+4, y-8, truncateText(label, 8), 11.5, p.faint)
	}
	// X labels: sample to avoid overlap.
	n := len(spec.Labels)
	step := 1
	if n > 10 {
		step = int(math.Ceil(float64(n) / 10))
	}
	for i, label := range spec.Labels {
		if i%step != 0 && i != n-1 {
			continue
		}
		x := chartX(i, n, box, t == "bar")
		txt := truncateText(label, 8)
		pt.Text(x-chartTextWidth(txt, 11.5)/2, box.y+box.h+10, txt, 11.5, p.faint)
	}
	// Series.
	vis := chartVisibleSeries(spec, st)
	if t == "bar" {
		groups := len(vis)
		if groups == 0 {
			return
		}
		groupW := box.w / float32(n)
		barW := groupW * 0.68 / float32(groups)
		if barW > 34 {
			barW = 34
		}
		zero := chartY(clampFloat64(0, lo, hi), lo, hi, box)
		for gi, si := range vis {
			s := spec.Series[si]
			c := colors[si%len(colors)]
			for i, v := range s.Data {
				cx := chartX(i, n, box, true) - groupW*0.68/2 + float32(gi)*barW + barW/2
				y := chartY(v, lo, hi, box)
				y0, y1 := y, zero
				if y1 < y0 {
					y0, y1 = y1, y0
				}
				if y1-y0 < 1 {
					y1 = y0 + 1
				}
				pt.Fill(ui.Rect{X: cx - barW/2 + 1, Y: y0, W: barW - 2, H: y1 - y0}, c, 5)
			}
		}
	} else {
		for _, si := range vis {
			s := spec.Series[si]
			c := colors[si%len(colors)]
			var path ui.Path
			for i, v := range s.Data {
				x := chartX(i, n, box, false)
				y := chartY(v, lo, hi, box)
				if i == 0 {
					path.MoveTo(x, y)
				} else {
					path.LineTo(x, y)
				}
			}
			pt.StrokePath(&path, 2.6, c)
			for i, v := range s.Data {
				x := chartX(i, n, box, false)
				y := chartY(v, lo, hi, box)
				pt.Fill(ui.Rect{X: x - 3.5, Y: y - 3.5, W: 7, H: 7}, c, 3.5)
			}
		}
	}
	// Crosshair on hover.
	if st.hoverValid && st.hoverIndex >= 0 && st.hoverIndex < n {
		hiIdx := st.hoverIndex
		x := chartX(hiIdx, n, box, t == "bar")
		pt.Line(x, box.y, x, box.y+box.h, 1, p.accent.Alpha(0.55))
		drawChartTooltip(pt, r, x, box.y+8, spec, hiIdx, vis, colors, p)
	}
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

func truncateText(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

func drawChartTooltip(pt *ui.Painter, r ui.Rect, anchorX, y float32, spec *chartSpec, idx int, vis []int, colors []ui.Color, p palette) {
	lines := []string{}
	if idx >= 0 && idx < len(spec.Labels) {
		lines = append(lines, spec.Labels[idx])
	}
	for _, si := range vis {
		if idx < 0 || idx >= len(spec.Series[si].Data) {
			continue
		}
		lines = append(lines, spec.Series[si].Name+"  "+formatChartNum(spec.Series[si].Data[idx])+spec.Unit)
	}
	if len(lines) == 0 {
		return
	}
	w := float32(40)
	for _, l := range lines {
		if lw := chartTextWidth(l, 12) + 18; lw > w {
			w = lw
		}
	}
	h := float32(len(lines))*18 + 12
	tx := anchorX + 12
	if tx+w > r.X+r.W-4 {
		tx = anchorX - w - 12
	}
	if tx < r.X+4 {
		tx = r.X + 4
	}
	ty := y
	if ty+h > r.Y+r.H-4 {
		ty = r.Y + r.H - h - 4
	}
	pt.Fill(ui.Rect{X: tx, Y: ty, W: w, H: h}, p.surface, 8)
	pt.Stroke(ui.Rect{X: tx, Y: ty, W: w, H: h}, p.borderStrong, 8, 1)
	for i, l := range lines {
		pt.Text(tx+9, ty+6+float32(i)*18, l, 12, p.text)
	}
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
	if total <= 0 {
		pt.Text(r.X+r.W/2-36, r.Y+r.H/2, "数值需大于 0", 12, p.faint)
		return
	}
	cx, cy := r.X+r.W*0.38, r.Y+r.H/2
	radius := float32(math.Min(float64(r.H)*0.4, float64(r.W)*0.26))
	if radius < 10 {
		radius = 10
	}
	start := -math.Pi / 2
	for i, v := range data {
		if v <= 0 {
			continue
		}
		sweep := v / total * 2 * math.Pi
		var path ui.Path
		path.MoveTo(cx, cy)
		steps := int(math.Ceil(sweep / 0.12))
		if steps < 2 {
			steps = 2
		}
		for k := 0; k <= steps; k++ {
			a := start + sweep*float64(k)/float64(steps)
			path.LineTo(cx+float32(math.Cos(a))*radius, cy+float32(math.Sin(a))*radius)
		}
		path.Close()
		c := colors[i%len(colors)]
		pt.FillPath(&path, c)
		start += sweep
	}
	// legend at right
	lx := r.X + r.W*0.68
	ly := r.Y + 18
	for i, label := range spec.Labels {
		c := colors[i%len(colors)]
		pt.Fill(ui.Rect{X: lx, Y: ly + 2, W: 9, H: 9}, c, 4.5)
		val := ""
		if i < len(data) {
			val = "  " + formatChartNum(data[i])
		}
		pt.Text(lx+14, ly, truncateText(label, 12)+val, 12, p.muted)
		ly += 21
		if ly > r.Y+r.H-12 {
			break
		}
	}
	if st.hoverValid && st.hoverIndex >= 0 && st.hoverIndex < len(data) {
		s := spec.Labels[st.hoverIndex] + "  " + formatChartNum(data[st.hoverIndex]) + spec.Unit
		// compute pct
		pct := data[st.hoverIndex] / total * 100
		s += fmt.Sprintf("  (%.1f%%)", pct)
		drawChartTooltip(pt, r, cx+radius*0.4, cy-radius, &chartSpec{Labels: []string{s}}, 0, nil, colors, p)
	}
}

func chartDrawRadar(pt *ui.Painter, r ui.Rect, spec *chartSpec, st *rendererUIState, colors []ui.Color, p palette) {
	box := chartPlotBox(r, "radar")
	cx, cy := box.x+box.w/2, box.y+box.h/2
	radius := float32(math.Min(float64(box.w), float64(box.h))) / 2 * 0.82
	n := len(spec.Labels)
	if n < 3 {
		pt.Text(r.X+r.W/2-54, r.Y+r.H/2, "雷达图至少需要 3 个类别", 12, p.faint)
		return
	}
	lo, hi := chartRange(spec, st)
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
		path.Close()
		pt.StrokePath(&path, 1, chartGridColor(p))
	}
	for i, label := range spec.Labels {
		a := -math.Pi/2 + float64(i)*2*math.Pi/float64(n)
		x, y := cx+float32(math.Cos(a))*radius, cy+float32(math.Sin(a))*radius
		pt.Line(cx, cy, x, y, 1, chartGridColor(p))
		txt := truncateText(label, 8)
		tx := cx + float32(math.Cos(a))*(radius+18) - chartTextWidth(txt, 11.5)/2
		ty := cy + float32(math.Sin(a))*(radius+14) - 7
		pt.Text(tx, ty, txt, 11.5, p.faint)
	}
	for _, si := range chartVisibleSeries(spec, st) {
		s := spec.Series[si]
		var path ui.Path
		for i := 0; i < n; i++ {
			a := -math.Pi/2 + float64(i)*2*math.Pi/float64(n)
			frac := (s.Data[i] - lo) / (hi - lo)
			if frac < 0 {
				frac = 0
			}
			if frac > 1 {
				frac = 1
			}
			rr := radius * float32(frac)
			x, y := cx+float32(math.Cos(a))*rr, cy+float32(math.Sin(a))*rr
			if i == 0 {
				path.MoveTo(x, y)
			} else {
				path.LineTo(x, y)
			}
		}
		path.Close()
		c := colors[si%len(colors)]
		pt.FillPath(&path, c.Alpha(0.16))
		pt.StrokePath(&path, 2, c)
	}
	if st.hoverValid && st.hoverIndex >= 0 && st.hoverIndex < n {
		a := -math.Pi/2 + float64(st.hoverIndex)*2*math.Pi/float64(n)
		x, y := cx+float32(math.Cos(a))*radius, cy+float32(math.Sin(a))*radius
		pt.Line(cx, cy, x, y, 1.5, p.accent.Alpha(0.7))
		drawChartTooltip(pt, r, x, cy-radius, spec, st.hoverIndex, chartVisibleSeries(spec, st), colors, p)
	}
}

func chartSankeyLayout(spec *chartSpec, box chartBox) (nodes []string, nx, ny, nw, nh []float32, values []float64) {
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
	values = append([]float64{}, outSum...)
	total := 0.0
	for _, v := range outSum {
		if v > total {
			total = v
		}
	}
	// Simple 3-column layered layout by topological depth.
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
	for i := range nodes {
		d := depth[i]
		if d >= cols {
			d = cols - 1
		}
		nx[i] = box.x + float32(d)*box.w/float32(cols)
		nw[i] = 12
		if d == 0 {
			nw[i] = 10
		}
		countByCol[d]++
	}
	posByCol := make([]int, cols)
	for i := range nodes {
		d := depth[i]
		if d >= cols {
			d = cols - 1
		}
		if total > 0 {
			nh[i] = float32(outSum[i]+inSum[i]) / float32(2*total) * (box.h - 24)
		}
		if nh[i] < 18 {
			nh[i] = 18
		}
		step := box.h / float32(maxInt(countByCol[d], 1))
		ny[i] = box.y + float32(posByCol[d])*step + (step-nh[i])/2
		if ny[i] < box.y {
			ny[i] = box.y
		}
		posByCol[d]++
	}
	return
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func chartDrawSankey(pt *ui.Painter, r ui.Rect, spec *chartSpec, st *rendererUIState, colors []ui.Color, p palette) {
	box := chartPlotBox(r, "sankey")
	nodes, nx, ny, nw, nh, _ := chartSankeyLayout(spec, box)
	idx := map[string]int{}
	for i, n := range nodes {
		idx[n] = i
	}
	linkHits := make([]chartHit, len(spec.Links))
	outCursor := make([]float32, len(nodes))
	inCursor := make([]float32, len(nodes))
	totalOut, totalIn := make([]float64, len(nodes)), make([]float64, len(nodes))
	for _, l := range spec.Links {
		totalOut[idx[l.Source]] += l.Value
		totalIn[idx[l.Target]] += l.Value
	}
	// Count layout height by total node height, distribute proportionally.
	for _, l := range spec.Links {
		s, d := idx[l.Source], idx[l.Target]
		h := float32(0)
		if totalOut[s] > 0 {
			h = float32(l.Value/totalOut[s]) * nh[s]
		}
		y0 := ny[s] + outCursor[s] + h/2
		outCursor[s] += h
		inH := float32(0)
		if totalIn[d] > 0 {
			inH = float32(l.Value/totalIn[d]) * nh[d]
		}
		y1 := ny[d] + inCursor[d] + inH/2
		inCursor[d] += inH
		x0, x1 := nx[s]+nw[s], nx[d]
		mid := (x0 + x1) / 2
		var path ui.Path
		path.MoveTo(x0, y0)
		path.CubeTo(mid, y0, mid, y1, x1, y1)
		c := colors[s%len(colors)]
		width := h
		if width < 1.5 {
			width = 1.5
		}
		alpha := float32(0.28)
		if st.hoverValid && st.hoverIndex == linkHits[0].Index && st.hoverIndex < len(spec.Links) {
			alpha = 0.6
		}
		pt.StrokePath(&path, width, c.Alpha(alpha))
		linkHits[0].Valid = true
	}
	// Recompute link hit vertical bands (simplified by y containment).
	cursor := make([]float32, len(nodes))
	for li, l := range spec.Links {
		s, d := idx[l.Source], idx[l.Target]
		h := float32(0)
		if totalOut[s] > 0 {
			h = float32(l.Value/totalOut[s]) * nh[s]
		}
		y0 := ny[s] + cursor[s]
		cursor[s] += h
		linkHits[li] = chartHit{Index: li, X: nx[d], Y: y0 + h/2, Valid: true}
	}
	if st.hoverValid && st.hoverIndex >= 0 && st.hoverIndex < len(spec.Links) {
		l := spec.Links[st.hoverIndex]
		label := l.Source + " → " + l.Target + "  " + formatChartNum(l.Value)
		drawChartTooltip(pt, r, st.hoverX, st.hoverY-24, &chartSpec{Labels: []string{label}}, 0, nil, colors, p)
	}
	for i, n := range nodes {
		c := colors[i%len(colors)]
		pt.Fill(ui.Rect{X: nx[i], Y: ny[i], W: nw[i], H: nh[i]}, c, 3)
		txt := truncateText(n, 8)
		tw := chartTextWidth(txt, 11.5)
		if nx[i]+nw[i]+tw+10 < r.X+r.W {
			pt.Text(nx[i]+nw[i]+6, ny[i]+nh[i]/2-7, txt, 11.5, p.muted)
		} else {
			pt.Text(nx[i]-tw-6, ny[i]+nh[i]/2-7, txt, 11.5, p.muted)
		}
	}
}

func chartHitTest(spec *chartSpec, t string, st *rendererUIState, w, h float32, x, y float32) chartHit {
	r := ui.Rect{X: 0, Y: 0, W: w, H: h}
	switch t {
	case "pie":
		cx, cy := r.X+r.W*0.38, r.Y+r.H/2
		radius := float32(math.Min(float64(r.H)*0.4, float64(r.W)*0.26))
		dx, dy := x-cx, y-cy
		if dx*dx+dy*dy > radius*radius || radius <= 0 {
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
		// Pick the link with the closest y midpoint; only while inside plot.
		if x < box.x || x > box.x+box.w || y < box.y || y > box.y+box.h {
			return chartHit{Index: -1}
		}
		_, _, _, _, _, _ = chartSankeyLayout(spec, box)
		idxMap := map[string]int{}
		for i, n := range spec.Nodes {
			idxMap[n] = i
		}
		_ = idxMap
		// Approximate: distribute link bands vertically by source node order.
		// Compute same cursor heights as the draw path for a stable hover.
		_, nx, ny, _, nh, _ := chartSankeyLayout(spec, box)
		_ = nx
		_ = ny
		_ = nh
		// Choose by nearest link midpoint stored after last draw isn't safe;
		// approximate using edges evenly.
		best := -1
		bestD := float32(1e9)
		for li, l := range spec.Links {
			s := idxMap[l.Source]
			band := (box.h / float32(len(spec.Links)+1)) * float32(li+1)
			d := abs32(y - (box.y + band))
			if d < bestD {
				bestD = d
				best = li
			}
			_ = s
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

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
