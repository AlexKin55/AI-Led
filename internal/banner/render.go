package banner

import (
	"fmt"
	"image"
	stddraw "image/draw"
)

// Scene keeps the static icon and the neon text on separate layers. The video
// exporter can then pulse only the neon, leaving the generated icon steady.
type Scene struct {
	Width          int
	Height         int
	Base           *image.RGBA
	Neon           *image.RGBA
	finalThreshold uint8
}

// Build composes the icon and renders the neon text layer.
func (r *Renderer) Build(spec Spec, icon image.Image) (*Scene, error) {
	if icon == nil {
		return nil, fmt.Errorf("icon image is nil")
	}

	width, height := r.settings.Width, r.settings.Height
	base := NewCanvas(width, height)
	iconSize := r.settings.IconSize()
	iconCell := PostProcessIcon(icon, iconSize, r.settings.Icon)
	y0 := (height - iconSize) / 2
	stddraw.Draw(base, image.Rect(0, y0, iconSize, y0+iconSize), iconCell, image.Point{}, stddraw.Src)

	neon, err := r.renderText(spec)
	if err != nil {
		return nil, err
	}
	return &Scene{
		Width:          width,
		Height:         height,
		Base:           base,
		Neon:           neon,
		finalThreshold: r.settings.Text.FinalBlackThreshold,
	}, nil
}

// Frame composites the two layers at the requested neon brightness. A final
// threshold keeps every non-emitting pixel at exactly RGB(0,0,0).
func (s *Scene) Frame(pulse float64) *image.RGBA {
	if pulse < 0 {
		pulse = 0
	}
	out := NewCanvas(s.Width, s.Height)
	for i := 0; i < len(out.Pix); i += 4 {
		r8 := clamp8(float64(s.Base.Pix[i]) + float64(s.Neon.Pix[i])*pulse)
		g8 := clamp8(float64(s.Base.Pix[i+1]) + float64(s.Neon.Pix[i+1])*pulse)
		b8 := clamp8(float64(s.Base.Pix[i+2]) + float64(s.Neon.Pix[i+2])*pulse)
		if maxChannel(r8, g8, b8) < s.finalThreshold {
			r8, g8, b8 = 0, 0, 0
		}
		out.Pix[i], out.Pix[i+1], out.Pix[i+2] = r8, g8, b8
	}
	return out
}

// Still returns the brightest frame (pulse = 1.0).
func (s *Scene) Still() *image.RGBA {
	return s.Frame(1.0)
}
