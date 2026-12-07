package config

import (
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

	got := cfg.Prompts.ArtRequest(artPrompt, text)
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

func TestArtTemplatePlaceholdersRequired(t *testing.T) {
	for _, template := range []string{"{art_prompt} {text}", "{art_prefix} {text}", "{art_prefix} {art_prompt}"} {
		cfg := loadShippedConfig(t)
		cfg.Prompts.ArtTemplate = template
		if err := cfg.Validate(); err == nil {
			t.Fatalf("art_template %q was accepted without all placeholders", template)
		}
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
