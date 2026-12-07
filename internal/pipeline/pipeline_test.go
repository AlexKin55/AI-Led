package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"ledgen/assets"
	"ledgen/internal/config"
)

func loadTestConfig(t *testing.T) config.Config {
	t.Helper()
	cfg, err := config.Load(filepath.Join("..", "..", "config", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestShippedConfigIsValid(t *testing.T) {
	cfg := loadTestConfig(t)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("config/config.json is invalid: %v", err)
	}
}

func TestTextFileHasPriorityOverAudio(t *testing.T) {
	cfg := loadTestConfig(t)
	cfg.Offline = true
	cfg.TextFile = filepath.Join("..", "..", "input", "text.txt")
	// The file does not exist: if the pipeline tries to use audio, the run fails.
	cfg.Audio = filepath.Join(t.TempDir(), "missing-audio.ogg")
	cfg.Video.Enabled = false
	cfg.Render.OutDir = t.TempDir()

	result, err := Run(context.Background(), Options{
		Config:   cfg,
		FontData: assets.MontserratExtraBold,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Spec.Headline != "КОФЕ И КРУАССАН" {
		t.Fatalf("headline = %q", result.Spec.Headline)
	}
}

func TestMissingTextFileFails(t *testing.T) {
	cfg := loadTestConfig(t)
	cfg.Offline = true
	cfg.Audio = ""
	cfg.TextFile = filepath.Join(t.TempDir(), "missing.txt")
	cfg.Video.Enabled = false
	cfg.Render.OutDir = t.TempDir()

	if _, err := Run(context.Background(), Options{
		Config:   cfg,
		FontData: assets.MontserratExtraBold,
	}); err == nil {
		t.Fatal("expected an error for a missing text file")
	}
}

func TestOfflinePipelineWritesStills(t *testing.T) {
	cfg := loadTestConfig(t)
	cfg.Offline = true
	cfg.Audio = ""
	cfg.TextFile = filepath.Join("..", "..", "input", "text.txt")
	cfg.Video.Enabled = false
	cfg.Render.OutDir = t.TempDir()

	result, err := Run(context.Background(), Options{
		Config:   cfg,
		FontData: assets.MontserratExtraBold,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{result.BannerPath, result.PreviewPath} {
		if path == "" {
			t.Fatal("empty output path")
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() == 0 {
			t.Fatalf("%s is empty", path)
		}
	}
	if filepath.Base(result.BannerPath) != cfg.Render.BannerFilename {
		t.Fatalf("banner path = %s", result.BannerPath)
	}
	if result.Spec.Headline == "" {
		t.Fatal("empty headline in result")
	}
}
