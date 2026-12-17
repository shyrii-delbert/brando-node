package handler

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/shyrii-delbert/brando-node/internal/errx"
	"github.com/shyrii-delbert/brando-node/internal/media"
	"github.com/shyrii-delbert/brando-node/internal/model"
)

func (s *Server) handleUploadImage(includeImage bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		fh, err := c.FormFile("image")
		if err != nil || fh == nil {
			errx.Fail(c, errx.ErrInvalidParams)
			return
		}

		src, err := fh.Open()
		if err != nil {
			errx.Fail(c, errx.ErrInternal.WithCause(err))
			return
		}
		defer src.Close()

		rawBytes, err := io.ReadAll(src)
		if err != nil {
			errx.Fail(c, errx.ErrInternal.WithCause(err))
			return
		}
		if len(rawBytes) == 0 {
			errx.Fail(c, errx.ErrInvalidParams)
			return
		}

		ext := media.DetectImageExt(rawBytes)
		if ext == "" {
			ct := http.DetectContentType(rawBytes)
			if strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "video/") || strings.HasPrefix(ct, "audio/") || ct == "application/pdf" || ct == "application/zip" {
				errx.Fail(c, errx.ErrImageNotSupport.WithExtra("Uploaded "+ct))
			} else {
				errx.Fail(c, errx.ErrInvalidParams)
			}
			return
		}
		if !media.IsSupportedImageExt(ext) {
			errx.Fail(c, errx.ErrImageNotSupport.WithExtra("Uploaded "+ext))
			return
		}

		sum := sha256.Sum256(rawBytes)
		shaHex := hex.EncodeToString(sum[:])

		var existing model.Image
		err = s.DB.Where("sha256 = ?", shaHex).First(&existing).Error
		if err == nil {
			resp := gin.H{"imageId": existing.ID}
			if includeImage {
				resp["image"] = s.serializeImage(existing)
			}
			errx.OK(c, resp)
			return
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			errx.Fail(c, errx.ErrDB.WithCause(err))
			return
		}

		// Write uploaded bytes to an isolated temp directory (always cleaned up on return).
		tmpDir, err := os.MkdirTemp("", "brando-upload-*")
		if err != nil {
			errx.Fail(c, errx.ErrInternal.WithCause(err))
			return
		}
		defer os.RemoveAll(tmpDir)

		baseName := randomHex16()
		tmpInputPath := filepath.Join(tmpDir, baseName+"."+ext)
		if err := os.WriteFile(tmpInputPath, rawBytes, 0o600); err != nil {
			errx.Fail(c, errx.ErrInternal.WithCause(err))
			return
		}

		imageID := uuid.NewString()
		motionPhoto := media.ParseMotionPhoto(rawBytes)
		exifObj := media.ExtractExif(tmpInputPath)

		procRes, err := s.Media.Process(c.Request.Context(), tmpInputPath, baseName)
		if err != nil {
			errx.Fail(c, errx.ErrInternal.WithCause(err))
			return
		}

		// Upload all generated image variants concurrently.
		objectPaths := make(map[string]string, len(procRes.Variants))
		var (
			mu       sync.Mutex
			wg       sync.WaitGroup
			firstErr error
		)
		for _, v := range procRes.Variants {
			v := v
			objPath := "images/" + v.Filename
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := s.S3.PutObject(c.Request.Context(), objPath, v.Data, v.ContentType); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					return
				}
				mu.Lock()
				objectPaths[v.Level] = objPath
				mu.Unlock()
			}()
		}
		wg.Wait()
		if firstErr != nil {
			errx.Fail(c, errx.ErrS3.WithCause(firstErr))
			return
		}

		var livePhoto *model.LivePhoto
		if motionPhoto != nil {
			lp := &model.LivePhoto{
				VideoPath:               "live-photos/" + imageID + "." + motionPhoto.Extension,
				MIME:                    motionPhoto.MIME,
				PresentationTimestampUs: motionPhoto.PresentationTimestampUs,
			}
			if err := s.S3.PutObject(c.Request.Context(), lp.VideoPath, motionPhoto.VideoBytes, motionPhoto.MIME); err != nil {
				errx.Fail(c, errx.ErrS3.WithCause(err))
				return
			}
			livePhoto = lp
		}

		proxied := model.ProxiedMap{}
		for _, lvl := range []string{"480p", "720p", "1080p"} {
			if p, ok := objectPaths[lvl]; ok {
				proxied[lvl] = p
			}
		}

		imgRecord := model.Image{
			ID:         imageID,
			SHA256:     &shaHex,
			ObjectPath: model.StrPtr(objectPaths["origin"]),
			Exif:       exifObj,
			LivePhoto:  livePhoto,
			HDR:        procRes.HDR,
			Proxied:    proxied,
		}
		if err := s.DB.Create(&imgRecord).Error; err != nil {
			errx.Fail(c, errx.ErrDB.WithCause(err))
			return
		}

		resp := gin.H{"imageId": imageID}
		if includeImage {
			resp["image"] = s.serializeImage(imgRecord)
		}
		errx.OK(c, resp)
	}
}

func (s *Server) serializeImage(img model.Image) model.Image {
	out := img
	out.ObjectPath = model.StrPtr(s.Cfg.CDNURL(model.StrVal(img.ObjectPath)))
	proxied := make(model.ProxiedMap, len(img.Proxied))
	for k, v := range img.Proxied {
		if v != "" {
			proxied[k] = s.Cfg.CDNURL(v)
		}
	}
	out.Proxied = proxied
	if img.LivePhoto != nil {
		lp := *img.LivePhoto
		lp.VideoPath = s.Cfg.CDNURL(lp.VideoPath)
		out.LivePhoto = &lp
	}
	return out
}

func randomHex16() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
