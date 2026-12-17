package handler

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/shyrii-delbert/brando-node/internal/auth"
	"github.com/shyrii-delbert/brando-node/internal/config"
	"github.com/shyrii-delbert/brando-node/internal/media"
)

var corsOrigins = []string{
	"https://brando.delbertbeta.life",
	"https://brando.staging.delbertbeta.life",
	"https://brando-admin.delbertbeta.life",
	"https://brando-dev.delbertbeta.life",
	"https://brando-staging.delbertbeta.life",
	"https://semporna-dev.delbertbeta.life",
	"https://semporna.staging.delbertbeta.life",
	"https://semporna-staging.delbertbeta.life",
	"https://shyrii.delbertbeta.life",
	"http://localhost:3000",
}

type ObjectStore interface {
	PutObject(ctx context.Context, key string, data []byte, contentType string) error
}

type Server struct {
	Cfg   *config.Config
	DB    *gorm.DB
	S3    ObjectStore
	Media media.Processor
	OIDC  *auth.OIDCClient
}

func NewRouter(s *Server) http.Handler {
	if s.OIDC == nil {
		s.OIDC = auth.NewOIDCClient(nil)
	}

	r := gin.New()
	r.RedirectTrailingSlash = false
	r.RedirectFixedPath = false
	r.Use(gin.Logger(), gin.Recovery())
	r.Use(cors.New(cors.Config{
		AllowOrigins:     corsOrigins,
		AllowCredentials: true,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "HEAD"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Access-Key", "X-Secret-Key"},
	}))

	r.GET("/", func(c *gin.Context) {
		c.String(http.StatusOK, "Hello brando!")
	})

	apiV1 := r.Group("/api/v1")
	{
		authGroup := apiV1.Group("/auth")
		authGroup.GET("/login", s.handleAuthLogin)
		authGroup.GET("/callback", s.handleAuthCallback)
		authGroup.POST("/logout", s.handleAuthLogout)

		apiV1.GET("/user", s.requireSession(), s.handleGetUser)

		apiV1.POST("/images", s.requireSession(), s.handleUploadImage(false))

		albums := apiV1.Group("/albums")
		albums.GET("", s.requireSession(), s.handleListAlbums)
		albums.POST("", s.requireSession(), s.handleCreateAlbum)
		albums.GET("/meta", s.handleListAlbumsMeta)
		albums.GET("/:albumId", s.handleGetAlbum)
		albums.PUT("/:albumId", s.requireSession(), s.handleUpdateAlbum)
		albums.DELETE("/:albumId", s.requireSession(), s.handleDeleteAlbum)

		apiKeys := apiV1.Group("/api-keys", s.requireSession())
		apiKeys.GET("", s.handleListAPIKeys)
		apiKeys.POST("", s.handleCreateAPIKey)
		apiKeys.DELETE("/:id", s.handleRevokeAPIKey)
	}

	openAPI := r.Group("/api/openapi/v1")
	{
		openAPI.GET("/openapi.json", s.handleOpenAPISpec)
		openAPI.POST("/images", s.requireAPIKey(auth.ScopeAlbumsWrite), s.handleUploadImage(true))
		openAPI.GET("/albums", s.requireAPIKey(auth.ScopeAlbumsRead), s.handleListAlbums)
		openAPI.POST("/albums", s.requireAPIKey(auth.ScopeAlbumsWrite), s.handleCreateAlbum)
		openAPI.GET("/albums/:albumId", s.requireAPIKey(auth.ScopeAlbumsRead), s.handleGetAlbum)
		openAPI.PUT("/albums/:albumId", s.requireAPIKey(auth.ScopeAlbumsWrite), s.handleUpdateAlbum)
		openAPI.POST("/albums/:albumId/photos", s.requireAPIKey(auth.ScopeAlbumsWrite), s.handleAppendAlbumPhotos)
		openAPI.DELETE("/albums/:albumId", s.requireAPIKey(auth.ScopeAlbumsDelete), s.handleDeleteAlbum)
	}

	// Normalize trailing slashes without issuing 307 redirects (brando-admin posts to /albums/ and /images/).
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if len(req.URL.Path) > 1 && strings.HasSuffix(req.URL.Path, "/") {
			req2 := req.Clone(req.Context())
			req2.URL.Path = strings.TrimRight(req.URL.Path, "/")
			if req2.URL.Path == "" {
				req2.URL.Path = "/"
			}
			r.ServeHTTP(w, req2)
			return
		}
		r.ServeHTTP(w, req)
	})
}
