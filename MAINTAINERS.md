# Maintainers

## Publishing merged cat memes

Merging a pull request doesn't publish its memes: the images wait in `submissions/` until a maintainer adds them. You need an up-to-date copy of `main` that also has the full image collection in `archive/cats_from_memes/`.

```sh
npm run add               # numbers the new images, moves them into the collection, updates cats.json
git commit -am "Add new cat memes"
git push
```

Then deploy (below). Copy the images before restarting the server, so the API never lists cats the VPS doesn't have yet.

Before merging, look at every submitted image yourself. The automatic check only confirms each file is a real image under 5 MB, not that it's a cat meme or safe for work.

## Deploying to the VPS

The server is one Go binary. It needs the built page (`dist/`), the images (`archive/cats_from_memes/`) and a `.env` (see `.env.example`). `cats.json` is built into the binary, so rebuild it after adding memes.

One-time setup on the VPS: create a `catmemes` user and `/srv/catmemes`, put `.env` there, and install `deploy/catmemes.service` (instructions at the top of that file). Put a reverse proxy (Caddy or nginx) in front for HTTPS, then the CDN in front of that, and set `CLIENT_IP_HEADER` to the header that carries the real client IP.

Each deploy, from a machine with the full image collection (`vps` is your SSH host):

```sh
npm run build
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o catmemes .
rsync -a --delete dist/ vps:/srv/catmemes/dist/
rsync -a archive/cats_from_memes/ vps:/srv/catmemes/archive/cats_from_memes/
rsync -a catmemes vps:/srv/catmemes/catmemes
ssh vps sudo systemctl restart catmemes
```

CI checks every push and pull request (Go tests, the submission check and both builds) but doesn't deploy.
