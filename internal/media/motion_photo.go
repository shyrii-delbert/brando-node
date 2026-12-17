package media

import (
	"regexp"
	"strconv"
	"strings"
)

type MotionPhotoInfo struct {
	VideoBytes              []byte
	MIME                    string
	Extension               string
	PresentationTimestampUs *int64
}

var (
	reContainerItem = regexp.MustCompile(`<(?:Container|GContainer):Item\b[^>]*>`)
	reMotionTagTS   = regexp.MustCompile(`<GCamera:MotionPhotoPresentationTimestampUs>(\d+)</GCamera:MotionPhotoPresentationTimestampUs>`)
	reSemanticVideo = regexp.MustCompile(`(?i)MotionPhoto|MotionPhotoVideo|Video`)

	reAttrMicroTS     = regexp.MustCompile(`GCamera:MicroVideoPresentationTimestampUs="([^"]+)"`)
	reAttrMicroOffset = regexp.MustCompile(`GCamera:MicroVideoOffset="([^"]+)"`)
	reAttrSemantic    = regexp.MustCompile(`(?:Item|GContainerItem):Semantic="([^"]+)"`)
	reAttrMIME        = regexp.MustCompile(`(?:Item|GContainerItem):Mime="([^"]+)"`)
	reAttrLength      = regexp.MustCompile(`(?:Item|GContainerItem):Length="([^"]+)"`)
	reAttrPadding     = regexp.MustCompile(`(?:Item|GContainerItem):Padding="([^"]+)"`)
)

func ParseMotionPhoto(buf []byte) *MotionPhotoInfo {
	xmp := string(buf)
	ts := parseMotionTimestamp(xmp)

	if item := parseContainerVideo(xmp); item != nil {
		return extractFromTail(buf, item.length, item.padding, item.mime, ts)
	}

	if m := reAttrMicroOffset.FindStringSubmatch(xmp); len(m) == 2 {
		if offset, ok := parsePositiveInt(m[1]); ok {
			return extractFromTail(buf, offset, 0, "video/mp4", ts)
		}
	}
	return nil
}

type containerVideo struct {
	length  int
	padding int
	mime    string
}

func parseContainerVideo(xmp string) *containerVideo {
	items := reContainerItem.FindAllString(xmp, -1)
	for i := len(items) - 1; i >= 0; i-- {
		item := items[i]
		semantic := matchFirst(reAttrSemantic, item)
		mimeVal := matchFirst(reAttrMIME, item)
		length, ok := parsePositiveInt(matchFirst(reAttrLength, item))
		padding, _ := strconv.Atoi(matchFirst(reAttrPadding, item))
		if padding < 0 {
			padding = 0
		}

		if ok && strings.HasPrefix(mimeVal, "video/") && (semantic == "" || reSemanticVideo.MatchString(semantic)) {
			mimeNorm := "video/mp4"
			if mimeVal == "video/quicktime" {
				mimeNorm = "video/quicktime"
			}
			return &containerVideo{
				length:  length,
				padding: padding,
				mime:    mimeNorm,
			}
		}
	}
	return nil
}

func parseMotionTimestamp(xmp string) *int64 {
	if v := matchFirst(reAttrMicroTS, xmp); v != "" {
		if n, ok := parsePositiveInt64(v); ok {
			return &n
		}
	}
	if m := reMotionTagTS.FindStringSubmatch(xmp); len(m) == 2 {
		if n, ok := parsePositiveInt64(m[1]); ok {
			return &n
		}
	}
	return nil
}

func extractFromTail(buf []byte, length, padding int, mime string, ts *int64) *MotionPhotoInfo {
	end := len(buf) - padding
	start := end - length
	if start < 0 || end > len(buf) || start >= end {
		return nil
	}
	ext := "mp4"
	if mime == "video/quicktime" {
		ext = "mov"
	}
	video := make([]byte, end-start)
	copy(video, buf[start:end])
	return &MotionPhotoInfo{
		VideoBytes:              video,
		MIME:                    mime,
		Extension:               ext,
		PresentationTimestampUs: ts,
	}
}

func matchFirst(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); len(m) == 2 {
		return m[1]
	}
	return ""
}

func parsePositiveInt(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func parsePositiveInt64(s string) (int64, bool) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}
