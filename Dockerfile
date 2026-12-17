FROM golang:1.27-alpine AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /brando-node ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata imagemagick imagemagick-jpeg imagemagick-webp imagemagick-heic

COPY --from=builder /brando-node /brando-node

EXPOSE 8088

CMD ["/brando-node"]
