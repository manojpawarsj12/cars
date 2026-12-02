# Cat Memes API

A free, open collection of cat memes. Browse them on the website, or use them in your own apps through a simple API. No sign-up or API key needed.

**Try it now: [catmemes.manojpawarsj-mp11.workers.dev](https://catmemes.manojpawarsj-mp11.workers.dev/)**, or get a [random cat meme](https://catmemes.manojpawarsj-mp11.workers.dev/cats/random).

## Using the API

| Request | What you get |
|---|---|
| `GET /cats/random` | A random cat meme image |
| `GET /cats/{id}` | A specific cat meme image, e.g. `/cats/42` |
| `GET /api/cats/random` | A random cat meme as JSON |
| `GET /api/cats/{id}` | A specific cat meme as JSON |
| `GET /api/cats?page=1&limit=24` | A page of cat memes as JSON (`limit` up to 100) |

Each cat meme in JSON looks like this:

```json
{ "id": 42, "type": "image/jpeg", "size": 22406, "url": "https://…/42.jpg" }
```

### Show an image directly

Image links work anywhere an image does:

```html
<img src="https://catmemes.manojpawarsj-mp11.workers.dev/cats/random" alt="A random cat meme">
```

### Fetch from code

```js
const res = await fetch("https://catmemes.manojpawarsj-mp11.workers.dev/api/cats/random");
const cat = await res.json();
console.log(cat.url);
```

```sh
curl https://catmemes.manojpawarsj-mp11.workers.dev/api/cats/random
curl -L -o cat.jpg https://catmemes.manojpawarsj-mp11.workers.dev/cats/random
```

The website has more examples in Python, Node.js, Go and Rust.

### Good to know

- The API can be used from any website (CORS is open).
- A cat meme's ID and image never change, so it's safe to save links to them.
- `random` gives a different cat on every request.
- Loading lots of images? Use the `url` field from the JSON. It points straight at the image CDN, which is faster and has no request limits. `/cats/{id}` and `/cats/random` are shortcuts that redirect there.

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

Any file name is fine. Each meme gets a number when it's added. An automatic check runs on your pull request and lists any file that isn't a valid image or is too big. A maintainer then reviews the memes themselves and merges.

### For maintainers: publishing merged memes

After merging, from an up-to-date copy of `main` that also has the full image collection:

```sh
npm run add               # numbers the new images, moves them into the collection, updates the list
git commit -am "Add new cat memes" && git push
npm run deploy:images     # uploads the images (stops if your collection doesn't match the committed list)
npm run deploy            # publishes the updated API
```

## Running it yourself

You need Node.js 22.12 or newer.

```sh
npm install
cp .env.example .env      # adjust settings if needed
npm run dev               # http://localhost:5173, the page and the API together
npm test
npm run preview           # production build, served locally
npm run deploy            # build and publish to Cloudflare
```

## License

See [LICENSE](LICENSE).
