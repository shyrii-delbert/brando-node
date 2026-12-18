package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func (s *Server) handleOpenAPISpec(c *gin.Context) {
	proto := "https"
	if fwd := c.GetHeader("X-Forwarded-Proto"); fwd != "" {
		proto = strings.TrimSpace(strings.Split(fwd, ",")[0])
	} else if c.Request.TLS == nil {
		proto = "http"
	}
	host := c.Request.Host
	if host == "" {
		host = "localhost:" + s.Cfg.Port
	}
	c.JSON(http.StatusOK, buildOpenAPISpec(proto+"://"+host))
}

func buildOpenAPISpec(serverOrigin string) gin.H {
	return gin.H{
		"openapi": "3.1.0",
		"info": gin.H{
			"title":       "Brando Open API",
			"version":     "1.0.0",
			"description": "Programmatic API for uploading photos (including HEIC and Motion/Live Photos) and managing Brando photo albums. Authenticate with HTTP Basic Auth (AccessKey:SecretKey) or X-Access-Key / X-Secret-Key headers.",
		},
		"servers": []gin.H{
			{"url": serverOrigin + "/api/openapi/v1"},
		},
		"components": gin.H{
			"securitySchemes": gin.H{
				"BasicAuth": gin.H{
					"type":        "http",
					"scheme":      "basic",
					"description": "Username = access_key (ak_...), Password = secret_key (sk_...)",
				},
				"AccessKeyHeader": gin.H{
					"type": "apiKey",
					"in":   "header",
					"name": "X-Access-Key",
				},
				"SecretKeyHeader": gin.H{
					"type": "apiKey",
					"in":   "header",
					"name": "X-Secret-Key",
				},
			},
			"schemas": gin.H{
				"PhotoInput": gin.H{
					"type":     "object",
					"required": []string{"imageId", "isPost"},
					"properties": gin.H{
						"imageId":     gin.H{"type": "string", "description": "Image ID returned by POST /images"},
						"title":       gin.H{"type": "string", "description": "Photo title (required when unifiedCaption is false; optional when unifiedCaption is true)"},
						"description": gin.H{"type": "string", "description": "Photo caption/description (can be empty string; optional when unifiedCaption is true)"},
						"isPost":      gin.H{"type": "boolean", "description": "Whether this photo is the album cover (at most one per album)"},
					},
				},
				"AppendPhotoInput": gin.H{
					"type":     "object",
					"required": []string{"imageId"},
					"properties": gin.H{
						"imageId":     gin.H{"type": "string", "description": "Image ID returned by POST /images"},
						"title":       gin.H{"type": "string", "description": "Photo title (required unless the album uses unifiedCaption)"},
						"description": gin.H{"type": "string", "default": ""},
						"isPost":      gin.H{"type": "boolean", "default": false, "description": "Set true to replace the album cover with this photo"},
					},
				},
				"AlbumWriteRequest": gin.H{
					"type":     "object",
					"required": []string{"mainArea", "subArea", "date", "photos"},
					"properties": gin.H{
						"mainArea":           gin.H{"type": "string", "example": "深圳"},
						"subArea":            gin.H{"type": "string", "example": "深圳湾公园"},
						"date":               gin.H{"type": "string", "format": "date-time", "example": "2026-05-12T00:00:00.000Z"},
						"unifiedCaption":     gin.H{"type": "boolean", "default": false, "description": "When true, the album displays a single shared captionTitle/captionDescription across all photos"},
						"captionTitle":       gin.H{"type": "string", "default": "", "description": "Unified primary caption used when unifiedCaption is true"},
						"captionDescription": gin.H{"type": "string", "default": "", "description": "Unified secondary caption used when unifiedCaption is true"},
						"photos": gin.H{
							"type":  "array",
							"items": gin.H{"$ref": "#/components/schemas/PhotoInput"},
						},
					},
				},
			},
		},
		"security": []gin.H{
			{"BasicAuth": []string{}},
			{"AccessKeyHeader": []string{}, "SecretKeyHeader": []string{}},
		},
		"paths": gin.H{
			"/images": gin.H{
				"post": gin.H{
					"operationId": "uploadImage",
					"summary":     "Upload an image or Live/Motion Photo (scope: albums:write)",
					"description": "Uploads a photo via multipart/form-data (field name: image). Supports jpg, jpeg, png, webp, bmp, gif, heic, heif (including Ultra HDR JPEG and Live/Motion Photos). Automatically extracts EXIF, preserves HDR gain maps as dual-metadata Ultra HDR JPEG for origin/1080p, extracts embedded Live/Motion Photo video if present, and deduplicates by SHA-256.",
					"requestBody": gin.H{
						"required": true,
						"content": gin.H{
							"multipart/form-data": gin.H{
								"schema": gin.H{
									"type":     "object",
									"required": []string{"image"},
									"properties": gin.H{
										"image": gin.H{"type": "string", "format": "binary"},
									},
								},
							},
						},
					},
					"responses": gin.H{
						"200": gin.H{"description": "Image uploaded (or deduplicated). Returns { code: 0, data: { imageId, image } }."},
					},
				},
			},
			"/albums": gin.H{
				"get": gin.H{
					"operationId": "listAlbums",
					"summary":     "List albums with optional filters (scope: albums:read)",
					"parameters": []gin.H{
						{"name": "query", "in": "query", "schema": gin.H{"type": "string"}, "description": "Keyword matching mainArea or subArea"},
						{"name": "start_date", "in": "query", "schema": gin.H{"type": "string"}, "description": "YYYY-MM-DD"},
						{"name": "end_date", "in": "query", "schema": gin.H{"type": "string"}, "description": "YYYY-MM-DD"},
						{"name": "page", "in": "query", "schema": gin.H{"type": "integer", "minimum": 1}},
						{"name": "page_size", "in": "query", "schema": gin.H{"type": "integer", "minimum": 1}},
					},
					"responses": gin.H{
						"200": gin.H{"description": "Returns { code: 0, data: { albums, total } }."},
					},
				},
				"post": gin.H{
					"operationId": "createAlbum",
					"summary":     "Create a new album (scope: albums:write)",
					"requestBody": gin.H{
						"required": true,
						"content": gin.H{
							"application/json": gin.H{
								"schema": gin.H{"$ref": "#/components/schemas/AlbumWriteRequest"},
							},
						},
					},
					"responses": gin.H{
						"200": gin.H{"description": "Returns { code: 0, data: { albumId } }."},
					},
				},
			},
			"/albums/{albumId}": gin.H{
				"get": gin.H{
					"operationId": "getAlbum",
					"summary":     "Get album details with photos and EXIF (scope: albums:read)",
					"parameters":  []gin.H{{"name": "albumId", "in": "path", "required": true, "schema": gin.H{"type": "string"}}},
					"responses":   gin.H{"200": gin.H{"description": "Returns { code: 0, data: { album } }."}},
				},
				"put": gin.H{
					"operationId": "updateAlbum",
					"summary":     "Replace album metadata and photos (scope: albums:write)",
					"parameters":  []gin.H{{"name": "albumId", "in": "path", "required": true, "schema": gin.H{"type": "string"}}},
					"requestBody": gin.H{
						"required": true,
						"content": gin.H{
							"application/json": gin.H{
								"schema": gin.H{"$ref": "#/components/schemas/AlbumWriteRequest"},
							},
						},
					},
					"responses": gin.H{"200": gin.H{"description": "Returns { code: 0, data: {} }."}},
				},
				"delete": gin.H{
					"operationId": "deleteAlbum",
					"summary":     "Delete an album (scope: albums:delete)",
					"parameters":  []gin.H{{"name": "albumId", "in": "path", "required": true, "schema": gin.H{"type": "string"}}},
					"responses":   gin.H{"200": gin.H{"description": "Returns { code: 0, data: {} }."}},
				},
			},
			"/albums/{albumId}/photos": gin.H{
				"post": gin.H{
					"operationId": "appendAlbumPhotos",
					"summary":     "Append one or more photos to an existing album (scope: albums:write)",
					"parameters":  []gin.H{{"name": "albumId", "in": "path", "required": true, "schema": gin.H{"type": "string"}}},
					"requestBody": gin.H{
						"required": true,
						"content": gin.H{
							"application/json": gin.H{
								"schema": gin.H{
									"type":     "object",
									"required": []string{"photos"},
									"properties": gin.H{
										"photos": gin.H{
											"type":     "array",
											"minItems": 1,
											"items":    gin.H{"$ref": "#/components/schemas/AppendPhotoInput"},
										},
									},
								},
							},
						},
					},
					"responses": gin.H{"200": gin.H{"description": "Returns updated { code: 0, data: { album } }."}},
				},
			},
		},
	}
}
