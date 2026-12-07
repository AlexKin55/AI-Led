package banner

import (
	"image"
	"math"
)

func gaussianKernel(radius int, sigma float64) []float64 {
	if radius < 1 {
		radius = 1
	}
	if sigma <= 0 {
		sigma = float64(radius) / 2.0
	}
	kernel := make([]float64, radius*2+1)
	var sum float64
	for i := -radius; i <= radius; i++ {
		v := math.Exp(-float64(i*i) / (2 * sigma * sigma))
		kernel[i+radius] = v
		sum += v
	}
	for i := range kernel {
		kernel[i] /= sum
	}
	return kernel
}

// blurRGBA performs a separable Gaussian blur on the RGB channels and keeps
// alpha fully opaque.
func blurRGBA(src *image.RGBA, radius int, sigma float64) *image.RGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	kernel := gaussianKernel(radius, sigma)
	tmp := make([]float32, w*h*3)

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var r, g, b float64
			for k := -radius; k <= radius; k++ {
				xx := x + k
				if xx < 0 {
					xx = 0
				} else if xx >= w {
					xx = w - 1
				}
				idx := y*src.Stride + xx*4
				wt := kernel[k+radius]
				r += float64(src.Pix[idx]) * wt
				g += float64(src.Pix[idx+1]) * wt
				b += float64(src.Pix[idx+2]) * wt
			}
			out := (y*w + x) * 3
			tmp[out] = float32(r)
			tmp[out+1] = float32(g)
			tmp[out+2] = float32(b)
		}
	}

	dst := NewCanvas(w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var r, g, b float64
			for k := -radius; k <= radius; k++ {
				yy := y + k
				if yy < 0 {
					yy = 0
				} else if yy >= h {
					yy = h - 1
				}
				idx := (yy*w + x) * 3
				wt := kernel[k+radius]
				r += float64(tmp[idx]) * wt
				g += float64(tmp[idx+1]) * wt
				b += float64(tmp[idx+2]) * wt
			}
			idx := y*dst.Stride + x*4
			dst.Pix[idx] = clamp8(r)
			dst.Pix[idx+1] = clamp8(g)
			dst.Pix[idx+2] = clamp8(b)
		}
	}
	return dst
}

// blurAlpha performs a separable Gaussian blur on an alpha mask.
func blurAlpha(src *image.Alpha, radius int, sigma float64) *image.Alpha {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	kernel := gaussianKernel(radius, sigma)
	tmp := make([]float32, w*h)

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var sum float64
			for k := -radius; k <= radius; k++ {
				xx := x + k
				if xx < 0 {
					xx = 0
				} else if xx >= w {
					xx = w - 1
				}
				sum += float64(src.Pix[y*src.Stride+xx]) * kernel[k+radius]
			}
			tmp[y*w+x] = float32(sum)
		}
	}

	dst := image.NewAlpha(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var sum float64
			for k := -radius; k <= radius; k++ {
				yy := y + k
				if yy < 0 {
					yy = 0
				} else if yy >= h {
					yy = h - 1
				}
				sum += float64(tmp[yy*w+x]) * kernel[k+radius]
			}
			dst.Pix[y*dst.Stride+x] = clamp8(sum)
		}
	}
	return dst
}
