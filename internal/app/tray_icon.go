package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"runtime"
)

// trayIconPNG generates a crisp 32x32 monochrome camera-viewfinder icon PNG.
// When recording is true, a sharp red indicator dot is drawn at the top-right.
// When macOS non-recording template mode is used, ink is solid black on transparent.
func trayIconPNG(recording bool) []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	ink := color.NRGBA{R: 250, G: 250, B: 250, A: 255}
	if runtime.GOOS == "darwin" && !recording {
		ink = color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	}

	fillRect := func(x0, y0, x1, y1 int, c color.NRGBA) {
		for y := max(0, y0); y < min(size, y1); y++ {
			for x := max(0, x0); x < min(size, x1); x++ {
				img.SetNRGBA(x, y, c)
			}
		}
	}

	// Outer subtle rounded viewfinder corners (monochrome brackets)
	// Top-left bracket
	fillRect(4, 4, 12, 7, ink)
	fillRect(4, 4, 7, 12, ink)
	// Top-right bracket
	if !recording {
		fillRect(20, 4, 28, 7, ink)
		fillRect(25, 4, 28, 12, ink)
	}
	// Bottom-left bracket
	fillRect(4, 25, 12, 28, ink)
	fillRect(4, 20, 7, 28, ink)
	// Bottom-right bracket
	fillRect(20, 25, 28, 28, ink)
	fillRect(25, 20, 28, 28, ink)

	// Center lens ring / aperture dot
	for y := 10; y <= 22; y++ {
		for x := 10; x <= 22; x++ {
			dx := float64(x) - 16.0
			dy := float64(y) - 16.0
			d2 := dx*dx + dy*dy
			if d2 >= 12.0 && d2 <= 28.0 {
				img.SetNRGBA(x, y, ink)
			} else if d2 <= 4.5 {
				img.SetNRGBA(x, y, ink)
			}
		}
	}

	// Recording indicator dot at top-right
	if recording {
		red := color.NRGBA{R: 239, G: 68, B: 68, A: 255}
		for y := 2; y <= 13; y++ {
			for x := 19; x <= 30; x++ {
				dx := float64(x) - 24.5
				dy := float64(y) - 7.5
				if dx*dx+dy*dy <= 22.0 {
					img.SetNRGBA(x, y, red)
				}
			}
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
