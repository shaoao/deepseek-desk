package appui

import (
	"testing"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"
)

func TestSideWindowPreservesExactContentGeometry(t *testing.T) {
	now := time.Now().UnixMilli()
	snap := service.Snapshot{
		Sessions: []model.Session{
			{Draft: true, Title: ""},
		},
	}
	for i := 0; i < 60; i++ {
		snap.Sessions = append(snap.Sessions, model.Session{
			ID:        "s" + string(rune('A'+i%26)) + string(rune('a'+i/26)),
			Title:     "session",
			UpdatedAt: now - int64(i)*int64(time.Hour),
		})
	}
	snap.Sessions = append(snap.Sessions, model.Session{ID: "pin1", Title: "pinned", Pinned: true, UpdatedAt: now - 40*24*int64(time.Hour)})
	a := &App{}
	entries := a.buildSideEntries(snap, 0)
	if len(entries) < 60 {
		t.Fatalf("entries = %d", len(entries))
	}
	var total float32
	for i, e := range entries {
		if e.h <= 0 {
			t.Fatalf("entry %d (%s) has non-positive height %v", i, e.key, e.h)
		}
		if i == 0 {
			if e.y != 0 {
				t.Fatalf("first entry y = %v", e.y)
			}
		} else if e.y != entries[i-1].y+entries[i-1].h+sideGap {
			t.Fatalf("entry %d y = %v, want %v", i, e.y, entries[i-1].y+entries[i-1].h+sideGap)
		}
		total = e.y + e.h
	}
	// Check every window at many scroll offsets: rendered rows keep their
	// exact content y (so positions, the selection pill and the scroll range
	// match a full list), the visible band is always covered, and the
	// spacers add up to the full content height.
	for _, viewH := range []float32{300, 640, 900} {
		for scroll := float32(0); scroll <= total+200; scroll += 37 {
			first, last, gotTotal, topPad, botPad := sideWindow(entries, scroll, viewH)
			if gotTotal != total {
				t.Fatalf("total = %v, want %v", gotTotal, total)
			}
			if last <= first {
				if topPad != total || botPad != 0 {
					t.Fatalf("empty window pads = %v/%v, want %v/0", topPad, botPad, total)
				}
				continue
			}
			y := float32(0)
			if first > 0 {
				y = topPad + sideGap
			}
			for i := first; i < last; i++ {
				if entries[i].y != y {
					t.Fatalf("scroll=%v view=%v: entry %d rendered at %v, want %v", scroll, viewH, i, y, entries[i].y)
				}
				y += entries[i].h + sideGap
			}
			lastY := entries[last-1].y + entries[last-1].h
			if last < len(entries) {
				if lastY+sideGap+botPad != total {
					t.Fatalf("scroll=%v: flow end %v != total %v", scroll, lastY+sideGap+botPad, total)
				}
			} else if lastY != total {
				t.Fatalf("scroll=%v: last rendered row ends at %v, want %v", scroll, lastY, total)
			}
			// The visible band must lie inside the built rows.
			visTop, visBot := scroll, scroll+viewH
			if entries[first].y > visTop {
				t.Fatalf("scroll=%v: first row starts at %v below the viewport top", scroll, entries[first].y)
			}
			if last < len(entries) && entries[last].y < visBot {
				t.Fatalf("scroll=%v: next row at %v is inside the viewport (bottom %v)", scroll, entries[last].y, visBot)
			}
		}
	}
}

func TestSideEntriesUseStableUniqueKeysAndSelectionClock(t *testing.T) {
	now := time.Now().UnixMilli()
	snap := service.Snapshot{
		Sessions: []model.Session{
			{Draft: true},
			{ID: "a", UpdatedAt: now},
			{ID: "b", UpdatedAt: now - int64(24*time.Hour/1e6) - 1},
			{ID: "p", Pinned: true, UpdatedAt: now - int64(50*time.Hour/1e6)},
		},
	}
	a := &App{}
	full := a.buildSideEntries(snap, 0)
	seen := map[string]bool{}
	for _, e := range full {
		if e.key == "" {
			t.Fatalf("empty key for entry %+v", e)
		}
		if seen[e.key] {
			t.Fatalf("duplicate key %q", e.key)
		}
		seen[e.key] = true
		if e.kind == sideEntryDraft && e.h != sideDraftH {
			t.Fatalf("draft height = %v, want %v", e.h, sideDraftH)
		}
		if e.kind == sideEntrySession && e.h != sideRowH {
			t.Fatalf("session height = %v, want %v", e.h, sideRowH)
		}
	}
	if !seen["draft"] || !seen["a"] || !seen["b"] || !seen["p"] || !seen["hdr:置顶"] {
		t.Fatalf("missing expected keys: %v", seen)
	}
	// The draft slot folds to zero height as the selection clock opens, the
	// same expression the slot's Height uses.
	collapsed := a.buildSideEntries(snap, 1)
	if collapsed[0].kind != sideEntryDraft || collapsed[0].h != 0 {
		t.Fatalf("draft at selT=1: %+v", collapsed[0])
	}
	// Missing draft / loading footer change the row count without panicking.
	empty := a.buildSideEntries(service.Snapshot{LoadingMore: true}, 0)
	if len(empty) != 1 || empty[0].kind != sideEntryMore {
		t.Fatalf("loading-only entries = %+v", empty)
	}
	if first, last, total, _, _ := sideWindow(empty, 0, 400); total != sideMoreH || first != 0 || last != 1 {
		t.Fatalf("loading window = %d,%d,total %v", first, last, total)
	}
}
