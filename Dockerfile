FROM alpine:3.21 AS uhdr-builder
RUN apk add --no-cache build-base cmake ninja git libjpeg-turbo-dev
RUN apk add --no-cache libjpeg-turbo-static
RUN git clone --depth 1 --branch v1.4.0 https://github.com/google/libultrahdr.git /src/libultrahdr && \
    cmake -S /src/libultrahdr -B /src/libultrahdr/build -G Ninja \
      -DCMAKE_BUILD_TYPE=Release \
      -DBUILD_SHARED_LIBS=OFF \
      -DJPEG_INCLUDE_DIR=/usr/include \
      -DJPEG_LIBRARY=/usr/lib/libjpeg.a \
      -DUHDR_BUILD_EXAMPLES=ON \
      -DUHDR_BUILD_TESTS=OFF \
      -DUHDR_BUILD_BENCHMARK=OFF \
      -DUHDR_BUILD_FUZZERS=OFF \
      -DUHDR_WRITE_ISO=ON \
      -DUHDR_WRITE_XMP=ON && \
    cmake --build /src/libultrahdr/build --target ultrahdr_app

FROM golang:1.27-alpine AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /brando-node ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata imagemagick imagemagick-jpeg imagemagick-webp imagemagick-heic

COPY --from=uhdr-builder /src/libultrahdr/build/ultrahdr_app /usr/local/bin/ultrahdr_app
COPY --from=builder /brando-node /brando-node

EXPOSE 8088

CMD ["/brando-node"]
