package appui

import (
	"strings"
	"testing"
)

// This mirrors the exact failure reported from a real card: card HTML was
// emitted with literal newlines and unescaped double quotes around attributes.
func TestCardParseRepairsRawHTMLString(t *testing.T) {
	src := "{\"type\":\"html\",\"title\":\"詹氏车钩自动连挂 · 交互模拟（示例，非比例）\",\"height\":430,\"html\":\"<style>\n*{box-sizing:border-box}\n.box{padding:12px;background:var(--dm-surface,#fafafa)}\n</style>\n<div class=\"wrap\">\n  <button class=\"btn\" id=\"btn\">模拟连挂</button>\n  <span id=\"state\">状态：分离</span>\n</div>\n<script>\nconst label = 'ok';\nbtn.addEventListener('click', () => { state.textContent = label; });\n</script>\"}"
	spec, err := cardParse(src)
	if err != nil {
		t.Fatalf("cardParse rejected raw HTML card: %v", err)
	}
	if spec.Type != "html" || spec.Height != 430 {
		t.Fatalf("unexpected spec: type=%q height=%v", spec.Type, spec.Height)
	}
	if !strings.Contains(spec.HTML, "class=\"wrap\"") || !strings.Contains(spec.HTML, "\n*{box-sizing:border-box}") {
		t.Fatalf("html content was not preserved: %q", spec.HTML)
	}
}

func TestCardAndChartLooseJSONRepairs(t *testing.T) {
	// Trailing comma + raw newline in title for a native card.
	native := "{\n  \"type\": \"compare\",\n  \"title\": \"方案\n对比\",\n  \"options\": [\"A\", \"B\"],\n  \"rows\": [{\"label\": \"价格\", \"values\": [\"10\", \"20\"]},],\n}"
	spec, err := cardParse(native)
	if err != nil {
		t.Fatalf("native card repair failed: %v", err)
	}
	if spec.Type != "compare" || spec.Title != "方案\n对比" {
		t.Fatalf("unexpected native spec: %#v", spec)
	}

	chart := "{\"type\":\"line\",\"title\":\"响应\n耗时\",\"labels\":[\"周一\",\"周二\"],\"series\":[{\"name\":\"P50\",\"data\":[120,110,]},],}"
	cs, err := chartParse(chart)
	if err != nil {
		t.Fatalf("chart repair failed: %v", err)
	}
	if cs.Title != "响应\n耗时" || len(cs.Series) != 1 || len(cs.Series[0].Data) != 2 {
		t.Fatalf("unexpected chart spec: %#v", cs)
	}
}

func TestRepairJSONSourceLeavesValidJSONUntouched(t *testing.T) {
	valid := `{"type":"html","title":"x","height":200,"html":"<div class=\"a\">\nline</div>"}`
	if got := repairJSONSource(valid); got != valid {
		t.Fatalf("valid JSON changed:\n%s", got)
	}
}

func TestCardJSONRescuedFromTextFence(t *testing.T) {
	src := "{\n\"type\":\"html\",\"title\":\"t\",\"height\":180,\"html\":\"<div class=\\\"x\\\">\nhello\n</div>\"}"
	kind, ok := rendererFenceKind("text", src, true)
	if !ok || kind != rendererKindCard {
		t.Fatalf("rendererFenceKind(text) = %q,%v; want card,true", kind, ok)
	}
	// Ordinary text fences must stay text code blocks.
	if _, ok := rendererFenceKind("text", "just some prose\nnot json", true); ok {
		t.Fatal("plain text fence should not be treated as card")
	}
}

func TestRepairRawBackslashesAndRegex(t *testing.T) {
	src := "{\"type\":\"html\",\"html\":\"<script>\nconst re = /\\d+/g;\nconst s = 'a\\nb';\n</script>\"}"
	spec, err := cardParse(src)
	if err != nil {
		t.Fatalf("cardParse failed: %v", err)
	}
	if !strings.Contains(spec.HTML, `/\d+/g`) {
		t.Fatalf("raw regex backslash not preserved: %q", spec.HTML)
	}
}
