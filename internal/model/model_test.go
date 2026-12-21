package model

import (
	"encoding/json"
	"testing"
)

func TestParseUsageBreakdownSnakeAndCamel(t *testing.T) {
	raw := json.RawMessage(`{
		"title": "本轮消耗",
		"description": "按量计费",
		"badges": [{"text": "限时折扣", "style": "info"}],
		"cost": [{"label": "合计", "value": "0.12", "currency": "CNY"}],
		"footer": {"text": "已含缓存命中", "progress": 0.25},
		"notices": [{"style": "info", "segments": [{"text": "估算说明"}]}],
		"sections": [{
			"title": "输入",
			"notices": [{"style": "info", "segments": [{"text": "分节说明"}]}],
			"items": [{"title": "上下文", "subtitle": "缓存未命中", "unit_price": 2, "quantity": 1000, "cost": "0.002"}]
		}, {
			"title": "输出",
			"items": [{"title": "回答", "unitPrice": "8", "quantity": 500, "cost": 0.004}]
		}]
	}`)
	u := ParseUsageBreakdown(raw)
	if u == nil {
		t.Fatal("nil usage breakdown")
	}
	if u.Title != "本轮消耗" || u.Description != "按量计费" || len(u.Badges) != 1 || u.Badges[0].Text != "限时折扣" {
		t.Fatalf("header = %+v", u)
	}
	if len(u.Cost) != 1 || u.Cost[0].Value != "0.12" || u.Cost[0].Currency != "CNY" {
		t.Fatalf("cost = %+v", u.Cost)
	}
	if u.Footer == nil || u.Footer.Text != "已含缓存命中" || u.Footer.Progress != 0.25 {
		t.Fatalf("footer = %+v", u.Footer)
	}
	if len(u.Notices) != 1 || len(u.Notices[0].Segments) != 1 || u.Notices[0].Segments[0].Text != "估算说明" {
		t.Fatalf("notices = %+v", u.Notices)
	}
	if len(u.Sections[0].Notices) != 1 || u.Sections[0].Notices[0].Segments[0].Text != "分节说明" {
		t.Fatalf("section notices = %+v", u.Sections[0].Notices)
	}
	if len(u.Sections) != 2 {
		t.Fatalf("sections = %+v", u.Sections)
	}
	in := u.Sections[0].Items[0]
	if in.UnitPrice != "2" || in.Quantity != "1000" || in.Cost != "0.002" {
		t.Fatalf("snake item = %+v", in)
	}
	out := u.Sections[1].Items[0]
	if out.UnitPrice != "8" || out.Quantity != "500" || out.Cost != "0.004" {
		t.Fatalf("camel item = %+v", out)
	}
}

func TestParseUsageBreakdownEmptyOrInvalid(t *testing.T) {
	for _, raw := range []string{"", "null", "  ", "{", `{"foo":"bar"}`, `{"sections":[]}`} {
		if u := ParseUsageBreakdown(json.RawMessage(raw)); u != nil {
			t.Fatalf("ParseUsageBreakdown(%q) = %+v, want nil", raw, u)
		}
	}
}

func TestParseFlexInt(t *testing.T) {
	cases := map[string]int{
		`42`: 42, `"42"`: 42, `null`: 0, `""`: 0, `"abc"`: 0, ``: 0,
	}
	for raw, want := range cases {
		if got := ParseFlexInt(json.RawMessage(raw)); got != want {
			t.Fatalf("ParseFlexInt(%q) = %d, want %d", raw, got, want)
		}
	}
}

func TestMessageTextAndThinking(t *testing.T) {
	m := Message{
		Role: RoleAssistant,
		Fragments: []Fragment{
			{Type: FragThink, Content: "先分析"},
			{Type: FragThink, Content: "再回答"},
			{Type: FragResponse, Content: "第一段"},
			{Type: FragTemplate, Content: "第二段"},
		},
	}
	if got := m.Thinking(); got != "先分析再回答" {
		t.Fatalf("Thinking = %q", got)
	}
	if got := m.Text(); got != "第一段\n\n第二段" {
		t.Fatalf("Text = %q", got)
	}
	u := Message{Role: RoleUser, Fragments: []Fragment{{Type: FragRequest, Content: "问题"}}}
	if got := u.Text(); got != "问题" {
		t.Fatalf("user Text = %q", got)
	}
}

func TestSettingsNormalize(t *testing.T) {
	s := Settings{Theme: "neon"}
	s.Normalize()
	if s.Theme != ThemeSystem {
		t.Fatalf("theme = %q", s.Theme)
	}
	if s.FontSize != DefaultFontSize || s.LineHeight != DefaultLineHeight || s.ReadSpeed != DefaultReadSpeed {
		t.Fatalf("typography defaults = %+v", s)
	}
	s.Theme = ThemeDark
	s.FontSize = 99
	s.LineHeight = 0.5
	s.LetterSpacing = -1
	s.ReadSpeed = 9
	s.Normalize()
	if s.Theme != ThemeDark || s.FontSize != 22 || s.LineHeight != 1.2 || s.LetterSpacing != 0 || s.ReadSpeed != 2.5 {
		t.Fatalf("clamped = %+v", s)
	}
	s.FontSize = 10
	s.LineHeight = 3
	s.LetterSpacing = 4
	s.Normalize()
	if s.FontSize != 12 || s.LineHeight != 2.2 || s.LetterSpacing != 2 {
		t.Fatalf("clamped low/high = %+v", s)
	}
	if s.Accent != DefaultAccent {
		t.Fatalf("empty accent = %q, want default", s.Accent)
	}
	s.Accent = "unknown"
	s.ShowStats = true
	s.Normalize()
	if s.Accent != DefaultAccent || !s.ShowStats {
		t.Fatalf("accent/showStats = %+v", s)
	}
	s.Accent = "orange"
	s.Normalize()
	if s.Accent != "orange" {
		t.Fatalf("valid accent = %q", s.Accent)
	}
}

func TestUsageSummaryAndFormatting(t *testing.T) {
	u := &UsageBreakdown{
		Cost: []UsageCost{{Value: "0.00760236", Currency: "CNY"}},
		Sections: []UsageSection{
			{Title: "输入", Items: []UsageItem{
				{Title: "缓存命中", Quantity: "3,968 tokens", Cost: "0.00007936 元"},
				{Title: "缓存未命中", Quantity: "1,212 tokens", Cost: "0.002424 元"},
			}},
			{Title: "输出", Items: []UsageItem{{Quantity: "637 tokens", Cost: "0.005098 元"}}},
		},
	}
	tokens, cost, details := UsageSummary(u)
	if tokens != 5817 {
		t.Fatalf("tokens = %d", tokens)
	}
	if cost < 0.007602 || cost > 0.007603 {
		t.Fatalf("cost = %v", cost)
	}
	if len(details) != 3 || details[0].Title != "缓存命中" {
		t.Fatalf("details = %+v", details)
	}
	if got := FormatTokens(5817); got != "5,817" {
		t.Fatalf("FormatTokens = %q", got)
	}
	if got := ParseUsageQuantity("1,212 tokens"); got != 1212 {
		t.Fatalf("ParseUsageQuantity = %d", got)
	}
}
