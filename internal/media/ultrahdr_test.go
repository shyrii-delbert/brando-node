package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGainMapMetadataMathAndCfg(t *testing.T) {
	// Case 1: minBoost = 1.0 (0 EV) -> neutral pixel must be 0
	m1 := GainMapMetadata{
		MinContentBoost:   [3]float64{1, 1, 1},
		MaxContentBoost:   [3]float64{math.Pow(2, 2.30045), math.Pow(2, 2.30045), math.Pow(2, 2.30045)},
		Gamma:             [3]float64{1, 1, 1},
		HDRCapacityMin:    1,
		HDRCapacityMax:    math.Pow(2, 2.30045),
		UseBaseColorSpace: true,
	}
	if got := m1.NeutralGainPixel(0); got != 0 {
		t.Fatalf("NeutralGainPixel(min=1) = %d, want 0", got)
	}
	if got := m1.Headroom(); math.Abs(got-4.93) > 0.01 {
		t.Fatalf("Headroom = %v, want ~4.93", got)
	}

	// Case 2: minBoost = 0.5 (-1 EV), maxBoost = 4.0 (+2 EV), gamma = 1 -> t = 1/3 -> round(85)
	m2 := GainMapMetadata{
		MinContentBoost: [3]float64{0.5, 0.5, 0.5},
		MaxContentBoost: [3]float64{4.0, 4.0, 4.0},
		Gamma:           [3]float64{1, 1, 1},
	}
	if got := m2.NeutralGainPixel(0); got != 85 {
		t.Fatalf("NeutralGainPixel(min=0.5,max=4) = %d, want 85", got)
	}
}

func TestParseISO21496Metadata(t *testing.T) {
	// Single-channel ISO 21496-1 payload matching Xiaomi 17 Ultra structure (61 bytes).
	buf := make([]byte, 61)
	buf[4] = 0x40 // single-channel, use_base_cg=true
	putU32 := func(off int, v uint32) { binary.BigEndian.PutUint32(buf[off:off+4], v) }
	putS32 := func(off int, v int32) { binary.BigEndian.PutUint32(buf[off:off+4], uint32(v)) }

	putU32(5, 0)
	putU32(9, 1) // base headroom = 0
	putU32(13, 145095)
	putU32(17, 100000) // alt headroom = 1.45095

	putS32(21, 0)
	putU32(25, 1) // min = 0
	putS32(29, 145095)
	putU32(33, 100000) // max = 1.45095
	putU32(37, 1)
	putU32(41, 1) // gamma = 1
	putS32(45, 0)
	putU32(49, 1) // base offset = 0
	putS32(53, 0)
	putU32(57, 1) // alt offset = 0

	meta, ok := parseISO21496Metadata(buf)
	if !ok {
		t.Fatalf("parseISO21496Metadata failed")
	}
	wantBoost := math.Pow(2, 1.45095)
	if math.Abs(meta.MaxContentBoost[0]-wantBoost) > 1e-4 {
		t.Fatalf("MaxContentBoost = %v, want %v", meta.MaxContentBoost[0], wantBoost)
	}
	if !meta.UseBaseColorSpace || meta.MultiChannel {
		t.Fatalf("unexpected flags: %+v", meta)
	}
}

func TestParseUltraHDRSyntheticAndMotionPhoto(t *testing.T) {
	// Build a minimal valid SDR JPEG + GainMap JPEG (with XMP hdrgm) + MP4 trailer.
	baseJPEG := encodeTestJPEG(t, 64, 48, false)
	gmRaw := encodeTestJPEG(t, 32, 24, true)
	gmXMP := `<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:hdrgm="http://ns.adobe.com/hdr-gain-map/1.0/" hdrgm:Version="1.0" hdrgm:GainMapMin="0" hdrgm:GainMapMax="2.0" hdrgm:Gamma="1" hdrgm:OffsetSDR="0" hdrgm:OffsetHDR="0" hdrgm:HDRCapacityMin="0" hdrgm:HDRCapacityMax="2.0" hdrgm:BaseRenditionIsHDR="False"/></rdf:RDF></x:xmpmeta>`
	gmJPEG := injectAPP1XMP(gmRaw, gmXMP)

	mp4 := []byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'm', 'p', '4', '2', 0, 0, 0, 0, 'i', 's', 'o', 'm', 'm', 'p', '4', '2'}
	primaryXMP := fmt.Sprintf(`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:hdrgm="http://ns.adobe.com/hdr-gain-map/1.0/" xmlns:Container="http://ns.google.com/photos/1.0/container/" xmlns:Item="http://ns.google.com/photos/1.0/container/item/" hdrgm:Version="1.0"><Container:Directory><rdf:Seq><rdf:li><Container:Item Item:Mime="image/jpeg" Item:Semantic="Primary"/></rdf:li><rdf:li><Container:Item Item:Mime="image/jpeg" Item:Semantic="GainMap" Item:Length="%d"/></rdf:li><rdf:li><Container:Item Item:Mime="video/mp4" Item:Semantic="MotionPhoto" Item:Length="%d" Item:Padding="0"/></rdf:li></rdf:Seq></Container:Directory></rdf:Description></rdf:RDF></x:xmpmeta>`, len(gmJPEG), len(mp4))

	primary := injectAPP1ExifOrientation(injectAPP1XMP(baseJPEG, primaryXMP), 6)
	combined := append(append(primary, gmJPEG...), mp4...)

	if ParseUltraHDR(baseJPEG) != nil {
		t.Fatalf("expected nil for plain SDR JPEG")
	}

	uhdr := ParseUltraHDR(combined)
	if uhdr == nil {
		t.Fatalf("expected ParseUltraHDR to succeed")
	}
	if uhdr.PrimaryOrientation != 6 {
		t.Fatalf("PrimaryOrientation = %d, want 6", uhdr.PrimaryOrientation)
	}
	if uhdr.GainMapWidth != 32 || uhdr.GainMapHeight != 24 || uhdr.GainMapChannels != 1 {
		t.Fatalf("unexpected gainmap geometry: %dx%d ch=%d", uhdr.GainMapWidth, uhdr.GainMapHeight, uhdr.GainMapChannels)
	}
	if math.Abs(uhdr.Meta.Headroom()-4.0) > 0.01 {
		t.Fatalf("Headroom = %v, want 4.0", uhdr.Meta.Headroom())
	}

	mp := ParseMotionPhoto(combined)
	if mp == nil || !bytes.Equal(mp.VideoBytes, mp4) {
		t.Fatalf("ParseMotionPhoto failed on combined UltraHDR+MotionPhoto: %+v", mp)
	}
}

func TestUltraHDRFallbackWhenToolMissing(t *testing.T) {
	if _, err := exec.LookPath("magick"); err != nil {
		t.Skip("magick not installed locally")
	}
	baseJPEG := encodeTestJPEG(t, 640, 480, false)
	gmRaw := encodeTestJPEG(t, 320, 240, true)
	gmXMP := `<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:hdrgm="http://ns.adobe.com/hdr-gain-map/1.0/" hdrgm:Version="1.0" hdrgm:GainMapMin="0" hdrgm:GainMapMax="1.5" hdrgm:Gamma="1"/></rdf:RDF></x:xmpmeta>`
	gmJPEG := injectAPP1XMP(gmRaw, gmXMP)
	primaryXMP := fmt.Sprintf(`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:hdrgm="http://ns.adobe.com/hdr-gain-map/1.0/" xmlns:Container="http://ns.google.com/photos/1.0/container/" xmlns:Item="http://ns.google.com/photos/1.0/container/item/" hdrgm:Version="1.0"><Container:Directory><rdf:Seq><rdf:li><Container:Item Item:Mime="image/jpeg" Item:Semantic="Primary"/></rdf:li><rdf:li><Container:Item Item:Mime="image/jpeg" Item:Semantic="GainMap" Item:Length="%d"/></rdf:li></rdf:Seq></Container:Directory></rdf:Description></rdf:RDF></x:xmpmeta>`, len(gmJPEG))
	combined := append(injectAPP1XMP(baseJPEG, primaryXMP), gmJPEG...)

	inPath := filepath.Join(t.TempDir(), "uhdr.jpg")
	if err := os.WriteFile(inPath, combined, 0o600); err != nil {
		t.Fatalf("write input: %v", err)
	}

	proc := NewMagickProcessor(1)
	proc.uhdrBin = "nonexistent-ultrahdr-bin"
	res, err := proc.Process(context.Background(), inPath, "fallback")
	if err != nil {
		t.Fatalf("expected fallback to SDR WebP, got err: %v", err)
	}
	if res.HDR != nil {
		t.Fatalf("expected nil HDR on fallback, got %+v", res.HDR)
	}
	for _, v := range res.Variants {
		if v.ContentType != "image/webp" {
			t.Fatalf("variant %s contentType = %q, want image/webp", v.Level, v.ContentType)
		}
	}
}

func TestRealDeviceUltraHDRSamples(t *testing.T) {
	sampleDir := os.Getenv("HDR_SAMPLES_DIR")
	if sampleDir == "" {
		sampleDir = "/tmp/hdr-samples"
	}
	entries, err := os.ReadDir(sampleDir)
	if err != nil || len(entries) == 0 {
		t.Skip("no real HDR samples mounted")
	}

	hasMagick := false
	hasUHDR := false
	if _, err := exec.LookPath("magick"); err == nil {
		hasMagick = true
	}
	if _, err := exec.LookPath("ultrahdr_app"); err == nil {
		hasUHDR = true
	}

	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		path := filepath.Join(sampleDir, ent.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		uhdr := ParseUltraHDR(raw)
		if uhdr == nil {
			t.Fatalf("%s: expected Ultra HDR gainmap", ent.Name())
		}
		mp := ParseMotionPhoto(raw)
		if mp == nil || !hasISOFTYP(mp.VideoBytes) {
			t.Fatalf("%s: expected valid MotionPhoto MP4", ent.Name())
		}
		t.Logf("%s: parsed gainmap=%dx%d ch=%d orient=%d headroom=%.2fx mp4=%dB",
			ent.Name(), uhdr.GainMapWidth, uhdr.GainMapHeight, uhdr.GainMapChannels,
			uhdr.PrimaryOrientation, uhdr.Meta.Headroom(), len(mp.VideoBytes))

		if !hasMagick || !hasUHDR {
			continue
		}

		proc := NewMagickProcessor(1)
		res, err := proc.Process(context.Background(), path, "sample")
		if err != nil {
			t.Fatalf("%s: Process failed: %v", ent.Name(), err)
		}
		if res.HDR == nil || res.HDR.Format != "ultrahdr" || res.HDR.Headroom <= 1.0 {
			t.Fatalf("%s: unexpected HDR info: %+v", ent.Name(), res.HDR)
		}

		for _, v := range res.Variants {
			if v.Level == "origin" || v.Level == "1080p" {
				if v.ContentType != "image/jpeg" {
					t.Fatalf("%s[%s]: want image/jpeg, got %s", ent.Name(), v.Level, v.ContentType)
				}
				if !bytes.Contains(v.Data, iso21496Header) {
					t.Fatalf("%s[%s]: missing ISO 21496-1 APP2 metadata", ent.Name(), v.Level)
				}
				if !bytes.Contains(v.Data, []byte("hdrgm:")) {
					t.Fatalf("%s[%s]: missing XMP hdrgm metadata", ent.Name(), v.Level)
				}
				if !bytes.Contains(v.Data, []byte("ICC_PROFILE\x00")) {
					t.Fatalf("%s[%s]: missing ICC_PROFILE (Display P3)", ent.Name(), v.Level)
				}
				outUHDR := ParseUltraHDR(v.Data)
				if outUHDR == nil {
					t.Fatalf("%s[%s]: output failed ParseUltraHDR re-parse", ent.Name(), v.Level)
				}
				if outUHDR.GainMapChannels != uhdr.GainMapChannels {
					t.Fatalf("%s[%s]: gainmap channels=%d, want %d", ent.Name(), v.Level, outUHDR.GainMapChannels, uhdr.GainMapChannels)
				}
				t.Logf("  -> %s: %dB, gm=%dx%d ch=%d headroom=%.2fx (ISO+XMP+ICC OK)",
					v.Level, len(v.Data), outUHDR.GainMapWidth, outUHDR.GainMapHeight, outUHDR.GainMapChannels, outUHDR.Meta.Headroom())
			} else {
				if v.ContentType != "image/webp" {
					t.Fatalf("%s[%s]: want image/webp, got %s", ent.Name(), v.Level, v.ContentType)
				}
			}
		}
	}
}

func encodeTestJPEG(t *testing.T, w, h int, gray bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	if gray {
		im := image.NewGray(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				im.SetGray(x, y, color.Gray{Y: uint8((x + y) % 256)})
			}
		}
		if err := jpeg.Encode(&buf, im, &jpeg.Options{Quality: 85}); err != nil {
			t.Fatalf("encode gray jpeg: %v", err)
		}
	} else {
		im := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				im.SetRGBA(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 180, A: 255})
			}
		}
		if err := jpeg.Encode(&buf, im, &jpeg.Options{Quality: 85}); err != nil {
			t.Fatalf("encode rgba jpeg: %v", err)
		}
	}
	return buf.Bytes()
}

func injectAPP1XMP(jpegBytes []byte, xmp string) []byte {
	payload := append(append([]byte{}, xmpHeader...), []byte(xmp)...)
	seg := make([]byte, 4+len(payload))
	seg[0], seg[1] = 0xFF, 0xE1
	binary.BigEndian.PutUint16(seg[2:4], uint16(len(payload)+2))
	copy(seg[4:], payload)
	out := make([]byte, 0, len(jpegBytes)+len(seg))
	out = append(out, jpegBytes[:2]...)
	out = append(out, seg...)
	out = append(out, jpegBytes[2:]...)
	return out
}

func injectAPP1ExifOrientation(jpegBytes []byte, orient uint16) []byte {
	// Little-endian TIFF header + 1 IFD entry (Orientation tag 0x0112).
	tiff := make([]byte, 8+2+12+4)
	copy(tiff[0:2], "II")
	binary.LittleEndian.PutUint16(tiff[2:4], 42)
	binary.LittleEndian.PutUint32(tiff[4:8], 8)
	binary.LittleEndian.PutUint16(tiff[8:10], 1)
	binary.LittleEndian.PutUint16(tiff[10:12], 0x0112)
	binary.LittleEndian.PutUint16(tiff[12:14], 3) // SHORT
	binary.LittleEndian.PutUint32(tiff[14:18], 1)
	binary.LittleEndian.PutUint16(tiff[18:20], orient)

	payload := append(append([]byte{}, exifHeader...), tiff...)
	seg := make([]byte, 4+len(payload))
	seg[0], seg[1] = 0xFF, 0xE1
	binary.BigEndian.PutUint16(seg[2:4], uint16(len(payload)+2))
	copy(seg[4:], payload)
	out := make([]byte, 0, len(jpegBytes)+len(seg))
	out = append(out, jpegBytes[:2]...)
	out = append(out, seg...)
	out = append(out, jpegBytes[2:]...)
	return out
}
