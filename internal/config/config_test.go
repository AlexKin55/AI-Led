package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func loadShippedConfig(t *testing.T) Config {
	t.Helper()
	cfg, err := Load(filepath.Join("..", "..", "config", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestLoadShippedConfig(t *testing.T) {
	cfg := loadShippedConfig(t)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("shipped config is invalid: %v", err)
	}
	if cfg.Render.Width != 256 || cfg.Render.Height != 128 {
		t.Fatalf("unexpected panel size: %dx%d", cfg.Render.Width, cfg.Render.Height)
	}
	if cfg.TextFile == "" {
		t.Fatal("text_file is empty")
	}
}

func TestTextFileHasPriorityOverAudio(t *testing.T) {
	cfg := loadShippedConfig(t)
	cfg.TextFile = "input/text.txt"
	cfg.Audio = "voice.ogg"
	cfg.Offline = true
	if err := cfg.Validate(); err != nil {
		t.Fatalf("text_file + audio with offline should be valid: %v", err)
	}
}

func TestAudioWithoutTextFileRequiresCloud(t *testing.T) {
	cfg := loadShippedConfig(t)
	cfg.TextFile = ""
	cfg.Audio = "voice.ogg"
	cfg.Offline = true
	if err := cfg.Validate(); err == nil {
		t.Fatal("audio without text_file must not be allowed in offline mode")
	}
}

func TestNeitherInputFails(t *testing.T) {
	cfg := loadShippedConfig(t)
	cfg.TextFile = ""
	cfg.Audio = ""
	if err := cfg.Validate(); err == nil {
		t.Fatal("empty text_file and audio must be rejected")
	}
}

func TestArtRequestAddsCafeThemeAndClientBrief(t *testing.T) {
	cfg := loadShippedConfig(t)
	artPrompt := "Нарисуй ароматную чашку латте под дождём"
	text := "Скидка 20% на латте"

	got := cfg.Prompts.ArtRequest(artPrompt, text, NewPromptVars(256, 128))
	if !strings.HasPrefix(got, cfg.Prompts.ArtPrefix) {
		t.Fatalf("prompt does not start with the art prefix: %q", got)
	}
	if !strings.Contains(got, artPrompt) {
		t.Fatalf("prompt does not contain the YandexGPT scene: %q", got)
	}
	if !strings.Contains(got, text) {
		t.Fatalf("prompt does not contain the client brief: %q", got)
	}
}

func TestNewPromptVarsDescribesScreenShape(t *testing.T) {
	cases := []struct {
		width, height int
		aspect        string
		orientation   string
	}{
		{256, 128, "2:1", "горизонтальный"},
		{128, 256, "1:2", "вертикальный"},
		{512, 512, "1:1", "квадратный"},
		{256, 100, "64:25", "горизонтальный"},
	}
	for _, tc := range cases {
		v := NewPromptVars(tc.width, tc.height)
		if v.Aspect != tc.aspect || v.Orientation != tc.orientation {
			t.Fatalf("%dx%d: aspect=%q orientation=%q", tc.width, tc.height, v.Aspect, v.Orientation)
		}
		if want := fmt.Sprintf("%d×%d", tc.width, tc.height); !strings.Contains(v.Screen, want) {
			t.Fatalf("screen %q does not contain %q", v.Screen, want)
		}
	}
}

func TestPromptsUseScreenGeometry(t *testing.T) {
	cfg := loadShippedConfig(t)
	v := NewPromptVars(128, 256)

	system := cfg.Prompts.SystemPrompt(v)
	if !strings.Contains(system, "1:2") || !strings.Contains(system, "вертикальный") {
		t.Fatalf("system prompt has no screen geometry: %q", system)
	}
	user := cfg.Prompts.UserPrompt("кофе", v)
	if !strings.Contains(user, "1:2") || !strings.Contains(user, "вертикальный") {
		t.Fatalf("user prompt has no screen geometry: %q", user)
	}
	art := cfg.Prompts.ArtRequest("чашка", "кофе", v)
	if !strings.Contains(art, "1:2") || !strings.Contains(art, "вертикальный") {
		t.Fatalf("art prompt has no screen geometry: %q", art)
	}
}

func TestArtTextRequestRendersExactText(t *testing.T) {
	cfg := loadShippedConfig(t)
	v := NewPromptVars(128, 256)

	got := cfg.Prompts.ArtTextRequest("чашка кофе", "кофе за 350", "КОФЕ", "ЗА 350", v)
	for _, want := range []string{"чашка кофе", "«КОФЕ»", "«ЗА 350»", "1:2", "вертикальный"} {
		if !strings.Contains(got, want) {
			t.Fatalf("art text prompt does not contain %q: %q", want, got)
		}
	}
}

func TestArtTextRequestWithoutSubline(t *testing.T) {
	cfg := loadShippedConfig(t)
	got := cfg.Prompts.ArtTextRequest("чашка", "кофе", "КОФЕ", "", NewPromptVars(256, 128))
	if !strings.Contains(got, "Подзаголовка нет") {
		t.Fatalf("missing subline hint: %q", got)
	}
}

func TestArtSizeForScreen(t *testing.T) {
	cases := []struct {
		width, height int
		want          string
	}{
		{256, 128, "1024x512"},
		{128, 256, "512x1024"},
		{512, 512, "1024x1024"},
		{256, 100, "1024x400"},
		{0, 0, "1024x1024"},
	}
	for _, tc := range cases {
		if got := ArtSizeForScreen(tc.width, tc.height); got != tc.want {
			t.Fatalf("%dx%d: size=%q, want %q", tc.width, tc.height, got, tc.want)
		}
	}
}

func TestTextModeValidation(t *testing.T) {
	cfg := loadShippedConfig(t)

	cfg.Render.Text.Mode = "unknown"
	if err := cfg.Validate(); err == nil {
		t.Fatal("unknown text mode was accepted")
	}

	cfg = loadShippedConfig(t)
	cfg.Prompts.ArtTextTemplate = ""
	if err := cfg.Validate(); err == nil {
		t.Fatal("art mode without art_text_template was accepted")
	}

	cfg = loadShippedConfig(t)
	cfg.Prompts.ArtTextTemplate = "{art_prefix} {art_prompt} {headline} {subline}"
	cfg.Offline = true
	if err := cfg.Validate(); err != nil {
		t.Fatalf("offline art mode should not need the template: %v", err)
	}
}

func TestArtTemplatePlaceholdersRequired(t *testing.T) {
	for _, template := range []string{"{art_prompt} {text}", "{art_prefix} {text}", "{art_prefix} {art_prompt}"} {
		cfg := loadShippedConfig(t)
		cfg.Prompts.ArtTemplate = template
		if err := cfg.Validate(); err == nil {
			t.Fatalf("art_template %q was accepted without all placeholders", template)
		}
	}
}

func TestEffectiveStyle(t *testing.T) {
	cfg := loadShippedConfig(t)
	if s := cfg.Prompts.EffectiveStyle("neon"); s.ID != "neon" {
		t.Fatalf("neon: %+v", s)
	}
	if s := cfg.Prompts.EffectiveStyle(""); s.ID != cfg.Prompts.DefaultStyle {
		t.Fatalf("default fallback: got %q, want %q", s.ID, cfg.Prompts.DefaultStyle)
	}
	if s := cfg.Prompts.EffectiveStyle("unknown"); s.ID != cfg.Prompts.DefaultStyle {
		t.Fatalf("unknown fallback: got %q, want %q", s.ID, cfg.Prompts.DefaultStyle)
	}
}

func TestStylesValidation(t *testing.T) {
	cfg := loadShippedConfig(t)
	cfg.Prompts.Styles = nil
	if err := cfg.Validate(); err == nil {
		t.Fatal("empty styles were accepted")
	}

	cfg = loadShippedConfig(t)
	cfg.Prompts.DefaultStyle = "nope"
	if err := cfg.Validate(); err == nil {
		t.Fatal("unknown default_style was accepted")
	}
}

func TestArtPromptFitsLimit(t *testing.T) {
	const limit = 500
	cfg := loadShippedConfig(t)
	style := cfg.Prompts.EffectiveStyle("neon").Prompt
	artPrompt := strings.Repeat("я", 100)
	text := strings.Repeat("x", 60)

	v := NewPromptVars(256, 128)
	v.Style = style
	if got := cfg.Prompts.ArtRequest(artPrompt, text, v); len([]rune(got)) > limit {
		t.Fatalf("font-mode art prompt is %d runes (> %d): %q", len([]rune(got)), limit, got)
	}

	v2 := NewPromptVars(256, 128)
	v2.Style = style
	got := cfg.Prompts.ArtTextRequest(artPrompt, text, "ЗАГОЛОВОК", "ЦЕНА", v2)
	if len([]rune(got)) > limit {
		t.Fatalf("art-mode prompt is %d runes (> %d): %q", len([]rune(got)), limit, got)
	}
}

func TestArtModeAllowsVerticalScreen(t *testing.T) {
	cfg := loadShippedConfig(t)
	cfg.Render.Width, cfg.Render.Height = 128, 256
	cfg.Render.Text.Mode = TextModeArt
	if err := cfg.Validate(); err != nil {
		t.Fatalf("vertical screen should work in art mode: %v", err)
	}

	cfg.Render.Text.Mode = TextModeFont
	if err := cfg.Validate(); err == nil {
		t.Fatal("vertical screen was accepted for the font layout")
	}
}

func TestDurationUnmarshalJSON(t *testing.T) {
	var d Duration
	if err := d.UnmarshalJSON([]byte(`"1.5s"`)); err != nil {
		t.Fatal(err)
	}
	if d.Std() != 1500*time.Millisecond {
		t.Fatalf("duration = %v", d.Std())
	}
}

func TestLoadRejectsUnknownField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"text_file":"x","unexpected":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("unknown field was accepted")
	}
}
