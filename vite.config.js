import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { cloudflare } from "@cloudflare/vite-plugin";
import tailwindcss from "@tailwindcss/vite";
import { defineConfig, loadEnv } from "vite";

export default defineConfig(({ mode }) => {
  // SITE_URL: the site's public address, from the environment or .env.
  const { SITE_URL } = loadEnv(mode, process.cwd(), "SITE_");
  let site;
  try {
    site = new URL(SITE_URL);
    if (!["https:", "http:"].includes(site.protocol)) throw new Error();
  } catch {
    throw new Error("SITE_URL must be the site's public address, e.g. https://catmemes.example.workers.dev (see .env.example)");
  }
  const siteURL = site.href.replace(/\/$/, "");

  // Fills %SITE_URL% into index.html, and into robots.txt, sitemap.xml and _headers after the build.
  const siteUrlPlugin = {
    name: "site-url",
    transformIndexHtml: { order: "pre", handler: (html) => html.replaceAll("%SITE_URL%", siteURL) },
    writeBundle(options) {
      if (this.environment.name !== "client") return;
      for (const file of ["robots.txt", "sitemap.xml", "_headers"]) {
        const path = join(options.dir, file);
        writeFileSync(path, readFileSync(path, "utf8").replaceAll("%SITE_URL%", siteURL));
      }
    },
  };

  return {
    define: { "import.meta.env.SITE_URL": JSON.stringify(siteURL) },
    // The error pages are built too; the Worker serves them for unknown URLs and crashes.
    environments: { client: { build: { rollupOptions: { input: ["index.html", "404.html", "500.html"] } } } },
    plugins: [tailwindcss(), cloudflare(), siteUrlPlugin],
  };
});
