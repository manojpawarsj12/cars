# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Developers first: people building apps, bots, tutorials, side projects or tests who need cat images or cat memes from an API with no sign-up. They land on the site to see what the API returns, copy a working request and leave. People who just want to browse or grab a cat picture are a secondary audience; the browsable collection is the live demo of the API.

## Product Purpose

Cat Images & Memes API (live at https://cats.undefinedvoid.art) serves cat photos and cat memes as JSON and as image links that work directly in an `<img>` tag. Success is a developer getting a working request in under a minute and coming back because the links stay stable.

## Positioning

- No key, free, open source (MIT): no account, no paid tier, anyone can self-host it.
- Memes, not just photos: 2,337 cat memes alongside the photos.
- Scale of breeds: 135,240 cats across 68 breeds and coat types, each breed with a short comedic description.

## Operating Context

- Developers try requests from the page, from Swagger UI at `/docs` (generated from the Go code by Huma) and from `curl`, then paste code examples (JavaScript, Python, Go, Rust, Node.js, HTML, curl) into their own projects.
- Images are linked straight from other sites; CORS is open; a cat's id and image never change.
- Per-IP limits: about 120 API requests a minute and 30 resized-image requests a minute; over that, 429 with Retry-After.

## Capabilities and Constraints

- Data: 135,240 cats; categories `memes` (2,337), `photos` (132,903), `submitted`; 68 breeds and coat-type labels with descriptions in `internal/server/breeds.go`; each cat has id, category, optional breed, MIME type (JPEG, PNG, GIF, WebP) and file size.
- Endpoints today: random cat, several random cats, cat by id, paged list, categories, breeds (list, page, random), image redirects, image files with on-the-fly resize (`?width=`, `?height=`, 1–4000 px).
- Server: Go (chi + Huma), `index.html`, `robots.txt` and `sitemap.xml` rendered as Go templates with the site URL; other files in `web/` served statically. Self-hosted with Docker Compose behind Traefik on one machine; images served by the server itself (no CDN).
- Undecided: whether the front end keeps having no build step (it has none today; not marked binding). Pico CSS may be dropped.
- Existing API URLs were not marked as binding, but current users depend on them; treat removing or changing any as a decision to raise first.
- Breed labels come from dataset folders; some are coat colours or patterns (calico, tuxedo, tabby), not breeds. The ma7555 labels were set by adoption-listing posters and are noisy.

## Brand Commitments

- Fun voice: jokey, meme-y, simple wording, as in the breed descriptions. The humour sits on top of accurate facts.
- Name: "Cat Images & Memes API".

## Evidence on Hand

- Dataset credits and licences in `README.md` (Kaggle Cats from Memes, Hugging Face cat-memes, AtharvaTaras Cat Images and Cat Breeds, CatBreedsRefined-7k, ma7555 Cat Breeds Dataset).
- Image files in `assets/` (not in git), catalog in `cats.json`.
- No usage numbers, testimonials, user counts or uptime figures exist; do not invent any.

## Product Principles

1. A working request beats a description of one: show real responses from the live API.
2. Zero friction: no key, no account, no cookie banner, nothing between a developer and the first request.
3. Stable forever: ids and links never change; new features are additions.
4. Funny, never wrong: the jokes are built on true facts, and credits and licences stay accurate.
