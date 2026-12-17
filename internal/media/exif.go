package media

import (
	"os"
	"strings"

	"github.com/evanoberholster/imagemeta"

	"github.com/shyrii-delbert/brando-node/internal/model"
)

// ExtractExif parses EXIF metadata from JPEG/TIFF/PNG/HEIC files in pure Go.
// Errors are treated as "no EXIF" so uploads of images without EXIF succeed.
func ExtractExif(filePath string) model.JSONObject {
	out := model.JSONObject{}
	f, err := os.Open(filePath)
	if err != nil {
		return out
	}
	defer f.Close()

	e, err := imagemeta.Decode(f)
	if err != nil {
		return out
	}

	if v := strings.TrimSpace(e.IFD0.Make); v != "" {
		out["manufacturer"] = v
	}
	if v := strings.TrimSpace(e.IFD0.Model); v != "" {
		out["model"] = v
	}
	if dt := e.ExifIFD.GetCreateDate(); !dt.IsZero() {
		out["dateTime"] = dt.UTC().Format("2006-01-02T15:04:05.000Z")
	} else if dt := e.ExifIFD.GetDateTimeOriginal(); !dt.IsZero() {
		out["dateTime"] = dt.UTC().Format("2006-01-02T15:04:05.000Z")
	}
	if float64(e.ExifIFD.ExposureTime) > 0 {
		v := float64(e.ExifIFD.ExposureTime)
		if s := ConvertExposureTime(&v); s != nil {
			out["exposureTime"] = *s
		}
	}
	if e.ExifIFD.ExposureBias != 0 {
		eb := int16(e.ExifIFD.ExposureBias)
		num := int64(eb >> 8)
		den := int64(uint16(eb) & 0xff)
		if den > 0 {
			v := float64(num) / float64(den)
			if s := ConvertEvString(&v); s != nil {
				out["ev"] = *s
			}
		}
	}
	if float64(e.ExifIFD.FNumber) > 0 {
		v := float64(e.ExifIFD.FNumber)
		if s := ConvertFNumber(&v); s != nil {
			out["fNumber"] = *s
		}
	}
	if e.ExifIFD.ISOSpeedRatings > 0 {
		v := int(e.ExifIFD.ISOSpeedRatings)
		if s := ConvertISO(&v); s != nil {
			out["iso"] = *s
		}
	}
	if float64(e.ExifIFD.FocalLength) > 0 {
		v := float64(e.ExifIFD.FocalLength)
		if s := ConvertFocalLength(&v); s != nil {
			out["focalLength"] = *s
		}
	}
	if v := strings.TrimSpace(e.ExifIFD.LensModel); v != "" {
		out["lens"] = v
	}
	lat, lng := e.GPS.Latitude(), e.GPS.Longitude()
	if lat != 0 || lng != 0 {
		out["gpsLatitude"] = lat
		out["gpsLongitude"] = lng
	}
	return out
}
