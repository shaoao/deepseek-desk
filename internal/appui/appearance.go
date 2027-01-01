package appui

import (
	"fmt"
	"strings"
	"time"

	"deepmac/internal/i18n"
	"deepmac/internal/model"

	"github.com/egoist/mygo/ui"
)

// accentPalette is the popover grid: three vivid rows, one deep row and one
// neutral row, laid out in the same compact 13-column rhythm as a native
// color well.
var accentPalette = []string{
	"#FFB3BA", "#FFD8A8", "#FFEC99", "#B2F2BB", "#A5D8FF", "#B197FC", "#E599F7", "#FFC9C9", "#C3FAE8", "#D0EBFF", "#FFE8CC", "#EBD5FF", "#C5F6FA",
	"#F28B82", "#FBBC04", "#FDD663", "#81C995", "#8AB4F8", "#AECBFA", "#C58AF9", "#F6AE2D", "#F26419", "#E76F51", "#E9C46A", "#2A9D8F", "#4D96FF",
	"#EA4335", "#F9AB00", "#FAB005", "#34A853", "#4285F4", "#7B61FF", "#A142F4", "#FF6D00", "#F4511E", "#D81B60", "#C2185B", "#00897B", "#1E88E5",
	"#C62828", "#E65100", "#F57F17", "#2E7D32", "#1565C0", "#4527A0", "#6A1B9A", "#AD1457", "#4E342E", "#00695C", "#283593", "#37474F", "#212121",
	"#FFFFFF", "#F5F5F7", "#E5E5EA", "#D1D1D6", "#C7C7CC", "#AEAEB2", "#8E8E93", "#636366", "#48484A", "#3A3A3C", "#2C2C2E", "#1C1C1E", "#000000",
}

var uiWeightOptions = []struct {
	Value int
	Label string
}{
	{0, "系统默认"},
	{400, "常规 400"},
	{500, "中等 500"},
	{600, "半粗 600"},
	{700, "粗体 700"},
}

func uiColorHex(c ui.Color) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

func accentLabel(v string) string {
	for _, d := range accentDefs {
		if d.ID == v {
			return T(d.Label)
		}
	}
	if hex, ok := model.NormalizeAccentHex(v); ok {
		return hex
	}
	return T("主题色")
}

func (a *App) ensureFonts() {
	if a.fontsLoaded {
		return
	}
	a.fontsLoaded = true
	a.fonts = ui.FontFamilies()
}

func (a *App) applyAccent(v string) {
	v = strings.TrimSpace(v)
	if hex, ok := model.NormalizeAccentHex(v); ok {
		v = hex
	} else if !model.IsAccentValue(v) {
		return
	}
	a.svc.PatchSettings(func(st *model.Settings) {
		st.Accent = v
		st.AccentChosen = true
		recent := []string{v}
		for _, old := range st.AccentRecent {
			if old == "" || old == v {
				continue
			}
			if hex, ok := model.NormalizeAccentHex(old); ok {
				old = hex
			}
			dup := false
			for _, r := range recent {
				if r == old {
					dup = true
					break
				}
			}
			if !dup && len(recent) < 7 {
				recent = append(recent, old)
			}
		}
		st.AccentRecent = recent
	})
	a.redraw()
}

func (a *App) applyAccentHexInput() {
	hex, ok := model.NormalizeAccentHex(a.accentHex)
	if !ok {
		a.accentHexErr = true
		a.redraw()
		return
	}
	a.accentHexErr = false
	a.accentHex = hex
	a.accentPopOpen = false
	a.applyAccent(hex)
}

// quickAccents builds the visible swatch strip: all presets, plus a custom
// color when it is active or was recently used.
func quickAccents(s model.Settings) []string {
	out := make([]string, 0, 6)
	for _, d := range accentDefs {
		out = append(out, d.ID)
	}
	cur := s.Accent
	if cur != "" {
		for _, v := range out {
			if v == cur {
				return out[:6]
			}
		}
	}
	// Custom accent active: keep it next to the presets.
	if cur != "" {
		out = append([]string{cur}, out...)
	}
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

// settingsAccentPicker is the Accent Color row with quick swatches and a +
// button that opens the full animated palette popover.
func (a *App) settingsAccentPicker(c *ui.Context, p palette, s model.Settings) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Padding(0, 2).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, T("主题色")).FontSize(13.5).FontWeight(500).TextColor(p.text)
			ui.Text(c, T("点亮按钮、选中项与搜索高亮，支持自定义色值")).FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
		})
		ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
			active := s.Accent
			if active == "" {
				active = model.DefaultAccent
			}
			for _, id := range quickAccents(s) {
				id := id
				col := accentFor(id, p.dark)
				on := active == id
				wrap := ui.Box(c).Key("quick-accent:"+id).Size(28, 28).Radius(14).Center().
					Cursor(ui.CursorPointer).Label(T("主题色：") + accentLabel(id)).
					OnClick(func() { a.applyAccent(id) })
				ringT := float32(0)
				if on {
					ringT = 1
				}
				if wrap.Hovered() {
					ringT = 0.55
				}
				ring := wrap.AnimateTo("ring", ringT, motionHover)
				if rendererReduceMotion(c) {
					ring = ringT
				}
				wrap.Border(1.5, p.text.Alpha(0.78*ring))
				sc := wrap.AnimateTo("sc", pickF(wrap.Hovered(), 1.12, 1.0), motionHover)
				if rendererReduceMotion(c) {
					sc = pickF(wrap.Hovered(), 1.12, 1.0)
				}
				wrap.Scale(sc, sc)
				wrap.Children(func() {
					ui.Box(c).Size(19, 19).Radius(9.5).Background(col).Center().Children(func() {
						if on {
							appIcon(c, iconCheck, 11, accentInkFor(col))
						}
					})
				})
			}
			// "+" opens the full palette; the glyph itself springs to ×.
			open := a.accentPopOpen
			var add ui.Element
			add = ui.Box(c).Key("accent-open").Size(28, 28).Radius(14).Center().
				Cursor(ui.CursorPointer).Label(T("更多主题色")).OnClick(func() {
				a.accentPopOpen = !a.accentPopOpen
				a.accentHexErr = false
				if a.accentPopOpen {
					a.accentPopKey = "accent"
					if b := add.Bounds(); b.W > 0 {
						a.accentPopRect = b
					}
					a.accentHex = uiColorHex(accentFor(active, p.dark))
					a.fontMenuOpen = ""
				}
				a.redraw()
			})
			if open {
				if b := add.Bounds(); b.W > 0 {
					a.accentPopRect = b
				}
			}
			bgT := p.surface
			if add.Hovered() || open {
				bgT = p.surfaceHov
			}
			add.Background(add.AnimateColor("bg", bgT, motionHover)).
				Border(1, pickColor(open, p.accent.Alpha(0.5), p.border))
			rot := add.AnimateTo("rot", pickF(open, 45, 0), motionModalIn)
			if rendererReduceMotion(c) {
				rot = pickF(open, 45, 0)
			}
			sc := add.AnimateTo("sc", pickF(add.Hovered(), 1.1, 1.0), motionHover)
			add.Scale(sc, sc)
			add.Children(func() {
				plus := appIcon(c, iconPlus, 14, pickColor(open, p.accent, p.muted))
				plus.Rotate(rot)
			})
		})
	})
}

// accentPickerOverlay is the floating palette anchored under the + button.
func (a *App) accentPickerOverlay(c *ui.Context, p palette, s model.Settings) {
	if a.accentPopKey == "" {
		return
	}
	popW, popH := float32(438), float32(276)
	pop := ui.Column(c).Key("accent-palette").Width(popW).
		Background(p.surface).Border(1, p.borderStrong).Radius(16).
		Padding(14).Gap(10).
		Shadow(0, 18, 44, 0, shadowColor(p, 0.42)).Clip()
	if p.paper {
		handOutline(pop, p, 15, 0xA1A, handLineNormal)
	}
	target := float32(0)
	anim := motionModalOut
	if a.accentPopOpen {
		target = 1
		anim = motionModalIn
	}
	v := pop.AnimateTo("pop", target, anim)
	if rendererReduceMotion(c) {
		v = target
	}
	if v <= 0.002 {
		a.accentPopKey = ""
		return
	}
	winW, winH := float32(1000), float32(700)
	if a.win != nil {
		if w, h := a.win.ContentSize(); w > 0 && h > 0 {
			winW, winH = float32(w), float32(h)
		}
	}
	left := a.accentPopRect.X + a.accentPopRect.W - popW
	if left < 10 {
		left = 10
	}
	if left+popW > winW-10 {
		left = winW - popW - 10
	}
	top := a.accentPopRect.Y + a.accentPopRect.H + 8
	if top+popH > winH-10 && a.accentPopRect.Y > popH+12 {
		top = a.accentPopRect.Y - popH - 8
	}
	pop.Absolute().Left(left).Top(top).
		Opacity(clamp01(v)).Scale(0.94+0.06*v, 0.94+0.06*v).
		IgnoreInput(!a.accentPopOpen || v < 0.55)

	active := s.Accent
	if active == "" {
		active = model.DefaultAccent
	}
	pop.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, T("选择主题色")).FontSize(12.5).FontWeight(620).TextColor(p.text).Grow(1)
			ui.Text(c, accentLabel(active)).FontSize(11).TextColor(p.faint)
		})
		// 13 × 5 grid.
		ui.Column(c).Gap(6).Children(func() {
			for row := 0; row < 5; row++ {
				ui.Row(c).Gap(6).Children(func() {
					for col := 0; col < 13; col++ {
						hex := accentPalette[row*13+col]
						isOn := strings.EqualFold(active, hex)
						cell := ui.Box(c).Key("pal:"+hex).Size(26, 26).Radius(8).Center().
							Background(ui.Hex(hex)).Border(1, ui.RGBA(0, 0, 0, 0.08)).
							Cursor(ui.CursorPointer).Label(hex).Tooltip(hex).
							OnClick(func() {
								a.accentPopOpen = false
								a.applyAccent(hex)
							})
						sc := cell.AnimateTo("sc", pickF(cell.Hovered(), 1.16, 1.0), motionHover)
						if rendererReduceMotion(c) {
							sc = pickF(cell.Hovered(), 1.16, 1.0)
						}
						cell.Scale(sc, sc)
						cell.Children(func() {
							if isOn {
								appIcon(c, iconCheck, 12, accentInkFor(ui.Hex(hex)))
							}
						})
					}
				})
			}
		})
		ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Box(c).Size(22, 22).Radius(11).Background(accentFor(active, p.dark)).
				Border(1, p.border)
			borderCol := p.border
			if a.accentHexErr {
				borderCol = p.danger
			}
			input := ui.TextInputBase(c.Key("accent-hex"), &a.accentHex).Width(112).Height(30).
				FontSize(12).TextColor(p.text).Placeholder("#RRGGBB").PlaceholderColor(p.faint).
				Background(p.bg).Border(1, borderCol).Radius(8).Padding(0, 9)
			input.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEnter {
					a.applyAccentHexInput()
					return true
				}
				a.accentHexErr = false
				return false
			})
			if a.accentHexErr {
				ui.Text(c, T("格式应为 #RRGGBB")).FontSize(10.5).TextColor(p.danger).Grow(1)
			} else {
				ui.Text(c, T("支持十六进制色值")).FontSize(10.5).TextColor(p.faint).Grow(1)
			}
			apply := ui.Row(c).Height(30).Padding(0, 14).Radius(8).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Label(T("应用主题色")).Background(p.accent).
				OnClick(func() { a.applyAccentHexInput() })
			apply.Children(func() {
				ui.Text(c, T("应用")).FontSize(12).FontWeight(600).TextColor(p.accentInk)
			})
		})
	})
}

// fontSelectButton renders one compact dropdown trigger used for font family
// and weight. Clicking records its bounds and opens the animated overlay.
func (a *App) fontSelectButton(c *ui.Context, p palette, key, menu, label, value string, width float32, grow bool, onClick func(ui.Rect)) ui.Element {
	open := a.fontMenuOpen == menu
	sep := "："
	if i18n.English() {
		sep = ": "
	}
	btn := ui.Row(c).Key(key).Height(30).AlignItems(ui.Center).Gap(6).
		Padding(0, 9).Radius(9).Cursor(ui.CursorPointer).
		Label(label + sep + value).Tooltip(label)
	if !p.paper {
		btn.Border(1, p.border)
	}
	if grow {
		btn.Grow(1)
	} else {
		btn.Width(width)
	}
	btn.OnClick(func() {
		onClick(btn.Bounds())
		a.redraw()
	})
	bgT := p.surface
	if open || btn.Hovered() {
		bgT = p.surfaceHov
	}
	btn.Background(btn.AnimateColor("fs-bg", bgT, motionHover))
	if p.paper {
		style := handLineNormal
		if open {
			style = handLineAccent
		}
		btn = handOutline(btn, p, 9, handSeed("fsel:"+key), style)
	} else {
		btn.BorderColor(btn.AnimateColor("fs-bd", pickColor(open, p.accent.Alpha(0.55), p.border), motionHover))
	}
	rot := btn.AnimateTo("fs-rot", pickF(open, 180, 0), motionModalIn)
	if rendererReduceMotion(c) {
		rot = pickF(open, 180, 0)
	}
	btn.Children(func() {
		ui.Text(c, value).FontSize(12).FontWeight(520).LineHeight(1).TextColor(p.text).
			MaxLines(1).Grow(1)
		appIcon(c, iconChevronD, 11, p.faint).Rotate(rot)
	})
	if open {
		if b := btn.Bounds(); b.W > 0 {
			a.fontMenuRect = b
		}
	}
	return btn
}

func weightLabel(v int) string {
	if v == 0 {
		return T("默认")
	}
	for _, o := range uiWeightOptions {
		if o.Value == v {
			return T(o.Label)
		}
	}
	return fmt.Sprintf(T("字重 %d"), v)
}

// settingsFontRow lays out one card: label, family + weight selects, and a
// live preview in the chosen face.
func (a *App) settingsFontRow(c *ui.Context, p palette, s model.Settings, code bool) {
	a.ensureFonts()
	title := T("界面字体")
	family := s.FontFamily
	weight := s.FontWeight
	famMenu, wMenu := "ui", "ui-weight"
	famKey, wKey := "font-ui", "font-ui-w"
	if code {
		title = T("代码字体")
		family = s.CodeFont
		weight = s.CodeWeight
		famMenu, wMenu = "code", "code-weight"
		famKey, wKey = "font-code", "font-code-w"
	}
	famLabel := T("系统默认")
	if code {
		famLabel = T("Monaco（默认）")
	}
	if family != "" {
		famLabel = family
	}
	card := ui.Column(c).FillWidth().Padding(2, 0).Gap(7)
	card.Children(func() {
		titleW, weightW := float32(84), float32(124)
		if i18n.English() {
			titleW, weightW = 92, 142
		}
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, title).FontSize(13).FontWeight(560).TextColor(p.text).Width(titleW)
			a.fontSelectButton(c, p, famKey, famMenu, title+T("字体"), famLabel, 0, true, func(r ui.Rect) {
				if a.fontMenuOpen == famMenu {
					a.fontMenuOpen = ""
				} else {
					a.fontMenuOpen, a.fontMenuKey = famMenu, famMenu
					a.fontQuery = ""
					a.fontScroll = ui.ScrollState{}
					a.fontFocus = true
					a.fontMenuRect = r
					a.accentPopOpen = false
				}
			})
			a.fontSelectButton(c, p, wKey, wMenu, title+T("字重"), T("字重 · ")+weightLabel(weight), weightW, false, func(r ui.Rect) {
				if a.fontMenuOpen == wMenu {
					a.fontMenuOpen = ""
				} else {
					a.fontMenuOpen, a.fontMenuKey = wMenu, wMenu
					a.fontMenuRect = r
					a.fontQuery = ""
				}
			})
		})
		previewText := T("你好，DeepMac · 敏捷的狐狸跳过懒狗 0123456789")
		if code {
			previewText = `func main() { fmt.Println("Hello, DeepMac") }`
		}
		pv := ui.Text(c, previewText).FontSize(12).LineHeight(1.5).TextColor(p.muted).MaxLines(1).
			Margin(0, 0, 0, 94)
		if family != "" {
			pv.Font(family)
		}
		w := weight
		if w == 0 {
			w = 400
		}
		pv.FontWeight(w)
	})
}

// fontMenuOverlay is the animated searchable font / weight dropdown.
func (a *App) fontMenuOverlay(c *ui.Context, p palette, s model.Settings) {
	if a.fontMenuKey == "" {
		return
	}
	key := a.fontMenuKey
	open := a.fontMenuOpen == key
	isWeight := strings.HasSuffix(key, "-weight")
	code := strings.HasPrefix(key, "code")

	width, maxH := float32(292), float32(326)
	if isWeight {
		width, maxH = 148, 192
	}
	menu := ui.Column(c).Key("font-menu:"+key).Width(width).
		Background(p.surface).Border(1, p.borderStrong).Radius(13).
		Padding(6).Gap(5).
		Shadow(0, 16, 40, 0, shadowColor(p, 0.42)).Clip()
	if p.paper {
		handOutline(menu, p, 12, handSeed("fontmenu:"+key), handLineNormal)
	}
	target := float32(0)
	anim := motionModalOut
	if open {
		target = 1
		anim = motionModalIn
	}
	v := menu.AnimateTo("fm-anim", target, anim)
	if rendererReduceMotion(c) {
		v = target
	}
	if v <= 0.002 {
		a.fontMenuKey = ""
		return
	}
	r := a.fontMenuRect
	// Keep the popup inside the fixed settings panel instead of hanging past
	// its edge.
	panelX, panelY, panelW, panelH := a.settingsPanelRect()
	left := r.X
	if isWeight {
		left = r.X + r.W - width
	}
	if left+width > panelX+panelW-12 {
		left = panelX + panelW - 12 - width
	}
	if left < panelX+12 {
		left = panelX + 12
	}
	top := r.Y + r.H + 6
	if top+maxH > panelY+panelH-12 && r.Y-maxH-6 >= panelY+12 {
		top = r.Y - maxH - 6
	}
	if top+maxH > panelY+panelH-12 {
		top = panelY + panelH - 12 - maxH
	}
	menu.Absolute().Left(left).Top(top).
		Opacity(clamp01(v)).Scale(0.96+0.04*v, 0.96+0.04*v).
		IgnoreInput(!open || v < 0.55)

	closeMenu := func() {
		a.fontMenuOpen = ""
		a.redraw()
	}
	menu.Children(func() {
		if isWeight {
			cur := s.FontWeight
			if code {
				cur = s.CodeWeight
			}
			for _, opt := range uiWeightOptions {
				opt := opt
				active := cur == opt.Value
				row := ui.Row(c).Key("wopt:"+opt.Label).Height(32).FillWidth().AlignItems(ui.Center).Gap(8).
					Padding(0, 9).Radius(8).Cursor(ui.CursorPointer).Label(T(opt.Label)).
					OnClick(func() {
						a.svc.PatchSettings(func(st *model.Settings) {
							if code {
								st.CodeWeight = opt.Value
							} else {
								st.FontWeight = opt.Value
							}
						})
						closeMenu()
					})
				bgT := ui.Transparent
				if active {
					bgT = p.accent.Alpha(0.12)
				} else if row.Hovered() {
					bgT = p.surfaceHov
				}
				row.Background(row.AnimateColor("wbg", bgT, motionHover))
				row.Children(func() {
					wtxt := ui.Text(c, T(opt.Label)).FontSize(12).TextColor(pickColor(active, p.accent, p.text)).Grow(1)
					if opt.Value != 0 {
						wtxt.FontWeight(opt.Value)
					}
					if active {
						appIcon(c, iconCheck, 12, p.accent)
					}
				})
			}
			return
		}
		// Search box.
		searchWrap := ui.Row(c).FillWidth().Height(32).AlignItems(ui.Center).Gap(7).
			Padding(0, 9).Radius(8).Background(p.bg).Border(1, p.border)
		searchWrap.Children(func() {
			appIcon(c, iconSearch, 12, p.faint)
			inp := ui.TextInputBase(c.Key("font-search"), &a.fontQuery).Grow(1).Height(24).
				FontSize(12).TextColor(p.text).Placeholder(T("搜索字体名称")).PlaceholderColor(p.faint)
			if a.fontFocus && open {
				inp.AutoFocus()
				a.fontFocus = false
			}
			inp.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape {
					closeMenu()
					return true
				}
				a.fontScroll = ui.ScrollState{}
				return false
			})
		})
		cur := s.FontFamily
		if code {
			cur = s.CodeFont
		}
		q := strings.ToLower(strings.TrimSpace(a.fontQuery))
		type opt struct {
			name string
			mono bool
		}
		opts := []opt{{"", false}}
		seen := map[string]bool{}
		for _, f := range a.fonts {
			name := f.Name
			if name == "" || strings.HasPrefix(name, ".") || seen[name] {
				continue
			}
			if code && !f.Monospaced {
				continue
			}
			seen[name] = true
			if q != "" && !strings.Contains(strings.ToLower(name), q) {
				continue
			}
			opts = append(opts, opt{name, f.Monospaced})
			if len(opts) >= 120 {
				break
			}
		}
		ui.Scroll(c).Key("font-options-scroll").FillWidth().Height(236).
			TrackScroll(&a.fontScroll).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for _, o := range opts {
					o := o
					active := cur == o.name
					label := o.name
					if label == "" {
						if code {
							label = T("Monaco（默认）")
						} else {
							label = T("系统默认")
						}
					}
					row := ui.Row(c).Key("fopt:"+o.name).Height(30).FillWidth().AlignItems(ui.Center).Gap(8).
						Padding(0, 9).Radius(8).Cursor(ui.CursorPointer).Label(label).
						OnClick(func() {
							a.svc.PatchSettings(func(st *model.Settings) {
								if code {
									st.CodeFont = o.name
								} else {
									st.FontFamily = o.name
								}
							})
							closeMenu()
						})
					bgT := ui.Transparent
					if active {
						bgT = p.accent.Alpha(0.12)
					} else if row.Hovered() {
						bgT = p.surfaceHov
					}
					row.Background(row.AnimateColor("fbg", bgT, motionHover))
					row.Children(func() {
						t := ui.Text(c, label).FontSize(12).TextColor(pickColor(active, p.accent, p.text)).
							MaxLines(1).Grow(1)
						if o.name != "" {
							t.Font(o.name)
						}
						if active {
							appIcon(c, iconCheck, 12, p.accent)
						}
					})
				}
				if len(opts) <= 1 && q != "" {
					ui.Text(c, T("没有匹配的字体")).FontSize(11.5).TextColor(p.faint).Padding(8, 8, 8, 8)
				}
			})
		})
	})
}

const updatesPageVersions = 4

// resetUpdatesSheet prepares the changelog for a fresh open: start with the
// first page of versions, collapse long item lists, and scroll back to top.
func (a *App) resetUpdatesSheet() {
	a.updatesShown = updatesPageVersions
	a.updatesExpanded = nil
	a.updatesScroll = ui.ScrollState{}
}

// releaseItemHead splits the leading clause of a changelog line so it can be
// set as a bold headline with the detail underneath, the way Apple's release
// notes read: short title first, one quiet explanatory sentence second. Lines
// without a short "：" prefix stay as a single paragraph.
// releaseLabel translates the release-notes sheet chrome. Release note items
// themselves stay as written; T falls back to the original text for them.
func releaseLabel(zh string) string { return T(zh) }

func releaseItemHead(item string) (head, body string) {
	item = strings.TrimSpace(item)
	if i := strings.Index(item, "："); i > 0 {
		h := strings.TrimSpace(item[:i])
		b := strings.TrimSpace(item[i+len("："):])
		if b != "" && len([]rune(h)) >= 2 && len([]rune(h)) <= 26 {
			return h, b
		}
	}
	return "", item
}

// updatesModalOverlay shows the changelog as a calm macOS-style sheet: a
// clear typographic hierarchy (big title, version pill, date rail), generous
// spacing, hairline dividers instead of card stacks, and lazy rendering —
// versions load a page at a time as the list nears the bottom, while long
// item lists reveal a few highlights first and expand on demand.
func (a *App) updatesModalOverlay(c *ui.Context, p palette) {
	if !a.updatesOpen && a.updatesRange == "" {
		return
	}
	layer := ui.Box(c).Key("updates-layer").Absolute().Left(0).Top(0).Right(0).Bottom(0)
	target := float32(0)
	anim := motionModalOut
	if a.updatesOpen {
		target = 1
		anim = motionModalIn
	}
	v := layer.AnimateTo("u-anim", target, anim)
	if rendererReduceMotion(c) {
		v = target
	}
	if v <= 0.002 && !a.updatesOpen {
		a.updatesRange = ""
		return
	}
	layer.Modal().Background(ui.RGBA(0, 0, 0, p.scrimA*v)).
		IgnoreInput(!a.updatesOpen).OnClick(func() {
		a.updatesOpen = false
		a.redraw()
	})
	if a.updatesRange == "" {
		a.updatesRange = "all"
		a.resetUpdatesSheet()
	}
	if a.updatesRangeIdx < 0 || a.updatesRangeIdx > 2 {
		a.updatesRangeIdx = 0
	}
	shadowA := float32(0.5)
	if !p.dark {
		shadowA = 0.18
	}
	slide := (1 - saEaseOutCubic(clamp01(v))) * 12
	layer.Children(func() {
		px, py, pw, ph := a.updateOverlayPanelRect(700, 610)
		panel := ui.Column(c).Key("updates-panel").Absolute().Left(px).Top(py).
			Width(pw).Height(ph).
			Background(p.surface).Radius(26).
			Shadow(0, 28, 78, 0, ui.RGBA(0, 0, 0, shadowA*clamp01(v))).
			Opacity(clamp01((v-0.06)/0.94)).Translate(0, slide).Clip()
		if p.paper {
			handOutline(panel, p, 24, 0xA1B, handLineStrong)
		} else {
			panel.Border(1, p.borderStrong)
		}
		// Absorb clicks inside the sheet.
		panel.OnClick(func() {})
		panel.Children(func() {
			ui.Column(c).FillWidth().FillHeight().Children(func() {
				// Header: title + live version pill, one quiet subtitle.
				ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(12).Padding(26, 28, 14, 28).Children(func() {
					ui.Column(c).Grow(1).Gap(5).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
							ui.Text(c, releaseLabel("更新内容")).FontSize(25).FontWeight(720).LetterSpacing(-0.5).TextColor(p.text)
							ui.Row(c).Height(22).Padding(0, 9).Radius(11).Background(p.accent.Alpha(0.12)).
								AlignItems(ui.Center).Children(func() {
								ui.Text(c, "v"+Version).FontSize(11).FontWeight(650).TextColor(p.accent)
							})
						})
						ui.Text(c, releaseLabel("DeepMac 的每一次改进，都按时间收在这里")).
							FontSize(12.5).LineHeight(1.45).TextColor(p.muted)
					})
					iconButton(c, p, iconX, 30, releaseLabel("关闭更新内容"), func() {
						a.updatesOpen = false
						a.redraw()
					})
				})
				a.updateModalBanner(c, p)
				// Range control + version count.
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Padding(0, 28, 16, 28).Children(func() {
					handSegmented(c, p, &a.updatesRangeIdx, "updates-range", []string{releaseLabel("全部版本"), releaseLabel("最近 5 版"), releaseLabel("最近 3 版")}, func() {
						a.updatesRange = []string{"all", "5", "3"}[a.updatesRangeIdx]
						a.updatesShown = updatesPageVersions
						a.updatesExpanded = nil
						a.updatesScroll = ui.ScrollState{}
						a.redraw()
					})
					ui.Box(c).Grow(1)
					ui.Text(c, fmt.Sprintf(releaseLabel("共 %d 个版本"), len(filteredReleaseNotes(a.updatesRange)))).
						FontSize(11.5).FontWeight(500).TextColor(p.faint)
				})
				if p.paper {
					handRule(c, p, 0xA1C)
				} else {
					ui.Box(c).Height(1).FillWidth().Background(p.hairline)
				}

				// Timeline list, lazily paged by version.
				ui.Scroll(c).Key("updates-scroll").FillWidth().Grow(1).TrackScroll(&a.updatesScroll).Children(func() {
					ui.Column(c).FillWidth().Padding(8, 28, 26, 28).Children(func() {
						allNotes := filteredReleaseNotes(a.updatesRange)
						if a.updatesShown <= 0 {
							a.updatesShown = updatesPageVersions
						}
						if a.updatesShown > len(allNotes) {
							a.updatesShown = len(allNotes)
						}
						notes := allNotes[:a.updatesShown]
						for i, rel := range notes {
							rel := rel
							latest := rel.Version == Version
							ui.Column(c).Key("rel:"+rel.Version).FillWidth().
								Padding(18, 0, 22, 0).Gap(12).Children(func() {
								// Version head: number left, date right.
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(9).Children(func() {
									verSize := float32(16.5)
									if latest {
										verSize = 19
									}
									ui.Text(c, "v"+rel.Version).FontSize(verSize).FontWeight(700).
										LetterSpacing(-0.25).LineHeight(1.2).TextColor(p.text)
									if latest {
										ui.Row(c).Height(20).Padding(0, 8).Radius(10).
											Background(p.accent).AlignItems(ui.Center).Children(func() {
											ui.Text(c, releaseLabel("当前版本")).FontSize(10.5).FontWeight(620).
												TextColor(p.accentInk).MaxLines(1)
										})
									}
									ui.Box(c).Grow(1)
									ui.Text(c, rel.Date).FontSize(11.5).FontWeight(500).
										LetterSpacing(0.1).TextColor(p.faint)
								})

								preview := 4
								if latest {
									preview = 4
								}
								expanded := a.updatesExpanded[rel.Version]
								items := rel.Items
								if !expanded && len(items) > preview {
									items = items[:preview]
								}
								ui.Column(c).FillWidth().Gap(11).Children(func() {
									for _, item := range items {
										head, body := releaseItemHead(item)
										ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
											dot := ui.Box(c).Size(5, 5).Radius(2.5).
												Background(p.accent.Alpha(0.55))
											dot.Margin(7, 0, 0, 0)
											if head == "" {
												ui.Text(c, body).FontSize(13).FontWeight(430).
													LineHeight(1.62).TextColor(p.text).Grow(1)
											} else {
												ui.Column(c).Grow(1).Gap(2).Children(func() {
													ui.Text(c, head).FontSize(13).FontWeight(600).
														LineHeight(1.45).TextColor(p.text)
													ui.Text(c, body).FontSize(12.5).FontWeight(420).
														LineHeight(1.62).TextColor(p.muted)
												})
											}
										})
									}
								})
								if len(rel.Items) > preview {
									remaining := len(rel.Items) - preview
									toggleLabel := fmt.Sprintf(releaseLabel("展开其余 %d 条更新"), remaining)
									if expanded {
										toggleLabel = releaseLabel("收起更新内容")
									}
									toggle := ui.Row(c).Key("rel-more:"+rel.Version).Width(160).Height(28).
										Padding(0, 10).Radius(14).Margin(2, 0, 0, 0).
										AlignItems(ui.Center).Gap(4).Cursor(ui.CursorPointer).
										Label(toggleLabel).OnClick(func() {
										if a.updatesExpanded == nil {
											a.updatesExpanded = map[string]bool{}
										}
										a.updatesExpanded[rel.Version] = !a.updatesExpanded[rel.Version]
										a.redraw()
									})
									bgT := ui.Transparent
									if toggle.Hovered() {
										bgT = p.surfaceHov
									}
									toggle.Background(toggle.AnimateColor("rel-more-bg", bgT, motionHover))
									toggle.Children(func() {
										appIcon(c, iconChevronD, 11, p.accent)
										ui.Text(c, toggleLabel).FontSize(12).FontWeight(560).
											LineHeight(1).TextColor(p.accent).MaxLines(1)
									})
								}
							})
							if i < len(notes)-1 || a.updatesShown < len(allNotes) {
								if p.paper {
									handRule(c, p, 0xA1D+uint32(i))
								} else {
									ui.Box(c).Height(1).FillWidth().Background(p.hairline)
								}
							}
						}

						// Lazy loading: one page of versions at a time, triggered
						// when the scroll approaches the bottom (or when the first
						// page doesn't fill the sheet yet).
						if a.updatesShown < len(allNotes) {
							more := ui.Row(c).Key("updates-more").Height(32).Padding(0, 16).
								Radius(16).Background(p.surfaceHov).Center().
								Cursor(ui.CursorPointer).Label(releaseLabel("加载更多版本")).
								OnClick(func() {
									a.updatesShown = min(a.updatesShown+updatesPageVersions, len(allNotes))
									a.redraw()
								})
							more.Margin(16, 0, 0, 0)
							more.Children(func() {
								ui.Text(c, fmt.Sprintf(releaseLabel("加载更多版本 · 还有 %d 个"), len(allNotes)-a.updatesShown)).
									FontSize(12).FontWeight(550).TextColor(p.muted)
							})
							nearBottom := a.updatesScroll.MaxY > 0 &&
								a.updatesScroll.Y >= a.updatesScroll.MaxY-110
							if nearBottom || a.updatesScroll.MaxY == 0 {
								a.updatesShown = min(a.updatesShown+updatesPageVersions, len(allNotes))
								c.After(24 * time.Millisecond)
							}
						} else if len(allNotes) > updatesPageVersions {
							ui.Row(c).FillWidth().Height(30).Center().Margin(10, 0, 0, 0).Children(func() {
								ui.Text(c, fmt.Sprintf(releaseLabel("已显示全部 %d 个版本"), len(allNotes))).
									FontSize(11.5).TextColor(p.faint)
							})
						}
					})
				})
			})
		})
	})
}

// motionPopIn is the shared spring for SelectBase popups (theme / updates).
var motionPopIn = ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.14}}
