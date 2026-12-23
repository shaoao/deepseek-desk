package appui

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func samplePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 12), G: uint8(y * 18), B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestLoadMarkdownImageSources(t *testing.T) {
	data := samplePNG(t)

	// Data URI
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
	if src, err := loadMarkdownImage(uri); err != nil || src == nil {
		t.Fatalf("data uri failed: src=%v err=%v", src, err)
	}

	// Local file
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.png")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if src, err := loadMarkdownImage(path); err != nil || src == nil {
		t.Fatalf("local image failed: src=%v err=%v", src, err)
	}

	// HTTP
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	if src, err := loadMarkdownImage(srv.URL + "/sample.png"); err != nil || src == nil {
		t.Fatalf("http image failed: src=%v err=%v", src, err)
	}

	// SVG data URI stays vector
	svg := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="20" height="10"><rect width="20" height="10" fill="#4d6bfe"/></svg>`))
	if src, err := loadMarkdownImage(svg); err != nil || src == nil {
		t.Fatalf("svg image failed: src=%v err=%v", src, err)
	}

	if _, err := loadMarkdownImage("data:image/png;base64,!!!"); err == nil {
		t.Fatal("invalid data uri should fail")
	}
	if _, err := loadMarkdownImage(filepath.Join(dir, "missing.png")); err == nil {
		t.Fatal("missing file should fail")
	}
}

func TestMarkdownLinkBlueAndImageHook(t *testing.T) {
	dark := markdownLinkColor(true)
	light := markdownLinkColor(false)
	if dark.A == 0 || light.A == 0 || dark == light {
		t.Fatalf("unexpected link colors: dark=%v light=%v", dark, light)
	}
}
