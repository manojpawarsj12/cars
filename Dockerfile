# Production image: images live on the CDN (IMAGE_BASE_URL), and the list of
# them is built into the binary from cats.json, so no images are copied here.
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod cats.json ./
COPY *.go ./
COPY web ./web
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /cats .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /cats /cats
ENV PORT=8080 IMAGE_BASE_URL=https://catmemes-cdn.pages.dev
EXPOSE 8080
ENTRYPOINT ["/cats"]
