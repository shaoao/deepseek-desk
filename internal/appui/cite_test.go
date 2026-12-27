package appui

import (
	"fmt"
	"strings"
	"testing"

	"deepmac/internal/model"
)

// TestReferenceNumbersFollowToolResultOrder reproduces the mismatch where the
// web page showed [10] while the app showed [1]: reference index 0 pointed at
// the 10th collected source (9 search results followed by one opened page).
func TestReferenceNumbersFollowToolResultOrder(t *testing.T) {
	frags := []model.Fragment{{ID: "1", Type: "TOOL_SEARCH"}}
	for i := 1; i <= 9; i++ {
		frags[0].Results = append(frags[0].Results, model.SearchResult{
			URL: fmt.Sprintf("https://search.example/%d", i), Title: fmt.Sprintf("结果 %d", i),
		})
	}
	opened := "https://opened.example/page"
	frags = append(frags,
		model.Fragment{
			ID: "10", Type: "TOOL_OPEN",
			Result: &model.SearchResult{URL: opened, Title: "打开的页面"},
		},
		model.Fragment{
			Type: model.FragResponse, Content: "需要走另外的通道才能用上[reference:0]。",
			References: []model.FragmentRef{{ID: "10", URLs: []string{opened}}},
		},
	)
	m := model.Message{ID: "m1", Role: model.RoleAssistant, Fragments: frags}

	nums := referenceOrderMap(m)
	if nums[opened] != 10 {
		t.Fatalf("opened page number = %d, want 10 (map=%v)", nums[opened], nums)
	}
	if nums["https://search.example/3"] != 3 {
		t.Fatalf("search result 3 number = %d, want 3", nums["https://search.example/3"])
	}
	if got := buildRefsMap(m)[opened]; got != 10 {
		t.Fatalf("buildRefsMap opened = %d, want 10", got)
	}
	r, ok := resolveRef(m, 0)
	if !ok || r.URL != opened {
		t.Fatalf("resolveRef(0) = %+v ok=%v, want opened page", r, ok)
	}
	// A reference to an individual search result keeps that result's global
	// number too (URLs narrows a TOOL_SEARCH fragment).
	m2 := model.Message{ID: "m2", Role: model.RoleAssistant, Fragments: []model.Fragment{
		frags[0],
		{
			Type: model.FragResponse, Content: "见[reference:0]",
			References: []model.FragmentRef{{ID: "1", URLs: []string{"https://search.example/7"}}},
		},
	}}
	r, ok = resolveRef(m2, 0)
	if !ok || r.URL != "https://search.example/7" {
		t.Fatalf("resolveRef = %+v ok=%v, want search result 7", r, ok)
	}
	if got := referenceOrderMap(m2)[r.URL]; got != 7 {
		t.Fatalf("search result 7 number = %d, want 7", got)
	}
}

func TestCitationMarkersResolveCiteIndex(t *testing.T) {
	c1, c5, c9 := 1, 5, 9
	m := model.Message{ID: "m-cite", Role: model.RoleAssistant, Fragments: []model.Fragment{
		{Type: "SEARCH", Results: []model.SearchResult{
			{URL: "https://a.example/1", Title: "结果1", CiteIndex: &c1},
			{URL: "https://a.example/5", Title: "结果5", CiteIndex: &c5},
			{URL: "https://a.example/9", Title: "结果9", CiteIndex: &c9},
		}},
		{Type: model.FragResponse, Content: "九校联盟[citation:5][citation:9]，顶尖梯队[citation:1]。"},
	}}
	r, ok := resolveRef(m, 4) // [citation:5] rewrites to zero-based 4
	if !ok || r.URL != "https://a.example/5" {
		t.Fatalf("resolveRef(citation:5) = %+v ok=%v", r, ok)
	}
	if r, ok := resolveRef(m, 8); !ok || r.URL != "https://a.example/9" {
		t.Fatalf("resolveRef(citation:9) = %+v ok=%v", r, ok)
	}
	nums := referenceOrderMap(m)
	if nums["https://a.example/5"] != 5 || nums["https://a.example/9"] != 9 {
		t.Fatalf("citation order map = %v", nums)
	}
	src := refMarkdownSource(m.ID, m.Fragments[1].Content)
	if strings.Contains(src, "[citation:") || !strings.Contains(src, refDestPrefix) {
		t.Fatalf("citation markers were not rewritten: %q", src)
	}
	if got := stripCitationRefs(m.Fragments[1].Content); got != "九校联盟，顶尖梯队。" {
		t.Fatalf("stripCitationRefs = %q", got)
	}
	a := &App{}
	step1 := a.refSource("m-cite", "开头[citation:5]")
	step2 := a.refSource("m-cite", "开头[citation:5]，结尾[citation:9]")
	if strings.Contains(step1, "[citation:") || strings.Contains(step2, "[citation:") {
		t.Fatalf("incremental citation rewrite failed: %q / %q", step1, step2)
	}
}
