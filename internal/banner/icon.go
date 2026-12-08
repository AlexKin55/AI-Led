package banner

import (
	"image"

	stddraw "image/draw"

	xdraw "golang.org/x/image/draw"
)

// cleanNeon clamps near-black pixels to RGB(0,0,0), scales the remaining neon
// by the configured contrast and forces alpha to opaque. Art generators return
// JPEGs without alpha, so forcing alpha is defensive.
func cleanNeon(img *image.RGBA, settings IconSettings) {
	for i := 0; i < len(img.Pix); i += 4 {
		r, g, blue := img.Pix[i], img.Pix[i+1], img.Pix[i+2]
		if maxChannel(r, g, blue) < settings.BlackThreshold {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2] = 0, 0, 0
		} else {
			img.Pix[i] = clamp8(float64(r) * settings.Contrast)
			img.Pix[i+1] = clamp8(float64(g) * settings.Contrast)
			img.Pix[i+2] = clamp8(float64(blue) * settings.Contrast)
		}
		img.Pix[i+3] = 255
	}
}

// PostProcessIcon prepares a generated image for a transparent LED matrix:
//  1. pixels below icon.black_threshold become exactly RGB(0,0,0);
//  2. the remaining neon is multiplied by icon.contrast;
//  3. the image is scaled proportionally into a square icon cell;
//  4. interpolation halos below icon.post_scale_threshold are clipped to black.
func PostProcessIcon(src image.Image, size int, settings IconSettings) *image.RGBA {
	if src == nil {
		return NewCanvas(size, size)
	}
	b := src.Bounds()
	tmp := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	stddraw.Draw(tmp, tmp.Bounds(), src, b.Min, stddraw.Src)

	cleanNeon(tmp, settings)

	dst := NewCanvas(size, size)
	rect := fitRect(size, size, tmp.Bounds().Dx(), tmp.Bounds().Dy())
	xdraw.CatmullRom.Scale(dst, rect, tmp, tmp.Bounds(), xdraw.Src, nil)
	blackenBelow(dst, settings.PostScaleThreshold)
	return dst
}

// PostProcessFull prepares a generated image that already contains the banner
// text. Unlike an icon it is scaled to the whole panel instead of a square cell,
// so the aspect ratio of the generated image should match the screen.
func PostProcessFull(src image.Image, width, height int, settings IconSettings) *image.RGBA {
	if src == nil {
		return NewCanvas(width, height)
	}
	b := src.Bounds()
	tmp := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	stddraw.Draw(tmp, tmp.Bounds(), src, b.Min, stddraw.Src)

	cleanNeon(tmp, settings)

	dst := NewCanvas(width, height)
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), tmp, tmp.Bounds(), xdraw.Src, nil)
	blackenBelow(dst, settings.PostScaleThreshold)
	return dst
}
