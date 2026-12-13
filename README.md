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
| `GET /api/cats/random/{count}` | Up to 50 different random cats: `{"cats": [...]}` |
| `GET /api/cats?page=1&limit=24` | A page of cats (`limit` up to 100) |
| `GET /api/categories` | The categories and how many cats each has |
| `GET /api/categories/{name}?page=1&limit=24` | A page of one category's cats |
| `GET /api/categories/{name}/random` | A random cat from one category |
| `GET /api/breeds` | The 68 breeds and coat types, each with a (silly) description and a photo count |
| `GET /api/breeds/{breed}?page=1&limit=24` | A page of one breed's photos, e.g. `maine-coon` |
| `GET /api/breeds/{breed}/random` | A random photo of one breed |
| `GET /cats/random` | Redirects to a random image |
| `GET /cats/{id}` | Redirects to that cat's image |

Add `?width=` and/or `?height=` (1 to 4000 pixels) to any image link to resize it. Each cat in JSON looks like:

```json
{ "id": 4000, "category": "photos", "breed": "maine-coon", "type": "image/png", "size": 80509, "url": "https://…/4000.png" }
```

`category` is `memes`, `photos` or `submitted` (added by contributors). `breed` is there only for photos labelled with one.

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

To add a breed dataset, put it in folders named after the breeds (`maine_coon_cat/`, `Maine Coon/` and `maine-coon/` all become `maine-coon`) and run `go run ./cmd/cats add-breeds path/to/dataset`. It copies the images into `assets/` as photos of those breeds, skips exact duplicates of images already there, and updates `cats.json`. A new breed also needs a description in `internal/server/breeds.go`; the tests check for it.

## Dataset sources

| Cats | Source | Licence |
|---|---|---|
| 1 to 2283 | [Cats from Memes](https://www.kaggle.com/datasets/vekosek/cats-from-memes) by vekosek3000, on Kaggle | [Apache 2.0](https://www.apache.org/licenses/LICENSE-2.0) |
| 2284 to 2337 | [Cat Memes](https://huggingface.co/datasets/pielet/cat-memes) by pielet, on Hugging Face | MIT |
| 2338 to 3587 | [Cat Images Dataset](https://github.com/AtharvaTaras/Cat-Images-Dataset) by AtharvaTaras, scraped from Bing | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) |
| 3588 to 8411 | [Cat Breeds Dataset](https://github.com/AtharvaTaras/Cat-Breeds-Dataset) by Atharva Taras, 2026; breed labels from its folders. Changes: files renumbered, 11 exact duplicates left out | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) |
| 8412 to 15411 | [CatBreedsRefined-7k](https://www.kaggle.com/datasets/doctrinek/catbreedsrefined-7k) (v2) by DoctrineK, on Kaggle, itself built from [Gano Cat Breed Image Collection](https://www.kaggle.com/datasets/shawngano/gano-cat-breed-image-collection), [Pop Cats](https://www.kaggle.com/datasets/knucharat/pop-cats), [Aml-Hassan-Abd-El-hamid/datasets](https://github.com/Aml-Hassan-Abd-El-hamid/datasets) and [Cat Breeds Dataset Cleared](https://www.kaggle.com/datasets/denispotapov/cat-breeds-dataset-cleared); breed labels from its folders. Changes: files renumbered | [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) |
| 15412 to 135240 | [Cat Breeds Dataset](https://www.kaggle.com/datasets/ma7555/cat-breeds-dataset) by ma7555, on Kaggle: photos from Petfinder adoption listings, labelled by the people who listed the cats, so some labels are coat colours (calico, tuxedo) rather than breeds. Changes: files renumbered, 6,778 exact duplicates left out, a few folders renamed to match the breed names above, two files given their real extension | [Open Database License](https://opendatacommons.org/licenses/odbl/1-0/) / [Database Contents License](https://opendatacommons.org/licenses/dbcl/1-0/) |

Images keep their datasets' licences, so check them before reusing images. Thanks to the dataset authors for sharing them.

## License

The code is under the [MIT License](LICENSE). Images are under the licences above.
