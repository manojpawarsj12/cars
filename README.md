# Cat Images & Memes API

A free, open collection of cat images and cat memes. Browse them on the website, or use them in your own apps through a simple API. No sign-up or API key needed.

**Try it now: [cats.undefinedvoid.art](https://cats.undefinedvoid.art/)**, or get a [random cat meme](https://cats.undefinedvoid.art/cats/random).

## Using the API

| Request | What you get |
|---|---|
| `GET /cats/random` | A random cat meme image |
| `GET /cats/{id}` | A specific cat meme image, e.g. `/cats/42` |
| `GET /api/cats/random` | A random cat meme as JSON |
| `GET /api/cats/{id}` | A specific cat meme as JSON |
| `GET /api/cats?page=1&limit=24` | A page of cat memes as JSON (`limit` up to 100) |

### Resize an image

Add `width`, `height` or both (in pixels, 1 to 4000) to `/cats/{id}` or `/cats/random`. They redirect to the resized image on this site, at `/images/{file}?width=…`.

- One of them keeps the shape: `/cats/42?width=300` is 300 pixels wide.
- Both give exactly that size, stretching if needed: `/cats/42?width=200&height=200`.
- Resized JPEGs and PNGs keep their format; WebP comes back as PNG, and an animated GIF as its first frame.

Each cat meme in JSON looks like this:

```json
{ "id": 42, "type": "image/jpeg", "size": 22406, "url": "https://…/42.jpg" }
```

### Show an image directly

Image links work anywhere an image does:

```html
<img src="https://cats.undefinedvoid.art/cats/random" alt="A random cat meme">
```

### Fetch from code

```js
const res = await fetch("https://cats.undefinedvoid.art/api/cats/random");
const cat = await res.json();
console.log(cat.url);
```

```sh
curl https://cats.undefinedvoid.art/api/cats/random
curl -L -o cat.jpg https://cats.undefinedvoid.art/cats/random
```

The website has more examples in Python, Node.js, Go and Rust.

### Good to know

- The API can be used from any website (CORS is open).
- A cat meme's ID and image never change, so it's safe to save links to them.
- `random` gives a different cat on every request.
- Loading lots of images? Use the `url` field from the JSON. It points straight at the image CDN, which is faster and has no request limits. `/cats/{id}` and `/cats/random` are shortcuts that redirect there (resized ones redirect to this site, since the CDN serves only originals). If an image doesn't load from the CDN, the website loads this site's copy instead.
- Each IP address may make about 120 API requests a minute (bursts of up to 60), and 30 resized-image requests a minute. Over that you get status 429 with a `Retry-After` header saying how many seconds to wait.
- Errors come back as JSON, like `{ "error": "no cat with id 99999; ids run from 1 to 2283" }`, with status 400 (bad id, `page`, `limit`, `width` or `height`), 404 (no such cat or endpoint), 405 (not GET) or 500.

## Add your own cat memes

New cat memes are added through pull requests.

1. **Fork** this repository on GitHub.
2. **Add your images** to the `submissions/` folder. You can do this on GitHub with **Add file → Upload files**; you don't need to clone anything.
3. **Open a pull request** with a short description, such as where the memes came from.

Your images must:

- be cat memes
- be `.jpg`, `.jpeg`, `.png`, `.gif` or `.webp`
- be 5 MB or smaller each
- be safe for work, with nothing hateful or offensive
- be something you have the right to share

Any file name is fine. Each meme gets a number when it's added. A maintainer checks that every file is a valid image within the size limit (you can run the same check yourself with `go run ./cmd/cats check`), reviews the memes themselves and merges.

## Dataset source

The initial collection of cat memes uses the [Cats from Memes dataset on Kaggle](https://www.kaggle.com/datasets/vekosek/cats-from-memes).

Famous cat memes from the [Cat Memes dataset by pielet on Hugging Face](https://huggingface.co/datasets/pielet/cat-memes), MIT License.

Cats 2338 to 3587 are cat photos from the [Cat Images Dataset by AtharvaTaras](https://github.com/AtharvaTaras/Cat-Images-Dataset) (scraped from Bing), CC BY 4.0, added as they are.

Thanks to the dataset contributors for making these collections available!

## Running it yourself

You need Go 1.26 or newer.

```sh
cp .env.example .env      # adjust settings if needed; the server reads it on start
go run ./cmd/server       # http://localhost:8080, the page and the API together
```

Every 4xx and 5xx response, and every resize request, is logged as one JSON line to `logs/server.log` (set `LOG_FILE` to change it). The file rotates at 50 MB and the last 5 are kept.

The page is plain static files in `web/`, served as they are, with no build step: edit `web/index.html` and `web/app.js` directly. Styling is [Pico CSS](https://picocss.com) plus a short `web/site.css`; Pico and highlight.js load from jsDelivr at pinned versions. The code examples use whatever address the page is opened on; the link previews and `robots.txt`/`sitemap.xml` name https://cats.undefinedvoid.art, so change those if you host it elsewhere.

The server serves the images from `assets/` at `/images/{file}`. Put a CDN in front of the site and it caches them; anything it doesn't have yet is read from those files. To serve images from a separate CDN address instead, set `IMAGE_BASE_URL`. Resized images still come from this server, and the page falls back to its copy when the CDN fails.

### Deploying with Docker

On a server with Docker, Traefik serves the site over HTTPS and spreads requests over several copies of the server. The setup expects the domain's DNS on Cloudflare: Traefik gets a Let's Encrypt certificate through the Cloudflare API, which works with Cloudflare's proxy turned on.

```sh
cp .env.example .env      # set DOMAIN and CF_DNS_API_TOKEN (a token with Zone > DNS > Edit)
docker compose up -d --build
```

### Project layout

| Path | What it is |
|---|---|
| `cmd/server/` | The web server (reads its settings from the environment) |
| `cmd/cats/` | The image tool: `check`, `add` and `manifest` |
| `internal/server/` | The API, image and page handlers |
| `internal/catalog/` | Reading, building and checking the image list |
| `internal/resize/` | Image resizing on a pool of worker goroutines |
| `catmemes.go`, `cats.json` | The image list, built into the binaries |
| `web/` | The page, as static files |
| `assets/` | The images (not in git) |
| `Dockerfile`, `docker-compose.yml` | The server image, and Traefik in front for HTTPS (via Cloudflare DNS) and load balancing |

## License

See [LICENSE](LICENSE).
