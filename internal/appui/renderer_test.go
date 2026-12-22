package appui

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRendererRegistryDispatchesOnlyFourLanguages(t *testing.T) {
	for _, lang := range []string{"mermaid", "chart", "html-app", "card"} {
		if !isRendererKind(lang) {
			t.Fatalf("lang %q not registered", lang)
		}
	}
	for _, lang := range []string{"html", "json", "go", "js", ""} {
		if isRendererKind(lang) {
			t.Fatalf("lang %q should stay plain code", lang)
		}
	}
}

func TestStreamingSafeSourceKeepsRendererFencesOpen(t *testing.T) {
	for _, lang := range []string{"mermaid", "chart", "html-app", "card"} {
		src := "前言\n\n```" + lang + "\n{\"type\":\"bar\""
		if got := streamingSafeSource(src); got != src {
			t.Fatalf("%s unclosed fence was rewritten: %q", lang, got)
		}
	}
	// Plain code keeps the existing literal-growth behavior.
	src := "前言\n\n```go\nfunc f() {"
	if got := streamingSafeSource(src); strings.Contains(got, "```go") {
		t.Fatalf("plain go fence should be converted to closed block: %q", got)
	}
}

func TestChartParseNormalHugeAndErrors(t *testing.T) {
	ok := `{"type":"bar","title":"t","unit":"次","labels":["a","b"],"series":[{"name":"s","data":[1,2]}]}`
	spec, err := chartParse(ok)
	if err != nil || spec == nil || len(spec.Series) != 1 {
		t.Fatalf("normal chart parse failed: %v", err)
	}
	// Huge content: the limit (120 categories) parses, beyond it fails with a
	// friendly message instead of allocating unbounded memory.
	labels := make([]string, 120)
	data := make([]float64, 120)
	for i := range labels {
		labels[i] = "点"
		data[i] = float64(i)
	}
	huge := `{"type":"line","title":"大图","labels":` + jsonStringSlice(labels) + `,"series":[{"name":"s","data":` + jsonNumberSlice(data) + `}]}`
	hs, err := chartParse(huge)
	if err != nil || hs == nil || len(hs.Labels) != 120 {
		t.Fatalf("max chart parse failed: %v", err)
	}
	labels = append(labels, "超")
	data = append(data, 121)
	tooHuge := `{"type":"line","title":"超大","labels":` + jsonStringSlice(labels) + `,"series":[{"name":"s","data":` + jsonNumberSlice(data) + `}]}`
	if _, err := chartParse(tooHuge); err == nil {
		t.Fatalf("too huge chart should fail with limits message")
	}
	if _, err := chartParse(`{"type":"pie","title":"缺数据","labels":["a"],"series":[]}`); err == nil {
		t.Fatalf("missing series should error")
	}
	if _, err := chartParse(`{"type":"line","labels":["a","b"],"series":[{"name":"s","data":[1]}]}`); err == nil {
		t.Fatalf("mismatched lengths should error")
	}
	if _, err := chartParse(`not json`); err == nil {
		t.Fatalf("bad json should error")
	}
	sankey := `{"type":"sankey","nodes":["a","b"],"links":[{"source":"a","target":"b","value":3}]}`
	if s, err := chartParse(sankey); err != nil || len(s.Links) != 1 {
		t.Fatalf("sankey parse failed: %v", err)
	}
}

func jsonStringSlice(v []string) string {
	out := "["
	for i, s := range v {
		if i > 0 {
			out += ","
		}
		out += `"` + s + `"`
	}
	return out + "]"
}

func jsonNumberSlice(v []float64) string {
	parts := make([]string, len(v))
	for i, n := range v {
		parts[i] = strconv.FormatFloat(n, 'f', -1, 64)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func TestCardParseAllTypesAndFallbacks(t *testing.T) {
	valid := []string{
		`{"type":"quiz","title":"测","questions":[{"q":"1+1?","options":["1","2"],"answer":1,"explain":"2"}]}`,
		`{"type":"flashcard","cards":[{"front":"a","back":"b"}]}`,
		`{"type":"compare","options":["A","B"],"rows":[{"label":"价格","values":["1","2"]}]}`,
		`{"type":"recipe","time":"5 分钟","servings":"1 人","ingredients":[{"name":"蛋","amount":"1 个"}],"steps":["煮"]}`,
		`{"type":"itinerary","days":[{"day":"D1","items":[{"time":"09:00","title":"出发"}]}]}`,
		`{"type":"timer","seconds":60}`,
		`{"type":"weather","location":"北京","current":{"temperature":-4,"apparent":-8,"humidity":54,"wind":4,"code":0,"is_day":true,"time":"2026-12-22T23:30"},"days":[{"date":"2026-12-22","code":0,"max":2,"min":-9}],"source":"中国天气网"}`,
		`{"type":"stats","items":[{"label":"响应","value":"168","unit":"ms"}]}`,
		`{"type":"checklist","items":[{"text":"待办","done":false}]}`,
	}
	for _, src := range valid {
		if _, err := cardParse(src); err != nil {
			t.Fatalf("expected valid card %s: %v", src, err)
		}
	}
	if spec, err := cardParse(valid[len(valid)-3]); err != nil || spec.Current == nil || len(spec.WDays) != 1 {
		t.Fatalf("weather days/current not parsed from answer JSON: %#v %v", spec, err)
	}
	bad := []string{
		`{"type":"unknown","title":"x"}`,
		`{"type":"quiz","questions":[]}`,
		`{"type":"compare","options":["A"],"rows":[]}`,
		`{"type":"timer","seconds":0}`,
		`{"type":"recipe","ingredients":[],"steps":[]}`,
		`{"type":"weather","location":"北京"}`,
	}
	for _, src := range bad {
		if _, err := cardParse(src); err == nil {
			t.Fatalf("expected error for %s", src)
		}
	}
	// Huge quiz is rejected cleanly instead of allocating an unbounded card.
	var qs []string
	for i := 0; i < 41; i++ {
		qs = append(qs, `{"q":"q","options":["a","b"],"answer":0}`)
	}
	huge := `{"type":"quiz","questions":[` + strings.Join(qs, ",") + `]}`
	if _, err := cardParse(huge); err == nil {
		t.Fatalf("huge quiz should be rejected")
	}
}

func TestMermaidHarnessOfflineAndSafe(t *testing.T) {
	h := mermaidHarnessHTML()
	for _, want := range []string{"htmlLabels: false", "securityLevel: 'strict'", "default-src 'none'", "window.__dmRender", "canvas.toDataURL"} {
		if !strings.Contains(h, want) {
			t.Fatalf("mermaid harness missing %q", want)
		}
	}
	if len(mermaidJS) < 100_000 {
		t.Fatalf("embedded mermaid bundle looks too small: %d", len(mermaidJS))
	}
	if mermaidGraphKind("mindmap\n  root") != "mindmap" || mermaidGraphKind("flowchart LR\nA-->B") != "flow" {
		t.Fatalf("mermaid graph kind detection failed")
	}
}

func TestHTMLSandboxWrapperLocksDownAndProbes(t *testing.T) {
	w := htmlSandboxWrapperHTML()
	for _, want := range []string{
		"Content-Security-Policy", "connect-src 'none'", "default-src 'none'",
		"frame-action", "sandbox=\"allow-scripts allow-same-origin\"",
		"window.__dmStatus", "fetch('https://example.com/'", "fetch('file:///etc/passwd'",
		"window.open('https://example.com/')",
	} {
		if want == "frame-action" {
			if !strings.Contains(w, "form-action 'none'") {
				t.Fatalf("wrapper missing form-action lock")
			}
			continue
		}
		if !strings.Contains(w, want) {
			t.Fatalf("html sandbox wrapper missing %q", want)
		}
	}
	if strings.Contains(w, "webkit.messageHandlers") || strings.Contains(w, "window.mygo") {
		t.Fatalf("sandbox wrapper must not expose native bridges")
	}
	if !strings.Contains(htmlSandboxRulesJSON, "\\\"url-filter\\\":\\\"^https?://\\\"") {
		// JSON may or may not escape; check the actual rule markers.
		if !strings.Contains(htmlSandboxRulesJSON, "^https?://") || !strings.Contains(htmlSandboxRulesJSON, "^file://") {
			t.Fatalf("content rules missing http/file blocks")
		}
	}
}

func TestRendererDemoCoversAllTypesAndErrorStates(t *testing.T) {
	md := rendererDemoMarkdown
	for _, block := range []string{"```mermaid", "```chart", "```html-app", "```card", "```html\n", "```json"} {
		if !strings.Contains(md, block) {
			t.Fatalf("demo missing block %q", block)
		}
	}
	for _, cardType := range []string{`"type":"quiz"`, `"type":"flashcard"`, `"type":"compare"`, `"type":"recipe"`, `"type":"itinerary"`, `"type":"timer"`, `"type":"unknown-widget"`} {
		if !strings.Contains(md, cardType) {
			t.Fatalf("demo missing card %s", cardType)
		}
	}
	for _, chartType := range []string{`"type":"bar"`, `"type":"line"`, `"type":"pie"`, `"type":"radar"`, `"type":"sankey"`} {
		if !strings.Contains(md, chartType) {
			t.Fatalf("demo missing chart %s", chartType)
		}
	}
	if rendererDemoMarkdownPart(1) == md || !strings.HasPrefix(rendererDemoMarkdownPart(1), "## 二、") {
		t.Fatalf("demo part slicing failed")
	}
}

func TestRendererRuntimeCacheHasBound(t *testing.T) {
	r := newRendererRuntime(t.TempDir())
	if r == nil || rendererCacheBudget <= 0 {
		t.Fatalf("runtime missing cache bound")
	}
	if rendererHash(rendererKindChart, "a") == rendererHash(rendererKindChart, "b") {
		t.Fatalf("hash collision on different sources")
	}
	if rendererHash(rendererKindChart, "a") != rendererHash(rendererKindChart, "a") {
		t.Fatalf("hash must be stable")
	}
	// Simulate a huge cached bitmap and make sure eviction drops old entries.
	r.frame = 10
	r.mu.Lock()
	r.cache["old"] = &rendererEntry{key: "old", bytes: rendererCacheBudget / 2, lastUsed: time.Now().Add(-time.Minute)}
	r.lruOrder = append(r.lruOrder, "old")
	r.cache["new"] = &rendererEntry{key: "new", bytes: rendererCacheBudget, lastUsed: time.Now()}
	r.lruOrder = append(r.lruOrder, "new")
	r.bytes = rendererCacheBudget + rendererCacheBudget/2
	r.mu.Unlock()
	(&App{rend: r}).evictRendererCache()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.bytes > rendererCacheBudget {
		t.Fatalf("cache bytes %d exceed bound %d", r.bytes, rendererCacheBudget)
	}
	if _, ok := r.cache["old"]; ok {
		t.Fatalf("oldest cache entry should be evicted")
	}
}
