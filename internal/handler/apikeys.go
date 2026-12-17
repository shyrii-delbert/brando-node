package handler

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/shyrii-delbert/brando-node/internal/auth"
	"github.com/shyrii-delbert/brando-node/internal/errx"
	"github.com/shyrii-delbert/brando-node/internal/model"
)

type createAPIKeyReq struct {
	Name          string   `json:"name"`
	Scopes        []string `json:"scopes"`
	ExpiresInDays *int     `json:"expires_in_days"`
}

func (s *Server) handleListAPIKeys(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok || userID == 0 {
		errx.Fail(c, errx.ErrNotLogin)
		return
	}

	var records []model.ApiKey
	if err := s.DB.Where("user_id = ?", userID).Order("createdAt DESC").Find(&records).Error; err != nil {
		errx.Fail(c, errx.ErrDB.WithCause(err))
		return
	}

	now := time.Now().UTC()
	items := make([]auth.APIKeyItem, 0, len(records))
	for _, r := range records {
		items = append(items, auth.FormatAPIKeyItem(r, "", now))
	}
	errx.OK(c, gin.H{"api_keys": items})
}

func (s *Server) handleCreateAPIKey(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok || userID == 0 {
		errx.Fail(c, errx.ErrNotLogin)
		return
	}

	var req createAPIKeyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		errx.Fail(c, errx.ErrInvalidParams.WithCause(err))
		return
	}

	name := strings.TrimSpace(req.Name)
	nameLen := utf8.RuneCountInString(name)
	if nameLen < 1 || nameLen > 64 || hasControlChar(name) {
		errx.Fail(c, errx.ErrInvalidParams.WithExtra("name must be 1..64 printable characters"))
		return
	}

	scopes, err := auth.NormalizeAPIKeyScopes(req.Scopes)
	if err != nil {
		errx.Fail(c, errx.ErrInvalidParams.WithExtra(err.Error()))
		return
	}

	now := time.Now().UTC()
	var expiresAt *time.Time
	if req.ExpiresInDays != nil {
		days := *req.ExpiresInDays
		if days < 1 || days > 3650 {
			errx.Fail(c, errx.ErrInvalidParams.WithExtra("expires_in_days must be an integer between 1 and 3650"))
			return
		}
		t := now.Add(time.Duration(days) * 24 * time.Hour)
		expiresAt = &t
	}

	ak, sk, err := auth.GenerateAPIKeyPair()
	if err != nil {
		errx.Fail(c, errx.ErrInternal.WithCause(err))
		return
	}

	record := model.ApiKey{
		ID:         uuid.NewString(),
		UserID:     userID,
		Name:       name,
		AccessKey:  ak,
		SecretHash: auth.HashAPIKeySecret(sk),
		Scopes:     strings.Join(scopes, " "),
		ExpiresAt:  expiresAt,
	}
	if err := s.DB.Create(&record).Error; err != nil {
		errx.Fail(c, errx.ErrDB.WithCause(err))
		return
	}

	errx.OK(c, gin.H{
		"api_key": auth.FormatAPIKeyItem(record, sk, now),
	})
}

func (s *Server) handleRevokeAPIKey(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok || userID == 0 {
		errx.Fail(c, errx.ErrNotLogin)
		return
	}

	id := c.Param("id")
	var record model.ApiKey
	if err := s.DB.Where("id = ? AND user_id = ?", id, userID).First(&record).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errx.Fail(c, errx.ErrAPIKeyNotFound)
		} else {
			errx.Fail(c, errx.ErrDB.WithCause(err))
		}
		return
	}

	if record.RevokedAt == nil {
		now := time.Now().UTC()
		if err := s.DB.Model(&record).Update("revoked_at", &now).Error; err != nil {
			errx.Fail(c, errx.ErrDB.WithCause(err))
			return
		}
	}

	errx.OK(c, gin.H{})
}

func hasControlChar(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}
