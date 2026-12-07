package banner

import (
	"image"
	"image/color"
	"image/png"
	"os"

	xdraw "golang.org/x/image/draw"
)

// NewCanvas returns an opaque black RGBA image. Opaque matters: a transparent
// background would make previews and players blend the poster unpredictably.
func NewCanvas(width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	return img
}

func maxChannel(r, g, b uint8) uint8 {
	m := r
	if g > m {
		m = g
	}
	if b > m {
		m = b
	}
	return m
}

func clamp8(v float64) uint8 {
	switch {
	case v <= 0:
		return 0
	case v >= 255:
		return 255
	default:
		return uint8(v + 0.5)
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// blackenBelow forces near-black pixels to absolute RGB(0,0,0). On a
// transparent LED matrix this means the LEDs are fully off and the glass stays
// see-through instead of glowing dirty grey.
func blackenBelow(img *image.RGBA, threshold uint8) {
	for i := 0; i < len(img.Pix); i += 4 {
		if maxChannel(img.Pix[i], img.Pix[i+1], img.Pix[i+2]) < threshold {
			img.Pix[i] = 0
			img.Pix[i+1] = 0
			img.Pix[i+2] = 0
		}
		img.Pix[i+3] = 255
	}
}

func fitRect(width, height, srcWidth, srcHeight int) image.Rectangle {
	if srcWidth <= 0 || srcHeight <= 0 {
		return image.Rect(0, 0, width, height)
	}
	scale := float64(width) / float64(srcWidth)
	if v := float64(height) / float64(srcHeight); v < scale {
		scale = v
	}
	dw := int(float64(srcWidth)*scale + 0.5)
	dh := int(float64(srcHeight)*scale + 0.5)
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	x0 := (width - dw) / 2
	y0 := (height - dh) / 2
	return image.Rect(x0, y0, x0+dw, y0+dh)
}

// SavePNG writes an image to disk.
func SavePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}

	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := enc.Encode(f, img); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// SavePreview writes a nearest-neighbour upscale with a subtle pixel grid. It
// makes the 256x128 result readable on a normal monitor and hints at the LED
// pitch of the physical panel.
func SavePreview(path string, img *image.RGBA, scale int, grid, border color.RGBA) error {
	if scale < 1 {
		scale = 1
	}
	out := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx()*scale, img.Bounds().Dy()*scale))
	xdraw.NearestNeighbor.Scale(out, out.Bounds(), img, img.Bounds(), xdraw.Src, nil)

	w, h := out.Bounds().Dx(), out.Bounds().Dy()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x == 0 || y == 0 || x == w-1 || y == h-1 {
				out.SetRGBA(x, y, border)
				continue
			}
			if x%scale == 0 || y%scale == 0 {
				out.SetRGBA(x, y, grid)
			}
		}
	}
	return SavePNG(path, out)
}
