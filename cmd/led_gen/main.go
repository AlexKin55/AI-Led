package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"ledgen/assets"
	"ledgen/internal/config"
	"ledgen/internal/pipeline"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ошибка:", err)
		os.Exit(1)
	}
}

func run() error {
	var configPath string
	flag.StringVar(&configPath, "config", config.DefaultPath, "путь к JSON-файлу со всеми параметрами")
	flag.Usage = usage
	flag.Parse()
	if flag.NArg() > 1 {
		return fmt.Errorf("неожиданные аргументы: %v", flag.Args())
	}
	// The config path may be passed either as --config path or as a single
	// positional argument: `led_gen config/config.json`.
	if flag.NArg() == 1 {
		configPath = flag.Arg(0)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("%s: %w", configPath, err)
	}

	logger, closeLog, err := setupLogger(cfg.LogFile)
	if err != nil {
		return err
	}
	defer closeLog()
	logger.Printf("led_gen: запуск, конфиг %s", configPath)
	logger.Printf("led_gen: режим offline=%t, text.mode=%s, размер %dx%d, out_dir=%s",
		cfg.Offline, cfg.Render.Text.Mode, cfg.Render.Width, cfg.Render.Height, cfg.Render.OutDir)

	fontData := assets.MontserratExtraBold
	if cfg.Render.FontPath != "" {
		fontData, err = os.ReadFile(cfg.Render.FontPath)
		if err != nil {
			return fmt.Errorf("read font: %w", err)
		}
		logger.Printf("led_gen: шрифт загружен из %s (%d Б)", cfg.Render.FontPath, len(fontData))
	} else {
		logger.Printf("led_gen: используется встроенный шрифт (%d Б)", len(fontData))
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	started := time.Now()
	result, runErr := pipeline.Run(ctx, pipeline.Options{
		Config:   cfg,
		FontData: fontData,
		Logger:   logger,
	})
	printResult(result)
	if runErr != nil {
		return runErr
	}
	fmt.Printf("Готово за %s\n", time.Since(started).Round(100*time.Millisecond))
	return nil
}

func printResult(result pipeline.Result) {
	if result.BannerPath == "" && result.PreviewPath == "" && result.VideoPath == "" {
		return
	}
	fmt.Println()
	fmt.Println("Результат:")
	if result.Spec.Headline != "" {
		fmt.Printf("  headline:  %s\n", result.Spec.Headline)
	}
	if result.Spec.Subline != "" {
		fmt.Printf("  subline:   %s\n", result.Spec.Subline)
	}
	if result.Spec.AccentHex != "" {
		fmt.Printf("  accent:    %s\n", result.Spec.AccentHex)
	}
	if result.BannerPath != "" {
		fmt.Printf("  banner:    %s\n", result.BannerPath)
	}
	if result.PreviewPath != "" {
		fmt.Printf("  preview:   %s\n", result.PreviewPath)
	}
	if result.VideoPath != "" {
		fmt.Printf("  video:     %s\n", result.VideoPath)
	}
}

// setupLogger returns a logger that writes to the configured log file (and to
// stderr so the operator still sees progress). When log_file is empty the log
// goes to stderr only. The returned close function flushes and closes the file.
func setupLogger(path string) (*log.Logger, func(), error) {
	if strings.TrimSpace(path) == "" {
		return log.New(os.Stderr, "", log.LstdFlags), func() {}, nil
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, nil, fmt.Errorf("create log directory %s: %w", dir, err)
		}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, nil, fmt.Errorf("open log file %s: %w", path, err)
	}
	logger := log.New(io.MultiWriter(os.Stderr, file), "", log.LstdFlags|log.Lmicroseconds)
	return logger, func() { _ = file.Close() }, nil
}

func usage() {
	fmt.Fprintf(flag.CommandLine.Output(), `led_gen — неоновый баннер для прозрачного LED-экрана.

Использование:
  led_gen                         # возьмёт config/config.json
  led_gen config/my.json          # все параметры в указанном JSON
  led_gen --config config/my.json

В config.json задаются текст или аудио, ключи Yandex Cloud, размеры,
шрифт, параметры рендера, видео и промпты. Других аргументов не нужно.

Флаги:
`)
	flag.PrintDefaults()
}
