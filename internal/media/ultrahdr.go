package media

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	xmpHeader      = []byte("http://ns.adobe.com/xap/1.0/\x00")
	iso21496Header = []byte("urn:iso:std:iso:ts:21496:-1\x00")
	mpfHeader      = []byte("MPF\x00")
	exifHeader     = []byte("Exif\x00\x00")
)

type GainMapMetadata struct {
	MaxContentBoost   [3]float64 // linear boost factors (>= 1.0 for HDR highlights)
	MinContentBoost   [3]float64 // linear boost factors
	Gamma             [3]float64
	OffsetSDR         [3]float64
	OffsetHDR         [3]float64
	HDRCapacityMin    float64 // linear
	HDRCapacityMax    float64 // linear
	UseBaseColorSpace bool
	MultiChannel      bool
}

// Headroom returns the rounded peak linear luminance boost (e.g., 2.73 or 4.93).
func (m GainMapMetadata) Headroom() float64 {
	peak := m.MaxContentBoost[0]
	for _, v := range m.MaxContentBoost[1:] {
		if v > peak {
			peak = v
		}
	}
	return math.Round(peak*100) / 100
}

// NeutralGainPixel returns the 8-bit gainmap sample value that evaluates to gain = 1.0 (0 EV).
func (m GainMapMetadata) NeutralGainPixel(ch int) uint8 {
	minLog := math.Log2(math.Max(m.MinContentBoost[ch], 1e-6))
	maxLog := math.Log2(math.Max(m.MaxContentBoost[ch], 1e-6))
	if maxLog <= minLog || minLog >= 0 {
		return 0
	}
	if maxLog <= 0 {
		return 255
	}
	t := (0 - minLog) / (maxLog - minLog)
	gamma := m.Gamma[ch]
	if gamma <= 0 {
		gamma = 1
	}
	v := math.Pow(t, gamma) * 255.0
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(math.Round(v))
}

// FormatMetadataCfg renders the metadata.cfg accepted by libultrahdr's ultrahdr_app (-f).
func (m GainMapMetadata) FormatMetadataCfg() string {
	useBase := 0
	if m.UseBaseColorSpace {
		useBase = 1
	}
	return fmt.Sprintf(
		"--maxContentBoost %.6f %.6f %.6f\n"+
			"--minContentBoost %.6f %.6f %.6f\n"+
			"--gamma %.6f %.6f %.6f\n"+
			"--offsetSdr %.6f %.6f %.6f\n"+
			"--offsetHdr %.6f %.6f %.6f\n"+
			"--hdrCapacityMin %.6f\n"+
			"--hdrCapacityMax %.6f\n"+
			"--useBaseColorSpace %d\n",
		m.MaxContentBoost[0], m.MaxContentBoost[1], m.MaxContentBoost[2],
		m.MinContentBoost[0], m.MinContentBoost[1], m.MinContentBoost[2],
		m.Gamma[0], m.Gamma[1], m.Gamma[2],
		m.OffsetSDR[0], m.OffsetSDR[1], m.OffsetSDR[2],
		m.OffsetHDR[0], m.OffsetHDR[1], m.OffsetHDR[2],
		m.HDRCapacityMin,
		m.HDRCapacityMax,
		useBase,
	)
}

type UltraHDRGainMap struct {
	GainMapJPEG        []byte
	GainMapWidth       int
	GainMapHeight      int
	GainMapChannels    int // 1 (grayscale) or 3 (RGB/YCbCr)
	PrimaryOrientation int // EXIF orientation 1..8 (defaults to 1)
	Meta               GainMapMetadata
}

type mpEntry struct {
	absOffset int
	size      int
}

type jpegScan struct {
	endPos      int
	orientation int
	width       int
	height      int
	channels    int
	xmp         string
	iso21496    []byte
	mpEntries   []mpEntry
}

// ParseUltraHDR inspects a JPEG byte stream and extracts an Ultra HDR / ISO 21496-1 Gain Map if present.
// Returns nil for plain SDR JPEGs, non-JPEGs, or unsupported/malformed gain map payloads.
func ParseUltraHDR(buf []byte) *UltraHDRGainMap {
	if len(buf) < 4 || buf[0] != 0xFF || buf[1] != 0xD8 {
		return nil
	}
	if !bytes.Contains(buf, []byte("hdr-gain-map")) && !bytes.Contains(buf, iso21496Header) {
		return nil
	}

	primary := scanJPEG(buf, 0)
	if primary == nil || primary.endPos <= 0 {
		return nil
	}
	orient := primary.orientation
	if orient < 1 || orient > 8 {
		orient = 1
	}

	// Collect candidate secondary JPEG slices (MPF first, then GContainer GainMap item).
	type span struct{ start, end int }
	var candidates []span
	for i, e := range primary.mpEntries {
		if i == 0 || e.absOffset <= 0 || e.size <= 4 {
			continue
		}
		if e.absOffset+e.size <= len(buf) {
			candidates = append(candidates, span{e.absOffset, e.absOffset + e.size})
		}
	}
	if len(candidates) == 0 && primary.xmp != "" {
		if off, length, ok := findContainerGainMapSpan(primary.xmp, primary.endPos, len(buf)); ok {
			candidates = append(candidates, span{off, off + length})
		}
	}

	for _, c := range candidates {
		gmSlice := buf[c.start:c.end]
		if len(gmSlice) < 4 || gmSlice[0] != 0xFF || gmSlice[1] != 0xD8 {
			continue
		}
		gmScan := scanJPEG(gmSlice, 0)
		if gmScan == nil || gmScan.width <= 0 || gmScan.height <= 0 {
			continue
		}
		meta, ok := parseGainMapMeta(gmScan.iso21496, gmScan.xmp)
		if !ok {
			continue
		}
		if meta.Headroom() <= 1.001 {
			continue
		}
		gmCopy := make([]byte, len(gmSlice))
		copy(gmCopy, gmSlice)
		ch := gmScan.channels
		if ch != 1 && ch != 3 {
			ch = 1
		}
		return &UltraHDRGainMap{
			GainMapJPEG:        gmCopy,
			GainMapWidth:       gmScan.width,
			GainMapHeight:      gmScan.height,
			GainMapChannels:    ch,
			PrimaryOrientation: orient,
			Meta:               meta,
		}
	}
	return nil
}

func scanJPEG(buf []byte, start int) *jpegScan {
	if start+2 > len(buf) || buf[start] != 0xFF || buf[start+1] != 0xD8 {
		return nil
	}
	out := &jpegScan{}
	pos := start + 2
	for pos < len(buf)-1 {
		if buf[pos] != 0xFF {
			pos++
			continue
		}
		for pos < len(buf) && buf[pos] == 0xFF {
			pos++
		}
		if pos >= len(buf) {
			break
		}
		marker := buf[pos]
		pos++

		if marker == 0xD9 { // EOI
			out.endPos = pos
			return out
		}
		if marker == 0xDA { // SOS: scan entropy-coded data to unescaped EOI
			if pos+2 > len(buf) {
				return nil
			}
			segLen := int(binary.BigEndian.Uint16(buf[pos : pos+2]))
			i := pos + segLen
			for i < len(buf)-1 {
				if buf[i] == 0xFF {
					nxt := buf[i+1]
					if nxt == 0x00 || (nxt >= 0xD0 && nxt <= 0xD7) {
						i += 2
						continue
					}
					if nxt == 0xD9 {
						out.endPos = i + 2
						return out
					}
					if nxt == 0xFF {
						i++
						continue
					}
				}
				i++
			}
			out.endPos = len(buf)
			return out
		}
		if (marker >= 0xD0 && marker <= 0xD8) || marker == 0x01 {
			continue
		}
		if pos+2 > len(buf) {
			return nil
		}
		segLen := int(binary.BigEndian.Uint16(buf[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(buf) {
			return nil
		}
		payload := buf[pos+2 : pos+segLen]

		switch marker {
		case 0xE1: // APP1
			if bytes.HasPrefix(payload, exifHeader) && out.orientation == 0 {
				out.orientation = parseExifOrientation(payload[len(exifHeader):])
			} else if bytes.HasPrefix(payload, xmpHeader) {
				out.xmp += string(payload[len(xmpHeader):])
			}
		case 0xE2: // APP2
			if bytes.HasPrefix(payload, mpfHeader) {
				tiffBase := pos + 2 + len(mpfHeader)
				out.mpEntries = parseMPFEntries(payload[len(mpfHeader):], tiffBase, start)
			} else if bytes.HasPrefix(payload, iso21496Header) {
				raw := payload[len(iso21496Header):]
				if len(raw) > len(out.iso21496) {
					out.iso21496 = raw
				}
			}
		case 0xC0, 0xC1, 0xC2: // SOF0/1/2
			if len(payload) >= 6 && out.width == 0 {
				out.height = int(binary.BigEndian.Uint16(payload[1:3]))
				out.width = int(binary.BigEndian.Uint16(payload[3:5]))
				out.channels = int(payload[5])
			}
		}
		pos += segLen
	}
	return out
}

func parseExifOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 0
	}
	var bo binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 0
	}
	ifdOff := int(bo.Uint32(tiff[4:8]))
	if ifdOff < 0 || ifdOff+2 > len(tiff) {
		return 0
	}
	count := int(bo.Uint16(tiff[ifdOff : ifdOff+2]))
	for i := 0; i < count; i++ {
		e := ifdOff + 2 + i*12
		if e+12 > len(tiff) {
			break
		}
		tag := bo.Uint16(tiff[e : e+2])
		if tag == 0x0112 {
			return int(bo.Uint16(tiff[e+8 : e+10]))
		}
	}
	return 0
}

func parseMPFEntries(tiff []byte, tiffBase, primaryStart int) []mpEntry {
	if len(tiff) < 8 {
		return nil
	}
	var bo binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return nil
	}
	ifdOff := int(bo.Uint32(tiff[4:8]))
	if ifdOff < 0 || ifdOff+2 > len(tiff) {
		return nil
	}
	count := int(bo.Uint16(tiff[ifdOff : ifdOff+2]))
	for i := 0; i < count; i++ {
		e := ifdOff + 2 + i*12
		if e+12 > len(tiff) {
			break
		}
		tag := bo.Uint16(tiff[e : e+2])
		if tag != 0xB002 {
			continue
		}
		byteCount := int(bo.Uint32(tiff[e+4 : e+8]))
		valOff := int(bo.Uint32(tiff[e+8 : e+12]))
		if valOff < 0 || valOff+byteCount > len(tiff) {
			return nil
		}
		n := byteCount / 16
		entries := make([]mpEntry, 0, n)
		for m := 0; m < n; m++ {
			mo := valOff + m*16
			size := int(bo.Uint32(tiff[mo+4 : mo+8]))
			off := int(bo.Uint32(tiff[mo+8 : mo+12]))
			abs := primaryStart
			if off > 0 {
				abs = tiffBase + off
			}
			entries = append(entries, mpEntry{absOffset: abs, size: size})
		}
		return entries
	}
	return nil
}

func findContainerGainMapSpan(xmp string, primaryEnd, totalLen int) (int, int, bool) {
	items := reContainerItem.FindAllString(xmp, -1)
	cursor := primaryEnd
	for i, item := range items {
		semantic := matchFirst(reAttrSemantic, item)
		padding, _ := strconv.Atoi(matchFirst(reAttrPadding, item))
		if padding < 0 {
			padding = 0
		}
		if i == 0 || strings.EqualFold(semantic, "Primary") {
			cursor += padding
			continue
		}
		length, ok := parsePositiveInt(matchFirst(reAttrLength, item))
		if !ok {
			return 0, 0, false
		}
		if strings.EqualFold(semantic, "GainMap") {
			if cursor+length <= totalLen {
				return cursor, length, true
			}
			return 0, 0, false
		}
		cursor += length + padding
	}
	return 0, 0, false
}

func parseGainMapMeta(isoRaw []byte, xmp string) (GainMapMetadata, bool) {
	if len(isoRaw) > 4 {
		if meta, ok := parseISO21496Metadata(isoRaw); ok {
			return meta, true
		}
	}
	if xmp != "" {
		return parseXMPGainMapMetadata(xmp)
	}
	return GainMapMetadata{}, false
}

func parseISO21496Metadata(raw []byte) (GainMapMetadata, bool) {
	// ISO 21496-1 payload: min_ver(2) + writer_ver(2) + flags(1) + base/alt headroom(16) + 1 or 3 channel blocks(40 each).
	if len(raw) < 4+1+16+40 {
		return GainMapMetadata{}, false
	}
	flags := raw[4]
	isMulti := (flags & 0x80) != 0
	useBase := (flags & 0x40) != 0

	chCount := 1
	if isMulti {
		chCount = 3
	}
	if len(raw) < 21+chCount*40 {
		return GainMapMetadata{}, false
	}

	readU32 := func(off int) float64 { return float64(binary.BigEndian.Uint32(raw[off : off+4])) }
	readS32 := func(off int) float64 { return float64(int32(binary.BigEndian.Uint32(raw[off : off+4]))) }
	readURat := func(off int) (float64, bool) {
		den := readU32(off + 4)
		if den == 0 {
			return 0, false
		}
		return readU32(off) / den, true
	}
	readSRat := func(off int) (float64, bool) {
		den := readU32(off + 4)
		if den == 0 {
			return 0, false
		}
		return readS32(off) / den, true
	}

	baseHeadroom, ok1 := readURat(5)
	altHeadroom, ok2 := readURat(13)
	if !ok1 || !ok2 {
		return GainMapMetadata{}, false
	}
	// Only SDR-base -> HDR-alternate renditions are supported.
	if baseHeadroom > altHeadroom {
		return GainMapMetadata{}, false
	}

	meta := GainMapMetadata{
		HDRCapacityMin:    math.Pow(2, baseHeadroom),
		HDRCapacityMax:    math.Pow(2, altHeadroom),
		UseBaseColorSpace: useBase,
		MultiChannel:      isMulti,
	}

	pos := 21
	for c := 0; c < chCount; c++ {
		gMinLog, okA := readSRat(pos)
		gMaxLog, okB := readSRat(pos + 8)
		gamma, okC := readURat(pos + 16)
		baseOff, okD := readSRat(pos + 24)
		altOff, okE := readSRat(pos + 32)
		if !okA || !okB || !okC || !okD || !okE || gamma <= 0 {
			return GainMapMetadata{}, false
		}
		meta.MinContentBoost[c] = math.Pow(2, gMinLog)
		meta.MaxContentBoost[c] = math.Pow(2, gMaxLog)
		meta.Gamma[c] = gamma
		meta.OffsetSDR[c] = baseOff
		meta.OffsetHDR[c] = altOff
		pos += 40
	}
	if !isMulti {
		for c := 1; c < 3; c++ {
			meta.MinContentBoost[c] = meta.MinContentBoost[0]
			meta.MaxContentBoost[c] = meta.MaxContentBoost[0]
			meta.Gamma[c] = meta.Gamma[0]
			meta.OffsetSDR[c] = meta.OffsetSDR[0]
			meta.OffsetHDR[c] = meta.OffsetHDR[0]
		}
	}
	return meta, true
}

func parseXMPGainMapMetadata(xmp string) (GainMapMetadata, bool) {
	if !strings.Contains(xmp, "hdrgm:") {
		return GainMapMetadata{}, false
	}
	if baseIsHDR, ok := parseXMPBool(xmp, "BaseRenditionIsHDR"); ok && baseIsHDR {
		return GainMapMetadata{}, false
	}

	maxLog, multiMax, ok := parseXMPFloats(xmp, "GainMapMax")
	if !ok {
		return GainMapMetadata{}, false
	}
	minLog, multiMin, ok := parseXMPFloats(xmp, "GainMapMin")
	if !ok {
		minLog = [3]float64{0, 0, 0}
	}
	gamma, multiGamma, ok := parseXMPFloats(xmp, "Gamma")
	if !ok {
		gamma = [3]float64{1, 1, 1}
	}
	offSDR, multiOffSDR, ok := parseXMPFloats(xmp, "OffsetSDR")
	if !ok {
		offSDR = [3]float64{1.0 / 64.0, 1.0 / 64.0, 1.0 / 64.0}
	}
	offHDR, multiOffHDR, ok := parseXMPFloats(xmp, "OffsetHDR")
	if !ok {
		offHDR = [3]float64{1.0 / 64.0, 1.0 / 64.0, 1.0 / 64.0}
	}

	capMinLog := 0.0
	if v, _, ok := parseXMPFloats(xmp, "HDRCapacityMin"); ok {
		capMinLog = v[0]
	}
	capMaxLog := max(maxLog[0], max(maxLog[1], maxLog[2]))
	if v, _, ok := parseXMPFloats(xmp, "HDRCapacityMax"); ok {
		capMaxLog = v[0]
	}

	meta := GainMapMetadata{
		HDRCapacityMin:    math.Pow(2, capMinLog),
		HDRCapacityMax:    math.Pow(2, capMaxLog),
		UseBaseColorSpace: true,
		MultiChannel:      multiMax || multiMin || multiGamma || multiOffSDR || multiOffHDR,
	}
	for c := 0; c < 3; c++ {
		if gamma[c] <= 0 {
			gamma[c] = 1
		}
		meta.MinContentBoost[c] = math.Pow(2, minLog[c])
		meta.MaxContentBoost[c] = math.Pow(2, maxLog[c])
		meta.Gamma[c] = gamma[c]
		meta.OffsetSDR[c] = offSDR[c]
		meta.OffsetHDR[c] = offHDR[c]
	}
	return meta, true
}

func parseXMPBool(xmp, name string) (bool, bool) {
	re := regexp.MustCompile(`hdrgm:` + name + `="([^"]+)"`)
	if m := re.FindStringSubmatch(xmp); len(m) == 2 {
		return strings.EqualFold(strings.TrimSpace(m[1]), "true"), true
	}
	return false, false
}

func parseXMPFloats(xmp, name string) ([3]float64, bool, bool) {
	reAttr := regexp.MustCompile(`hdrgm:` + name + `="([^"]+)"`)
	if m := reAttr.FindStringSubmatch(xmp); len(m) == 2 {
		if v, err := strconv.ParseFloat(strings.TrimSpace(m[1]), 64); err == nil {
			return [3]float64{v, v, v}, false, true
		}
	}
	reTag := regexp.MustCompile(`(?s)<hdrgm:` + name + `\b[^>]*>(.*?)</hdrgm:` + name + `>`)
	if m := reTag.FindStringSubmatch(xmp); len(m) == 2 {
		body := strings.TrimSpace(m[1])
		reLi := regexp.MustCompile(`<rdf:li[^>]*>([^<]+)</rdf:li>`)
		items := reLi.FindAllStringSubmatch(body, 3)
		if len(items) == 3 {
			var vals [3]float64
			for i := 0; i < 3; i++ {
				v, err := strconv.ParseFloat(strings.TrimSpace(items[i][1]), 64)
				if err != nil {
					return [3]float64{}, false, false
				}
				vals[i] = v
			}
			return vals, true, true
		}
		if v, err := strconv.ParseFloat(body, 64); err == nil {
			return [3]float64{v, v, v}, false, true
		}
	}
	return [3]float64{}, false, false
}
