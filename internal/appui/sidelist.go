package appui

import (
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"
)

// The sidebar session list is windowed: each frame only the rows near the
// visible part of the list are built, and two spacers hold the height of the
// rows above and below. The spacers keep the scroll range, the scrollbar and
// the selection pill's content coordinates identical to a full list while a
// long history costs a screenful of elements instead of one per session.
//
// Every row has a fixed height so the window can be computed exactly:
//   - the 新对话 draft slot: 36 * (1 - selectT)
//   - a dated section header: 28
//   - a session row: 34
//   - the loading-more dots: 26
//
// Rows are separated by a 1pt gap (the column's Gap).
const (
	sideDraftH  = 36.0
	sideRowH    = 34.0
	sideHeaderH = 28.0
	sideMoreH   = 26.0
	sideGap     = 1.0
	// sideOverscan is how far outside the viewport rows are still built, so
	// a fast scroll never shows an empty band while the window catches up.
	sideOverscan = 160.0
)

const (
	sideEntryDraft uint8 = iota
	sideEntryHeader
	sideEntrySession
	sideEntryMore
)

// sideEntry is one row of the sidebar list, flattened from the snapshot's
// sessions and their date groups for this frame only. y is its top below the
// list content's top edge; h is its height.
type sideEntry struct {
	kind   uint8
	key    string
	label  string
	pinned bool
	y, h   float32
	sess   *model.Session
}

// sideRowKey is the stable key of a session's row: its id, or "draft" for a
// brand-new conversation carrying the empty id.
func sideRowKey(s model.Session) string {
	if s.ID == "" {
		return "draft"
	}
	return s.ID
}

// buildSideEntries flattens the snapshot into the sidebar's rows, reusing
// the backing slice on the app. The pointers into the date-group slices stay
// valid until the next frame, which is all the build needs.
func (a *App) buildSideEntries(snap service.Snapshot, selT float32) []sideEntry {
	es := a.sideEntries[:0]
	y := float32(0)
	add := func(e sideEntry) {
		e.y = y
		y += e.h + sideGap
		es = append(es, e)
	}
	for i := range snap.Sessions {
		if s := &snap.Sessions[i]; s.Draft {
			h := float32(sideDraftH * (1 - selT))
			if h < 0 {
				h = 0
			}
			add(sideEntry{kind: sideEntryDraft, key: sideRowKey(*s), h: h, sess: s})
		}
	}
	groups := groupSessions(snap.Sessions, time.Now())
	for gi := range groups {
		g := &groups[gi]
		add(sideEntry{kind: sideEntryHeader, key: "hdr:" + g.Label, label: g.Label, pinned: g.Pinned, h: sideHeaderH})
		for si := range g.Sessions {
			s := &g.Sessions[si]
			add(sideEntry{kind: sideEntrySession, key: sideRowKey(*s), h: sideRowH, sess: s})
		}
	}
	if snap.LoadingMore {
		add(sideEntry{kind: sideEntryMore, key: "more", h: sideMoreH})
	}
	a.sideEntries = es
	return es
}

// sideWindow returns the half-open range [first, last) of entries to build
// for a viewport showing scrollY..scrollY+viewH, the list's full content
// height, and the heights of the spacers standing in for the hidden rows.
func sideWindow(es []sideEntry, scrollY, viewH float32) (first, last int, total, topPad, botPad float32) {
	if len(es) == 0 {
		return 0, 0, 0, 0, 0
	}
	lastE := es[len(es)-1]
	total = lastE.y + lastE.h
	if viewH <= 0 {
		viewH = 720
	}
	if scrollY < 0 {
		scrollY = 0
	}
	if maxScroll := total + 12 - viewH; scrollY > maxScroll && maxScroll >= 0 {
		scrollY = maxScroll
	}
	top, bottom := scrollY-sideOverscan, scrollY+viewH+sideOverscan
	for first < len(es) && es[first].y+es[first].h <= top {
		first++
	}
	if first >= len(es) {
		return len(es), len(es), total, total, 0
	}
	last = first
	for last < len(es) && es[last].y < bottom {
		last++
	}
	if first > 0 {
		topPad = es[first].y - sideGap
	}
	if last < len(es) {
		botPad = total - es[last].y
	}
	return first, last, total, topPad, botPad
}
