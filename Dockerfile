# ---- build stage ----
FROM golang:1.25-alpine AS builder

WORKDIR /app

# Copy module metadata and vendored deps first for better layer caching.
COPY go.mod go.sum ./
COPY vendor ./vendor
COPY . .

# Build from vendor so the image build does not need proxy.golang.org.
RUN CGO_ENABLED=0 GOOS=linux go build -mod=vendor -trimpath -ldflags="-s -w" -o /dps ./cmd/api

# ---- runtime stage ----
# Alpine from Docker Hub (avoids gcr.io distroless 403 in some networks).
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -H -u 65532 nonroot

COPY --from=builder /dps /dps

USER nonroot
EXPOSE 8080

ENTRYPOINT ["/dps"]
