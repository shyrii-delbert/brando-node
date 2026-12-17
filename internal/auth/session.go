package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const (
	OIDCStateCookieKey   = "brando_oidc_state"
	SessionMaxAgeSeconds = 60 * 60 * 24 * 15
	StateMaxAgeSeconds   = 60 * 5
)

type User struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
	FaceURL  string `json:"faceUrl"`
	SelfInfo string `json:"selfInfo"`
}

type SessionPayload struct {
	User User  `json:"user"`
	Exp  int64 `json:"exp"`
}

type OIDCStatePayload struct {
	State        string `json:"state"`
	CodeVerifier string `json:"codeVerifier"`
	RedirectTo   string `json:"redirectTo"`
	Exp          int64  `json:"exp"`
}

func RandomBase64URL(numBytes int) (string, error) {
	if numBytes <= 0 {
		numBytes = 32
	}
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func CreatePKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func signString(data, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(data))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func SignPayload[T any](payload T, secret string) (string, error) {
	if secret == "" {
		return "", errors.New("empty session secret")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(raw)
	sig := signString(body, secret)
	return body + "." + sig, nil
}

func VerifyPayload[T any](token, secret string, now time.Time) (*T, bool) {
	if token == "" || secret == "" {
		return nil, false
	}
	dot := strings.IndexByte(token, '.')
	if dot <= 0 || dot != strings.LastIndexByte(token, '.') {
		return nil, false
	}
	body := token[:dot]
	sig := token[dot+1:]
	expected := signString(body, secret)
	if !TimingSafeEqual(sig, expected) {
		return nil, false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return nil, false
	}
	var expCheck struct {
		Exp *int64 `json:"exp"`
	}
	if err := json.Unmarshal(decoded, &expCheck); err != nil || expCheck.Exp == nil {
		return nil, false
	}
	if *expCheck.Exp <= now.Unix() {
		return nil, false
	}
	var out T
	if err := json.Unmarshal(decoded, &out); err != nil {
		return nil, false
	}
	return &out, true
}

func TimingSafeEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func SanitizeRedirectTo(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") || strings.Contains(trimmed, `\`) {
		return "/"
	}
	return trimmed
}
