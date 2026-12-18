package handler

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/shyrii-delbert/brando-node/internal/errx"
	"github.com/shyrii-delbert/brando-node/internal/model"
)

const (
	defaultPage     = 1
	defaultPageSize = 10
	photoSelectCols = "id, is_post, title, description, sort, album_id, createdAt, updatedAt"
	imageSelectCols = "id, sha256, proxied, exif, object_path, live_photo, hdr, image_id, createdAt, updatedAt"
)

type photoInput struct {
	ImageID     *string `json:"imageId"`
	Title       *string `json:"title"`
	Description *string `json:"description"`
	IsPost      *bool   `json:"isPost"`
}

type albumWriteReq struct {
	MainArea           *string      `json:"mainArea"`
	SubArea            *string      `json:"subArea"`
	Date               *string      `json:"date"`
	UnifiedCaption     *bool        `json:"unifiedCaption"`
	CaptionTitle       *string      `json:"captionTitle"`
	CaptionDescription *string      `json:"captionDescription"`
	Photos             []photoInput `json:"photos"`
}

type appendPhotosReq struct {
	Photos []photoInput `json:"photos"`
}

type photoResponse struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	IsPost      bool         `json:"isPost"`
	Image       *model.Image `json:"image"`
}

type albumResponse struct {
	ID                 string          `json:"id"`
	Date               time.Time       `json:"date"`
	MainArea           string          `json:"mainArea"`
	SubArea            string          `json:"subArea"`
	UnifiedCaption     bool            `json:"unifiedCaption"`
	CaptionTitle       string          `json:"captionTitle"`
	CaptionDescription string          `json:"captionDescription"`
	CreatedAt          time.Time       `json:"createdAt"`
	UpdatedAt          time.Time       `json:"updatedAt"`
	Photos             []photoResponse `json:"photos"`
}

type albumMetaPoster struct {
	ObjectPath string           `json:"objectPath"`
	Proxied    model.ProxiedMap `json:"proxied"`
}

type albumMetaResponse struct {
	ID        string          `json:"id"`
	Date      time.Time       `json:"date"`
	MainArea  string          `json:"mainArea"`
	SubArea   string          `json:"subArea"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
	Poster    albumMetaPoster `json:"poster"`
}

func (s *Server) serializeAlbum(album model.Album) albumResponse {
	photos := make([]photoResponse, 0, len(album.Photos))
	for _, p := range album.Photos {
		var imgPtr *model.Image
		if p.Image != nil {
			ser := s.serializeImage(*p.Image)
			imgPtr = &ser
		}
		photos = append(photos, photoResponse{
			ID:          p.ID,
			Title:       model.StrVal(p.Title),
			Description: model.StrVal(p.Description),
			IsPost:      model.BoolVal(p.IsPost),
			Image:       imgPtr,
		})
	}
	return albumResponse{
		ID:                 album.ID,
		Date:               model.TimeVal(album.Date),
		MainArea:           model.StrVal(album.MainArea),
		SubArea:            model.StrVal(album.SubArea),
		UnifiedCaption:     model.BoolVal(album.UnifiedCaption),
		CaptionTitle:       model.StrVal(album.CaptionTitle),
		CaptionDescription: model.StrVal(album.CaptionDescription),
		CreatedAt:          model.TimeVal(album.CreatedAt),
		UpdatedAt:          model.TimeVal(album.UpdatedAt),
		Photos:             photos,
	}
}

func (s *Server) validateAlbumWrite(req albumWriteReq) (time.Time, []string, *errx.AppError) {
	if req.MainArea == nil || req.SubArea == nil || req.Date == nil || req.Photos == nil {
		return time.Time{}, nil, errx.ErrInvalidParams
	}
	parsedDate, err := parseFlexTime(*req.Date)
	if err != nil {
		return time.Time{}, nil, errx.ErrInvalidParams.WithExtra("invalid date: " + *req.Date)
	}

	unified := model.BoolVal(req.UnifiedCaption)
	imageIDs := make([]string, 0, len(req.Photos))
	hasPost := false
	for _, p := range req.Photos {
		if p.ImageID == nil || p.IsPost == nil || (!unified && (p.Title == nil || p.Description == nil)) {
			return time.Time{}, nil, errx.ErrInvalidParams
		}
		if *p.IsPost {
			if hasPost {
				return time.Time{}, nil, errx.ErrInvalidParams.WithExtra("multiple cover photos")
			}
			hasPost = true
		}
		var count int64
		if err := s.DB.Model(&model.Image{}).Where("id = ?", *p.ImageID).Count(&count).Error; err != nil {
			return time.Time{}, nil, errx.ErrDB.WithCause(err)
		}
		if count == 0 {
			return time.Time{}, nil, errx.ErrImageNotFound.WithExtra(*p.ImageID)
		}
		imageIDs = append(imageIDs, *p.ImageID)
	}
	return parsedDate, imageIDs, nil
}

func (s *Server) handleCreateAlbum(c *gin.Context) {
	var req albumWriteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		errx.Fail(c, errx.ErrInvalidParams.WithCause(err))
		return
	}
	parsedDate, imageIDs, appErr := s.validateAlbumWrite(req)
	if appErr != nil {
		errx.Fail(c, appErr)
		return
	}

	album := model.Album{
		ID:                 uuid.NewString(),
		Date:               model.TimePtr(parsedDate),
		MainArea:           model.StrPtr(*req.MainArea),
		SubArea:            model.StrPtr(*req.SubArea),
		UnifiedCaption:     model.BoolPtr(model.BoolVal(req.UnifiedCaption)),
		CaptionTitle:       model.StrPtr(model.StrVal(req.CaptionTitle)),
		CaptionDescription: model.StrPtr(model.StrVal(req.CaptionDescription)),
	}

	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&album).Error; err != nil {
			return err
		}
		for i, p := range req.Photos {
			photo := model.Photo{
				ID:          uuid.NewString(),
				Title:       model.StrPtr(model.StrVal(p.Title)),
				Description: model.StrPtr(model.StrVal(p.Description)),
				IsPost:      model.BoolPtr(*p.IsPost),
				Sort:        model.IntPtr(i),
				AlbumID:     &album.ID,
			}
			if err := tx.Create(&photo).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.Image{}).Where("id = ?", imageIDs[i]).Update("image_id", photo.ID).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		errx.Fail(c, errx.ErrDB.WithCause(err))
		return
	}

	errx.OK(c, gin.H{"albumId": album.ID})
}

func (s *Server) handleListAlbums(c *gin.Context) {
	base := s.DB.Model(&model.Album{})
	base = applyAlbumFilters(base, c, true, true)

	var total int64
	if err := base.Count(&total).Error; err != nil {
		errx.Fail(c, errx.ErrDB.WithCause(err))
		return
	}

	q := applyAlbumPagination(base.Order("date DESC"), c)
	var albums []model.Album
	if err := q.Preload("Photos", func(db *gorm.DB) *gorm.DB {
		return db.Select(photoSelectCols).Order("sort ASC")
	}).Preload("Photos.Image", func(db *gorm.DB) *gorm.DB {
		return db.Select(imageSelectCols)
	}).Find(&albums).Error; err != nil {
		errx.Fail(c, errx.ErrDB.WithCause(err))
		return
	}

	out := make([]albumResponse, 0, len(albums))
	for _, a := range albums {
		out = append(out, s.serializeAlbum(a))
	}

	errx.OK(c, gin.H{
		"albums": out,
		"total":  total,
	})
}

func (s *Server) handleListAlbumsMeta(c *gin.Context) {
	// Match Sequelize inner-join on photos where is_post = true: only albums with a cover photo.
	q := s.DB.Model(&model.Album{}).
		Where("EXISTS (SELECT 1 FROM photos WHERE photos.album_id = albums.id AND photos.is_post = ?)", true).
		Order("date DESC")
	q = applyAlbumPagination(q, c)

	var albums []model.Album
	if err := q.Preload("Photos", func(db *gorm.DB) *gorm.DB {
		return db.Select(photoSelectCols).Where("is_post = ?", true).Order("sort ASC")
	}).Preload("Photos.Image", func(db *gorm.DB) *gorm.DB {
		return db.Select(imageSelectCols)
	}).Find(&albums).Error; err != nil {
		errx.Fail(c, errx.ErrDB.WithCause(err))
		return
	}

	out := make([]albumMetaResponse, 0, len(albums))
	for _, a := range albums {
		poster := albumMetaPoster{Proxied: model.ProxiedMap{}}
		if len(a.Photos) > 0 && a.Photos[0].Image != nil {
			ser := s.serializeImage(*a.Photos[0].Image)
			poster.ObjectPath = model.StrVal(ser.ObjectPath)
			poster.Proxied = ser.Proxied
		}
		out = append(out, albumMetaResponse{
			ID:        a.ID,
			Date:      model.TimeVal(a.Date),
			MainArea:  model.StrVal(a.MainArea),
			SubArea:   model.StrVal(a.SubArea),
			CreatedAt: model.TimeVal(a.CreatedAt),
			UpdatedAt: model.TimeVal(a.UpdatedAt),
			Poster:    poster,
		})
	}

	errx.OK(c, gin.H{"albums": out})
}

func (s *Server) handleGetAlbum(c *gin.Context) {
	albumID := c.Param("albumId")
	if albumID == "" {
		errx.Fail(c, errx.ErrInvalidParams)
		return
	}

	var album model.Album
	err := s.DB.Where("id = ?", albumID).
		Preload("Photos", func(db *gorm.DB) *gorm.DB {
			return db.Select(photoSelectCols).Order("sort ASC")
		}).
		Preload("Photos.Image", func(db *gorm.DB) *gorm.DB {
			return db.Select(imageSelectCols)
		}).
		First(&album).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errx.Fail(c, errx.ErrAlbumNotFound.WithExtra(albumID))
		} else {
			errx.Fail(c, errx.ErrDB.WithCause(err))
		}
		return
	}

	errx.OK(c, gin.H{"album": s.serializeAlbum(album)})
}

func (s *Server) handleUpdateAlbum(c *gin.Context) {
	albumID := c.Param("albumId")
	if albumID == "" {
		errx.Fail(c, errx.ErrInvalidParams)
		return
	}

	var existing model.Album
	if err := s.DB.Where("id = ?", albumID).Preload("Photos", func(db *gorm.DB) *gorm.DB {
		return db.Select(photoSelectCols)
	}).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errx.Fail(c, errx.ErrAlbumNotFound.WithExtra(albumID))
		} else {
			errx.Fail(c, errx.ErrDB.WithCause(err))
		}
		return
	}

	var req albumWriteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		errx.Fail(c, errx.ErrInvalidParams.WithCause(err))
		return
	}
	parsedDate, imageIDs, appErr := s.validateAlbumWrite(req)
	if appErr != nil {
		errx.Fail(c, appErr)
		return
	}

	err := s.DB.Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{
			"sub_area":  *req.SubArea,
			"main_area": *req.MainArea,
			"date":      parsedDate,
		}
		if req.UnifiedCaption != nil {
			updates["unified_caption"] = *req.UnifiedCaption
		}
		if req.CaptionTitle != nil {
			updates["caption_title"] = *req.CaptionTitle
		}
		if req.CaptionDescription != nil {
			updates["caption_description"] = *req.CaptionDescription
		}
		if err := tx.Model(&model.Album{}).Where("id = ?", albumID).Updates(updates).Error; err != nil {
			return err
		}

		oldPhotoIDs := make([]string, 0, len(existing.Photos))
		for _, p := range existing.Photos {
			oldPhotoIDs = append(oldPhotoIDs, p.ID)
		}
		if len(oldPhotoIDs) > 0 {
			if err := tx.Model(&model.Image{}).Where("image_id IN ?", oldPhotoIDs).Update("image_id", nil).Error; err != nil {
				return err
			}
			if err := tx.Where("id IN ?", oldPhotoIDs).Delete(&model.Photo{}).Error; err != nil {
				return err
			}
		}

		for i, p := range req.Photos {
			photo := model.Photo{
				ID:          uuid.NewString(),
				Title:       model.StrPtr(model.StrVal(p.Title)),
				Description: model.StrPtr(model.StrVal(p.Description)),
				IsPost:      model.BoolPtr(*p.IsPost),
				Sort:        model.IntPtr(i),
				AlbumID:     &albumID,
			}
			if err := tx.Create(&photo).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.Image{}).Where("id = ?", imageIDs[i]).Update("image_id", photo.ID).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		errx.Fail(c, errx.ErrDB.WithCause(err))
		return
	}

	errx.OK(c, gin.H{})
}

func (s *Server) handleDeleteAlbum(c *gin.Context) {
	albumID := c.Param("albumId")
	if albumID == "" {
		errx.Fail(c, errx.ErrInvalidParams)
		return
	}

	var existing model.Album
	if err := s.DB.Where("id = ?", albumID).Preload("Photos", func(db *gorm.DB) *gorm.DB {
		return db.Select(photoSelectCols)
	}).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errx.Fail(c, errx.ErrAlbumNotFound.WithExtra(albumID))
		} else {
			errx.Fail(c, errx.ErrDB.WithCause(err))
		}
		return
	}

	err := s.DB.Transaction(func(tx *gorm.DB) error {
		oldPhotoIDs := make([]string, 0, len(existing.Photos))
		for _, p := range existing.Photos {
			oldPhotoIDs = append(oldPhotoIDs, p.ID)
		}
		if len(oldPhotoIDs) > 0 {
			if err := tx.Model(&model.Image{}).Where("image_id IN ?", oldPhotoIDs).Update("image_id", nil).Error; err != nil {
				return err
			}
			if err := tx.Where("id IN ?", oldPhotoIDs).Delete(&model.Photo{}).Error; err != nil {
				return err
			}
		}
		return tx.Where("id = ?", albumID).Delete(&model.Album{}).Error
	})
	if err != nil {
		errx.Fail(c, errx.ErrDB.WithCause(err))
		return
	}

	errx.OK(c, gin.H{})
}

func (s *Server) handleAppendAlbumPhotos(c *gin.Context) {
	albumID := c.Param("albumId")
	var req appendPhotosReq
	if err := c.ShouldBindJSON(&req); err != nil || albumID == "" || len(req.Photos) == 0 {
		errx.Fail(c, errx.ErrInvalidParams.WithExtra("photos must be a non-empty array"))
		return
	}

	var existing model.Album
	if err := s.DB.Where("id = ?", albumID).Preload("Photos", func(db *gorm.DB) *gorm.DB {
		return db.Select(photoSelectCols).Order("sort ASC")
	}).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errx.Fail(c, errx.ErrAlbumNotFound.WithExtra(albumID))
		} else {
			errx.Fail(c, errx.ErrDB.WithCause(err))
		}
		return
	}

	unified := model.BoolVal(existing.UnifiedCaption)
	newHasPost := false
	imageIDs := make([]string, 0, len(req.Photos))
	for _, p := range req.Photos {
		if p.ImageID == nil || (!unified && p.Title == nil) {
			errx.Fail(c, errx.ErrInvalidParams)
			return
		}
		if p.IsPost != nil && *p.IsPost {
			if newHasPost {
				errx.Fail(c, errx.ErrInvalidParams.WithExtra("Only one cover photo (isPost=true) is allowed"))
				return
			}
			newHasPost = true
		}
		var count int64
		if err := s.DB.Model(&model.Image{}).Where("id = ?", *p.ImageID).Count(&count).Error; err != nil {
			errx.Fail(c, errx.ErrDB.WithCause(err))
			return
		}
		if count == 0 {
			errx.Fail(c, errx.ErrImageNotFound.WithExtra(*p.ImageID))
			return
		}
		imageIDs = append(imageIDs, *p.ImageID)
	}

	baseSort := -1
	for _, p := range existing.Photos {
		if sv := model.IntVal(p.Sort); sv > baseSort {
			baseSort = sv
		}
	}

	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if newHasPost {
			if err := tx.Model(&model.Photo{}).Where("album_id = ? AND is_post = ?", albumID, true).Update("is_post", false).Error; err != nil {
				return err
			}
		}
		for i, p := range req.Photos {
			desc := ""
			if p.Description != nil {
				desc = *p.Description
			}
			isPost := false
			if p.IsPost != nil {
				isPost = *p.IsPost
			}
			photo := model.Photo{
				ID:          uuid.NewString(),
				Title:       model.StrPtr(model.StrVal(p.Title)),
				Description: model.StrPtr(desc),
				IsPost:      model.BoolPtr(isPost),
				Sort:        model.IntPtr(baseSort + 1 + i),
				AlbumID:     &albumID,
			}
			if err := tx.Create(&photo).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.Image{}).Where("id = ?", imageIDs[i]).Update("image_id", photo.ID).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		errx.Fail(c, errx.ErrDB.WithCause(err))
		return
	}

	s.handleGetAlbum(c)
}

func applyAlbumFilters(db *gorm.DB, c *gin.Context, withDateRange, withKeyword bool) *gorm.DB {
	if withDateRange {
		if start := strings.TrimSpace(c.Query("start_date")); start != "" {
			db = db.Where("date >= ?", start)
		}
		if end := strings.TrimSpace(c.Query("end_date")); end != "" {
			if len(end) == 10 && !strings.ContainsAny(end, "T ") {
				end = end + " 23:59:59"
			}
			db = db.Where("date <= ?", end)
		}
	}
	if withKeyword {
		if kw := strings.TrimSpace(c.Query("query")); kw != "" {
			like := "%" + kw + "%"
			db = db.Where("main_area LIKE ? OR sub_area LIKE ?", like, like)
		}
	}
	return db
}

func applyAlbumPagination(db *gorm.DB, c *gin.Context) *gorm.DB {
	page, hasPage := parsePositiveInt(c.Query("page"))
	pageSize, hasSize := parsePositiveInt(c.Query("page_size"))
	if !hasPage && !hasSize {
		return db
	}
	if !hasPage {
		page = defaultPage
	}
	if !hasSize {
		pageSize = defaultPageSize
	}
	return db.Limit(pageSize).Offset((page - 1) * pageSize)
}

func parsePositiveInt(raw string) (int, bool) {
	if raw == "" {
		return 0, false
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func parseFlexTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02",
		"2006/01/02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, errors.New("unrecognized date format")
}
