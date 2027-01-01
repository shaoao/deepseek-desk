package appui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"deepmac/internal/store"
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
	if got := updateNotesBetween("0.6.84", Version); len(got) < 1 || got[0].Version != Version {
		t.Fatalf("0.6.84..%s notes = %+v, want the current release first", Version, got)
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
