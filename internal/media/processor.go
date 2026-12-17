package media

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shyrii-delbert/brando-node/internal/model"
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
	HDR      *model.HDRInfo
}

type Processor interface {
	Process(ctx context.Context, inputPath, baseName string) (*ProcessResult, error)
}

type MagickProcessor struct {
	bin         string
	uhdrBin     string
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
		uhdrBin:     "ultrahdr_app",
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

type targetSpec struct {
	level       string
	filename    string
	outPath     string
	width       int
	height      int
	isHDR       bool
	contentType string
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

	if hdrGainMap := p.detectUltraHDR(inputPath); hdrGainMap != nil {
		if _, err := exec.LookPath(p.uhdrBin); err != nil {
			slog.Warn("ultrahdr_app not found, falling back to SDR WebP", "bin", p.uhdrBin)
		} else {
			res, err := p.processUltraHDR(jobCtx, inputPath, baseName, workDir, wmPath, width, height, hdrGainMap)
			if err == nil {
				return res, nil
			}
			slog.Warn("ultra hdr processing failed, falling back to SDR WebP", "err", err)
		}
	}

	return p.processSDRWebP(jobCtx, inputPath, baseName, workDir, wmPath, width, height)
}

func (p *MagickProcessor) detectUltraHDR(inputPath string) *UltraHDRGainMap {
	ext := strings.ToLower(filepath.Ext(inputPath))
	if ext != ".jpg" && ext != ".jpeg" {
		return nil
	}
	raw, err := os.ReadFile(inputPath)
	if err != nil {
		return nil
	}
	return ParseUltraHDR(raw)
}

func (p *MagickProcessor) buildTargets(baseName, workDir string, width, height int, hdr bool) []targetSpec {
	var targets []targetSpec

	maxLen := max(width, height)
	origW, origH := width, height
	if maxLen > 2560 {
		origW, origH = GetResizeDimensionsByLongSide(2560, height, width)
	}

	addTarget := func(level string, tw, th int) {
		useHDR := hdr && (level == "origin" || level == "1080p")
		ext := ProcessedImageFormat
		ct := "image/webp"
		if useHDR {
			ext = "jpg"
			ct = "image/jpeg"
		}
		fname := GetProcessedImageFilename(baseName, level, ext)
		targets = append(targets, targetSpec{
			level:       level,
			filename:    fname,
			outPath:     filepath.Join(workDir, fname),
			width:       tw,
			height:      th,
			isHDR:       useHDR,
			contentType: ct,
		})
	}

	addTarget("origin", origW, origH)
	for _, level := range GetProxyLevels(height, width) {
		res, _ := strconv.Atoi(strings.TrimSuffix(level, "p"))
		tw, th := GetResizeDimensionsByShortSide(res, height, width)
		addTarget(level, tw, th)
	}
	return targets
}

func (p *MagickProcessor) processSDRWebP(ctx context.Context, inputPath, baseName, workDir, wmPath string, width, height int) (*ProcessResult, error) {
	wmSize, posX, posY := CalcWatermarkGeometry(width, height)
	targets := p.buildTargets(baseName, workDir, width, height, false)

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

	if err := p.runCmd(ctx, p.bin, args...); err != nil {
		return nil, fmt.Errorf("magick transcode failed: %w", err)
	}

	return readProcessResult(width, height, targets, nil)
}

func (p *MagickProcessor) processUltraHDR(
	ctx context.Context,
	inputPath, baseName, workDir, wmPath string,
	width, height int,
	gm *UltraHDRGainMap,
) (*ProcessResult, error) {
	wmSize, posX, posY := CalcWatermarkGeometry(width, height)
	targets := p.buildTargets(baseName, workDir, width, height, true)

	// 1. Render watermarked primary SDR base JPEGs (for HDR targets) and SDR WebP thumbnails.
	baseArgs := []string{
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

	type hdrPair struct {
		target   targetSpec
		basePath string
		gmPath   string
	}
	var hdrPairs []hdrPair

	for _, t := range targets {
		if t.isHDR {
			basePath := filepath.Join(workDir, fmt.Sprintf("sdr_%s.jpg", t.level))
			gmPath := filepath.Join(workDir, fmt.Sprintf("gm_%s.jpg", t.level))
			hdrPairs = append(hdrPairs, hdrPair{target: t, basePath: basePath, gmPath: gmPath})
			baseArgs = append(baseArgs,
				"(",
				"+clone",
				"+profile", "!icc,*",
				"-filter", "Lanczos",
				"-resize", fmt.Sprintf("%dx%d!", t.width, t.height),
				"-sampling-factor", "4:2:0",
				"-quality", "88",
				"-write", "jpeg:"+basePath,
				"+delete",
				")",
			)
		} else {
			baseArgs = append(baseArgs,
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
	}
	baseArgs = append(baseArgs, "null:")

	if err := p.runCmd(ctx, p.bin, baseArgs...); err != nil {
		return nil, fmt.Errorf("magick hdr base transcode failed: %w", err)
	}

	// 2. Transform Gain Map with matching orientation, neutral watermark mask, and proportional scale.
	gmInPath := filepath.Join(workDir, "gm_in.jpg")
	if err := os.WriteFile(gmInPath, gm.GainMapJPEG, 0o600); err != nil {
		return nil, fmt.Errorf("write gainmap input: %w", err)
	}

	gmOrientedW, gmOrientedH := gm.GainMapWidth, gm.GainMapHeight
	if gm.PrimaryOrientation >= 5 && gm.PrimaryOrientation <= 8 {
		gmOrientedW, gmOrientedH = gmOrientedH, gmOrientedW
	}
	scaleX := float64(gmOrientedW) / float64(width)
	scaleY := float64(gmOrientedH) / float64(height)
	gmWmW := max(int(math.Round(float64(wmSize)*scaleX)), 1)
	gmWmH := max(int(math.Round(float64(wmSize)*scaleY)), 1)
	gmPosX := int(math.Round(float64(posX) * scaleX))
	gmPosY := int(math.Round(float64(posY) * scaleY))

	neutralColor := fmt.Sprintf("srgb(%d,%d,%d)",
		gm.Meta.NeutralGainPixel(0),
		gm.Meta.NeutralGainPixel(1),
		gm.Meta.NeutralGainPixel(2),
	)

	gmArgs := []string{
		"-limit", "memory", p.memoryLimit,
		"-limit", "map", "1GiB",
		"-limit", "time", "60",
		gmInPath,
	}
	gmArgs = append(gmArgs, orientationArgs(gm.PrimaryOrientation)...)
	gmArgs = append(gmArgs,
		"(",
		"-size", fmt.Sprintf("%dx%d", gmWmW, gmWmH),
		"xc:"+neutralColor,
		"(",
		wmPath,
		"-filter", "Lanczos",
		"-resize", fmt.Sprintf("%dx%d!", gmWmW, gmWmH),
		"-alpha", "extract",
		")",
		"-alpha", "off",
		"-compose", "CopyOpacity",
		"-composite",
		")",
		"-geometry", fmt.Sprintf("%+d%+d", gmPosX, gmPosY),
		"-compose", "Over",
		"-composite",
		"-alpha", "off",
	)

	for _, pair := range hdrPairs {
		tgW := max(int(math.Round(float64(pair.target.width)*scaleX)), 1)
		tgH := max(int(math.Round(float64(pair.target.height)*scaleY)), 1)
		gmArgs = append(gmArgs,
			"(",
			"+clone",
			"-filter", "Lanczos",
			"-resize", fmt.Sprintf("%dx%d!", tgW, tgH),
		)
		if gm.GainMapChannels == 1 {
			gmArgs = append(gmArgs, "-colorspace", "Gray")
		}
		gmArgs = append(gmArgs,
			"-strip",
			"-quality", "85",
			"-write", "jpeg:"+pair.gmPath,
			"+delete",
			")",
		)
	}
	gmArgs = append(gmArgs, "null:")

	if err := p.runCmd(ctx, p.bin, gmArgs...); err != nil {
		return nil, fmt.Errorf("magick gainmap transcode failed: %w", err)
	}

	// 3. Mux SDR base JPEG + Gain Map JPEG with dual metadata (ISO 21496-1 + XMP hdrgm) via ultrahdr_app.
	metaPath := filepath.Join(workDir, "metadata.cfg")
	if err := os.WriteFile(metaPath, []byte(gm.Meta.FormatMetadataCfg()), 0o600); err != nil {
		return nil, fmt.Errorf("write ultrahdr metadata.cfg: %w", err)
	}

	for _, pair := range hdrPairs {
		if err := p.runCmd(ctx, p.uhdrBin,
			"-m", "0",
			"-i", pair.basePath,
			"-g", pair.gmPath,
			"-f", metaPath,
			"-z", pair.target.outPath,
		); err != nil {
			return nil, fmt.Errorf("ultrahdr_app mux %s failed: %w", pair.target.level, err)
		}
	}

	hdrInfo := &model.HDRInfo{
		Format:   "ultrahdr",
		Headroom: gm.Meta.Headroom(),
	}
	return readProcessResult(width, height, targets, hdrInfo)
}

func orientationArgs(orient int) []string {
	switch orient {
	case 2:
		return []string{"-flop"}
	case 3:
		return []string{"-rotate", "180"}
	case 4:
		return []string{"-flip"}
	case 5:
		return []string{"-transpose"}
	case 6:
		return []string{"-rotate", "90"}
	case 7:
		return []string{"-transverse"}
	case 8:
		return []string{"-rotate", "270"}
	default:
		return nil
	}
}

func readProcessResult(width, height int, targets []targetSpec, hdr *model.HDRInfo) (*ProcessResult, error) {
	variants := make([]Variant, 0, len(targets))
	for _, t := range targets {
		data, err := os.ReadFile(t.outPath)
		if err != nil {
			return nil, fmt.Errorf("read processed variant %s: %w", t.level, err)
		}
		variants = append(variants, Variant{
			Level:       t.level,
			Filename:    t.filename,
			ContentType: t.contentType,
			Data:        data,
		})
	}
	return &ProcessResult{
		Width:    width,
		Height:   height,
		Variants: variants,
		HDR:      hdr,
	}, nil
}

func (p *MagickProcessor) runCmd(ctx context.Context, bin string, args ...string) error {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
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
