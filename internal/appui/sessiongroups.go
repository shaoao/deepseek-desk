package appui

import (
	"fmt"
	"sort"
	"time"

	"deepmac/internal/model"
)

// sessionGroup is one dated section of the sidebar list.
type sessionGroup struct {
	Label    string
	Pinned   bool
	Sessions []model.Session
}

// groupSessions buckets real sessions by local calendar date:
//
//	今天 · 昨天 · 7 天内 · 30 天内 · 其余按具体日期（"2026年11月5日"）
//
// Order inside each bucket follows the incoming (pinned-then-recency) order;
// buckets themselves are ordered newest first. Draft rows are skipped.
func groupSessions(list []model.Session, now time.Time) []sessionGroup {
	loc := now.Location()
	now = now.In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)

	type bucket struct {
		label string
		order int64 // higher = newer, used to sort buckets
		rows  []model.Session
	}
	fixed := []bucket{
		{label: "今天", order: 5},
		{label: "昨天", order: 4},
		{label: "7 天内", order: 3},
		{label: "30 天内", order: 2},
	}
	dated := map[string]*bucket{}
	var pinned []model.Session

	for _, s := range list {
		if s.Draft || s.ID == "" {
			continue
		}
		if s.Pinned {
			pinned = append(pinned, s)
			continue
		}
		updated := time.UnixMilli(s.UpdatedAt).In(loc)
		if s.UpdatedAt <= 0 {
			updated = now
		}
		day := time.Date(updated.Year(), updated.Month(), updated.Day(), 0, 0, 0, 0, loc)
		// Whole-day difference; negative (clock skew / future) counts as today.
		days := int(today.Sub(day) / (24 * time.Hour))
		if days < 0 {
			days = 0
		}
		switch {
		case days == 0:
			fixed[0].rows = append(fixed[0].rows, s)
		case days == 1:
			fixed[1].rows = append(fixed[1].rows, s)
		case days <= 7:
			fixed[2].rows = append(fixed[2].rows, s)
		case days <= 30:
			fixed[3].rows = append(fixed[3].rows, s)
		default:
			label := fmt.Sprintf("%d年%d月%d日", updated.Year(), int(updated.Month()), updated.Day())
			b, ok := dated[label]
			if !ok {
				b = &bucket{label: label, order: day.Unix()}
				dated[label] = b
			}
			b.rows = append(b.rows, s)
		}
	}

	// Fixed buckets keep their semantic order even when empty; date buckets
	// sort by calendar day descending.
	var old []*bucket
	for _, b := range dated {
		old = append(old, b)
	}
	sort.Slice(old, func(i, j int) bool { return old[i].order > old[j].order })

	out := make([]sessionGroup, 0, 5+len(old))
	if len(pinned) > 0 {
		out = append(out, sessionGroup{Label: "置顶", Pinned: true, Sessions: pinned})
	}
	for i := range fixed {
		if len(fixed[i].rows) > 0 {
			out = append(out, sessionGroup{Label: fixed[i].label, Sessions: fixed[i].rows})
		}
	}
	for _, b := range old {
		out = append(out, sessionGroup{Label: b.label, Sessions: b.rows})
	}
	return out
}
