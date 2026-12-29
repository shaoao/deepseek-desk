package appui

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"deepmac/internal/model"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const refDestPrefix = "deepmac-ref:"

var (
	reRefMarker  = regexp.MustCompile(`\[reference:(\d+)\]`)
	reCiteMarker = regexp.MustCompile(`\[citation:(\d+)\]`)
)

// refDestFor encodes a citation link destination for message msgID and
// zero-based reference index n. Binding the message into the destination
// keeps hover previews and clicks correct even when several answers with
// citations are on screen at once.
func refDestFor(msgID string, n int) string {
	tok := base64.RawURLEncoding.EncodeToString([]byte(msgID))
	return refDestPrefix + tok + "." + strconv.Itoa(n)
}

// parseRefDest decodes a synthetic citation destination into its message ID
// and zero-based reference index. The separator is "." because "|" is a
// Markdown table column delimiter: a pipe inside the link destination split
// the cell and leaked the raw "deepmac-ref:" text into tables. A legacy "|"
// form is still accepted for older in-memory sources.
func parseRefDest(dest string) (msgID string, n int, ok bool) {
	if !strings.HasPrefix(dest, refDestPrefix) {
		return "", 0, false
	}
	rest := strings.TrimPrefix(dest, refDestPrefix)
	sep := strings.LastIndexByte(rest, '.')
	if sep < 0 {
		sep = strings.LastIndexByte(rest, '|')
	}
	if sep < 0 {
		return "", 0, false
	}
	v, err := strconv.Atoi(rest[sep+1:])
	if err != nil || v < 0 {
		return "", 0, false
	}
	if b, err := base64.RawURLEncoding.DecodeString(rest[:sep]); err == nil {
		msgID = string(b)
	}
	return msgID, v, true
}

// hasCiteMarker reports whether src contains either the legacy [reference:N]
// marker or DeepSeek's newer [citation:N] marker.
func hasCiteMarker(s string) bool {
	return strings.Contains(s, "[reference:") || strings.Contains(s, "[citation:")
}

// rewriteCiteMarkers turns [reference:N] (zero-based references slot) and
// [citation:N] (one-based cite_index) into synthetic in-page citation links.
func rewriteCiteMarkers(msgID, src string) string {
	if !hasCiteMarker(src) {
		return src
	}
	src = reRefMarker.ReplaceAllStringFunc(src, func(m string) string {
		sub := reRefMarker.FindStringSubmatch(m)
		if len(sub) != 2 {
			return m
		}
		n, err := strconv.Atoi(sub[1])
		if err != nil || n < 0 {
			return m
		}
		return "[​](" + refDestFor(msgID, n) + ")"
	})
	if strings.Contains(src, "[citation:") {
		src = reCiteMarker.ReplaceAllStringFunc(src, func(m string) string {
			sub := reCiteMarker.FindStringSubmatch(m)
			if len(sub) != 2 {
				return m
			}
			n, err := strconv.Atoi(sub[1])
			if err != nil || n <= 0 {
				return m
			}
			return "[​](" + refDestFor(msgID, n-1) + ")"
		})
	}
	return src
}

// mdSrcEntry caches the citation-rewritten markdown source for one message so
// streaming only transforms the newly appended suffix instead of rescanning
// the whole answer every frame.
type mdSrcEntry struct {
	in  string
	out string
}

// refMarkdownSource rewrites DeepSeek's internal [reference:N] markers into
// real Markdown links whose leading icon the renderer draws as a citation
// chip; hovering the link shows the source card and clicking it opens the
// search results panel.
func refMarkdownSource(msgID, src string) string {
	return rewriteCiteMarkers(msgID, src)
}

// refSource is the incremental, per-message version of refMarkdownSource.
func (a *App) refSource(msgID, src string) string {
	if a.mdSrcCache == nil {
		a.mdSrcCache = map[string]mdSrcEntry{}
	}
	if e, ok := a.mdSrcCache[msgID]; ok {
		if e.in == src {
			return e.out
		}
		if len(src) > len(e.in) && strings.HasPrefix(src, e.in) {
			suffix := src[len(e.in):]
			out := e.out
			if hasCiteMarker(suffix) {
				out += rewriteCiteMarkers(msgID, suffix)
			} else {
				out += suffix
			}
			a.mdSrcCache[msgID] = mdSrcEntry{in: src, out: out}
			return out
		}
	}
	out := refMarkdownSource(msgID, src)
	if len(a.mdSrcCache) > 80 {
		a.mdSrcCache = map[string]mdSrcEntry{}
	}
	a.mdSrcCache[msgID] = mdSrcEntry{in: src, out: out}
	return out
}

// hasVisibleText reports whether src has any content other than whitespace
// and [reference:N] markers, without allocating a stripped copy.
func hasVisibleText(src string) bool {
	markers := [...]string{"[reference:", "[citation:"}
	for i := 0; i < len(src); {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if c == '[' {
			skipped := false
			for _, marker := range markers {
				if !strings.HasPrefix(src[i:], marker) {
					continue
				}
				j := i + len(marker)
				startDigits := j
				for j < len(src) && src[j] >= '0' && src[j] <= '9' {
					j++
				}
				if j > startDigits && j < len(src) && src[j] == ']' {
					i = j + 1
					skipped = true
					break
				}
			}
			if skipped {
				continue
			}
		}
		return true
	}
	return false
}

// trimPartialRef hides a half-streamed citation marker at the end of text
// (e.g. "[refer" or "[reference:1") so raw syntax never flashes.
func trimPartialRef(src string) string {
	// A partial marker is at most "[reference:" + 6 digits, so only the tail
	// needs scanning; avoids an O(n) backward scan on long answers.
	const tail = 24
	start := len(src) - tail
	if start < 0 {
		start = 0
	}
	i := strings.LastIndexByte(src[start:], '[')
	if i < 0 {
		return src
	}
	i += start
	suf := src[i+1:]
	for _, word := range []string{"reference:", "citation:"} {
		if len(suf) > len(word)+6 {
			continue
		}
		if strings.HasPrefix(word, suf) {
			return src[:i]
		}
		if strings.HasPrefix(suf, word) {
			rest := suf[len(word):]
			ok := true
			for _, c := range rest {
				if c < '0' || c > '9' {
					ok = false
					break
				}
			}
			if ok {
				return src[:i]
			}
		}
	}
	return src
}

// allSearchResults returns the unique web results of a message in fragment
// order (TOOL_SEARCH results, then opened pages).
func allSearchResults(m model.Message) []model.SearchResult {
	var out []model.SearchResult
	seen := map[string]bool{}
	add := func(r model.SearchResult) {
		key := r.URL
		if key == "" {
			key = r.Title
		}
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, r)
	}
	for _, f := range m.Fragments {
		for _, r := range f.Results {
			add(r)
		}
		if f.Result != nil && (f.Result.URL != "" || f.Result.Title != "") {
			add(*f.Result)
		}
	}
	return out
}

// resultForRef resolves one references[] entry against the message's tool
// fragments: the fragment whose id matches carries the SearchResult (or its
// results list); ref.urls narrows to the exact URL.
func resultForRef(m model.Message, ref model.FragmentRef) (model.SearchResult, bool) {
	var cands []model.SearchResult
	if ref.ID != "" {
		for _, f := range m.Fragments {
			if f.ID != ref.ID {
				continue
			}
			if f.Result != nil && (f.Result.URL != "" || f.Result.Title != "") {
				cands = append(cands, *f.Result)
			}
			cands = append(cands, f.Results...)
		}
	}
	// Fall back to any result matching the reference URLs.
	if len(cands) == 0 && len(ref.URLs) > 0 {
		cands = allSearchResults(m)
	}
	for _, u := range ref.URLs {
		for _, r := range cands {
			if r.URL == u {
				return r, true
			}
		}
	}
	if len(cands) > 0 {
		return cands[0], true
	}
	if len(ref.URLs) > 0 {
		return model.SearchResult{URL: ref.URLs[0]}, true
	}
	return model.SearchResult{}, false
}

// resolveRef maps [reference:N] to its web result.
func resolveRef(m model.Message, n int) (model.SearchResult, bool) {
	// Prefer a RESPONSE fragment whose references array covers N.
	for _, f := range m.Fragments {
		if f.Type != model.FragResponse && f.Type != model.FragTemplate {
			continue
		}
		if n >= 0 && n < len(f.References) {
			if r, ok := resultForRef(m, f.References[n]); ok {
				return r, true
			}
		}
	}
	// Newer responses omit references[] and mark results with a one-based
	// cite_index that matches [citation:N] directly.
	want := n + 1
	foundCite := false
	for _, r := range allSearchResults(m) {
		if r.CiteIndex == nil || *r.CiteIndex <= 0 {
			continue
		}
		foundCite = true
		if *r.CiteIndex == want {
			return r, true
		}
	}
	if foundCite {
		return model.SearchResult{}, false
	}
	// Fallback for older payloads without references: flat result order.
	all := allSearchResults(m)
	if n >= 0 && n < len(all) {
		return all[n], true
	}
	return model.SearchResult{}, false
}

// referenceOrderMap numbers web results the way the official DeepSeek page
// does: every unique URL from TOOL_SEARCH results followed by each TOOL_OPEN
// page, counted in fragment order from 1. The citation marker's own N is a
// references[] slot index, not the number shown to the reader: a marker
// [reference:0] can point at the 10th collected source, so the badge must use
// the URL's position in this map.
func referenceOrderMap(m model.Message) map[string]int {
	out := map[string]int{}
	next := 1
	add := func(u string) {
		if u == "" {
			return
		}
		if _, exists := out[u]; exists {
			return
		}
		out[u] = next
		next++
	}
	addResult := func(r model.SearchResult) {
		if r.URL == "" {
			return
		}
		if r.CiteIndex != nil && *r.CiteIndex > 0 {
			if _, exists := out[r.URL]; !exists {
				out[r.URL] = *r.CiteIndex
			}
			if *r.CiteIndex >= next {
				next = *r.CiteIndex + 1
			}
			return
		}
		add(r.URL)
	}
	for _, f := range m.Fragments {
		switch f.Type {
		case "TOOL_SEARCH", "SEARCH":
			for _, r := range f.Results {
				addResult(r)
			}
		case "TOOL_OPEN":
			if f.Result != nil {
				addResult(*f.Result)
			}
		}
	}
	return out
}

// buildRefsMap maps result URLs to their 1-based citation numbers.
func buildRefsMap(m model.Message) map[string]int {
	if out := referenceOrderMap(m); len(out) > 0 {
		return out
	}
	// Older payloads without tool fragments: fall back to references[] order.
	out := map[string]int{}
	for _, f := range m.Fragments {
		if f.Type != model.FragResponse && f.Type != model.FragTemplate {
			continue
		}
		for i, ref := range f.References {
			num := i + 1
			if r, ok := resultForRef(m, ref); ok && r.URL != "" {
				if _, exists := out[r.URL]; !exists {
					out[r.URL] = num
				}
			}
			for _, u := range ref.URLs {
				if _, exists := out[u]; !exists {
					out[u] = num
				}
			}
		}
	}
	return out
}

// mdRefMapEntry caches the URL -> citation number map of one message. The
// signature changes whenever tool fragments collect new results, so streaming
// refreshes it in place without rebuilding on every frame.
type mdRefMapEntry struct {
	sig  string
	nums map[string]int
}

func refOrderSignature(m model.Message) string {
	var b strings.Builder
	for _, f := range m.Fragments {
		if f.Type != "TOOL_SEARCH" && f.Type != "TOOL_OPEN" && f.Type != "SEARCH" {
			continue
		}
		b.WriteString(string(f.ID))
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(len(f.Results)))
		b.WriteByte(':')
		if f.Result != nil {
			b.WriteString(f.Result.URL)
		}
		b.WriteByte('|')
	}
	return b.String()
}

func (a *App) refNumberMap(m model.Message) map[string]int {
	sig := refOrderSignature(m)
	if a.mdRefMapCache != nil {
		if e, ok := a.mdRefMapCache[m.ID]; ok && e.sig == sig {
			return e.nums
		}
	}
	nums := referenceOrderMap(m)
	if len(nums) == 0 {
		return nil
	}
	if a.mdRefMapCache == nil || len(a.mdRefMapCache) > 80 {
		a.mdRefMapCache = map[string]mdRefMapEntry{}
	}
	a.mdRefMapCache[m.ID] = mdRefMapEntry{sig: sig, nums: nums}
	return nums
}

// refDisplayNumber returns the number the citation badge should show for
// [reference:n] inside message msgID, matching the official web page.
func (a *App) refDisplayNumber(msgID string, n int) int {
	m, ok := messageByID(msgID)
	if !ok && a.mdRefMsg.ID == msgID && msgID != "" {
		m, ok = a.mdRefMsg, true
	}
	if !ok {
		return n + 1
	}
	r, found := resolveRef(m, n)
	if !found || r.URL == "" {
		return n + 1
	}
	if r.CiteIndex != nil && *r.CiteIndex > 0 {
		return *r.CiteIndex
	}
	if nums := a.refNumberMap(m); nums != nil {
		if v, ok := nums[r.URL]; ok {
			return v
		}
	}
	return n + 1
}

// webCount returns how many cited/collected web pages a message has.
func webCount(m model.Message) int {
	if n := len(allSearchResults(m)); n > 0 {
		return n
	}
	maxRefs := 0
	for _, f := range m.Fragments {
		if (f.Type == model.FragResponse || f.Type == model.FragTemplate) && len(f.References) > maxRefs {
			maxRefs = len(f.References)
		}
	}
	return maxRefs
}

// stripCitationRefs removes DeepSeek's internal [reference:N] markers from
// plain text (used for copied/speech text and fallbacks).
func stripCitationRefs(s string) string {
	if !hasCiteMarker(s) {
		return s
	}
	s = reRefMarker.ReplaceAllString(s, "")
	return reCiteMarker.ReplaceAllString(s, "")
}

// cleanCopyText returns the visible answer as plain text without citation
// markers.
func cleanCopyText(m model.Message) string {
	src := m.Text()
	if m.Role == model.RoleAssistant {
		src = model.VisibleAssistantText(src, false)
	}
	return stripCitationRefs(src)
}

// refLinkIcon draws the inline citation chip in place of the marker text: a
// quiet neutral rounded badge with the numeral optically centered on its cap
// height (measured from the real text layout, not estimated). The link's
// hover underline is disabled by Options.LinkNoHoverUnderline, so the badge
// stays clean in both resting and hovered states.
func refLinkIcon(dest string, size float32) (markdown.InlineObject, bool) {
	msgID, n, ok := parseRefDest(dest)
	if !ok {
		return markdown.InlineObject{}, false
	}
	num := n + 1
	if current != nil {
		num = current.refDisplayNumber(msgID, n)
	}
	label := strconv.Itoa(num)
	fontSz := size * 0.70
	if fontSz < 8.5 {
		fontSz = 8.5
	}
	const fontW = 520
	spans := []ui.Span{{Text: label, Size: fontSz, Weight: fontW}}
	m := ui.ShapeRichText(spans, ui.Font{Size: fontSz, Weight: fontW}, 0)
	tw, _ := m.Size()
	// Height above the baseline plus Depth below it sum to the body size, so
	// the badge stays level with the surrounding glyphs at every reading size.
	boxH := size * 0.94
	boxD := size * 0.22
	boxW := tw + size*0.46
	if minW := size * 0.96; boxW < minW {
		boxW = minW
	}
	if boxW < 16 {
		boxW = 16
	}
	if boxW > size*2 {
		boxW = size * 2
	}
	radius := boxH * 0.28
	if radius > 4.5 {
		radius = 4.5
	}
	capH := fontSz * 0.71 // SF Pro digit cap height
	baseline := fontSz * 0.80
	if lines := m.Lines(); len(lines) > 0 {
		baseline = lines[0].Baseline
	}
	leftGap := size * 0.26
	return markdown.InlineObject{
		Width: boxW + leftGap, Height: boxH, Depth: boxD,
		Draw: func(p *ui.Painter, r ui.Rect) {
			dark := p.Theme() != nil && p.Theme().Dark
			pal := paletteForContext(dark)
			if current != nil {
				pal.accent = accentFor(current.accentID, dark)
				pal.accentInk = accentInkFor(pal.accent)
			}
			// The hover link underline is "solid" (drawn through descenders), so
			// it can sit a hair below the inline object's descent box and peek
			// out under the pill. Extending the painted fill a little downward
			// keeps the badge clean with no line beneath it.
			rr := ui.Rect{X: r.X + leftGap, Y: r.Y, W: boxW, H: boxH + boxD}
			// Neutral inline reference chip matching the original reading style:
			// quiet grey fill, hairline border and muted numeral — no accent
			// gradient so citations never compete with the answer text.
			fill := pal.surfaceHov
			border := pal.borderStrong
			ink := pal.muted
			if dark {
				fill = ui.Hex("#2c2c2f")
				border = ui.RGBA(255, 255, 255, 0.11)
				ink = ui.Hex("#a0a0a8")
			} else {
				fill = ui.Hex("#f1f1f3")
				border = ui.RGBA(0, 0, 0, 0.10)
				ink = ui.Hex("#77777f")
			}
			// Three rounded corners and a square bottom-left corner, like a
			// speech/citation chip anchored to the text baseline. The paper
			// theme swaps the crisp pill for a hand-painted marker chip: a
			// soft highlighter wash under a wobbly pencil outline.
			corners := [4]float32{radius, radius, radius, 0}
			if pal.paper {
				fill = pal.highlighter.Alpha(0.36)
				ink = pal.ink
				p.FillRadii(rr, corners, fill)
				handPaintOutline(p, pal, rr, radius, handSeed("cite:"+label), handLineSoft)
			} else {
				p.FillRadii(rr, corners, fill)
				p.StrokeRadii(rr, corners, border, 1)
			}
			x := rr.X + (rr.W-tw)/2
			// Put the digit's visual centre (baseline - capH/2) on the badge's
			// vertical centre, so it reads centered instead of riding high.
			y := rr.Y + rr.H/2 + capH/2 - baseline
			p.TextLayout(m, x, y, ink)
		},
	}, true
}

// messageByID finds a message in the current conversation snapshot.
func messageByID(id string) (model.Message, bool) {
	if current == nil || id == "" {
		return model.Message{}, false
	}
	for _, m := range current.svc.Snapshot().Messages {
		if m.ID == id {
			return m, true
		}
	}
	return model.Message{}, false
}

// refPreview builds the hover source card for a citation link.
func refPreview(c *ui.Context, dest string) func(tip ui.Element) {
	msgID, n, ok := parseRefDest(dest)
	if !ok || current == nil {
		return nil
	}
	return func(tip ui.Element) {
		m, found := messageByID(msgID)
		if !found {
			m = current.mdRefMsg
		}
		r, found := resolveRef(m, n)
		if !found {
			return
		}
		p := palOf(c)
		shadowA := float32(0.5)
		if !p.dark {
			shadowA = 0.16
		}
		tip.Width(360).Background(p.surface).Radius(14).
			Padding(12, 14, 12, 14).Gap(7).
			Shadow(0, 16, 44, 0, ui.RGBA(0, 0, 0, shadowA))
		if p.paper {
			tip.Background(p.bg)
			handOutline(tip, p, 14, 0xC17E, handLineNormal)
		} else {
			tip.Border(1, p.borderStrong)
		}
		tip.Transition(ui.ElementTransition{
			Duration:     170 * time.Millisecond,
			Ease:         ui.EaseOut,
			Enter:        &ui.Motion{Y: 6, Opacity: 0},
			Exit:         &ui.Motion{Y: 4, Opacity: 0},
			ExitDuration: 110 * time.Millisecond,
			Position:     true,
		})
		tip.Children(func() {
			srcMetaRow(c, p, r, 18)
			if strings.TrimSpace(r.Title) != "" {
				ui.Text(c, r.Title).FontSize(14.5).FontWeight(620).LineHeight(1.45).
					TextColor(p.text).MaxLines(3)
			}
			if s := strings.TrimSpace(r.Snippet); s != "" {
				ui.Text(c, s).FontSize(12.5).LineHeight(1.6).TextColor(p.muted).MaxLines(4)
			}
		})
	}
}

// refLinkClick handles a citation link or ordinary external link click from
// markdown.
func refLinkClick(dest string) {
	if current == nil {
		return
	}
	if msgID, n, ok := parseRefDest(dest); ok {
		// Citations open the source page directly; hover still shows the
		// preview card with title and snippet.
		if m, found := messageByID(msgID); found {
			if r, ok := resolveRef(m, n); ok {
				if u := safeExternalURL(r.URL); u != "" && current.mdCtx != nil {
					current.mdCtx.OpenURL(u)
					return
				}
			}
		}
		current.openRefPanelFor(msgID, n)
		return
	}
	if u := safeExternalURL(dest); u != "" && current.mdCtx != nil {
		current.mdCtx.OpenURL(u)
	}
}

func palOf(c *ui.Context) palette {
	dark := c != nil && c.Theme() != nil && c.Theme().Dark
	return paletteForContext(dark)
}

func shadowColor(p palette, a float32) ui.Color {
	if p.paper {
		return ui.RGBA(72, 52, 28, a*0.82)
	}
	if p.dark {
		return ui.RGBA(0, 0, 0, a)
	}
	return ui.RGBA(0, 0, 0, a*0.35)
}

// siteIcon renders a result's favicon through the cached network image loader,
// falling back to a monogram tile.
func siteDisplayName(r model.SearchResult) string {
	if s := strings.TrimSpace(r.SiteName); s != "" {
		return s
	}
	if h := r.Host(); h != "" {
		return h
	}
	return T("网页")
}

func formatResultDate(r model.SearchResult) string {
	ms := r.PublishedMillis()
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).Format("2006/01/02")
}

// srcMetaRow draws the favicon + site name + date line used by cards and the
// results panel.
func srcMetaRow(c *ui.Context, p palette, r model.SearchResult, size float32) {
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		siteIcon(c, p, r, size)
		ui.Text(c, siteDisplayName(r)).FontSize(12).FontWeight(540).TextColor(p.muted).MaxLines(1)
		if d := formatResultDate(r); d != "" {
			ui.Text(c, "|").FontSize(11.5).TextColor(p.faint)
			ui.Text(c, d).FontSize(12).TextColor(p.muted).MaxLines(1)
		}
	})
}

// ---- search results panel ---------------------------------------------------

// openSearchPanel shows items in the right-hand panel. refs maps result URLs
// to 1-based citation numbers; focusURL highlights one result.
func (a *App) openSearchPanel(items []model.SearchResult, refs map[string]int, focusURL string) {
	if len(items) == 0 {
		return
	}
	a.panelOpen = true
	a.panelItems = append([]model.SearchResult(nil), items...)
	if refs == nil {
		refs = map[string]int{}
	}
	a.panelRefs = refs
	a.panelFocusURL = focusURL
	a.panelScroll = ui.ScrollState{}
	a.panelSeq++
	a.redraw()
}

func (a *App) closeSearchPanel() {
	if !a.panelOpen {
		return
	}
	a.panelOpen = false
	a.redraw()
}

// openRefPanelFor opens the panel focused on citation n of message msgID.
func (a *App) openRefPanelFor(msgID string, n int) {
	target, found := messageByID(msgID)
	if !found {
		return
	}
	r, ok := resolveRef(target, n)
	if !ok {
		return
	}
	items := allSearchResults(target)
	if len(items) == 0 && r.URL != "" {
		items = []model.SearchResult{r}
	}
	refs := buildRefsMap(target)
	if len(refs) == 0 && r.URL != "" {
		refs[r.URL] = n + 1
	}
	a.openSearchPanel(items, refs, r.URL)
}

// openMsgSearchPanel opens the panel with all web sources of message m.
func (a *App) openMsgSearchPanel(m model.Message) {
	items := allSearchResults(m)
	if len(items) == 0 {
		return
	}
	a.openSearchPanel(items, buildRefsMap(m), "")
}

// openFragSearchPanel opens the panel for one tool fragment's results.
func (a *App) openFragSearchPanel(m model.Message, items []model.SearchResult) {
	if len(items) == 0 {
		return
	}
	a.openSearchPanel(items, buildRefsMap(m), "")
}

// searchPanel renders the sliding right-hand results drawer. It stays in the
// tree while the close animation runs and ignores input once hidden.
func (a *App) searchPanel(c *ui.Context, p palette) {
	target := float32(0)
	anim := motionPanelOut
	if a.panelOpen {
		target = 1
		anim = motionPanelIn
	}
	// Clicking any blank area outside the drawer dismisses it with the same
	// slide-out animation as the close button.
	scrim := ui.Box(c).Key("search-scrim").Absolute().Left(0).Top(0).Right(0).Bottom(0)
	st := scrim.AnimateTo("scrim", target, anim)
	scrim.IgnoreInput(!a.panelOpen)
	if a.panelOpen {
		scrim.OnClick(func() { a.closeSearchPanel() })
	}
	if st > 0.002 {
		scrim.Background(ui.RGBA(0, 0, 0, p.scrimA*0.16*st))
	}

	// Keep the drawer clear of the traffic lights in the compact mini window:
	// reserve the left 84pt there and let the panel hug the right edge.
	panelW := float32(384)
	if winW := float32(maxInt(1, mustContentWidth(a.win))); winW > 0 {
		leftReserve := float32(8)
		if a.miniMode {
			leftReserve = 84
		}
		if avail := winW - 8 - leftReserve; avail < panelW {
			panelW = avail
		}
		if panelW < 220 {
			panelW = 220
		}
	}
	panel := ui.Box(c).Key("search-panel").Absolute().Right(8).Top(8).Bottom(8).Width(panelW)
	t := panel.AnimateTo("panel", target, anim)
	panel.IgnoreInput(!a.panelOpen)
	if t <= 0.002 {
		return
	}
	panel.Translate((1-t)*46, 0).Opacity(t)
	panel.OnClick(func() {})
	panel.Children(func() {
		col := ui.Column(c).Fill().Background(p.surface).
			Radius(14).Clip().
			Shadow(-14, 8, 36, 0, shadowColor(p, 0.35*t))
		if p.paper {
			handOutline(col, p, 13, 0x5EAC, handLineNormal)
		} else {
			col.Border(1, p.borderStrong)
		}
		col.Children(func() {
			// Header
			ui.Row(c).Height(46).FillWidth().AlignItems(ui.Center).Padding(0, 14, 0, 16).Children(func() {
				st := ui.Text(c, T("搜索结果")).FontSize(14).FontWeight(620).TextColor(p.text).Grow(1)
				handUnderline(st, p, 1, 0x5EAD, p.highlighter.Alpha(0.66))
				iconButton(c, p, iconX, 28, T("关闭搜索结果"), func() { a.closeSearchPanel() })
			})
			if p.paper {
				handRule(c, p, 0x5EAE)
			} else {
				ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			}
			// Results
			ui.Scroll(c).Key("panel-scroll").Grow(1).FillWidth().TrackScroll(&a.panelScroll).Children(func() {
				ui.Column(c).FillWidth().Padding(4, 12, 16, 4).Gap(1).Children(func() {
					for i := range a.panelItems {
						a.panelRow(c, p, i, a.panelItems[i])
					}
				})
			})
		})
	})
}

func (a *App) panelRow(c *ui.Context, p palette, idx int, r model.SearchResult) {
	focused := a.panelFocusURL != "" && r.URL == a.panelFocusURL
	// Top-to-bottom cascade: each result fades and floats up a beat after
	// the one above it. The delay is capped so long lists do not crawl.
	delay := time.Duration(idx) * 28 * time.Millisecond
	if idx > 10 {
		delay = 10 * 28 * time.Millisecond
	}
	row := ui.Column(c).Key(fmt.Sprintf("pres:%d:%d:%s", a.panelSeq, idx, r.URL)).
		Transition(ui.ElementTransition{
			Animation: &ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut, Delay: delay},
			Enter:     &ui.Motion{Y: 12, Opacity: 0, Scale: 0.985},
			Position:  true,
		}).
		FillWidth().Padding(11, 12, 10, 12).Radius(12).
		Gap(6).Cursor(ui.CursorPointer).Label(T("打开：") + r.Title).OnClick(func() {
		if u := safeExternalURL(r.URL); u != "" {
			c.OpenURL(u)
		}
	})
	hovered := row.Hovered()
	bgTarget := ui.Transparent
	if focused {
		bgTarget = p.surfaceHov
	}
	if hovered {
		bgTarget = p.surfaceHov
	}
	sc := row.AnimateTo("press", pressScale(row.Pressed()), motionPress)
	row.Background(row.AnimateColor("pres-bg", bgTarget, motionHover)).Scale(sc, sc)
	row.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			siteIcon(c, p, r, 18)
			ui.Text(c, siteDisplayName(r)).FontSize(12).FontWeight(540).TextColor(p.muted).MaxLines(1).Grow(1)
			if d := formatResultDate(r); d != "" {
				ui.Text(c, "|").FontSize(11.5).TextColor(p.faint)
				ui.Text(c, d).FontSize(12).TextColor(p.muted)
			}
			if n, ok := a.panelRefs[r.URL]; ok && n > 0 {
				badge := ui.Box(c).Size(18, 18).Radius(5, 5, 5, 0).Background(p.surfaceHov).
					Center().Margin(0, 0, 0, 4)
				if p.paper {
					badge.Background(p.highlighter.Alpha(0.36))
					handOutline(badge, p, 5, handSeed("refpanel:"+strconv.Itoa(n)), handLineSoft)
				} else {
					badge.Border(1, p.border)
				}
				badge.Children(func() {
					ui.Text(c, strconv.Itoa(n)).FontSize(10.5).FontWeight(600).TextColor(p.muted)
				})
			}
		})
		if strings.TrimSpace(r.Title) != "" {
			ui.Text(c, r.Title).FontSize(14).FontWeight(600).LineHeight(1.45).
				TextColor(p.text).MaxLines(2)
		}
		if s := strings.TrimSpace(r.Snippet); s != "" {
			ui.Text(c, s).FontSize(12.5).LineHeight(1.58).TextColor(p.muted).MaxLines(2)
		}
	})
}

// siteInitials is a tiny helper kept for monogram fallbacks of empty names.
func siteInitials(name string) string {
	for _, r := range strings.TrimSpace(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return strings.ToUpper(string(r))
		}
	}
	return T("网")
}

var _ = url.Parse
