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

**Behind Cloudflare** (proxied, orange cloud): Traefik gets the certificate with Let's Encrypt's DNS challenge, adding a TXT record through the Cloudflare API, so it works with the proxy on. Put a token with Zone > DNS > Edit for the domain in `.env` as `CF_DNS_API_TOKEN`, and use SSL mode "Full (strict)". Image responses are marked cacheable forever, so Cloudflare serves repeat requests and only misses reach the VPS. Nothing else on the host may hold ports 80 and 443: a k3s install, for example, puts its own Traefik there.

There is no CI. Before merging, run `go vet ./...`, `go test ./...` and `go run ./cmd/cats check` for new submissions.
