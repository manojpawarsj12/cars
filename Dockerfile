# Images are baked into the container, so it needs no volume or storage service.
# CI builds with --build-arg CATS_DIR=testdata/cats since the archive isn't in git.
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
COPY web ./web
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /cats .

FROM gcr.io/distroless/static-debian12:nonroot
ARG CATS_DIR=archive/cats_from_memes
COPY --from=build /cats /cats
COPY ${CATS_DIR} /data/cats
ENV CATS_DIR=/data/cats PORT=8080
EXPOSE 8080
ENTRYPOINT ["/cats"]
