// Cat memes API as a Cloudflare Worker. Stateless: the image list is the
// bundled cats.json, images live on the CDN at IMAGE_BASE_URL, and the page (built
// by Vite) is served by Workers static assets before this code runs. Requests that
// match no static file land here: API routes answer JSON, anything else gets 404.html.
import cats from "../cats.json" with { type: "json" };

const IMMUTABLE = "public, max-age=31536000, immutable";
// Public, read-only API: any site may call it. nosniff stops browsers guessing other content types.
const CORS = { "access-control-allow-origin": "*", "x-content-type-options": "nosniff" };

const json = (data, cacheControl, status = 200, headers = {}) =>
  new Response(JSON.stringify(data), {
    status,
    headers: { ...CORS, "content-type": "application/json", "cache-control": cacheControl, ...headers },
  });
// Every API error is JSON: { "error": "<what went wrong>" }, never cached.
const apiError = (status, message, headers) => json({ error: message }, "no-store", status, headers);
const redirect = (location, status, cacheControl) =>
  new Response(null, { status, headers: { ...CORS, location, "cache-control": cacheControl } });

// An HTML error page from the built site (404.html or 500.html), with the right status.
async function errorPage(env, request, status) {
  try {
    // "/404", not "/404.html": static assets redirect .html URLs to the bare path.
    const page = await env.ASSETS.fetch(new URL(`/${status}`, request.url));
    if (page.ok) {
      return new Response(page.body, {
        status,
        headers: { "content-type": "text/html; charset=utf-8", "cache-control": "no-store" },
      });
    }
  } catch {} // fall through to plain text if the page itself can't be loaded
  return new Response(status === 404 ? "Page not found" : "Something went wrong", {
    status,
    headers: { "content-type": "text/plain; charset=utf-8", "cache-control": "no-store" },
  });
}

const randomCat = () => cats[Math.floor(Math.random() * cats.length)];

// Parses a cat id. Returns the cat, or a 400/404 error response.
function findCat(raw) {
  if (!/^\d{1,9}$/.test(raw)) return apiError(400, "id must be a positive whole number, e.g. /cats/42");
  const id = Number(raw);
  if (id < 1 || id > cats.length) return apiError(404, `no cat with id ${id}; ids run from 1 to ${cats.length}`);
  return cats[id - 1];
}

// Parses an optional whole-number query parameter. Returns the number, or a 400 error response.
function wholeNumber(url, name, fallback, min, max) {
  const raw = url.searchParams.get(name);
  if (raw === null) return fallback;
  const n = /^\d{1,9}$/.test(raw) ? Number(raw) : NaN;
  if (!(n >= min && n <= max)) return apiError(400, `${name} must be a whole number from ${min} to ${max}`);
  return n;
}

async function handle(request, env, url) {
  const path = url.pathname;
  const isApi = path.startsWith("/api/") || path.startsWith("/cats/");

  if (request.method !== "GET" && request.method !== "HEAD") {
    return apiError(405, "only GET and HEAD are supported", { allow: "GET, HEAD" });
  }
  if (path === "/healthz") return new Response("ok", { headers: { "cache-control": "no-store" } });
  if (!isApi) return errorPage(env, request, 404);

  // Per-IP rate limit (wrangler.toml [[ratelimits]]). Counted per Cloudflare location, so it
  // stops one client hammering the API; it can't save Worker requests, which are already counted.
  const ip = request.headers.get("cf-connecting-ip");
  // One IPv6 user owns a whole /64 (the first 4 groups), so count those together.
  const key = ip?.includes(":") ? ip.split(":").slice(0, 4).join(":") : ip;
  if (key && !(await env.LIMITER.limit({ key })).success) {
    return apiError(429, "too many requests: the limit is 100 a minute, try again shortly", { "retry-after": "60" });
  }

  const base = env.IMAGE_BASE_URL.replace(/\/$/, "");
  const imageURL = (c) => `${base}/${encodeURIComponent(c.file)}`;
  const toJSON = (c) => ({ id: c.id, type: c.type, size: c.size, url: imageURL(c) });

  // A page of cats: /api/cats?page=1&limit=24 (limit 1..100).
  if (path === "/api/cats") {
    const page = wholeNumber(url, "page", 1, 1, 1e9);
    if (page instanceof Response) return page;
    const limit = wholeNumber(url, "limit", 24, 1, 100);
    if (limit instanceof Response) return limit;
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
    const c = findCat(api[1]);
    // A cat's ID and data never change.
    return c instanceof Response ? c : json(toJSON(c), IMMUTABLE);
  }
  // An image never changes, so its redirect to the CDN is cached forever.
  const img = path.match(/^\/cats\/([^/]+)$/);
  if (img) {
    const c = findCat(img[1]);
    return c instanceof Response ? c : redirect(imageURL(c), 301, IMMUTABLE);
  }
  return apiError(404, "unknown endpoint; see the endpoint list at /");
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    try {
      return await handle(request, env, url);
    } catch (err) {
      // Log the details for `wrangler tail`; never send them to the client.
      console.error("unhandled error", request.method, url.pathname, err);
      const isApi = url.pathname.startsWith("/api/") || url.pathname.startsWith("/cats/");
      return isApi ? apiError(500, "internal server error") : errorPage(env, request, 500);
    }
  },
};
