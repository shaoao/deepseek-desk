// Package appui is DeepMac's native mygo interface: sidebar, chat transcript,
// composer, settings and the separate WebKit login/bridge window.
package appui

import (
	"deepmac/internal/model"

	"github.com/egoist/mygo/ui"
)

// palette is the pure black/gray token set DeepMac uses. No gradients, no
// glow, no colored borders: hierarchy comes from luminance steps, hairlines
// and one inverse-solid emphasis per region.
// defaultCodeFont is the monospace face used for code blocks, inline code
// and collapsed code previews across every theme (including the hand-drawn
// paper theme) when the user has not chosen another.
const defaultCodeFont = "Monaco"

// codeFontFor resolves a palette's code font, falling back to the default.
func codeFontFor(p palette) string {
	if p.codeFont != "" {
		return p.codeFont
	}
	return defaultCodeFont
}

type palette struct {
	dark  bool
	paper bool // warm paper theme: matte surfaces, grain backdrop, no live blur

	bg           ui.Color // window / conversation background
	sidebar      ui.Color // translucent sidebar tint (painted over material)
	sidebarSolid ui.Color // sidebar color when transparency is reduced
	surface      ui.Color // raised cards, composer base
	surfaceHov   ui.Color
	surfacePress ui.Color
	border       ui.Color // hairline
	borderStrong ui.Color
	hairline     ui.Color // dividers inside cards

	text  ui.Color
	muted ui.Color
	faint ui.Color

	inverseBg   ui.Color // primary action / active chip
	inverseText ui.Color

	selected   ui.Color // selected session row
	hoverRow   ui.Color
	userBubble ui.Color
	codeBg     ui.Color

	danger ui.Color
	warn   ui.Color
	ok     ui.Color

	scrollThumb       ui.Color // overlay scrollbar thumb while scrolling
	scrollThumbActive ui.Color // overlay scrollbar thumb while dragging

	// accent is the user-selectable theme color used for primary actions,
	// active feedback, citations, highlights and navigation ticks.
	accent      ui.Color
	accentHover ui.Color
	accentInk   ui.Color // readable foreground on accent fills

	scrimA    float32 // modal backdrop alpha
	glassTint ui.Color

	uiFont   string // selected interface/prose font family
	codeFont string // selected code font family

	// Hand-drawn sketchbook tokens (used only when paper/hand is true).
	ink         ui.Color // primary wobbly pen stroke
	inkSoft     ui.Color // graphite ghost pass / pencil shading
	highlighter ui.Color // mustard marker wash
	tape        ui.Color // translucent washi tape
	noteButter  ui.Color // sticky note variants
	noteSage    ui.Color
	notePeach   ui.Color
}

type accentDef struct {
	ID         string
	Label      string
	Light      string
	LightHover string
	Dark       string
	DarkHover  string
}

var accentDefs = []accentDef{
	{"blue", "深海蓝", "#4d6bfe", "#5f7bfe", "#5b7cfa", "#6d8bff"},
	{"teal", "青碧", "#0d9488", "#0f9f93", "#2dd4bf", "#45dfca"},
	{"green", "松绿", "#2e9e5b", "#34ad64", "#4ade80", "#62e792"},
	{"orange", "暖橙", "#e07a2f", "#ea873c", "#fb923c", "#ffa554"},
	{"pink", "绯粉", "#d6558a", "#e26497", "#f472b6", "#ff8ac4"},
}

func accentFor(id string, dark bool) ui.Color {
	if hex, ok := model.NormalizeAccentHex(id); ok {
		return ui.Hex(hex)
	}
	for _, d := range accentDefs {
		if d.ID == id {
			if dark {
				return ui.Hex(d.Dark)
			}
			return ui.Hex(d.Light)
		}
	}
	if dark {
		return ui.Hex(accentDefs[0].Dark)
	}
	return ui.Hex(accentDefs[0].Light)
}

func accentHoverFor(id string, dark bool) ui.Color {
	if hex, ok := model.NormalizeAccentHex(id); ok {
		c := ui.Hex(hex)
		if dark {
			return c.Mix(ui.Hex("#ffffff"), 0.14)
		}
		return c.Mix(ui.Hex("#ffffff"), 0.10)
	}
	for _, d := range accentDefs {
		if d.ID == id {
			if dark {
				return ui.Hex(d.DarkHover)
			}
			return ui.Hex(d.LightHover)
		}
	}
	if dark {
		return ui.Hex(accentDefs[0].DarkHover)
	}
	return ui.Hex(accentDefs[0].LightHover)
}

// accentInkFor picks dark ink for light pastel accents and white ink for
// saturated / dark ones, so text on the accent always stays readable.
func accentInkFor(c ui.Color) ui.Color {
	lum := 0.299*float32(c.R) + 0.587*float32(c.G) + 0.114*float32(c.B)
	if lum > 156 {
		return ui.Hex("#141416")
	}
	return ui.Hex("#ffffff")
}

func darkPalette() palette {
	return palette{
		dark:              true,
		bg:                ui.Hex("#09090b"),
		sidebar:           ui.RGBA(22, 22, 25, 0.72),
		sidebarSolid:      ui.Hex("#121214"),
		surface:           ui.Hex("#17171a"),
		surfaceHov:        ui.Hex("#212125"),
		surfacePress:      ui.Hex("#2a2a2f"),
		border:            ui.RGBA(255, 255, 255, 0.075),
		borderStrong:      ui.RGBA(255, 255, 255, 0.14),
		hairline:          ui.RGBA(255, 255, 255, 0.06),
		text:              ui.Hex("#f5f5f7"),
		muted:             ui.Hex("#94949c"),
		faint:             ui.Hex("#66666e"),
		inverseBg:         ui.Hex("#f5f5f7"),
		inverseText:       ui.Hex("#09090b"),
		selected:          ui.RGBA(255, 255, 255, 0.085),
		hoverRow:          ui.RGBA(255, 255, 255, 0.04),
		userBubble:        ui.Hex("#1e1e22"),
		codeBg:            ui.Hex("#121215"),
		danger:            ui.Hex("#ff7b72"),
		warn:              ui.Hex("#e3b341"),
		ok:                ui.Hex("#7ee787"),
		scrollThumb:       ui.RGBA(255, 255, 255, 0.30),
		scrollThumbActive: ui.RGBA(255, 255, 255, 0.48),
		accent:            ui.Hex("#5b7cfa"),
		accentHover:       ui.Hex("#6d8bff"),
		scrimA:            0.56,
		glassTint:         ui.RGBA(22, 22, 25, 0.70),
	}
}

func lightPalette() palette {
	return palette{
		dark:              false,
		bg:                ui.Hex("#ffffff"),
		sidebar:           ui.RGBA(243, 243, 246, 0.82),
		sidebarSolid:      ui.Hex("#f3f3f6"),
		surface:           ui.Hex("#ffffff"),
		surfaceHov:        ui.Hex("#f2f2f4"),
		surfacePress:      ui.Hex("#e9e9ec"),
		border:            ui.RGBA(0, 0, 0, 0.085),
		borderStrong:      ui.RGBA(0, 0, 0, 0.15),
		hairline:          ui.RGBA(0, 0, 0, 0.06),
		text:              ui.Hex("#1d1d1f"),
		muted:             ui.Hex("#707078"),
		faint:             ui.Hex("#a0a0a8"),
		inverseBg:         ui.Hex("#1d1d1f"),
		inverseText:       ui.Hex("#ffffff"),
		selected:          ui.RGBA(0, 0, 0, 0.06),
		hoverRow:          ui.RGBA(0, 0, 0, 0.035),
		userBubble:        ui.Hex("#f2f2f4"),
		codeBg:            ui.Hex("#f6f6f8"),
		danger:            ui.Hex("#d70015"),
		warn:              ui.Hex("#b25000"),
		ok:                ui.Hex("#248a3d"),
		scrollThumb:       ui.RGBA(0, 0, 0, 0.26),
		scrollThumbActive: ui.RGBA(0, 0, 0, 0.42),
		accent:            ui.Hex("#4d6bfe"),
		accentHover:       ui.Hex("#5f7bfe"),
		scrimA:            0.28,
		glassTint:         ui.RGBA(245, 245, 247, 0.74),
	}
}

// paperPalette is the 「手账」 hand-drawn theme: sketchbook paper, warm
// charcoal ink, a fixed vermilion accent and sticky-note surfaces. The
// palette is deliberately matte (no live blur) so all the character comes
// from wobbly pen strokes and soft paper colours.
func paperPalette() palette {
	return palette{
		dark:              false,
		paper:             true,
		bg:                ui.Hex("#F7F1E5"),
		sidebar:           ui.RGBA(241, 232, 215, 0.90),
		sidebarSolid:      ui.Hex("#F0E6D2"),
		surface:           ui.Hex("#FFFCF4"),
		surfaceHov:        ui.Hex("#F6ECD8"),
		surfacePress:      ui.Hex("#EBDCC0"),
		border:            ui.RGBA(74, 60, 42, 0.22),
		borderStrong:      ui.RGBA(74, 60, 42, 0.40),
		hairline:          ui.RGBA(74, 60, 42, 0.13),
		text:              ui.Hex("#2F2A22"),
		muted:             ui.Hex("#776B59"),
		faint:             ui.Hex("#A49780"),
		inverseBg:         ui.Hex("#3B3125"),
		inverseText:       ui.Hex("#FFF9EC"),
		selected:          ui.RGBA(201, 85, 61, 0.12),
		hoverRow:          ui.RGBA(120, 88, 48, 0.075),
		userBubble:        ui.Hex("#FBE9B9"),
		codeBg:            ui.Hex("#F1E6CE"),
		danger:            ui.Hex("#B33E30"),
		warn:              ui.Hex("#A06A17"),
		ok:                ui.Hex("#55794A"),
		scrollThumb:       ui.RGBA(84, 66, 42, 0.25),
		scrollThumbActive: ui.RGBA(84, 66, 42, 0.45),
		accent:            ui.Hex("#C9553D"),
		accentHover:       ui.Hex("#D9644A"),
		accentInk:         ui.Hex("#FFF9EF"),
		scrimA:            0.36,
		glassTint:         ui.RGBA(250, 245, 234, 0.94),
		ink:               ui.Hex("#4A3D2D"),
		inkSoft:           ui.Hex("#8A7A63"),
		highlighter:       ui.Hex("#E8B94F"),
		tape:              ui.RGBA(222, 170, 98, 0.62),
		noteButter:        ui.Hex("#FCF0C7"),
		noteSage:          ui.Hex("#E9EFDB"),
		notePeach:         ui.Hex("#F8E4D4"),
	}
}

// paperAccentDefault is the cinnabar/vermillion accent used by the paper
// theme until the user picks a different theme color.
const paperAccentDefault = "#C9553D"

func paletteFor(dark bool) palette {
	if dark {
		return darkPalette()
	}
	return lightPalette()
}

// paletteForContext returns the active palette for standalone draw callbacks
// (markdown, citations, renderers) where only the dark flag is available.
func paletteForContext(dark bool) palette {
	if !dark && current != nil && current.paperActive {
		return paperPalette()
	}
	return paletteFor(dark)
}

// themeIndex maps the settings mode + system appearance to a palette slot:
// 0 light, 1 dark, 2 paper.
func themeIndex(sysDark bool, mode model.ThemeMode) int {
	switch mode {
	case model.ThemePaper:
		return 2
	case model.ThemeDark:
		return 1
	case model.ThemeLight:
		return 0
	}
	if sysDark {
		return 1
	}
	return 0
}

// effectiveAccent keeps an explicitly chosen accent in light/dark themes.
// The hand-drawn theme intentionally uses its fixed vermilion palette so the
// ink + paper + marker combination always stays harmonious.
func effectiveAccent(s model.Settings, paper bool) string {
	if paper {
		return paperAccentDefault
	}
	if s.Accent == "" {
		return model.DefaultAccent
	}
	return s.Accent
}

// makeTheme builds the mygo ui.Theme used for the whole window. Accent is an
// inverse solid so focused controls, switches and primary buttons read as
// white-on-black (dark mode) or black-on-white (light mode).
func makeTheme(dark bool) *ui.Theme {
	return makeThemeFromPalette(paletteFor(dark))
}

func makeThemeFromPalette(p palette) *ui.Theme {
	dark := p.dark
	var t *ui.Theme
	if dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	t.Background = p.bg
	t.Surface = p.surface
	t.SurfaceHover = p.surfaceHov
	t.SurfacePressed = p.surfacePress
	t.Border = p.border
	t.Text = p.text
	t.TextMuted = p.muted
	t.Accent = p.inverseBg
	t.AccentHover = p.inverseBg
	t.AccentPressed = p.inverseBg
	t.AccentText = p.inverseText
	t.InactiveAccent = p.inverseBg
	t.Selection = ui.RGBA(120, 160, 255, 0.28)
	if !dark {
		t.Selection = ui.RGBA(20, 20, 25, 0.16)
	}
	t.Focus = p.borderStrong
	t.FocusRingWidth = 2
	t.FocusRingOffset = 2
	t.Danger = p.danger
	t.Warning = p.warn
	t.Success = p.ok
	t.Scrollbar = ui.RGBA(160, 160, 170, 0.36)
	if !dark {
		t.Scrollbar = ui.RGBA(80, 80, 90, 0.34)
	}
	t.ScrollbarWidth = 5
	t.ScrollbarStyle = ui.ScrollbarStyle{ThumbWidth: 5, TrackWidth: 11, MinLength: 28}
	t.Radius = 10
	t.Spacing = 4
	t.FontSize = 14
	return t
}

// clamp01 bounds v to [0,1].
func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
