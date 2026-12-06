# Images in assets/ are mounted at run time, not built in.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/catmemes ./cmd/server \
 && mkdir -p /out/logs /out/assets

# Static binary, distroless, non-root.
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/catmemes /app/catmemes
COPY web /app/web
# Owned by nonroot so the logs volume is writable.
COPY --from=build --chown=nonroot:nonroot /out/logs /app/logs
COPY --from=build /out/assets /app/assets
ENV ADDR=:8080 STATIC_DIR=/app/web IMAGES_DIR=/app/assets LOG_FILE=/app/logs/server.log
EXPOSE 8080
ENTRYPOINT ["/app/catmemes"]
