package appui

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
)

// decodeICO decodes a Windows .ico file into an image.Image. Favicons served
// by cdn.deepseek.com/site-icons are often raw ICO resources with a generic
// content type, which the stdlib image decoders do not understand.
func decodeICO(data []byte) (image.Image, error) {
	if len(data) < 6 || binary.LittleEndian.Uint16(data[0:2]) != 0 || binary.LittleEndian.Uint16(data[2:4]) != 1 {
		return nil, errors.New("not an ico")
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	if count <= 0 {
		return nil, errors.New("empty ico")
	}
	bestOff, bestSize := -1, 0
	bestScore := -1
	for i := 0; i < count; i++ {
		off := 6 + i*16
		if off+16 > len(data) {
			break
		}
		w := int(data[off])
		if w == 0 {
			w = 256
		}
		h := int(data[off+1])
		if h == 0 {
			h = 256
		}
		bpp := int(binary.LittleEndian.Uint16(data[off+6 : off+8]))
		size := int(binary.LittleEndian.Uint32(data[off+8 : off+12]))
		imgOff := int(binary.LittleEndian.Uint32(data[off+12 : off+16]))
		if imgOff < 0 || size <= 0 || imgOff+size > len(data) {
			continue
		}
		score := w*h*16 + bpp
		if score > bestScore {
			bestScore = score
			bestOff, bestSize = imgOff, size
		}
	}
	if bestOff < 0 {
		return nil, errors.New("ico has no valid image")
	}
	payload := data[bestOff : bestOff+bestSize]
	if len(payload) >= 8 && bytes.Equal(payload[:8], []byte("\x89PNG\r\n\x1a\n")) {
		return png.Decode(bytes.NewReader(payload))
	}
	return decodeICODIB(payload)
}

func decodeICODIB(p []byte) (image.Image, error) {
	if len(p) < 40 {
		return nil, errors.New("short dib")
	}
	hdr := int(binary.LittleEndian.Uint32(p[0:4]))
	if hdr < 40 || hdr > len(p) {
		return nil, errors.New("bad dib header")
	}
	w := int(int32(binary.LittleEndian.Uint32(p[4:8])))
	hRaw := int(int32(binary.LittleEndian.Uint32(p[8:12])))
	bpp := int(binary.LittleEndian.Uint16(p[14:16]))
	comp := binary.LittleEndian.Uint32(p[16:20])
	colors := int(binary.LittleEndian.Uint32(p[32:36]))
	if w <= 0 || hRaw == 0 || bpp == 0 {
		return nil, errors.New("bad dib size")
	}
	topDown := hRaw < 0
	h := hRaw
	if h < 0 {
		h = -h
	}
	// In ICO resources biHeight covers the XOR bitmap and the AND mask.
	if h >= 2 {
		h /= 2
	}
	if comp != 0 && comp != 3 {
		return nil, errors.New("unsupported dib compression")
	}
	if bpp <= 8 {
		if colors == 0 {
			colors = 1 << bpp
		}
		if colors > 256 {
			colors = 256
		}
	} else {
		colors = 0
	}
	palOff := hdr
	pixOff := hdr + colors*4
	stride := ((w*bpp + 31) / 32) * 4
	if pixOff < 0 || pixOff+stride*h > len(p) {
		return nil, errors.New("truncated dib pixels")
	}
	pal := make([][4]uint8, colors)
	for i := 0; i < colors; i++ {
		o := palOff + i*4
		if o+4 > len(p) {
			break
		}
		pal[i] = [4]uint8{p[o+2], p[o+1], p[o], 255}
	}
	maskStride := ((w + 31) / 32) * 4
	maskOff := pixOff + stride*h
	hasMask := maskOff+maskStride*h <= len(p)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	anyAlpha := false
	for row := 0; row < h; row++ {
		srcRow := row
		if !topDown {
			srcRow = h - 1 - row
		}
		base := pixOff + srcRow*stride
		for x := 0; x < w; x++ {
			var r, g, b, a uint8 = 0, 0, 0, 255
			switch bpp {
			case 32:
				o := base + x*4
				b, g, r, a = p[o], p[o+1], p[o+2], p[o+3]
			case 24:
				o := base + x*3
				b, g, r = p[o], p[o+1], p[o+2]
			case 8:
				idx := int(p[base+x])
				if idx < len(pal) {
					r, g, b = pal[idx][0], pal[idx][1], pal[idx][2]
				}
			case 4:
				v := p[base+x/2]
				idx := int(v >> 4)
				if x%2 == 1 {
					idx = int(v & 0x0f)
				}
				if idx < len(pal) {
					r, g, b = pal[idx][0], pal[idx][1], pal[idx][2]
				}
			case 1:
				idx := int((p[base+x/8] >> (7 - uint(x%8))) & 1)
				if idx < len(pal) {
					r, g, b = pal[idx][0], pal[idx][1], pal[idx][2]
				}
			default:
				return nil, errors.New("unsupported dib depth")
			}
			if a > 0 {
				anyAlpha = true
			}
			img.SetNRGBA(x, row, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	// Some 32-bit icons leave the alpha channel zero and rely on the AND mask.
	if !anyAlpha && hasMask && bpp == 32 {
		for row := 0; row < h; row++ {
			srcRow := row
			if !topDown {
				srcRow = h - 1 - row
			}
			mb := maskOff + srcRow*maskStride
			for x := 0; x < w; x++ {
				transparent := (p[mb+x/8]>>(7-uint(x%8)))&1 == 1
				c := img.NRGBAAt(x, row)
				if transparent {
					c.A = 0
				} else {
					c.A = 255
				}
				img.SetNRGBA(x, row, c)
			}
		}
	}
	return img, nil
}
