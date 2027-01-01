package appui

import (
	"encoding/base64"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"deepmac/internal/mathrender"
	"deepmac/internal/model"

	"github.com/egoist/mygo"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// initMarkdownOptions sets up the single markdown.Options used for the whole
// window and installs Untie math callbacks plus the custom code block. The
// options carry a cache and must not be copied, so the App owns one instance.
func initMarkdownOptions(opts *markdown.Options) {
	// Untie's BindMarkdown ORs in only the math bits, which makes Extensions
	// non-zero and suppresses markdown's "zero means Default" fallback, so the
	// full GitHub-flavoured set (tables, task lists, alerts, footnotes…) must
	// be requested explicitly.
	opts.Extensions = parser.Default | parser.ExtDollarMath
	mathrender.Bind(opts)
	opts.Theme = mdLight
	// Streamed text arrives in soft, overlapping waves: a ~95 ms catch-up
	// keeps the pace tied closely to the network so it never lags in bursts,
	// while a longer ease-out fade lets each word materialize like ink
	// settling into paper instead of popping in.
	opts.Reveal = &markdown.Reveal{
		Unit:    markdown.ByWord,
		CatchUp: 95 * time.Millisecond,
		Fade:    340 * time.Millisecond,
	}
	opts.CodeBlock = func(c *ui.Context, b *markdown.CodeBlockView) { deepmacCodeBlock(c, b, false) }
	// Citation chips, hover source cards and link handling. These read the
	// message / context the view is currently building (nil-safe in tests).
	opts.LinkIcon = refLinkIcon
	opts.LinkNoHoverUnderline = func(dest string) bool {
		_, _, ok := parseRefDest(dest)
		return ok
	}
	opts.Preview = refPreview
	opts.OnLink = refLinkClick
	opts.LoadImage = loadMarkdownImage
	opts.OnImageClick = func(rawURL, alt string, src ui.ImageSource) {
		if current == nil || src == nil {
			return
		}
		current.openLightboxImage("mdimg:"+rendererHash("image", rawURL), "image", src)
	}
}

const mdImageMaxBytes = 12 << 20
const mdImageMaxSide = 1280

var mdImageClient = &http.Client{Timeout: 20 * time.Second}

// mdImageGate limits concurrent image downloads/decodes so a reply with many
// images cannot spawn a burst of full-size bitmaps at once.
var mdImageGate = make(chan struct{}, 2)

// loadMarkdownImage loads images referenced by Markdown: http(s) URLs,
// data: URIs and local paths. Remote images are capped and decoded to a
// retina-friendly bitmap; SVG stays vector so zooming in the lightbox is crisp.
func loadMarkdownImage(raw string) (ui.ImageSource, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("empty image")
	}
	lower := strings.ToLower(raw)
	mdImageGate <- struct{}{}
	defer func() { <-mdImageGate }()
	if strings.HasPrefix(lower, "data:") {
		comma := strings.IndexByte(raw, ',')
		if comma < 0 {
			return nil, fmt.Errorf("invalid data uri")
		}
		meta, body := lower[:comma], raw[comma+1:]
		svg := strings.Contains(meta, "image/svg")
		var data []byte
		var err error
		if strings.Contains(meta, ";base64") {
			data, err = base64.StdEncoding.DecodeString(strings.TrimSpace(body))
		} else {
			var decoded string
			decoded, err = url.QueryUnescape(body)
			data = []byte(decoded)
		}
		if err != nil || len(data) == 0 {
			return nil, fmt.Errorf("invalid image data")
		}
		return decodeMarkdownImage(data, svg)
	}
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 Safari/605.1.15")
		req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8")
		resp, err := mdImageClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("image http %d", resp.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, mdImageMaxBytes+1))
		if err != nil || len(data) == 0 || len(data) > mdImageMaxBytes {
			return nil, fmt.Errorf("image too large or unreadable")
		}
		svg := strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "svg")
		if !svg {
			if u, uerr := url.Parse(raw); uerr == nil {
				svg = strings.HasSuffix(strings.ToLower(u.Path), ".svg")
			}
		}
		return decodeMarkdownImage(data, svg)
	}
	path := raw
	if strings.HasPrefix(lower, "file://") {
		path = raw[7:]
		if u, err := url.Parse(raw); err == nil && u.Path != "" {
			path = u.Path
		}
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	if !filepath.IsAbs(path) {
		if home, err := os.UserHomeDir(); err == nil {
			candidate := filepath.Join(home, path)
			if _, statErr := os.Stat(candidate); statErr == nil {
				path = candidate
			}
		}
	}
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() || fi.Size() > mdImageMaxBytes {
		return nil, fmt.Errorf("image not found")
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil, fmt.Errorf("image unreadable")
	}
	return decodeMarkdownImage(data, strings.HasSuffix(strings.ToLower(path), ".svg"))
}

func decodeMarkdownImage(data []byte, svg bool) (ui.ImageSource, error) {
	if svg {
		return ui.ParseSVG(data)
	}
	if bmp, err := ui.DecodeBitmapScaled(data, mdImageMaxSide); err == nil {
		return bmp, nil
	}
	if png, ok := transcodeImageToPNG(data, ""); ok {
		if bmp, err := ui.DecodeBitmapScaled(png, mdImageMaxSide); err == nil {
			return bmp, nil
		}
	}
	return ui.DecodeImage(data)
}

func markdownLinkColor(dark bool) ui.Color {
	if dark {
		return ui.Hex("#6d8bff")
	}
	return ui.Hex("#4d6bfe")
}

// mdLight and mdDark are the stable markdown themes for the two appearances.
var (
	mdLight = buildMDTheme(false)
	mdDark  = buildMDTheme(true)
)

func mdTheme(dark bool) *markdown.Theme {
	if dark {
		return mdDark
	}
	return mdLight
}

// syncMarkdownThemes rebuilds the answer and thinking markdown themes only
// when appearance or reading typography changes, so view caches stay warm.
func (a *App) syncMarkdownThemes(p palette, s model.Settings) {
	key := fmt.Sprintf("%v|%v|%.2f|%.2f|%s|%d|%s|%d", p.dark, p.paper, s.FontSize, s.LineHeight,
		s.FontFamily, s.FontWeight, s.CodeFont, s.CodeWeight)
	if key == a.mdTypeKey {
		return
	}
	a.mdTypeKey = key
	answer := buildMDThemeWithPalette(p, float32(s.FontSize), float32(s.LineHeight))
	applyMDFonts(answer, s, p)
	thinkSize := float32(math.Max(12, s.FontSize-1.5))
	think := buildThinkMDThemePalette(p, thinkSize, float32(s.LineHeight))
	applyMDFonts(think, s, p)
	switch {
	case p.paper:
		a.mdPaper, a.mdThinkPaper = answer, think
	case p.dark:
		a.mdDark, a.mdThinkDark = answer, think
	default:
		a.mdLight, a.mdThinkLight = answer, think
	}
	a.md.Theme = answer
	a.mdThink.Theme = think
}

// applyMDFonts layers the user's font family / weight choices over a
// generated markdown theme.
func applyMDFonts(th *markdown.Theme, s model.Settings, p palette) {
	if s.FontFamily != "" {
		th.Font = s.FontFamily
	} else if p.paper {
		// Paper's default reading voice: the macOS serif (Songti / New York
		// fallback via system), giving headings and prose a book-page rhythm.
		th.Font = paperSerifFont
	}
	if s.CodeFont != "" {
		th.CodeFont = s.CodeFont
	} else {
		th.CodeFont = defaultCodeFont
	}
	if s.FontWeight != 0 {
		th.Weight = s.FontWeight
	}
	if s.CodeWeight != 0 {
		th.CodeWeight = s.CodeWeight
	}
}

// buildMDTheme derives the default markdown typography from the product's
// tokens: 15pt body with generous leading, tight display headings, hairlines
// instead of heavy rules, and monochrome inline code / tables.
func buildMDTheme(dark bool) *markdown.Theme {
	return buildMDThemeWith(dark, float32(model.DefaultFontSize), float32(model.DefaultLineHeight))
}

func buildMDThemeWith(dark bool, fontSize, lineHeight float32) *markdown.Theme {
	return buildMDThemeWithPalette(paletteFor(dark), fontSize, lineHeight)
}

const paperSerifFont = "Songti SC"

func buildMDThemeWithPalette(p palette, fontSize, lineHeight float32) *markdown.Theme {
	dark := p.dark
	base := ui.LightTheme()
	if dark {
		base = ui.DarkTheme()
	}
	src := markdown.DefaultTheme(base)
	th := *src
	th.FontSize = fontSize
	th.LineHeight = lineHeight
	th.CodeLineHeight = 1.55
	th.CodeSize = 0.86
	th.CodeFont = defaultCodeFont
	th.Text = p.text
	th.Muted = p.muted
	th.Link = markdownLinkColor(dark)
	th.LinkWeight = 0
	th.Strong = p.text
	th.StrongWeight = 640
	th.Code = p.text
	th.CodeBackground = p.surfaceHov
	if p.paper {
		th.CodeBackground = p.surfacePress
	}
	th.BlockSpacing = 0.95
	th.ItemSpacing = 0.34
	th.ListIndent = 1.55
	th.QuoteBar = p.borderStrong
	if p.paper {
		th.QuoteBar = p.accent.Alpha(0.68)
		th.QuoteBarWidth = 3
	} else {
		th.QuoteBarWidth = 2
	}
	th.QuoteText = p.muted
	th.Rule = p.hairline
	th.CodeBlockBackground = p.codeBg
	th.CodeBlockBorder = p.border
	th.CodeBlockRadius = 14
	th.CodeBlockPadding = 0.9
	th.TableBorder = p.hairline
	th.TableHeader = p.surfaceHov
	th.TableStripe = ui.Transparent
	th.TableCellPadding = [2]float32{0.72, 0.46}
	th.TableMaxColumn = 22
	th.Mark = ui.RGBA(255, 255, 255, 0.14)
	if !dark {
		th.Mark = ui.RGBA(0, 0, 0, 0.09)
	}
	if p.paper {
		// Warm mustard highlighter over the notebook paper.
		th.Mark = p.highlighter.Alpha(0.42)
	}
	th.Checkbox = p.inverseBg
	if p.paper {
		th.Checkbox = p.accent
		th.TableBorder = p.ink.Alpha(0.34)
		th.TableHeader = p.noteSage.Alpha(0.55)
		th.TableStripe = ui.Transparent
		th.Hand = true
	}
	th.Headings = [6]markdown.HeadingStyle{
		{Size: 1.42, Weight: 700, Color: p.text, Top: 1.4, Bottom: 0.55},
		{Size: 1.24, Weight: 680, Color: p.text, Top: 1.3, Bottom: 0.5},
		{Size: 1.1, Weight: 660, Color: p.text, Top: 1.2, Bottom: 0.45},
		{Size: 1.0, Weight: 640, Color: p.text, Top: 1.1, Bottom: 0.4},
		{Size: 0.94, Weight: 620, Color: p.text, Top: 1.0, Bottom: 0.35},
		{Size: 0.9, Weight: 600, Color: p.muted, Top: 0.9, Bottom: 0.3},
	}
	return &th
}

// buildThinkMDTheme is a quieter variant for reasoning traces: muted body,
// slightly smaller headings, tighter spacing, but the same code block cards
// (including copy and HTML run actions).
func buildThinkMDTheme(dark bool, fontSize, lineHeight float32) *markdown.Theme {
	return buildThinkMDThemePalette(paletteFor(dark), fontSize, lineHeight)
}

func buildThinkMDThemePalette(p palette, fontSize, lineHeight float32) *markdown.Theme {
	dark := p.dark
	th := buildMDThemeWithPalette(p, fontSize, lineHeight)
	th.Text = p.muted
	th.Muted = p.faint
	th.Strong = p.text
	th.Link = markdownLinkColor(dark)
	th.Code = p.text
	th.QuoteText = p.muted
	th.CodeBlockRadius = 12
	th.CodeBlockPadding = 0.75
	th.CodeLineHeight = 1.5
	th.CodeSize = 0.84
	th.BlockSpacing = 0.72
	th.ItemSpacing = 0.26
	th.ListIndent = 1.45
	th.Headings = [6]markdown.HeadingStyle{
		{Size: 1.2, Weight: 600, Color: p.muted, Top: 1.05, Bottom: 0.4},
		{Size: 1.12, Weight: 600, Color: p.muted, Top: 1.0, Bottom: 0.35},
		{Size: 1.04, Weight: 580, Color: p.muted, Top: 0.95, Bottom: 0.3},
		{Size: 1.0, Weight: 560, Color: p.muted, Top: 0.9, Bottom: 0.28},
		{Size: 0.96, Weight: 560, Color: p.muted, Top: 0.85, Bottom: 0.25},
		{Size: 0.92, Weight: 540, Color: p.faint, Top: 0.8, Bottom: 0.22},
	}
	return th
}

// codeCopyAt remembers when a code block was last copied, keyed by its
// content, so the button can show "已复制" for a moment without storing any
// code in the app's state layer.
var codeCopyAt sync.Map

// codeExpanded remembers which very long code blocks the user chose to open.
// Long blocks start as a short preview: laying out tens of thousands of
// highlighted characters in one frame made every session switch hitch for
// 150–200 ms, even though the Go view build itself took a few milliseconds.
var codeExpanded sync.Map

const (
	codePreviewLines  = 24
	codePreviewRunes  = 220
	codeCollapseLines = 48
	codeCollapseBytes = 6000
)

// deepmacCodeBlock is the custom code block: quiet language label, Chinese
// copy action that morphs to a check mark, hairline border and a 14pt
// rounded card. Highlighting still comes from markdown's own tokenizer.
func deepmacCodeBlock(c *ui.Context, b *markdown.CodeBlockView, sticky bool) {
	dark := c.Theme() != nil && c.Theme().Dark
	p := paletteForContext(dark)
	code := b.Code()
	key := codeKey(code)
	last, _ := codeCopyAt.Load(key)
	copied := false
	if t, ok := last.(time.Time); ok && c.Now().Sub(t) < 1600*time.Millisecond {
		copied = true
	}

	shellLang := isShellLang(b.Language)
	box := ui.Column(c).Background(p.codeBg).Radius(14).
		AlignSelf(ui.Stretch).Clip()
	if p.paper {
		handOutline(box, p, 13, handSeed("code:"+key), handLineNormal)
	} else {
		box.Border(1, p.border)
	}
	box.Role(ui.RoleGroup)
	box.Children(func() {
		head := ui.Row(c).AlignItems(ui.Center).Padding(7, 8, 7, 14).Background(p.codeBg)
		// The header is the block's first line on the frontier: it resolves
		// from the same blur as the code lines below it.
		b.ApplyReveal(head)
		if sticky {
			// Body code blocks keep their title/actions pinned to the top of
			// the transcript while the code scrolls, so copy/download stay
			// reachable on very long blocks. Thinking blocks pass sticky=false.
			head.Sticky().Top(transcriptTopFadeH)
		}
		head.Children(func() {
			lang := b.Language
			langLower := strings.ToLower(strings.TrimSpace(lang))
			if langLower == "" {
				lang = "text"
			} else if langLower == "html-app" {
				lang = "html"
			}
			langText := ui.Text(c, strings.ToLower(lang)).FontSize(11.5).FontWeight(600).
				LetterSpacing(0.2).TextColor(p.faint)
			handUnderline(langText, p, 1, handSeed("lang:"+lang+key), p.highlighter.Alpha(0.62))
			ui.Spacer(c)

			// Copy first, then download; HTML blocks add a hairline separator
			// and a quiet 运行 button on the far right.
			copyBtn := ui.Row(c).Height(26).Padding(0, 8).Radius(7).Gap(5).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Shrink(0).
				Disabled(b.Open)
			copyBtn.Background(copyBtn.AnimateColor("code-copy-bg", copyHoverColor(copyBtn.Hovered(), p), motionHover))
			copyBtn.Label(T("复制代码"))
			copyBtn.Children(func() {
				icon, label := iconCopy, T("复制")
				if copied {
					icon, label = iconCheck, T("已复制")
				}
				appIcon(c, icon, 13, p.muted)
				ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(p.muted).SingleLine()
			})
			if copyBtn.Clicked() && !b.Open {
				c.WriteClipboard(code)
				codeCopyAt.Store(key, c.Now())
				c.After(1650 * time.Millisecond)
			}

			dl := ui.Row(c).Height(26).Padding(0, 8).Radius(7).Gap(5).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Shrink(0).
				Disabled(b.Open).Label(T("下载代码")).Tooltip(T("下载到「下载」文件夹"))
			dl.Background(dl.AnimateColor("code-dl-bg", copyHoverColor(dl.Hovered(), p), motionHover))
			dl.Children(func() {
				appIcon(c, iconDownload, 13, p.muted)
				ui.Text(c, T("下载")).FontSize(11.5).FontWeight(500).TextColor(p.muted).SingleLine()
			})
			if dl.Clicked() && !b.Open {
				if name, err := saveCodeToDownloads(code, b.Language); err == nil {
					if current != nil {
						current.showToast(T("已保存到下载文件夹：") + name)
					}
				} else if current != nil {
					current.showToast(T("下载失败，请检查「下载」文件夹权限"))
				}
			}

			if langLower == "html" || langLower == "htm" || langLower == "html-app" {
				ui.Box(c).Width(1).Height(14).Background(p.border).Margin(2, 3)
				run := ui.Row(c).Height(26).Padding(0, 8).Radius(7).Gap(5).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Shrink(0).
					Disabled(b.Open).Label(T("运行 HTML"))
				run.Background(run.AnimateColor("code-run-bg", copyHoverColor(run.Hovered(), p), motionHover))
				run.Children(func() {
					appIcon(c, iconPlay, 12, p.muted)
					ui.Text(c, T("运行")).FontSize(11.5).FontWeight(500).TextColor(p.muted).SingleLine()
				})
				if run.Clicked() && !b.Open && current != nil {
					if openHTMLPreview(code) {
						current.showToast(T("已在默认浏览器中打开预览"))
					} else {
						current.showToast(T("打开失败，请检查临时目录权限"))
					}
				}
			}
			if shellLang {
				ui.Box(c).Width(1).Height(14).Background(p.border).Margin(2, 3)
				shellRunButton(c, p, key, code, b.Open)
			}
		})
		if shellLang {
			shellCodeBody(c, p, key, code, b.Open, b)
			shellRunPanelLatest(c, p, key, shellLineCount(code))
		} else if lines := codeLines(code); len(lines) > codeCollapseLines && len(code) > codeCollapseBytes {
			_, expanded := codeExpanded.Load(key)
			if expanded {
				b.Body(c)
				codeToggleRow(c, p, key, T("收起长代码"), true, b, len(lines)-1)
			} else {
				// Collapsed previews keep the same syntax colours as the
				// expanded block; only the first codePreviewLines lines are
				// tokenized and laid out.
				body := ui.ScrollHorizontal(c).Direction(ui.LeftToRight).AlignSelf(ui.Stretch)
				body.Children(func() {
					ui.Column(c).Padding(7, 14, 8, 14).Shrink(0).Children(func() {
						rt := ui.RichText(c, b.PreviewSpans(codePreviewLines, codePreviewRunes)...)
						rt.Font(codeFontFor(p)).FontSize(12.8).
							LineHeight(1.42).TextColor(p.text).NoWrap()
					})
				})
				codeToggleRow(c, p, key, fmt.Sprintf(T("展开全部 · 共 %d 行"), len(lines)), false, b, len(lines)-1)
			}
		} else {
			b.Body(c)
		}
	})
}

// codeLines splits code into display lines without a trailing empty line.
func codeLines(code string) []string {
	if code == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(code, "\n"), "\n")
}

// codeToggleRow is the quiet footer that expands or collapses a long block.
// It sits after the last code line, so it takes that line's frontier look
// rather than the block's: while the tail is still resolving the footer is
// soft with it, and once the code is crisp (or historical) so is the footer.
func codeToggleRow(c *ui.Context, p palette, key, label string, expanded bool, b *markdown.CodeBlockView, lastLine int) {
	row := ui.Row(c).AlignItems(ui.Center).Justify(ui.Center).Height(30).FillWidth().
		BorderWidth(1, 0, 0, 0).BorderColor(p.border).Cursor(ui.CursorPointer).Label(label)
	if b != nil {
		b.ApplyLineReveal(row, lastLine)
	}
	hover := row.AnimateColor("code-toggle-bg", copyHoverColor(row.Hovered(), p), motionHover)
	row.Background(hover)
	row.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(p.muted)
	})
	if row.Clicked() {
		if expanded {
			codeExpanded.Delete(key)
		} else {
			codeExpanded.Store(key, time.Now())
		}
		// This pass already chose the layout from the previous state; ask for
		// a follow-up frame so the new expand/collapse state is rendered.
		c.Invalidate()
	}
}

func copyHoverColor(hovered bool, p palette) ui.Color {
	if hovered {
		return p.surfaceHov
	}
	return ui.Transparent
}

func codeKey(code string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(code))
	return strconv.FormatUint(h.Sum64(), 36)
}

// writeHTMLPreview stores an HTML code block in a temp file and returns its
// path. Keeping previews outside the app avoids embedding a second WebView
// and stays lightweight.
func writeHTMLPreview(code string) (string, error) {
	dir := filepath.Join(os.TempDir(), "DeepMacPreview")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "preview-"+codeKey(code)+".html")
	if err := os.WriteFile(path, []byte(code), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// openHTMLPreview writes an HTML code block to a temp file and opens it in
// the system default browser, so links, network requests, scripts and storage
// behave exactly like a normal local page.
func openHTMLPreview(code string) bool {
	path, err := writeHTMLPreview(code)
	if err != nil {
		return false
	}
	go func() { _ = exec.Command("/usr/bin/open", path).Start() }()
	return true
}

// streamingSafeSource keeps an answer that is still arriving visually stable:
// an unclosed fenced code block or TeX formula (display or inline) is replaced
// from its opening delimiter to the end with a short placeholder, so
// half-written syntax never flashes as raw source. Once the delimiter closes,
// the real block renders and the placeholder disappears.
//
// It is only used while streaming; completed messages render the raw source.
func streamingSafeSource(src string) string {
	if src == "" {
		return src
	}
	inFence := false
	var fenceChar byte
	fenceLen := 0
	fenceStart := -1
	fenceLang := ""

	displayOpen := false
	inlineOpen := false
	mathStart := -1

	pos := 0
	for pos < len(src) {
		lineEnd := strings.IndexByte(src[pos:], '\n')
		end := len(src)
		if lineEnd >= 0 {
			end = pos + lineEnd
		}
		line := src[pos:end]
		trimmed := strings.TrimLeft(line, " \t")

		if !inFence && (strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")) {
			ch := trimmed[0]
			n := 0
			for n < len(trimmed) && trimmed[n] == ch {
				n++
			}
			inFence = true
			fenceChar = ch
			fenceLen = n
			fenceStart = pos
			fenceLang = strings.TrimSpace(trimmed[n:])
			pos = end + 1
			continue
		}
		if inFence {
			if len(trimmed) >= fenceLen && strings.HasPrefix(trimmed, strings.Repeat(string(fenceChar), fenceLen)) && strings.TrimSpace(trimmed[fenceLen:]) == "" {
				inFence = false
				fenceStart = -1
			}
			pos = end + 1
			continue
		}

		// Scan this line for math delimiters, skipping escaped dollars and
		// inline code spans.
		codeSpan := false
		for i := 0; i < len(line); i++ {
			ch := line[i]
			if ch == '\\' && i+1 < len(line) {
				i++
				continue
			}
			if ch == '`' {
				codeSpan = !codeSpan
				continue
			}
			if codeSpan || ch != '$' {
				continue
			}
			double := i+1 < len(line) && line[i+1] == '$'
			abs := pos + i
			switch {
			case double:
				if displayOpen {
					displayOpen = false
					mathStart = -1
				} else if !inlineOpen {
					displayOpen = true
					mathStart = abs
				} else {
					inlineOpen = false
					mathStart = -1
				}
				i++
			case displayOpen:
				// single $ inside display math is literal
			case inlineOpen:
				inlineOpen = false
				mathStart = -1
			default:
				inlineOpen = true
				mathStart = abs
			}
		}
		pos = end + 1
	}

	// A partial formula or code block is shown as escaped literal source that
	// grows with every token. Rendering therefore keeps flowing instead of
	// freezing at a fixed "生成中" placeholder until the closing delimiter
	// arrives; once it closes, the real renderer takes over in place.
	if inFence && fenceStart >= 0 {
		// Content renderers need the real unclosed fence so the markdown
		// engine reports Open=true and they can show their skeleton.
		fenceFields := strings.Fields(fenceLang)
		if len(fenceFields) > 0 && isRendererKind(strings.ToLower(fenceFields[0])) {
			return src
		}
		prefix := strings.TrimRight(src[:fenceStart], "\n")
		// Skip the opening fence line (delimiters plus any language label).
		openEnd := strings.IndexByte(src[fenceStart:], '\n')
		bodyStart := len(src)
		if openEnd >= 0 {
			bodyStart = fenceStart + openEnd + 1
		}
		body := strings.TrimLeft(streamingLiteral(src[bodyStart:]), "\n")
		if prefix == "" {
			return "```\n" + body + "\n```"
		}
		return prefix + "\n\n```\n" + body + "\n```"
	}
	if (displayOpen || inlineOpen) && mathStart >= 0 {
		prefix := strings.TrimRight(src[:mathStart], " \t")
		skip := 1
		if displayOpen {
			skip = 2 // opening $$ delimiter
		}
		body := streamingLiteral(src[mathStart+skip:])
		if displayOpen {
			body = strings.TrimLeft(body, "\n")
			// Display math owns its own block; keep the literal preview a
			// separate paragraph so it never glues onto neighbouring text.
			prefix = strings.TrimRight(prefix, "\n")
			if prefix == "" {
				return "```tex\n" + body + "\n```"
			}
			return prefix + "\n\n```tex\n" + body + "\n```"
		}
		// Inline math stays inline at the exact spot so the surrounding
		// sentence remains one paragraph and keeps advancing.
		preview := "`" + body + "`"
		if prefix == "" {
			return preview
		}
		return prefix + " " + preview
	}
	return src
}

// streamingLiteral escapes characters that would otherwise be re-parsed as
// Markdown or math while a fenced block/formula is still being written.
func streamingLiteral(s string) string {
	s = strings.ReplaceAll(s, "`", "ˋ")
	s = strings.ReplaceAll(s, "\r", "")
	return s
}

// saveCodeToDownloads writes a code block into the user's Downloads folder
// with a collision-free, human-readable name and returns the file name.
func saveCodeToDownloads(code, lang string) (string, error) {
	dir, err := mygo.App.Path(mygo.PathDownloads)
	if err != nil || strings.TrimSpace(dir) == "" {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return "", herr
		}
		dir = filepath.Join(home, "Downloads")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	ext := codeExtForLang(lang)
	base := "deepmac-code-" + time.Now().Format("20060102-150405")
	name := base + ext
	for i := 2; ; i++ {
		if _, statErr := os.Stat(filepath.Join(dir, name)); os.IsNotExist(statErr) {
			break
		}
		name = base + "-" + strconv.Itoa(i) + ext
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(code), 0o644); err != nil {
		return "", err
	}
	return name, nil
}

func codeExtForLang(lang string) string {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "go", "golang":
		return ".go"
	case "python", "py":
		return ".py"
	case "javascript", "js":
		return ".js"
	case "typescript", "ts":
		return ".ts"
	case "tsx":
		return ".tsx"
	case "jsx":
		return ".jsx"
	case "html", "htm":
		return ".html"
	case "css":
		return ".css"
	case "json":
		return ".json"
	case "yaml", "yml":
		return ".yaml"
	case "java":
		return ".java"
	case "kotlin":
		return ".kt"
	case "swift":
		return ".swift"
	case "c":
		return ".c"
	case "cpp", "c++":
		return ".cpp"
	case "rust":
		return ".rs"
	case "shell", "bash", "sh", "zsh":
		return ".sh"
	case "sql":
		return ".sql"
	case "xml":
		return ".xml"
	case "markdown", "md":
		return ".md"
	}
	return ".txt"
}
