# Maintainers

## Publishing merged cat memes

Merging a pull request doesn't publish its memes: the images wait in `submissions/` until a maintainer adds them. You need an up-to-date copy of `main` that also has the full image collection in `assets/`.

```sh
go run ./cmd/cats add     # numbers the new images, moves them into the collection, updates cats.json
git commit -am "Add new cat memes"
git push
```

Then deploy (below). Copy the images before restarting the server, so the API never lists cats the VPS doesn't have yet.

Before merging, look at every submitted image yourself. The automatic check only confirms each file is a real image under 5 MB, not that it's a cat meme or safe for work.

## Deploying to the VPS

The VPS runs `docker-compose.yml`: Traefik takes the HTTPS traffic for cats.undefinedvoid.art, gets its certificate from Let's Encrypt, and spreads requests across 3 copies of the server, skipping any whose `/healthz` fails. The server image holds the binary and `web/`; the images are mounted from `./assets`, and each copy logs to its own file in the `logs` volume.

One-time setup on the VPS:

1. Install Docker with the compose plugin.
2. Point the DNS for `cats.undefinedvoid.art` at the VPS, and open ports 80 and 443.
3. Clone this repository to the VPS (e.g. `/srv/catmemes`).

Each deploy:

```sh
rsync -a assets/ vps:/srv/catmemes/assets/      # from a machine with the full image collection
ssh vps 'cd /srv/catmemes && git pull && docker compose up -d --build'
```

Copy the images before rebuilding, so the API never lists cats the VPS doesn't have yet. Change the number of copies with `replicas` in `docker-compose.yml`.

Logs: the image has no shell, so read the `logs` volume from a throwaway container: `docker run --rm -v catmemes_logs:/logs alpine sh -c 'cat /logs/*.log'` (the volume name is the project folder's name plus `_logs`).

**Behind a CDN** (e.g. Cloudflare proxying the domain): Let's Encrypt checks the domain over plain HTTP on port 80, so the CDN must pass `/.well-known/acme-challenge/` through without redirecting it to HTTPS. On Cloudflare, use SSL mode "Full (strict)" and turn off "Always Use HTTPS" until the first certificate is issued. Image responses are marked cacheable forever, so the CDN serves repeat requests and only misses reach the VPS.

CI checks every push and pull request (Go tests, the submission check and the build) but doesn't deploy.
