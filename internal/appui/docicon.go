package appui

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

// docKind classifies an attachment by extension / MIME type so its chip can
// show a recognizable, colored document icon (PDF, Word, Excel, PowerPoint,
// Markdown, code, archive, image, audio, video ...).
type docKind int

const (
	docGeneric docKind = iota
	docPDF
	docWord
	docSheet
	docSlides
	docMarkdown
	docText
	docCSV
	docCode
	docArchive
	docImage
	docAudio
	docVideo
)

type docStyle struct {
	kind  docKind
	label string // short white glyph inside the page
	color ui.Color
}

func fileExt(name string) string {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(name)))
	return strings.TrimPrefix(ext, ".")
}

// fileDocStyle maps a file name (+ optional MIME) to its document style.
func fileDocStyle(name, mime string) docStyle {
	ext := fileExt(name)
	if ext == "" {
		switch {
		case strings.HasPrefix(mime, "image/"):
			ext = "png"
		case strings.HasPrefix(mime, "audio/"):
			ext = "mp3"
		case strings.HasPrefix(mime, "video/"):
			ext = "mp4"
		case strings.HasPrefix(mime, "text/markdown"):
			ext = "md"
		case strings.HasPrefix(mime, "text/"):
			ext = "txt"
		case strings.Contains(mime, "pdf"):
			ext = "pdf"
		case strings.Contains(mime, "word") || strings.Contains(mime, "opendocument.text"):
			ext = "docx"
		case strings.Contains(mime, "sheet") || strings.Contains(mime, "spreadsheet") || strings.Contains(mime, "excel"):
			ext = "xlsx"
		case strings.Contains(mime, "presentation") || strings.Contains(mime, "powerpoint"):
			ext = "pptx"
		case strings.Contains(mime, "zip") || strings.Contains(mime, "compressed") || strings.Contains(mime, "archive"):
			ext = "zip"
		}
	}
	switch ext {
	case "pdf":
		return docStyle{docPDF, "PDF", ui.Hex("#E5483F")}
	case "doc", "docx", "rtf", "odt", "pages", "wps":
		return docStyle{docWord, "W", ui.Hex("#2F6FEB")}
	case "xls", "xlsx", "xlsm", "ods", "numbers", "et":
		return docStyle{docSheet, "X", ui.Hex("#1E8E3E")}
	case "csv", "tsv":
		return docStyle{docCSV, "CSV", ui.Hex("#178A55")}
	case "ppt", "pptx", "odp", "key", "dps":
		return docStyle{docSlides, "P", ui.Hex("#D25A2A")}
	case "md", "mdx", "markdown":
		return docStyle{docMarkdown, "MD", ui.Hex("#5B5BD6")}
	case "txt", "text", "log", "ini", "conf", "cfg", "env":
		return docStyle{docText, "TXT", ui.Hex("#6B7280")}
	case "go", "py", "js", "mjs", "cjs", "ts", "tsx", "jsx", "html", "htm",
		"css", "scss", "less", "json", "jsonl", "yaml", "yml", "toml", "xml",
		"sh", "bash", "zsh", "fish", "sql", "swift", "c", "h", "cc", "cpp",
		"hpp", "rs", "java", "kt", "kts", "rb", "php", "lua", "dart", "vue",
		"svelte", "gradle", "makefile", "dockerfile":
		return docStyle{docCode, "</>", ui.Hex("#334155")}
	case "zip", "rar", "7z", "tar", "gz", "tgz", "bz2", "xz", "zst":
		return docStyle{docArchive, "ZIP", ui.Hex("#B4690E")}
	case "png", "jpg", "jpeg", "webp", "gif", "bmp", "heic", "heif", "avif", "tif", "tiff", "svg", "ico":
		return docStyle{docImage, "IMG", ui.Hex("#0D9488")}
	case "mp3", "wav", "flac", "m4a", "aac", "ogg", "opus", "wma", "aiff", "mid", "midi":
		return docStyle{docAudio, "♪", ui.Hex("#B14BD8")}
	case "mp4", "mov", "mkv", "avi", "webm", "flv", "wmv", "m4v", "mpeg", "mpg":
		return docStyle{docVideo, "VID", ui.Hex("#7C3AED")}
	}
	if ext != "" && len(ext) <= 4 {
		return docStyle{docGeneric, strings.ToUpper(ext), ui.Hex("#6B7280")}
	}
	return docStyle{docGeneric, "FILE", ui.Hex("#6B7280")}
}

// docTypeLabel is the short human-readable type shown beside the size, e.g.
// "PDF", "DOCX", "Markdown", "代码".
func docTypeLabel(kind docKind, name string) string {
	switch kind {
	case docPDF:
		return "PDF"
	case docWord:
		return "Word"
	case docSheet:
		return "Excel"
	case docCSV:
		return "CSV"
	case docSlides:
		return "PPT"
	case docMarkdown:
		return "Markdown"
	case docText:
		return "TXT"
	case docCode:
		return T("代码")
	case docArchive:
		return T("压缩包")
	case docImage:
		return T("图片")
	case docAudio:
		return T("音频")
	case docVideo:
		return T("视频")
	}
	if ext := fileExt(name); ext != "" {
		return strings.ToUpper(ext)
	}
	return T("文件")
}

// docIcon draws a macOS-style document page: a colored rounded sheet with a
// folded top-right corner and a crisp white type glyph, like Finder's file
// icons. The returned element occupies w×h points.
func docIcon(c *ui.Context, name, mime string, w, h float32) ui.Element {
	st := fileDocStyle(name, mime)
	box := ui.Box(c).Size(w, h)
	box.Children(func() {
		page := ui.Box(c).Absolute().Left(0).Top(0).Size(w, h)
		page.Draw(func(pt *ui.Painter, r ui.Rect) {
			x, y := r.X, r.Y
			fold := w * 0.34
			rad := w * 0.20
			var path ui.Path
			path.MoveTo(x+rad, y)
			path.LineTo(x+w-fold, y)
			path.LineTo(x+w, y+fold)
			path.LineTo(x+w, y+h-rad)
			path.QuadTo(x+w, y+h, x+w-rad, y+h)
			path.LineTo(x+rad, y+h)
			path.QuadTo(x, y+h, x, y+h-rad)
			path.LineTo(x, y+rad)
			path.QuadTo(x, y, x+rad, y)
			path.Close()
			pt.FillPath(&path, st.color)
			// Light triangular fold on the clipped corner.
			foldCol := ui.RGBA(255, 255, 255, 0.36)
			var fp ui.Path
			fp.MoveTo(x+w-fold, y+0.2)
			fp.LineTo(x+w-fold, y+fold-0.2)
			fp.QuadTo(x+w-fold+0.2, y+fold, x+w-fold+1.2, y+fold)
			fp.LineTo(x+w-0.2, y+fold)
			fp.Close()
			pt.FillPath(&fp, foldCol)
			// Subtle inner sheen along the top for a polished, dimensional look.
			pt.Fill(ui.Rect{X: x + rad*0.5, Y: y + h*0.045, W: w - rad - fold*0.75, H: h * 0.045},
				ui.RGBA(255, 255, 255, 0.14), h*0.02)
		})
		// Keep the glyph clear of the folded corner, centered in the lower body.
		glyph := ui.Column(c).Absolute().Left(0).Top(h * 0.16).Right(0).Bottom(0).Center()
		glyph.Children(func() {
			if st.kind == docGeneric {
				// Classic lined-document glyph for unknown types.
				ui.Column(c).AlignItems(ui.Center).Gap(max32(1.2, h*0.05)).Children(func() {
					for i, frac := range []float32{0.52, 0.40, 0.48} {
						_ = i
						ui.Box(c).Height(max32(1.4, h*0.055)).Width(w * frac).
							Radius(max32(0.7, h*0.03)).Background(ui.RGBA(255, 255, 255, 0.92))
					}
				})
				return
			}
			size := w * 0.44
			switch st.kind {
			case docPDF, docMarkdown, docCSV, docText, docCode, docArchive, docImage, docAudio, docVideo:
				size = w * 0.285
				if len([]rune(st.label)) == 1 {
					size = w * 0.50
				}
			}
			if st.kind == docWord || st.kind == docSheet || st.kind == docSlides {
				size = w * 0.50
			}
			ui.Text(c, st.label).FontSize(size).FontWeight(800).
				LetterSpacing(-0.15).TextColor(ui.Hex("#ffffff")).MaxLines(1)
		})
	})
	return box
}
