# Multi-stage build cho ProxVN Server
FROM golang:1.26.11-alpine AS builder

RUN apk add --no-cache git

WORKDIR /build

# Copy go mod files
COPY src/backend/go.mod src/backend/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download && go mod verify

# Copy source code
COPY src/backend/ ./

# Build server
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -mod=readonly -buildvcs=false -trimpath -ldflags="-w -s" -o proxvn-server ./cmd/server

# Runtime stage
FROM alpine:3.23

# Install runtime dependencies (libcap for setcap)
RUN apk --no-cache add ca-certificates libcap tzdata

WORKDIR /app

# Copy server binary from builder
COPY --from=builder /build/proxvn-server .

# Copy frontend files
COPY src/frontend/ ./frontend/

# Create directories
RUN mkdir -p /data /app/bin && chmod 0700 /data

# Environment variables
ENV DATA_DIR=/data \
    DB_PATH=/data/proxvn.db \
    FRONTEND_DIR=/app/frontend \
    BIN_DIR=/app/bin \
    DASHBOARD_BIND=127.0.0.1 \
    PROXVN_AUTO_UPDATE=false

# Expose ports
# 8882 - Main tunnel server
# 2222 - SSH gateway (ssh -R), when SSH_GATEWAY_PORT=2222
# 8881 - HTTP admin
# 10000-20000 - Public ports for tunnels
EXPOSE 443 2222 8882 8882/udp 10000-20000 10000-20000/udp

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8881/health || exit 1

# Run as non-root user.
# setcap MUST be the last mutation of the binary: chown -R strips the
# security.capability xattr, so granting NET_BIND_SERVICE (to bind :443)
# has to happen after the chown.
RUN addgroup -g 1000 proxvn && \
    adduser -D -u 1000 -G proxvn proxvn && \
    chown -R proxvn:proxvn /app /data && \
    setcap 'cap_net_bind_service=+ep' /app/proxvn-server

USER proxvn

# Default command
CMD ["./proxvn-server", "-port", "8881"]
