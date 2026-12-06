//go:build windows

package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
)

//go:embed icon64.png
var customIconPNG []byte

// shelfIconICO returns the Shelf Windows .ico bytes, preferring the embedded
// custom icon64.png and falling back to the generated 3-bar Shelf icon.
func shelfIconICO() []byte {
	if len(customIconPNG) > 0 {
		return wrapPNGAsICO(customIconPNG, 64)
	}
	return fallbackShelfIconICO()
}

// fallbackShelfIconICO generates a crisp 32x32 PNG-encoded Windows .ico for the Shelf tray icon.
func fallbackShelfIconICO() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	bg := color.NRGBA{R: 18, G: 18, B: 17, A: 255}       // #121211
	border := color.NRGBA{R: 51, G: 51, B: 46, A: 255}   // #33332e
	accent := color.NRGBA{R: 255, G: 106, B: 44, A: 255} // #ff6a2c
	bar := color.NRGBA{R: 236, G: 234, B: 228, A: 255}   // #eceae4

	// Rounded square background with 1px subtle border.
	const r = 7
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if insideRoundedRect(x, y, size, size, r) {
				if !insideRoundedRect(x-1, y-1, size-2, size-2, r-1) {
					img.SetNRGBA(x, y, border)
				} else {
					img.SetNRGBA(x, y, bg)
				}
			}
		}
	}

	// Three horizontal shelf bars (top bar in burnt orange, lower two in warm cream).
	drawBar(img, 7, 9, 18, 3, accent)
	drawBar(img, 7, 15, 18, 3, bar)
	drawBar(img, 7, 21, 18, 3, bar)

	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)
	return wrapPNGAsICO(pngBuf.Bytes(), size)
}

// wrapPNGAsICO wraps raw PNG bytes in a standard 1-image ICO container.
func wrapPNGAsICO(pngBytes []byte, size byte) []byte {
	var ico bytes.Buffer
	_ = binary.Write(&ico, binary.LittleEndian, uint16(0)) // reserved
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1)) // type: icon
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1)) // count: 1

	ico.WriteByte(size)                                                // width
	ico.WriteByte(size)                                                // height
	ico.WriteByte(0)                                                   // color palette
	ico.WriteByte(0)                                                   // reserved
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1))             // color planes
	_ = binary.Write(&ico, binary.LittleEndian, uint16(32))            // bits per pixel
	_ = binary.Write(&ico, binary.LittleEndian, uint32(len(pngBytes))) // image size
	_ = binary.Write(&ico, binary.LittleEndian, uint32(6+16))          // offset
	ico.Write(pngBytes)
	return ico.Bytes()
}

func insideRoundedRect(x, y, w, h, r int) bool {
	if x < 0 || y < 0 || x >= w || y >= h {
		return false
	}
	dx, dy := 0, 0
	if x < r {
		dx = r - x
	} else if x >= w-r {
		dx = x - (w - r - 1)
	}
	if y < r {
		dy = r - y
	} else if y >= h-r {
		dy = y - (h - r - 1)
	}
	return dx*dx+dy*dy <= r*r
}

func drawBar(img *image.NRGBA, x0, y0, w, h int, c color.NRGBA) {
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
}
