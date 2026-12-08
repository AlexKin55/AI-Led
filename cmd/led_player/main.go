// Command led_player shows the banner video in a plain desktop window and loops
// it. There are no controls: it is just a window that plays the file forever.
// The window keeps its decorations so the desktop can move and resize it.
//
// mpv is used for playback (it has excellent Wayland support). The player
// watches the banner file and restarts mpv whenever the file changes, so
// publishing a new banner is enough to update the sign - no IPC is needed.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"ledgen/internal/config"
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
	flag.Parse()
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
	if !cfg.Player.Enabled {
		return errors.New("player.enabled is false in the config")
	}

	logger := log.New(os.Stderr, "", log.LstdFlags)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Printf("Плеер запущен: файл=%s, бэкенд=%s, бинарник=%s",
		cfg.Player.File, backend(cfg.Player), cfg.Player.MPVPath)
	playLoop(ctx, logger, cfg.Player)
	return nil
}

// playLoop keeps mpv running over the banner file and restarts it when the file
// changes or mpv exits.
func playLoop(ctx context.Context, logger *log.Logger, p config.Player) {
	args := playerArgs(p)
	for {
		if ctx.Err() != nil {
			return
		}
		if !waitForFile(ctx, logger, p.File) {
			return
		}
		startMTime := fileMTime(p.File)

		cmd := exec.Command(p.MPVPath, args...)
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			logger.Printf("не удалось запустить %q: %v (проверьте player.mpv_path)", p.MPVPath, err)
			if !sleepCtx(ctx, 3*time.Second) {
				return
			}
			continue
		}
		logger.Printf("Показ: %s (pid %d)", p.File, cmd.Process.Pid)

		changed := make(chan struct{}, 1)
		go watchFile(ctx, p.File, startMTime, changed)

		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()

		select {
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			<-done
			return
		case <-changed:
			logger.Printf("Файл обновился, перезапускаю плеер")
			_ = cmd.Process.Kill()
			<-done
		case err := <-done:
			logger.Printf("mpv завершился: %v", err)
		}
		if !sleepCtx(ctx, 500*time.Millisecond) {
			return
		}
	}
}

// backend resolves which player to drive. An explicit player.backend wins;
// otherwise it is inferred from the executable name (mpv or ffplay).
func backend(p config.Player) string {
	switch strings.ToLower(strings.TrimSpace(p.Backend)) {
	case "ffplay":
		return "ffplay"
	case "mpv":
		return "mpv"
	}
	if strings.Contains(strings.ToLower(filepath.Base(p.MPVPath)), "ffplay") {
		return "ffplay"
	}
	return "mpv"
}

// multiplier returns the configured display factor, treating a zero or negative
// value as 1 (native size).
func multiplier(p config.Player) float64 {
	if p.Multiplier <= 0 {
		return 1
	}
	return p.Multiplier
}

// formatFactor renders a factor without a trailing ".0" (2.0 -> "2").
func formatFactor(f float64) string {
	return strconv.FormatFloat(f, 'g', -1, 64)
}

func playerArgs(p config.Player) []string {
	if backend(p) == "ffplay" {
		return ffplayArgs(p)
	}
	return mpvArgs(p)
}

// mpvArgs loops the file forever with no controls.
func mpvArgs(p config.Player) []string {
	args := []string{
		"--loop-file=inf",
		"--no-audio",
		"--really-quiet",
		"--no-osc",
		"--no-input-default-bindings",
		"--input-vo-keyboard=no",
		"--force-window=yes",
		"--keep-open=no",
	}
	if p.NoBorder {
		// No title bar: let the user drag the window by the video area instead.
		args = append(args, "--border=no", "--window-dragging=yes")
	} else {
		// Decorations let the compositor move and resize the window.
		args = append(args, "--border=yes")
	}
	if m := multiplier(p); m != 1 {
		// Enlarge the window (and the video) by the requested factor.
		args = append(args, "--window-scale="+formatFactor(m))
	}
	if p.Fullscreen {
		args = append(args, "--fullscreen")
	}
	if p.WindowWidth > 0 && p.WindowHeight > 0 {
		args = append(args, fmt.Sprintf("--geometry=%dx%d", p.WindowWidth, p.WindowHeight))
	}
	args = append(args, p.ExtraArgs...)
	args = append(args, p.File)
	return args
}

// ffplayArgs loops the file forever with no controls. It ships with ffmpeg.
func ffplayArgs(p config.Player) []string {
	args := []string{
		"-loop", "0", // 0 means loop forever
		"-an",
		"-nostats",
		"-loglevel", "error",
	}
	if p.NoBorder {
		args = append(args, "-noborder")
	}
	if m := multiplier(p); m != 1 {
		// Scale the decoded frame; ffplay opens the window at the video size.
		factor := formatFactor(m)
		args = append(args, "-vf", "scale=w=iw*"+factor+":h=ih*"+factor)
	}
	if p.Fullscreen {
		args = append(args, "-fs")
	}
	if p.WindowWidth > 0 && p.WindowHeight > 0 {
		args = append(args, "-x", strconv.Itoa(p.WindowWidth), "-y", strconv.Itoa(p.WindowHeight))
	}
	args = append(args, p.ExtraArgs...)
	args = append(args, p.File)
	return args
}

func waitForFile(ctx context.Context, logger *log.Logger, path string) bool {
	warned := false
	for {
		if _, err := os.Stat(path); err == nil {
			return true
		}
		if !warned {
			logger.Printf("Ожидаю файл %s...", path)
			warned = true
		}
		if !sleepCtx(ctx, time.Second) {
			return false
		}
	}
}

func watchFile(ctx context.Context, path string, start time.Time, changed chan<- struct{}) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if m := fileMTime(path); !m.IsZero() && !m.Equal(start) {
				select {
				case changed <- struct{}{}:
				default:
				}
				return
			}
		}
	}
}

func fileMTime(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
