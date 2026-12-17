# CLAUDE.md

This file provides guidance to coding agents working in this repository.

## Common Commands

- **Build the project**:
  ```bash
  go build -o brando-node ./cmd/server
  ```
- **Run the application**:
  ```bash
  go run ./cmd/server            # Serves HTTP on :8088 (or $PORT)
  ```
- **Run tests**:
  ```bash
  CGO_ENABLED=0 go test -v ./...
  ```
- **Docker build**:
  ```bash
  docker build -t brando-node .
  ```

## Required Environment Variables

Create a `.env` file in the root directory (compatible with legacy Node `.env`):
```env
DB_HOST=127.0.0.1
DB_USER=brando
DB_PASS=replace-with-real-password
DB_NAME=brando

SECRET_ID=replace-with-s3-access-key
SECRET_KEY=replace-with-s3-secret-key
IMAGES_BUCKET_NAME=brando-static
BUCKET_ENDPOINT=https://example.r2.cloudflarestorage.com
BUCKET_REGION=auto
CDN_PREFIX=https://static.example.com/

OIDC_ISSUER=https://sso.delbertbeta.life
OIDC_CLIENT_ID=replace-with-oidc-client-id
OIDC_CLIENT_SECRET=replace-with-oidc-client-secret
OIDC_REDIRECT_URI=https://brando.delbertbeta.life/api/v1/auth/callback
SESSION_SECRET=replace-with-at-least-32-char-random-secret
SESSION_COOKIE_KEY=brando_session
```

Optional environment variables:
- `PORT`: HTTP listen port (defaults to `8088`).
- `DB_PORT`: MySQL/MariaDB port if not included in `DB_HOST` (defaults to `3306`).
- `NODE_ENV=production` or `PROD=1`: Enables Gin release mode, secure cookies, and safe production schema checks (ensures `api_keys` table and `images.live_photo` column without altering legacy tables).
- `LOG_LEVEL`: Optional `slog` level (`debug`, `info`, `warn`, `error`).

## Architecture Overview

Photo and album management backend written in Go (migrated 1:1 from Node.js/TypeScript), serving HTTP on `:8088`.

### Package Layout
```text
cmd/server/main.go             # Entry point (config, slog, MySQL, S3, HTTP, graceful shutdown)
internal/
├── auth/                      # HMAC-SHA256 session cookies, OIDC PKCE/userinfo client, AK/SK API keys
├── config/                    # .env + env var loading, MySQL DSN builder
├── errx/                      # Business error codes (-1..-3, 1001..1007, 3001, 4001) & JSON helpers
├── handler/                   # Gin router, CORS, trailing-slash normalization, all /api/v1 & /api/openapi/v1 handlers
├── media/                     # Embedded watermark.png, magic-byte detection, pure-Go EXIF, Motion Photo extraction, ImageMagick 7 WebP pipeline
├── model/                     # GORM entities matching legacy Sequelize table/column names (albums, photos, images, api_keys)
└── storage/                   # MySQL/GORM pool, schema ensure, AWS SDK v2 S3/R2 client
```

### Compatibility Guarantees
- **Database**: Preserves exact Sequelize table/column names (`albums`, `photos`, `images`, `api_keys`, camelCase `createdAt`/`updatedAt`, `photos.album_id`, `images.image_id` -> `photos.id`).
- **Session Cookies**: `<base64url(JSON)>.<base64url(HMAC-SHA256)>` signed with `SESSION_SECRET`, byte-for-byte compatible with legacy Node.js sessions.
- **API Contract**: Preserves `{ "code": 0, "data": ... }` and `{ "code": <int>, "data": { "msg": "..." } }` envelopes, trailing-slash routes without 307 redirects, and OpenAPI 3.1.0 spec at `/api/openapi/v1/openapi.json`.
- **Image Processing**: Static Go binary (`CGO_ENABLED=0`) shelling out to ImageMagick 7 (`magick`) for auto-orient, embedded Lanczos watermark compositing, and multi-resolution WebP output (`origin` ≤ 2560px + `480p`/`720p`/`1080p`).
