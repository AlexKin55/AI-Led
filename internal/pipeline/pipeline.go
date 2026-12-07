package pipeline

import (
	"context"
	"fmt"
	"image"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ledgen/internal/banner"
	"ledgen/internal/config"
	"ledgen/internal/video"
	"ledgen/internal/yandex"
)

// Options are the resolved inputs for one banner generation run.
type Options struct {
	Config   config.Config
	FontData []byte
	Logger   *log.Logger
}

// Result describes the files produced by a run.
type Result struct {
	Text        string
	Spec        banner.Spec
	BannerPath  string
	PreviewPath string
	VideoPath   string
	Frames      int
	Duration    time.Duration
}

// Run executes the full pipeline: STT (optional), LLM, YandexART, composition,
// still export and MP4 export.
func Run(ctx context.Context, opts Options) (Result, error) {
	result := Result{}
	cfg := opts.Config
	if err := cfg.Validate(); err != nil {
		return result, err
	}
	logger := opts.Logger
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	started := time.Now()

	text := ""
	if cfg.TextFile != "" {
		var err error
		text, err = readTextFile(cfg.TextFile)
		if err != nil {
			return result, err
		}
		logger.Printf("Читаю описание: %s", cfg.TextFile)
		if cfg.Audio != "" {
			logger.Printf("Задан text_file, аудио %s игнорируется", cfg.Audio)
		}
	}

	var client *yandex.Client
	if !cfg.Offline {
		client = yandex.New(cfg.Yandex)
	}

	// A text file has priority over audio. Audio is used only when no text file
	// path is configured.
	if text == "" && cfg.Audio != "" {
		audio, err := os.ReadFile(cfg.Audio)
		if err != nil {
			return result, fmt.Errorf("read audio: %w", err)
		}
		logger.Printf("Распознаю речь: %s", cfg.Audio)
		text, err = client.Recognize(ctx, audio, cfg.Yandex.STT.Language)
		if err != nil {
			return result, fmt.Errorf("speech recognition: %w", err)
		}
		logger.Printf("Распознано: %s", text)
	}
	if text == "" {
		return result, fmt.Errorf("empty input text")
	}
	result.Text = text

	settings := banner.SettingsFromConfig(cfg.Render)
	promptVars := config.NewPromptVars(cfg.Render.Width, cfg.Render.Height)
	textMode := cfg.Render.Text.Mode
	if textMode == "" {
		textMode = config.TextModeFont
	}
	var spec banner.Spec
	var icon image.Image
	var fullBanner image.Image
	if cfg.Offline {
		spec = banner.FallbackSpec(text, settings)
		icon = banner.ProceduralNeonIcon(settings.IconSize(), settings.Accent(spec), settings.Offline.Icon)
		logger.Printf("Offline-режим: %s / %s / %s", spec.Headline, spec.Subline, spec.AccentHex)
	} else {
		logger.Printf("Генерирую структуру баннера через YandexGPT")
		systemPrompt := cfg.Prompts.SystemPrompt(promptVars)
		userPrompt := cfg.Prompts.UserPrompt(text, promptVars)
		raw, err := client.Complete(ctx, systemPrompt, userPrompt)
		if err != nil {
			return result, fmt.Errorf("YandexGPT: %w", err)
		}
		spec, err = banner.ParseSpec(raw, text, settings)
		if err != nil {
			return result, fmt.Errorf("parse banner spec: %w", err)
		}
		logger.Printf("Баннер: %s / %s / %s", spec.Headline, spec.Subline, spec.AccentHex)

		if textMode == config.TextModeArt {
			// Alice AI ART draws the whole signboard, including the exact
			// headline and subline, on a canvas matching the screen aspect.
			artPrompt := cfg.Prompts.ArtTextRequest(spec.ArtPrompt, text, spec.Headline, spec.Subline, promptVars)
			size := config.ArtSizeForScreen(cfg.Render.Width, cfg.Render.Height)
			logger.Printf("Промпт Alice AI ART (текст, %s): %s", size, artPrompt)
			fullBanner, err = client.GenerateImage(ctx, artPrompt, size)
			if err != nil {
				return result, fmt.Errorf("Alice AI ART: %w", err)
			}
		} else {
			// The picture is a cafe signboard: the fixed art prefix and the
			// client's brief are added to the scene before Alice AI ART is called.
			artPrompt := cfg.Prompts.ArtRequest(spec.ArtPrompt, text, promptVars)
			logger.Printf("Промпт Alice AI ART (иконка): %s", artPrompt)
			icon, err = client.GenerateIcon(ctx, artPrompt)
			if err != nil {
				return result, fmt.Errorf("Alice AI ART: %w", err)
			}
		}
	}
	result.Spec = spec

	var (
		scene *banner.Scene
		err   error
	)
	if fullBanner != nil {
		scene, err = banner.NewFullRenderer(settings).BuildFull(fullBanner)
	} else {
		renderer, renderErr := banner.NewRenderer(settings, opts.FontData)
		if renderErr != nil {
			return result, renderErr
		}
		scene, err = renderer.Build(spec, icon)
	}
	if err != nil {
		return result, fmt.Errorf("compose banner: %w", err)
	}

	if err := os.MkdirAll(cfg.Render.OutDir, 0o755); err != nil {
		return result, fmt.Errorf("create output directory: %w", err)
	}
	result.BannerPath = filepath.Join(cfg.Render.OutDir, cfg.Render.BannerFilename)
	result.PreviewPath = filepath.Join(cfg.Render.OutDir, cfg.Render.PreviewFilename)

	still := scene.Still()
	if err := banner.SavePNG(result.BannerPath, still); err != nil {
		return result, fmt.Errorf("save banner: %w", err)
	}
	if err := banner.SavePreview(result.PreviewPath, still, cfg.Render.PreviewScale, settings.GridColor, settings.BorderColor); err != nil {
		return result, fmt.Errorf("save preview: %w", err)
	}
	logger.Printf("Сохранено: %s", result.BannerPath)
	logger.Printf("Сохранено: %s", result.PreviewPath)

	if cfg.Video.Enabled {
		frames := int(math.Round(cfg.Video.Duration.Seconds() * float64(cfg.Video.FPS)))
		if frames < 1 {
			return result, fmt.Errorf("video would have zero frames")
		}
		result.Frames = frames
		result.VideoPath = filepath.Join(cfg.Render.OutDir, cfg.Video.Filename)
		logger.Printf("Кодирую видео: %d кадров, %d fps", frames, cfg.Video.FPS)

		videoOpts := video.Options{
			Output:           result.VideoPath,
			Width:            cfg.Render.Width,
			Height:           cfg.Render.Height,
			FPS:              cfg.Video.FPS,
			Frames:           frames,
			FFmpegPath:       cfg.Video.FFmpegPath,
			InputPixelFormat: cfg.Video.InputPixelFormat,
			Codec:            cfg.Video.Codec,
			Preset:           cfg.Video.Preset,
			CRF:              cfg.Video.CRF,
			PixelFormat:      cfg.Video.PixelFormat,
			MoveFlags:        cfg.Video.MoveFlags,
		}
		mid := (cfg.Video.PulseMin + cfg.Video.PulseMax) / 2
		amp := (cfg.Video.PulseMax - cfg.Video.PulseMin) / 2
		err := video.ExportMP4(ctx, videoOpts, func(i int) *image.RGBA {
			phase := 2 * math.Pi * float64(i) / float64(frames)
			pulse := mid + amp*math.Cos(phase)
			return scene.Frame(pulse)
		})
		if err != nil {
			result.Duration = time.Since(started)
			return result, fmt.Errorf("encode video: %w", err)
		}
		logger.Printf("Сохранено: %s", result.VideoPath)
	}

	result.Duration = time.Since(started)
	return result, nil
}

// readTextFile loads the banner description from a UTF-8 text file. A BOM is
// tolerated because text files are often edited on Windows.
func readTextFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read text file %s: %w", path, err)
	}
	text := strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff"))
	if text == "" {
		return "", fmt.Errorf("text file is empty: %s", path)
	}
	return text, nil
}
