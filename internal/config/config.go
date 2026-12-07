package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"strconv"
	"strings"
	"time"
)

// DefaultPath is used when no config path is passed on the command line.
const DefaultPath = "config/config.json"

// Duration allows human-readable values such as "1.5s" in JSON.
type Duration time.Duration

// Std returns the standard library duration.
func (d Duration) Std() time.Duration {
	return time.Duration(d)
}

// Seconds returns the duration in seconds.
func (d Duration) Seconds() float64 {
	return time.Duration(d).Seconds()
}

// UnmarshalJSON parses strings like "30s", "1.5s" and "5m".
func (d *Duration) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*d = 0
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("duration must be a string like \"30s\": %w", err)
	}
	if strings.TrimSpace(s) == "" {
		*d = 0
		return nil
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("parse duration %q: %w", s, err)
	}
	*d = Duration(v)
	return nil
}

// MarshalJSON writes the duration as a Go duration string.
func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(d).String())
}

// Config is the complete application configuration loaded from a JSON file.
// The JSON file is the only input the program needs at startup.
type Config struct {
	TextFile string `json:"text_file"`
	Audio    string `json:"audio"`
	Offline  bool   `json:"offline"`

	Yandex  Yandex  `json:"yandex"`
	Render  Render  `json:"render"`
	Video   Video   `json:"video"`
	Prompts Prompts `json:"prompts"`
}

type Yandex struct {
	FolderID    string   `json:"folder_id"`
	APIKey      string   `json:"api_key"`
	HTTPTimeout Duration `json:"http_timeout"`
	STT         STT      `json:"stt"`
	GPT         GPT      `json:"gpt"`
	ART         ART      `json:"art"`
}

type STT struct {
	Endpoint string `json:"endpoint"`
	Language string `json:"language"`
}

type GPT struct {
	Endpoint    string  `json:"endpoint"`
	Model       string  `json:"model"`
	Temperature float64 `json:"temperature"`
	MaxTokens   string  `json:"max_tokens"`
}

type ART struct {
	Endpoint          string   `json:"endpoint"`
	Model             string   `json:"model"`
	OperationEndpoint string   `json:"operation_endpoint"`
	AspectWidth       int      `json:"aspect_width"`
	AspectHeight      int      `json:"aspect_height"`
	PollInterval      Duration `json:"poll_interval"`
	Timeout           Duration `json:"timeout"`
}

// GPTModelURI substitutes {folder_id} in the configured model URI.
func (y Yandex) GPTModelURI() string {
	return strings.ReplaceAll(y.GPT.Model, "{folder_id}", y.FolderID)
}

// ARTModelURI substitutes {folder_id} in the configured model URI.
func (y Yandex) ARTModelURI() string {
	return strings.ReplaceAll(y.ART.Model, "{folder_id}", y.FolderID)
}

type Render struct {
	Width               int      `json:"width"`
	Height              int      `json:"height"`
	OutDir              string   `json:"out_dir"`
	FontPath            string   `json:"font_path"`
	BannerFilename      string   `json:"banner_filename"`
	PreviewFilename     string   `json:"preview_filename"`
	PreviewScale        int      `json:"preview_scale"`
	GridRGB             [3]uint8 `json:"grid_rgb"`
	BorderRGB           [3]uint8 `json:"border_rgb"`
	DefaultAccent       string   `json:"default_accent"`
	DefaultArtPrompt    string   `json:"default_art_prompt"`
	MinAccentBrightness uint8    `json:"min_accent_brightness"`
	Icon                Icon     `json:"icon"`
	Text                Text     `json:"text"`
	Offline             Offline  `json:"offline"`
}

type Icon struct {
	BlackThreshold     uint8   `json:"black_threshold"`
	Contrast           float64 `json:"contrast"`
	PostScaleThreshold uint8   `json:"post_scale_threshold"`
	CellRatio          float64 `json:"cell_ratio"`
}

type Text struct {
	SublineColor        string  `json:"subline_color"`
	MinPaneWidth        int     `json:"min_pane_width"`
	PaddingRatio        float64 `json:"padding_ratio"`
	MinPadding          int     `json:"min_padding"`
	EdgeMarginRatio     float64 `json:"edge_margin_ratio"`
	MinEdgeMargin       int     `json:"min_edge_margin"`
	HeadZoneRatio       float64 `json:"head_zone_ratio"`
	ZoneGap             int     `json:"zone_gap"`
	MaxLinesHeadline    int     `json:"max_lines_headline"`
	MaxLinesSubline     int     `json:"max_lines_subline"`
	GlowRadius          int     `json:"glow_radius"`
	GlowSigma           float64 `json:"glow_sigma"`
	GlowWeight          float64 `json:"glow_weight"`
	GlowThreshold       uint8   `json:"glow_threshold"`
	FinalBlackThreshold uint8   `json:"final_black_threshold"`
	MinFontSize         int     `json:"min_font_size"`
	FallbackFontSize    int     `json:"fallback_font_size"`
	LineHeightExtra     int     `json:"line_height_extra"`
}

type Offline struct {
	AccentPalette []string    `json:"accent_palette"`
	HeadlineWords int         `json:"headline_words"`
	SublineWords  int         `json:"subline_words"`
	SkipWords     []string    `json:"skip_words"`
	StopWords     []string    `json:"stop_words"`
	Icon          OfflineIcon `json:"icon"`
}

type OfflineIcon struct {
	RingRadiusRatio        float64 `json:"ring_radius_ratio"`
	RingThicknessRatio     float64 `json:"ring_thickness_ratio"`
	RayCount               int     `json:"ray_count"`
	LongRayInnerRatio      float64 `json:"long_ray_inner_ratio"`
	LongRayOuterRatio      float64 `json:"long_ray_outer_ratio"`
	LongRayThicknessRatio  float64 `json:"long_ray_thickness_ratio"`
	ShortRayInnerRatio     float64 `json:"short_ray_inner_ratio"`
	ShortRayOuterRatio     float64 `json:"short_ray_outer_ratio"`
	ShortRayThicknessRatio float64 `json:"short_ray_thickness_ratio"`
	CenterRadiusRatio      float64 `json:"center_radius_ratio"`
	GlowRadiusRatio        float64 `json:"glow_radius_ratio"`
	GlowSigmaRatio         float64 `json:"glow_sigma_ratio"`
	GlowWeight             float64 `json:"glow_weight"`
	HotCore                float64 `json:"hot_core"`
	MinVisible             float64 `json:"min_visible"`
	BlackThreshold         uint8   `json:"black_threshold"`
}

type Video struct {
	Enabled          bool     `json:"enabled"`
	Filename         string   `json:"filename"`
	FPS              int      `json:"fps"`
	Duration         Duration `json:"duration"`
	PulseMin         float64  `json:"pulse_min"`
	PulseMax         float64  `json:"pulse_max"`
	FFmpegPath       string   `json:"ffmpeg_path"`
	InputPixelFormat string   `json:"input_pixel_format"`
	Codec            string   `json:"codec"`
	Preset           string   `json:"preset"`
	CRF              int      `json:"crf"`
	PixelFormat      string   `json:"pixel_format"`
	MoveFlags        string   `json:"move_flags"`
}

type Prompts struct {
	System       string `json:"system"`
	UserTemplate string `json:"user_template"`
	ArtPrefix    string `json:"art_prefix"`
	ArtTemplate  string `json:"art_template"`
}

// ArtRequest renders the final YandexART prompt. The template supports three
// placeholders: {art_prefix} is the fixed picture theme (for example, a cafe
// signboard), {text} is the client's brief from text.txt, and {art_prompt} is
// the scene produced by YandexGPT.
func (p Prompts) ArtRequest(artPrompt, text string) string {
	replacer := strings.NewReplacer(
		"{art_prefix}", strings.TrimSpace(p.ArtPrefix),
		"{art_prompt}", strings.TrimSpace(artPrompt),
		"{text}", strings.TrimSpace(text),
	)
	return strings.Join(strings.Fields(replacer.Replace(p.ArtTemplate)), " ")
}

// RGB converts a [3]uint8 config color to an opaque color.RGBA.
func RGB(v [3]uint8) color.RGBA {
	return color.RGBA{R: v[0], G: v[1], B: v[2], A: 255}
}

// Load reads the JSON config file. All runtime parameters live there; the
// program only needs a path to this file at startup.
func Load(path string) (Config, error) {
	if path == "" {
		path = DefaultPath
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	var cfg Config
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return Config{}, fmt.Errorf("parse config %s: trailing JSON data", path)
	}
	return cfg, nil
}

// Validate checks the full configuration loaded from JSON.
func (c Config) Validate() error {
	hasTextFile := strings.TrimSpace(c.TextFile) != ""
	hasAudio := strings.TrimSpace(c.Audio) != ""
	switch {
	case !hasTextFile && !hasAudio:
		return fmt.Errorf("set either \"text_file\" or \"audio\" in the config")
	case !hasTextFile && hasAudio && c.Offline:
		return fmt.Errorf("\"audio\" cannot be used with \"offline\": true when \"text_file\" is empty")
	}

	r := c.Render
	switch {
	case r.Width <= 0 || r.Height <= 0:
		return fmt.Errorf("render.width and render.height must be positive, got %dx%d", r.Width, r.Height)
	case r.Width <= r.Height:
		return fmt.Errorf("render.width must be greater than render.height (expected a horizontal banner), got %dx%d", r.Width, r.Height)
	case strings.TrimSpace(r.OutDir) == "":
		return fmt.Errorf("render.out_dir must not be empty")
	case r.BannerFilename == "" || r.PreviewFilename == "":
		return fmt.Errorf("render.banner_filename and render.preview_filename must not be empty")
	case r.PreviewScale < 1:
		return fmt.Errorf("render.preview_scale must be positive")
	case !validHex(r.DefaultAccent):
		return fmt.Errorf("render.default_accent must be #RRGGBB or #RGB, got %q", r.DefaultAccent)
	case r.DefaultArtPrompt == "":
		return fmt.Errorf("render.default_art_prompt must not be empty")
	case r.Icon.Contrast <= 0:
		return fmt.Errorf("render.icon.contrast must be positive")
	case r.Icon.CellRatio <= 0 || r.Icon.CellRatio > 1:
		return fmt.Errorf("render.icon.cell_ratio must be in (0, 1]")
	case !validHex(r.Text.SublineColor):
		return fmt.Errorf("render.text.subline_color must be #RRGGBB or #RGB, got %q", r.Text.SublineColor)
	case r.Text.MinPaneWidth < 1:
		return fmt.Errorf("render.text.min_pane_width must be positive")
	case r.Text.PaddingRatio < 0 || r.Text.MinPadding < 0:
		return fmt.Errorf("render.text padding values must be non-negative")
	case r.Text.EdgeMarginRatio < 0 || r.Text.MinEdgeMargin < 0:
		return fmt.Errorf("render.text edge margin values must be non-negative")
	case r.Text.HeadZoneRatio <= 0 || r.Text.HeadZoneRatio >= 1:
		return fmt.Errorf("render.text.head_zone_ratio must be in (0, 1)")
	case r.Text.ZoneGap < 0:
		return fmt.Errorf("render.text.zone_gap must be non-negative")
	case r.Text.MaxLinesHeadline < 1 || r.Text.MaxLinesSubline < 1:
		return fmt.Errorf("render.text max_lines values must be positive")
	case r.Text.GlowRadius < 1:
		return fmt.Errorf("render.text.glow_radius must be positive")
	case r.Text.GlowSigma <= 0:
		return fmt.Errorf("render.text.glow_sigma must be positive")
	case r.Text.GlowWeight < 0:
		return fmt.Errorf("render.text.glow_weight must be non-negative")
	case r.Text.MinFontSize < 1 || r.Text.FallbackFontSize < 1:
		return fmt.Errorf("render.text font sizes must be positive")
	case r.Text.LineHeightExtra < 0:
		return fmt.Errorf("render.text.line_height_extra must be non-negative")
	}
	if r.MinAccentBrightness == 0 {
		return fmt.Errorf("render.min_accent_brightness must be positive")
	}
	if err := validateOffline(r.Offline); err != nil {
		return err
	}

	v := c.Video
	if v.FPS <= 0 {
		return fmt.Errorf("video.fps must be positive")
	}
	if v.Duration.Std() <= 0 {
		return fmt.Errorf("video.duration must be positive")
	}
	if v.PulseMin < 0 || v.PulseMax <= v.PulseMin {
		return fmt.Errorf("video pulse range is invalid: [%v, %v]", v.PulseMin, v.PulseMax)
	}
	if v.Enabled {
		switch {
		case r.Width%2 != 0 || r.Height%2 != 0:
			return fmt.Errorf("render width and height must be even for H.264/yuv420p, got %dx%d", r.Width, r.Height)
		case v.Filename == "":
			return fmt.Errorf("video.filename must not be empty")
		case v.FFmpegPath == "":
			return fmt.Errorf("video.ffmpeg_path must not be empty")
		case v.InputPixelFormat == "":
			return fmt.Errorf("video.input_pixel_format must not be empty")
		case v.Codec == "":
			return fmt.Errorf("video.codec must not be empty")
		case v.Preset == "":
			return fmt.Errorf("video.preset must not be empty")
		case v.CRF < 0 || v.CRF > 51:
			return fmt.Errorf("video.crf must be in [0, 51], got %d", v.CRF)
		case v.PixelFormat == "":
			return fmt.Errorf("video.pixel_format must not be empty")
		}
	}

	if strings.TrimSpace(c.Prompts.System) == "" {
		return fmt.Errorf("prompts.system must not be empty")
	}
	if !strings.Contains(c.Prompts.UserTemplate, "{text}") {
		return fmt.Errorf("prompts.user_template must contain {text}")
	}
	if strings.TrimSpace(c.Prompts.ArtPrefix) == "" {
		return fmt.Errorf("prompts.art_prefix must not be empty")
	}
	switch {
	case !strings.Contains(c.Prompts.ArtTemplate, "{art_prefix}"):
		return fmt.Errorf("prompts.art_template must contain {art_prefix}")
	case !strings.Contains(c.Prompts.ArtTemplate, "{art_prompt}"):
		return fmt.Errorf("prompts.art_template must contain {art_prompt}")
	case !strings.Contains(c.Prompts.ArtTemplate, "{text}"):
		return fmt.Errorf("prompts.art_template must contain {text}")
	}

	if !c.Offline {
		y := c.Yandex
		switch {
		case strings.TrimSpace(y.FolderID) == "":
			return fmt.Errorf("yandex.folder_id is required when \"offline\" is false")
		case strings.TrimSpace(y.APIKey) == "":
			return fmt.Errorf("yandex.api_key is required when \"offline\" is false")
		case y.HTTPTimeout.Std() <= 0:
			return fmt.Errorf("yandex.http_timeout must be positive")
		case y.STT.Endpoint == "" || y.STT.Language == "":
			return fmt.Errorf("yandex.stt.endpoint and yandex.stt.language must not be empty")
		case y.GPT.Endpoint == "" || y.GPT.Model == "" || y.GPT.MaxTokens == "":
			return fmt.Errorf("yandex.gpt endpoint/model/max_tokens must not be empty")
		case y.GPT.Temperature < 0:
			return fmt.Errorf("yandex.gpt.temperature must be non-negative")
		case y.ART.Endpoint == "" || y.ART.Model == "" || y.ART.OperationEndpoint == "":
			return fmt.Errorf("yandex.art endpoint/model/operation_endpoint must not be empty")
		case y.ART.AspectWidth <= 0 || y.ART.AspectHeight <= 0:
			return fmt.Errorf("yandex.art aspect ratios must be positive")
		case y.ART.PollInterval.Std() <= 0 || y.ART.Timeout.Std() <= 0:
			return fmt.Errorf("yandex.art poll_interval and timeout must be positive")
		}
	}
	return nil
}

func validateOffline(o Offline) error {
	if len(o.AccentPalette) == 0 {
		return fmt.Errorf("render.offline.accent_palette must not be empty")
	}
	for _, accent := range o.AccentPalette {
		if !validHex(accent) {
			return fmt.Errorf("render.offline.accent_palette contains invalid color %q", accent)
		}
	}
	if o.HeadlineWords < 1 || o.SublineWords < 1 {
		return fmt.Errorf("render.offline headline_words and subline_words must be positive")
	}
	i := o.Icon
	if i.RayCount < 1 {
		return fmt.Errorf("render.offline.icon.ray_count must be positive")
	}
	positive := map[string]float64{
		"ring_radius_ratio":         i.RingRadiusRatio,
		"ring_thickness_ratio":      i.RingThicknessRatio,
		"long_ray_inner_ratio":      i.LongRayInnerRatio,
		"long_ray_outer_ratio":      i.LongRayOuterRatio,
		"long_ray_thickness_ratio":  i.LongRayThicknessRatio,
		"short_ray_inner_ratio":     i.ShortRayInnerRatio,
		"short_ray_outer_ratio":     i.ShortRayOuterRatio,
		"short_ray_thickness_ratio": i.ShortRayThicknessRatio,
		"center_radius_ratio":       i.CenterRadiusRatio,
		"glow_radius_ratio":         i.GlowRadiusRatio,
		"glow_sigma_ratio":          i.GlowSigmaRatio,
	}
	for name, value := range positive {
		if value <= 0 {
			return fmt.Errorf("render.offline.icon.%s must be positive", name)
		}
	}
	if i.GlowWeight < 0 || i.HotCore < 0 || i.HotCore > 1 || i.MinVisible < 0 {
		return fmt.Errorf("render.offline.icon glow/hot_core/min_visible values are invalid")
	}
	return nil
}

func validHex(s string) bool {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return false
	}
	_, err := strconv.ParseUint(h, 16, 32)
	return err == nil
}
