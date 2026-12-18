package handler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/shyrii-delbert/brando-node/internal/auth"
	"github.com/shyrii-delbert/brando-node/internal/config"
	"github.com/shyrii-delbert/brando-node/internal/media"
	"github.com/shyrii-delbert/brando-node/internal/model"
	"github.com/shyrii-delbert/brando-node/internal/storage"
)

type stubS3 struct {
	mu      sync.Mutex
	objects map[string][]byte
	types   map[string]string
}

func newStubS3() *stubS3 {
	return &stubS3{
		objects: map[string][]byte{},
		types:   map[string]string{},
	}
}

func (s *stubS3) PutObject(_ context.Context, key string, data []byte, contentType string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := make([]byte, len(data))
	copy(cp, data)
	s.objects[key] = cp
	s.types[key] = contentType
	return nil
}

type stubMedia struct{}

func (stubMedia) Process(_ context.Context, _, baseName string) (*media.ProcessResult, error) {
	webpStub := []byte("RIFF\x10\x00\x00\x00WEBPVP8 ")
	return &media.ProcessResult{
		Width:  2000,
		Height: 1500,
		Variants: []media.Variant{
			{Level: "origin", Filename: baseName + "_origin.webp", ContentType: "image/webp", Data: webpStub},
			{Level: "480p", Filename: baseName + "_480p.webp", ContentType: "image/webp", Data: webpStub},
			{Level: "720p", Filename: baseName + "_720p.webp", ContentType: "image/webp", Data: webpStub},
			{Level: "1080p", Filename: baseName + "_1080p.webp", ContentType: "image/webp", Data: webpStub},
		},
		HDR: &model.HDRInfo{Format: "ultrahdr", Headroom: 2.5},
	}, nil
}

func setupTestServer(t *testing.T, oidcIssuer string) (http.Handler, *Server, *stubS3) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := storage.EnsureSchema(db, false); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	// Simulate legacy Sequelize shadow columns (`albumId` NULL on photos, `photoId` NULL on images).
	_ = db.Exec("ALTER TABLE photos ADD COLUMN albumId CHAR(36) NULL").Error
	_ = db.Exec("ALTER TABLE images ADD COLUMN photoId CHAR(36) NULL").Error

	cfg := &config.Config{
		Port:             "8088",
		OIDCIssuer:       oidcIssuer,
		OIDCClientID:     "client-1",
		OIDCClientSecret: "secret-1",
		OIDCRedirectURI:  "https://brando.example.com/api/v1/auth/callback",
		SessionSecret:    "super-secret-session-key-32-bytes-min",
		SessionCookieKey: config.DefaultSessionCookieKey,
		CDNPrefix:        "https://cdn.example.com/",
	}
	s3 := newStubS3()
	srv := &Server{
		Cfg:   cfg,
		DB:    db,
		S3:    s3,
		Media: stubMedia{},
		OIDC:  auth.NewOIDCClient(nil),
	}
	return NewRouter(srv), srv, s3
}

func makeSessionCookie(t *testing.T, cfg *config.Config, user auth.User) *http.Cookie {
	t.Helper()
	tok, err := auth.SignPayload(auth.SessionPayload{
		User: user,
		Exp:  time.Now().Unix() + 3600,
	}, cfg.SessionSecret)
	if err != nil {
		t.Fatalf("sign session: %v", err)
	}
	return &http.Cookie{Name: cfg.SessionCookieKey, Value: tok}
}

func makeSamplePNG(t *testing.T, seed uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.SetRGBA(0, 0, color.RGBA{R: seed, G: 100, B: 200, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func uploadMultipart(t *testing.T, h http.Handler, path string, fileBytes []byte, cookie *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("image", "test.png")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	_, _ = part.Write(fileBytes)
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestHealthAndOIDCFlow(t *testing.T) {
	var oidcSrv *httptest.Server
	oidcSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"issuer":                 oidcSrv.URL,
				"authorization_endpoint": oidcSrv.URL + "/authorize",
				"token_endpoint":         oidcSrv.URL + "/token",
				"userinfo_endpoint":      oidcSrv.URL + "/userinfo",
			})
		case "/token":
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "tok-abc"})
		case "/userinfo":
			if r.Header.Get("Authorization") != "Bearer tok-abc" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sub":                "42",
				"preferred_username": "alice",
				"nickname":           "Alice",
				"picture":            "https://cdn.example.com/avatar.png",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer oidcSrv.Close()

	h, _, _ := setupTestServer(t, oidcSrv.URL)

	// GET /
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusOK || w.Body.String() != "Hello brando!" {
		t.Fatalf("GET / = %d %q", w.Code, w.Body.String())
	}

	// GET /api/v1/user without cookie -> 401 code -2
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/user", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
	var errBody struct {
		Code int `json:"code"`
		Data struct {
			Msg string `json:"msg"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &errBody)
	if errBody.Code != -2 || errBody.Data.Msg != "Login required" {
		t.Fatalf("unexpected error body: %+v", errBody)
	}

	// GET /api/v1/auth/login
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/auth/login?redirect_to=/albums", nil))
	if w.Code != http.StatusFound {
		t.Fatalf("login expected 302, got %d", w.Code)
	}
	loc, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse redirect: %v", err)
	}
	state := loc.Query().Get("state")
	if state == "" || loc.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("invalid authorize redirect: %s", loc)
	}
	cookies := w.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("missing oidc state cookie")
	}

	// GET /api/v1/auth/callback
	cbReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/callback?code=xyz&state="+url.QueryEscape(state), nil)
	for _, ck := range cookies {
		cbReq.AddCookie(ck)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, cbReq)
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/albums" {
		t.Fatalf("callback = %d loc=%q body=%s", w.Code, w.Header().Get("Location"), w.Body.String())
	}

	var sessionCookie *http.Cookie
	for _, ck := range w.Result().Cookies() {
		if ck.Name == config.DefaultSessionCookieKey {
			sessionCookie = ck
		}
	}
	if sessionCookie == nil {
		t.Fatalf("missing session cookie after callback")
	}

	// GET /api/v1/user with session cookie
	uReq := httptest.NewRequest(http.MethodGet, "/api/v1/user", nil)
	uReq.AddCookie(sessionCookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, uReq)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"username":"alice"`) {
		t.Fatalf("GET /user = %d %s", w.Code, w.Body.String())
	}

	// POST /api/v1/auth/logout
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("logout = %d", w.Code)
	}
}

func TestImagesAlbumsAndOpenAPIFullFlow(t *testing.T) {
	h, srv, s3 := setupTestServer(t, "")
	cookie := makeSessionCookie(t, srv.Cfg, auth.User{ID: 7, Username: "admin"})

	// Upload image via trailing-slash path (matching brando-admin)
	png1 := makeSamplePNG(t, 1)
	w := uploadMultipart(t, h, "/api/v1/images/", png1, cookie, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("upload image failed: %d %s", w.Code, w.Body.String())
	}
	var imgRes struct {
		Code int `json:"code"`
		Data struct {
			ImageID string `json:"imageId"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &imgRes)
	if imgRes.Code != 0 || imgRes.Data.ImageID == "" {
		t.Fatalf("unexpected upload response: %s", w.Body.String())
	}
	img1ID := imgRes.Data.ImageID

	// Verify S3 objects uploaded with Content-Type: image/webp
	if len(s3.objects) != 4 {
		t.Fatalf("expected 4 s3 objects, got %d", len(s3.objects))
	}
	for k, ct := range s3.types {
		if ct != "image/webp" {
			t.Fatalf("s3 object %s content-type = %q, want image/webp", k, ct)
		}
	}

	// Dedup same bytes -> returns same imageId
	w = uploadMultipart(t, h, "/api/v1/images", png1, cookie, nil)
	var dupRes struct {
		Data struct {
			ImageID string `json:"imageId"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &dupRes)
	if dupRes.Data.ImageID != img1ID {
		t.Fatalf("dedup failed: got %s want %s", dupRes.Data.ImageID, img1ID)
	}

	// Upload second image with embedded Motion Photo trailer
	mpVideo := []byte{0, 0, 0, 12, 'f', 't', 'y', 'p', 'm', 'p', '4', '2'}
	mpXMP := `<x:xmpmeta GCamera:MicroVideo="1" GCamera:MicroVideoOffset="12" GCamera:MicroVideoPresentationTimestampUs="99" />`
	png2 := append(append(makeSamplePNG(t, 2), []byte(mpXMP)...), mpVideo...)
	w = uploadMultipart(t, h, "/api/v1/images", png2, cookie, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("upload motion photo failed: %d %s", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(w.Body.Bytes(), &imgRes)
	img2ID := imgRes.Data.ImageID

	// Create album via trailing slash (matching brando-admin)
	createBody := `{"mainArea":"深圳","subArea":"深圳湾","date":"2026-05-12T00:00:00.000Z","photos":[{"imageId":"` + img1ID + `","title":"封面","description":"desc","isPost":true}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/albums/", strings.NewReader(createBody))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("create album failed: %d %s", w.Code, w.Body.String())
	}
	var createRes struct {
		Data struct {
			AlbumID string `json:"albumId"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &createRes)
	albumID := createRes.Data.AlbumID
	if albumID == "" {
		t.Fatalf("missing albumId: %s", w.Body.String())
	}

	// GET /api/v1/albums/:albumId (public) — must include hdr metadata from imageSelectCols
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/albums/"+albumID, nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"format":"ultrahdr"`) {
		t.Fatalf("GET /albums/:id missing hdr = %d %s", w.Code, w.Body.String())
	}

	// GET /api/v1/albums/meta (public)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/albums/meta", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"poster"`) || !strings.Contains(w.Body.String(), "https://cdn.example.com/images/") {
		t.Fatalf("GET /albums/meta = %d %s", w.Code, w.Body.String())
	}

	// Create API key (albums:write) via session cookie
	akReq := httptest.NewRequest(http.MethodPost, "/api/v1/api-keys", strings.NewReader(`{"name":"cli-bot","scopes":["albums:write"],"expires_in_days":30}`))
	akReq.Header.Set("Content-Type", "application/json")
	akReq.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, akReq)
	if w.Code != http.StatusOK {
		t.Fatalf("create api key failed: %d %s", w.Code, w.Body.String())
	}
	var keyRes struct {
		Data struct {
			APIKey auth.APIKeyItem `json:"api_key"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &keyRes)
	ak := keyRes.Data.APIKey.AccessKey
	sk := keyRes.Data.APIKey.SecretKey
	keyID := keyRes.Data.APIKey.ID
	if ak == "" || sk == "" {
		t.Fatalf("missing ak/sk: %+v", keyRes)
	}

	basicAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(ak+":"+sk))

	// OpenAPI GET /api/openapi/v1/albums (albums:write implies albums:read)
	listReq := httptest.NewRequest(http.MethodGet, "/api/openapi/v1/albums?query=深圳&page=1&page_size=10", nil)
	listReq.Header.Set("Authorization", basicAuth)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, listReq)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":1`) || !strings.Contains(w.Body.String(), `"format":"ultrahdr"`) {
		t.Fatalf("OpenAPI list albums = %d %s", w.Code, w.Body.String())
	}

	// OpenAPI POST /api/openapi/v1/albums/:id/photos (append motion photo and replace cover)
	appendReq := httptest.NewRequest(http.MethodPost, "/api/openapi/v1/albums/"+albumID+"/photos", strings.NewReader(`{"photos":[{"imageId":"`+img2ID+`","title":"实况","isPost":true}]}`))
	appendReq.Header.Set("Content-Type", "application/json")
	appendReq.Header.Set("X-Access-Key", ak)
	appendReq.Header.Set("X-Secret-Key", sk)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, appendReq)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "https://cdn.example.com/live-photos/"+img2ID+".mp4") {
		t.Fatalf("append photos = %d %s", w.Code, w.Body.String())
	}

	// OpenAPI DELETE should fail with 403 / 1006 (key lacks albums:delete)
	delReq := httptest.NewRequest(http.MethodDelete, "/api/openapi/v1/albums/"+albumID, nil)
	delReq.Header.Set("Authorization", basicAuth)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, delReq)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), `"code":1006`) {
		t.Fatalf("expected 403/1006, got %d %s", w.Code, w.Body.String())
	}

	// OpenAPI spec endpoint
	specReq := httptest.NewRequest(http.MethodGet, "/api/openapi/v1/openapi.json", nil)
	specReq.Host = "brando.staging.delbertbeta.life"
	specReq.Header.Set("X-Forwarded-Proto", "https")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, specReq)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"openapi":"3.1.0"`) || !strings.Contains(w.Body.String(), "https://brando.staging.delbertbeta.life/api/openapi/v1") {
		t.Fatalf("openapi.json = %d %s", w.Code, w.Body.String())
	}

	// Revoke API key -> subsequent OpenAPI request fails with 401 / -3
	revReq := httptest.NewRequest(http.MethodDelete, "/api/v1/api-keys/"+keyID, nil)
	revReq.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, revReq)
	if w.Code != http.StatusOK {
		t.Fatalf("revoke api key = %d %s", w.Code, w.Body.String())
	}

	listReq2 := httptest.NewRequest(http.MethodGet, "/api/openapi/v1/albums", nil)
	listReq2.Header.Set("Authorization", basicAuth)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, listReq2)
	if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), `"code":-3`) {
		t.Fatalf("expected revoked key 401/-3, got %d %s", w.Code, w.Body.String())
	}

	// Delete album via session cookie
	delAlbumReq := httptest.NewRequest(http.MethodDelete, "/api/v1/albums/"+albumID, nil)
	delAlbumReq.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, delAlbumReq)
	if w.Code != http.StatusOK {
		t.Fatalf("delete album = %d %s", w.Code, w.Body.String())
	}
}

func TestUnifiedCaptionAlbumFlow(t *testing.T) {
	h, srv, _ := setupTestServer(t, "")
	cookie := makeSessionCookie(t, srv.Cfg, auth.User{ID: 7, Username: "admin"})

	w := uploadMultipart(t, h, "/api/v1/images/", makeSamplePNG(t, 10), cookie, nil)
	var img1 struct {
		Data struct {
			ImageID string `json:"imageId"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &img1)

	w = uploadMultipart(t, h, "/api/v1/images/", makeSamplePNG(t, 11), cookie, nil)
	var img2 struct {
		Data struct {
			ImageID string `json:"imageId"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &img2)

	// Create unified caption album without per-photo title/description
	body := `{"mainArea":"京都","subArea":"岚山","date":"2026-11-01T00:00:00.000Z","unifiedCaption":true,"captionTitle":"秋日竹林","captionDescription":"整本相册的统一叙事","photos":[{"imageId":"` + img1.Data.ImageID + `","isPost":true}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/albums/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("create unified album failed: %d %s", w.Code, w.Body.String())
	}
	var created struct {
		Data struct {
			AlbumID string `json:"albumId"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &created)

	// Append photo without title on unified album should succeed
	akReq := httptest.NewRequest(http.MethodPost, "/api/v1/api-keys", strings.NewReader(`{"name":"bot","scopes":["albums:write"]}`))
	akReq.Header.Set("Content-Type", "application/json")
	akReq.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, akReq)
	var keyRes struct {
		Data struct {
			APIKey auth.APIKeyItem `json:"api_key"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &keyRes)

	appendReq := httptest.NewRequest(http.MethodPost, "/api/openapi/v1/albums/"+created.Data.AlbumID+"/photos", strings.NewReader(`{"photos":[{"imageId":"`+img2.Data.ImageID+`"}]}`))
	appendReq.Header.Set("Content-Type", "application/json")
	appendReq.Header.Set("X-Access-Key", keyRes.Data.APIKey.AccessKey)
	appendReq.Header.Set("X-Secret-Key", keyRes.Data.APIKey.SecretKey)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, appendReq)
	if w.Code != http.StatusOK {
		t.Fatalf("append photo to unified album failed: %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"unifiedCaption":true`) || !strings.Contains(w.Body.String(), `"captionTitle":"秋日竹林"`) {
		t.Fatalf("missing unified caption fields: %s", w.Body.String())
	}

	// Update album to switch off unifiedCaption
	updBody := `{"mainArea":"京都","subArea":"岚山","date":"2026-11-01T00:00:00.000Z","unifiedCaption":false,"captionTitle":"秋日竹林","captionDescription":"整本相册的统一叙事","photos":[{"imageId":"` + img1.Data.ImageID + `","title":"图1","description":"","isPost":true}]}`
	updReq := httptest.NewRequest(http.MethodPut, "/api/v1/albums/"+created.Data.AlbumID, strings.NewReader(updBody))
	updReq.Header.Set("Content-Type", "application/json")
	updReq.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, updReq)
	if w.Code != http.StatusOK {
		t.Fatalf("update album failed: %d %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/albums/"+created.Data.AlbumID, nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"unifiedCaption":false`) {
		t.Fatalf("expected unifiedCaption=false after update: %d %s", w.Code, w.Body.String())
	}
}
