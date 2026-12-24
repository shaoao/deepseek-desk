package appui

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// Apple-inspired card icon additions (20×20 grid, 1.6 stroke, round caps).
var (
	iconBarChart   = iconSVG(`<path d="M4 16.2V9.4M10 16.2V4.2M16 16.2v-4.6"/>`)
	iconLineChart  = iconSVG(`<path d="M3.6 15.4 8 10.8l3.4 2.8 5-7"/><path d="M13 6.6h3.4V10"/>`)
	iconPieChart   = iconSVG(`<path d="M10.5 3.4a6.6 6.6 0 1 0 6.1 6.1h-6.1V3.4Z"/><path d="M12.4 2.8a5.2 5.2 0 0 1 4.8 4.8h-4.8V2.8Z"/>`)
	iconRadarGlyph = iconSVG(`<path d="M10 2.8 16.4 6.4v7.2L10 17.2l-6.4-3.6V6.4L10 2.8Z"/><path d="M10 6.6 13.4 8.6v3.2L10 13.8l-3.4-2V8.6L10 6.6Z"/>`)
	iconListCheck  = iconSVG(`<path d="M7.4 5.4H16M7.4 10H16M7.4 14.6H16"/><path d="M3 5.4l.8.8L5.4 4.4M3 10l.8.8 1.6-1.8M3 14.6l.8.8 1.6-1.8"/>`)
	iconCalendar   = iconSVG(`<rect x="3.4" y="4.6" width="13.2" height="12" rx="2.4"/><path d="M3.4 8.4h13.2M6.8 2.8v3.2M13.2 2.8v3.2"/>`)
	iconBook       = iconSVG(`<path d="M3.4 4.8A1.8 1.8 0 0 1 5.2 3h3.6A1.2 1.2 0 0 1 10 4.2v11.4a1.2 1.2 0 0 0-1.2-1.2H3.4V4.8Z"/><path d="M16.6 4.8A1.8 1.8 0 0 0 14.8 3h-3.6A1.2 1.2 0 0 0 10 4.2v11.4a1.2 1.2 0 0 1 1.2-1.2h5.4V4.8Z"/>`)
	iconLayers     = iconSVG(`<path d="M10 3.2 17 7l-7 3.8L3 7l7-3.8Z"/><path d="M3.4 10.4 10 14l6.6-3.6M3.4 13.4 10 17l6.6-3.6"/>`)
	iconCompare    = iconSVG(`<rect x="3.2" y="4" width="5.2" height="12" rx="1.4"/><rect x="11.6" y="4" width="5.2" height="12" rx="1.4"/><path d="M5.8 7.4v2M14.2 10.6v2"/>`)
	iconFlame      = iconSVG(`<path d="M10.4 2.8c.4 2.8-2.2 4-2.2 6.2 0 1.2.8 2.1 1.9 2.1 1.3 0 2.1-1.1 2-2.5 1.8 1.1 2.9 3 2.6 5.1-.3 2-1.9 3.4-4.7 3.4-2.8 0-4.6-1.6-4.8-4.1-.2-2.8 1.7-4.6 3.1-6.6.6-.9 1.1-2.1.1-3.6Z"/>`)
	iconCompass    = iconSVG(`<circle cx="10" cy="10" r="6.8"/><path d="m12.8 7.2-1.2 4.4-4.4 1.2 1.2-4.4 4.4-1.2Z"/>`)
	iconTrend      = iconSVG(`<path d="M3.4 14.6 8 10l3 2.8 5.6-6.2"/><path d="M13.2 6.6h3.4V10"/>`)
	iconHumidity   = iconSVG(`<path d="M10 2.8c3 3.8 5.2 6.5 5.2 9.2a5.2 5.2 0 1 1-10.4 0c0-2.7 2.2-5.4 5.2-9.2Z"/>`)
	iconWind       = iconSVG(`<path d="M3 7.5h9.5a2.3 2.3 0 1 0-2.2-3M3 11.5h12.5a2.3 2.3 0 1 1-2.2 3M3 15h6"/>`)
	iconTemp       = iconSVG(`<path d="M8.5 12.4V4.6a1.5 1.5 0 0 1 3 0v7.8a3.2 3.2 0 1 1-3 0Z"/>`)
	iconMegaphone  = iconSVG(`<path d="M4 8.4v3.2h2.4l6.6 3.2V5.2L6.4 8.4H4Z"/><path d="M15.8 8v4M6.6 11.8l.8 4.2h2.2l-.8-4"/>`)
)

// cardTone maps each explicit card kind to a semantic Apple system color.
func cardTone(p palette, kind string) ui.Color {
	key := kind
	if strings.HasPrefix(kind, "icon:") {
		key = kind[5:]
	}
	switch key {
	case "quiz", "faq", "timer", "icon:quiz":
		if p.dark {
			return ui.Hex("#0A84FF")
		}
		return ui.Hex("#007AFF")
	case "flashcard", "mortgage":
		if p.dark {
			return ui.Hex("#5E5CE6")
		}
		return ui.Hex("#5856D6")
	case "compare", "poll":
		if p.dark {
			return ui.Hex("#BF5AF2")
		}
		return ui.Hex("#AF52DE")
	case "wheel":
		if p.dark {
			return ui.Hex("#FF375F")
		}
		return ui.Hex("#E83254")
	case "recipe", "rating":
		if p.dark {
			return ui.Hex("#FF9F0A")
		}
		return ui.Hex("#E88700")
	case "stats", "checklist", "proscons", "budget":
		if p.dark {
			return ui.Hex("#30D158")
		}
		return ui.Hex("#22A447")
	case "itinerary", "tutorial":
		if p.dark {
			return ui.Hex("#40CBE0")
		}
		return ui.Hex("#0E95A8")
	case "weather":
		if p.dark {
			return ui.Hex("#40A0FF")
		}
		return ui.Hex("#007AFF")
	case "timeline", "word":
		if p.dark {
			return ui.Hex("#5AC8FA")
		}
		return ui.Hex("#1D7ED6")
	default:
		return p.accent
	}
}

func defaultCardTitle(kind string) string {
	switch kind {
	case "quiz":
		return "互动小测"
	case "flashcard":
		return "记忆抽认卡"
	case "compare":
		return "方案对比"
	case "recipe":
		return "食谱做法"
	case "itinerary":
		return "行程安排"
	case "timer":
		return "专注计时"
	case "weather":
		return "天气"
	case "stats":
		return "数据概览"
	case "checklist":
		return "待办清单"
	case "wheel":
		return "随机转盘"
	case "mortgage":
		return "房贷计算"
	case "word":
		return "单词卡片"
	case "tutorial":
		return "分步教程"
	case "poll":
		return "投票"
	case "rating":
		return "评分榜"
	case "timeline":
		return "时间线"
	case "proscons":
		return "优缺点分析"
	case "faq":
		return "常见问题"
	case "budget":
		return "预算明细"
	}
	return "卡片"
}

func cardKindIcon(kind string) *ui.SVG {
	switch kind {
	case "quiz":
		return iconListCheck
	case "flashcard":
		return iconLayers
	case "compare":
		return iconCompare
	case "recipe":
		return iconFlame
	case "itinerary":
		return iconCalendar
	case "timer":
		return iconClock
	case "stats":
		return iconTrend
	case "checklist":
		return iconCheck
	case "wheel":
		return iconCompass
	case "mortgage":
		return iconSliders
	case "word":
		return iconBook
	case "tutorial":
		return iconPage
	case "poll":
		return iconBarChart
	case "rating":
		return iconStarFill
	case "timeline":
		return iconClock
	case "proscons":
		return iconThumbUp
	case "faq":
		return iconInfo
	case "budget":
		return iconUsage
	case "weather":
		return iconCompass
	case "bar":
		return iconBarChart
	case "line":
		return iconLineChart
	case "pie":
		return iconPieChart
	case "radar":
		return iconRadarGlyph
	case "sankey":
		return iconLayers
	case "mermaid":
		return iconLayers
	}
	return iconSpark
}

// cardBadgeIcon draws an Apple-like continuous-corner gradient squircle with a
// white glyph centered inside.
func cardBadgeIcon(c *ui.Context, p palette, size float32, icon *ui.SVG, tone ui.Color) {
	box := ui.Column(c).Size(size, size).Radius(size*0.29).Center().Shrink(0).
		Border(1, tone.Alpha(0.22))
	box.LinearGradient(ui.LinearGradient{
		Angle: 140,
		From:  tone.Mix(ui.Hex("#ffffff"), ifFloat(p.dark, 0.02, 0.16)),
		To:    tone,
	})
	box.Shadow(0, 2, 6, 0, tone.Alpha(0.20))
	box.Children(func() {
		px := size * 0.53
		ui.Icon(c, icon).Size(px, px).TextColor(ui.Hex("#ffffff"))
	})
}

func ifFloat(cond bool, a, b float32) float32 {
	if cond {
		return a
	}
	return b
}

// cardHeader renders the unified Apple-style card heading: gradient icon badge,
// crisp semibold title and a soft tinted metadata capsule on the right.
func cardHeader(c *ui.Context, p palette, kind, title, meta string) {
	cardHeaderCustom(c, p, kind, title, meta, nil)
}

func cardHeaderCustom(c *ui.Context, p palette, kind, title, meta string, trailing func()) {
	tone := cardTone(p, kind)
	if strings.TrimSpace(title) == "" {
		title = defaultCardTitle(kind)
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(11).Children(func() {
		cardBadgeIcon(c, p, 32, cardKindIcon(kind), tone)
		ui.Text(c, title).FontSize(16).FontWeight(640).LetterSpacing(-0.28).
			LineHeight(1.3).TextColor(p.text).Grow(1)
		if meta != "" {
			pill := ui.Row(c).Height(24).Padding(0, 9).Radius(12).AlignItems(ui.Center).Shrink(0).
				Background(tone.Alpha(pickAlpha(p.dark, 0.18, 0.11)))
			pill.Children(func() {
				ui.Text(c, meta).FontSize(11).FontWeight(570).TextColor(tone).MaxLines(1)
			})
		}
		if trailing != nil {
			trailing()
		}
	})
}

func pickAlpha(cond bool, a, b float32) float32 {
	if cond {
		return a
	}
	return b
}

// cardSurfaceStyle paints the shared elevated Apple card surface with a very
// subtle tint wash under the header.
func cardSurfaceStyle(el ui.Element, p palette, tone ui.Color) ui.Element {
	rendererCardFrame(el, p, 20)
	if tone.A > 0 {
		el.LinearGradient(ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: tone.Alpha(pickAlpha(p.dark, 0.085, 0.055)), At: 0},
				{Color: tone.Alpha(pickAlpha(p.dark, 0.03, 0.018)), At: 0.24},
				{Color: ui.Transparent, At: 0.46},
			},
		})
	}
	return el
}

// cardProgressBar renders an Apple Fitness-style rounded progress track whose
// fill eases to the target percentage.
func cardProgressBarStyled(c *ui.Context, p palette, frac float32, tone ui.Color) {
	frac = clampFloat(frac, 0, 1)
	track := ui.Box(c).FillWidth().Height(6).Radius(3).Background(p.surfaceHov).Clip()
	fracAnim := track.AnimateTo("pbar-fill", frac, ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut})
	track.Children(func() {
		if fracAnim > 0.004 {
			ui.Box(c).Height(6).WidthPercent(fracAnim * 100).Radius(3).
				LinearGradient(ui.LinearGradient{
					Angle: 90,
					From:  tone.Mix(ui.Hex("#ffffff"), 0.12),
					To:    tone,
				}).IgnoreInput(true)
		}
	})
}

// cardInfoChip is a compact label+value capsule for summary rows.
func cardInfoChip(c *ui.Context, p palette, label, value string, tone ui.Color) {
	bg := p.surfaceHov
	fg := p.text
	if tone.A > 0 {
		bg = tone.Alpha(pickAlpha(p.dark, 0.15, 0.10))
		fg = tone
	}
	chip := ui.Row(c).Height(28).Padding(0, 10).Radius(9).AlignItems(ui.Center).Gap(6).
		Background(bg)
	chip.Children(func() {
		if label != "" {
			ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(p.muted)
		}
		ui.Text(c, value).FontSize(12).FontWeight(600).TextColor(fg)
	})
}

// cardGhostAction is a quiet footer icon+label button with hover/press motion.
func cardGhostAction(c *ui.Context, p palette, icon *ui.SVG, label, tip string, onClick func()) {
	btn := ui.Row(c).Height(28).Padding(0, 9).Radius(8).AlignItems(ui.Center).Gap(5).
		Cursor(ui.CursorPointer).Label(label).Tooltip(tip).OnClick(onClick)
	bgT := ui.Transparent
	fgT := p.muted
	if btn.Hovered() {
		bgT = p.surfaceHov
		fgT = p.text
	}
	sc := btn.AnimateTo("ga-press", pressScale(btn.Pressed()), motionPress)
	btn.Background(btn.AnimateColor("ga-bg", bgT, rendererHoverDur(c))).Scale(sc, sc)
	btn.Children(func() {
		ui.Icon(c, icon).Size(13, 13).TextColor(fgT)
		ui.Text(c, label).FontSize(11.5).FontWeight(530).TextColor(fgT)
	})
}

// cardFooter renders only a quiet contextual caption when the card has one;
// utility actions (copy / source) live in the right-click menu instead.
func (a *App) cardFooter(c *ui.Context, p palette, st *rendererUIState, note, source string) {
	if strings.TrimSpace(note) == "" {
		return
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(4, 2, 0, 2).Children(func() {
		ui.Text(c, note).FontSize(11).TextColor(p.faint).MaxLines(1)
	})
}

// toneButton is a compact primary capsule tinted with the card's semantic tone.
func toneButton(c *ui.Context, p palette, label string, icon *ui.SVG, tone ui.Color, onClick func()) {
	btn := ui.Row(c).Height(30).Padding(0, 14).Radius(15).AlignItems(ui.Center).Justify(ui.Center).Gap(6).
		Cursor(ui.CursorPointer).Label(label).OnClick(onClick)
	sc := btn.AnimateTo("tb-press", pressScale(btn.Pressed()), motionPress)
	hov := btn.Hovered()
	base := tone
	if hov {
		base = tone.Mix(ui.Hex("#000000"), 0.08)
	}
	bg := btn.AnimateColor("tb-bg", base, motionHover)
	btn.Background(bg).Scale(sc, sc)
	btn.Shadow(0, 3, 10, 0, tone.Alpha(ifFloat(hov, 0.28, 0.18)))
	btn.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(12, 12).TextColor(ui.Hex("#ffffff"))
		}
		ui.Text(c, label).FontSize(12.5).FontWeight(580).TextColor(ui.Hex("#ffffff"))
	})
}

func softButtonLarge(c *ui.Context, p palette, label string, icon *ui.SVG, onClick func()) {
	btn := ui.Row(c).Height(36).Padding(0, 20).Radius(18).AlignItems(ui.Center).Gap(7).
		Cursor(ui.CursorPointer).Label(label).OnClick(onClick)
	sc := btn.AnimateTo("sbl-press", pressScale(btn.Pressed()), motionPress)
	hov := btn.Hovered()
	bgT := p.accent
	if hov {
		bgT = p.accentHover
	}
	bg := btn.AnimateColor("sbl-bg", bgT, motionHover)
	btn.Background(bg).Scale(sc, sc).Shadow(0, 3, 10, 0, p.accent.Alpha(ifFloat(hov, 0.26, 0.16)))
	btn.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13).TextColor(ui.Hex("#ffffff"))
		}
		ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(ui.Hex("#ffffff"))
	})
}
