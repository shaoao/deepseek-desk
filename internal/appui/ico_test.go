package appui

import (
	"encoding/binary"
	"testing"
)

func TestDecodeICO32BPP(t *testing.T) {
	// Build a minimal 2x2 32bpp ICO (BMP payload, bottom-up BGRA).
	w, h := 2, 2
	pix := []byte{
		0, 0, 255, 255, 0, 255, 0, 255, // bottom row: red, green
		255, 0, 0, 255, 255, 255, 255, 255, // top row: blue, white
	}
	mask := []byte{0, 0, 0, 0, 0, 0, 0, 0}
	dib := make([]byte, 40+len(pix)+len(mask))
	binary.LittleEndian.PutUint32(dib[0:4], 40)
	binary.LittleEndian.PutUint32(dib[4:8], uint32(w))
	binary.LittleEndian.PutUint32(dib[8:12], uint32(h*2))
	binary.LittleEndian.PutUint16(dib[12:14], 1)
	binary.LittleEndian.PutUint16(dib[14:16], 32)
	copy(dib[40:], pix)
	copy(dib[40+len(pix):], mask)

	ico := make([]byte, 6+16+len(dib))
	binary.LittleEndian.PutUint16(ico[2:4], 1)
	binary.LittleEndian.PutUint16(ico[4:6], 1)
	ico[6] = 2
	ico[7] = 2
	binary.LittleEndian.PutUint16(ico[12:14], 32)
	binary.LittleEndian.PutUint32(ico[14:18], uint32(len(dib)))
	binary.LittleEndian.PutUint32(ico[18:22], 22)
	copy(ico[22:], dib)

	img, err := decodeICO(ico)
	if err != nil {
		t.Fatalf("decodeICO: %v", err)
	}
	if img.Bounds().Dx() != 2 || img.Bounds().Dy() != 2 {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	// Top-left pixel should be blue (BGRA 255,0,0).
	r, g, b, a := img.At(0, 0).RGBA()
	if r>>8 != 0 || g>>8 != 0 || b>>8 != 255 || a>>8 != 255 {
		t.Fatalf("top-left = %d,%d,%d,%d", r>>8, g>>8, b>>8, a>>8)
	}
}
