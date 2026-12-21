package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
)

const (
	sfsymbolsMedium   = sfsymbols.Medium
	sfsymbolsSemibold = sfsymbols.Semibold
	sfsymbolsBold     = sfsymbols.Bold
)

// sym 是 SF Symbol 的简写。
func sym(c *ui.Context, name string, size float32, col ui.Color, w sfsymbols.Weight) sfsymbols.SymbolElement {
	return sfsymbols.Symbol(c, name).Size(size).Color(col).Weight(w)
}

// iconButton 是 28×28 的图标按钮：悬停时浮出浅色底、图标变深，颜色带过渡。
func iconButton(c *ui.Context, p palette, name, tooltip string, iconSize float32, onClick func()) ui.Element {
	btn := ui.Row(c).Size(28, 28).AlignItems(ui.Center).Justify(ui.Center).Radius(8).Cursor(ui.CursorPointer)
	if tooltip != "" {
		btn.Label(tooltip).Tooltip(tooltip)
	}
	hovered := btn.Hovered()
	col := p.muted
	if hovered {
		btn.Background(p.cardHover)
		col = p.text
	}
	btn.Transition(ui.ElementTransition{Colors: true, Duration: 130 * time.Millisecond})
	btn.Children(func() {
		sym(c, name, iconSize, col, sfsymbols.Medium)
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
	return btn
}

// brandMark 是品牌标识：品牌蓝渐变圆角方块 + 白色星芒；active 时缓慢呼吸。
func brandMark(c *ui.Context, p palette, size float32, active bool) ui.Element {
	box := ui.Row(c).Size(size, size).AlignItems(ui.Center).Justify(ui.Center).Radius(size * 0.29).
		LinearGradient(ui.LinearGradient{From: p.accent, To: p.accentLight, Angle: 140, Oklab: true}).
		Shadow(0, size*0.14, size*0.34, 0, p.accent.Alpha(0.34))
	if active {
		phase := box.Loop("breath", 1800*time.Millisecond, ui.Linear)
		box.Scale(1+0.045*float32(math.Sin(float64(phase)*2*math.Pi)), 1+0.045*float32(math.Sin(float64(phase)*2*math.Pi)))
	}
	box.Children(func() {
		sym(c, "sparkles", size*0.5, ui.Hex("#FFFFFF"), sfsymbols.Bold)
	})
	return box
}

// toggleChip 是输入框下方的开关标签（深度思考 / 联网搜索）。
func toggleChip(c *ui.Context, p palette, icon, label string, active bool, tooltip string, onClick func()) ui.Element {
	chip := ui.Row(c).Height(30).AlignItems(ui.Center).Gap(6).Padding(0, 11).Radius(999).Label(label).Cursor(ui.CursorPointer)
	if tooltip != "" {
		chip.Tooltip(tooltip)
	}
	hovered := chip.Hovered()
	bg := ui.Transparent
	border := ui.Transparent
	fg := p.muted
	switch {
	case active:
		bg, border, fg = p.accentSoft, p.accentLine, p.accent
		if hovered {
			bg = p.accentSoftHi
		}
	default:
		if hovered {
			bg, fg = p.cardHover, p.text
		}
	}
	chip.Background(bg).Border(1, border).Transition(ui.ElementTransition{Colors: true, Duration: 160 * time.Millisecond})
	chip.Children(func() {
		sym(c, icon, 13, fg, sfsymbols.Semibold)
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(fg)
	})
	if chip.Clicked() && onClick != nil {
		onClick()
	}
	return chip
}

// waveBars 是朗读中的动态音柱。
func waveBars(c *ui.Context, col ui.Color, w, h float32) ui.Element {
	var phase float32
	b := ui.Box(c).Size(w, h).Draw(func(pt *ui.Painter, r ui.Rect) {
		const n = 4
		const barW, gap = float32(2.4), float32(2.6)
		total := n*barW + (n-1)*gap
		x := r.X + (r.W-total)/2
		for i := 0; i < n; i++ {
			v := 0.30 + 0.70*float32(math.Abs(math.Sin(float64(phase)*2*math.Pi*1.4+float64(i)*1.15)))
			bh := r.H * v
			pt.Fill(ui.Rect{X: x, Y: r.Y + (r.H-bh)/2, W: barW, H: bh}, col, barW/2)
			x += barW + gap
		}
	})
	phase = b.Loop("wave", 1100*time.Millisecond, ui.Linear)
	return b
}

// keycap 渲染一个键帽样式的小标签。
func keycap(c *ui.Context, p palette, label string) ui.Element {
	return ui.Row(c).Padding(1, 5).Radius(5).Background(p.card).Border(1, p.hairline).Children(func() {
		ui.Text(c, label).FontSize(10.5).FontWeight(500).TextColor(p.muted)
	})
}

// softBadge 是圆角胶囊标签。
func softBadge(c *ui.Context, p palette, icon, label string, fg, bg ui.Color) ui.Element {
	return ui.Row(c).AlignItems(ui.Center).Gap(4).Padding(3, 8).Radius(999).Background(bg).Children(func() {
		if icon != "" {
			sym(c, icon, 10.5, fg, sfsymbols.Semibold)
		}
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(fg)
	})
}

// drawChevron 绘制一个随展开状态旋转的折叠箭头。
func chevronIcon(c *ui.Context, p palette, open bool, size float32, key any) ui.Element {
	angle := float32(0)
	if open {
		angle = 90
	}
	b := ui.Row(c).Key(key).Size(size, size).AlignItems(ui.Center).Justify(ui.Center).Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.Icon(symSVG("chevron.right"), r, p.muted)
	})
	b.Rotate(b.AnimateTo("rot", angle, motionSnap))
	return b
}

// symSVG 解析内置的矢量图标（用于需要旋转的场合）。
func symSVG(name string) *ui.SVG {
	if s, ok := svgCache[name]; ok {
		return s
	}
	var s *ui.SVG
	switch name {
	case "chevron.right":
		s = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><path d="M6 3.5 10.5 8 6 12.5" fill="none" stroke="#000" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	default:
		s = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"></svg>`))
	}
	svgCache[name] = s
	return s
}

var svgCache = map[string]*ui.SVG{}
