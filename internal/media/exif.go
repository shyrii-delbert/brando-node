package media

import (
	"os"
	"strings"

	"github.com/evanoberholster/imagemeta"

	"github.com/shyrii-delbert/brando-node/internal/model"
)

// ExtractExif parses EXIF metadata from JPEG/TIFF/PNG/HEIC files in pure Go.
// Errors are treated as "no EXIF" so uploads of images without EXIF succeed.
func ExtractExif(filePath string) *model.ExifData {
	f, err := os.Open(filePath)
	if err != nil {
		return &model.ExifData{}
	}
	defer f.Close()

	e, err := imagemeta.Decode(f)
	if err != nil {
		return &model.ExifData{}
	}

	out := &model.ExifData{}
	if v := strings.TrimSpace(e.IFD0.Make); v != "" {
		out.Manufacturer = &v
	}
	if v := strings.TrimSpace(e.IFD0.Model); v != "" {
		out.Model = &v
	}
	if dt := e.ExifIFD.GetCreateDate(); !dt.IsZero() {
		s := dt.UTC().Format("2006-01-02T15:04:05.000Z")
		out.DateTime = &s
	} else if dt := e.ExifIFD.GetDateTimeOriginal(); !dt.IsZero() {
		s := dt.UTC().Format("2006-01-02T15:04:05.000Z")
		out.DateTime = &s
	}
	if float64(e.ExifIFD.ExposureTime) > 0 {
		v := float64(e.ExifIFD.ExposureTime)
		out.ExposureTime = ConvertExposureTime(&v)
	}
	if e.ExifIFD.ExposureBias != 0 {
		eb := int16(e.ExifIFD.ExposureBias)
		num := int64(eb >> 8)
		den := int64(uint16(eb) & 0xff)
		if den > 0 {
			v := float64(num) / float64(den)
			out.EV = ConvertEvString(&v)
		}
	}
	if float64(e.ExifIFD.FNumber) > 0 {
		v := float64(e.ExifIFD.FNumber)
		out.FNumber = ConvertFNumber(&v)
	}
	if e.ExifIFD.ISOSpeedRatings > 0 {
		v := int(e.ExifIFD.ISOSpeedRatings)
		out.ISO = ConvertISO(&v)
	}
	if float64(e.ExifIFD.FocalLength) > 0 {
		v := float64(e.ExifIFD.FocalLength)
		out.FocalLength = ConvertFocalLength(&v)
	}
	if v := strings.TrimSpace(e.ExifIFD.LensModel); v != "" {
		out.Lens = &v
	}
	lat, lng := e.GPS.Latitude(), e.GPS.Longitude()
	if lat != 0 || lng != 0 {
		out.GPSLatitude = &lat
		out.GPSLongitude = &lng
	}
	return out
}
