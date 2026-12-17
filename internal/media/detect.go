package media

import (
	"bytes"
	"encoding/binary"
)

var supportedImageExts = map[string]struct{}{
	"gif":  {},
	"bmp":  {},
	"jpg":  {},
	"jpeg": {},
	"png":  {},
	"webp": {},
	"heic": {},
	"heif": {},
}

// DetectImageExt inspects magic bytes and returns a normalized lowercase extension
// (e.g. "jpg", "png", "webp", "gif", "bmp", "heic", "heif") or "" if unrecognized.
func DetectImageExt(head []byte) string {
	if len(head) >= 3 && head[0] == 0xFF && head[1] == 0xD8 && head[2] == 0xFF {
		return "jpg"
	}
	if len(head) >= 8 && bytes.Equal(head[:8], []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		return "png"
	}
	if len(head) >= 6 && (bytes.Equal(head[:6], []byte("GIF87a")) || bytes.Equal(head[:6], []byte("GIF89a"))) {
		return "gif"
	}
	if len(head) >= 12 && bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP")) {
		return "webp"
	}
	if len(head) >= 26 && head[0] == 'B' && head[1] == 'M' {
		return "bmp"
	}
	if ext := detectISOBMFFImage(head); ext != "" {
		return ext
	}
	return ""
}

func IsSupportedImageExt(ext string) bool {
	_, ok := supportedImageExts[ext]
	return ok
}

func detectISOBMFFImage(head []byte) string {
	if len(head) < 12 || !bytes.Equal(head[4:8], []byte("ftyp")) {
		return ""
	}
	boxSize := int(binary.BigEndian.Uint32(head[:4]))
	limit := len(head)
	if boxSize >= 12 && boxSize < limit {
		limit = boxSize
	}

	major := string(head[8:12])
	if ext := matchHEIFBrand(major); ext != "" {
		return ext
	}
	// Check compatible brands starting at offset 16 (4-byte chunks)
	for off := 16; off+4 <= limit; off += 4 {
		if ext := matchHEIFBrand(string(head[off : off+4])); ext != "" {
			return ext
		}
	}
	return ""
}

func matchHEIFBrand(brand string) string {
	switch brand {
	case "heic", "heix", "hevc", "hevx", "heim", "heis", "hevm", "hevs":
		return "heic"
	case "mif1", "msf1":
		return "heif"
	default:
		return ""
	}
}
