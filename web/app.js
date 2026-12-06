// Page script: random cat, code examples, infinite-scroll grid. No build step.
import hljs from "./vendor/highlight/core.min.js";
import bash from "./vendor/highlight/languages/bash.min.js";
import go from "./vendor/highlight/languages/go.min.js";
import javascript from "./vendor/highlight/languages/javascript.min.js";
import python from "./vendor/highlight/languages/python.min.js";
import rust from "./vendor/highlight/languages/rust.min.js";
import xml from "./vendor/highlight/languages/xml.min.js";

for (const [name, lang] of Object.entries({ bash, go, javascript, python, rust, xml })) hljs.registerLanguage(name, lang);

const BASE = location.origin;
// This server's copy of an image: it has them all and can resize.
const local = (url) => `/images/${new URL(url, location.href).pathname.split("/").pop()}`;
const sized = (url, width) => `${local(url)}?width=${width}`;
// Swap a failed CDN image for this server's copy; false if already local.
const fallBack = (img) => {
  if (new URL(img.src).origin === location.origin) return false;
  img.src = local(img.src);
  return true;
};
const decodeOrFallBack = async (img) => {
  try {
    await img.decode();
  } catch (err) {
    if (!fallBack(img)) throw err;
    await img.decode();
  }
};

// Resolves once painted and at least 1s after start, so buttons can't be spammed.
const shown = (start) => Promise.all([
  new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))),
  new Promise((r) => setTimeout(r, 1000 - (Date.now() - start))),
]);
const outputImg = Object.assign(new Image(), { alt: "The cat returned by the request", className: "block w-full rounded-lg" });
const viewerImg = Object.assign(new Image(), { className: "mx-auto block max-h-[85dvh] max-w-[95vw] rounded-lg" });
document.getElementById("output-img-slot").append(outputImg);
document.getElementById("viewer-slot").append(viewerImg);
const randomImg = Object.assign(new Image(), {
  alt: "A random cat meme",
  className: "block h-[clamp(200px,45vh,440px)] w-full rounded-lg bg-bg object-contain transition-opacity motion-reduce:transition-none",
});
document.getElementById("random-slot").append(randomImg);

// ---- Code examples
const examples = {
  "fetch": `// Get a random cat as JSON, then show the image
const res = await fetch("${BASE}/api/cats/random");
const cat = await res.json();
console.log(cat); // { id, type, size, url }

const img = document.createElement("img");
img.src = cat.url;
document.body.append(img);`,

  "HTML": `<!-- Images can be used directly. A new cat on every page load: -->
<img src="${BASE}/cats/random" alt="Random cat meme">

<!-- Or a specific one: -->
<img src="${BASE}/cats/42" alt="Cat meme #42">

<!-- Resized: give width, height or both (1 to 4000 pixels) -->
<img src="${BASE}/cats/42?width=300" alt="Cat meme #42, 300 pixels wide">`,

  "curl": `# JSON for a random cat
curl ${BASE}/api/cats/random

# Download a random image (-L follows the redirect)
curl -L -o cat.jpg ${BASE}/cats/random

# The same, resized to 300 pixels wide
curl -L -o thumb.jpg "${BASE}/cats/random?width=300"

# A page of cats
curl "${BASE}/api/cats?page=2&limit=10"`,

  "Python": `import requests

cat = requests.get("${BASE}/api/cats/random").json()
print(cat)  # {'id': ..., 'type': ..., 'size': ..., 'url': ...}

ext = cat["type"].split("/")[1]
with open(f"cat_{cat['id']}.{ext}", "wb") as f:
    f.write(requests.get(cat["url"]).content)`,

  "Node.js": `// Node 18+ has fetch built in. Save as cat.mjs and run: node cat.mjs
import { writeFile } from "node:fs/promises";

const cat = await (await fetch("${BASE}/api/cats/random")).json();
console.log(cat);

const bytes = Buffer.from(await (await fetch(cat.url)).arrayBuffer());
await writeFile(\`cat_\${cat.id}.\${cat.type.split("/")[1]}\`, bytes);`,

  "Go": `package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
)

func main() {
	res, err := http.Get("${BASE}/api/cats/random")
	if err != nil {
		panic(err)
	}
	defer res.Body.Close()

	var cat struct {
		ID   int    \`json:"id"\`
		Type string \`json:"type"\`
		URL  string \`json:"url"\`
	}
	json.NewDecoder(res.Body).Decode(&cat)
	fmt.Printf("%+v\\n", cat)

	img, err := http.Get(cat.URL)
	if err != nil {
		panic(err)
	}
	defer img.Body.Close()
	f, _ := os.Create(fmt.Sprintf("cat_%d", cat.ID))
	defer f.Close()
	io.Copy(f, img.Body)
}`,

  "Rust": `// Cargo.toml: reqwest = { version = "0.12", features = ["blocking", "json"] }
//             serde_json = "1"
fn main() -> Result<(), Box<dyn std::error::Error>> {
    let cat: serde_json::Value =
        reqwest::blocking::get("${BASE}/api/cats/random")?.json()?;
    println!("{cat}");

    let url = cat["url"].as_str().unwrap();
    let bytes = reqwest::blocking::get(url)?.bytes()?;
    std::fs::write(format!("cat_{}", cat["id"]), bytes)?;
    Ok(())
}`,
};

const tabs = document.getElementById("tabs");
const code = document.getElementById("code");
const runBtn = document.getElementById("run-btn");
let current = "fetch";
const LANGUAGES = { fetch: "javascript", HTML: "xml", curl: "bash", Python: "python", "Node.js": "javascript", Go: "go", Rust: "rust" };

function selectTab(name) {
  current = name;
  code.className = `language-${LANGUAGES[name]}`;
  code.textContent = examples[name];
  delete code.dataset.highlighted;
  hljs.highlightElement(code);
  runBtn.hidden = name !== "fetch" && name !== "HTML";
  for (const b of tabs.children) b.setAttribute("aria-selected", b.textContent === name);
}
for (const name of Object.keys(examples)) {
  const b = document.createElement("button");
  b.textContent = name;
  b.setAttribute("role", "tab");
  b.className = "shrink-0 rounded-t-lg border border-b-0 border-line bg-surface px-3 py-1.5 text-sm aria-selected:border-code aria-selected:bg-code aria-selected:text-code-ink pointer-coarse:min-h-10 pointer-coarse:px-3.5";
  b.onclick = () => selectTab(name);
  tabs.append(b);
}
selectTab("fetch");

document.getElementById("copy-btn").onclick = async (e) => {
  try {
    await navigator.clipboard.writeText(examples[current]);
    e.target.textContent = "Copied";
  } catch {
    e.target.textContent = "Copy failed";
  }
  setTimeout(() => (e.target.textContent = "Copy"), 1200);
};

// "Run" sends the example's request and shows the result.
runBtn.onclick = async () => {
  const out = document.getElementById("output");
  const json = document.getElementById("output-json");
  const img = outputImg;
  const start = Date.now();
  out.hidden = false;
  runBtn.disabled = true;
  img.hidden = true;
  json.textContent = "Loading…";
  try {
    if (current === "HTML") {
      img.src = `${BASE}/cats/random?t=${Date.now()}`;
      json.textContent = `<img src="${BASE}/cats/random">`;
    } else {
      const res = await fetch(`${BASE}/api/cats/random`);
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const cat = await res.json();
      json.textContent = JSON.stringify(cat, null, 2);
      img.src = cat.url;
    }
    try {
      await decodeOrFallBack(img);
      img.hidden = false;
    } catch {
      json.textContent += "\n\nThe image couldn't be loaded.";
    }
  } catch (err) {
    json.textContent = "Request failed: " + err.message;
  } finally {
    await shown(start);
    runBtn.disabled = false;
  }
};

// ---- Random cat
const randomBtn = document.getElementById("random-btn");
const randomCard = document.getElementById("random-card");
async function showRandom() {
  const link = document.getElementById("random-link");
  const start = Date.now();
  randomBtn.disabled = true;
  randomBtn.textContent = "Loading…";
  randomCard.setAttribute("aria-busy", "true");
  randomImg.classList.add("opacity-40");
  try {
    const res = await fetch("/api/cats/random");
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const cat = await res.json();
    randomImg.src = sized(cat.url, 900);
    await randomImg.decode();
    link.href = cat.url;
    link.textContent = `/cats/${cat.id}`;
  } catch {
    link.removeAttribute("href");
    link.textContent = "Couldn't load a cat. Try again.";
  } finally {
    randomCard.removeAttribute("aria-busy");
    randomImg.classList.remove("opacity-40");
    await shown(start);
    randomBtn.disabled = false;
    randomBtn.textContent = "Another cat";
  }
}
randomBtn.onclick = showRandom;
showRandom();

// ---- Grid with infinite scroll
const grid = document.getElementById("grid");
const status = document.getElementById("status");
const viewer = document.getElementById("viewer");
const PAGE_SIZE = 100;
let page = 0, total = Infinity, loading = false;
const settled = (img) =>
  img.complete ? Promise.resolve() : new Promise((r) => (img.addEventListener("load", r), img.addEventListener("error", r)));

async function loadMore() {
  if (loading || page * PAGE_SIZE >= total) return;
  loading = true;
  try {
    const res = await fetch(`/api/cats?page=${page + 1}&limit=${PAGE_SIZE}`);
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const data = await res.json();
    page++;
    total = data.total;
    document.getElementById("total").textContent = data.total.toLocaleString();
    const imgs = [];
    for (const cat of data.cats) {
      const b = document.createElement("button");
      b.setAttribute("aria-label", `Open cat #${cat.id}`);
      b.className = "aspect-square overflow-hidden rounded-lg bg-surface";
      const img = document.createElement("img");
      img.className = "block size-full object-cover";
      img.src = sized(cat.url, 400);
      img.loading = "lazy";
      img.alt = `Cat meme #${cat.id}`;
      img.onerror = () => {
        b.disabled = true;
        b.className += " grid place-items-center p-2 text-center text-xs text-muted";
        b.replaceChildren(`#${cat.id} unavailable`);
      };
      imgs.push(img);
      b.append(img);
      b.onclick = () => {
        viewerImg.src = cat.url;
        viewerImg.alt = img.alt;
        document.getElementById("viewer-caption").textContent = `#${cat.id} · ${cat.url}`;
        viewer.showModal();
      };
      grid.append(b);
    }
    status.textContent = page * PAGE_SIZE >= total ? `That's all ${total.toLocaleString()} cats.` : "";
    // Wait for these images (at most 10s) before loading the next page.
    await Promise.race([Promise.all(imgs.map(settled)), new Promise((r) => setTimeout(r, 10_000))]);
  } catch {
    status.textContent = "Couldn't load cats. Reload the page to try again.";
  } finally {
    loading = false;
  }
  // Re-observe so a still-visible sentinel loads the next page.
  if (!status.textContent) (observer.unobserve(sentinel), observer.observe(sentinel));
}
viewerImg.onerror = () => fallBack(viewerImg) || (document.getElementById("viewer-caption").textContent = "This image couldn't be loaded.");
viewer.onclick = () => viewer.close();
const sentinel = document.getElementById("sentinel");
const observer = new IntersectionObserver((e) => e[0].isIntersecting && loadMore(), { rootMargin: "800px" });
observer.observe(sentinel);
