package banner

import (
	"image/color"
	"math"

	"ledgen/internal/config"
)

// Settings contains all rendering knobs that come from config.json.
type Settings struct {
	Width               int
	Height              int
	PreviewScale        int
	GridColor           color.RGBA
	BorderColor         color.RGBA
	DefaultAccent       string
	DefaultArtPrompt    string
	MinAccentBrightness uint8

	Icon    IconSettings
	Text    TextSettings
	Offline OfflineSettings
}

type IconSettings struct {
	BlackThreshold     uint8
	Contrast           float64
	PostScaleThreshold uint8
	CellRatio          float64
}

type TextSettings struct {
	SublineColor        string
	MinPaneWidth        int
	PaddingRatio        float64
	MinPadding          int
	EdgeMarginRatio     float64
	MinEdgeMargin       int
	HeadZoneRatio       float64
	ZoneGap             int
	MaxLinesHeadline    int
	MaxLinesSubline     int
	GlowRadius          int
	GlowSigma           float64
	GlowWeight          float64
	GlowThreshold       uint8
	FinalBlackThreshold uint8
	MinFontSize         int
	FallbackFontSize    int
	LineHeightExtra     int
}

type OfflineSettings struct {
	AccentPalette []string
	HeadlineWords int
	SublineWords  int
	SkipWords     []string
	StopWords     []string
	Icon          OfflineIconSettings
}

type OfflineIconSettings struct {
	RingRadiusRatio        float64
	RingThicknessRatio     float64
	RayCount               int
	LongRayInnerRatio      float64
	LongRayOuterRatio      float64
	LongRayThicknessRatio  float64
	ShortRayInnerRatio     float64
	ShortRayOuterRatio     float64
	ShortRayThicknessRatio float64
	CenterRadiusRatio      float64
	GlowRadiusRatio        float64
	GlowSigmaRatio         float64
	GlowWeight             float64
	HotCore                float64
	MinVisible             float64
	BlackThreshold         uint8
}

// SettingsFromConfig maps the JSON config to banner settings.
func SettingsFromConfig(r config.Render) Settings {
	return Settings{
		Width:               r.Width,
		Height:              r.Height,
		PreviewScale:        r.PreviewScale,
		GridColor:           config.RGB(r.GridRGB),
		BorderColor:         config.RGB(r.BorderRGB),
		DefaultAccent:       r.DefaultAccent,
		DefaultArtPrompt:    r.DefaultArtPrompt,
		MinAccentBrightness: r.MinAccentBrightness,
		Icon: IconSettings{
			BlackThreshold:     r.Icon.BlackThreshold,
			Contrast:           r.Icon.Contrast,
			PostScaleThreshold: r.Icon.PostScaleThreshold,
			CellRatio:          r.Icon.CellRatio,
		},
		Text: TextSettings{
			SublineColor:        r.Text.SublineColor,
			MinPaneWidth:        r.Text.MinPaneWidth,
			PaddingRatio:        r.Text.PaddingRatio,
			MinPadding:          r.Text.MinPadding,
			EdgeMarginRatio:     r.Text.EdgeMarginRatio,
			MinEdgeMargin:       r.Text.MinEdgeMargin,
			HeadZoneRatio:       r.Text.HeadZoneRatio,
			ZoneGap:             r.Text.ZoneGap,
			MaxLinesHeadline:    r.Text.MaxLinesHeadline,
			MaxLinesSubline:     r.Text.MaxLinesSubline,
			GlowRadius:          r.Text.GlowRadius,
			GlowSigma:           r.Text.GlowSigma,
			GlowWeight:          r.Text.GlowWeight,
			GlowThreshold:       r.Text.GlowThreshold,
			FinalBlackThreshold: r.Text.FinalBlackThreshold,
			MinFontSize:         r.Text.MinFontSize,
			FallbackFontSize:    r.Text.FallbackFontSize,
			LineHeightExtra:     r.Text.LineHeightExtra,
		},
		Offline: OfflineSettings{
			AccentPalette: append([]string(nil), r.Offline.AccentPalette...),
			HeadlineWords: r.Offline.HeadlineWords,
			SublineWords:  r.Offline.SublineWords,
			SkipWords:     append([]string(nil), r.Offline.SkipWords...),
			StopWords:     append([]string(nil), r.Offline.StopWords...),
			Icon: OfflineIconSettings{
				RingRadiusRatio:        r.Offline.Icon.RingRadiusRatio,
				RingThicknessRatio:     r.Offline.Icon.RingThicknessRatio,
				RayCount:               r.Offline.Icon.RayCount,
				LongRayInnerRatio:      r.Offline.Icon.LongRayInnerRatio,
				LongRayOuterRatio:      r.Offline.Icon.LongRayOuterRatio,
				LongRayThicknessRatio:  r.Offline.Icon.LongRayThicknessRatio,
				ShortRayInnerRatio:     r.Offline.Icon.ShortRayInnerRatio,
				ShortRayOuterRatio:     r.Offline.Icon.ShortRayOuterRatio,
				ShortRayThicknessRatio: r.Offline.Icon.ShortRayThicknessRatio,
				CenterRadiusRatio:      r.Offline.Icon.CenterRadiusRatio,
				GlowRadiusRatio:        r.Offline.Icon.GlowRadiusRatio,
				GlowSigmaRatio:         r.Offline.Icon.GlowSigmaRatio,
				GlowWeight:             r.Offline.Icon.GlowWeight,
				HotCore:                r.Offline.Icon.HotCore,
				MinVisible:             r.Offline.Icon.MinVisible,
				BlackThreshold:         r.Offline.Icon.BlackThreshold,
			},
		},
	}
}

// Accent resolves the banner accent color with configured fallbacks.
func (s Settings) Accent(spec Spec) color.RGBA {
	if c, ok := ParseHexColor(spec.AccentHex); ok && maxChannel(c.R, c.G, c.B) >= s.MinAccentBrightness {
		return c
	}
	if c, ok := ParseHexColor(s.DefaultAccent); ok {
		return c
	}
	return color.RGBA{R: 0, G: 255, B: 255, A: 255}
}

// IconSize returns the icon cell size derived from the panel height.
func (s Settings) IconSize() int {
	size := int(math.Round(float64(s.Height) * s.Icon.CellRatio))
	if size < 1 {
		size = 1
	}
	if size > s.Height {
		size = s.Height
	}
	return size
}
