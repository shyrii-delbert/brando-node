package handler

import (
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/shyrii-delbert/brando-node/internal/auth"
	"github.com/shyrii-delbert/brando-node/internal/errx"
	"github.com/shyrii-delbert/brando-node/internal/model"
)

const (
	ctxKeyUser   = "brando_user"
	ctxKeyUserID = "brando_user_id"
)

func (s *Server) requireSession() gin.HandlerFunc {
	return func(c *gin.Context) {
		if s.Cfg.SessionSecret == "" {
			slog.Error("[auth] SESSION_SECRET is not configured")
			errx.Fail(c, errx.ErrInternal)
			c.Abort()
			return
		}
		token, err := c.Cookie(s.Cfg.SessionCookieKey)
		if err != nil || token == "" {
			errx.Fail(c, errx.ErrNotLogin)
			c.Abort()
			return
		}
		payload, ok := auth.VerifyPayload[auth.SessionPayload](token, s.Cfg.SessionSecret, time.Now())
		if !ok || payload == nil {
			errx.Fail(c, errx.ErrNotLogin)
			c.Abort()
			return
		}
		c.Set(ctxKeyUser, payload.User)
		c.Set(ctxKeyUserID, payload.User.ID)
		c.Next()
	}
}

func (s *Server) requireAPIKey(requiredScope string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ak, sk, ok := auth.ParseAPIKeyCredentials(c.Request.Header)
		if !ok {
			errx.Fail(c, errx.ErrInvalidAPIKey)
			c.Abort()
			return
		}

		var key model.ApiKey
		if err := s.DB.Where("access_key = ?", ak).First(&key).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				errx.Fail(c, errx.ErrInvalidAPIKey)
			} else {
				errx.Fail(c, errx.ErrDB.WithCause(err))
			}
			c.Abort()
			return
		}

		now := time.Now().UTC()
		if auth.ComputeAPIKeyStatus(key, now) != "active" {
			errx.Fail(c, errx.ErrInvalidAPIKey)
			c.Abort()
			return
		}
		if !auth.VerifyAPIKeySecret(sk, key.SecretHash) {
			errx.Fail(c, errx.ErrInvalidAPIKey)
			c.Abort()
			return
		}
		if !auth.HasAPIKeyScope(key.Scopes, requiredScope) {
			errx.Fail(c, errx.ErrForbidden.WithExtra("Required scope: "+requiredScope))
			c.Abort()
			return
		}

		c.Set(ctxKeyUserID, key.UserID)

		// Update last_used_at asynchronously to avoid adding latency.
		keyID := key.ID
		db := s.DB
		go func() {
			ts := time.Now().UTC()
			if err := db.Model(&model.ApiKey{}).Where("id = ?", keyID).Update("last_used_at", ts).Error; err != nil {
				slog.Warn("[api-key-auth] failed to update last_used_at", "id", keyID, "err", err)
			}
		}()

		c.Next()
	}
}

func currentUser(c *gin.Context) (auth.User, bool) {
	v, ok := c.Get(ctxKeyUser)
	if !ok {
		return auth.User{}, false
	}
	u, ok := v.(auth.User)
	return u, ok
}

func currentUserID(c *gin.Context) (int, bool) {
	v, ok := c.Get(ctxKeyUserID)
	if !ok {
		return 0, false
	}
	id, ok := v.(int)
	return id, ok
}

func (s *Server) isSecureRequest(c *gin.Context) bool {
	if s.Cfg.Prod {
		return true
	}
	if c.Request.TLS != nil {
		return true
	}
	proto := c.GetHeader("X-Forwarded-Proto")
	if proto != "" {
		first := strings.TrimSpace(strings.Split(proto, ",")[0])
		return strings.EqualFold(first, "https")
	}
	return false
}
