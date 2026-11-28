# The Go API server. Build from backend/ (docker compose does this).
# Stage 1 compiles a static binary; stage 2 is a small Alpine image with only
# the binary and CA certificates (for HTTPS to Plaid).

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Pure Go SQLite (modernc.org/sqlite), so no CGO.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3
RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -H -u 10001 app \
    && mkdir -p /app/data && chown app:app /app/data && chmod 700 /app/data
COPY --from=build /out/server /usr/local/bin/server
# WORKDIR /app makes the .env path ./data/<file>.db land in the /app/data volume.
WORKDIR /app
USER app
VOLUME /app/data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/server"]
