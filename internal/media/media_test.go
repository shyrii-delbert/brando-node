package media

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFormatters(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	i := func(v int) *int { return &v }

	if got := *ConvertEvString(f(0.33333333)); got != "+1/3 ev" {
		t.Fatalf("ConvertEvString(+0.33) = %q", got)
	}
	if got := *ConvertEvString(f(0.66666666)); got != "+2/3 ev" {
		t.Fatalf("ConvertEvString(+0.67) = %q", got)
	}
	if got := *ConvertEvString(f(-1.33333333)); got != "-1 1/3 ev" {
		t.Fatalf("ConvertEvString(-1.33) = %q", got)
	}
	if got := *ConvertEvString(f(0.5)); got != "+1/2 ev" {
		t.Fatalf("ConvertEvString(+0.5) = %q", got)
	}
	if got := *ConvertEvString(f(0)); got != "0 ev" {
		t.Fatalf("ConvertEvString(0) = %q", got)
	}
	if got := *ConvertEvString(f(-1)); got != "-1 ev" {
		t.Fatalf("ConvertEvString(-1) = %q", got)
	}
	if got := *ConvertExposureTime(f(0.008)); got != "1/125s" {
		t.Fatalf("ConvertExposureTime(0.008) = %q", got)
	}
	if got := *ConvertExposureTime(f(0.5)); got != "1/2s" {
		t.Fatalf("ConvertExposureTime(0.5) = %q", got)
	}
	if got := *ConvertExposureTime(f(0.6)); got != "0.6s" {
		t.Fatalf("ConvertExposureTime(0.6) = %q", got)
	}
	if got := *ConvertExposureTime(f(1.5)); got != "1.5s" {
		t.Fatalf("ConvertExposureTime(1.5) = %q", got)
	}
	if got := *ConvertExposureTime(f(2)); got != "2s" {
		t.Fatalf("ConvertExposureTime(2) = %q", got)
	}
	if got := *ConvertFocalLength(f(35.2)); got != "35 mm" {
		t.Fatalf("ConvertFocalLength = %q", got)
	}
	if got := *ConvertFNumber(f(2.8)); got != "ƒ 2.8" {
		t.Fatalf("ConvertFNumber = %q", got)
	}
	if got := *ConvertFNumber(f(1.77999997)); got != "ƒ 1.8" {
		t.Fatalf("ConvertFNumber(1.77999997) = %q", got)
	}
	if got := *ConvertFNumber(f(4.0)); got != "ƒ 4" {
		t.Fatalf("ConvertFNumber(4.0) = %q", got)
	}
	if got := *ConvertISO(i(100)); got != "ISO 100" {
		t.Fatalf("ConvertISO = %q", got)
	}

	if got := GetProxyLevels(4000, 900); !reflect.DeepEqual(got, []string{"480p", "720p"}) {
		t.Fatalf("GetProxyLevels(4000,900) = %v", got)
	}
	if got := GetProxyLevels(900, 4000); !reflect.DeepEqual(got, []string{"480p", "720p"}) {
		t.Fatalf("GetProxyLevels(900,4000) = %v", got)
	}
	if got := GetProxyLevels(4000, 3000); !reflect.DeepEqual(got, []string{"480p", "720p", "1080p"}) {
		t.Fatalf("GetProxyLevels(4000,3000) = %v", got)
	}

	w, h := GetResizeDimensionsByShortSide(1080, 3000, 4000)
	if w != 1440 || h != 1080 {
		t.Fatalf("horizontal resize = %dx%d, want 1440x1080", w, h)
	}
	w, h = GetResizeDimensionsByShortSide(1080, 4000, 3000)
	if w != 1080 || h != 1440 {
		t.Fatalf("vertical resize = %dx%d, want 1080x1440", w, h)
	}

	if got := GetProcessedImageFilename("sample", "origin", ""); got != "sample_origin.webp" {
		t.Fatalf("filename = %q", got)
	}
}

func TestDetectImageExt(t *testing.T) {
	heic := make([]byte, 24)
	heic[3] = 24
	copy(heic[4:8], "ftyp")
	copy(heic[8:12], "heic")

	heif := make([]byte, 24)
	heif[3] = 24
	copy(heif[4:8], "ftyp")
	copy(heif[8:12], "mif1")

	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"jpg", []byte{0xFF, 0xD8, 0xFF, 0xE0}, "jpg"},
		{"png", []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, "png"},
		{"gif", []byte("GIF89a1234"), "gif"},
		{"webp", []byte("RIFF\x00\x00\x00\x00WEBP"), "webp"},
		{"heic", heic, "heic"},
		{"heif", heif, "heif"},
		{"text", []byte("hello world"), ""},
	}
	for _, tc := range cases {
		if got := DetectImageExt(tc.data); got != tc.want {
			t.Errorf("%s: DetectImageExt = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestParseMotionPhoto(t *testing.T) {
	if got := ParseMotionPhoto([]byte("plain jpeg bytes")); got != nil {
		t.Fatalf("expected nil for plain image, got %+v", got)
	}

	video := []byte{0, 0, 0, 24, 102, 116, 121, 112, 109, 112, 52, 50}
	xmp := `
    <x:xmpmeta>
      <Container:Directory>
        <Container:Item Item:Semantic="Primary" Item:Mime="image/jpeg" Item:Length="0" />
        <Container:Item Item:Semantic="MotionPhoto" Item:Mime="video/mp4" Item:Length="12" Item:Padding="0" />
      </Container:Directory>
      <GCamera:MotionPhotoPresentationTimestampUs>123456</GCamera:MotionPhotoPresentationTimestampUs>
    </x:xmpmeta>`
	buf := append([]byte(xmp), video...)
	got := ParseMotionPhoto(buf)
	if got == nil {
		t.Fatalf("expected motion photo from Container:Item")
	}
	if !bytes.Equal(got.VideoBytes, video) || got.MIME != "video/mp4" || got.Extension != "mp4" || got.PresentationTimestampUs == nil || *got.PresentationTimestampUs != 123456 {
		t.Fatalf("unexpected container motion photo: %+v", got)
	}

	legacyVideo := []byte{0, 0, 0, 16, 102, 116, 121, 112, 113, 116}
	legacyXMP := `<x:xmpmeta GCamera:MicroVideo="1" GCamera:MicroVideoOffset="10" GCamera:MicroVideoPresentationTimestampUs="42" />`
	gotLegacy := ParseMotionPhoto(append([]byte(legacyXMP), legacyVideo...))
	if gotLegacy == nil || !bytes.Equal(gotLegacy.VideoBytes, legacyVideo) || gotLegacy.PresentationTimestampUs == nil || *gotLegacy.PresentationTimestampUs != 42 {
		t.Fatalf("unexpected legacy motion photo: %+v", gotLegacy)
	}

	if gotOOB := ParseMotionPhoto([]byte(`<x:xmpmeta GCamera:MicroVideo="1" GCamera:MicroVideoOffset="9999" />`)); gotOOB != nil {
		t.Fatalf("expected nil for out-of-bounds offset")
	}
}

func TestMagickProcessorRealImagePipeline(t *testing.T) {
	if _, err := exec.LookPath("magick"); err != nil {
		t.Skip("magick not installed locally")
	}

	tmpDir := t.TempDir()
	inPath := filepath.Join(tmpDir, "sample.png")
	img := image.NewRGBA(image.Rect(0, 0, 1600, 1200))
	for y := 0; y < 1200; y++ {
		for x := 0; x < 1600; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 120, A: 255})
		}
	}
	f, err := os.Create(inPath)
	if err != nil {
		t.Fatalf("create sample png: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode sample png: %v", err)
	}
	_ = f.Close()

	proc := NewMagickProcessor(2)
	res, err := proc.Process(context.Background(), inPath, "testimg")
	if err != nil {
		t.Fatalf("Process failed: %v", err)
	}
	if res.Width != 1600 || res.Height != 1200 {
		t.Fatalf("unexpected dims: %dx%d", res.Width, res.Height)
	}
	if len(res.Variants) != 4 {
		t.Fatalf("expected 4 variants (origin,480p,720p,1080p), got %d", len(res.Variants))
	}
	for _, v := range res.Variants {
		if v.ContentType != "image/webp" {
			t.Fatalf("variant %s contentType = %q", v.Level, v.ContentType)
		}
		if DetectImageExt(v.Data) != "webp" {
			t.Fatalf("variant %s is not valid webp (len=%d)", v.Level, len(v.Data))
		}
	}
}
