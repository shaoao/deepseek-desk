package appui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"
	"deepmac/internal/store"

	"github.com/egoist/mygo/ui"
)

func TestUpdateNotesBetweenVersions(t *testing.T) {
	notes := updateNotesBetween("0.6.76", "0.6.79")
	if len(notes) != 3 {
		t.Fatalf("0.6.76..0.6.79 notes = %d, want 3", len(notes))
	}
	want := []string{"0.6.79", "0.6.78", "0.6.77"}
	for i, w := range want {
		if notes[i].Version != w {
			t.Fatalf("notes[%d] = %q, want %q", i, notes[i].Version, w)
		}
	}
	if got := updateNotesBetween("0.6.83", Version); len(got) != 1 || got[0].Version != Version {
		t.Fatalf("0.6.83..%s notes = %+v, want the current release", Version, got)
	}
	if got := updateNotesBetween(Version, Version); len(got) != 0 {
		t.Fatalf("same version notes = %d, want 0", len(got))
	}
	if got := updateNotesBetween(Version, "0.6.81"); len(got) != 0 {
		t.Fatalf("older target notes = %d, want 0", len(got))
	}
}

func TestUpdateDotDismissedPersistsPerVersion(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a := &App{store: st, updateRelease: &updateInfo{Version: "0.6.83"}}
	if !a.updateDotVisible() {
		t.Fatal("dot should be visible for a new release")
	}
	a.markUpdateDotDismissed()
	if a.updateDotVisible() {
		t.Fatal("dot should hide after dismissal")
	}
	if got := st.GetMeta("update_dot_dismissed"); got != "0.6.83" {
		t.Fatalf("stored dismissed version = %q", got)
	}
	b := &App{store: st, updateDotDismissed: st.GetMeta("update_dot_dismissed"), updateRelease: &updateInfo{Version: "0.6.83"}}
	if b.updateDotVisible() {
		t.Fatal("dismissal should survive restart for the same release")
	}
	b.updateRelease = &updateInfo{Version: "0.6.84"}
	if !b.updateDotVisible() {
		t.Fatal("a newer release should show the dot again")
	}
}

func TestCleanupStaleUpdateFiles(t *testing.T) {
	tmp := t.TempDir()
	oldDir := filepath.Join(tmp, "deepmac-update-old")
	newDir := filepath.Join(tmp, "deepmac-update-new")
	other := filepath.Join(tmp, "keep-me")
	for _, d := range []string{oldDir, newDir, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	oldTime := time.Now().Add(-2 * time.Hour)
	_ = os.Chtimes(oldDir, oldTime, oldTime)
	cleanupStaleUpdateFiles(tmp, 30*time.Minute)
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Fatalf("stale update dir still exists: %v", err)
	}
	if _, err := os.Stat(newDir); err != nil {
		t.Fatalf("fresh update dir removed: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("unrelated dir removed: %v", err)
	}
}

func TestCleanupOldAppBundles(t *testing.T) {
	root := t.TempDir()
	appDir := filepath.Join(root, "DeepMac.app")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	old := appDir + ".old-1700000000"
	updating := appDir + ".updating"
	for _, d := range []string{old, updating} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cleanupOldAppBundles(appDir)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old backup still exists: %v", err)
	}
	if _, err := os.Stat(updating); !os.IsNotExist(err) {
		t.Fatalf("staging bundle still exists: %v", err)
	}
	if _, err := os.Stat(appDir); err != nil {
		t.Fatalf("running bundle was removed: %v", err)
	}
}

func TestFavoritesSettingsToggleHidesEntryAndKeepsData(t *testing.T) {
	a := newFavoritesTestApp(t)
	a.svc = service.New(nil, nil)
	src := `{"type":"palette","title":"配色","colors":["#ff0000","#0f0"]}`
	if !a.favoritesEnabled() {
		t.Fatal("favorites should be on by default")
	}
	if !a.toggleFavorite(rendererKindCard, src) {
		t.Fatal("expected favorite to be added")
	}
	a.svc.PatchSettings(func(st *model.Settings) { st.DisableCardFavorites = true })
	if a.favoritesEnabled() {
		t.Fatal("favorites should be off after settings toggle")
	}
	a.openFavorites()
	if a.favoritesOpen {
		t.Fatal("openFavorites should be blocked while disabled")
	}
	if a.toggleFavorite(rendererKindCard, src) {
		t.Fatal("toggleFavorite should be blocked while disabled")
	}
	if len(a.favorites) != 1 {
		t.Fatalf("saved favorites should be preserved, got %d", len(a.favorites))
	}
	tst := ui.NewTester(func(c *ui.Context) {
		a.sidebarFavoritesButton(c, paletteFor(false))
	}, 80, 60)
	tst.Frame()
	if _, ok := tst.Find("卡片收藏夹"); ok {
		t.Fatal("sidebar favorites entry should be hidden while disabled")
	}
	a.svc.PatchSettings(func(st *model.Settings) { st.DisableCardFavorites = false })
	a.favoritesOpen = true
	// UI page should build cleanly with the new standalone layout.
	tst2 := ui.NewTester(func(c *ui.Context) {
		a.favoritesPage(c, paletteFor(false))
	}, 900, 700)
	tst2.Frame()
	if !tst2.HasText("卡片收藏夹") || !tst2.HasText("配色") {
		t.Fatalf("favorites page did not render expected content: %v", tst2.Texts())
	}
	if _, ok := tst2.Find("返回对话"); ok {
		t.Fatal("favorites page should not render a back-to-chat button")
	}
	if _, ok := tst2.Find("搜索收藏的卡片"); ok {
		t.Fatal("favorites page should not render a search field")
	}
}
