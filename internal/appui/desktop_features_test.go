package appui

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"deepmac/internal/model"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.6.50", "0.6.49", 1},
		{"0.6.49", "0.6.50", -1},
		{"v0.6.49", "0.6.49", 0},
		{"0.7", "0.6.99", 1},
		{"0.6.49", "0.6.49.1", -1},
		{"1.0.0", "0.9.9", 1},
	}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Fatalf("compareVersions(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
	if !isNewerVersion("0.6.50", "0.6.49") || isNewerVersion("0.6.49", Version) {
		t.Fatal("isNewerVersion mismatch")
	}
}

func TestParseUpdateRelease(t *testing.T) {
	raw := []byte(`{
		"tag_name":"v0.6.50","name":"DeepMac 0.6.50",
		"html_url":"https://github.com/shaoao/deepseek-desk/releases/tag/v0.6.50",
		"body":"# Notes\n- Faster updates\n- Better export",
		"published_at":"2026-12-28T08:00:00Z",
		"assets":[
			{"name":"DeepMac-0.6.50-x64.dmg","browser_download_url":"https://example.com/x64.dmg","size":10},
			{"name":"DeepMac-0.6.50-arm64.dmg","browser_download_url":"https://example.com/arm64.dmg","size":20},
			{"name":"notes.txt","browser_download_url":"https://example.com/notes.txt","size":1}
		]
	}`)
	info, err := parseUpdateRelease(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if info.Version != "0.6.50" || info.URL == "" || len(info.Assets) != 3 {
		t.Fatalf("unexpected info: %+v", info)
	}
	if a := info.preferredUpdateAsset(); a == nil || !strings.HasSuffix(a.Name, ".dmg") {
		t.Fatalf("preferred asset wrong: %+v", a)
	}
	if _, err := parseUpdateRelease([]byte(`{"tag_name":"nightly"}`)); err == nil {
		t.Fatal("expected invalid tag error")
	}
	if got := cleanReleaseExcerpt(info.Body, 3); got != "Faster updates\nBetter export" {
		t.Fatalf("excerpt=%q", got)
	}
}

func TestFindInMessages(t *testing.T) {
	msgs := []model.Message{
		{ID: "u1", Role: model.RoleUser, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "如何配置 DeepMac 的快捷键？"}}},
		{ID: "a1", Role: model.RoleAssistant, Fragments: []model.Fragment{
			{Type: model.FragThink, Content: "deepmac 快捷键思考"},
			{Type: model.FragResponse, Content: "在设置里打开 DeepMac 快捷键页面即可修改快捷键。"},
		}},
		{ID: "a2", Role: model.RoleAssistant, Fragments: []model.Fragment{
			{Type: model.FragResponse, Content: "无关回答"},
		}},
	}
	res := findInMessages(msgs, "deepmac")
	if len(res) != 2 {
		t.Fatalf("matches=%d want 2: %+v", len(res), res)
	}
	if res[0].MsgID != "u1" || res[1].MsgID != "a1" || res[1].Count != 1 {
		t.Fatalf("unexpected matches: %+v", res)
	}
	if !strings.Contains(strings.ToLower(res[0].Match), "deepmac") {
		t.Fatalf("match text=%q", res[0].Match)
	}
	if got := findInMessages(msgs, "   "); len(got) != 0 {
		t.Fatalf("blank query returned %d", len(got))
	}
	if got := findInMessages(msgs, "不存在的词"); len(got) != 0 {
		t.Fatalf("missing query returned %d", len(got))
	}
}

func TestShortcutCanonicalAndConflict(t *testing.T) {
	c, ok := canonicalAccel("CmdOrCtrl+Shift+M")
	if !ok || c != "cmd+shift+m" {
		t.Fatalf("canonical=%q ok=%v", c, ok)
	}
	if c2, ok := canonicalAccel("shift+cmd+m"); !ok || c2 != c {
		t.Fatalf("order should not matter: %q", c2)
	}
	if _, ok := canonicalAccel("M"); ok {
		t.Fatal("bare key without modifier should be rejected")
	}
	if _, ok := canonicalAccel("CmdOrCtrl+"); ok {
		t.Fatal("missing key should be rejected")
	}
	if c, ok := canonicalAccel("CmdOrCtrl+Q"); !ok || !reservedShortcuts[c] {
		t.Fatal("Cmd+Q should be flagged as reserved")
	}
	var s model.Settings
	if def := shortcutConflict(s, "find_in_chat", "cmd+f"); def == nil || def.ID != "find_in_chat" {
		// exceptID skips itself; no other action defaults to cmd+f
		if def != nil {
			t.Fatalf("unexpected conflict: %+v", def)
		}
	}
	if def := shortcutConflict(s, "find_in_chat", "cmd+n"); def == nil || def.ID != "new_chat" {
		t.Fatalf("expected conflict with new_chat, got %+v", def)
	}
	s.Shortcuts = map[string]string{"new_chat": "none"}
	if def := shortcutConflict(s, "find_in_chat", "cmd+n"); def != nil {
		t.Fatalf("disabled shortcut should not conflict, got %+v", def)
	}
}

func sampleBundle() exportBundle {
	return exportBundle{
		App: "DeepMac", Version: "0.6.50", ExportedAt: "2026-12-28T10:00:00+08:00",
		Sessions: []exportSession{{
			ID: "s1", Title: "导出测试 / Demo", CreatedAt: "2026-12-28T09:00:00+08:00", UpdatedAt: "2026-12-28T09:05:00+08:00",
			Messages: []exportMessage{
				{ID: "m1", Role: "user", Content: "你好 <script>alert(1)</script>"},
				{ID: "m2", Role: "assistant", Content: "# 标题\n\n- 第一项\n- 第二项\n\n| A | B |\n| - | - |\n| 1 | 2 |\n\n```go\nfmt.Println(\"hi\")\n```", Thinking: "先想一想"},
			},
		}},
	}
}

func TestMarkdownExportAndZip(t *testing.T) {
	b := sampleBundle()
	md := sessionToMarkdown(b.Sessions[0], 1)
	for _, want := range []string{"# 导出测试 / Demo", "你好", "第一项", "fmt.Println"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
	zipData, err := buildMarkdownZip(b)
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		t.Fatalf("zip reader: %v", err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["index.md"] || !names["01-导出测试 Demo.md"] {
		t.Fatalf("unexpected zip entries: %v", names)
	}
}

func TestMarkdownToHTMLAndExportDocument(t *testing.T) {
	src := "# 标题\n\n**粗体** 与 [链接](https://example.com)\n\n- 项一\n- 项二\n\n> 引用\n\n| A | B |\n| - | - |\n| 1 | 2 |\n\n```js\nconst x = 1 < 2\n```"
	out := markdownToHTML(src)
	for _, want := range []string{"<h1>标题</h1>", "<strong>粗体</strong>", `href="https://example.com"`, "<ul>", "<li>项一</li>", "<blockquote>", "<table>", "<td>2</td>", "const x = 1 &lt; 2"} {
		if !strings.Contains(out, want) {
			t.Fatalf("html missing %q:\n%s", want, out)
		}
	}
	b := sampleBundle()
	doc := buildExportHTML(b, false)
	if !strings.Contains(doc, "id=\"dm-export-ready\"") || !strings.Contains(doc, "&lt;script&gt;") {
		t.Fatalf("export doc not safe/ready: %s", doc[:min(len(doc), 400)])
	}
	if strings.Contains(doc, "<script>alert(1)</script>") {
		t.Fatal("raw script tag leaked into export HTML")
	}
	// JSON round-trip keeps roles and thinking.
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	var back exportBundle
	if err := json.Unmarshal(raw, &back); err != nil || back.Sessions[0].Messages[1].Thinking != "先想一想" {
		t.Fatalf("json round trip failed: %v %+v", err, back)
	}
}
