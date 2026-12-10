# Videohub – Go-Server mit eingebetteter Svelte-Oberfläche, Laufzeit mit Jellyfin-ffmpeg.
# Nur linux/amd64.

# 1. Oberfläche bauen und testen.
FROM node:22 AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm test && npm run build

# 2. Server bauen (statisch, ohne CGO).
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN mkdir /out \
 && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/videohub ./cmd/videohub \
 && CGO_ENABLED=0 go test -c -tags gpu -o /out/playback.test ./internal/playback/

# 3. Laufzeit-Grundlage: Jellyfin-ffmpeg (hat tonemap_cuda, NVDEC/NVENC) aus dem
# offiziellen Jellyfin-APT-Repo. Paketname über JELLYFIN_FFMPEG anpassbar.
FROM debian:bookworm-slim AS runtime-base
ARG JELLYFIN_FFMPEG=jellyfin-ffmpeg8
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl gnupg tzdata \
 && curl -fsSL https://repo.jellyfin.org/jellyfin_team.gpg.key | gpg --dearmor -o /usr/share/keyrings/jellyfin.gpg \
 && echo "deb [signed-by=/usr/share/keyrings/jellyfin.gpg arch=amd64] https://repo.jellyfin.org/debian bookworm main" > /etc/apt/sources.list.d/jellyfin.list \
 && apt-get update \
 && apt-get install -y --no-install-recommends "$JELLYFIN_FFMPEG" \
 && apt-get purge -y --auto-remove curl gnupg \
 && rm -rf /var/lib/apt/lists/*
ENV NVIDIA_VISIBLE_DEVICES=all \
    NVIDIA_DRIVER_CAPABILITIES=compute,video,utility \
    VH_DATA_DIR=/data \
    VH_MEDIA_ROOT=/media \
    VH_PORT=8080

# Go-Tests gegen das ffmpeg, das auch im Image läuft (Jellyfin-ffmpeg, nicht Debian-ffmpeg):
# Die Tests erzeugen ihre Testvideos selbst, und Version und Standardverhalten von ffmpeg
# beeinflussen das Ergebnis. Ein Build mit roten Tests wird kein Image.
FROM runtime-base AS test
COPY --from=build /usr/local/go /usr/local/go
ENV PATH=/usr/lib/jellyfin-ffmpeg:/usr/local/go/bin:$PATH \
    CGO_ENABLED=0 GOFLAGS=-buildvcs=false GOCACHE=/tmp/gocache GOMODCACHE=/tmp/gomod
WORKDIR /src
COPY --from=build /src ./
RUN go test ./... && touch /tests-passed

# Debug-Ziel: nur die GPU-Test-Binary.
#   docker build --target gputest -t videohub-gputest .
#   docker run --rm --gpus all videohub-gputest /playback.test -test.run GPU -test.v
FROM runtime-base AS gputest
COPY --from=build /out/playback.test /playback.test
ENTRYPOINT []

# 4. Endgültiges Image (letzte Stufe = Vorgabeziel).
FROM runtime-base
RUN useradd --system --uid 10001 --no-create-home videohub \
 && mkdir -p /data /media \
 && chown videohub /data
# Erzwingt, dass die Tests-Stufe durchlaufen wurde (BuildKit baut sonst nur, was gebraucht wird).
COPY --from=test /tests-passed /tmp/tests-passed
COPY --from=build /out/videohub /usr/local/bin/videohub
USER videohub
EXPOSE 8080
VOLUME ["/data"]
# Der Server prüft sich selbst (Unterbefehl 'healthcheck', liest VH_PORT).
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD ["/usr/local/bin/videohub","healthcheck"]
ENTRYPOINT ["/usr/local/bin/videohub"]
