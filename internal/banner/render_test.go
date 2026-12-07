package banner

import (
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
