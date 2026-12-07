package video

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"os/exec"
	"strconv"
)

// FrameFunc returns an RGBA frame for frame index i.
type FrameFunc func(i int) *image.RGBA

// Options describes the ffmpeg invocation. All values come from config.json.
type Options struct {
	Output           string
	Width            int
	Height           int
	FPS              int
	Frames           int
	FFmpegPath       string
	InputPixelFormat string
	Codec            string
	Preset           string
	CRF              int
	PixelFormat      string
	MoveFlags        string
}

// ExportMP4 streams raw RGBA frames into ffmpeg and encodes a looping H.264
// video. Streaming avoids writing 125 temporary PNG files to disk.
func ExportMP4(ctx context.Context, opts Options, frame FrameFunc) error {
	if opts.Output == "" || opts.FFmpegPath == "" {
		return fmt.Errorf("ffmpeg output path and binary path must not be empty")
	}
	if opts.Width <= 0 || opts.Height <= 0 || opts.FPS <= 0 || opts.Frames <= 0 {
		return fmt.Errorf("invalid video geometry: %dx%d @ %dfps, %d frames", opts.Width, opts.Height, opts.FPS, opts.Frames)
	}
	if opts.Width%2 != 0 || opts.Height%2 != 0 {
		return fmt.Errorf("H.264/yuv420p requires even dimensions, got %dx%d", opts.Width, opts.Height)
	}
	if opts.InputPixelFormat == "" || opts.Codec == "" || opts.Preset == "" || opts.PixelFormat == "" {
		return fmt.Errorf("ffmpeg input/output formats, codec and preset must not be empty")
	}

	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-y",
		"-f", "rawvideo",
		"-pix_fmt", opts.InputPixelFormat,
		"-s", strconv.Itoa(opts.Width) + "x" + strconv.Itoa(opts.Height),
		"-r", strconv.Itoa(opts.FPS),
		"-i", "pipe:0",
		"-an",
		"-c:v", opts.Codec,
		"-preset", opts.Preset,
		"-crf", strconv.Itoa(opts.CRF),
		"-pix_fmt", opts.PixelFormat,
	}
	if opts.MoveFlags != "" {
		args = append(args, "-movflags", opts.MoveFlags)
	}
	args = append(args, opts.Output)

	cmd := exec.CommandContext(ctx, opts.FFmpegPath, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("ffmpeg stdin: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start ffmpeg (is %q installed?): %w", opts.FFmpegPath, err)
	}

	writeErr := error(nil)
	for i := 0; i < opts.Frames; i++ {
		img := frame(i)
		if img == nil {
			writeErr = fmt.Errorf("frame %d is nil", i)
			break
		}
		if img.Bounds().Dx() != opts.Width || img.Bounds().Dy() != opts.Height {
			writeErr = fmt.Errorf("frame %d has size %v, expected %dx%d", i, img.Bounds().Size(), opts.Width, opts.Height)
			break
		}
		rowBytes := opts.Width * 4
		for y := 0; y < opts.Height; y++ {
			start := y * img.Stride
			if start+rowBytes > len(img.Pix) {
				writeErr = fmt.Errorf("frame %d has a short pixel buffer", i)
				break
			}
			if _, err := stdin.Write(img.Pix[start : start+rowBytes]); err != nil {
				writeErr = fmt.Errorf("write frame %d: %w", i, err)
				break
			}
		}
		if writeErr != nil {
			break
		}
	}
	if err := stdin.Close(); err != nil && writeErr == nil {
		writeErr = fmt.Errorf("close ffmpeg stdin: %w", err)
	}
	waitErr := cmd.Wait()
	if writeErr != nil {
		return writeErr
	}
	if waitErr != nil {
		return fmt.Errorf("ffmpeg: %w: %s", waitErr, bytes.TrimSpace(stderr.Bytes()))
	}
	return nil
}
