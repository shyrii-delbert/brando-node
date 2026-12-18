package media

import (
	"fmt"
	"math"
	"strings"
)

const ProcessedImageFormat = "webp"

func formatOneDecimalTrimmed(v float64) string {
	rounded := math.Round(v*10) / 10
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.1f", rounded), "0"), ".")
}

func ConvertEvString(ev *float64) *string {
	if ev == nil {
		return nil
	}
	v := *ev
	abs := math.Abs(v)
	if abs < 0.05 {
		s := "0 ev"
		return &s
	}
	sign := "-"
	if v > 0 {
		sign = "+"
	}

	whole := int(math.Floor(abs))
	frac := abs - float64(whole)
	var s string
	switch {
	case frac < 0.05:
		s = fmt.Sprintf("%s%d ev", sign, whole)
	case 1-frac < 0.05:
		s = fmt.Sprintf("%s%d ev", sign, whole+1)
	case math.Abs(frac-1.0/3.0) <= 0.05:
		if whole > 0 {
			s = fmt.Sprintf("%s%d 1/3 ev", sign, whole)
		} else {
			s = fmt.Sprintf("%s1/3 ev", sign)
		}
	case math.Abs(frac-0.5) <= 0.05:
		if whole > 0 {
			s = fmt.Sprintf("%s%d 1/2 ev", sign, whole)
		} else {
			s = fmt.Sprintf("%s1/2 ev", sign)
		}
	case math.Abs(frac-2.0/3.0) <= 0.05:
		if whole > 0 {
			s = fmt.Sprintf("%s%d 2/3 ev", sign, whole)
		} else {
			s = fmt.Sprintf("%s2/3 ev", sign)
		}
	default:
		s = fmt.Sprintf("%s%s ev", sign, formatOneDecimalTrimmed(abs))
	}
	return &s
}

func ConvertExposureTime(t *float64) *string {
	if t == nil {
		return nil
	}
	v := *t
	var target string
	if v < 1 && v > 0 {
		inv := 1 / v
		denom := math.Round(inv)
		if denom >= 2 && (v < 0.35 || math.Abs(inv-denom)/inv < 0.08) {
			target = fmt.Sprintf("1/%.0f", denom)
		} else {
			target = formatOneDecimalTrimmed(v)
		}
	} else {
		target = formatOneDecimalTrimmed(v)
	}
	s := target + "s"
	return &s
}

func ConvertFocalLength(fl *float64) *string {
	if fl == nil {
		return nil
	}
	s := fmt.Sprintf("%.0f mm", math.Round(*fl))
	return &s
}

func ConvertFNumber(fn *float64) *string {
	if fn == nil {
		return nil
	}
	s := "ƒ " + formatOneDecimalTrimmed(*fn)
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
