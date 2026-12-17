package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/shyrii-delbert/brando-node/internal/model"
)

const (
	ScopeAlbumsRead   = "albums:read"
	ScopeAlbumsWrite  = "albums:write"
	ScopeAlbumsDelete = "albums:delete"
)

var validScopeSet = map[string]struct{}{
	ScopeAlbumsRead:   {},
	ScopeAlbumsWrite:  {},
	ScopeAlbumsDelete: {},
}

type APIKeyItem struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	AccessKey  string   `json:"access_key"`
	SecretKey  string   `json:"secret_key,omitempty"`
	Scopes     []string `json:"scopes"`
	Status     string   `json:"status"`
	ExpiresAt  *string  `json:"expires_at"`
	LastUsedAt *string  `json:"last_used_at"`
	RevokedAt  *string  `json:"revoked_at"`
	CreatedAt  string   `json:"created_at"`
}

func GenerateAPIKeyPair() (string, string, error) {
	akBytes := make([]byte, 16)
	skBytes := make([]byte, 32)
	if _, err := rand.Read(akBytes); err != nil {
		return "", "", err
	}
	if _, err := rand.Read(skBytes); err != nil {
		return "", "", err
	}
	return "ak_" + hex.EncodeToString(akBytes), "sk_" + hex.EncodeToString(skBytes), nil
}

func HashAPIKeySecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func VerifyAPIKeySecret(plainSecret, expectedHash string) bool {
	return TimingSafeEqual(HashAPIKeySecret(plainSecret), expectedHash)
}

func NormalizeAPIKeyScopes(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, errors.New("At least one scope is required")
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if _, ok := validScopeSet[trimmed]; !ok {
			return nil, fmt.Errorf("Unsupported scope: %s", trimmed)
		}
		if _, dup := seen[trimmed]; !dup {
			seen[trimmed] = struct{}{}
			out = append(out, trimmed)
		}
	}
	sort.Strings(out)
	return out, nil
}

func HasAPIKeyScope(grantedRaw, required string) bool {
	for _, sc := range strings.Fields(grantedRaw) {
		if sc == required {
			return true
		}
		if required == ScopeAlbumsRead && sc == ScopeAlbumsWrite {
			return true
		}
	}
	return false
}

func ComputeAPIKeyStatus(key model.ApiKey, now time.Time) string {
	if key.RevokedAt != nil {
		return "revoked"
	}
	if key.ExpiresAt != nil && key.ExpiresAt.Before(now) {
		return "expired"
	}
	return "active"
}

func FormatAPIKeyItem(key model.ApiKey, plainSecret string, now time.Time) APIKeyItem {
	scopes := strings.Fields(key.Scopes)
	if scopes == nil {
		scopes = []string{}
	}
	createdAt := now.UTC()
	if !key.CreatedAt.IsZero() {
		createdAt = key.CreatedAt.UTC()
	}
	return APIKeyItem{
		ID:         key.ID,
		Name:       key.Name,
		AccessKey:  key.AccessKey,
		SecretKey:  plainSecret,
		Scopes:     scopes,
		Status:     ComputeAPIKeyStatus(key, now),
		ExpiresAt:  formatNullableTime(key.ExpiresAt),
		LastUsedAt: formatNullableTime(key.LastUsedAt),
		RevokedAt:  formatNullableTime(key.RevokedAt),
		CreatedAt:  formatISO(createdAt),
	}
}

func ParseAPIKeyCredentials(h http.Header) (string, string, bool) {
	if authHeader := h.Get("Authorization"); strings.HasPrefix(authHeader, "Basic ") {
		encoded := strings.TrimSpace(authHeader[6:])
		if encoded != "" {
			if decoded, err := base64.StdEncoding.DecodeString(encoded); err == nil {
				s := string(decoded)
				if idx := strings.IndexByte(s, ':'); idx > 0 {
					ak := strings.TrimSpace(s[:idx])
					sk := strings.TrimSpace(s[idx+1:])
					if ak != "" && sk != "" {
						return ak, sk, true
					}
				}
			}
		}
	}
	ak := strings.TrimSpace(h.Get("X-Access-Key"))
	sk := strings.TrimSpace(h.Get("X-Secret-Key"))
	if ak != "" && sk != "" {
		return ak, sk, true
	}
	return "", "", false
}

func formatNullableTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := formatISO(t.UTC())
	return &s
}

func formatISO(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}
