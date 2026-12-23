# Build: the SQLite driver is pure Go, so CGO is not needed.
FROM golang:1.26.12-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ENV CGO_ENABLED=0

# Filled by CI from git/date; the default keeps a plain docker build working.
# git describe must run outside the image because .dockerignore drops .git.
ARG VERSION=dev
ARG BUILD_TIME=dev

# A plain docker build keeps the dev default; warn, but let local builds finish.
RUN if [ "${VERSION}" = "dev" ]; then echo "WARNING: VERSION=dev, pass --build-arg VERSION=<version> for a release image"; fi

RUN go build -trimpath -ldflags "-s -w -X main.version=${VERSION} -X main.buildTime=${BUILD_TIME}" -o /out/larago ./cmd/main.go \
 && go build -trimpath -ldflags "-s -w" -o /out/goat ./cmd/goat

FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S larago \
 && adduser -S -G larago -h /app larago

WORKDIR /app

COPY --from=build /out/larago /app/larago
COPY --from=build /out/goat /app/goat

# The SQLite file and daily logs must be writable by the non-root user.
RUN mkdir -p /app/database /app/logs \
 && chown -R larago:larago /app

USER larago

EXPOSE 8080

ENV APP_ENV=production \
    APP_PORT=:8080 \
    DB_CONNECTION=sqlite \
    DB_DATABASE=database.sqlite \
    LOG_CHANNEL=stdout

# Readiness, not liveness: the container is only healthy once the schema is
# migrated too (/health stays 200 even with the database down).
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD wget -q -O /dev/null "http://127.0.0.1:${APP_PORT#:}/health/ready" || exit 1

ENTRYPOINT ["/app/larago"]
