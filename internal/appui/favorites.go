package appui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	favoriteKindCard    = "card"
	favoriteKindChart   = "chart"
	favoriteKindOther   = "other"
	favoriteMaxCount    = 100
	favoriteRemovalTime = 190 * time.Millisecond
	// Live previews are capped so a large collection never creates many
	// WebViews or Mermaid render jobs at once; further cards open on demand.
	favoriteLiveLimit = 12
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

// favoritesEnabled reports whether the card favorites feature is turned on in
// Settings → General.
func (a *App) favoritesEnabled() bool {
	if a.svc == nil {
		return true
	}
	return !a.svc.Settings().DisableCardFavorites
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
	if !a.favoritesEnabled() {
		return false
	}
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
	if !a.favoritesEnabled() {
		return
	}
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
	a.favoritesFocus = true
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

// favoritesPage is the dedicated card collection page shown in the main pane
// while the sidebar stays available. It replaces the old centered modal with a
// calm, scrollable gallery: a clear header, search and type filters, and an
// adaptive grid of live tiles that open fullscreen or drop straight into the
// composer for reuse.
func (a *App) favoritesPage(c *ui.Context, p palette) {
	a.loadFavorites()
	page := ui.Column(c).Key("favorites-page").Grow(1).FillHeight().FillWidth().Clip()
	if !p.paper {
		page.Background(p.bg)
	}
	if !rendererReduceMotion(c) {
		page.Transition(ui.ElementTransition{
			Animation:    &ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.EaseOut},
			Enter:        &ui.Motion{Opacity: 0, Y: 8},
			ExitDuration: -1,
		})
	}
	page.Children(func() {
		a.favoritesPageHeader(c, p)
		if p.paper {
			handRule(c, p, 0xFA02)
		} else {
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		}
		a.favoritesToolbar(c, p)
		if p.paper {
			handRule(c, p, 0xFA03)
		} else {
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		}
		a.favoritesBody(c, p)
	})
}

func (a *App) favoritesPageHeader(c *ui.Context, p palette) {
	// When the sidebar is collapsed the main pane spans the whole window and
	// the floating reveal buttons sit at the top-left; keep the page header
	// clear of them so the back button and title never overlap.
	leftPad := float32(22)
	if !a.sidebarOpen {
		leftPad = 184
	}
	head := ui.Row(c).Key("fav-head").FillWidth().Height(68).AlignItems(ui.Center).Gap(12).
		Padding(12, 20, 10, leftPad).DragWindow()
	head.Children(func() {
		back := ui.Box(c).Key("fav-back").Size(32, 32).Radius(10).Center().
			Cursor(ui.CursorPointer).Tooltip(T("返回对话")).Label(T("返回对话")).
			OnClick(func() { a.closeFavorites() })
		bgT := ui.Transparent
		if back.Hovered() {
			bgT = p.surfaceHov
		}
		back.Background(back.AnimateColor("fav-back-bg", bgT, rendererHoverDur(c))).Children(func() {
			appIcon(c, iconChevron, 16, p.text).Rotate(180)
		})
		ui.Column(c).Grow(1).Gap(2).Clip().Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, T("卡片收藏夹")).FontSize(19).FontWeight(700).
					LetterSpacing(-0.3).TextColor(p.text).MaxLines(1)
				n := len(a.favorites)
				if n > 0 {
					ui.Row(c).Height(20).Padding(0, 8).Radius(10).AlignItems(ui.Center).
						Background(p.accent.Alpha(0.11)).Children(func() {
						ui.Text(c, fmt.Sprintf(T("%d 张收藏"), n)).FontSize(10.5).FontWeight(620).TextColor(p.accent)
					})
				}
			})
			sub := T("收藏的卡片、图表与组件，都在这里随时打开或复用")
			if n := len(a.favorites); n > 0 {
				sub = T("点击卡片下方的按钮即可全屏打开，或插入输入框继续使用")
			}
			ui.Text(c, sub).FontSize(11.5).TextColor(p.muted).MaxLines(1)
		})
		softButton(c, p, T("返回对话"), false, func() { a.closeFavorites() })
	})
}

func (a *App) favoritesToolbar(c *ui.Context, p palette) {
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
	ui.Row(c).Key("fav-toolbar").FillWidth().AlignItems(ui.Center).Gap(10).
		Padding(12, 22, 12, 22).Children(func() {
		field := ui.Row(c).Key("fav-search-field").Grow(1).MaxWidth(330).Height(36).Radius(11).
			AlignItems(ui.Center).Gap(7).Padding(0, 11, 0, 11).Background(p.surface)
		if p.paper {
			handOutline(field, p, 11, 0xFA20, handLineSoft)
		} else {
			field.Border(1, p.hairline).Shadow(0, 2, 8, 0, rendererShadow(p))
		}
		field.Children(func() {
			appIcon(c, iconSearch, 13, p.faint).Shrink(0)
			inp := ui.TextInputBase(c.Key("fav-search-input"), &a.favoritesQuery).Grow(1).Height(28).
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
				clr.Children(func() { appIcon(c, iconX, 11, p.muted) })
			}
		})
		// Type filters as a compact segmented control with live counts.
		seg := ui.Row(c).Height(36).Padding(2).Gap(1).Radius(11).Background(p.surfaceHov).Shrink(0)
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
				btn := ui.Row(c).Key("fav-filter:"+f.id).Height(32).Padding(0, 10).Radius(9).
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
					bgT = p.surface.Alpha(0.55)
					fgT = p.text
				}
				btn.Background(btn.AnimateColor("favf-bg", bgT, motionHover)).Children(func() {
					ui.Text(c, label).FontSize(11.5).FontWeight(pickInt(on, 600, 520)).TextColor(fgT)
				})
			}
		})
		if a.mainW >= 700 {
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf(T("共 %d 张"), len(a.filteredFavorites()))).
				FontSize(11.5).TextColor(p.faint).Shrink(0)
		}
	})
}

func (a *App) favoritesBody(c *ui.Context, p palette) {
	items := a.filteredFavorites()
	if len(a.favorites) == 0 {
		ui.Column(c).Key("fav-empty").Grow(1).FillWidth().Center().Gap(10).Padding(28, 28, 28, 28).Children(func() {
			ring := ui.Box(c).Size(72, 72).Radius(24).Center().Background(p.accent.Alpha(0.09))
			if p.paper {
				handOutline(ring, p, 24, 0xFA30, handLineAccent)
			}
			ring.Children(func() {
				appIcon(c, iconBookmark, 28, p.accent)
			})
			ui.Text(c, T("还没有收藏卡片")).FontSize(16).FontWeight(650).TextColor(p.text)
			ui.Text(c, T("在任意卡片右上角悬停并点一下书签，就能把它收进这里，随时打开复用")).FontSize(12.5).
				TextColor(p.muted).TextAlign(ui.Center).MaxWidth(380)
			softButton(c, p, T("去渲染器演示看看"), false, func() {
				a.closeFavorites()
				a.openRendererDemo()
			})
		})
		return
	}
	if len(items) == 0 {
		ui.Column(c).Key("fav-no-match").Grow(1).FillWidth().Center().Gap(7).Padding(28, 28, 28, 28).Children(func() {
			appIcon(c, iconSearch, 24, p.faint)
			ui.Text(c, T("没有匹配的收藏")).FontSize(14).FontWeight(600).TextColor(p.muted)
			ui.Text(c, T("换个关键词或切换分类试试")).FontSize(12).TextColor(p.faint)
		})
		return
	}
	// Adaptive grid: two columns on the normal pane, three on very wide
	// windows, one on narrow windows.
	paneW := a.mainW
	if paneW <= 0 {
		paneW, _ = a.windowContentSize()
	}
	cols := 2
	if paneW >= 1320 {
		cols = 3
	} else if paneW < 880 {
		cols = 1
	}
	ui.Scroll(c).Key("favorites-scroll").Grow(1).FillWidth().TrackScroll(&a.favoritesScroll).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).Key("favorites-grid").FillWidth().MaxWidth(1240).Padding(12, 22, 28, 22).Gap(16).Children(func() {
				for rowStart := 0; rowStart < len(items); rowStart += cols {
					rowEnd := rowStart + cols
					if rowEnd > len(items) {
						rowEnd = len(items)
					}
					ui.Row(c).Key("fav-row:" + items[rowStart].ID).FillWidth().AlignItems(ui.Start).Gap(16).Children(func() {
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
	seed := handSeed("favtile:" + f.ID)
	tile := ui.Column(c).Key("fav-tile:" + f.ID).Grow(1).Basis(0).Clip().Radius(20)
	if p.paper {
		tile.Background(p.bg)
		tile = handOutline(tile, p, 20, seed, handLineNormal)
	} else {
		tile.Background(p.surface).Border(1, p.hairline).Shadow(0, 8, 24, 0, rendererShadow(p))
	}
	hov := tile.Hovered()
	hoverT := float32(0)
	if hov {
		hoverT = 1
	}
	if !rendererReduceMotion(c) && !removing {
		hoverT = tile.AnimateTo("fav-tile-hover", hoverT, motionHover)
	}
	tile.Translate(0, -2*hoverT)
	if !p.paper {
		bd := tile.AnimateColor("fav-tile-border", pick(hov, p.accent.Alpha(0.36), p.hairline), rendererHoverDur(c))
		tile.Border(1, bd)
	}
	if !rendererReduceMotion(c) && !removing {
		delay := time.Duration(idx%6) * 26 * time.Millisecond
		tile.Transition(ui.ElementTransition{
			Animation: &ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut, Delay: delay},
			Enter:     &ui.Motion{Opacity: 0, Y: 12, Scale: 0.985},
			Position:  true,
		})
	}
	if removing {
		tile.Opacity(fade).Scale(0.97+0.03*fade, 0.97+0.03*fade)
	}
	tile.Children(func() {
		hash := rendererHash(f.Kind, f.Source)
		// Quiet header: type badge, title and metadata, hover-only pin /
		// copy / delete controls that fade and slide in without shifting.
		ui.Row(c).FillWidth().Height(48).AlignItems(ui.Center).Gap(9).Padding(12, 14, 10, 14).Children(func() {
			badge := ui.Box(c).Size(30, 30).Radius(9).Center().Shrink(0).
				Background(p.accent.Alpha(0.11))
			badge.Children(func() { appIcon(c, favoriteKindIcon(f.Kind), 15, p.accent) })
			ui.Column(c).Grow(1).Gap(1).Clip().Children(func() {
				ui.Text(c, f.Title).FontSize(13.5).FontWeight(620).TextColor(p.text).MaxLines(1)
				meta := f.Subtitle
				if when := favoriteTimeLabel(f.AddedAt); when != "" {
					meta += " · " + when
				}
				ui.Text(c, meta).FontSize(10.5).TextColor(p.faint).MaxLines(1)
			})
			if f.Pinned {
				ui.Row(c).Height(20).Padding(0, 6).Radius(6).AlignItems(ui.Center).Gap(3).
					Background(p.accent.Alpha(0.10)).Shrink(0).Children(func() {
					appIcon(c, iconPinFill, 10, p.accent)
					ui.Text(c, T("置顶")).FontSize(9.5).FontWeight(600).TextColor(p.accent)
				})
			}
			actT := hoverT
			if rendererReduceMotion(c) {
				if hov {
					actT = 1
				} else {
					actT = 0
				}
			}
			actions := ui.Row(c).AlignItems(ui.Center).Gap(1).Shrink(0).
				Opacity(clamp01(actT)).Translate(4*(1-actT), 0).IgnoreInput(actT < 0.4)
			actions.Children(func() {
				tool := func(key string, icon *iconDef, tip string, active bool, onClick func()) {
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
				tool("open", iconExpand, T("全屏打开"), false, func() {
					if f.Kind == rendererKindHTMLApp {
						a.closeFavorites()
						a.openHTMLPreviewPanel(f.Source)
						return
					}
					a.openRendererFullscreen(f.Kind, f.Source, hash)
				})
				tool("copy", iconCopy, T("复制源码"), false, func() {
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
		})
		// Live preview: heavy HTML sandboxes and tiles beyond the live cap
		// stay as light placeholders and open on demand, keeping memory low.
		ui.Column(c).Key("fav-preview:"+f.ID).FillWidth().Padding(0, 12, 0, 12).Children(func() {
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
		// Footer: saved time on the left, a quiet fullscreen control and a
		// clear primary "reuse" pill on the right.
		ui.Row(c).FillWidth().Height(46).AlignItems(ui.Center).Gap(6).Padding(2, 14, 12, 14).Children(func() {
			when := favoriteTimeLabel(f.AddedAt)
			if when != "" {
				ui.Text(c, T("收藏于 ")+when).FontSize(10.5).TextColor(p.faint).Grow(1).MaxLines(1)
			} else {
				ui.Spacer(c)
			}
			openBtn := ui.Box(c).Key("fav-open:"+f.ID).Size(28, 28).Radius(8).Center().Shrink(0).
				Cursor(ui.CursorPointer).Tooltip(T("全屏打开")).Label(T("全屏打开")).OnClick(func() {
				if f.Kind == rendererKindHTMLApp {
					a.closeFavorites()
					a.openHTMLPreviewPanel(f.Source)
					return
				}
				a.openRendererFullscreen(f.Kind, f.Source, hash)
			})
			obg := ui.Transparent
			if openBtn.Hovered() {
				obg = p.surfaceHov
			}
			openBtn.Background(openBtn.AnimateColor("fav-open-bg", obg, rendererHoverDur(c))).Children(func() {
				appIcon(c, iconExpand, 13, p.muted)
			})
			reuse := ui.Row(c).Key("fav-reuse:"+f.ID).Height(28).Padding(0, 11).Radius(9).
				AlignItems(ui.Center).Gap(5).Shrink(0).Cursor(ui.CursorPointer).
				Tooltip(T("插入到输入框复用")).Label(T("插入到输入框复用")).OnClick(func() { a.reuseFavorite(f) })
			rb := p.accent.Alpha(0.11)
			if reuse.Hovered() {
				rb = p.accent.Alpha(0.20)
			}
			reuse.Background(reuse.AnimateColor("fav-reuse-bg", rb, rendererHoverDur(c))).Children(func() {
				appIcon(c, iconCompose, 12, p.accent)
				ui.Text(c, T("复用")).FontSize(11.5).FontWeight(600).TextColor(p.accent)
			})
		})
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
	if !a.favoritesEnabled() {
		return ui.Box(c).Size(0, 0)
	}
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
	wrap := ui.Box(c).Key("sidebar-favorites").Size(26, 26)
	if !a.favoritesEnabled() {
		return ui.Box(c).Key("sidebar-favorites-off").Size(0, 0)
	}
	a.loadFavorites()
	wrap.Children(func() {
		btn := ui.Box(c).Key("sidebar-favorites-btn").Size(26, 26).Radius(7).Center().
			Cursor(ui.CursorPointer).Tooltip(T("卡片收藏夹")).Label(T("卡片收藏夹")).
			OnClick(func() { a.openFavorites() })
		bgT := ui.Transparent
		if a.favoritesOpen {
			bgT = p.accent.Alpha(0.12)
		} else if btn.Hovered() {
			bgT = p.surfaceHov
		}
		btn.Background(btn.AnimateColor("sidebar-fav-bg", bgT, motionHover))
		btn.Children(func() {
			icon := iconBookmark
			col := p.muted
			if a.favoritesOpen {
				icon = iconBookmarkFill
				col = p.accent
			} else if btn.Hovered() {
				col = p.text
			}
			appIcon(c, icon, 16, col)
		})
	})
	return wrap
}
