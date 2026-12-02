import { test } from "node:test";
import assert from "node:assert/strict";
import worker from "../src/worker.js";
import cats from "../cats.json" with { type: "json" };

const env = { IMAGE_BASE_URL: "https://cdn.example/" };
const get = (path, method = "GET") => worker.fetch(new Request("https://api.example" + path, { method }), env);

test("cats.json has sequential ids and image types", () => {
  assert.ok(cats.length > 0);
  cats.forEach((c, i) => {
    assert.equal(c.id, i + 1);
    assert.match(c.type, /^image\//);
    assert.ok(c.file);
  });
});

test("list pages through the cats", async () => {
  const res = await get("/api/cats?page=2&limit=3");
  const body = await res.json();
  assert.equal(body.total, cats.length);
  assert.deepEqual(body.cats.map((c) => c.id), [4, 5, 6]);
  assert.equal(body.cats[0].url, `https://cdn.example/${cats[3].file}`);
  assert.equal(res.headers.get("access-control-allow-origin"), "*");
  assert.equal((await (await get("/api/cats?limit=999")).json()).limit, 24);
});

test("image redirects permanently to the CDN", async () => {
  const res = await get("/cats/1");
  assert.equal(res.status, 301);
  assert.equal(res.headers.get("location"), `https://cdn.example/${cats[0].file}`);
  assert.match(res.headers.get("cache-control"), /immutable/);
  assert.match((await get("/api/cats/1")).headers.get("cache-control"), /immutable/);
});

test("random endpoints are never cached", async () => {
  const res = await get("/cats/random");
  assert.equal(res.status, 302);
  assert.ok(res.headers.get("location").startsWith("https://cdn.example/"));
  assert.equal(res.headers.get("cache-control"), "no-store");
  const cat = await (await get("/api/cats/random")).json();
  assert.ok(cat.id >= 1 && cat.id <= cats.length);
});

test("bad ids and unknown paths are 404", async () => {
  for (const p of ["/cats/0", `/cats/${cats.length + 1}`, "/cats/abc", "/cats/1e1", "/api/cats/-1", "/nope"]) {
    assert.equal((await get(p)).status, 404, p);
  }
  assert.equal((await get("/api/cats", "POST")).status, 405);
});
