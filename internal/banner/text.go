package banner

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Renderer lays out the icon and the Cyrillic text at the physical panel size.
type Renderer struct {
	settings Settings
	font     *opentype.Font
}

// NewRenderer parses the TTF font and validates the panel geometry.
func NewRenderer(settings Settings, fontData []byte) (*Renderer, error) {
	if settings.Width <= settings.Height {
		return nil, fmt.Errorf("width must be greater than height, got %dx%d", settings.Width, settings.Height)
	}
	f, err := opentype.Parse(fontData)
	if err != nil {
		return nil, fmt.Errorf("parse font: %w", err)
	}
	return &Renderer{settings: settings, font: f}, nil
}

type textBlock struct {
	face       font.Face
	lines      []string
	lineHeight int
	height     int
}

// renderText draws the neon headline/subline inside the horizontal pane that
// starts at paneX and is paneW pixels wide. The icon layout uses the right-hand
// pane next to the icon; the overlay layout passes the whole panel width so the
// text is centered across a full-bleed background image.
func (r *Renderer) renderText(spec Spec, paneX, paneW int) (*image.RGBA, error) {
	t := r.settings.Text
	width, height := r.settings.Width, r.settings.Height
	if paneW < t.MinPaneWidth {
		return nil, fmt.Errorf("text pane is too narrow: %d px", paneW)
	}

	pad := maxInt(t.MinPadding, int(float64(height)*t.PaddingRatio))
	maxW := paneW - 2*pad
	edge := maxInt(t.MinEdgeMargin, int(float64(height)*t.EdgeMarginRatio))
	headY := edge
	headH := int(float64(height) * t.HeadZoneRatio)
	subY := headY + headH + t.ZoneGap
	subH := height - subY - edge
	if subH < t.MinFontSize {
		return nil, fmt.Errorf("text pane is too short: %d px", height)
	}
	centerX := paneX + paneW/2

	layer := NewCanvas(width, height)

	headline, err := fitBlock(r.font, spec.Headline, maxW, headH, t.MaxLinesHeadline, t.MinFontSize, t.FallbackFontSize, t.LineHeightExtra)
	if err != nil {
		return nil, fmt.Errorf("layout headline: %w", err)
	}
	defer headline.face.Close()
	drawTextBlock(layer, headline, r.settings.Accent(spec), centerX, headY, headH)

	if strings.TrimSpace(spec.Subline) != "" {
		subline, err := fitBlock(r.font, spec.Subline, maxW, subH, t.MaxLinesSubline, t.MinFontSize, t.FallbackFontSize, t.LineHeightExtra)
		if err != nil {
			return nil, fmt.Errorf("layout subline: %w", err)
		}
		defer subline.face.Close()
		subColor, ok := ParseHexColor(t.SublineColor)
		if !ok {
			subColor = color.RGBA{R: 255, G: 255, B: 255, A: 255}
		}
		drawTextBlock(layer, subline, subColor, centerX, subY, subH)
	}

	// Soft neon halo around the letters.
	blurred := blurRGBA(layer, t.GlowRadius, t.GlowSigma)
	neon := NewCanvas(width, height)
	for i := 0; i < len(neon.Pix); i += 4 {
		r8 := clamp8(float64(layer.Pix[i]) + float64(blurred.Pix[i])*t.GlowWeight)
		g8 := clamp8(float64(layer.Pix[i+1]) + float64(blurred.Pix[i+1])*t.GlowWeight)
		b8 := clamp8(float64(layer.Pix[i+2]) + float64(blurred.Pix[i+2])*t.GlowWeight)
		if maxChannel(r8, g8, b8) < t.GlowThreshold {
			r8, g8, b8 = 0, 0, 0
		}
		neon.Pix[i], neon.Pix[i+1], neon.Pix[i+2] = r8, g8, b8
	}
	return neon, nil
}

func fitBlock(f *opentype.Font, text string, maxW, maxH, maxLines, minFontSize, fallbackFontSize, lineHeightExtra int) (*textBlock, error) {
	text = strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
	if text == "" {
		return nil, fmt.Errorf("empty text")
	}
	if maxLines < 1 {
		maxLines = 1
	}
	if maxH < minFontSize {
		return nil, fmt.Errorf("text area is too small: %d px", maxH)
	}

	var best *textBlock
	lo, hi := minFontSize, maxH
	for lo <= hi {
		size := (lo + hi) / 2
		face, err := opentype.NewFace(f, &opentype.FaceOptions{
			Size:    float64(size),
			DPI:     72,
			Hinting: font.HintingFull,
		})
		if err != nil {
			return nil, err
		}
		lines, lineH, totalH, ok := layoutText(face, text, maxW, maxH, maxLines, lineHeightExtra)
		if ok {
			if best != nil {
				_ = best.face.Close()
			}
			best = &textBlock{face: face, lines: lines, lineHeight: lineH, height: totalH}
			lo = size + 1
		} else {
			_ = face.Close()
			hi = size - 1
		}
	}

	if best != nil {
		return best, nil
	}

	// Pathologically long text: use the fallback face and ellipsize.
	face, err := opentype.NewFace(f, &opentype.FaceOptions{
		Size:    float64(fallbackFontSize),
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil, err
	}
	line := truncateToWidth(face, text, maxW)
	m := face.Metrics()
	lineH := (m.Ascent + m.Descent).Ceil() + lineHeightExtra
	if lineH < 1 {
		lineH = 1
	}
	return &textBlock{face: face, lines: []string{line}, lineHeight: lineH, height: lineH}, nil
}

func layoutText(face font.Face, text string, maxW, maxH, maxLines, lineHeightExtra int) ([]string, int, int, bool) {
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil, 0, 0, false
	}

	var lines []string
	current := ""
	for _, word := range words {
		if current == "" {
			current = word
			continue
		}
		candidate := current + " " + word
		if font.MeasureString(face, candidate).Ceil() <= maxW {
			current = candidate
			continue
		}
		lines = append(lines, current)
		current = word
	}
	if current != "" {
		lines = append(lines, current)
	}
	if len(lines) == 0 || len(lines) > maxLines {
		return nil, 0, 0, false
	}
	for _, line := range lines {
		if font.MeasureString(face, line).Ceil() > maxW {
			return nil, 0, 0, false
		}
	}

	m := face.Metrics()
	lineH := (m.Ascent + m.Descent).Ceil() + lineHeightExtra
	if lineH < 1 {
		lineH = 1
	}
	totalH := lineH * len(lines)
	if totalH > maxH {
		return nil, 0, 0, false
	}
	return lines, lineH, totalH, true
}

func drawTextBlock(dst *image.RGBA, block *textBlock, col color.Color, centerX, zoneY, zoneH int) {
	top := zoneY + (zoneH-block.height)/2
	if top < zoneY {
		top = zoneY
	}
	ascent := block.face.Metrics().Ascent.Ceil()
	src := image.NewUniform(col)
	for i, line := range block.lines {
		width := font.MeasureString(block.face, line).Ceil()
		x := centerX - width/2
		baseline := top + i*block.lineHeight + ascent
		d := font.Drawer{
			Dst:  dst,
			Src:  src,
			Face: block.face,
			Dot:  fixed.P(x, baseline),
		}
		d.DrawString(line)
	}
}

func truncateToWidth(face font.Face, text string, maxW int) string {
	if font.MeasureString(face, text).Ceil() <= maxW {
		return text
	}
	runes := []rune(text)
	for i := len(runes) - 1; i > 0; i-- {
		candidate := string(runes[:i]) + "…"
		if font.MeasureString(face, candidate).Ceil() <= maxW {
			return candidate
		}
	}
	return "…"
}
