package appui

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// activityBobFrames gently sways a writing/reasoning glyph so the indicator
// feels alive even between token bursts.
var activityBobFrames = []ui.Keyframe{
	{At: 0, Value: 0},
	{At: 280 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
	{At: 560 * time.Millisecond, Value: 0, Ease: ui.EaseInOut},
}

// actTintNow returns the current interpolated ring tint between the previous
// phase's colour and the new one.
func (a *App) actTintNow(now time.Time) ui.Color {
	k := clamp01(float32(now.Sub(a.actTintAt).Seconds()) / 0.32)
	k = k * k * (3 - 2*k)
	return a.actTintFrom.Mix(a.actTintTo, k)
}

// sessionActivity renders what a live session turn is doing right now as one
// compact orb pinned to the session row: a brushed-metal comet ring tinted
// to the task (accent while thinking/writing, the language's own colour
// while writing code), orbiting particles and sparkle glints around it, and
// a centre glyph that stays a pencil for thinking/writing and morphs into the
// language label for code. It stays visible whether or not that chat is on
// screen, and follows the active theme's palette.
func (a *App) sessionActivity(c *ui.Context, p palette, kind, lang string) ui.Element {
	if kind == "" {
		kind = "writing"
	}
	tip := T("正在撰写回答")
	tint := p.accent
	switch kind {
	case "thinking":
		tip = T("正在思考")
	case "code":
		_, col := langBadgeStyle(lang, p.dark)
		tint = col
		if name := langDisplayName(lang); name != "" {
			tip = T("正在编写 ") + name + T(" 代码")
		} else {
			tip = T("正在编写代码")
		}
	}
	// Ease the ring colour from the previous phase to the new one so the
	// orb never flashes when a turn moves from thinking to writing to code.
	now := time.Now()
	if !a.actTintSet || a.actTintTo != tint {
		if a.actTintSet && now.Sub(a.actTintAt) < 600*time.Millisecond {
			a.actTintFrom = a.actTintNow(now)
		} else {
			a.actTintFrom = tint
		}
		a.actTintTo = tint
		a.actTintAt = now
		a.actTintSet = true
	}
	tintFrom, tintTo, tintAt := a.actTintFrom, a.actTintTo, a.actTintAt
	code := kind == "code"
	reduce := rendererReduceMotion(c)

	badge := ui.Box(c).Key("act-badge").Size(22, 22).Shrink(0).Center().
		Label(tip).Tooltip(tip)
	badge.Draw(func(pt *ui.Painter, r ui.Rect) {
		now := time.Now()
		k := clamp01(float32(now.Sub(tintAt).Seconds()) / 0.32)
		k = k * k * (3 - 2*k)
		col := tintFrom.Mix(tintTo, k)
		secs := 0.65
		if !reduce {
			secs = float64(now.UnixNano()%int64(24*time.Hour)) / float64(time.Second)
		}
		drawActivityOrb(pt, r, col, code, secs)
		if !reduce {
			pt.AnimationFrame()
		}
	})
	badge.Children(func() {
		glyphKey := "writing"
		switch kind {
		case "thinking":
			glyphKey = "thinking"
		case "code":
			glyphKey = "code:" + lang
		}
		// The centre detail cross-morphs between phases: the old glyph
		// shrinks out while the new one pops in on top of the ring.
		wrap := ui.Box(c).Key("act-glyph:"+glyphKey).Size(22, 22).Center().
			Transition(ui.ElementTransition{
				Animation: &motionPageOut,
				Enter:     &ui.Motion{Scale: 0.55, Opacity: 0},
				Exit:      &ui.Motion{Scale: 0.55, Opacity: 0},
			})
		wrap.Children(func() {
			switch kind {
			case "code":
				label, lcol := langBadgeStyle(lang, p.dark)
				fs := float32(7.8)
				switch n := len([]rune(label)); {
				case n >= 4:
					fs = 5.6
				case n == 3:
					fs = 6.4
				case n == 1:
					fs = 8.8
				}
				ui.Text(c, label).FontSize(fs).FontWeight(760).LineHeight(1).
					TextColor(lcol).MaxLines(1)
			default:
				// Thinking and writing share the pencil glyph: the earlier
				// sparkle read as decoration rather than "working on it".
				ic := appIcon(c, iconPencil, 11, tint)
				v := ic.Keyframes("act-bob", activityBobFrames, ui.KeyframeOptions{Repeat: ui.RepeatForever})
				ic.Rotate((v - 0.5) * 20)
			}
		})
	})
	return badge
}

// strokeArc strokes a circular arc between two clock angles (degrees, 0 at
// 3 o'clock, increasing clockwise) with round caps.
func strokeArc(pt *ui.Painter, cx, cy, rad, a0, a1, width float32, col ui.Color) {
	for a0 < 0 {
		a0 += 360
		a1 += 360
	}
	for a0 >= 360 {
		a0 -= 360
		a1 -= 360
	}
	if a1-a0 < 0.15 {
		return
	}
	stroke := func(u0, u1 float32) {
		if u1-u0 < 0.001 {
			return
		}
		path := new(ui.Path)
		path.Circle(cx, cy, rad)
		path.Trim(u0, u1)
		pt.StrokePath(path, width, col)
	}
	if a1 <= 360 {
		stroke(a0/360, a1/360)
		return
	}
	stroke(a0/360, 1)
	stroke(0, (a1-360)/360)
}

// drawActivityOrb paints the animated orb: a soft breathing halo, a quiet
// track ring, a rotating comet tail built from tapered arc segments, and
// orbiting particles (plus tiny four-point glints while writing code).
func drawActivityOrb(pt *ui.Painter, r ui.Rect, tint ui.Color, code bool, secs float64) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	const rad = float32(7.5)
	twoPi := 2 * math.Pi

	// Breathing halo.
	pulse := float32(0.5 + 0.5*math.Sin(secs*twoPi/1.8))
	pt.FillPath(new(ui.Path).Circle(cx, cy, 10.3), tint.Alpha(0.04+0.055*pulse))

	// Track ring.
	pt.StrokePath(new(ui.Path).Circle(cx, cy, rad), 1.25, tint.Alpha(0.15))

	// Comet arc: the head travels with the rotation while the arc also
	// lengthens and shortens a little, and its tail fades toward the back.
	turns := secs / 1.15
	pos := turns - math.Floor(turns)
	head := float32(pos*360) - 90
	span := float32(122 + 48*math.Sin(secs*twoPi/2.1))
	const segs = 10
	prev := head - span
	for i := 1; i <= segs; i++ {
		f := float32(i) / segs
		cur := head - span + span*f
		al := 0.05 + 0.93*float32(math.Pow(float64(f), 2.3))
		w := 1.05 + 0.9*f
		strokeArc(pt, cx, cy, rad, prev, cur, w, tint.Alpha(al))
		prev = cur
	}

	// Orbiting particles: a couple for prose/reasoning, a livelier dust for
	// language badges so the ring feels busy around the icon.
	n := 2
	if code {
		n = 4
	}
	for i := 0; i < n; i++ {
		fi := float64(i)
		dir := 1.0
		if i%2 == 1 {
			dir = -1
		}
		ang := secs*(1.4+0.4*fi)*dir + fi*2.15
		rr := float32(9.2 + 1.1*math.Sin(secs*1.9+fi*1.7))
		x := cx + rr*float32(math.Cos(ang))
		y := cy + rr*float32(math.Sin(ang))
		sz := float32(0.95 + 0.6*(0.5+0.5*math.Sin(secs*3.1+fi*2.3)))
		if code && i == 0 {
			sz += 0.35
		}
		al := float32(0.3 + 0.62*(0.5+0.5*math.Sin(secs*2.6+fi*1.9)))
		pt.FillPath(new(ui.Path).Circle(x, y, sz), tint.Alpha(al))
	}

	// Tiny glints for code badges.
	if code {
		for i := 0; i < 2; i++ {
			fi := float64(i)
			ang := -secs*1.15 + fi*math.Pi + 0.7
			rr := float32(9.4 + 0.9*math.Sin(secs*1.6+fi*2.1))
			x := cx + rr*float32(math.Cos(ang))
			y := cy + rr*float32(math.Sin(ang))
			s := float32(1.5 + 0.75*math.Sin(secs*2.4+fi*1.3))
			al := float32(0.4 + 0.5*(0.5+0.5*math.Sin(secs*2.8+fi)))
			spark := new(ui.Path)
			spark.MoveTo(x, y-s).LineTo(x+s*0.3, y-s*0.3).LineTo(x+s, y).
				LineTo(x+s*0.3, y+s*0.3).LineTo(x, y+s).LineTo(x-s*0.3, y+s*0.3).
				LineTo(x-s, y).LineTo(x-s*0.3, y-s*0.3).Close()
			pt.FillPath(spark, tint.Alpha(al))
		}
	}
}

// langChip is a compact language badge (Py, <>, JS, Go, SQL...) tinted with a
// per-language accent that remains readable on every theme.
func langChip(c *ui.Context, p palette, size float32, lang string) ui.Element {
	label, col := langBadgeStyle(lang, p.dark)
	chip := ui.Box(c).Size(size, size).Radius(size*0.28).Center().
		Background(col.Alpha(0.16)).Border(1, col.Alpha(0.45))
	chip.Children(func() {
		fs := size * 0.46
		if len([]rune(label)) >= 3 {
			fs = size * 0.32
		}
		ui.Text(c, label).FontSize(fs).FontWeight(720).LineHeight(1).
			TextColor(col).MaxLines(1)
	})
	return chip
}

// langBadgeStyle returns the badge text and color for a canonical language
// key. Dark themes get brighter tints; light/paper themes get deeper ones.
func langBadgeStyle(lang string, dark bool) (string, ui.Color) {
	type pair struct {
		label       string
		light, dark string
	}
	table := map[string]pair{
		"python":   {"Py", "#2F6FB0", "#7CC4FF"},
		"html":     {"<>", "#C2521F", "#FFA07A"},
		"xml":      {"XML", "#7A5C2E", "#D8BE94"},
		"js":       {"JS", "#9A7410", "#F2D16B"},
		"ts":       {"TS", "#2E74B5", "#8CC0F5"},
		"css":      {"CSS", "#3B7EC0", "#8EC1F2"},
		"go":       {"Go", "#00897B", "#5FD6C9"},
		"rust":     {"Rs", "#B2542B", "#F2A07B"},
		"java":     {"Ja", "#A85A1E", "#F0B27A"},
		"kotlin":   {"Kt", "#6D45D6", "#B9A4FF"},
		"c":        {"C", "#46648A", "#A8C4E0"},
		"cpp":      {"C++", "#00599C", "#6FB3E8"},
		"csharp":   {"C#", "#68217A", "#C69BE0"},
		"swift":    {"Sw", "#C24C00", "#FFA766"},
		"ruby":     {"Rb", "#A33B3B", "#F0A0A0"},
		"php":      {"PHP", "#6C5B8E", "#C3B2E8"},
		"bash":     {"$", "#2E7D32", "#8BD48F"},
		"sql":      {"SQL", "#33698A", "#9CC8E3"},
		"json":     {"{}", "#8A6D1F", "#E8CE86"},
		"yaml":     {"YML", "#7A5C2E", "#D8BE94"},
		"markdown": {"MD", "#4B5563", "#B8C0CC"},
		"config":   {"CFG", "#5B6470", "#B4BECA"},
		"diff":     {"+-", "#3B7A3B", "#8FD48F"},
		"dart":     {"Dt", "#0F7E8C", "#6FD3DE"},
		"lua":      {"Lua", "#394E8A", "#9FB6F0"},
		"r":        {"R", "#3A6EA5", "#93C0F0"},
	}
	pr, ok := table[lang]
	if !ok {
		pr = pair{"</>", "#5B6470", "#B4BECA"}
	}
	if dark {
		return pr.label, ui.Hex(pr.dark)
	}
	return pr.label, ui.Hex(pr.light)
}

// langDisplayName maps a canonical language key to its display name used in
// the activity tooltip and accessibility label.
func langDisplayName(lang string) string {
	switch lang {
	case "python":
		return "Python"
	case "html":
		return "HTML"
	case "xml":
		return "XML"
	case "js":
		return "JavaScript"
	case "ts":
		return "TypeScript"
	case "css":
		return "CSS"
	case "go":
		return "Go"
	case "rust":
		return "Rust"
	case "java":
		return "Java"
	case "kotlin":
		return "Kotlin"
	case "c":
		return "C"
	case "cpp":
		return "C++"
	case "csharp":
		return "C#"
	case "swift":
		return "Swift"
	case "ruby":
		return "Ruby"
	case "php":
		return "PHP"
	case "bash":
		return "Shell"
	case "sql":
		return "SQL"
	case "json":
		return "JSON"
	case "yaml":
		return "YAML"
	case "markdown":
		return "Markdown"
	case "config":
		return "Config"
	case "diff":
		return "Diff"
	case "dart":
		return "Dart"
	case "lua":
		return "Lua"
	case "r":
		return "R"
	case "", "code":
		return ""
	default:
		return strings.ToUpper(lang[:1]) + lang[1:]
	}
}
