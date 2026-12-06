# The cat memes server. The images (assets/, ~200 MB, not in git) are mounted at run time,
# not built in; see docker-compose.yml.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/catmemes ./cmd/server \
 && mkdir -p /out/logs /out/assets

# Static binary on a minimal image with no shell, running as a non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/catmemes /app/catmemes
COPY web /app/web
# Owned by the non-root user, so a volume mounted here starts out writable.
COPY --from=build --chown=nonroot:nonroot /out/logs /app/logs
COPY --from=build /out/assets /app/assets
ENV ADDR=:8080 STATIC_DIR=/app/web IMAGES_DIR=/app/assets LOG_FILE=/app/logs/server.log
EXPOSE 8080
ENTRYPOINT ["/app/catmemes"]
