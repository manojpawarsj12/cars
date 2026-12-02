# cats

Cat memes as an API, plus a page to browse them. One Go binary, standard library only, no database.

## Run

```sh
cp .env.example .env   # then edit; real environment variables override .env
go run .               # http://localhost:8080
```

| Variable | Default | Meaning |
|---|---|---|
| `IMAGE_BASE_URL` | empty | CDN that hosts the images (e.g. `https://catmemes-cdn.pages.dev`). When set, the image list comes from the built-in `cats.json`, image URLs point at the CDN, and nothing is read from disk. |
| `CATS_DIR` | `archive/cats_from_memes` | Image folder, used when `IMAGE_BASE_URL` is empty. |
| `PORT` | `8080` | Port to listen on. |
| `BASE_URL` | from the request | Public address used in JSON `url` fields when not using a CDN. |

### Updating the images

Images are named `1.jpg`, `2.png`, … and the number is the cat's ID. After adding images:

```sh
go run . manifest                                                           # rebuild cats.json
npx wrangler pages deploy archive/cats_from_memes --project-name catmemes-cdn  # upload to the CDN
```

Then commit `cats.json`. The `_headers` file in the image folder tells the CDN to cache images forever.

## API

| Request | Returns | Cache-Control |
|---|---|---|
| `GET /cats/random` | 302 redirect to a random image | `no-store` |
| `GET /cats/{id}` | 301 redirect to the image on the CDN, or the image bytes when serving from disk | `public, max-age=31536000, immutable` |
| `GET /api/cats/random` | `{id, type, size, url}` | `no-store` |
| `GET /api/cats/{id}` | `{id, type, size, url}` | 1 day |
| `GET /api/cats?page=1&limit=24` | `{total, page, limit, cats: [...]}` (limit ≤ 100) | 5 min |
| `GET /healthz` | `ok` | `no-store` |

To show an image directly, use it as an `<img>` source:

```html
<img src="https://your-host/cats/random">
```

```js
const cat = await (await fetch("https://your-host/api/cats/random")).json();
```

The home page has the same examples in curl, Python, Node.js, Go and Rust, and a Run button for the fetch one.

IDs are numbered 1..N in file-name order, so they stay the same as long as the folder's contents don't change. Adding images in the middle of the order changes the IDs after them. Add new ones with higher numbers.

## Deploy

```sh
docker build -t cats .        # no images inside; they're served from IMAGE_BASE_URL
docker run -p 8080:8080 cats
```

On Render: create a Docker web service from this repo. `IMAGE_BASE_URL` is set in the Dockerfile and can be overridden in Render's environment settings.

## Tests

```sh
go test ./...                              # unit tests on testdata/cats
sh scripts/smoke.sh http://localhost:8080  # end-to-end tests against a running server
```

CI runs the end-to-end tests against `go run` and the Docker image (both using the CDN), and against `go run` serving images from disk.
