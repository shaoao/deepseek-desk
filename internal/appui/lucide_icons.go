package appui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// Icons are Lucide glyphs with the hover motions ported from
// https://lucide-animated.com (MIT). Geometry lives in lucide_icons_data.go;
// the renderer below paints the static glyph through Mygo's cached SVG mask
// and switches to a small vector replay while a hover motion is running.

type iconLayerData struct {
	D string
}

type iconPathCmd struct {
	op  byte
	pts [3][2]float32
}

type iconLayer struct {
	d        string
	cmds     []iconPathCmd
	fill     bool // fill with the current color (in addition to the stroke)
	fillOnly bool // fill only, no stroke
	fillable bool // may gain a fill while a hover motion asks for it
}

type iconAnimKind uint8

const (
	animNone iconAnimKind = iota
	animSpin180
	animPlus
	animCopy
	animDownload
	animCheck
	animX
	animArrowUp
	animArrowDown
	animChevronX
	animChevronY
	animArrowUR
	animSearch
	animSquarePen
	animPanelLeft
	animPanelRight
	animClock
	animRefresh
	animRotateCCW
	animFileText
	animSparkles
	animMessage
	animPlay
	animBookmark
	animTerminal
	animMaximize
	animAttach
	animUser
	animLogin
	animSliders
	animVolume
	animKeyboard
	animPin
	animStar
	animThumbUp
	animThumbDown
	animTrash
	animPencil
	animForward
	animExternalLink
	animDatabase
	animGlobe
	animInfo
	animAlert
	animEllipsis
	animListChecks
	animMini
	animZoom
	animStop
	animMinus
	animCode
)

type iconAnimSpec struct {
	dur time.Duration
}

var iconAnimSpecs = map[iconAnimKind]iconAnimSpec{
	animNone:         {},
	animSpin180:      {420 * time.Millisecond},
	animPlus:         {380 * time.Millisecond},
	animCopy:         {420 * time.Millisecond},
	animDownload:     {520 * time.Millisecond},
	animCheck:        {420 * time.Millisecond},
	animX:            {620 * time.Millisecond},
	animArrowUp:      {400 * time.Millisecond},
	animArrowDown:    {400 * time.Millisecond},
	animChevronX:     {500 * time.Millisecond},
	animChevronY:     {500 * time.Millisecond},
	animArrowUR:      {500 * time.Millisecond},
	animSearch:       {1000 * time.Millisecond},
	animSquarePen:    {520 * time.Millisecond},
	animPanelLeft:    {500 * time.Millisecond},
	animPanelRight:   {500 * time.Millisecond},
	animClock:        {620 * time.Millisecond},
	animRefresh:      {480 * time.Millisecond},
	animRotateCCW:    {480 * time.Millisecond},
	animFileText:     {1500 * time.Millisecond},
	animSparkles:     {1000 * time.Millisecond},
	animMessage:      {520 * time.Millisecond},
	animPlay:         {500 * time.Millisecond},
	animBookmark:     {600 * time.Millisecond},
	animTerminal:     {900 * time.Millisecond},
	animMaximize:     {440 * time.Millisecond},
	animAttach:       {500 * time.Millisecond},
	animUser:         {600 * time.Millisecond},
	animLogin:        {400 * time.Millisecond},
	animSliders:      {500 * time.Millisecond},
	animVolume:       {1000 * time.Millisecond},
	animKeyboard:     {1500 * time.Millisecond},
	animPin:          {540 * time.Millisecond},
	animStar:         {520 * time.Millisecond},
	animThumbUp:      {460 * time.Millisecond},
	animThumbDown:    {460 * time.Millisecond},
	animTrash:        {480 * time.Millisecond},
	animPencil:       {520 * time.Millisecond},
	animForward:      {420 * time.Millisecond},
	animExternalLink: {500 * time.Millisecond},
	animDatabase:     {520 * time.Millisecond},
	animGlobe:        {560 * time.Millisecond},
	animInfo:         {420 * time.Millisecond},
	animAlert:        {500 * time.Millisecond},
	animEllipsis:     {680 * time.Millisecond},
	animListChecks:   {560 * time.Millisecond},
	animMini:         {460 * time.Millisecond},
	animZoom:         {460 * time.Millisecond},
	animStop:         {400 * time.Millisecond},
	animMinus:        {420 * time.Millisecond},
	animCode:         {460 * time.Millisecond},
}

type iconDef struct {
	name   string
	layers []iconLayer
	svg    *ui.SVG
	anim   iconAnimKind
	dur    time.Duration
}

func newIconDef(name string, anim iconAnimKind, fill, fillOnly bool) *iconDef {
	data, ok := lucideIconGeometry[name]
	if !ok || len(data) == 0 {
		panic("missing lucide icon geometry: " + name)
	}
	def := &iconDef{name: name, anim: anim}
	if spec, ok := iconAnimSpecs[anim]; ok {
		def.dur = spec.dur
	}
	var svg strings.Builder
	svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">`)
	for _, layer := range data {
		cmds := parseIconPath(layer.D)
		if len(cmds) == 0 {
			continue
		}
		l := iconLayer{d: layer.D, cmds: cmds, fill: fill, fillOnly: fillOnly}
		def.layers = append(def.layers, l)
		switch {
		case fillOnly:
			fmt.Fprintf(&svg, `<path d="%s" fill="currentColor" stroke="none"/>`, layer.D)
		case fill:
			fmt.Fprintf(&svg, `<path d="%s" fill="currentColor"/>`, layer.D)
		default:
			fmt.Fprintf(&svg, `<path d="%s"/>`, layer.D)
		}
	}
	svg.WriteString(`</svg>`)
	def.svg = ui.MustParseSVG([]byte(svg.String()))
	return def
}

func parseIconPath(d string) []iconPathCmd {
	var cmds []iconPathCmd
	i, n := 0, len(d)
	skip := func() {
		for i < n && (d[i] == ' ' || d[i] == ',' || d[i] == '\t' || d[i] == '\n' || d[i] == '\r') {
			i++
		}
	}
	readNum := func() (float32, bool) {
		skip()
		if i >= n {
			return 0, false
		}
		start := i
		if d[i] == '-' || d[i] == '+' {
			i++
		}
		for i < n && ((d[i] >= '0' && d[i] <= '9') || d[i] == '.') {
			i++
		}
		if start == i {
			return 0, false
		}
		v, err := strconv.ParseFloat(d[start:i], 32)
		if err != nil {
			return 0, false
		}
		return float32(v), true
	}
	var curX, curY, startX, startY float32
	var cmd byte
	for {
		skip()
		if i >= n {
			break
		}
		if (d[i] >= 'A' && d[i] <= 'Z') || (d[i] >= 'a' && d[i] <= 'z') {
			cmd = d[i]
			i++
			if cmd == 'Z' || cmd == 'z' {
				cmds = append(cmds, iconPathCmd{op: 'Z'})
				curX, curY = startX, startY
				cmd = 0
				continue
			}
		}
		switch cmd {
		case 'M':
			x, ok := readNum()
			y, ok2 := readNum()
			if !ok || !ok2 {
				i = n
				break
			}
			curX, curY, startX, startY = x, y, x, y
			cmds = append(cmds, iconPathCmd{op: 'M', pts: [3][2]float32{{x, y}}})
			cmd = 'L' // subsequent pairs are lineto
		case 'L':
			x, ok := readNum()
			y, ok2 := readNum()
			if !ok || !ok2 {
				i = n
				cmd = 0
				break
			}
			curX, curY = x, y
			cmds = append(cmds, iconPathCmd{op: 'L', pts: [3][2]float32{{x, y}}})
		case 'H':
			x, ok := readNum()
			if !ok {
				i = n
				cmd = 0
				break
			}
			curX = x
			cmds = append(cmds, iconPathCmd{op: 'L', pts: [3][2]float32{{x, curY}}})
		case 'V':
			y, ok := readNum()
			if !ok {
				i = n
				cmd = 0
				break
			}
			curY = y
			cmds = append(cmds, iconPathCmd{op: 'L', pts: [3][2]float32{{curX, y}}})
		case 'C':
			x1, ok1 := readNum()
			y1, ok2 := readNum()
			x2, ok3 := readNum()
			y2, ok4 := readNum()
			x, ok5 := readNum()
			y, ok6 := readNum()
			if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6) {
				i = n
				cmd = 0
				break
			}
			curX, curY = x, y
			cmds = append(cmds, iconPathCmd{op: 'C', pts: [3][2]float32{{x1, y1}, {x2, y2}, {x, y}}})
		case 'Q':
			x1, ok1 := readNum()
			y1, ok2 := readNum()
			x, ok3 := readNum()
			y, ok4 := readNum()
			if !(ok1 && ok2 && ok3 && ok4) {
				i = n
				cmd = 0
				break
			}
			curX, curY = x, y
			cmds = append(cmds, iconPathCmd{op: 'Q', pts: [3][2]float32{{x1, y1}, {x, y}}})
		default:
			// A repeated number without a leading command is invalid here;
			// skip one byte so parsing always makes progress.
			i++
		}
	}
	return cmds
}

// iconPose is one layer's animated placement, in the 24-unit icon space.
type iconPose struct {
	dx, dy, rot float32
	sx, sy      float32
	opacity     float32
	fill        float32 // extra fill alpha for a fillable layer
	trim        bool
	t0, t1      float32
	pivotX      float32
	pivotY      float32
	firstDX     float32
	firstDY     float32
	lastDX      float32
	lastDY      float32
}

func newIconPoses(n int) []iconPose {
	ps := make([]iconPose, n)
	for i := range ps {
		ps[i] = iconPose{sx: 1, sy: 1, opacity: 1, t1: 1, pivotX: 12, pivotY: 12}
	}
	return ps
}

type iconFxState struct {
	name       string
	hovered    bool // read while building; Draw callbacks may replay after the handle expires
	in         bool
	done       bool
	t          float32
	started    time.Time
	leaving    bool
	leaveStart time.Time
	leaveFrom  float32
}

const (
	iconFrameStep = 8 * time.Millisecond
	iconLeaveDur  = 170 * time.Millisecond
)

// appIcon draws an animated Lucide icon. Every hover plays its motion once;
// when the motion has finished the icon rests, and when the pointer leaves a
// displaced pose glides back to rest without replaying the motion.
func appIcon(c *ui.Context, def *iconDef, size float32, color ui.Color) ui.Element {
	box := ui.Box(c).Size(size, size)
	if def == nil || def.svg == nil {
		return box
	}
	// The icon stays this size in the layout, while an absolute hit box a
	// few points larger lets a hover anywhere on its button start the
	// animation instead of requiring the pointer to sit on the glyph.
	pad := float32(6)
	if size < 12 {
		pad = 5
	}
	box.Children(func() {
		hit := ui.Box(c).Absolute().Left(-pad).Top(-pad).Size(size+2*pad, size+2*pad)
		st := ui.Local(hit, "lucide-fx", func() iconFxState { return iconFxState{} })
		reduce := rendererReduceMotion(c)
		// Read hover while the element is alive: a Draw callback may be
		// replayed in a later paint pass, when the element handle it captured
		// has expired. Reading it here also registers the hover dependency so
		// entering/leaving rebuilds the view and starts/stops the motion.
		st.hovered = hit.Hovered()
		hit.Draw(func(pt *ui.Painter, r ui.Rect) {
			ir := ui.Rect{X: r.X + (r.W-size)/2, Y: r.Y + (r.H-size)/2, W: size, H: size}
			if reduce || def.anim == animNone || def.dur <= 0 {
				pt.Icon(def.svg, ir, color)
				return
			}
			hovered := st.hovered
			if st.name != def.name {
				*st = iconFxState{name: def.name, hovered: hovered}
			}
			now := pt.Now()
			if hovered {
				st.leaving = false
				if !st.in {
					st.in = true
					st.done = false
					st.t = 0
					st.started = now
				}
				if st.done {
					if st.t <= 0 {
						pt.Icon(def.svg, ir, color)
						return
					}
					drawIconFrame(pt, ir, def, color, st.t)
					return
				}
				p := float32(now.Sub(st.started)) / float32(def.dur)
				if p >= 1 {
					st.done = true
					if iconPoseAtRest(def, 1) {
						st.t = 0
						pt.Icon(def.svg, ir, color)
						return
					}
					st.t = 1
					drawIconFrame(pt, ir, def, color, 1)
					return
				}
				if p < 0 {
					p = 0
				}
				st.t = p
				pt.After(iconFrameStep)
				drawIconFrame(pt, ir, def, color, st.t)
				return
			}
			if st.in {
				st.in = false
				st.done = false
				if st.t <= 0 || iconPoseAtRest(def, st.t) {
					st.t = 0
					st.leaving = false
				} else {
					st.leaving = true
					st.leaveStart = now
					st.leaveFrom = st.t
				}
			}
			if st.leaving {
				p := float32(now.Sub(st.leaveStart)) / float32(iconLeaveDur)
				if p >= 1 {
					st.t = 0
					st.leaving = false
					pt.Icon(def.svg, ir, color)
					return
				}
				if p < 0 {
					p = 0
				}
				pt.After(iconFrameStep)
				drawIconBlendFrame(pt, ir, def, color, st.leaveFrom, p)
				return
			}
			st.t = 0
			pt.Icon(def.svg, ir, color)
		})
	})
	return box
}

func iconPoseAtRest(def *iconDef, t float32) bool {
	if t <= 0 {
		return true
	}
	ps := newIconPoses(len(def.layers))
	def.computePoses(t, ps)
	rest := newIconPoses(len(def.layers))
	for i := range ps {
		if !iconPoseClose(ps[i], rest[i]) {
			return false
		}
	}
	return true
}

func iconPoseClose(a, b iconPose) bool {
	const eps = 0.001
	if absF(a.dx-b.dx) > eps || absF(a.dy-b.dy) > eps || absF(a.rot-b.rot) > eps ||
		absF(a.sx-b.sx) > eps || absF(a.sy-b.sy) > eps || absF(a.opacity-b.opacity) > eps ||
		absF(a.fill-b.fill) > eps ||
		absF(a.firstDX-b.firstDX) > eps || absF(a.firstDY-b.firstDY) > eps ||
		absF(a.lastDX-b.lastDX) > eps || absF(a.lastDY-b.lastDY) > eps {
		return false
	}
	if absF(a.rot-b.rot) > eps || absF(a.sx-b.sx) > eps || absF(a.sy-b.sy) > eps {
		if absF(a.pivotX-b.pivotX) > eps || absF(a.pivotY-b.pivotY) > eps {
			return false
		}
	}
	at0, at1 := a.t0, a.t1
	bt0, bt1 := b.t0, b.t1
	if a.trim && absF(at0) <= eps && absF(at1-1) <= eps {
		at0, at1 = 0, 1
	} else if !a.trim {
		at0, at1 = 0, 1
	}
	if b.trim && absF(bt0) <= eps && absF(bt1-1) <= eps {
		bt0, bt1 = 0, 1
	} else if !b.trim {
		bt0, bt1 = 0, 1
	}
	return absF(at0-bt0) <= eps && absF(at1-bt1) <= eps
}

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func blendIconPose(a, b iconPose, f float32) iconPose {
	lerp := func(x, y float32) float32 { return x + (y-x)*f }
	a.dx = lerp(a.dx, b.dx)
	a.dy = lerp(a.dy, b.dy)
	a.rot = lerp(a.rot, b.rot)
	a.sx = lerp(a.sx, b.sx)
	a.sy = lerp(a.sy, b.sy)
	a.opacity = lerp(a.opacity, b.opacity)
	a.fill = lerp(a.fill, b.fill)
	a.t0 = lerp(a.t0, b.t0)
	a.t1 = lerp(a.t1, b.t1)
	a.pivotX = lerp(a.pivotX, b.pivotX)
	a.pivotY = lerp(a.pivotY, b.pivotY)
	a.firstDX = lerp(a.firstDX, b.firstDX)
	a.firstDY = lerp(a.firstDY, b.firstDY)
	a.lastDX = lerp(a.lastDX, b.lastDX)
	a.lastDY = lerp(a.lastDY, b.lastDY)
	a.trim = a.trim || b.trim
	return a
}

func drawIconFrame(pt *ui.Painter, r ui.Rect, def *iconDef, color ui.Color, t float32) {
	poses := newIconPoses(len(def.layers))
	def.computePoses(t, poses)
	drawIconPoses(pt, r, def, color, poses)
}

func drawIconBlendFrame(pt *ui.Painter, r ui.Rect, def *iconDef, color ui.Color, fromT, progress float32) {
	poses := newIconPoses(len(def.layers))
	def.computePoses(fromT, poses)
	rest := newIconPoses(len(def.layers))
	f := easeOutCubic(clamp01(progress))
	for i := range poses {
		poses[i] = blendIconPose(poses[i], rest[i], f)
	}
	drawIconPoses(pt, r, def, color, poses)
}

func drawIconPoses(pt *ui.Painter, r ui.Rect, def *iconDef, color ui.Color, poses []iconPose) {
	size := r.W
	if r.H < size {
		size = r.H
	}
	if size <= 0 {
		return
	}
	s := size / 24
	ox := r.X + (r.W-24*s)/2
	oy := r.Y + (r.H-24*s)/2
	var path ui.Path
	strokeW := 2 * s
	for i, layer := range def.layers {
		if i >= len(poses) {
			break
		}
		pose := poses[i]
		op := pose.opacity
		if op <= 0.002 {
			continue
		}
		buildIconPath(&path, layer.cmds, pose, ox, oy, s)
		if pose.trim && !(pose.t0 <= 0.0005 && pose.t1 >= 0.9995) {
			if pose.t1 <= pose.t0+0.0005 || pose.t1 <= 0 {
				continue
			}
			path.Trim(pose.t0, pose.t1)
		}
		col := color
		if op < 1 {
			col = color.Alpha(op)
		}
		if layer.fill || (layer.fillable && pose.fill > 0) {
			fc := col
			if layer.fillable && pose.fill < 1 {
				fc = color.Alpha(op * pose.fill)
			}
			pt.FillPath(&path, fc)
		}
		if !layer.fillOnly {
			pt.StrokePath(&path, strokeW, col)
		}
	}
}

func buildIconPath(path *ui.Path, cmds []iconPathCmd, pose iconPose, ox, oy, scale float32) {
	path.Reset()
	sx, sy := pose.sx, pose.sy
	if sx == 0 {
		sx = 1
	}
	if sy == 0 {
		sy = 1
	}
	rad := float64(pose.rot) * math.Pi / 180
	cosr, sinr := float32(math.Cos(rad)), float32(math.Sin(rad))
	px, py := pose.pivotX, pose.pivotY
	last := -1
	for ci, c := range cmds {
		if c.op != 'Z' {
			last = ci
		}
	}
	firstMove := true
	xf := func(x, y, edx, edy float32) (float32, float32) {
		x += edx
		y += edy
		dx := (x - px) * sx
		dy := (y - py) * sy
		if rad != 0 {
			dx, dy = dx*cosr-dy*sinr, dx*sinr+dy*cosr
		}
		dx += px + pose.dx
		dy += py + pose.dy
		return ox + dx*scale, oy + dy*scale
	}
	firstPts := [2]float32{pose.firstDX, pose.firstDY}
	lastPts := [2]float32{pose.lastDX, pose.lastDY}
	for ci, c := range cmds {
		switch c.op {
		case 'M':
			edx, edy := float32(0), float32(0)
			if firstMove {
				edx, edy = firstPts[0], firstPts[1]
				firstMove = false
			}
			if ci == last {
				edx += lastPts[0]
				edy += lastPts[1]
			}
			x, y := xf(c.pts[0][0], c.pts[0][1], edx, edy)
			path.MoveTo(x, y)
		case 'L':
			edx, edy := float32(0), float32(0)
			if ci == last {
				edx, edy = lastPts[0], lastPts[1]
			}
			x, y := xf(c.pts[0][0], c.pts[0][1], edx, edy)
			path.LineTo(x, y)
		case 'Q':
			cx, cy := xf(c.pts[0][0], c.pts[0][1], 0, 0)
			edx, edy := float32(0), float32(0)
			if ci == last {
				edx, edy = lastPts[0], lastPts[1]
			}
			x, y := xf(c.pts[1][0], c.pts[1][1], edx, edy)
			path.QuadTo(cx, cy, x, y)
		case 'C':
			c1x, c1y := xf(c.pts[0][0], c.pts[0][1], 0, 0)
			c2x, c2y := xf(c.pts[1][0], c.pts[1][1], 0, 0)
			edx, edy := float32(0), float32(0)
			if ci == last {
				edx, edy = lastPts[0], lastPts[1]
			}
			x, y := xf(c.pts[2][0], c.pts[2][1], edx, edy)
			path.CubeTo(c1x, c1y, c2x, c2y, x, y)
		case 'Z':
			path.Close()
		}
	}
}

func easeOutCubic(t float32) float32 {
	t = clamp01(t)
	u := 1 - t
	return 1 - u*u*u
}

func easeInOutCubic(t float32) float32 {
	t = clamp01(t)
	if t < 0.5 {
		return 4 * t * t * t
	}
	u := -2*t + 2
	return 1 - u*u*u/2
}

func sinPi(t float32) float32 {
	return float32(math.Sin(math.Pi * float64(clamp01(t))))
}

// springEase runs 0 -> 1 with a smooth overshoot and lands exactly on 1.
func springEase(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	f := float64(t)
	v := 1 - math.Exp(-6.5*f)*math.Cos(9.5*f)*(1-f)
	return float32(v)
}

func kf(t float32, vals ...float32) float32 {
	if len(vals) == 0 {
		return 0
	}
	if len(vals) == 1 {
		return vals[0]
	}
	x := clamp01(t) * float32(len(vals)-1)
	i := int(x)
	if i >= len(vals)-1 {
		return vals[len(vals)-1]
	}
	f := x - float32(i)
	return vals[i] + (vals[i+1]-vals[i])*f
}

func kfTimes(t float32, times, vals []float32) float32 {
	if len(times) == 0 || len(vals) == 0 {
		return 0
	}
	t = clamp01(t)
	if t <= times[0] {
		return vals[0]
	}
	for i := 0; i+1 < len(times) && i+1 < len(vals); i++ {
		if t <= times[i+1] {
			d := times[i+1] - times[i]
			if d <= 0 {
				return vals[i+1]
			}
			u := (t - times[i]) / d
			return vals[i] + (vals[i+1]-vals[i])*u
		}
	}
	return vals[len(vals)-1]
}

func forEachPose(ps []iconPose, fn func(*iconPose)) {
	for i := range ps {
		fn(&ps[i])
	}
}

func (def *iconDef) computePoses(t float32, ps []iconPose) {
	switch def.anim {
	case animSpin180:
		r := 180 * springEase(t)
		forEachPose(ps, func(p *iconPose) { p.rot = r })
	case animPlus:
		r := 180 * springEase(t)
		forEachPose(ps, func(p *iconPose) { p.rot = r })
	case animCopy:
		sp := springEase(t)
		if len(ps) > 1 {
			ps[0].dx, ps[0].dy = -3*sp, -3*sp
			ps[1].dx, ps[1].dy = 3*sp, 3*sp
		}
	case animDownload:
		sp := springEase(t)
		if len(ps) > 2 {
			ps[1].dy = 2 * sp
			ps[2].dy = 2 * sp
		}
	case animCheck:
		p := easeOutCubic(t)
		ps[0].trim, ps[0].t0, ps[0].t1 = true, 0, p
		ps[0].opacity = clamp01(t / 0.25)
		ps[0].sx, ps[0].sy = 0.5+0.5*p, 0.5+0.5*p
	case animX:
		p0 := easeOutCubic(clamp01(t / 0.65))
		p1 := easeOutCubic(clamp01((t - 0.32) / 0.68))
		if len(ps) > 1 {
			ps[0].trim, ps[0].t0, ps[0].t1 = true, 0, p0
			ps[0].opacity = clamp01(t / 0.15)
			ps[1].trim, ps[1].t0, ps[1].t1 = true, 0, p1
			ps[1].opacity = clamp01((t - 0.32) / 0.15)
		}
	case animArrowUp:
		u := sinPi(t)
		if len(ps) > 1 {
			ps[0].dy = 3 * u
			ps[1].trim, ps[1].t0, ps[1].t1 = true, 0, 1-0.5*u
		}
	case animArrowDown:
		u := sinPi(t)
		if len(ps) > 1 {
			ps[0].dy = -3 * u
			ps[1].trim, ps[1].t0, ps[1].t1 = true, 0, 1-0.5*u
		}
	case animChevronX:
		if len(ps) > 0 {
			ps[0].dx = 2 * sinPi(t)
		}
	case animChevronY:
		if len(ps) > 0 {
			ps[0].dy = 2 * sinPi(t)
		}
	case animArrowUR:
		u := sinPi(t)
		forEachPose(ps, func(p *iconPose) {
			p.dx, p.dy = -4*u, 4*u
			p.sx, p.sy = 1-0.15*u, 1-0.15*u
		})
	case animSearch:
		ts := []float32{0, 0.3, 0.55, 1}
		dx := kfTimes(t, ts, []float32{0, 0, -3, 0})
		dy := kfTimes(t, ts, []float32{0, -4, 0, 0})
		forEachPose(ps, func(p *iconPose) { p.dx, p.dy = dx, dy })
	case animSquarePen:
		if len(ps) > 1 {
			ps[1].rot = 1.4 * float32(math.Sin(2*math.Pi*float64(t)))
			ps[1].dx = kf(t, 0, -1, 1.5, 0)
			ps[1].dy = kf(t, 0, 1.5, -1, 0)
			ps[1].pivotX, ps[1].pivotY = 17, 5
		}
	case animPanelLeft:
		if len(ps) > 2 {
			ps[2].dx = 1.5 * sinPi(t)
		}
	case animPanelRight:
		if len(ps) > 2 {
			ps[2].dx = -1.5 * sinPi(t)
		}
	case animClock:
		if len(ps) > 2 {
			ps[1].rot = 360 * easeInOutCubic(t)
			ps[2].rot = 45 * easeInOutCubic(clamp01((t-0.12)/0.88))
		}
	case animRefresh:
		r := 50 * springEase(t)
		forEachPose(ps, func(p *iconPose) { p.rot = r })
	case animRotateCCW:
		r := -50 * springEase(t)
		forEachPose(ps, func(p *iconPose) { p.rot = r })
	case animFileText:
		sc := 1 + 0.05*easeOutCubic(clamp01(t/0.2))
		forEachPose(ps, func(p *iconPose) { p.sx, p.sy = sc, sc })
		if len(ps) > 4 {
			delays := []float32{0.3 / 1.5, 0.5 / 1.5, 0.7 / 1.5}
			for i := 0; i < 3; i++ {
				u := clamp01((t - delays[i]) / (0.7 / 1.5))
				ps[2+i].trim, ps[2+i].t0 = true, 0
				ps[2+i].t1 = 1 - float32(math.Sin(math.Pi*float64(u)))
			}
		}
	case animSparkles:
		if len(ps) > 0 {
			ps[0].dy = -1 * sinPi(t)
			ps[0].fill = easeOutCubic(clamp01(t / 0.35))
		}
		u := sinPi(t)
		for i := 1; i < len(ps); i++ {
			ps[i].opacity = 1 - 0.65*u
			ps[i].sx, ps[i].sy = 1+0.15*u, 1+0.15*u
		}
	case animMessage:
		sc := 1 + 0.05*springEase(t)
		r := kf(t, 0, -7, 7, 0)
		forEachPose(ps, func(p *iconPose) { p.sx, p.sy, p.rot = sc, sc, r })
	case animPlay:
		ts := []float32{0, 0.2, 0.5, 1}
		dx := kfTimes(t, ts, []float32{0, -1, 2, 0})
		r := kfTimes(t, ts, []float32{0, -10, 0, 0})
		forEachPose(ps, func(p *iconPose) { p.dx, p.rot = dx, r })
	case animBookmark:
		sy := kf(t, 1, 1.3, 0.9, 1.05, 1)
		sx := kf(t, 1, 0.9, 1.1, 0.95, 1)
		forEachPose(ps, func(p *iconPose) { p.sx, p.sy = sx, sy })
	case animTerminal:
		if len(ps) > 1 {
			ps[1].opacity = float32(math.Abs(1 - 2*float64(t)))
		}
	case animMaximize:
		sp := springEase(t)
		if len(ps) > 3 {
			ps[0].dx, ps[0].dy = -2*sp, -2*sp
			ps[1].dx, ps[1].dy = 2*sp, -2*sp
			ps[2].dx, ps[2].dy = -2*sp, 2*sp
			ps[3].dx, ps[3].dy = 2*sp, 2*sp
		}
	case animAttach:
		p := easeOutCubic(clamp01((t - 0.2) / 0.8))
		if len(ps) > 0 {
			ps[0].trim, ps[0].t0, ps[0].t1 = true, 0, p
			ps[0].opacity = clamp01((t - 0.2) / 0.12)
		}
	case animUser:
		if len(ps) > 1 {
			p0 := easeOutCubic(clamp01(t / 0.55))
			ps[0].trim, ps[0].t0, ps[0].t1 = true, 0, p0
			ps[0].sx, ps[0].sy = 0.5+0.5*p0, 0.5+0.5*p0
			p1 := easeOutCubic(clamp01((t - 0.33) / 0.67))
			ps[1].trim, ps[1].t0, ps[1].t1 = true, 0, p1
			ps[1].opacity = clamp01((t - 0.33) / 0.1)
		}
	case animLogin:
		u := sinPi(t)
		if len(ps) > 2 {
			ps[1].dx, ps[2].dx = 3*u, 3*u
		}
	case animSliders:
		sp := springEase(t)
		if len(ps) > 8 {
			ps[0].lastDX = -4 * sp
			ps[1].firstDX = -5 * sp
			ps[2].lastDX = 6 * sp
			ps[3].firstDX = 5 * sp
			ps[4].lastDX = -8 * sp
			ps[5].firstDX = -8 * sp
			ps[6].dx = -5 * sp
			ps[7].dx = 6 * sp
			ps[8].dx = -8 * sp
		}
	case animVolume:
		env := sinPi(t)
		for i := 1; i < len(ps) && i < 3; i++ {
			ph := float64(t*2) + float64(i-1)*0.18
			w := float32(math.Sin(2*math.Pi*ph)) * env
			ps[i].opacity = 1 - 0.28*float32(math.Abs(float64(w)))
			ps[i].sx, ps[i].sy = 1+0.06*w, 1+0.06*w
			ps[i].pivotX, ps[i].pivotY = 15, 12
			ps[i].dx = 0.5 * w
		}
	case animKeyboard:
		for i := 1; i < len(ps); i++ {
			ph := clamp01((t - float32(i-1)*0.07) / 0.5)
			ps[i].opacity = 1 - 0.75*float32(math.Sin(math.Pi*float64(ph)))
		}
	case animPin:
		r := kfTimes(t, []float32{0, 0.16, 0.34, 0.52, 0.72, 1}, []float32{0, -13, 10, -6, 3, 0})
		forEachPose(ps, func(p *iconPose) {
			p.rot = r
			p.pivotX, p.pivotY = 12, 10
		})
	case animStar:
		sc := kf(t, 1, 1.22, 0.94, 1.05, 1)
		r := kf(t, 0, -12, 8, -3, 0)
		forEachPose(ps, func(p *iconPose) { p.sx, p.sy, p.rot = sc, sc, r })
	case animThumbUp:
		u := sinPi(t)
		forEachPose(ps, func(p *iconPose) {
			p.dy = -2 * u
			p.rot = -7 * u
			p.sx, p.sy = 1+0.06*u, 1+0.06*u
		})
	case animThumbDown:
		u := sinPi(t)
		forEachPose(ps, func(p *iconPose) {
			p.dy = 2 * u
			p.rot = 7 * u
			p.sx, p.sy = 1+0.06*u, 1+0.06*u
		})
	case animTrash:
		u := sinPi(t)
		if len(ps) > 4 {
			ps[3].dy, ps[4].dy = -1.8*u, -1.8*u
		}
		shake := 2 * float32(math.Sin(2*math.Pi*float64(t)))
		for i := 0; i < len(ps) && i < 3; i++ {
			ps[i].rot = shake
			ps[i].pivotX, ps[i].pivotY = 12, 14
		}
	case animPencil:
		r := kfTimes(t, []float32{0, 0.2, 0.45, 0.7, 1}, []float32{0, -9, 7, -4, 0})
		dx := 0.6 * sinPi(t)
		forEachPose(ps, func(p *iconPose) {
			p.rot, p.dx = r, dx
			p.pivotX, p.pivotY = 8, 17
		})
	case animForward:
		dx := 3 * sinPi(t)
		forEachPose(ps, func(p *iconPose) { p.dx = dx })
	case animExternalLink:
		u := sinPi(t)
		for i := 1; i < len(ps) && i < 3; i++ {
			ps[i].pivotX, ps[i].pivotY = 24, 0
			ps[i].sx, ps[i].sy = 1-0.08*u, 1-0.08*u
			ps[i].dx, ps[i].dy = 2*u, -2*u
		}
	case animDatabase:
		u := sinPi(t)
		forEachPose(ps, func(p *iconPose) {
			p.dy = -1.2 * u
			p.sx, p.sy = 1+0.03*u, 1+0.03*u
		})
	case animGlobe:
		r := 10 * float32(math.Sin(2*math.Pi*float64(t)))
		u := sinPi(t)
		forEachPose(ps, func(p *iconPose) {
			p.rot = r
			p.sx, p.sy = 1+0.04*u, 1+0.04*u
		})
	case animInfo:
		sc := kf(t, 1, 1.12, 1)
		forEachPose(ps, func(p *iconPose) { p.sx, p.sy = sc, sc })
	case animAlert:
		r := kfTimes(t, []float32{0, 0.18, 0.4, 0.62, 1}, []float32{0, -9, 8, -4, 0})
		u := sinPi(t)
		forEachPose(ps, func(p *iconPose) {
			p.rot = r
			p.sx, p.sy = 1+0.05*u, 1+0.05*u
		})
	case animEllipsis:
		for i := range ps {
			ph := clamp01((t - float32(i)*0.1) / 0.75)
			ps[i].dy = -1.8 * float32(math.Sin(math.Pi*float64(ph)))
		}
	case animListChecks:
		if len(ps) > 4 {
			u := sinPi(t)
			for i := 0; i < 3 && i < len(ps); i++ {
				ps[i].dx = 1.4 * u
			}
			p3 := easeOutCubic(clamp01(t / 0.55))
			p4 := easeOutCubic(clamp01((t - 0.2) / 0.55))
			ps[3].trim, ps[3].t0, ps[3].t1 = true, 0, p3
			ps[4].trim, ps[4].t0, ps[4].t1 = true, 0, p4
		}
	case animMini:
		u := sinPi(t)
		if len(ps) > 1 {
			ps[1].sx, ps[1].sy = 1+0.12*u, 1+0.12*u
			ps[1].pivotX, ps[1].pivotY = 17, 16.5
			ps[1].dx, ps[1].dy = 0.4*u, 0.4*u
		}
	case animZoom:
		u := sinPi(t)
		forEachPose(ps, func(p *iconPose) {
			p.sx, p.sy = 1+0.08*u, 1+0.08*u
			p.pivotX, p.pivotY = 11, 11
		})
		if len(ps) > 1 {
			ps[1].dx, ps[1].dy = 0.8*u, 0.8*u
		}
	case animStop:
		sc := kf(t, 1, 1.12, 0.95, 1)
		forEachPose(ps, func(p *iconPose) { p.sx, p.sy = sc, sc })
	case animMinus:
		if len(ps) > 0 {
			k := kf(t, 1, 0.55, 1)
			ps[0].trim, ps[0].t0, ps[0].t1 = true, 0, k
		}
	case animCode:
		u := sinPi(t)
		if len(ps) > 1 {
			ps[0].dx, ps[1].dx = 1.5*u, -1.5*u
		}
	}
}
