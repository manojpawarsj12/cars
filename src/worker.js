// Cat memes API as a Cloudflare Worker. Stateless: the image list is the
// bundled cats.json, images live on the CDN at IMAGE_BASE_URL, and the page (built
// by Vite) is served by Workers static assets before this code runs.
import cats from "../cats.json" with { type: "json" };

const IMMUTABLE = "public, max-age=31536000, immutable";
// Public, read-only API: any site may call it. nosniff stops browsers guessing other content types.
const CORS = { "access-control-allow-origin": "*", "x-content-type-options": "nosniff" };

const json = (data, cacheControl) =>
  new Response(JSON.stringify(data), {
    headers: { ...CORS, "content-type": "application/json", "cache-control": cacheControl },
  });
const redirect = (location, status, cacheControl) =>
  new Response(null, { status, headers: { ...CORS, location, "cache-control": cacheControl } });
const notFound = () => new Response("cat not found", { status: 404, headers: CORS });

const randomCat = () => cats[Math.floor(Math.random() * cats.length)];
const catByID = (s) => (/^\d+$/.test(s) && +s >= 1 && +s <= cats.length ? cats[s - 1] : null);

export default {
  async fetch(request, env) {
    if (request.method !== "GET" && request.method !== "HEAD") {
      return new Response("method not allowed", { status: 405, headers: { ...CORS, allow: "GET, HEAD" } });
    }
    const base = env.IMAGE_BASE_URL.replace(/\/$/, "");
    const imageURL = (c) => `${base}/${encodeURIComponent(c.file)}`;
    const toJSON = (c) => ({ id: c.id, type: c.type, size: c.size, url: imageURL(c) });

    const url = new URL(request.url);
    const path = url.pathname;

    if (path === "/healthz") return new Response("ok", { headers: { "cache-control": "no-store" } });

    // Per-IP rate limit (wrangler.toml [[ratelimits]]). Counted per Cloudflare location, so it
    // stops one client hammering the API; it can't save Worker requests, which are already counted.
    const ip = request.headers.get("cf-connecting-ip");
    // One IPv6 user owns a whole /64 (the first 4 groups), so count those together.
    const key = ip?.includes(":") ? ip.split(":").slice(0, 4).join(":") : ip;
    if (key && !(await env.LIMITER.limit({ key })).success) {
      return new Response("too many requests, slow down", {
        status: 429,
        headers: { ...CORS, "retry-after": "60", "cache-control": "no-store" },
      });
    }

    // A page of cats: /api/cats?page=1&limit=24 (limit 1..100).
    if (path === "/api/cats") {
      const page = Math.max(parseInt(url.searchParams.get("page")) || 1, 1);
      let limit = parseInt(url.searchParams.get("limit")) || 24;
      if (limit < 1 || limit > 100) limit = 24;
      const start = (page - 1) * limit;
      return json(
        { total: cats.length, page, limit, cats: cats.slice(start, start + limit).map(toJSON) },
        // Pages only change when memes are added, so a cached copy is fine for an hour,
        // and can be shown instantly for a week while a fresh one loads in the background.
        "public, max-age=3600, stale-while-revalidate=604800",
      );
    }
    if (path === "/api/cats/random") return json(toJSON(randomCat()), "no-store");
    if (path === "/cats/random") return redirect(imageURL(randomCat()), 302, "no-store");

    const api = path.match(/^\/api\/cats\/([^/]+)$/);
    if (api) {
      const c = catByID(api[1]);
      // A cat's ID and data never change.
      return c ? json(toJSON(c), IMMUTABLE) : notFound();
    }
    // An image never changes, so its redirect to the CDN is cached forever.
    const img = path.match(/^\/cats\/([^/]+)$/);
    if (img) {
      const c = catByID(img[1]);
      return c ? redirect(imageURL(c), 301, IMMUTABLE) : notFound();
    }
    return notFound();
  },
};
