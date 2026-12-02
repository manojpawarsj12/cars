// Builds the static site into dist/: copies web/ and fills in %SITE_URL%
// (the site's public address, from the SITE_URL environment variable or .env).
import { cpSync, readFileSync, rmSync, writeFileSync } from "node:fs";

let site;
try {
  site = new URL(process.env.SITE_URL);
  if (!["https:", "http:"].includes(site.protocol)) throw new Error();
} catch {
  console.error("SITE_URL must be the site's public address, e.g. https://catmemes.example.workers.dev (see .env.example)");
  process.exit(1);
}
const url = site.href.replace(/\/$/, "");

rmSync("dist", { recursive: true, force: true });
cpSync("web", "dist", { recursive: true });
for (const file of ["index.html", "robots.txt", "sitemap.xml"]) {
  const path = `dist/${file}`;
  writeFileSync(path, readFileSync(path, "utf8").replaceAll("%SITE_URL%", url));
}
console.log(`built dist/ for ${url}`);
