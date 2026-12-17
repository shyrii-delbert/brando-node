# Brando

Photo and album management backend service written in Go (rewritten 1:1 from Node.js/TypeScript).

## Features

- **Photo Upload & Processing**: Magic-byte validation (`jpg/jpeg/png/webp/gif/bmp/heic/heif`), SHA-256 deduplication, pure-Go EXIF extraction, Google/Apple Motion Photo video extraction (`live-photos/<id>.<mp4|mov>`), embedded watermark compositing, and multi-resolution WebP generation (`origin`, `480p`, `720p`, `1080p`) via ImageMagick 7 (`magick`).
- **Albums API**: Admin CRUD (`/api/v1/albums`), public cover listing (`/api/v1/albums/meta`), public detail (`/api/v1/albums/:albumId`), keyword & date range filtering, and transactional photo updates.
- **BFF OIDC Authentication**: Authorization Code + PKCE (`S256`) login flow with HMAC-SHA256 signed `HttpOnly` session cookies (`brando_session`).
- **Programmatic OpenAPI v1**: Personal Access Key / Secret Key (`ak_...` / `sk_...`) management with scoped permissions (`albums:read`, `albums:write`, `albums:delete`), HTTP Basic Auth / `X-Access-Key` + `X-Secret-Key` headers, and OpenAPI 3.1.0 spec at `/api/openapi/v1/openapi.json`.

## Quick Start

### Prerequisites

- Go 1.27+
- ImageMagick 7 (`magick`) with WebP and HEIC delegates
- MariaDB / MySQL and S3-compatible object storage (e.g. Cloudflare R2)

### Build & Run

```bash
cp .env.example .env
# Edit .env with your database, S3/R2, and OIDC settings

go build -o brando-node ./cmd/server
./brando-node
```

### Test

```bash
CGO_ENABLED=0 go test -v ./...
```

### Docker

```bash
docker build -t brando-node .
docker run --rm -p 8088:8088 --env-file .env brando-node
```
