package appui

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

var reFoundPages = regexp.MustCompile(`(?i)^found\s+(\d+)\s+web\s+pages?`)

// hasTraceFragment reports whether f contributes to the visible thinking
// process (reasoning text or a web-tool step).
func hasTraceFragment(f model.Fragment) bool {
	if f.Type == model.FragThink {
		return true
	}
	if f.IsTool() {
		return true
	}
	return false
}

// hasTrace reports whether the assistant message has any thinking / tool
// fragments to draw above the final answer.
func hasTrace(m model.Message) bool {
	for _, f := range m.Fragments {
		if hasTraceFragment(f) {
			return true
		}
	}
	return false
}

// traceSeconds sums the server-reported thinking time across THINK fragments.
func traceSeconds(frags []model.Fragment) float64 {
	total := 0.0
	for _, f := range frags {
		if f.Type == model.FragThink && f.ElapsedSecs > 0 {
			total += f.ElapsedSecs
		}
	}
	return total
}

// searchLabel produces the Chinese summary for a TOOL_SEARCH fragment:
// the server's localized content when present, otherwise a count of results.
func searchLabel(f model.Fragment) string {
	c := strings.TrimSpace(f.Content)
	if c != "" {
		if m := reFoundPages.FindStringSubmatch(c); len(m) == 2 {
			return T("搜索到 ") + m[1] + T(" 个网页")
		}
		return c
	}
	if n := len(f.Results); n > 0 {
		return fmt.Sprintf(T("搜索到 %d 个网页"), n)
	}
	if strings.EqualFold(f.Status, "WIP") {
		return T("正在搜索…")
	}
	return T("已搜索网页")
}

func openPagesLabel(n int, wip bool) string {
	if wip && n == 0 {
		return T("正在浏览页面…")
	}
	return fmt.Sprintf(T("浏览 %d 个页面"), n)
}

// siteMonogram returns a single-character badge for a search result's site.
func siteMonogram(r model.SearchResult) string {
	name := strings.TrimSpace(r.SiteName)
	if name == "" {
		if u, err := url.Parse(r.URL); err == nil && u.Host != "" {
			name = strings.TrimPrefix(u.Hostname(), "www.")
		}
	}
	for _, rn := range name {
		if unicode.IsLetter(rn) || unicode.IsDigit(rn) {
			return strings.ToUpper(string(rn))
		}
	}
	return T("网")
}

// safeExternalURL accepts only http(s) links from search results.
func safeExternalURL(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return ""
	}
	return u.String()
}

// renderTrace draws the collapsible thinking process: server-reported
// reasoning paragraphs interleaved with web-tool steps (searched pages with
// site badges, opened pages with clickable titles). Chevron rotation and body
// collapse both animate over 280 ms.
// thinkTail returns the last maxRunes of s snapped forward to a paragraph
// break when possible. It walks from the end, so its cost is bounded by the
// window size regardless of how much reasoning has accumulated.
func thinkTail(s string, maxRunes int) (string, bool) {
	count := 0
	i := len(s)
	for i > 0 && count < maxRunes {
		_, size := utf8.DecodeLastRuneInString(s[:i])
		i -= size
		count++
	}
	if i == 0 {
		return s, false
	}
	cut := i
	if nl := strings.IndexByte(s[cut:], '\n'); nl >= 0 && nl < 400 {
		cut += nl + 1
	}
	return s[cut:], true
}

// renderTrace draws the reasoning trace. surface ("main" or "mini") keeps
// each window's thinking frontier independent, so the mini reader never
// advances or replays the main window's queue.
func (a *App) renderTrace(c *ui.Context, p palette, snap service.Snapshot, m model.Message, live, hasAnswer bool, rowKey int, surface string) {
	frags := m.Fragments
	id := m.ID
	seconds := traceSeconds(frags)
	liveThinking := live && !hasAnswer
	open, ok := a.thinkOpen[id]
	if !ok {
		// Keep the reasoning trace expanded by default, including after
		// the answer finishes: auto-folding while the user is reading moves
		// the transcript and made answers visibly jump. Collapsing on
		// completion is opt-in through Settings.AutoCollapseThink.
		open = true
		if a.svc != nil && a.svc.Settings().AutoCollapseThink && !live {
			open = false
		}
	}
	label := T("已思考")
	if liveThinking && seconds == 0 {
		label = T("思考过程")
	} else if seconds > 0 {
		sec := int(math.Round(seconds))
		if sec < 1 {
			sec = 1
		}
		label = fmt.Sprintf(T("已思考（用时 %d 秒）"), sec)
	}

	ls := float32(a.svc.Settings().LetterSpacing)
	ui.Column(c).Gap(7).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			hdr := ui.Row(c).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Label(T("思考过程：") + label).OnClick(func() {
				a.thinkOpen[id] = !open
				a.redraw()
			})
			hdr.Children(func() {
				appIcon(c, iconSpark, 14, p.muted)
				ui.Text(c, label).FontSize(12.5).FontWeight(560).TextColor(p.muted)
				if liveThinking {
					staticDot(c, 4, p.muted)
				}
				chev := appIcon(c, iconChevron, 12, p.faint)
				rotTarget := float32(0)
				if open {
					rotTarget = 90
				}
				rot := chev.AnimateTo("rot", rotTarget, motionThink)
				chev.Rotate(rot)
			})
			ui.Spacer(c)
			copied := a.copiedID == m.ID && m.ID != ""
			a.actionButton(c, p, actionOpts{
				key: fmt.Sprintf("acopy-%d", rowKey), icon: pickIcon(copied, iconCheck, iconCopy),
				active: copied, tip: pickText(copied, T("已复制"), T("复制回答")),
				onClick: func() { a.copyMessage(m) },
			})
		})

		// Manual collapse: the wrapper always stays mounted so closing never
		// relies on transition ghost copies (which could overlap the answer
		// with stale markdown). Height eases from the measured natural height
		// to zero and the body is clipped, keeping the transition smooth and
		// completely free of overlap.
		body := ui.Column(c).Key("think-body-" + id).FillWidth().Clip()
		target := float32(0)
		if open {
			target = 1
		}
		t := body.AnimateTo("open", target, motionThink)
		if t <= 0.002 && !open {
			body.Height(0)
			return
		}
		naturalH := a.thinkH[id]
		collapsing := t < 0.999
		if collapsing && naturalH > 0 {
			body.Height(naturalH * t)
			body.Opacity(0.2 + 0.8*t).IgnoreInput(true)
		}
		body.Children(func() {
			inner := ui.Column(c).FillWidth().Children(func() {
				// Each reasoning paragraph / tool step gets its own rail segment:
				// a subtle dot aligned with the first line and a vertical guide
				// that breaks between blocks, so the trace reads as a sequence
				// of steps instead of one heavy continuous border.
				railBlock := func(key string, hot bool, mark string, content func()) {
					row := ui.Row(c).Key("trace-row:" + key).FillWidth().AlignItems(ui.Start)
					row.Draw(func(pt *ui.Painter, r ui.Rect) {
						cx := r.X + 7
						dotY := r.Y + 10
						lineCol := p.borderStrong
						dotCol := p.muted
						if hot {
							dotCol = p.accent
						}
						lineTop := dotY
						if mark != "" {
							// Search and opened-page steps use their own icon in
							// the rail, replacing the dot; the guide starts just
							// below the icon so it never strikes through it.
							lineTop = dotY + 8
						}
						if h := r.Y + r.H - lineTop; h > 1 && r.H > 20 {
							pt.Fill(ui.Rect{X: cx - 0.75, Y: lineTop, W: 1.5, H: h}, lineCol, 0.75)
						}
						if mark == "" {
							pt.Fill(ui.Rect{X: cx - 2.25, Y: dotY - 2.25, W: 4.5, H: 4.5}, dotCol, 2.25)
						}
					})
					row.Children(func() {
						if mark != "" {
							ic := iconSearch
							if mark == "page" {
								ic = iconPage
							}
							mc := p.muted
							if hot {
								mc = p.accent
							}
							appIcon(c, ic, 14, mc).Absolute().Left(0).Top(3).IgnoreInput(true)
						}
						ui.Column(c).FillWidth().Padding(0, 0, 0, 16).Children(content)
					})
				}
				ui.Column(c).Padding(1, 0, 2, 0).Gap(7).Children(func() {
					if label, working := a.memoryTraceLabel(snap, m, live); label != "" {
						memLabel, memWorking := label, working
						railBlock("mem:"+id, memWorking, "", func() {
							row := ui.Row(c).Key("mem-act:" + id).AlignItems(ui.Center).Gap(6).IgnoreInput(true)
							a.revealLine(c, row, "mem:"+surface+":"+id+":"+memLabel, live || memWorking || recentStreamEnd(snap, m))
							row.Children(func() {
								if memWorking {
									staticDot(c, 4, p.accent)
								}
								ui.Text(c, memLabel).FontSize(12).FontWeight(520).TextColor(p.muted)
							})
						})
					}
					for i := 0; i < len(frags); i++ {
						f := frags[i]
						switch {
						case f.Type == model.FragThink:
							if strings.TrimSpace(f.Content) == "" {
								continue
							}
							content := f.Content
							// Very long reasoning traces are capped to the
							// latest window while they stream (and until the
							// user asks for all of it). Trimming only once
							// the text runs well past the window keeps the
							// prefix stable between chunks: changing the
							// start of the source every frame forced a full
							// re-parse and made the transcript jump upward
							// while thinking streamed.
							const thinkWindowRunes = 4000
							const thinkTrimAtRunes = 10000
							truncated := false
							if !a.thinkAll[m.ID] && utf8.RuneCountInString(content) > thinkTrimAtRunes {
								content, truncated = thinkTail(content, thinkWindowRunes)
							}
							content = normalizeThinkMarkdown(content)
							fi, mdContent, mdTruncated := i, content, truncated
							railBlock(fmt.Sprintf("think-%s-%d", id, fi), false, "", func() {
								if mdTruncated {
									more := ui.Row(c).Key(fmt.Sprintf("think-more-%s-%d", id, fi)).
										Cursor(ui.CursorPointer).Gap(5).AlignItems(ui.Center).
										Label(T("展开全部思考")).OnClick(func() {
										a.thinkAll[m.ID] = true
										a.redraw()
									})
									more.Children(func() {
										ui.Text(c, T("… 前面还有更早的思考")).
											FontSize(12).TextColor(p.faint)
										ui.Text(c, T("展开全部")).FontSize(12).TextColor(p.accent)
									})
								}
								// Markdown view renders reasoning incrementally
								// (cached paragraphs) and gives code blocks in
								// thinking the same card + copy/run actions.
								a.mdRefMsg = m
								a.mdCtx = c
								a.mdThink.Reveal = outputReveal(snap.Settings)
								thinkGen := fmt.Sprintf("%s|%s|%s|%d", surface, snap.CurrentID, id, snap.StreamStartedAt.UnixNano())
								thinkKey := fmt.Sprintf("%s|%d", thinkGen, fi)
								var thinkRS *markdown.RevealState
								if live && outputAnimEnabled(snap.Settings) {
									thinkRS = a.thinkRevealFor(thinkGen, fi, mdContent)
								} else {
									a.thinkRevealDrop(thinkKey)
								}
								a.mdThink.RevealState = thinkRS
								// Live reasoning must render through Stream: View is
								// the non-streaming path, whose reveal step settles
								// everything crisp and reports Revealed at once, so
								// the frontier was dropped and recreated fully shown
								// every chunk and thinking never blurred.
								var md ui.Element
								if live {
									md = markdown.Stream(c, mdContent, &a.mdThink)
								} else {
									md = markdown.View(c, mdContent, &a.mdThink)
								}
								a.mdThink.RevealState = nil
								md.Key(fmt.Sprintf("think-md-%s-%d", id, fi))
								if ls != 0 {
									md.LetterSpacing(ls)
								}
							})
						case f.Type == "TOOL_OPEN":
							// Consecutive opened pages form one step.
							j := i
							var pages []model.SearchResult
							wip := false
							for j < len(frags) && frags[j].Type == "TOOL_OPEN" {
								if strings.EqualFold(frags[j].Status, "WIP") {
									wip = true
								}
								if frags[j].Result != nil && strings.TrimSpace(frags[j].Result.Title) != "" {
									pages = append(pages, *frags[j].Result)
								} else if frags[j].Content != "" {
									pages = append(pages, model.SearchResult{Title: frags[j].Content})
								}
								j++
							}
							fi, count, pagesCopy, wipFlag := i, j-i, pages, wip && len(pages) == 0
							railBlock(fmt.Sprintf("open-%s-%d", id, fi), false, "page", func() {
								a.renderOpenPages(c, p, m, fi, count, pagesCopy, wipFlag, live, surface)
							})
							i = j - 1
						case f.IsTool():
							ff, fi := f, i
							railBlock(fmt.Sprintf("tool-%s-%d", id, i), live && strings.EqualFold(ff.Status, "WIP"), "search", func() {
								a.renderSearchStep(c, p, m, fi, ff, live, surface)
							})
						}
					}
				})
			})
			if collapsing && naturalH > 0 {
				inner.Height(naturalH)
			} else if b := inner.Bounds(); b.H > 0 && !collapsing {
				a.thinkH[id] = b.H
			}
		})
	})
}

// renderSearchStep draws one search step row: magnifier, localized label and
// up to six site icons (with a +N chip for the rest). The whole row is
// clickable and opens the search results panel on the right. A live step
// blurs in once as a single line; history renders crisp.
func (a *App) renderSearchStep(c *ui.Context, p palette, m model.Message, fi int, f model.Fragment, live bool, surface string) {
	label := searchLabel(f)
	wip := strings.EqualFold(f.Status, "WIP") && len(f.Results) == 0
	row := ui.Row(c).Gap(7).AlignItems(ui.Center).Padding(2, 0).Radius(8)
	a.revealLine(c, row, fmt.Sprintf("search:%s:%s:%d:%s:%d", surface, m.ID, fi, f.Status, len(f.Results)), live)
	if len(f.Results) > 0 {
		items := append([]model.SearchResult(nil), f.Results...)
		row.Cursor(ui.CursorPointer).Label(label + T("，点击查看搜索结果")).
			OnClick(func() { a.openFragSearchPanel(m, items) })
		row.Background(row.AnimateColor("srch-bg", pick(hoveredRow(row), p.surfaceHov, ui.Transparent), motionHover))
	}
	row.Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.muted).MaxLines(1)
		if wip {
			staticDot(c, 4, p.muted)
			return
		}
		// Distinct sites, in result order.
		seen := map[string]bool{}
		var sites []model.SearchResult
		for _, r := range f.Results {
			key := r.SiteName
			if key == "" {
				key = r.SiteIcon
			}
			if key == "" {
				key = r.Host()
			}
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			sites = append(sites, r)
			if len(sites) >= 6 {
				break
			}
		}
		for _, r := range sites {
			siteIcon(c, p, r, 16)
		}
		if rest := len(f.Results) - len(sites); rest > 0 {
			ui.Text(c, fmt.Sprintf("+%d", rest)).FontSize(11).TextColor(p.faint)
		}
	})
}

// hoveredRow guards hover reads on rows built inline.
func hoveredRow(row ui.Element) bool { return row.Hovered() }

// renderOpenPages draws one "opened N pages" step and its clickable titles.
// The header and each title blur in as successive lines while live.
func (a *App) renderOpenPages(c *ui.Context, p palette, m model.Message, fi, n int, pages []model.SearchResult, wip, live bool, surface string) {
	ui.Column(c).Gap(5).Children(func() {
		hdr := ui.Row(c).Gap(7).AlignItems(ui.Center).Padding(2, 0).Radius(8)
		a.revealLine(c, hdr, fmt.Sprintf("open:%s:%s:%d:%d:%v", surface, m.ID, fi, n, wip), live)
		if len(pages) > 0 {
			items := append([]model.SearchResult(nil), pages...)
			hdr.Cursor(ui.CursorPointer).Label(T("浏览的页面，点击查看搜索结果")).
				OnClick(func() { a.openFragSearchPanel(m, items) })
			hdr.Background(hdr.AnimateColor("op-bg", pick(hoveredRow(hdr), p.surfaceHov, ui.Transparent), motionHover))
		}
		hdr.Children(func() {
			ui.Text(c, openPagesLabel(n, wip)).FontSize(12.5).FontWeight(500).TextColor(p.muted)
			if wip {
				staticDot(c, 4, p.muted)
			}
		})
		if len(pages) == 0 {
			return
		}
		ui.Column(c).Gap(3).Children(func() {
			for pi, r := range pages {
				r := r
				link := safeExternalURL(r.URL)
				row := ui.Row(c).AlignItems(ui.Center).Gap(4).Clip()
				a.revealLineDelayed(c, row, fmt.Sprintf("open-title:%s:%s:%d:%d:%s", surface, m.ID, fi, pi, r.URL), time.Duration(pi)*70*time.Millisecond, live)
				if link != "" {
					row.Cursor(ui.CursorPointer).Label(T("打开：") + r.Title).OnClick(func() {
						c.OpenURL(link)
					})
				}
				hovered := link != "" && row.Hovered()
				row.Children(func() {
					col := p.muted
					if hovered {
						col = p.text
					}
					title := ui.Text(c, r.Title).FontSize(12).LineHeight(1.45).
						MaxLines(1).Grow(1)
					if link != "" {
						tc := title.AnimateColor("link-fg", col, motionHover)
						title.TextColor(tc)
					} else {
						title.TextColor(col)
					}
					if link != "" {
						appIcon(c, iconArrowUR, 10, p.faint)
					}
				})
			}
		})
	})
}
