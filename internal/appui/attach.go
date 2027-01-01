package appui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// attachment is one pending composer attachment. Data stays in memory only
// until uploaded; the page receives the bytes via the BridgeTransport.
type attachment struct {
	Key       string
	Name      string
	Mime      string
	Data      []byte
	Size      int64
	IsImage   bool
	Width     int
	Height    int
	Preview   ui.ImageSource
	FileID    string
	Uploading bool
	Err       string
	// Pasted marks a long clipboard text folded into an attachment card.
	Pasted  bool
	TextLen int
}

const (
	maxAttachCount = 20
	maxAttachBytes = 100 * 1024 * 1024
)

var mimeByExt = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp",
	".gif": "image/gif", ".bmp": "image/bmp", ".heic": "image/heic", ".svg": "image/svg+xml",
	".pdf": "application/pdf", ".txt": "text/plain", ".md": "text/markdown", ".markdown": "text/markdown",
	".csv": "text/csv", ".json": "application/json", ".xml": "application/xml",
	".html": "text/html", ".htm": "text/html", ".css": "text/css", ".js": "text/javascript",
	".ts": "text/plain", ".tsx": "text/plain", ".jsx": "text/plain", ".go": "text/plain", ".py": "text/plain",
	".java": "text/plain", ".kt": "text/plain", ".c": "text/plain", ".cpp": "text/plain", ".h": "text/plain",
	".rs": "text/plain", ".rb": "text/plain", ".php": "text/plain", ".swift": "text/plain", ".sh": "text/plain",
	".yaml": "text/plain", ".yml": "text/plain", ".toml": "text/plain", ".ini": "text/plain", ".log": "text/plain",
	".sql": "text/plain", ".vue": "text/plain", ".svelte": "text/plain", ".scss": "text/plain", ".less": "text/plain",
	".tsv": "text/tab-separated-values", ".jsonl": "application/jsonl", ".bat": "text/plain", ".ps1": "text/plain",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls":  "application/vnd.ms-excel",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".ppt":  "application/vnd.ms-powerpoint",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".zip":  "application/zip", ".rar": "application/vnd.rar", ".7z": "application/x-7z-compressed",
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".mp4": "video/mp4", ".mov": "video/quicktime",
}

func mimeByName(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if m, ok := mimeByExt[ext]; ok {
		return m
	}
	return "application/octet-stream"
}

func isImageMime(mime string, name string) bool {
	if strings.HasPrefix(strings.ToLower(mime), "image/") && mime != "image/svg+xml" {
		return true
	}
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".heic":
		return true
	}
	return false
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// addAttachmentBytes queues one file and starts its upload. Must run on the
// UI thread (view build / win.Update callback).
func (a *App) addAttachmentBytes(name, mime string, data []byte) {
	if len(a.attachments) >= maxAttachCount {
		a.showToast(T("最多上传 20 个文件"))
		return
	}
	if len(data) == 0 {
		a.showToast(T("文件为空，未添加"))
		return
	}
	if len(data) > maxAttachBytes {
		a.showToast(T("文件超过 100 MB，无法上传"))
		return
	}
	if name == "" {
		name = "file"
	}
	a.attachSeq++
	att := &attachment{
		Key:       fmt.Sprintf("att-%d", a.attachSeq),
		Name:      name,
		Mime:      mime,
		Data:      data,
		Size:      int64(len(data)),
		IsImage:   isImageMime(mime, name),
		Uploading: true,
	}
	if att.IsImage {
		// Image dimensions are cheap to read without decoding pixels; the
		// preview bitmap is decoded off the UI thread so the chip appears
		// immediately and its thumbnail fills in a moment later.
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
			att.Width, att.Height = cfg.Width, cfg.Height
		}
	}
	a.attachments = append(a.attachments, att)
	a.redraw()
	if att.IsImage {
		raw := att.Data
		go func() {
			src, w, h := decodeAttachmentPreview(raw)
			if src == nil {
				return
			}
			win := a.win
			if win == nil || win.IsDestroyed() {
				return
			}
			win.Update(func() {
				att.Preview = src
				if att.Width == 0 && w > 0 {
					att.Width, att.Height = w, h
				}
				if att.FileID != "" && att.Err == "" {
					// The upload may finish before the preview decode; keep the
					// sent-message image lookup in sync so a fast send still
					// shows the picture instead of a generic file chip.
					a.previews[att.FileID] = src
				}
				a.redraw()
			})
		}()
	}
	go a.uploadAttachment(att)
}

func (a *App) uploadAttachment(att *attachment) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	var id string
	var err error
	// One quiet retry absorbs a stale page helper or a transient PoW hiccup
	// instead of immediately turning the thumbnail into a red error chip.
	for attempt := 0; attempt < 2; attempt++ {
		id, err = a.svc.UploadAttachment(ctx, att.Name, att.Mime, att.Data)
		if err == nil || ctx.Err() != nil {
			break
		}
		if attempt == 0 {
			time.Sleep(180 * time.Millisecond)
		}
	}
	win := a.win
	if win == nil || win.IsDestroyed() {
		return
	}
	win.Update(func() {
		att.Uploading = false
		if err != nil {
			att.Err = shortErr(err)
		} else {
			att.FileID = id
			att.Data = nil // free the bytes once the server accepted them
			if att.Preview != nil {
				a.previews[id] = att.Preview
			}
		}
		a.redraw()
		a.flushPendingSend()
	})
}

// hasUploadingAttachment reports whether any queued file is still uploading;
// a failed file is no longer "uploading", so a queued send sees the error
// instead of waiting forever.
func (a *App) hasUploadingAttachment() bool {
	for _, att := range a.attachments {
		if att.Uploading {
			return true
		}
	}
	return false
}

// flushPendingSend runs a send that was requested while attachments were
// still uploading. It only fires once every attachment is ready; if one
// failed, the pending send is dropped and the user gets the normal warning.
func (a *App) flushPendingSend() {
	if !a.pendingSend && !a.pendingMiniSend {
		return
	}
	if a.hasUploadingAttachment() {
		return
	}
	mini := a.pendingMiniSend
	a.pendingSend, a.pendingMiniSend = false, false
	if _, ok := a.readyAttachments(); !ok {
		a.showToast(T("附件仍在上传或上传失败，请稍候再发送"))
		return
	}
	if mini {
		a.submitMini()
	} else {
		a.submit(a.input)
	}
}

func (a *App) removeAttachment(key string) {
	a.pendingSend, a.pendingMiniSend = false, false
	out := a.attachments[:0]
	for _, att := range a.attachments {
		if att.Key != key {
			out = append(out, att)
		}
	}
	a.attachments = out
	a.redraw()
}

// readyAttachments collects uploaded attachments; ok is false while any file
// is still uploading or failed.
func (a *App) readyAttachments() ([]service.OutAttachment, bool) {
	if len(a.attachments) == 0 {
		return nil, true
	}
	out := make([]service.OutAttachment, 0, len(a.attachments))
	for _, att := range a.attachments {
		if att.Uploading || att.FileID == "" || att.Err != "" {
			return nil, false
		}
		out = append(out, service.OutAttachment{
			ID: att.FileID, Name: att.Name, Mime: att.Mime, Size: att.Size,
			IsImage: att.IsImage, Width: att.Width, Height: att.Height,
		})
	}
	return out, true
}

// supportedAttachExts lists the document, image, text and code formats the
// composer accepts. Video/audio/archive uploads are intentionally excluded
// because DeepSeek's file parser rejects them.
var supportedAttachExts = []string{
	// images
	"png", "jpg", "jpeg", "webp", "gif", "bmp", "heic", "svg",
	// documents
	"pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx",
	// text & code
	"txt", "md", "markdown", "csv", "tsv", "json", "jsonl", "xml", "html", "htm", "css", "scss", "less",
	"js", "jsx", "ts", "tsx", "mjs", "cjs", "py", "go", "java", "kt", "c", "h", "cpp", "cc", "hpp", "cs",
	"rs", "rb", "php", "swift", "m", "mm", "sh", "bash", "zsh", "fish", "sql", "yaml", "yml", "toml",
	"ini", "conf", "cfg", "properties", "vue", "svelte", "lua", "r", "dart", "scala", "pl", "bat", "ps1",
	"gradle", "log", "diff", "patch",
}

func isSupportedAttachName(name string) bool {
	base := strings.ToLower(filepath.Base(name))
	if base == "dockerfile" || base == "makefile" || base == "gradle" || strings.HasPrefix(base, "dockerfile.") {
		return true
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(base), "."))
	if ext == "" {
		return false
	}
	for _, e := range supportedAttachExts {
		if ext == e {
			return true
		}
	}
	return false
}

func (a *App) pickFiles() {
	if len(a.attachments) >= maxAttachCount {
		a.showToast(T("最多上传 20 个文件"))
		return
	}
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      win,
			Title:       T("选择要上传的文件"),
			ButtonLabel: T("上传"),
			Message:     T("支持 PDF、DOC、XLSX、PPT、图片、文本和代码文件，最多 20 个，每个 100 MB"),
			Multiple:    true,
			Filters: []mygo.FileFilter{
				{Name: T("文档、图片、文本与代码"), Extensions: supportedAttachExts},
				{Name: T("所有文件"), Extensions: []string{"*"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.importAttachmentPaths(paths)
	}()
}

// handleFileDrop queues files dropped from Finder anywhere on the window.
// Reading happens off the UI thread; addAttachmentBytes runs on the UI thread.
func (a *App) handleFileDrop(paths []string) {
	if len(paths) == 0 {
		return
	}
	go a.importAttachmentPaths(paths)
}

func (a *App) importAttachmentPaths(paths []string) {
	// Read and attach files concurrently (bounded) so a multi-file drop shows
	// its chips right away instead of waiting for each file in turn.
	sem := make(chan struct{}, 4)
	var skippedMu sync.Mutex
	var skipped []string
	var wg sync.WaitGroup
	for _, pth := range paths {
		pth := pth
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			info, statErr := os.Stat(pth)
			if statErr != nil || info.IsDir() {
				return
			}
			name := filepath.Base(pth)
			if !isSupportedAttachName(name) {
				skippedMu.Lock()
				skipped = append(skipped, name)
				skippedMu.Unlock()
				return
			}
			if info.Size() > maxAttachBytes {
				a.showToastOnUI(T("文件超过 100 MB，已跳过：") + name)
				return
			}
			data, readErr := os.ReadFile(pth)
			if readErr != nil {
				a.showToastOnUI(T("无法读取文件：") + name)
				return
			}
			nm := name
			mime := mimeByName(name)
			d := data
			a.runOnUI(func() { a.addAttachmentBytes(nm, mime, d) })
		}()
	}
	wg.Wait()
	if len(skipped) > 0 {
		a.showToastOnUI(T("不支持该文件格式：") + skipped[0] + T("（支持 PDF、DOC、XLSX、PPT、图片、文本、代码）"))
	}
}

func (a *App) runOnUI(fn func()) {
	win := a.win
	if win == nil || win.IsDestroyed() {
		return
	}
	win.Update(fn)
}

func (a *App) showToastOnUI(msg string) {
	if msg == "" {
		return
	}
	a.runOnUI(func() { a.showToast(msg) })
}

// handlePaste intercepts clipboard images: a pasted image becomes an
// attachment preview instead of text. It also accepts image files copied in
// Finder (file URLs) and clipboard images in formats other than PNG (TIFF,
// HEIC), converting them to PNG in the background when needed. Returns true
// when consumed.
func (a *App) handlePaste(c *ui.Context) func(string) bool {
	svcs := c.Services()
	return func(text string) bool {
		formats := svcs.ClipboardFormats()
		hasImage := false
		hasFiles := false
		for _, f := range formats {
			if f == transfer.PNG || f == transfer.FileList || f == transfer.URIList {
				hasImage = true
			}
			if strings.HasPrefix(string(f), "image/") {
				hasImage = true
			}
			if f == transfer.FileList || f == transfer.URIList {
				hasFiles = true
			}
		}
		if hasImage {
			// Prefer PNG (macOS converts TIFF automatically), then any other
			// image format the clipboard offers.
			var data []byte
			var mime, name string
			tryFormats := []transfer.Format{transfer.PNG}
			for _, f := range formats {
				if f != transfer.PNG && strings.HasPrefix(string(f), "image/") {
					tryFormats = append(tryFormats, f)
				}
			}
			for _, f := range tryFormats {
				d := svcs.ReadClipboardData(f)
				if len(d.Items()) == 0 {
					continue
				}
				if b, err := d.Read(f); err == nil && len(b) > 0 {
					data = b
					mime = string(f)
					if f == transfer.PNG {
						mime = "image/png"
					}
					name = T("粘贴的图片")
					break
				}
			}
			if len(data) > 0 {
				a.acceptPastedImage(data, mime, name)
				return true
			}
			// Image formats we could not read as bytes: try copied files.
			if hasFiles {
				if paths := clipboardFilePaths(svcs); len(paths) > 0 {
					go a.importAttachmentPaths(paths)
					return true
				}
			}
		}
		// Pasted prose longer than 3000 characters becomes an attachment card so
		// the composer stays compact and readable.
		if text != "" && len([]rune(text)) >= 3000 {
			if len(a.attachments) >= maxAttachCount {
				a.showToast(T("最多上传 20 个文件"))
				return false
			}
			a.attachSeq++
			data := []byte(text)
			att := &attachment{
				Key: fmt.Sprintf("att-%d", a.attachSeq), Name: T("粘贴的长文本.txt"),
				Mime: "text/plain", Data: data, Size: int64(len(data)),
				Uploading: true, Pasted: true, TextLen: len([]rune(text)),
			}
			a.attachments = append(a.attachments, att)
			a.focusInput = true
			a.redraw()
			go a.uploadAttachment(att)
			return true
		}
		return false
	}
}

// acceptPastedImage turns pasted image bytes into an attachment. Standard
// formats are added at once; formats the renderer cannot decode (HEIC, TIFF)
// are converted to PNG in the background first, so the preview always shows.
func (a *App) acceptPastedImage(data []byte, mime, name string) {
	if len(data) == 0 {
		return
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		ext := ".png"
		if mime != "" && mime != "image/png" {
			ext = "." + strings.TrimPrefix(mime, "image/")
		}
		a.addAttachmentBytes(name+ext, mime, data)
		a.focusInput = true
		a.redraw()
		return
	}
	// Unsupported encoding: transcode off the UI thread, then attach.
	raw := append([]byte(nil), data...)
	go func() {
		png, ok := transcodeImageToPNG(raw, name)
		if !ok {
			a.showToastOnUI(T("无法读取剪贴板中的图片格式"))
			return
		}
		a.runOnUI(func() {
			a.addAttachmentBytes(name+".png", "image/png", png)
			a.focusInput = true
			a.redraw()
		})
	}()
}

// clipboardFilePaths reads file URLs from the clipboard and returns local
// absolute paths.
func clipboardFilePaths(svcs ui.Services) []string {
	d := svcs.ReadClipboardData(transfer.FileList, transfer.URIList)
	if len(d.Items()) == 0 {
		return nil
	}
	raw, err := d.Read(transfer.FileList)
	if err != nil || len(raw) == 0 {
		raw, err = d.Read(transfer.URIList)
	}
	if err != nil || len(raw) == 0 {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		u, err := url.Parse(line)
		if err != nil || u.Scheme != "file" {
			continue
		}
		if p := u.Path; p != "" {
			out = append(out, p)
		}
	}
	return out
}

// transcodeImageToPNG converts an image the renderer cannot decode (HEIC,
// TIFF…) into PNG using the system's sips tool. It runs off the UI thread.
func transcodeImageToPNG(data []byte, name string) ([]byte, bool) {
	sips := "/usr/bin/sips"
	if _, err := os.Stat(sips); err != nil {
		return nil, false
	}
	dir, err := os.MkdirTemp("", "deepmac-img-")
	if err != nil {
		return nil, false
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "in.img")
	if strings.Contains(strings.ToLower(name), ".heic") {
		in = filepath.Join(dir, "in.heic")
	}
	out := filepath.Join(dir, "out.png")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return nil, false
	}
	cmd := exec.Command(sips, "-s", "format", "png", in, "--out", out)
	if err := cmd.Run(); err != nil {
		return nil, false
	}
	png, err := os.ReadFile(out)
	if err != nil || len(png) == 0 {
		return nil, false
	}
	return png, true
}

// decodeAttachmentPreview decodes a fast, memory-light thumbnail for the
// composer chip, transcoding unsupported formats (HEIC) when needed.
func decodeAttachmentPreview(data []byte) (ui.ImageSource, int, int) {
	if len(data) == 0 {
		return nil, 0, 0
	}
	if bmp, err := ui.DecodeBitmapScaled(data, 640); err == nil {
		if w, h := ui.ImageSize(bmp); w > 0 && h > 0 {
			return bmp, int(w), int(h)
		}
		return bmp, 0, 0
	}
	if png, ok := transcodeImageToPNG(data, ""); ok {
		if bmp, err := ui.DecodeBitmapScaled(png, 640); err == nil {
			if w, h := ui.ImageSize(bmp); w > 0 && h > 0 {
				return bmp, int(w), int(h)
			}
			return bmp, 0, 0
		}
	}
	if src, err := ui.DecodeImage(data); err == nil {
		w, h := ui.ImageSize(src)
		return src, int(w), int(h)
	}
	return nil, 0, 0
}

func (a *App) clearAttachments() {
	if len(a.attachments) > 0 {
		a.attachments = nil
	}
	a.pendingSend, a.pendingMiniSend = false, false
}

// attachButton is the composer's paperclip control with an explanatory
// tooltip matching the upload limits.
func (a *App) attachButton(c *ui.Context, p palette) {
	btn := ui.Box(c).Key("attach-btn").Size(28, 28).Radius(8).Center().
		Cursor(ui.CursorPointer).Label(T("上传文件")).
		Tooltip(T("上传文件，支持各类文档和图片 最多 20 个，每个 100 MB")).
		OnClick(func() { a.pickFiles() })
	hovered, pressed := btn.Hovered(), btn.Pressed()
	fgTarget := p.muted
	if hovered {
		fgTarget = p.text
	}
	if len(a.attachments) >= maxAttachCount {
		fgTarget = p.faint
	}
	bg := btn.AnimateColor("attach-bg", ui.Transparent, motionHover)
	fg := btn.AnimateColor("attach-fg", fgTarget, motionHover)
	sc := btn.AnimateTo("attach-press", pressScale(pressed), motionPress)
	btn.Background(bg).Scale(sc, sc)
	if p.paper && hovered {
		handOutline(btn, p, 14, 0xA77, handLineAccent)
	}
	btn.Children(func() {
		appIcon(c, iconPaperclip, 16, fg)
	})
}

// attachmentsRow renders the thumbnail chips above the composer input.
func (a *App) attachmentsRow(c *ui.Context, p palette) {
	if len(a.attachments) == 0 {
		return
	}
	ui.Row(c).Wrap().Gap(8).FillWidth().Padding(4, 6, 4, 2).Children(func() {
		for _, att := range a.attachments {
			a.attachmentChip(c, p, att)
		}
	})
}

func (a *App) attachmentChip(c *ui.Context, p palette, att *attachment) {
	if att.Pasted {
		a.pastedAttachmentChip(c, p, att)
		return
	}
	key := "att:" + att.Key
	box := ui.Box(c).Key(key).Size(60, 66).Radius(12).Clip().
		Background(p.surfaceHov).Border(1, pickColor(att.Err != "", p.danger, p.border))
	if att.Preview != nil {
		box = box.Cursor(ui.CursorPointer).Label(T("查看图片 ") + att.Name).OnClick(func() {
			a.openLightbox(key, att.Preview)
		})
	} else {
		st := fileDocStyle(att.Name, att.Mime)
		box = box.Tooltip(docTypeLabel(st.kind, att.Name) + " · " + att.Name)
	}
	if p.paper {
		handOutline(box, p, 11, handSeed(key), handLineNormal)
	}
	box.Children(func() {
		if att.Preview != nil {
			ui.Image(c, att.Preview).Size(60, 66).Fit(ui.Cover)
		} else {
			ui.Column(c).Fill().Center().Gap(5).Padding(4, 5, 4, 4).Children(func() {
				docIcon(c, att.Name, att.Mime, 27, 32)
				ui.Text(c, att.Name).FontSize(9.2).TextColor(p.muted).MaxLines(1)
			})
		}
		// Images already have their local preview on screen, so they stay
		// clean while the background upload finishes (no scrim, no spinner).
		// Non-image files get a static, paint-only progress mark; never a
		// repeating keyframe animation, which would rebuild the whole window
		// every frame for the length of the upload.
		if att.Uploading && att.Preview == nil {
			ov := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().
				Background(ui.RGBA(0, 0, 0, 0.42))
			ov.Children(func() {
				row := ui.Row(c).Gap(3).AlignItems(ui.Center)
				for i := 0; i < 3; i++ {
					ui.Box(c).Size(4, 4).Radius(2).Background(ui.RGBA(255, 255, 255, 0.9)).Opacity(float32(0.65 + 0.1*float32(i)))
				}
				_ = row
			})
		}
		if att.Err != "" {
			ov := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().
				Background(ui.RGBA(0, 0, 0, 0.5))
			ov.Children(func() {
				appIcon(c, iconAlert, 16, ui.Hex("#ff7b72"))
			})
		}
		// Remove badge stays inside the clipped chip so it is always visible
		// and never cut off at the corner; hovering turns it red and lifts it.
		rm := ui.Box(c).Size(20, 20).Radius(10).Center().
			Absolute().Right(2).Top(2).
			Cursor(ui.CursorPointer).Label(T("移除附件 ") + att.Name).
			OnClick(func() { a.removeAttachment(att.Key) })
		rh := rm.Hovered()
		rbgT := ui.RGBA(0, 0, 0, 0.68)
		if rh {
			rbgT = p.danger
		}
		rbg := rm.AnimateColor("rm-bg", rbgT, motionHover)
		rsc := rm.AnimateTo("rm-sc", pickF(rh, 1.12, 1), motionHover)
		rm.Background(rbg).Scale(rsc, rsc).
			Border(1, ui.RGBA(255, 255, 255, 0.18))
		rm.Children(func() {
			appIcon(c, iconX, 11, ui.Hex("#ffffff"))
		})
	})
}

// pastedAttachmentChip renders a folded long-text attachment as a compact,
// full-width card above the composer, matching the material of the input card.
func (a *App) pastedAttachmentChip(c *ui.Context, p palette, att *attachment) {
	chip := ui.Row(c).Key("att:"+att.Key).FillWidth().MinHeight(44).Padding(8, 10, 8, 12).
		Radius(12).Gap(10).AlignItems(ui.Center).Background(p.surfaceHov).
		Border(1, pickColor(att.Err != "", p.danger, p.border))
	chip.Children(func() {
		docIcon(c, "长文本.txt", "text/plain", 24, 28)
		ui.Column(c).Grow(1).Gap(1).Children(func() {
			ui.Text(c, T("粘贴的长文本")).FontSize(12.5).FontWeight(560).TextColor(p.text).MaxLines(1)
			sub := fmt.Sprintf(T("%s 字 · 发送时作为文本附件"), formatCount(att.TextLen))
			switch {
			case att.Uploading:
				sub = fmt.Sprintf(T("%s 字 · 正在整理…"), formatCount(att.TextLen))
			case att.Err != "":
				sub = T("上传失败，可移除后重试")
			}
			ui.Text(c, sub).FontSize(10.5).TextColor(pickColor(att.Err != "", p.danger, p.muted)).MaxLines(1)
		})
		rm := ui.Box(c).Size(24, 24).Radius(12).Center().Cursor(ui.CursorPointer).
			Label(T("移除长文本附件")).OnClick(func() { a.removeAttachment(att.Key) })
		bgT := ui.Transparent
		fgT := p.faint
		if rm.Hovered() {
			bgT = p.danger.Alpha(0.12)
			fgT = p.danger
		}
		rm.Background(rm.AnimateColor("prm-bg", bgT, motionHover)).Children(func() {
			appIcon(c, iconX, 11, fgT)
		})
	})
}

func formatCount(n int) string {
	s := strconvItoa(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	first := len(s) % 3
	if first > 0 {
		b.WriteString(s[:first])
	}
	for i := first; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func pickColor(cond bool, a, b ui.Color) ui.Color {
	if cond {
		return a
	}
	return b
}

// messageFiles returns the attached files carried by FILE fragments.
func messageFiles(m model.Message) []model.FileInfo {
	var files []model.FileInfo
	for _, f := range m.Fragments {
		if f.Type == "FILE" {
			files = append(files, f.Files...)
		}
	}
	return files
}

// filesServiceAPI is the origin the official web client uses for attachment
// downloads: relative signed_path values are served under this /api prefix
// (with ty=p for image previews and ty=r for raw files).
const filesServiceAPI = "https://files.deepseeksvc.com/api"

// fileURL returns an absolute http(s) URL for a signed attachment path.
// The signed ticket may expire over time; callers that need a long-lived link
// refresh it through the account API first (see openAttachment).
func fileURL(f model.FileInfo, ty string) string {
	sp := strings.TrimSpace(f.SignedPath)
	if sp == "" {
		return ""
	}
	if !strings.HasPrefix(sp, "http://") && !strings.HasPrefix(sp, "https://") {
		if !strings.HasPrefix(sp, "/") {
			sp = "/" + sp
		}
		sp = filesServiceAPI + sp
	}
	u, err := url.Parse(sp)
	if err != nil {
		return ""
	}
	if u.Query().Get("ty") == "" {
		if ty == "" {
			ty = "r"
		}
		q := u.Query()
		q.Set("ty", ty)
		u.RawQuery = q.Encode()
	}
	return safeExternalURL(u.String())
}

// openAttachment opens a non-image attachment. It refreshes the signed file
// URL through the logged-in account first so old cached conversations open
// the real file from the file service instead of an expired local ticket.
func (a *App) openAttachment(f model.FileInfo) {
	fid := f.ID.String()
	if fid == "" {
		if u := fileURL(f, "r"); u != "" {
			go openExternalURL(u)
			return
		}
		a.showToastOnUI(T("附件地址不可用"))
		return
	}
	a.showToast(T("正在获取附件…"))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := a.waitImageBridge(ctx); err != nil {
			a.showToastOnUI(T("登录状态不可用，暂时无法获取附件"))
			return
		}
		if a.bridge == nil {
			a.showToastOnUI(T("登录状态不可用，暂时无法获取附件"))
			return
		}
		u, err := a.bridge.RefreshFileURL(ctx, fid, f.SignedPath)
		if err != nil || u == "" {
			a.showToastOnUI(T("附件暂时无法获取，请稍后重试"))
			return
		}
		if err := openExternalURL(u); err != nil {
			a.showToastOnUI(T("无法打开附件"))
			return
		}
	}()
}

func openExternalURL(u string) error {
	return exec.Command("/usr/bin/open", u).Start()
}

// renderFiles draws the attachment previews / chips of a user message.
func (a *App) renderFiles(c *ui.Context, p palette, m model.Message) {
	files := messageFiles(m)
	if len(files) == 0 {
		return
	}
	ui.Row(c).Wrap().Gap(8).Children(func() {
		for _, f := range files {
			f := f
			if f.IsImage {
				if src := a.fileImageSource(f); src != nil {
					box := ui.Box(c).Size(168, 112).Radius(10).Clip().Background(p.surfaceHov).
						Cursor(ui.CursorPointer).Label(T("查看图片：") + f.FileName).
						OnClick(func() { a.openLightbox("file:"+f.ID.String(), src) })
					box.Children(func() {
						ui.Image(c, src).Size(168, 112).Fit(ui.Cover)
					})
					continue
				}
				a.fileImagePlaceholder(c, p, f)
				continue
			}
			a.fileChip(c, p, f)
		}
	})
}

// fileImagePlaceholder reserves the preview tile while a history image is
// being read from the local cache or fetched through the logged-in page.
func (a *App) fileImagePlaceholder(c *ui.Context, p palette, f model.FileInfo) {
	box := ui.Box(c).Key("file:"+f.ID.String()).Size(168, 112).Radius(10).Clip().
		Background(p.surfaceHov).Center()
	if f.ID.String() != "" {
		box.Cursor(ui.CursorPointer).Label(T("重新获取图片：") + f.FileName).
			OnClick(func() { a.retryHistoryImage(f) })
	}
	box.Children(func() {
		ui.Column(c).AlignItems(ui.Center).Gap(6).Children(func() {
			docIcon(c, f.FileName, f.MimeType, 24, 28)
			if name := strings.TrimSpace(f.FileName); name != "" {
				ui.Text(c, name).FontSize(10.5).TextColor(p.faint).MaxLines(1)
			}
		})
	})
}

// fileChip draws a non-image attachment as a compact card with icon, name
// and size.
func (a *App) fileChip(c *ui.Context, p palette, f model.FileInfo) {
	name := strings.TrimSpace(f.FileName)
	if name == "" {
		name = T("附件")
	}
	st := fileDocStyle(name, f.MimeType)
	row := ui.Row(c).Key("file:"+f.ID.String()).Height(50).MaxWidth(268).Padding(7, 10).Radius(12).
		Background(p.surfaceHov).Gap(9).AlignItems(ui.Center)
	if p.paper {
		row.Background(p.surface)
		handOutline(row, p, 11, handSeed("file:"+f.ID.String()), handLineNormal)
	}
	if f.ID.String() != "" || fileURL(f, "r") != "" {
		row.Cursor(ui.CursorPointer).Label(T("打开附件：") + name).OnClick(func() { a.openAttachment(f) })
	}
	row.Children(func() {
		docIcon(c, name, f.MimeType, 27, 32)
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Text(c, name).FontSize(12.5).FontWeight(560).TextColor(p.text).MaxLines(1)
			sub := docTypeLabel(st.kind, name)
			if f.FileSize > 0 {
				sub += " · " + humanSize(f.FileSize)
			}
			ui.Text(c, sub).FontSize(10.5).TextColor(p.faint).MaxLines(1)
		})
	})
}

// ---- inline editing of user messages ---------------------------------------

func (a *App) startEdit(m model.Message) {
	a.editID = m.ID
	a.editText = model.StripToneBlocks(m.Text())
	a.editFocus = true
	a.editPreviews = map[string]ui.ImageSource{}
	for k, v := range a.previews {
		a.editPreviews[k] = v
	}
	a.redraw()
}

func (a *App) cancelEdit() {
	a.editID = ""
	a.editText = ""
	a.editFocus = false
	a.redraw()
}

func (a *App) submitEdit(snap service.Snapshot, m model.Message) {
	text := strings.TrimSpace(a.editText)
	if text == "" {
		return
	}
	if snap.Streaming {
		a.showToast(T("正在生成回复，请稍候再编辑"))
		return
	}
	if !a.svc.EditMessage(snap.CurrentID, m.ID, text, nil) {
		a.showToast(T("发送编辑失败，请稍后重试"))
		return
	}
	a.editID = ""
	a.editText = ""
	a.editFocus = false
	a.redraw()
}

// resetTransient clears per-session overlays when switching conversations.
func (a *App) resetTransient() {
	a.resetFindState()
	a.cancelVersionFades()
	a.editID = ""
	a.editText = ""
	a.editFocus = false
	a.usageOpenID = ""
	a.panelOpen = false
	a.panelItems = nil
	a.voiceMenuOpen = false
	a.miniNotice = ""
	a.clearLightbox()
	a.stopRead()
}
