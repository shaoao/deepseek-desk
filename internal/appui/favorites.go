package appui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

const (
	favoriteKindCard    = "card"
	favoriteKindChart   = "chart"
	favoriteKindOther   = "other"
	favoriteMaxCount    = 100
	favoritePanelW      = float32(880)
	favoritePanelH      = float32(684)
	favoriteRemovalTime = 190 * time.Millisecond
	// Live previews are capped so a large collection never creates many
	// WebViews or Mermaid render jobs at once; further cards open on demand.
	favoriteLiveLimit = 16
)

type cardFavorite struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Source   string `json:"source"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	AddedAt  int64  `json:"added_at"`
	Pinned   bool   `json:"pinned,omitempty"`
}

func (a *App) favoritesFile() string {
	p := a.rendererPromptFile()
	if strings.TrimSpace(p) == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(p), "card-favorites.json")
}

// loadFavorites lazily reads the saved collection. Corrupt or missing files are
// treated as an empty collection so the rest of the app never fails to start.
func (a *App) loadFavorites() {
	if a.favoritesLoaded {
		return
	}
	a.favoritesLoaded = true
	path := a.favoritesFile()
	if strings.TrimSpace(path) == "" {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var items []cardFavorite
	if json.Unmarshal(b, &items) != nil {
		return
	}
	clean := make([]cardFavorite, 0, len(items))
	seen := map[string]bool{}
	for _, f := range items {
		f.Kind = strings.TrimSpace(f.Kind)
		f.Source = strings.TrimSpace(f.Source)
		if f.Kind == "" || f.Source == "" {
			continue
		}
		if f.ID == "" {
			f.ID = favoriteItemID(f.Kind, f.Source)
		}
		if seen[f.ID] {
			continue
		}
		seen[f.ID] = true
		if title, subtitle := favoriteMeta(f.Kind, f.Source); strings.TrimSpace(title) != "" {
			f.Title = title
			f.Subtitle = subtitle
		}
		if strings.TrimSpace(f.Title) == "" {
			f.Title = T("卡片")
		}
		if strings.TrimSpace(f.Subtitle) == "" {
			f.Subtitle = T(rendererKindLabel(f.Kind))
		}
		clean = append(clean, f)
	}
	a.favorites = clean
}

func (a *App) saveFavorites() {
	path := a.favoritesFile()
	if strings.TrimSpace(path) == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	b, err := json.MarshalIndent(a.favorites, "", "  ")
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

func favoriteItemID(kind, source string) string {
	return kind + ":" + rendererHash(kind, source)
}

func (a *App) favoriteIndex(kind, source string) int {
	a.loadFavorites()
	id := favoriteItemID(kind, source)
	for i := range a.favorites {
		if a.favorites[i].ID == id {
			return i
		}
	}
	return -1
}

func (a *App) isFavorite(kind, source string) bool {
	return a.favoriteIndex(kind, source) >= 0
}

// favoriteMeta extracts a short, human title from the card source without
// changing the saved source. It never renders or creates a WebView.
func favoriteMeta(kind, source string) (title, subtitle string) {
	switch kind {
	case rendererKindCard:
		if spec, err := cardParse(source); err == nil && spec != nil {
			title = strings.TrimSpace(spec.Title)
			subtitle = favoriteCardTypeName(spec.Type)
		}
		if title == "" {
			title = T("卡片")
		}
		if subtitle == "" {
			subtitle = T("卡片")
		}
	case rendererKindChart:
		if spec, err := chartParse(source); err == nil && spec != nil {
			title = strings.TrimSpace(spec.Title)
			if title == "" {
				title = T("数据图表")
			}
			subtitle = strings.ToUpper(strings.TrimSpace(spec.Type)) + " · " + T("数据图表")
		} else {
			title = T("数据图表")
			subtitle = T("图表")
		}
	case rendererKindMermaid:
		typ := favoriteMermaidType(source)
		title = typ
		if title == "" {
			title = T("Mermaid 图")
		}
		subtitle = T("Mermaid 图")
	case rendererKindHTMLApp:
		title = T("HTML 沙盒")
		subtitle = T("网页")
	default:
		title = T("卡片")
		subtitle = T(rendererKindLabel(kind))
	}
	return title, subtitle
}

func favoriteCardTypeName(typ string) string {
	names := map[string]string{
		"quiz": T("随堂测验"), "flashcard": T("记忆卡片"), "compare": T("方案对比"),
		"recipe": T("食谱"), "itinerary": T("行程"), "timer": T("计时器"),
		"weather": T("天气"), "stats": T("数据概览"), "checklist": T("清单"),
		"wheel": T("转盘抽签"), "mortgage": T("房贷计算"), "word": T("单词卡片"),
		"tutorial": T("分步教程"), "poll": T("投票"), "rating": T("评分"),
		"timeline": T("时间线"), "proscons": T("优缺点"), "faq": T("常见问题"),
		"budget": T("预算明细"), "countdown": T("倒数日"), "palette": T("配色卡"),
		"html": T("自定义组件"),
	}
	if s, ok := names[strings.ToLower(strings.TrimSpace(typ))]; ok {
		return s
	}
	return T("卡片")
}

func favoriteMermaidType(source string) string {
	for _, line := range strings.Split(source, "\n") {
		l := strings.TrimSpace(line)
		if l == "" || strings.HasPrefix(l, "%%") {
			continue
		}
		low := strings.ToLower(l)
		switch {
		case strings.HasPrefix(low, "flowchart") || strings.HasPrefix(low, "graph"):
			return T("流程图")
		case strings.HasPrefix(low, "sequencediagram"):
			return T("时序图")
		case strings.HasPrefix(low, "mindmap"):
			return T("思维导图")
		case strings.HasPrefix(low, "gantt"):
			return T("甘特图")
		case strings.HasPrefix(low, "timeline"):
			return T("时间线")
		case strings.HasPrefix(low, "classdiagram"):
			return T("类图")
		case strings.HasPrefix(low, "statediagram"):
			return T("状态图")
		case strings.HasPrefix(low, "erdiagram"):
			return T("ER 图")
		case strings.HasPrefix(low, "pie"):
			return T("饼图")
		}
		break
	}
	return T("Mermaid 图")
}

// toggleFavorite adds or removes a card from the collection. All renderer
// cards share this path, so every native card, chart, Mermaid diagram and HTML
// sandbox card can be saved and reopened later.
func (a *App) toggleFavorite(kind, source string) bool {
	a.loadFavorites()
	id := favoriteItemID(kind, source)
	now := time.Now()
	for i := range a.favorites {
		if a.favorites[i].ID == id {
			a.favorites = append(a.favorites[:i], a.favorites[i+1:]...)
			a.favoritesPulseID = id
			a.favoritesPulseAt = now
			a.saveFavorites()
			a.showToast(T("已从收藏夹移除"))
			a.redraw()
			return false
		}
	}
	title, subtitle := favoriteMeta(kind, source)
	item := cardFavorite{ID: id, Kind: kind, Source: source, Title: title, Subtitle: subtitle, AddedAt: now.UnixMilli()}
	a.favorites = append(a.favorites, item)
	for len(a.favorites) > favoriteMaxCount {
		drop := -1
		for i := range a.favorites {
			if !a.favorites[i].Pinned {
				drop = i
				break
			}
		}
		if drop < 0 {
			break
		}
		a.favorites = append(a.favorites[:drop], a.favorites[drop+1:]...)
	}
	a.favoritesPulseID = id
	a.favoritesPulseAt = now
	a.saveFavorites()
	a.showToast(T("已收藏到卡片收藏夹"))
	a.redraw()
	return true
}

func (a *App) openFavorites() {
	a.loadFavorites()
	if a.favoritesOpen {
		a.closeFavorites()
		return
	}
	a.favoritesOpen = true
	a.favoritesQuery = ""
	a.favoritesFilter = ""
	a.favoritesLastQuery = ""
	a.favoritesScroll = ui.ScrollState{}
	a.favoritesFocus = false
	a.favoritesRemoving = ""
	a.favoritesRemovingAt = time.Time{}
	a.redraw()
}

func (a *App) closeFavorites() {
	if !a.favoritesOpen {
		return
	}
	a.favoritesOpen = false
	a.favoritesFocus = false
	a.redraw()
}

func (a *App) sortedFavorites() []cardFavorite {
	a.loadFavorites()
	out := append([]cardFavorite(nil), a.favorites...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		return out[i].AddedAt > out[j].AddedAt
	})
	return out
}

func (a *App) filteredFavorites() []cardFavorite {
	all := a.sortedFavorites()
	q := strings.ToLower(strings.TrimSpace(a.favoritesQuery))
	kindFilter := a.favoritesFilter
	out := make([]cardFavorite, 0, len(all))
	for _, f := range all {
		if kindFilter != "" {
			switch kindFilter {
			case favoriteKindCard:
				if f.Kind != rendererKindCard {
					continue
				}
			case favoriteKindChart:
				if f.Kind != rendererKindChart {
					continue
				}
			case favoriteKindOther:
				if f.Kind == rendererKindCard || f.Kind == rendererKindChart {
					continue
				}
			}
		}
		if q != "" {
			hay := strings.ToLower(f.Title + " " + f.Subtitle + " " + f.Source)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, f)
	}
	return out
}

func (a *App) windowContentSize() (float32, float32) {
	winW, winH := float32(1120), float32(720)
	if a.win != nil {
		if w, h := a.win.ContentSize(); w > 0 && h > 0 {
			winW, winH = float32(w), float32(h)
		}
	}
	return winW, winH
}

func (a *App) favoritesPanelRect() (float32, float32, float32, float32) {
	winW, winH := a.windowContentSize()
	w := favoritePanelW
	if w > winW*0.94 {
		w = winW * 0.94
	}
	if w < 300 {
		w = winW - 16
	}
	h := favoritePanelH
	if len(a.favorites) == 0 {
		h = 424
	}
	if h > winH*0.88 {
		h = winH * 0.88
	}
	if h < 320 {
		h = winH - 16
	}
	x := (winW - w) / 2
	y := (winH - h) / 2
	if x < 8 {
		x = 8
	}
	if y < 8 {
		y = 8
	}
	return x, y, w, h
}

// favoritesOverlay is the centered card collection dialog: a quiet header,
// live search + type filters, and a two-column grid of live previews that can
// be used right away, opened fullscreen, pinned, reused in the composer or
// removed. Everything stacks above the transcript with a soft scale/opacity
// entrance and short staggered tile motion.
func (a *App) favoritesOverlay(c *ui.Context, p palette) {
	a.loadFavorites()
	layer := ui.Box(c).Key("favorites-overlay").Absolute().Left(0).Top(0).Right(0).Bottom(0)
	target := float32(0)
	anim := motionModalOut
	if a.favoritesOpen {
		target = 1
		anim = motionModalIn
	}
	t := layer.AnimateTo("favorites-modal", target, anim)
	layer.IgnoreInput(!a.favoritesOpen)
	if t <= 0.002 {
		return
	}
	layer.Modal()
	if !p.paper {
		layer.Material(glass.Blur{Radius: 26})
	}
	layer.Background(scrimColorA(p, p.scrimA*t)).OnClick(func() {
		if a.favoritesOpen {
			a.closeFavorites()
		}
	})
	layer.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEscape && a.favoritesOpen {
			if a.favoritesQuery != "" {
				a.favoritesQuery = ""
				a.favoritesLastQuery = ""
				a.redraw()
			} else {
				a.closeFavorites()
			}
			return true
		}
		return false
	})
	px, py, pw, ph := a.favoritesPanelRect()
	// The panel height eases between the compact empty state and the full
	// collection grid, and stays centered while it settles.
	winW, winH := a.windowContentSize()
	animH := ph
	if !rendererReduceMotion(c) {
		animH = layer.AnimateTo("favorites-h", ph, motionModalIn)
	}
	px = (winW - pw) / 2
	if px < 8 {
		px = 8
	}
	py = (winH - animH) / 2
	if py < 8 {
		py = 8
	}
	ph = animH
	layer.Children(func() {
		panelBG := p.surface
		if p.paper {
			panelBG = p.bg
		}
		panel := ui.Column(c).Key("favorites-panel").Focusable().
			Absolute().Left(px).Top(py).Width(pw).Height(ph).
			Background(panelBG).Radius(22).
			Shadow(0, 26, 68, 0, ui.RGBA(0, 0, 0, ifFloat(p.dark, 0.5, 0.20)*t)).
			Opacity(clamp01((t - 0.10) / 0.90)).Clip()
		if p.paper {
			handOutline(panel, p, 22, 0xFA01, handLineStrong)
		} else {
			panel.Border(1, p.borderStrong)
		}
		sc := 0.975 + 0.025*t
		panel.Scale(sc, sc)
		panel.OnClick(func() {})
		panel.Children(func() {
			a.favoritesHeader(c, p, pw)
			if p.paper {
				handRule(c, p, 0xFA02)
			} else {
				ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			}
			a.favoritesToolbar(c, p, pw)
			if p.paper {
				handRule(c, p, 0xFA03)
			} else {
				ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			}
			a.favoritesBody(c, p, pw, ph)
		})
		if p.paper {
			handTape(c, p, 70, -5).Absolute().Left(px + 34).Top(py - 6).
				Opacity(clamp01((t - 0.12) / 0.88))
		}
	})
}

func (a *App) favoritesHeader(c *ui.Context, p palette, pw float32) {
	ui.Row(c).FillWidth().Height(72).AlignItems(ui.Center).Gap(12).
		Padding(14, 18, 12, 18).Children(func() {
		badge := ui.Box(c).Size(38, 38).Radius(12).Center().Background(p.accent.Alpha(0.12)).Shrink(0)
		if p.paper {
			handOutline(badge, p, 12, 0xFA10, handLineAccent)
		}
		badge.Children(func() {
			appIcon(c, iconBookmark, 18, p.accent)
		})
		ui.Column(c).Grow(1).Gap(3).Clip().Children(func() {
			ui.Text(c, T("卡片收藏夹")).FontSize(17).FontWeight(660).LetterSpacing(-0.2).TextColor(p.text).MaxLines(1)
			n := len(a.favorites)
			sub := T("在任意卡片右上角点一下书签，就能收进这里随时复用")
			if n > 0 {
				sub = fmt.Sprintf(T("%d 张收藏 · 点击卡片直接使用，也可以全屏打开或插入输入框复用"), n)
			}
			ui.Text(c, sub).FontSize(11.5).TextColor(p.muted).MaxLines(1)
		})
		iconButton(c, p, iconX, 28, T("关闭收藏夹"), func() { a.closeFavorites() })
	})
}

func (a *App) favoritesToolbar(c *ui.Context, p palette, pw float32) {
	all := a.sortedFavorites()
	counts := map[string]int{"": len(all), favoriteKindCard: 0, favoriteKindChart: 0, favoriteKindOther: 0}
	for _, f := range all {
		switch f.Kind {
		case rendererKindCard:
			counts[favoriteKindCard]++
		case rendererKindChart:
			counts[favoriteKindChart]++
		default:
			counts[favoriteKindOther]++
		}
	}
	ui.Row(c).FillWidth().Height(54).AlignItems(ui.Center).Gap(8).
		Padding(8, 18, 8, 18).Children(func() {
		field := ui.Row(c).Key("fav-search-field").Grow(1).Height(34).Radius(10).
			AlignItems(ui.Center).Gap(7).Padding(0, 10, 0, 10).Background(p.bg)
		if p.paper {
			handOutline(field, p, 10, 0xFA20, handLineSoft)
		} else {
			field.Border(1, p.hairline)
		}
		field.Children(func() {
			appIcon(c, iconSearch, 13, p.faint).Shrink(0)
			inp := ui.TextInputBase(c.Key("fav-search-input"), &a.favoritesQuery).Grow(1).Height(26).
				FontSize(13).TextColor(p.text).Placeholder(T("搜索收藏的卡片")).
				PlaceholderColor(p.faint).CaretWidth(1.6).CaretColor(p.accent).Label(T("搜索收藏的卡片"))
			if a.favoritesFocus {
				inp.AutoFocus()
				a.favoritesFocus = false
			}
			inp.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape {
					if a.favoritesQuery != "" {
						a.favoritesQuery = ""
						a.favoritesLastQuery = ""
						a.favoritesScroll = ui.ScrollState{}
						a.redraw()
						return true
					}
					a.closeFavorites()
					return true
				}
				a.favoritesLastQuery = ""
				return false
			})
			if a.favoritesOpen && a.favoritesQuery != a.favoritesLastQuery {
				a.favoritesLastQuery = a.favoritesQuery
				a.favoritesScroll = ui.ScrollState{}
			}
			if a.favoritesQuery != "" {
				clr := ui.Box(c).Size(20, 20).Radius(10).Center().Shrink(0).
					Cursor(ui.CursorPointer).Label(T("清空搜索")).OnClick(func() {
					a.favoritesQuery = ""
					a.favoritesLastQuery = ""
					a.favoritesFocus = true
					a.favoritesScroll = ui.ScrollState{}
					a.redraw()
				})
				clr.Background(pick(clr.Hovered(), p.hoverRow, ui.Transparent))
				clr.Children(func() {
					appIcon(c, iconX, 11, p.muted)
				})
			}
		})
		// Type filters as a compact segmented control with live counts.
		seg := ui.Row(c).Height(34).Padding(2).Gap(1).Radius(11).Background(p.surfaceHov).Shrink(0)
		seg.Children(func() {
			filters := []struct{ id, label string }{
				{"", T("全部")}, {favoriteKindCard, T("卡片")}, {favoriteKindChart, T("图表")}, {favoriteKindOther, T("其他")},
			}
			for _, f := range filters {
				f := f
				on := a.favoritesFilter == f.id
				label := f.label
				if c := counts[f.id]; c > 0 {
					label = fmt.Sprintf("%s %d", f.label, c)
				}
				btn := ui.Row(c).Key("fav-filter:"+f.id).Height(30).Padding(0, 10).Radius(9).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label).OnClick(func() {
					if a.favoritesFilter != f.id {
						a.favoritesFilter = f.id
						a.favoritesScroll = ui.ScrollState{}
						a.redraw()
					}
				})
				bgT := ui.Transparent
				fgT := p.muted
				if on {
					bgT = p.bg
					fgT = p.text
					if !p.paper {
						bgT = rendererSurfaceColor(p)
					}
				} else if btn.Hovered() {
					bgT = p.surface
					fgT = p.text
				}
				btn.Background(btn.AnimateColor("favf-bg", bgT, motionHover)).Children(func() {
					ui.Text(c, label).FontSize(11.5).FontWeight(pickInt(on, 600, 520)).TextColor(fgT)
				})
			}
		})
	})
}

func (a *App) favoritesBody(c *ui.Context, p palette, pw, ph float32) {
	items := a.filteredFavorites()
	if len(a.favorites) == 0 {
		ui.Column(c).Grow(1).FillWidth().Center().Gap(10).Padding(24, 24, 24, 24).Children(func() {
			ring := ui.Box(c).Size(66, 66).Radius(22).Center().Background(p.surfaceHov)
			if p.paper {
				handOutline(ring, p, 22, 0xFA30, handLineSoft)
			}
			ring.Children(func() {
				appIcon(c, iconBookmark, 26, p.faint)
			})
			ui.Text(c, T("还没有收藏卡片")).FontSize(14.5).FontWeight(600).TextColor(p.text)
			ui.Text(c, T("在任意卡片右上角点一下书签，就能把它收进这里，随时打开复用")).FontSize(12).TextColor(p.muted).TextAlign(ui.Center)
			softButton(c, p, T("去渲染器演示看看"), false, func() {
				a.closeFavorites()
				a.openRendererDemo()
			})
		})
		return
	}
	if len(items) == 0 {
		ui.Column(c).Grow(1).FillWidth().Center().Gap(6).Padding(24, 24, 24, 24).Children(func() {
			ui.Text(c, T("没有匹配的收藏")).FontSize(13.5).FontWeight(580).TextColor(p.muted)
			ui.Text(c, T("换个关键词或切换分类试试")).FontSize(11.5).TextColor(p.faint)
		})
		return
	}
	cols := 2
	if pw < 700 {
		cols = 1
	}
	ui.Scroll(c).Key("favorites-scroll").Grow(1).FillWidth().TrackScroll(&a.favoritesScroll).Children(func() {
		ui.Column(c).FillWidth().Padding(12, 16, 20, 18).Gap(14).Children(func() {
			for rowStart := 0; rowStart < len(items); rowStart += cols {
				rowEnd := rowStart + cols
				if rowEnd > len(items) {
					rowEnd = len(items)
				}
				ui.Row(c).Key("fav-row:" + items[rowStart].ID).FillWidth().AlignItems(ui.Start).Gap(14).Children(func() {
					for i := rowStart; i < rowEnd; i++ {
						a.favoriteTile(c, p, items[i], i)
					}
					for i := rowEnd; i < rowStart+cols; i++ {
						ui.Box(c).Grow(1).Basis(0)
					}
				})
			}
		})
	})
}

func (a *App) favoriteTile(c *ui.Context, p palette, f cardFavorite, idx int) {
	removing := a.favoritesRemoving == f.ID
	fade := float32(1)
	if removing {
		el := float32(time.Since(a.favoritesRemovingAt)) / float32(favoriteRemovalTime)
		fade = clamp01(1 - el)
		if fade > 0 {
			c.After(16 * time.Millisecond)
		}
	}
	delay := time.Duration(idx%6) * 32 * time.Millisecond
	tile := ui.Column(c).Key("fav-tile:"+f.ID).Grow(1).Basis(0).Gap(7).Padding(0, 0, 2, 0).
		Opacity(fade).Scale(0.97+0.03*fade, 0.97+0.03*fade)
	if !rendererReduceMotion(c) && !removing {
		tile.Transition(ui.ElementTransition{
			Animation: &ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut, Delay: delay},
			Enter:     &ui.Motion{Opacity: 0, Y: 12, Scale: 0.985},
			Position:  true,
		})
	}
	tile.Children(func() {
		// Quiet tile header: type icon, title/meta, then four compact actions.
		ui.Row(c).FillWidth().Height(30).AlignItems(ui.Center).Gap(4).Padding(0, 2, 0, 4).Children(func() {
			appIcon(c, favoriteKindIcon(f.Kind), 13, p.accent).Shrink(0)
			ui.Column(c).Grow(1).Gap(0).Clip().Children(func() {
				ui.Text(c, f.Title).FontSize(12.5).FontWeight(600).TextColor(p.text).MaxLines(1)
				meta := f.Subtitle
				if when := favoriteTimeLabel(f.AddedAt); when != "" {
					meta += " · " + when
				}
				ui.Text(c, meta).FontSize(10).TextColor(p.faint).MaxLines(1)
			})
			hash := rendererHash(f.Kind, f.Source)
			toolBtn := func(key string, icon *iconDef, tip string, active bool, onClick func()) {
				b := ui.Box(c).Key("fav-act:"+key+":"+f.ID).Size(25, 25).Radius(7).Center().Shrink(0).
					Cursor(ui.CursorPointer).Tooltip(tip).Label(tip).OnClick(onClick)
				bgT := ui.Transparent
				if active || b.Hovered() {
					bgT = p.surfaceHov
				}
				b.Background(b.AnimateColor("favact-bg", bgT, rendererHoverDur(c))).Children(func() {
					appIcon(c, icon, 13, pick(active, p.accent, p.muted))
				})
			}
			toolBtn("open", iconExpand, T("全屏打开"), false, func() {
				if f.Kind == rendererKindHTMLApp {
					a.closeFavorites()
					a.openHTMLPreviewPanel(f.Source)
					return
				}
				a.openRendererFullscreen(f.Kind, f.Source, hash)
			})
			toolBtn("reuse", iconCompose, T("插入到输入框复用"), false, func() { a.reuseFavorite(f) })
			toolBtn("pin", pickIcon(f.Pinned, iconPinFill, iconPin), pickText(f.Pinned, T("取消置顶"), T("置顶")), f.Pinned, func() {
				for i := range a.favorites {
					if a.favorites[i].ID == f.ID {
						a.favorites[i].Pinned = !a.favorites[i].Pinned
						break
					}
				}
				a.saveFavorites()
				a.favoritesScroll = ui.ScrollState{}
				a.redraw()
			})
			toolBtn("copy", iconCopy, T("复制源码"), false, func() {
				c.WriteClipboard(f.Source)
				a.rendererMarkCopied(hash)
			})
			del := ui.Box(c).Key("fav-del:"+f.ID).Size(25, 25).Radius(7).Center().Shrink(0).
				Cursor(ui.CursorPointer).Tooltip(T("删除收藏")).Label(T("删除收藏")).OnClick(func() {
				if a.favoritesRemoving != "" {
					return
				}
				a.favoritesRemoving = f.ID
				a.favoritesRemovingAt = time.Now()
				a.redraw()
				win := a.win
				time.AfterFunc(favoriteRemovalTime+20*time.Millisecond, func() {
					if win == nil || win.IsDestroyed() {
						return
					}
					win.Update(func() {
						if a.favoritesRemoving != f.ID {
							return
						}
						for i := range a.favorites {
							if a.favorites[i].ID == f.ID {
								a.favorites = append(a.favorites[:i], a.favorites[i+1:]...)
								break
							}
						}
						a.favoritesRemoving = ""
						a.favoritesRemovingAt = time.Time{}
						a.saveFavorites()
						a.showToast(T("已从收藏夹移除"))
						a.redraw()
					})
				})
			})
			delBG := ui.Transparent
			if del.Hovered() {
				delBG = p.danger.Alpha(0.12)
			}
			del.Background(del.AnimateColor("favdel-bg", delBG, rendererHoverDur(c))).Children(func() {
				appIcon(c, iconTrash, 13, pick(del.Hovered(), p.danger, p.muted))
			})
		})
		// Live preview. HTML sandboxes are represented by a lightweight tile
		// to avoid spinning up a WebView for every saved widget; they open in
		// the fullscreen/side preview on demand.
		if favoriteIsHeavyHTML(f) {
			a.favoriteHeavyPlaceholder(c, p, f)
		} else if idx >= favoriteLiveLimit {
			a.favoriteStaticPlaceholder(c, p, f)
		} else {
			dark := rendererIsDark(c)
			entry := a.rendererEnsure(f.Kind, f.Source, dark)
			st := a.rend.uiState(favoriteItemID(f.Kind, f.Source))
			a.rendererPreview(c, p, st, entry, false, "fav:"+f.ID)
		}
	})
}

func favoriteIsHeavyHTML(f cardFavorite) bool {
	if f.Kind == rendererKindHTMLApp {
		return true
	}
	if f.Kind == rendererKindCard && strings.Contains(f.Source, `"type":"html"`) {
		return true
	}
	return false
}

func (a *App) favoriteHeavyPlaceholder(c *ui.Context, p palette, f cardFavorite) {
	box := ui.Column(c).Key("fav-heavy:" + f.ID).FillWidth().Height(148).Center().Gap(8).Radius(18).
		Background(rendererSurfaceColor(p))
	if p.paper {
		box = handOutline(box, p, 18, handSeed("favheavy:"+f.ID), handLineNormal)
	} else {
		box.Border(1, p.border)
	}
	box.Cursor(ui.CursorPointer).Label(T("打开自定义组件")).OnClick(func() {
		if f.Kind == rendererKindHTMLApp {
			a.closeFavorites()
			a.openHTMLPreviewPanel(f.Source)
			return
		}
		a.openRendererFullscreen(f.Kind, f.Source, f.ID)
	})
	box.Children(func() {
		circle := ui.Box(c).Size(40, 40).Radius(13).Center().Background(p.accent.Alpha(0.10))
		circle.Children(func() {
			appIcon(c, iconCode, 18, p.accent)
		})
		ui.Text(c, T("自定义 HTML 组件")).FontSize(13).FontWeight(600).TextColor(p.text)
		ui.Text(c, T("点击打开交互预览，不占用后台资源")).FontSize(11).TextColor(p.muted)
	})
}

func (a *App) favoriteStaticPlaceholder(c *ui.Context, p palette, f cardFavorite) {
	box := ui.Column(c).Key("fav-static:" + f.ID).FillWidth().Height(148).Center().Gap(8).Radius(18).
		Background(rendererSurfaceColor(p))
	if p.paper {
		box = handOutline(box, p, 18, handSeed("favstatic:"+f.ID), handLineNormal)
	} else {
		box.Border(1, p.border)
	}
	box.Cursor(ui.CursorPointer).Label(T("点击打开预览")).OnClick(func() {
		a.openRendererFullscreen(f.Kind, f.Source, rendererHash(f.Kind, f.Source))
	})
	box.Children(func() {
		circle := ui.Box(c).Size(40, 40).Radius(13).Center().Background(p.accent.Alpha(0.10))
		circle.Children(func() {
			appIcon(c, favoriteKindIcon(f.Kind), 18, p.accent)
		})
		ui.Text(c, f.Title).FontSize(13).FontWeight(600).TextColor(p.text).MaxLines(1)
		ui.Text(c, T("点击打开预览")).FontSize(11).TextColor(p.muted)
	})
}

func (a *App) reuseFavorite(f cardFavorite) {
	fence := "card"
	switch f.Kind {
	case rendererKindChart:
		fence = "chart"
	case rendererKindMermaid:
		fence = "mermaid"
	case rendererKindHTMLApp:
		fence = "html"
	}
	src := strings.TrimSpace(f.Source)
	if fence == "card" {
		if spec, err := cardParse(src); err == nil && spec != nil && spec.Type == "html" {
			// Keep custom HTML cards on the card fence.
			fence = "card"
		}
	}
	body := "```" + fence + "\n" + src + "\n```\n"
	if strings.TrimSpace(a.input) == "" {
		a.input = body
	} else {
		a.input = strings.TrimRight(a.input, "\n") + "\n\n" + body
	}
	a.closeFavorites()
	a.focusInput = true
	a.showToast(T("已插入到输入框，可以直接编辑或发送"))
	a.redraw()
}

func favoriteKindIcon(kind string) *iconDef {
	switch kind {
	case rendererKindChart:
		return iconSpark
	case rendererKindMermaid:
		return iconCode
	case rendererKindHTMLApp:
		return iconCode
	default:
		return iconPage
	}
}

func favoriteTimeLabel(ms int64) string {
	if ms <= 0 {
		return ""
	}
	t := time.UnixMilli(ms)
	now := time.Now()
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return T("今天")
	}
	if y := now.AddDate(0, 0, -1); y.Year() == y1 && y.Month() == m1 && y.Day() == d1 {
		return T("昨天")
	}
	if y1 == y2 {
		return t.Format("01-02")
	}
	return t.Format("2006-01-02")
}

// favoriteIconButton renders the small bookmark control used in renderer
// headers, toolbars and the sidebar collection entry. The floating variant
// carries its own quiet surface; the plain variant sits inline with existing
// header controls.
func (a *App) favoriteIconButton(c *ui.Context, p palette, kind, source string, size float32, floating bool, keyHint string) ui.Element {
	a.loadFavorites()
	id := favoriteItemID(kind, source)
	fav := a.isFavorite(kind, source)
	pulse := a.favoritesPulseID == id && !a.favoritesPulseAt.IsZero() && time.Since(a.favoritesPulseAt) < 230*time.Millisecond
	if pulse {
		c.After(240 * time.Millisecond)
	}
	btn := ui.Box(c).Key("fav-btn:"+keyHint+":"+id).Size(size, size).Radius(size * 0.30).Center().
		Cursor(ui.CursorPointer).Label(pickText(fav, T("取消收藏卡片"), T("收藏卡片"))).
		Tooltip(pickText(fav, T("取消收藏卡片"), T("收藏卡片")))
	hovered, pressed := btn.Hovered(), btn.Pressed()
	bgT := ui.Transparent
	if floating {
		bgT = p.surface.Alpha(0.92)
		if p.paper {
			bgT = p.bg.Alpha(0.94)
		}
	}
	if hovered {
		bgT = p.surfaceHov
		if floating && p.paper {
			bgT = p.noteButter.Alpha(0.55)
		}
	}
	if pressed {
		bgT = p.surfacePress
	}
	scT := float32(1)
	if pressed {
		scT = 0.92
	}
	if pulse {
		scT = 1.16
	}
	sc := btn.AnimateTo("fav-scale", scT, motionPress)
	bg := btn.AnimateColor("fav-bg", bgT, motionHover)
	btn.Background(bg).Scale(sc, sc)
	if floating {
		if p.paper {
			handOutline(btn, p, size*0.30, handSeed("fav:"+id), handLineSoft)
		} else {
			btn.Border(1, p.border.Alpha(0.9)).Shadow(0, 3, 10, 0, rendererShadow(p))
		}
	}
	btn.OnClick(func() {
		a.toggleFavorite(kind, source)
	})
	btn.Children(func() {
		icon := iconBookmark
		col := p.muted
		if fav {
			icon = iconBookmarkFill
			col = p.accent
		} else if hovered {
			col = p.text
		}
		appIcon(c, icon, 14, col)
	})
	return btn
}

func (a *App) sidebarFavoritesButton(c *ui.Context, p palette) ui.Element {
	a.loadFavorites()
	n := len(a.favorites)
	wrap := ui.Box(c).Key("sidebar-favorites").Size(29, 28)
	wrap.Children(func() {
		btn := iconButton(c, p, iconBookmark, 26, T("卡片收藏夹"), func() { a.openFavorites() })
		btn.Absolute().Left(0).Top(1)
		if n > 0 {
			bw := float32(13)
			if n > 9 {
				bw = 17
			}
			ui.Box(c).Key("sidebar-fav-badge").Absolute().Right(0).Top(0).Size(bw, 13).Radius(7).Center().
				Background(p.accent).IgnoreInput(true).Children(func() {
				ui.Text(c, fmt.Sprintf("%d", minInt(n, 99))).FontSize(8).FontWeight(700).TextColor(p.accentInk)
			})
		}
	})
	return wrap
}
