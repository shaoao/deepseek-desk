package appui

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRendererRegistryDispatchesOnlyNativeLanguages(t *testing.T) {
	for _, lang := range []string{"mermaid", "chart", "card"} {
		if !isRendererKind(lang) {
			t.Fatalf("lang %q not registered", lang)
		}
	}
	// HTML is never taken over by the renderer: html / html-app stay code blocks.
	for _, lang := range []string{"html", "html-app", "json", "go", "js", ""} {
		if isRendererKind(lang) {
			t.Fatalf("lang %q should not be a renderer kind", lang)
		}
	}
	recipe := `{"type":"recipe","title":"番茄炒蛋","ingredients":[{"name":"番茄","amount":"2 个"}],"steps":["切块"]}`
	for _, lang := range []string{"recipe", "weather", "QUIZ", "wheel", "mortgage", "word", "tutorial", "json", ""} {
		if lang == "weather" {
			kind, ok := rendererFenceKind(lang, `{"type":"weather","location":"北京","current":{"temperature":1},"days":[]}`, true)
			if !ok || kind != rendererKindCard {
				t.Fatalf("weather alias did not map to card")
			}
			continue
		}
		if lang == "QUIZ" {
			if kind, ok := rendererFenceKind(lang, `{"type":"quiz","questions":[{"q":"1+1","options":["1","2"],"answer":1}]}`, true); !ok || kind != rendererKindCard {
				t.Fatalf("uppercase alias did not map to card")
			}
			continue
		}
		if kind, ok := rendererFenceKind(lang, recipe, true); !ok || kind != rendererKindCard {
			t.Fatalf("card autodetect failed for fence %q", lang)
		}
	}
	// Ordinary JSON stays plain code.
	if _, ok := rendererFenceKind("json", `{"type":"bar","labels":["a"]}`, true); ok {
		t.Fatalf("ordinary json should stay code")
	}
	if _, ok := rendererFenceKind("json", recipe, false); ok {
		t.Fatalf("renderer disabled should not autodetect cards")
	}
	// HTML fences never map to a renderer kind.
	if _, ok := rendererFenceKind("html", "<html></html>", true); ok {
		t.Fatalf("html must stay a code block")
	}
	// The retired command card is no longer a card fence: it falls back to a
	// plain code block (card-fenced command JSON becomes a shell block).
	if _, ok := rendererFenceKind("command", `{"type":"command","commands":[{"cmd":"ls"}]}`, true); ok {
		t.Fatalf("command fence must not be treated as a card")
	}
	if isKnownCardType("command") {
		t.Fatalf("command must not be a known card type")
	}
}

func TestStreamingSafeSourceKeepsRendererFencesOpen(t *testing.T) {
	for _, lang := range []string{"mermaid", "chart", "card"} {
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
		`{"type":"compare","title":"5 列对比","options":["3–4 月","5–6 月初","6 月底–8 月","9–10 月上中旬","11–3 月"],"rows":[{"label":"核心看点","values":["a","b","c","d","e"]},{"label":"天气/路况","values":["a","b","c","d","e"]}]}`,
		`{"type":"recipe","time":"5 分钟","servings":"1 人","ingredients":[{"name":"蛋","amount":"1 个"}],"steps":["煮"]}`,
		`{"type":"itinerary","days":[{"day":"D1","items":[{"time":"09:00","title":"出发"}]}]}`,
		`{"type":"timer","seconds":60}`,
		`{"type":"weather","location":"北京","current":{"temperature":-4,"apparent":-8,"humidity":54,"wind":4,"code":0,"is_day":true,"time":"2026-12-22T23:30"},"days":[{"date":"2026-12-22","code":0,"max":2,"min":-9}],"source":"中国天气网"}`,
		`{"type":"stats","items":[{"label":"响应","value":"168","unit":"ms"}]}`,
		`{"type":"checklist","items":[{"text":"待办","done":false}]}`,
		`{"type":"wheel","title":"吃什么","options":["火锅","面馆","日料"]}`,
		`{"type":"roulette","options":["A","B"]}`,
		`{"type":"mortgage","title":"房贷","loan":100,"years":30,"rate":3.1,"unit":"万元"}`,
		`{"type":"word","word":"ephemeral","phonetic":"/test/","part":"adj.","meaning":"短暂的","example":"x","translation":"y"}`,
		`{"type":"vocab","words":[{"word":"a","meaning":"甲"},{"word":"b","meaning":"乙"}]}`,
		`{"type":"tutorial","title":"教程","steps":[{"title":"第一步","detail":"做这个","tip":"提示"},{"title":"第二步"}]}`,
		`{"type":"tutorial","steps":["第一步","第二步"]}`,
		`{"type":"poll","title":"投票","question":"选哪个？","options":["A","B","C"],"votes":[1,2,0]}`,
		`{"type":"vote","options":["A","B"]}`,
		`{"type":"rating","title":"评分","items":[{"name":"画面","score":4.5,"max":5,"note":"好"},{"name":"剧情","score":3}]}`,
		`{"type":"timeline","title":"时间线","events":[{"time":"2024","title":"开始","detail":"第一步"}]}`,
		`{"type":"proscons","title":"优缺点","pros":["快","省"],"cons":["贵"]}`,
		`{"type":"faq","title":"问答","items":[{"q":"问","a":"答"}]}`,
		`{"type":"budget","title":"预算","unit":"元","items":[{"label":"房租","amount":3000,"note":"固定"},{"label":"收入","amount":-500}]}`,
	}
	for _, src := range valid {
		if _, err := cardParse(src); err != nil {
			t.Fatalf("expected valid card %s: %v", src, err)
		}
	}
	if spec, err := cardParse(valid[7]); err != nil || spec.Current == nil || len(spec.WDays) != 1 {
		t.Fatalf("weather days/current not parsed from answer JSON: %#v %v", spec, err)
	}
	bad := []string{
		`{"type":"unknown","title":"x"}`,
		`{"type":"quiz","questions":[]}`,
		`{"type":"compare","options":["A"],"rows":[]}`,
		`{"type":"timer","seconds":0}`,
		`{"type":"recipe","ingredients":[],"steps":[]}`,
		`{"type":"weather","location":"北京"}`,
		`{"type":"wheel","options":["只有一个"]}`,
		`{"type":"word","word":"","meaning":""}`,
		`{"type":"tutorial","steps":[]}`,
		`{"type":"command","commands":[]}`,
		`{"type":"command","title":"命令","commands":[{"label":"安装","cmd":"npm install"}]}`,
		`{"type":"terminal","command":"ls -la"}`,
		`{"type":"poll","options":["只有一个"]}`,
		`{"type":"poll","options":["A","B"],"votes":[1]}`,
		`{"type":"rating","items":[]}`,
		`{"type":"timeline","events":[]}`,
		`{"type":"proscons","pros":[],"cons":[]}`,
		`{"type":"faq","items":[{"q":"只有问题"}]}`,
		`{"type":"budget","items":[{"label":"","amount":1}]}`,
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

func TestCommandCardScriptFallback(t *testing.T) {
	src := `{"type":"command","title":"启动本地开发","commands":[{"label":"安装依赖","cmd":"npm install"},{"label":"启动开发服务器","cmd":"npm run dev","note":"默认监听 5173 端口"},{"cmd":"npm run build"}]}`
	script, ok := commandCardScript(src)
	if !ok {
		t.Fatal("command card should convert to a shell script")
	}
	want := "# 启动本地开发\n# 安装依赖\nnpm install\n# 启动开发服务器 — 默认监听 5173 端口\nnpm run dev\nnpm run build"
	if script != want {
		t.Fatalf("script =\n%s\nwant\n%s", script, want)
	}
	if _, ok := commandCardScript(`{"type":"command","commands":["ls -la","pwd"]}`); !ok {
		t.Fatal("string command list should convert")
	}
	if _, ok := commandCardScript(`{"type":"terminal","command":"ls -la"}`); !ok {
		t.Fatal("single command alias should convert")
	}
	if _, ok := commandCardScript(`{"type":"command","commands":[]}`); ok {
		t.Fatal("empty command card must not convert")
	}
	if _, ok := commandCardScript(`{"type":"quiz","questions":[{"q":"1","options":["a","b"],"answer":0}]}`); ok {
		t.Fatal("non-command cards must not convert")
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

func TestHTMLPreviewPanelBoundsAndNoSandboxRules(t *testing.T) {
	var r rendererRuntime
	minW, maxW := r.previewBounds(1200)
	if minW < 300 || maxW > 900 || minW >= maxW {
		t.Fatalf("unexpected bounds for 1200: %v..%v", minW, maxW)
	}
	minS, maxS := r.previewBounds(600)
	if minS <= 0 || minS > maxS || maxS > 600 {
		t.Fatalf("unexpected bounds for 600: %v..%v", minS, maxS)
	}
}

func TestRendererDemoCoversAllTypesAndErrorStates(t *testing.T) {
	md := rendererDemoMarkdown
	for _, block := range []string{"```mermaid", "```chart", "```card", "```html\n", "```json"} {
		if !strings.Contains(md, block) {
			t.Fatalf("demo missing block %q", block)
		}
	}
	if strings.Contains(md, "```html-app") {
		t.Fatalf("demo must not use html-app fences")
	}
	for _, block := range []string{} {
		if !strings.Contains(md, block) {
			t.Fatalf("demo missing block %q", block)
		}
	}
	for _, cardType := range []string{`"type":"quiz"`, `"type":"flashcard"`, `"type":"compare"`, `"type":"recipe"`, `"type":"itinerary"`, `"type":"timer"`, `"type":"weather"`, `"type":"stats"`, `"type":"checklist"`, `"type":"wheel"`, `"type":"mortgage"`, `"type":"word"`, `"type":"tutorial"`, `"type":"command"`, `"type":"unknown-widget"`} {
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
