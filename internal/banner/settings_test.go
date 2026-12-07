package banner

import "image/color"

// testSettings mirrors config/config.json and keeps unit tests independent of
// the JSON file itself.
func testSettings() Settings {
	return Settings{
		Width:               256,
		Height:              128,
		PreviewScale:        4,
		GridColor:           color.RGBA{R: 34, G: 38, B: 42, A: 255},
		BorderColor:         color.RGBA{R: 70, G: 74, B: 80, A: 255},
		DefaultAccent:       "#00FFFF",
		DefaultArtPrompt:    "неоновая иконка на чёрном фоне",
		MinAccentBrightness: 80,
		Icon: IconSettings{
			BlackThreshold:     40,
			Contrast:           1.25,
			PostScaleThreshold: 12,
			CellRatio:          1.0,
		},
		Text: TextSettings{
			SublineColor:        "#FFFFFF",
			MinPaneWidth:        24,
			PaddingRatio:        0.0416666667,
			MinPadding:          4,
			EdgeMarginRatio:     0.03125,
			MinEdgeMargin:       2,
			HeadZoneRatio:       0.52,
			ZoneGap:             2,
			MaxLinesHeadline:    2,
			MaxLinesSubline:     2,
			GlowRadius:          5,
			GlowSigma:           4.0,
			GlowWeight:          0.95,
			GlowThreshold:       15,
			FinalBlackThreshold: 15,
			MinFontSize:         5,
			FallbackFontSize:    6,
			LineHeightExtra:     1,
		},
		Offline: OfflineSettings{
			AccentPalette: []string{"#00FFFF", "#FF2A85", "#FFD700", "#7CFF00", "#FF6B00"},
			HeadlineWords: 3,
			SublineWords:  2,
			SkipWords:     []string{"сделай", "акцию", "акция", "скидка", "предложение", "предлагаем", "новинка"},
			StopWords:     []string{"за", "в", "на", "и", "с", "по", "для", "от", "до"},
			Icon: OfflineIconSettings{
				RingRadiusRatio:        0.53,
				RingThicknessRatio:     0.052,
				RayCount:               8,
				LongRayInnerRatio:      0.30,
				LongRayOuterRatio:      0.80,
				LongRayThicknessRatio:  0.060,
				ShortRayInnerRatio:     0.40,
				ShortRayOuterRatio:     0.68,
				ShortRayThicknessRatio: 0.042,
				CenterRadiusRatio:      0.075,
				GlowRadiusRatio:        0.16,
				GlowSigmaRatio:         0.11,
				GlowWeight:             1.10,
				HotCore:                0.60,
				MinVisible:             0.035,
				BlackThreshold:         10,
			},
		},
	}
}
