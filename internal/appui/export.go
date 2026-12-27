package appui

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

type exportMessage struct {
	ID        string `json:"id"`
	Role      string `json:"role"`
	CreatedAt string `json:"created_at,omitempty"`
	Content   string `json:"content"`
	Thinking  string `json:"thinking,omitempty"`
}

type exportSession struct {
	ID        string          `json:"id"`
	Title     string          `json:"title"`
	CreatedAt string          `json:"created_at,omitempty"`
	UpdatedAt string          `json:"updated_at,omitempty"`
	Pinned    bool            `json:"pinned"`
	Messages  []exportMessage `json:"messages"`
}

type exportBundle struct {
	App        string          `json:"app"`
	Version    string          `json:"version"`
	UserName   string          `json:"user_name,omitempty"`
	ExportedAt string          `json:"exported_at"`
	Sessions   []exportSession `json:"sessions"`
}

func msTime(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).Format(time.RFC3339)
}

func displayTime(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).Format("2006-01-02 15:04")
}

// displayTitleLocalized is model.Session.DisplayTitle with interface language.
func displayTitleLocalized(s model.Session) string {
	if strings.TrimSpace(s.Title) != "" {
		return s.Title
	}
	return T("新对话")
}

// buildExportBundle snapshots the selected sessions from in-memory state first,
// falling back to the local store for conversations not currently loaded.
func (a *App) buildExportBundle(ids []string) exportBundle {
	snap := a.svc.Snapshot()
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	b := exportBundle{
		App: "DeepMac", Version: Version,
		UserName:   strings.TrimSpace(snap.User.Name),
		ExportedAt: time.Now().Format(time.RFC3339),
	}
	seen := map[string]bool{}
	addSession := func(s model.Session) {
		if seen[s.ID] {
			return
		}
		seen[s.ID] = true
		msgs := a.svc.MessagesFor(s.ID)
		if len(msgs) == 0 && a.store != nil {
			if cached, err := a.store.LoadMessages(s.ID); err == nil {
				msgs = cached
			}
		}
		es := exportSession{
			ID: s.ID, Title: displayTitleLocalized(s), Pinned: s.Pinned,
			CreatedAt: msTime(s.CreatedAt), UpdatedAt: msTime(s.UpdatedAt),
		}
		for _, m := range msgs {
			var role, content, thinking string
			switch m.Role {
			case model.RoleUser:
				role, content = "user", strings.TrimSpace(model.StripToneBlocks(m.Text()))
			case model.RoleAssistant:
				role = "assistant"
				content = strings.TrimSpace(model.VisibleAssistantText(m.Text(), false))
				thinking = strings.TrimSpace(model.StripToneBlocks(m.Thinking()))
			default:
				continue
			}
			if content == "" && thinking == "" {
				continue
			}
			es.Messages = append(es.Messages, exportMessage{
				ID: m.ID, Role: role, CreatedAt: msTime(m.CreatedAt),
				Content: content, Thinking: thinking,
			})
		}
		b.Sessions = append(b.Sessions, es)
	}
	// Preserve the sidebar order (pinned first, then recent).
	for _, s := range snap.Sessions {
		if !s.Draft && want[s.ID] {
			addSession(s)
		}
	}
	// Any selected id missing from the snapshot is still exported by id.
	for _, id := range ids {
		if !seen[id] && id != "" {
			if a.store != nil {
				if sessions, err := a.store.LoadSessions(); err == nil {
					for _, s := range sessions {
						if s.ID == id {
							addSession(s)
							break
						}
					}
				}
			}
		}
	}
	return b
}

func safeExportName(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		title = T("对话")
	}
	var b strings.Builder
	for _, r := range title {
		switch {
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' ||
			r == '<' || r == '>' || r == '|' || unicode.IsControl(r):
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(strings.Join(strings.Fields(b.String()), " "))
	rs := []rune(out)
	if len(rs) > 44 {
		out = string(rs[:44]) + "…"
	}
	if out == "" || out == "." || out == ".." {
		out = T("对话")
	}
	return out
}

func sessionToMarkdown(es exportSession, idx int) string {
	var b strings.Builder
	title := es.Title
	if strings.TrimSpace(title) == "" {
		title = T("未命名对话")
	}
	fmt.Fprintf(&b, "# %s\n\n", title)
	if es.UpdatedAt != "" {
		fmt.Fprintf(&b, "> %s：%s · %s：%d · DeepMac v%s\n\n", T("更新时间"), displayTime(timeFromISO(es.UpdatedAt)), T("消息"), len(es.Messages), Version)
	}
	for _, m := range es.Messages {
		b.WriteString("\n---\n\n")
		if m.Role == "user" {
			role := T("你")
			if ts := displayTime(timeFromISO(m.CreatedAt)); ts != "" {
				fmt.Fprintf(&b, "### %s · %s\n\n", role, ts)
			} else {
				fmt.Fprintf(&b, "### %s\n\n", role)
			}
			b.WriteString(strings.TrimSpace(m.Content))
			b.WriteString("\n")
		} else {
			role := "DeepSeek"
			if ts := displayTime(timeFromISO(m.CreatedAt)); ts != "" {
				fmt.Fprintf(&b, "### %s · %s\n\n", role, ts)
			} else {
				fmt.Fprintf(&b, "### %s\n\n", role)
			}
			b.WriteString(strings.TrimSpace(m.Content))
			b.WriteString("\n")
		}
	}
	return b.String()
}

func timeFromISO(s string) int64 {
	if s == "" {
		return 0
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return 0
	}
	return t.UnixMilli()
}

var (
	reMDHeading   = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	reMDOrdered   = regexp.MustCompile(`^\s*(\d+)[.)]\s+(.*)$`)
	reMDUnordered = regexp.MustCompile(`^\s*[-*+]\s+(.*)$`)
	reMDTableSep  = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)+\|?\s*$`)
	reMDLink      = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)
	reMDBold      = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reMDItalic    = regexp.MustCompile(`\*([^*\n]+)\*`)
	reMDStrike    = regexp.MustCompile(`~~([^~]+)~~`)
)

// exportInlineHTML renders a compact subset of Markdown inline syntax safely.
func exportInlineHTML(s string) string {
	parts := strings.Split(s, "`")
	var b strings.Builder
	for i, part := range parts {
		if i%2 == 1 {
			b.WriteString("<code>")
			b.WriteString(html.EscapeString(part))
			b.WriteString("</code>")
			continue
		}
		esc := html.EscapeString(part)
		// Links, images first (operate on escaped text but URLs stay intact).
		esc = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)\)`).ReplaceAllString(esc, `<span class="img-alt">[${1}]</span>`)
		esc = reMDLink.ReplaceAllStringFunc(esc, func(m string) string {
			sub := reMDLink.FindStringSubmatch(m)
			if len(sub) != 3 {
				return m
			}
			href := sub[2]
			if !strings.HasPrefix(href, "http://") && !strings.HasPrefix(href, "https://") {
				return m
			}
			return `<a href="` + href + `">` + sub[1] + `</a>`
		})
		esc = reMDBold.ReplaceAllString(esc, `<strong>$1</strong>`)
		esc = reMDStrike.ReplaceAllString(esc, `<del>$1</del>`)
		esc = reMDItalic.ReplaceAllString(esc, `<em>$1</em>`)
		b.WriteString(esc)
	}
	return b.String()
}

func splitTableRow(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	cells := strings.Split(line, "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

// markdownToHTML converts common Markdown to a clean, self-contained HTML
// fragment for PDF export (headings, lists, quotes, tables, code, emphasis).
func markdownToHTML(src string) string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	lines := strings.Split(src, "\n")
	var b strings.Builder
	i := 0
	for i < len(lines) {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if trim == "" {
			i++
			continue
		}
		if strings.HasPrefix(trim, "```") {
			lang := strings.TrimSpace(strings.TrimPrefix(trim, "```"))
			i++
			var code []string
			for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
				code = append(code, lines[i])
				i++
			}
			if i < len(lines) {
				i++
			}
			b.WriteString(`<pre`)
			if lang != "" {
				b.WriteString(` data-lang="` + html.EscapeString(lang) + `"`)
			}
			b.WriteString(`><code>` + html.EscapeString(strings.Join(code, "\n")) + `</code></pre>`)
			continue
		}
		if m := reMDHeading.FindStringSubmatch(trim); m != nil {
			lv := len(m[1])
			fmt.Fprintf(&b, `<h%d>%s</h%d>`, lv, exportInlineHTML(m[2]), lv)
			i++
			continue
		}
		if trim == "---" || trim == "***" || trim == "___" {
			b.WriteString("<hr>")
			i++
			continue
		}
		// Table: header + separator row.
		if strings.Contains(trim, "|") && i+1 < len(lines) && reMDTableSep.MatchString(lines[i+1]) {
			header := splitTableRow(line)
			i += 2
			var rows [][]string
			for i < len(lines) && strings.Contains(lines[i], "|") && strings.TrimSpace(lines[i]) != "" {
				rows = append(rows, splitTableRow(lines[i]))
				i++
			}
			b.WriteString("<table><thead><tr>")
			for _, c := range header {
				b.WriteString("<th>" + exportInlineHTML(c) + "</th>")
			}
			b.WriteString("</tr></thead><tbody>")
			for _, r := range rows {
				b.WriteString("<tr>")
				for ci := range header {
					cell := ""
					if ci < len(r) {
						cell = r[ci]
					}
					b.WriteString("<td>" + exportInlineHTML(cell) + "</td>")
				}
				b.WriteString("</tr>")
			}
			b.WriteString("</tbody></table>")
			continue
		}
		if strings.HasPrefix(trim, ">") {
			var quoted []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
				q := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), ">"))
				quoted = append(quoted, exportInlineHTML(q))
				i++
			}
			b.WriteString("<blockquote>" + strings.Join(quoted, "<br>") + "</blockquote>")
			continue
		}
		if reMDUnordered.MatchString(line) {
			b.WriteString("<ul>")
			for i < len(lines) && reMDUnordered.MatchString(lines[i]) {
				m := reMDUnordered.FindStringSubmatch(lines[i])
				b.WriteString("<li>" + exportInlineHTML(m[1]) + "</li>")
				i++
			}
			b.WriteString("</ul>")
			continue
		}
		if reMDOrdered.MatchString(line) {
			b.WriteString("<ol>")
			for i < len(lines) && reMDOrdered.MatchString(lines[i]) {
				m := reMDOrdered.FindStringSubmatch(lines[i])
				b.WriteString("<li>" + exportInlineHTML(m[2]) + "</li>")
				i++
			}
			b.WriteString("</ol>")
			continue
		}
		// Paragraph: gather until blank line or next block start.
		var para []string
		for i < len(lines) {
			t := strings.TrimSpace(lines[i])
			if t == "" || strings.HasPrefix(t, "```") || reMDHeading.MatchString(t) ||
				strings.HasPrefix(t, ">") || reMDUnordered.MatchString(lines[i]) ||
				reMDOrdered.MatchString(lines[i]) || t == "---" {
				break
			}
			para = append(para, exportInlineHTML(t))
			i++
		}
		if len(para) > 0 {
			b.WriteString("<p>" + strings.Join(para, "<br>") + "</p>")
		}
	}
	return b.String()
}

const exportPDFCSS = `
@page { size: A4; margin: 0; }
* { box-sizing: border-box; }
html, body { margin: 0; padding: 0; background: #fff; }
body {
  font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", "Hiragino Sans GB", "Helvetica Neue", sans-serif;
  color: #1d1d1f; font-size: 10.3pt; line-height: 1.78;
  -webkit-font-smoothing: antialiased; word-break: break-word;
}
.cover {
  position: relative; overflow: hidden;
  height: 297mm; padding: 24mm 22mm 20mm 22mm; page-break-after: always;
  background: linear-gradient(158deg, #f7f9ff 0%, #eef2ff 46%, #fbf6ff 100%);
  display: flex; flex-direction: column; justify-content: space-between;
}
.cover .orb { position: absolute; border-radius: 50%; pointer-events: none; }
.cover .orb.a { width: 230px; height: 230px; right: -70px; top: -80px; background: radial-gradient(circle, rgba(104,124,255,.20), rgba(104,124,255,0) 70%); }
.cover .orb.b { width: 280px; height: 280px; left: -110px; bottom: 30px; background: radial-gradient(circle, rgba(155,120,255,.16), rgba(155,120,255,0) 70%); }
.cover .brand { display: flex; align-items: center; gap: 11px; position: relative; }
.cover .mark {
  width: 42px; height: 42px; border-radius: 12px;
  background: linear-gradient(145deg, #4d6bfe, #6d5cff);
  color: #fff; font-size: 20px; font-weight: 720; text-align: center; line-height: 42px;
  letter-spacing: -0.6px; box-shadow: 0 10px 24px rgba(77,107,254,.24);
}
.cover .brand-name { font-size: 12.5pt; font-weight: 680; letter-spacing: -.1px; color: #1d1d1f; line-height: 1.2; }
.cover .brand-sub { font-size: 7.6pt; font-weight: 640; letter-spacing: 1.5px; text-transform: uppercase; color: #86868b; margin-top: 2px; }
.cover .hero { position: relative; margin-top: 24mm; }
.cover .eyebrow {
  display: inline-block; padding: 4px 11px; border-radius: 999px;
  background: rgba(77,107,254,.10); color: #4a5ff0;
  font-size: 8.4pt; font-weight: 650; letter-spacing: .3px; margin-bottom: 14px;
}
.cover h1 { margin: 0 0 12px; font-size: 34pt; font-weight: 760; letter-spacing: -1.5px; line-height: 1.16; color: #151517; max-width: 158mm; }
.cover .sub { margin: 0; color: #6e6e73; font-size: 12pt; line-height: 1.7; max-width: 132mm; }
.cover .owner { display: flex; align-items: center; gap: 11px; margin-top: 20px; }
.cover .owner .avatar {
  width: 34px; height: 34px; border-radius: 50%; text-align: center; line-height: 34px;
  background: linear-gradient(145deg, #5a72ff, #8b6cff); color: #fff; font-size: 12.5pt; font-weight: 680;
  box-shadow: 0 6px 16px rgba(77,107,254,.22);
}
.cover .owner .k { font-size: 7.5pt; font-weight: 650; letter-spacing: .7px; text-transform: uppercase; color: #86868b; }
.cover .owner .v { font-size: 11.5pt; font-weight: 620; color: #1d1d1f; }
.cover .lower { position: relative; }
.cover .toc {
  background: rgba(255,255,255,.74); border: 1px solid rgba(77,107,254,.14);
  border-radius: 16px; padding: 14px 16px 12px 16px; margin-bottom: 18px;
  box-shadow: 0 14px 36px rgba(56,72,150,.08);
}
.cover .toc-title { font-size: 8pt; font-weight: 700; color: #86868b; letter-spacing: 1.1px; text-transform: uppercase; margin-bottom: 8px; }
.cover .toc-item { display: flex; align-items: center; gap: 9px; font-size: 10pt; font-weight: 520; color: #303034; padding: 4px 0; }
.cover .toc-item .n {
  width: 22px; height: 22px; line-height: 22px; text-align: center; border-radius: 7px;
  background: rgba(77,107,254,.10); color: #4d5ff0; font-size: 8pt; font-weight: 700;
  font-variant-numeric: tabular-nums; flex: none;
}
.cover .meta { display: flex; gap: 28px; border-top: 1px solid rgba(60,60,67,.14); padding-top: 14px; }
.cover .meta .k { font-size: 7.6pt; color: #86868b; letter-spacing: .6px; text-transform: uppercase; margin-bottom: 2px; }
.cover .meta .v { font-size: 10.8pt; font-weight: 620; color: #1d1d1f; }

.sheet { padding: 17mm 17mm 20mm 17mm; }
.session { padding-top: 1mm; }
.session + .session { page-break-before: always; }
.session-head { display: flex; align-items: flex-start; gap: 12px; margin-bottom: 7mm; padding-bottom: 4.5mm; border-bottom: 1px solid #e7e8ee; }
.session-head .idx {
  width: 34px; height: 34px; line-height: 34px; text-align: center; flex: none;
  border-radius: 10px; background: rgba(77,107,254,.10); color: #4d5ff0;
  font-size: 11pt; font-weight: 720; font-variant-numeric: tabular-nums; margin-top: 2px;
}
.session-head h2 { margin: 0 0 4px; font-size: 19pt; font-weight: 740; letter-spacing: -.5px; line-height: 1.3; color: #151517; }
.session-head .meta { color: #86868b; font-size: 8.8pt; font-weight: 500; }
.msg { margin: 0 0 6.5mm 0; page-break-inside: auto; }
.msg .role {
  display: inline-block; padding: 2px 8px; border-radius: 999px; margin-bottom: 5px;
  font-size: 7.6pt; font-weight: 700; letter-spacing: .45px; text-transform: uppercase;
  color: #6e6e73; background: #f2f2f7;
}
.msg.user .role { background: rgba(77,107,254,.10); color: #4658e8; }
.msg.user .body {
  background: #f7f8fc; border-radius: 12px; padding: 10px 14px;
  border: 1px solid #e8ebf4; font-size: 10.3pt; line-height: 1.72;
}
.msg.assistant .role { background: transparent; color: #4d6bfe; padding-left: 0; }
.msg.assistant .role::before {
  content: ""; display: inline-block; width: 6px; height: 6px; border-radius: 50%;
  background: #4d6bfe; margin-right: 5px; vertical-align: 1px;
}
.md p { margin: 0 0 7px; }
.md p:last-child { margin-bottom: 0; }
.md h1, .md h2, .md h3, .md h4 { margin: 14px 0 6px; font-weight: 700; letter-spacing: -.2px; line-height: 1.35; color: #1d1d1f; }
.md h1 { font-size: 15pt; } .md h2 { font-size: 13.5pt; } .md h3 { font-size: 12pt; } .md h4 { font-size: 11pt; }
.md ul, .md ol { margin: 4px 0 8px; padding-left: 20px; }
.md li { margin: 2px 0; }
.md blockquote { margin: 8px 0; padding: 4px 12px; border-left: 3px solid #c7d0ff; color: #515154; background: #f8f9ff; border-radius: 0 7px 7px 0; }
.md code { font-family: "SF Mono", Menlo, Monaco, monospace; font-size: 9pt; background: #f2f2f7; padding: 1px 4px; border-radius: 4px; color: #2c2c2e; }
.md pre { margin: 8px 0; padding: 10px 12px; background: #f6f7fa; border: 1px solid #e7e8ef; border-radius: 10px; white-space: pre-wrap; overflow-wrap: anywhere; page-break-inside: avoid; }
.md pre code { background: transparent; padding: 0; font-size: 8.6pt; line-height: 1.55; color: #24292f; white-space: pre-wrap; }
.md table { width: 100%; border-collapse: collapse; margin: 8px 0; font-size: 9.3pt; page-break-inside: avoid; }
.md th, .md td { border: 1px solid #e5e5ea; padding: 5px 8px; text-align: left; vertical-align: top; }
.md th { background: #f5f5f7; font-weight: 650; }
.md hr { border: none; border-top: 1px solid #e5e5ea; margin: 10px 0; }
.md a { color: #3657e8; text-decoration: none; }
.md .img-alt { color: #86868b; font-style: italic; }
.msg.user .body p { margin: 0 0 4px; } .msg.user .body p:last-child { margin: 0; }
`

func exportInitial(name string) string {
	for _, r := range strings.TrimSpace(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return strings.ToUpper(string(r))
		}
	}
	return "D"
}

func buildExportHTML(bundle exportBundle, dark bool) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html><head><meta charset="utf-8"><title>DeepMac Export</title><style>`)
	b.WriteString(exportPDFCSS)
	b.WriteString(`</style></head><body>`)
	// Cover page: brand, hero title (the conversation name for a single chat),
	// owner badge, table of contents and export metadata.
	b.WriteString(`<section class="cover"><div class="orb a"></div><div class="orb b"></div>`)
	b.WriteString(`<div class="brand"><div class="mark">D</div><div>`)
	b.WriteString(`<div class="brand-name">DeepMac</div>`)
	b.WriteString(`<div class="brand-sub">` + html.EscapeString(T("对话存档")) + `</div></div></div>`)
	b.WriteString(`<div class="hero">`)
	b.WriteString(`<div class="eyebrow">` + html.EscapeString(T("对话导出")) + `</div>`)
	coverTitle := T("对话导出")
	coverSub := T("由 DeepMac 导出的对话记录，保留完整的提问与回答，适合存档、阅读与分享。")
	if len(bundle.Sessions) == 1 {
		if t := strings.TrimSpace(bundle.Sessions[0].Title); t != "" {
			coverTitle = t
		}
		coverSub = fmt.Sprintf(T("%d 条消息 · 保留完整的提问与回答"), len(bundle.Sessions[0].Messages))
	}
	b.WriteString(`<h1>` + html.EscapeString(coverTitle) + `</h1>`)
	b.WriteString(`<p class="sub">` + html.EscapeString(coverSub) + `</p>`)
	if name := strings.TrimSpace(bundle.UserName); name != "" {
		b.WriteString(`<div class="owner"><div class="avatar">` + html.EscapeString(exportInitial(name)) + `</div><div>`)
		b.WriteString(`<div class="k">` + html.EscapeString(T("导出给")) + `</div>`)
		b.WriteString(`<div class="v">` + html.EscapeString(name) + `</div></div></div>`)
	}
	b.WriteString(`</div><div class="lower">`)
	if len(bundle.Sessions) > 1 {
		b.WriteString(`<div class="toc"><div class="toc-title">` + html.EscapeString(T("目录")) + `</div>`)
		for i, s := range bundle.Sessions {
			title := s.Title
			if strings.TrimSpace(title) == "" {
				title = T("未命名对话")
			}
			fmt.Fprintf(&b, `<div class="toc-item"><span class="n">%02d</span><span>%s</span></div>`, i+1, html.EscapeString(title))
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(`<div class="meta">`)
	fmt.Fprintf(&b, `<div><div class="k">%s</div><div class="v">v%s</div></div>`, html.EscapeString(T("版本")), html.EscapeString(bundle.Version))
	fmt.Fprintf(&b, `<div><div class="k">%s</div><div class="v">%d</div></div>`, html.EscapeString(T("对话数量")), len(bundle.Sessions))
	exported := bundle.ExportedAt
	if t, err := time.Parse(time.RFC3339, bundle.ExportedAt); err == nil {
		exported = t.Format("2006-01-02 15:04")
	}
	fmt.Fprintf(&b, `<div><div class="k">%s</div><div class="v">%s</div></div></div></div></section>`, html.EscapeString(T("导出时间")), html.EscapeString(exported))

	b.WriteString(`<main class="sheet">`)
	for si, s := range bundle.Sessions {
		if si > 0 {
			b.WriteString(`</section>`)
		}
		b.WriteString(`<section class="session">`)
		title := s.Title
		if strings.TrimSpace(title) == "" {
			title = T("未命名对话")
		}
		fmt.Fprintf(&b, `<div class="session-head"><div class="idx">%02d</div><div>`, si+1)
		b.WriteString(`<h2>` + html.EscapeString(title) + `</h2>`)
		metaBits := []string{}
		if s.UpdatedAt != "" {
			metaBits = append(metaBits, T("更新于 ")+displayTime(timeFromISO(s.UpdatedAt)))
		}
		metaBits = append(metaBits, fmt.Sprintf(T("%d 条消息"), len(s.Messages)))
		b.WriteString(`<div class="meta">` + html.EscapeString(strings.Join(metaBits, " · ")) + `</div>`)
		b.WriteString(`</div></div>`)
		for _, m := range s.Messages {
			if m.Role == "user" {
				b.WriteString(`<div class="msg user"><div class="role">` + html.EscapeString(T("你")) + `</div><div class="body">`)
				b.WriteString(markdownToHTML(m.Content))
				b.WriteString(`</div></div>`)
			} else {
				b.WriteString(`<div class="msg assistant"><div class="role">DeepSeek</div><div class="md">`)
				b.WriteString(markdownToHTML(m.Content))
				b.WriteString(`</div></div>`)
			}
		}
	}
	if len(bundle.Sessions) > 0 {
		b.WriteString(`</section>`)
	}
	b.WriteString(`</main><div id="dm-export-ready" style="display:none"></div></body></html>`)
	return b.String()
}

func defaultExportDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "."
	}
	dir := filepath.Join(home, "Downloads")
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return dir
	}
	return home
}

func uniqueExportPath(dir, name string) string {
	p := filepath.Join(dir, name)
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return p
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 2; i < 1000; i++ {
		q := filepath.Join(dir, fmt.Sprintf("%s-%d%s", base, i, ext))
		if _, err := os.Stat(q); os.IsNotExist(err) {
			return q
		}
	}
	return p
}

func exportStamp() string {
	return time.Now().Format("2006-01-02_1504")
}

// buildMarkdownDocument renders the selected conversations as one clean
// Markdown file: a single chat directly, several chats with a linked table of
// contents and page breaks between them.
func buildMarkdownDocument(bundle exportBundle) string {
	if len(bundle.Sessions) == 1 {
		return sessionToMarkdown(bundle.Sessions[0], 1)
	}
	var b strings.Builder
	b.WriteString("# " + T("对话导出") + "\n\n")
	fmt.Fprintf(&b, "> DeepMac v%s · %s · %s：%d\n\n", Version, displayTime(timeFromISO(bundle.ExportedAt)), T("对话数量"), len(bundle.Sessions))
	b.WriteString("## " + T("目录") + "\n\n")
	for i, es := range bundle.Sessions {
		title := es.Title
		if strings.TrimSpace(title) == "" {
			title = T("未命名对话")
		}
		fmt.Fprintf(&b, "%d. [%s](#session-%02d)\n", i+1, title, i+1)
	}
	for i, es := range bundle.Sessions {
		fmt.Fprintf(&b, "\n\n<div id=\"session-%02d\"></div>\n\n", i+1)
		b.WriteString(sessionToMarkdown(es, i))
		b.WriteString("\n")
	}
	return b.String()
}

// exportFileBase builds a descriptive, filesystem-safe filename that carries
// the conversation title (or the batch size) and a readable export time.
func exportFileBase(bundle exportBundle) string {
	stamp := exportStamp()
	if len(bundle.Sessions) == 1 {
		title := bundle.Sessions[0].Title
		if strings.TrimSpace(title) == "" {
			title = T("未命名对话")
		}
		return "DeepMac-" + safeExportName(title) + "-" + stamp
	}
	noun := strings.Join(strings.Fields(T("对话导出")), "-")
	return fmt.Sprintf("DeepMac-%s-%d-%s", noun, len(bundle.Sessions), stamp)
}

// htmlToPDF renders an HTML document to PDF through a short-lived hidden
// WebView (destroyed as soon as the PDF bytes are ready). It refuses to run
// if the window is gone.
func (a *App) htmlToPDF(doc string) ([]byte, error) {
	win := a.win
	if win == nil || win.IsDestroyed() {
		return nil, errors.New(T("窗口不可用"))
	}
	// Keep at most one temporary page: drop an open HTML preview first so the
	// app stays within its two-WebView budget (bridge + export page).
	mygo.RunOnMain(func() { a.closeHTMLPreviewPanel() })
	var web *mygo.WebView
	var createErr error
	mygo.RunOnMain(func() {
		web, createErr = win.NewWebView(mygo.WebViewOptions{
			BackgroundColor: "#ffffff",
			Page: mygo.PageOptions{
				Session:   mygo.NewEphemeralSession(),
				Untrusted: true,
				NoBridge:  true,
			},
		})
		if createErr == nil && web != nil {
			web.Page().LoadHTML(doc, "about:blank")
		}
	})
	if createErr != nil || web == nil {
		if createErr == nil {
			createErr = errors.New("webview unavailable")
		}
		return nil, createErr
	}
	defer func() {
		mygo.RunOnMain(func() {
			if web != nil && !web.IsDestroyed() {
				web.Destroy()
			}
		})
	}()
	deadline := time.Now().Add(14 * time.Second)
	var ready atomic.Bool
	for time.Now().Before(deadline) {
		time.Sleep(70 * time.Millisecond)
		if res, err := web.Page().Eval(`document.getElementById('dm-export-ready') ? document.fonts.status : ''`); err == nil {
			if s, ok := res.(string); ok && s != "" {
				ready.Store(true)
				break
			}
		}
	}
	if !ready.Load() {
		return nil, errors.New(T("生成 PDF 超时，请稍后重试"))
	}
	time.Sleep(180 * time.Millisecond)
	pdf, err := web.Page().PrintToPDF(mygo.PDFOptions{
		PageSize:   mygo.PageA4,
		Margins:    &mygo.Margins{},
		Background: true,
	})
	if err != nil {
		return nil, err
	}
	if len(pdf) == 0 {
		return nil, errors.New(T("生成的 PDF 为空"))
	}
	return pdf, nil
}

func (a *App) openExportForSelection() {
	ids := []string{}
	snap := a.svc.Snapshot()
	if a.selectMode {
		for _, s := range snap.Sessions {
			if !s.Draft && a.selectIDs[s.ID] {
				ids = append(ids, s.ID)
			}
		}
	} else if snap.CurrentID != "" {
		ids = []string{snap.CurrentID}
	}
	if len(ids) == 0 {
		a.showToast(T("请先打开或选择一个对话"))
		return
	}
	a.openExportSheet(ids)
}

func (a *App) openExportSheet(ids []string) {
	if a.settingsOpen {
		a.closeSettings()
	}
	a.closeSearchPanel()
	a.closeUsage()
	a.closeFind()
	a.closeShortcutOverview()
	seen := map[string]bool{}
	var uniq []string
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	if len(uniq) == 0 {
		return
	}
	a.batchExportOpen = true
	a.batchExportIDs = uniq
	a.batchExportBusy = false
	a.batchExportFormat = ""
	a.batchExportErr = ""
	a.batchExportPath = ""
	a.batchExportStatus = ""
	a.batchExportScroll = ui.ScrollState{}
	a.redraw()
}

func (a *App) closeExportSheet() {
	if a.batchExportBusy {
		return
	}
	a.batchExportOpen = false
	a.batchExportIDs = nil
	a.batchExportErr = ""
	a.batchExportPath = ""
	a.batchExportFormat = ""
	a.batchExportStatus = ""
	a.redraw()
}

func (a *App) startExport(format string) {
	if a.batchExportBusy || len(a.batchExportIDs) == 0 {
		return
	}
	ids := append([]string(nil), a.batchExportIDs...)
	a.batchExportBusy = true
	a.batchExportFormat = format
	a.batchExportErr = ""
	a.batchExportPath = ""
	a.batchExportStatus = T("正在整理对话内容…")
	a.redraw()
	go func() {
		path, err := a.doExport(ids, format)
		w := a.win
		if w == nil || w.IsDestroyed() {
			return
		}
		w.Update(func() {
			a.batchExportBusy = false
			if err != nil {
				a.batchExportErr = err.Error()
				a.batchExportStatus = ""
				a.redraw()
				return
			}
			a.batchExportPath = path
			a.batchExportStatus = ""
			a.exitSelectMode()
			a.showToast(T("导出完成") + " · " + filepath.Base(path))
			a.redraw()
		})
	}()
}

func (a *App) doExport(ids []string, format string) (string, error) {
	bundle := a.buildExportBundle(ids)
	if len(bundle.Sessions) == 0 {
		return "", errors.New(T("没有可导出的对话内容"))
	}
	dir := defaultExportDir()
	base := exportFileBase(bundle)
	var data []byte
	var ext string
	switch format {
	case "md":
		ext = ".md"
		data = []byte(buildMarkdownDocument(bundle))
	case "json":
		ext = ".json"
		j, err := json.MarshalIndent(bundle, "", "  ")
		if err != nil {
			return "", err
		}
		data = append(j, '\n')
	case "pdf":
		ext = ".pdf"
		doc := buildExportHTML(bundle, false)
		pdf, err := a.htmlToPDF(doc)
		if err != nil {
			return "", err
		}
		data = pdf
	default:
		return "", errors.New("unknown export format")
	}
	path := uniqueExportPath(dir, base+ext)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func exportFormatMeta(format string) (title, desc, ext string, icon *ui.SVG) {
	switch format {
	case "md":
		return "Markdown", T("直接导出排版清晰的 Markdown 文件，可直接用任意编辑器打开"), ".md", iconPage
	case "json":
		return "JSON", T("完整结构化数据，包含角色、时间与思考内容，方便备份与二次处理"), ".json", iconCode
	default:
		return "PDF", T("带封面与目录的 A4 排版文档，适合直接阅读、打印与分享"), ".pdf", iconDownload
	}
}

// exportSheetOverlay is the format picker shown from multi-select's 导出 button
// (or ⌘⇧E for the current conversation).
func (a *App) exportSheetOverlay(c *ui.Context, p palette, snap service.Snapshot) {
	if !a.batchExportOpen {
		return
	}
	closeSheet := func() {
		if !a.batchExportBusy {
			a.closeExportSheet()
		}
	}
	layer := ui.Box(c).Key("export-layer").Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Modal().Center().Material(glass.Blur{Radius: 26}).
		Background(ui.RGBA(0, 0, 0, p.scrimA)).OnClick(closeSheet)
	layer.Children(func() {
		card := ui.Column(c).Key("export-card").Width(556).MaxWidthPercent(92).
			Background(p.surface).Border(1, p.borderStrong).Radius(24).
			Shadow(0, 26, 68, 0, shadowColor(p, 0.45)).Clip()
		card.OnClick(func() {})
		card.Children(func() {
			// Header.
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(12).Padding(22, 24, 15, 24).Children(func() {
				tile := ui.Box(c).Size(36, 36).Radius(11).Center().Background(p.accent.Alpha(0.13)).Shrink(0)
				tile.Children(func() { ui.Icon(c, iconDownload).Size(17, 17).TextColor(p.accent) })
				ui.Column(c).Grow(1).Gap(3).Clip().Children(func() {
					ui.Text(c, T("导出对话")).FontSize(18).FontWeight(680).LetterSpacing(-0.25).TextColor(p.text)
					summary := fmt.Sprintf(T("已选择 %d 个对话，选择导出格式"), len(a.batchExportIDs))
					if len(a.batchExportIDs) == 1 {
						for _, s := range snap.Sessions {
							if s.ID == a.batchExportIDs[0] {
								summary = fmt.Sprintf(T("将导出「%s」，选择导出格式"), chatTitleDisplay(s.DisplayTitle()))
								break
							}
						}
					}
					ui.Text(c, summary).FontSize(12).LineHeight(1.45).TextColor(p.muted).MaxLines(1)
				})
				if !a.batchExportBusy {
					iconButton(c, p, iconX, 28, T("关闭导出"), closeSheet)
				}
			})
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			ui.Column(c).Key("export-body").FillWidth().Padding(16, 22, 20, 24).Gap(10).Children(func() {
				if a.batchExportPath != "" {
					a.exportDoneView(c, p)
					return
				}
				if a.batchExportBusy {
					ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(26, 12, 22, 12).Children(func() {
						spinner(c, p, 22)
						title, _, _, _ := exportFormatMeta(a.batchExportFormat)
						ui.Text(c, fmt.Sprintf(T("正在导出 %s…"), title)).FontSize(13.5).FontWeight(600).TextColor(p.text)
						ui.Text(c, a.batchExportStatus).FontSize(11.5).TextColor(p.muted)
						ui.Text(c, T("PDF 需要排版与渲染，文件较大时请稍候")).FontSize(10.5).TextColor(p.faint)
					})
					return
				}
				if a.batchExportErr != "" {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Padding(8, 10, 8, 10).Radius(10).
						Background(p.danger.Alpha(0.08)).Children(func() {
						ui.Icon(c, iconAlert).Size(13, 13).TextColor(p.danger).Shrink(0)
						ui.Text(c, a.batchExportErr).FontSize(11.5).LineHeight(1.4).TextColor(p.danger).Grow(1)
					})
				}
				for _, f := range []string{"md", "json", "pdf"} {
					f := f
					title, desc, ext, icon := exportFormatMeta(f)
					row := ui.Row(c).Key("export-opt:"+f).FillWidth().AlignItems(ui.Center).Gap(13).
						Padding(12, 13, 12, 13).Radius(14).Background(p.sidebarSolid).
						Border(1, p.hairline).Cursor(ui.CursorPointer).
						Label(T("导出为") + " " + title).OnClick(func() { a.startExport(f) })
					if row.Hovered() {
						row.Background(row.AnimateColor("exp-opt-bg", p.surfaceHov, motionHover)).
							BorderColor(row.AnimateColor("exp-opt-bd", p.accent.Alpha(0.45), motionHover))
					}
					row.Children(func() {
						it := ui.Box(c).Size(36, 36).Radius(11).Center().Background(p.accent.Alpha(0.10)).Shrink(0)
						it.Children(func() { ui.Icon(c, icon).Size(17, 17).TextColor(p.accent) })
						ui.Column(c).Grow(1).Gap(3).Clip().Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
								ui.Text(c, title).FontSize(13.5).FontWeight(650).TextColor(p.text)
								ui.Text(c, ext).FontSize(10).FontWeight(600).TextColor(p.accent).
									Background(p.accent.Alpha(0.10)).Padding(1, 6).Radius(6)
							})
							ui.Text(c, desc).FontSize(11).LineHeight(1.42).TextColor(p.muted).MaxLines(2)
						})
						chev := ui.Box(c).Size(26, 26).Radius(13).Center().Background(p.accent.Alpha(0.10)).Shrink(0)
						chev.Children(func() { ui.Icon(c, iconChevron).Size(11, 11).TextColor(p.accent) })
					})
				}
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Padding(2, 2, 0, 2).Children(func() {
					ui.Icon(c, iconInfo).Size(11, 11).TextColor(p.faint).Shrink(0)
					ui.Text(c, T("文件名包含对话名称与导出时间，保存到「下载」文件夹后自动定位")).FontSize(10.5).TextColor(p.faint)
				})
			})
		})
	})
}

func (a *App) exportDoneView(c *ui.Context, p palette) {
	ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(10, 6, 6, 6).Children(func() {
		tile := ui.Box(c).Size(46, 46).Radius(23).Background(p.ok.Alpha(0.14)).Center()
		tile.Children(func() { ui.Icon(c, iconCheck).Size(20, 20).TextColor(p.ok) })
		ui.Text(c, T("导出完成")).FontSize(15).FontWeight(660).TextColor(p.text)
		ui.Text(c, filepath.Base(a.batchExportPath)).FontSize(12.5).FontWeight(560).TextColor(p.accent).MaxLines(1)
		ui.Text(c, filepath.Dir(a.batchExportPath)).FontSize(10.5).TextColor(p.faint).MaxLines(1)
		ui.Box(c).Height(4)
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			softButton(c, p, T("在访达中显示"), false, func() {
				mygo.Shell.ShowItemInFolder(a.batchExportPath)
			})
			softButton(c, p, T("打开文件"), false, func() {
				_ = mygo.Shell.OpenPath(a.batchExportPath)
			})
			softButton(c, p, T("完成"), true, func() { a.closeExportSheet() })
		})
	})
}
