# cats

Cat memes as an API, plus a page to browse them. One Go binary, standard library only, no database.

## Run

```sh
go run .            # serves archive/cats_from_memes on http://localhost:8080
```

Settings come from environment variables: `CATS_DIR` (image folder), `PORT` (default 8080), and `BASE_URL` (optional; sets the host used in JSON `url` fields, otherwise taken from the request).

## API

| Request | Returns | Cache-Control |
|---|---|---|
| `GET /cats/random` | 302 redirect to a random `/cats/{id}` | `no-store` |
| `GET /cats/{id}` | the image bytes | `public, max-age=31536000, immutable` |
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
docker build -t cats .          # bakes the images into the container
docker run -p 8080:8080 cats
```

Put a CDN (e.g. Cloudflare) in front of it. Images are marked immutable, so after the first request they're served from the CDN cache and don't reach the server. Only `random` and `/healthz` reach the server every time.

## Tests

```sh
go test ./...                              # unit tests on testdata/cats
sh scripts/smoke.sh http://localhost:8080  # end-to-end tests against a running server
```

CI runs the end-to-end tests against both `go run` and the Docker image.
