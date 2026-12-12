# Cat Images & Memes API

A free, open collection of 3,587 cat images and cat memes, with a small JSON and image API. No sign-up or API key needed. It's a single Go server, and you can run your own copy.

- **Website:** [cats.undefinedvoid.art](https://cats.undefinedvoid.art/)
- **API reference (Swagger UI):** [cats.undefinedvoid.art/docs](https://cats.undefinedvoid.art/docs), generated from the Go code with [Huma](https://huma.rocks); the spec is at [`/openapi.json`](https://cats.undefinedvoid.art/openapi.json)

## Run it locally

You need [Go 1.26](https://go.dev/dl/) or newer.

```sh
git clone https://github.com/manojpawarsj12/cars.git
cd cars
cp .env.example .env
go run ./cmd/server
```

Open http://localhost:8080. The page, the API and the Swagger docs (http://localhost:8080/docs) all run from this one server.

The image files aren't in git, so by default `.env` points image links at the live site. To serve your own, put the files in `assets/` (named as in [`cats.json`](cats.json), e.g. `42.jpg`) and set `IMAGE_BASE_URL=` to empty. You also need local images for resizing (`?width=` / `?height=`).

Or with Docker:

```sh
docker build -t cats . && docker run --rm -p 8080:8080 --env-file .env cats
```

## The API

| Request | What you get |
|---|---|
| `GET /api/cats/random` | A random cat as JSON |
| `GET /api/cats/{id}` | One cat as JSON |
| `GET /api/cats?page=1&limit=24` | A page of cats (`limit` up to 100) |
| `GET /cats/random` | Redirects to a random image |
| `GET /cats/{id}` | Redirects to that cat's image |

Add `?width=` and/or `?height=` (1 to 4000 pixels) to any image link to resize it. Each cat in JSON looks like:

```json
{ "id": 42, "type": "image/jpeg", "size": 22406, "url": "https://…/42.jpg" }
```

Image links work anywhere an image does: `<img src="https://cats.undefinedvoid.art/cats/random">`. CORS is open, and a cat's id and image never change. The [Swagger docs](https://cats.undefinedvoid.art/docs) list every parameter, response and error, and you can try each endpoint from there. The website has examples in JavaScript, Python, Go, Rust and curl.

## Project layout

| Path | What it is |
|---|---|
| `cmd/server/` | The web server; settings come from `.env` (see [`.env.example`](.env.example)) |
| `cmd/cats/` | The image tool: `check`, `add` and `manifest` |
| `internal/server/` | API (declared with Huma on chi, which generates the OpenAPI spec and `/docs`), image and page handlers |
| `internal/catalog/` | Reading, building and checking the image list |
| `internal/resize/` | Image resizing |
| `cats.json` | The image list, built into the binary |
| `web/` | The page (no build step). `index.html`, `robots.txt` and `sitemap.xml` are Go templates filled with `SITE_URL`; the rest is served as is |
| `Dockerfile`, `docker-compose.yml` | The server image; the compose file adds Traefik for HTTPS and load balancing |

To deploy with HTTPS, set `DOMAIN` and `CF_DNS_API_TOKEN` in `.env` (the domain's DNS must be on Cloudflare) and run `docker compose up -d --build`.

## Add your own cat memes

1. Fork this repository.
2. Add your images to `submissions/` (on GitHub: **Add file → Upload files**).
3. Open a pull request saying where they came from.

Images must be cat memes, `.jpg`, `.jpeg`, `.png`, `.gif` or `.webp`, 5 MB or smaller, safe for work, and something you have the right to share. `go run ./cmd/cats check` runs the same checks a maintainer does.

## Dataset sources

| Cats | Source | Licence |
|---|---|---|
| 1 to 2283 | [Cats from Memes](https://www.kaggle.com/datasets/vekosek/cats-from-memes) by vekosek3000, on Kaggle | [Apache 2.0](https://www.apache.org/licenses/LICENSE-2.0) |
| 2284 to 2337 | [Cat Memes](https://huggingface.co/datasets/pielet/cat-memes) by pielet, on Hugging Face | MIT |
| 2338 to 3587 | [Cat Images Dataset](https://github.com/AtharvaTaras/Cat-Images-Dataset) by AtharvaTaras, scraped from Bing | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) |

Images keep their datasets' licences, so check them before reusing images. Thanks to the dataset authors for sharing them.

## License

The code is under the [MIT License](LICENSE). Images are under the licences above.
