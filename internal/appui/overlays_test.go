package appui

import (
	"strings"
	"testing"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"
	"deepmac/internal/transport"
)

func TestLocalUsageBreakdownUsesTokensAndTimePricing(t *testing.T) {
	offPeak := time.Date(2026, 12, 22, 3, 0, 0, 0, time.Local).UnixMilli()
	snap := service.Snapshot{Messages: []model.Message{
		{ID: "u1", Role: model.RoleUser, AccumulatedTokenUsage: 72},
		{ID: "a1", ParentID: "u1", Role: model.RoleAssistant, AccumulatedTokenUsage: 3555, CreatedAt: offPeak},
	}}
	u := localUsageBreakdown(snap.Messages[1], snap)
	if u == nil {
		t.Fatal("nil local usage")
	}
	if len(u.Sections) != 2 {
		t.Fatalf("sections = %+v", u.Sections)
	}
	in := u.Sections[0].Items[0]
	out := u.Sections[1].Items[0]
	if in.Quantity != "72 tokens" || in.Cost != "0.000072 元" || in.UnitPrice != "1 元 / 百万 tokens" {
		t.Fatalf("off-peak input = %+v", in)
	}
	if out.Quantity != "3,555 tokens" || out.Cost != "0.014220 元" || out.UnitPrice != "4 元 / 百万 tokens" {
		t.Fatalf("off-peak output = %+v", out)
	}
	if len(u.Cost) != 1 || u.Cost[0].Value != "0.014292" || u.Cost[0].Currency != "元" {
		t.Fatalf("total = %+v", u.Cost)
	}

	standard := time.Date(2026, 12, 22, 14, 0, 0, 0, time.Local).UnixMilli()
	snap.Messages[1].CreatedAt = standard
	u = localUsageBreakdown(snap.Messages[1], snap)
	if u.Description != "按「标准时段」价格计算" {
		t.Fatalf("description = %q", u.Description)
	}
	if u.Sections[0].Items[0].UnitPrice != "2 元 / 百万 tokens" || u.Sections[1].Items[0].UnitPrice != "8 元 / 百万 tokens" {
		t.Fatalf("standard prices = %+v / %+v", u.Sections[0].Items[0], u.Sections[1].Items[0])
	}
}

func TestLocalUsageBreakdownFallsBackToParentEstimate(t *testing.T) {
	snap := service.Snapshot{Messages: []model.Message{
		{ID: "u1", Role: model.RoleUser, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "请解释一下这个概念"}}},
		{ID: "a1", ParentID: "u1", Role: model.RoleAssistant, AccumulatedTokenUsage: 100, CreatedAt: time.Now().UnixMilli()},
	}}
	u := localUsageBreakdown(snap.Messages[1], snap)
	if u == nil || len(u.Sections) != 2 || u.Sections[0].Items[0].Quantity == "0 tokens" {
		t.Fatalf("estimated input missing: %+v", u)
	}
}

func TestUsageNumberFormattingAndTokenTotal(t *testing.T) {
	if got := withTwoDecimals("3,968 tokens"); got != "3,968.00 tokens" {
		t.Fatalf("tokens = %q", got)
	}
	if got := withTwoDecimals("2 元 / 百万 tokens"); got != "2.00 元 / 百万 tokens" {
		t.Fatalf("price = %q", got)
	}
	if got := withTwoDecimals("0.000072 元"); got != "0.000072 元" {
		t.Fatalf("decimal cost = %q", got)
	}
	u := &model.UsageBreakdown{Sections: []model.UsageSection{
		{Items: []model.UsageItem{{Quantity: "3,968 tokens"}}},
		{Items: []model.UsageItem{{Quantity: "1,212 tokens"}}},
		{Items: []model.UsageItem{{Quantity: "637 tokens"}}},
	}}
	if got := usageTokenTotal(u); got != 5817 {
		t.Fatalf("total tokens = %d", got)
	}
}

func TestSplitReadingSegments(t *testing.T) {
	src := "第一段。\n\n```go\nfmt.Println(\"a\")\n\nfmt.Println(\"b\")\n```\n\n$$\na+b\n\nc\n$$\n\n第二段。"
	segs := splitReadingSegments(src)
	if len(segs) != 4 {
		t.Fatalf("segments = %d: %+v", len(segs), segs)
	}
	if segs[0].src != "第一段。" || segs[3].src != "第二段。" {
		t.Fatalf("prose = %q / %q", segs[0].src, segs[3].src)
	}
	if !strings.Contains(segs[1].src, "fmt.Println") || !strings.Contains(segs[2].src, "a+b") {
		t.Fatalf("fence/math = %q / %q", segs[1].src, segs[2].src)
	}
}

func TestSearchHelpersTrimAndFormat(t *testing.T) {
	parts := transport.SearchParts{Parts: []transport.SearchPart{
		{Text: "hello "}, {Text: "world", Highlight: true}, {Text: " trailing"},
	}}
	got := searchPartsForDisplay(parts, 11)
	if got.Text() != "hello world" || len(got.Parts) != 2 || !got.Parts[1].Highlight {
		t.Fatalf("trimmed parts = %+v", got)
	}
	now := time.Now()
	if s := formatSearchTime(float64(now.Unix())); s != now.Format("15:04") {
		t.Fatalf("today time = %q", s)
	}
	y := now.AddDate(0, 0, -1)
	if s := formatSearchTime(float64(y.Unix())); s != "昨天" {
		t.Fatalf("yesterday = %q", s)
	}
}

func TestAnyModalOpenBlursOnlyDialogs(t *testing.T) {
	var a App
	if a.anyModalOpen() {
		t.Fatal("idle app should not blur background")
	}
	// Menu-style popovers never blur the backdrop.
	a.voiceMenuOpen = true
	a.accentPopOpen = true
	a.fontMenuOpen = "ui"
	a.menuSession = "s1"
	a.mentionOpen = true
	a.slashOpen = true
	a.confirmDelete = "s1"
	a.confirmLogout = true
	if a.anyModalOpen() {
		t.Fatal("menu popovers must not blur background")
	}
	// Every genuine modal dialog blurs the backdrop, including HTML WebViews.
	for _, tc := range []struct {
		name string
		set  func(*App)
	}{
		{"settings", func(a *App) { a.settingsOpen = true }},
		{"search", func(a *App) { a.searchOpen = true }},
		{"usage", func(a *App) { a.usageOpenID = "m1" }},
		{"updates", func(a *App) { a.updatesOpen = true }},
		{"captcha", func(a *App) { a.capOpen = true }},
		{"lightbox", func(a *App) { a.lightboxOpen = true }},
		{"shareConfirm", func(a *App) { a.shareConfirm = "link1" }},
		{"deleteTarget", func(a *App) { a.deleteTarget = "s1" }},
	} {
		a = App{}
		a.voiceMenuOpen, a.accentPopOpen, a.menuSession = true, true, "s1"
		tc.set(&a)
		if !a.anyModalOpen() {
			t.Fatalf("modal %s must blur background", tc.name)
		}
	}
}
