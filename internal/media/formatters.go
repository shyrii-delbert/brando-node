package media

import (
	"fmt"
	"math"
	"strconv"
)

const ProcessedImageFormat = "webp"

func ConvertEvString(ev *float64) *string {
	if ev == nil {
		return nil
	}
	v := *ev
	if v == 0 {
		v = 0 // avoid "-0.0 ev"
	}
	prefix := ""
	if v > 0 {
		prefix = "+"
	}
	s := fmt.Sprintf("%s%.1f ev", prefix, v)
	return &s
}

func ConvertExposureTime(t *float64) *string {
	if t == nil {
		return nil
	}
	v := *t
	var target string
	if v < 1 && v > 0 {
		target = fmt.Sprintf("1/%.0f", 1/v)
	} else {
		target = fmt.Sprintf("%.0f", v)
	}
	s := target + "s"
	return &s
}

func ConvertFocalLength(fl *float64) *string {
	if fl == nil {
		return nil
	}
	s := fmt.Sprintf("%.0f mm", *fl)
	return &s
}

func ConvertFNumber(fn *float64) *string {
	if fn == nil {
		return nil
	}
	s := "ƒ " + strconv.FormatFloat(*fn, 'f', -1, 64)
	return &s
}

func ConvertISO(iso *int) *string {
	if iso == nil {
		return nil
	}
	s := fmt.Sprintf("ISO %d", *iso)
	return &s
}

func GetProcessedImageFilename(baseName, level, ext string) string {
	if ext == "" {
		ext = ProcessedImageFormat
	}
	return fmt.Sprintf("%s_%s.%s", baseName, level, ext)
}

func GetProxyLevels(originHeight, originWidth int) []string {
	shortSide := min(originHeight, originWidth)
	levels := make([]string, 0, 3)
	for _, res := range []int{480, 720, 1080} {
		if shortSide > res {
			levels = append(levels, fmt.Sprintf("%dp", res))
		}
	}
	return levels
}

func GetResizeDimensionsByShortSide(targetShortSide, originHeight, originWidth int) (width, height int) {
	if originWidth > originHeight {
		return int(math.Floor((float64(originWidth) / float64(originHeight)) * float64(targetShortSide))), targetShortSide
	}
	return targetShortSide, int(math.Floor((float64(originHeight) / float64(originWidth)) * float64(targetShortSide)))
}

func GetResizeDimensionsByLongSide(targetMaxLength, originHeight, originWidth int) (width, height int) {
	ratio := float64(originWidth) / float64(originHeight)
	if originWidth > originHeight {
		return targetMaxLength, int(math.Floor(float64(targetMaxLength) / ratio))
	}
	return int(math.Floor(float64(targetMaxLength) * ratio)), targetMaxLength
}

func CalcWatermarkGeometry(width, height int) (size, posX, posY int) {
	shortSide := min(width, height)
	size = max(int(math.Round(float64(shortSide)*0.1)), 48)
	margin := max(int(math.Round(float64(shortSide)*0.03)), 16)
	posX = int(math.Round(float64(width-size) / 2.0))
	posY = height - size - margin
	return size, posX, posY
}
