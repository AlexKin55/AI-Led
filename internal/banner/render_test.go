package banner

import (
	"image"
	"image/color"
	"testing"

	"ledgen/assets"
)

func TestSceneHasStrictBlackBackground(t *testing.T) {
	settings := testSettings()
	renderer, err := NewRenderer(settings, assets.MontserratExtraBold)
	if err != nil {
		t.Fatal(err)
	}
	spec := Spec{
		Headline:  "КОФЕ И КРУАССАН",
		Subline:   "350 РУБЛЕЙ",
		AccentHex: "#FFD700",
	}
	icon := ProceduralNeonIcon(settings.IconSize(), settings.Accent(spec), settings.Offline.Icon)
	scene, err := renderer.Build(spec, icon)
	if err != nil {
		t.Fatal(err)
	}
	frame := scene.Still()
	if frame.Bounds().Dx() != settings.Width || frame.Bounds().Dy() != settings.Height {
		t.Fatalf("unexpected frame size: %v", frame.Bounds())
	}

	textPixels := 0
	for y := 0; y < frame.Bounds().Dy(); y++ {
		for x := 0; x < frame.Bounds().Dx(); x++ {
			i := y*frame.Stride + x*4
			m := maxChannel(frame.Pix[i], frame.Pix[i+1], frame.Pix[i+2])
			if m == 0 {
				continue
			}
			if m < settings.Text.FinalBlackThreshold {
				t.Fatalf("dirty background pixel at (%d,%d): %d", x, y, m)
			}
			if x >= settings.IconSize() {
				textPixels++
			}
		}
	}
	if textPixels == 0 {
		t.Fatal("text pane is empty")
	}
}

func TestBuildFullScalesGeneratedBannerToPanel(t *testing.T) {
	settings := testSettings()
	renderer, err := NewRenderer(settings, assets.MontserratExtraBold)
	if err != nil {
		t.Fatal(err)
	}

	src := image.NewRGBA(image.Rect(0, 0, 20, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 20; x++ {
			src.SetRGBA(x, y, color.RGBA{R: 255, G: 40, B: 180, A: 255})
		}
	}

	scene, err := renderer.BuildFull(src)
	if err != nil {
		t.Fatal(err)
	}
	frame := scene.Still()
	if frame.Bounds().Dx() != settings.Width || frame.Bounds().Dy() != settings.Height {
		t.Fatalf("unexpected frame size: %v", frame.Bounds())
	}
	lit := 0
	for i := 0; i < len(frame.Pix); i += 4 {
		if maxChannel(frame.Pix[i], frame.Pix[i+1], frame.Pix[i+2]) >= settings.Text.FinalBlackThreshold {
			lit++
		}
	}
	if lit == 0 {
		t.Fatal("generated banner is empty")
	}
}

func TestBuildFullSupportsVerticalPanel(t *testing.T) {
	settings := testSettings()
	settings.Width, settings.Height = 128, 256

	src := image.NewRGBA(image.Rect(0, 0, 10, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 10; x++ {
			src.SetRGBA(x, y, color.RGBA{R: 20, G: 255, B: 200, A: 255})
		}
	}

	scene, err := NewFullRenderer(settings).BuildFull(src)
	if err != nil {
		t.Fatal(err)
	}
	if b := scene.Still().Bounds(); b.Dx() != 128 || b.Dy() != 256 {
		t.Fatalf("unexpected frame size: %v", b)
	}
}
