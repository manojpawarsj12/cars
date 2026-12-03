# Maintainers

## Publishing merged cat memes

Merging a pull request doesn't publish its memes: the images wait in `submissions/` until a maintainer adds them. You need an up-to-date copy of `main` that also has the full image collection in `archive/cats_from_memes/`.

```sh
npm run add               # numbers the new images, moves them into the collection, updates cats.json
git commit -am "Add new cat memes"
npm run deploy:images     # uploads the images (stops if your collection doesn't match the committed cats.json)
git push                  # CI checks and deploys the updated API
```

Upload the images before pushing, so the API never lists cats the CDN doesn't have yet.

Before merging, look at every submitted image yourself. The automatic check only confirms each file is a real image under 5 MB, not that it's a cat meme or safe for work.

## Deploying

Every push to `main` is checked and deployed to Cloudflare Workers by CI (`.github/workflows/ci.yml`). Pull requests are checked but never deployed.

CI needs two repository secrets (GitHub → Settings → Secrets and variables → Actions):

| Secret | Where to get it |
|---|---|
| `CLOUDFLARE_API_TOKEN` | Cloudflare dashboard → My Profile → API Tokens → Create Token, using the **Edit Cloudflare Workers** template |
| `CLOUDFLARE_ACCOUNT_ID` | `npx wrangler whoami`, or the Cloudflare dashboard sidebar |

Images are not deployed by CI, because the full collection isn't in git. Use `npm run deploy:images` from a machine that has it.
