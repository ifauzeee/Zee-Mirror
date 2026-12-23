
FROM golang:1.26.12-alpine AS builder
RUN apk add --no-cache git ca-certificates
WORKDIR /build
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
# GOGC=20: the Telegram client library needs more than 4 GB of memory to compile otherwise.
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 GOOS=linux GOGC=20 go build -ldflags="-w -s" -o zee-mirror ./cmd/zee-mirror


FROM alpine:3.25
LABEL maintainer="Zee-Mirror Bot"
LABEL description="Telegram Mirror/Leech Bot"

# .build-deps only serves to build Python packages.
# Dependabot updates requirements.txt, and every update installs fresh packages below.
COPY requirements.txt /tmp/requirements.txt
RUN apk upgrade --no-cache && apk add --no-cache \
    ca-certificates \
    tzdata \
    aria2 \
    ffmpeg \
    python3 \
    py3-pip \
    7zip \
    curl \
    nodejs \
    py3-cryptography \
    py3-pycryptodomex \
    coreutils && \
    apk add --no-cache --virtual .build-deps gcc musl-dev python3-dev && \
    pip3 install --break-system-packages --no-cache-dir -r /tmp/requirements.txt && \
    echo "--js-runtimes node" > /etc/yt-dlp.conf && \
    apk del .build-deps

COPY --from=rclone/rclone:1.76.1 /usr/local/bin/rclone /usr/bin/rclone
RUN chmod 755 /usr/bin/rclone

RUN addgroup -S botgroup && adduser -D -G botgroup botuser
RUN mkdir -p /app/downloads /app/config /app/data /home/botuser/.cache/yt-dlp && \
    chown -R botuser:botgroup /app /home/botuser

WORKDIR /app
COPY --from=builder /build/zee-mirror /app/zee-mirror
COPY --from=builder /build/migrations /app/migrations
COPY web/ /app/dist/
RUN chmod +x /app/zee-mirror && \
    chown -R botuser:botgroup /app

USER botuser

ENV BOT_TOKEN="" \
    OWNER_ID="" \
    AUTHORIZED_USERS="" \
    RCLONE_DEST="gdrive:/MirrorBot" \
    MAX_CONCURRENT_DOWNLOADS="3" \
    DOWNLOAD_DIR="/app/downloads" \
    CONFIG_DIR="/app/config" \
    HOME="/home/botuser" \
    PATH="/usr/local/bin:/usr/bin:/bin:/home/botuser/.local/bin"

EXPOSE 8080

VOLUME ["/app/downloads", "/app/config"]

HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD curl -f http://localhost:8080/api/health || exit 1

CMD ["/app/zee-mirror"]