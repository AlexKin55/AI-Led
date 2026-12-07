package banner

import (
	"image"
	"image/color"
	"math"
)

// ProceduralNeonIcon draws a glowing spark/star. It is used when
// "offline": true so the full image/video pipeline can be exercised without
// cloud credentials.
func ProceduralNeonIcon(size int, accent color.RGBA, settings OfflineIconSettings) image.Image {
	mask := image.NewAlpha(image.Rect(0, 0, size, size))
	c := float64(size) / 2

	strokeCircle(mask, c, c, c*settings.RingRadiusRatio, c*settings.RingThicknessRatio)

	rayCount := settings.RayCount
	if rayCount < 1 {
		rayCount = 1
	}
	for i := 0; i < rayCount; i++ {
		angle := -math.Pi/2 + float64(i)*2*math.Pi/float64(rayCount)
		inner := c * settings.LongRayInnerRatio
		outer := c * settings.LongRayOuterRatio
		thickness := c * settings.LongRayThicknessRatio
		if i%2 == 1 {
			inner = c * settings.ShortRayInnerRatio
			outer = c * settings.ShortRayOuterRatio
			thickness = c * settings.ShortRayThicknessRatio
		}
		x0 := c + math.Cos(angle)*inner
		y0 := c + math.Sin(angle)*inner
		x1 := c + math.Cos(angle)*outer
		y1 := c + math.Sin(angle)*outer
		strokeSegment(mask, x0, y0, x1, y1, thickness)
	}
	fillCircle(mask, c, c, c*settings.CenterRadiusRatio)

	glowRadius := maxInt(2, int(c*settings.GlowRadiusRatio))
	glow := blurAlpha(mask, glowRadius, c*settings.GlowSigmaRatio)
	out := NewCanvas(size, size)

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			core := float64(mask.AlphaAt(x, y).A) / 255
			gl := float64(glow.AlphaAt(x, y).A) / 255
			v := core + gl*settings.GlowWeight
			if v < settings.MinVisible {
				continue
			}
			hot := core * settings.HotCore
			r := float64(accent.R)*(1-hot) + 255*hot
			g := float64(accent.G)*(1-hot) + 255*hot
			b := float64(accent.B)*(1-hot) + 255*hot
			f := math.Min(1, v)
			idx := y*out.Stride + x*4
			out.Pix[idx] = clamp8(r * f)
			out.Pix[idx+1] = clamp8(g * f)
			out.Pix[idx+2] = clamp8(b * f)
		}
	}
	blackenBelow(out, settings.BlackThreshold)
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func strokeSegment(mask *image.Alpha, x0, y0, x1, y1, thickness float64) {
	half := thickness / 2
	minX := int(math.Floor(math.Min(x0, x1) - half - 2))
	maxX := int(math.Ceil(math.Max(x0, x1) + half + 2))
	minY := int(math.Floor(math.Min(y0, y1) - half - 2))
	maxY := int(math.Ceil(math.Max(y0, y1) + half + 2))
	b := mask.Bounds()

	for y := minY; y <= maxY; y++ {
		if y < b.Min.Y || y >= b.Max.Y {
			continue
		}
		for x := minX; x <= maxX; x++ {
			if x < b.Min.X || x >= b.Max.X {
				continue
			}
			d := pointSegmentDistance(float64(x)+0.5, float64(y)+0.5, x0, y0, x1, y1)
			a := clamp01((half + 0.75 - d) / 1.5)
			if a <= 0 {
				continue
			}
			putAlpha(mask, x, y, uint8(a*255))
		}
	}
}

func strokeCircle(mask *image.Alpha, cx, cy, radius, thickness float64) {
	half := thickness / 2
	minX := int(math.Floor(cx - radius - half - 2))
	maxX := int(math.Ceil(cx + radius + half + 2))
	minY := int(math.Floor(cy - radius - half - 2))
	maxY := int(math.Ceil(cy + radius + half + 2))
	b := mask.Bounds()

	for y := minY; y <= maxY; y++ {
		if y < b.Min.Y || y >= b.Max.Y {
			continue
		}
		for x := minX; x <= maxX; x++ {
			if x < b.Min.X || x >= b.Max.X {
				continue
			}
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			d := math.Abs(math.Hypot(dx, dy) - radius)
			a := clamp01((half + 0.75 - d) / 1.5)
			if a <= 0 {
				continue
			}
			putAlpha(mask, x, y, uint8(a*255))
		}
	}
}

func fillCircle(mask *image.Alpha, cx, cy, radius float64) {
	minX := int(math.Floor(cx - radius - 2))
	maxX := int(math.Ceil(cx + radius + 2))
	minY := int(math.Floor(cy - radius - 2))
	maxY := int(math.Ceil(cy + radius + 2))
	b := mask.Bounds()

	for y := minY; y <= maxY; y++ {
		if y < b.Min.Y || y >= b.Max.Y {
			continue
		}
		for x := minX; x <= maxX; x++ {
			if x < b.Min.X || x >= b.Max.X {
				continue
			}
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			a := clamp01(radius + 0.5 - math.Hypot(dx, dy))
			if a <= 0 {
				continue
			}
			putAlpha(mask, x, y, uint8(a*255))
		}
	}
}

func putAlpha(mask *image.Alpha, x, y int, a uint8) {
	if a < 1 {
		return
	}
	idx := y*mask.Stride + x
	if mask.Pix[idx] < a {
		mask.Pix[idx] = a
	}
}

func pointSegmentDistance(px, py, x0, y0, x1, y1 float64) float64 {
	dx := x1 - x0
	dy := y1 - y0
	if dx == 0 && dy == 0 {
		return math.Hypot(px-x0, py-y0)
	}
	t := ((px-x0)*dx + (py-y0)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(px-(x0+t*dx), py-(y0+t*dy))
}
