package media

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed assets/watermark.png
var watermarkPNG []byte

type Variant struct {
	Level       string // "origin", "480p", "720p", "1080p"
	Filename    string
	ContentType string
	Data        []byte
}

type ProcessResult struct {
	Width    int
	Height   int
	Variants []Variant
}

type Processor interface {
	Process(ctx context.Context, inputPath, baseName string) (*ProcessResult, error)
}

type MagickProcessor struct {
	bin         string
	sem         chan struct{}
	timeout     time.Duration
	memoryLimit string

	wmOnce sync.Once
	wmPath string
	wmErr  error
}

// ponytail: concurrency bounded to 2 with a channel semaphore; bump or switch to vips if bulk upload throughput matters.
func NewMagickProcessor(maxConcurrency int) *MagickProcessor {
	if maxConcurrency <= 0 {
		maxConcurrency = 2
	}
	return &MagickProcessor{
		bin:         "magick",
		sem:         make(chan struct{}, maxConcurrency),
		timeout:     60 * time.Second,
		memoryLimit: "512MiB",
	}
}

func (p *MagickProcessor) ensureWatermarkFile() (string, error) {
	p.wmOnce.Do(func() {
		dir := filepath.Join(os.TempDir(), "brando-assets")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			p.wmErr = err
			return
		}
		path := filepath.Join(dir, "watermark.png")
		if err := os.WriteFile(path, watermarkPNG, 0o644); err != nil {
			p.wmErr = err
			return
		}
		p.wmPath = path
	})
	return p.wmPath, p.wmErr
}

func (p *MagickProcessor) Process(ctx context.Context, inputPath, baseName string) (*ProcessResult, error) {
	select {
	case p.sem <- struct{}{}:
		defer func() { <-p.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	wmPath, err := p.ensureWatermarkFile()
	if err != nil {
		return nil, fmt.Errorf("prepare watermark asset: %w", err)
	}

	jobCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	width, height, err := p.probeDimensions(jobCtx, inputPath)
	if err != nil {
		return nil, err
	}
	if width <= 0 || height <= 0 {
		return nil, errors.New("image can't parse height & width")
	}

	workDir, err := os.MkdirTemp("", "brando-proc-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(workDir)

	wmSize, posX, posY := CalcWatermarkGeometry(width, height)

	type targetSpec struct {
		level    string
		filename string
		outPath  string
		width    int
		height   int
	}

	var targets []targetSpec
	maxLen := max(width, height)
	origW, origH := width, height
	if maxLen > 2560 {
		origW, origH = GetResizeDimensionsByLongSide(2560, height, width)
	}
	origName := GetProcessedImageFilename(baseName, "origin", ProcessedImageFormat)
	targets = append(targets, targetSpec{
		level:    "origin",
		filename: origName,
		outPath:  filepath.Join(workDir, origName),
		width:    origW,
		height:   origH,
	})

	for _, level := range GetProxyLevels(height, width) {
		res, _ := strconv.Atoi(strings.TrimSuffix(level, "p"))
		tw, th := GetResizeDimensionsByShortSide(res, height, width)
		fname := GetProcessedImageFilename(baseName, level, ProcessedImageFormat)
		targets = append(targets, targetSpec{
			level:    level,
			filename: fname,
			outPath:  filepath.Join(workDir, fname),
			width:    tw,
			height:   th,
		})
	}

	args := []string{
		"-limit", "memory", p.memoryLimit,
		"-limit", "map", "1GiB",
		"-limit", "time", "60",
		inputPath + "[0]",
		"-auto-orient",
		"(",
		wmPath,
		"-filter", "Lanczos",
		"-resize", fmt.Sprintf("%dx%d!", wmSize, wmSize),
		")",
		"-geometry", fmt.Sprintf("%+d%+d", posX, posY),
		"-composite",
	}

	for _, t := range targets {
		args = append(args,
			"(",
			"+clone",
			"-filter", "Lanczos",
			"-resize", fmt.Sprintf("%dx%d!", t.width, t.height),
			"-quality", "80",
			"-write", "webp:"+t.outPath,
			"+delete",
			")",
		)
	}
	args = append(args, "null:")

	var stderr bytes.Buffer
	cmd := exec.CommandContext(jobCtx, p.bin, args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("magick transcode failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	variants := make([]Variant, 0, len(targets))
	for _, t := range targets {
		data, err := os.ReadFile(t.outPath)
		if err != nil {
			return nil, fmt.Errorf("read processed variant %s: %w", t.level, err)
		}
		variants = append(variants, Variant{
			Level:       t.level,
			Filename:    t.filename,
			ContentType: "image/webp",
			Data:        data,
		})
	}

	return &ProcessResult{
		Width:    width,
		Height:   height,
		Variants: variants,
	}, nil
}

func (p *MagickProcessor) probeDimensions(ctx context.Context, inputPath string) (int, int, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, p.bin,
		"-limit", "memory", p.memoryLimit,
		"-limit", "map", "1GiB",
		"-limit", "time", "30",
		inputPath+"[0]",
		"-auto-orient",
		"-format", "%w %h",
		"info:",
	)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return 0, 0, fmt.Errorf("magick probe failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	parts := strings.Fields(stdout.String())
	if len(parts) < 2 {
		return 0, 0, fmt.Errorf("unexpected magick probe output: %q", stdout.String())
	}
	w, err1 := strconv.Atoi(parts[0])
	h, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, 0, fmt.Errorf("parse magick dimensions %q: %v %v", stdout.String(), err1, err2)
	}
	return w, h, nil
}
