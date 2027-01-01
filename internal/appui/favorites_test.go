package appui

import (
	"os"
	"strings"
	"testing"
)

func newFavoritesTestApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	return &App{rend: newRendererRuntime(dir)}
}

func TestFavoritesTogglePersistSortAndFilter(t *testing.T) {
	a := newFavoritesTestApp(t)
	cardSrc := `{"type":"countdown","title":"重要日子","events":[{"name":"春节","date":"2027-02-06"}]}`
	chartSrc := `{"type":"bar","title":"月度销量","labels":["一月","二月"],"series":[{"name":"销量","data":[3,5]}]}`
	mermSrc := "flowchart LR\n  A[开始] --> B[结束]"

	if !a.toggleFavorite(rendererKindCard, cardSrc) {
		t.Fatal("expected card to be added")
	}
	if !a.toggleFavorite(rendererKindChart, chartSrc) {
		t.Fatal("expected chart to be added")
	}
	if !a.toggleFavorite(rendererKindMermaid, mermSrc) {
		t.Fatal("expected mermaid to be added")
	}
	if len(a.favorites) != 3 {
		t.Fatalf("favorites = %d, want 3", len(a.favorites))
	}
	if _, err := os.Stat(a.favoritesFile()); err != nil {
		t.Fatalf("favorites file not written: %v", err)
	}

	// A fresh app reloads from disk.
	b := &App{rend: newRendererRuntime(strings.TrimSuffix(a.favoritesFile(), "/card-favorites.json"))}
	b.loadFavorites()
	if len(b.favorites) != 3 {
		t.Fatalf("reloaded favorites = %d, want 3", len(b.favorites))
	}
	if got := b.favorites[0].Title; got != "重要日子" && got != "春节" {
		t.Fatalf("unexpected countdown title %q", got)
	}
	if _, sub := favoriteMeta(rendererKindChart, chartSrc); !strings.Contains(sub, "BAR") {
		t.Fatalf("chart subtitle = %q", sub)
	}
	if title, _ := favoriteMeta(rendererKindMermaid, mermSrc); title != "流程图" {
		t.Fatalf("mermaid title = %q", title)
	}

	// Pinning wins over recency.
	for i := range b.favorites {
		if b.favorites[i].Kind == rendererKindCard {
			b.favorites[i].Pinned = true
		}
	}
	sorted := b.sortedFavorites()
	if sorted[0].Kind != rendererKindCard {
		t.Fatalf("pinned item not first: %+v", sorted[0])
	}
	if got := b.filteredFavorites(); len(got) != 3 {
		t.Fatalf("filtered all = %d", len(got))
	}
	b.favoritesFilter = favoriteKindChart
	if got := b.filteredFavorites(); len(got) != 1 || got[0].Kind != rendererKindChart {
		t.Fatalf("chart filter = %+v", got)
	}
	b.favoritesFilter = favoriteKindOther
	if got := b.filteredFavorites(); len(got) != 1 || got[0].Kind != rendererKindMermaid {
		t.Fatalf("other filter = %+v", got)
	}
	b.favoritesFilter = ""
	b.favoritesQuery = "销量"
	if got := b.filteredFavorites(); len(got) != 1 || got[0].Kind != rendererKindChart {
		t.Fatalf("search filter = %+v", got)
	}

	// Toggling again removes it and persists.
	b.favoritesQuery = ""
	if b.toggleFavorite(rendererKindChart, chartSrc) {
		t.Fatal("expected chart to be removed")
	}
	c := &App{rend: newRendererRuntime(strings.TrimSuffix(b.favoritesFile(), "/card-favorites.json"))}
	c.loadFavorites()
	if len(c.favorites) != 2 {
		t.Fatalf("after removal favorites = %d, want 2", len(c.favorites))
	}
}

func TestFavoriteReuseInsertsFenceIntoComposer(t *testing.T) {
	a := newFavoritesTestApp(t)
	chartSrc := `{"type":"line","title":"趋势","labels":["A","B"],"series":[{"name":"S","data":[1,2]}]}`
	a.toggleFavorite(rendererKindChart, chartSrc)
	a.toggleFavorite(rendererKindCard, `{"type":"palette","title":"配色","colors":["#ff0000","#0f0"]}`)
	a.favoritesOpen = true
	a.input = "前面已有文字"

	a.reuseFavorite(a.favorites[0])
	if a.favoritesOpen {
		t.Fatal("reusing should close favorites")
	}
	if !a.focusInput {
		t.Fatal("reusing should focus composer")
	}
	if !strings.Contains(a.input, "前面已有文字") || !strings.Contains(a.input, "```chart\n") || !strings.Contains(a.input, chartSrc) {
		t.Fatalf("composer content = %q", a.input)
	}
	a.reuseFavorite(a.favorites[1])
	if !strings.Contains(a.input, "```card\n") || !strings.Contains(a.input, `"colors":["#ff0000","#0f0"]`) {
		t.Fatalf("composer content after card reuse = %q", a.input)
	}
}

func TestFavoriteHeavyHTMLDetection(t *testing.T) {
	if !favoriteIsHeavyHTML(cardFavorite{Kind: rendererKindHTMLApp, Source: "<div>x</div>"}) {
		t.Fatal("html app should use placeholder")
	}
	if !favoriteIsHeavyHTML(cardFavorite{Kind: rendererKindCard, Source: `{"type":"html","html":"<b>x</b>"}`}) {
		t.Fatal("html card should use placeholder")
	}
	if favoriteIsHeavyHTML(cardFavorite{Kind: rendererKindCard, Source: `{"type":"countdown","date":"2027-01-01"}`}) {
		t.Fatal("plain card should render live")
	}
}
