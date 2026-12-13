// Page script: random cat, code examples, infinite-scroll grid. No build step; highlight.js comes from jsDelivr, pinned.
import hljs from "https://cdn.jsdelivr.net/npm/@highlightjs/cdn-assets@11.11.1/es/core.min.js";
import bash from "https://cdn.jsdelivr.net/npm/@highlightjs/cdn-assets@11.11.1/es/languages/bash.min.js";
import go from "https://cdn.jsdelivr.net/npm/@highlightjs/cdn-assets@11.11.1/es/languages/go.min.js";
import javascript from "https://cdn.jsdelivr.net/npm/@highlightjs/cdn-assets@11.11.1/es/languages/javascript.min.js";
import python from "https://cdn.jsdelivr.net/npm/@highlightjs/cdn-assets@11.11.1/es/languages/python.min.js";
import rust from "https://cdn.jsdelivr.net/npm/@highlightjs/cdn-assets@11.11.1/es/languages/rust.min.js";
import xml from "https://cdn.jsdelivr.net/npm/@highlightjs/cdn-assets@11.11.1/es/languages/xml.min.js";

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
const outputImg = Object.assign(new Image(), { alt: "The cat returned by the request" });
const viewerImg = new Image();
document.getElementById("output-img-slot").append(outputImg);
document.getElementById("viewer-slot").append(viewerImg);
const randomImg = Object.assign(new Image(), { alt: "A random cat meme" });
document.getElementById("random-slot").append(randomImg);

// ---- Code examples
const examples = {
  "fetch": `// Get a random cat as JSON, then show the image
const res = await fetch("${BASE}/api/cats/random");
const cat = await res.json();
console.log(cat); // { id, category, type, size, url }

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
print(cat)  # {'id': ..., 'category': ..., 'type': ..., 'size': ..., 'url': ...}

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
  randomImg.classList.add("loading");
  try {
    const res = await fetch("/api/cats/random");
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const cat = await res.json();
    randomImg.src = cat.url;
    await decodeOrFallBack(randomImg);
    link.href = randomImg.src;
    link.textContent = `/cats/${cat.id}`;
  } catch {
    link.removeAttribute("href");
    link.textContent = "Couldn't load a cat. Try again.";
  } finally {
    randomCard.removeAttribute("aria-busy");
    randomImg.classList.remove("loading");
    await shown(start);
    randomBtn.disabled = false;
    randomBtn.textContent = "Another cat";
  }
}
randomBtn.onclick = showRandom;
showRandom();

// ---- Grid with infinite scroll, filtered by category
const grid = document.getElementById("grid");
const status = document.getElementById("status");
const viewer = document.getElementById("viewer");
const caption = document.getElementById("viewer-caption");
const PAGE_SIZE = 100;
let page = 0, total = Infinity, source = "/api/cats", gen = 0, loadingGen = -1;
const settled = (img) =>
  img.complete ? Promise.resolve() : new Promise((r) => (img.addEventListener("load", r), img.addEventListener("error", r)));

async function loadMore() {
  if (loadingGen === gen || page * PAGE_SIZE >= total) return;
  const g = (loadingGen = gen); // a filter change bumps gen; this call's results are then dropped
  try {
    const res = await fetch(`${source}?page=${page + 1}&limit=${PAGE_SIZE}`);
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const data = await res.json();
    if (g !== gen) return;
    page++;
    total = data.total;
    const imgs = [];
    for (const cat of data.cats) {
      const b = document.createElement("button");
      b.setAttribute("aria-label", `Open cat #${cat.id}`);
      const img = document.createElement("img");
      img.src = cat.url;
      img.loading = "lazy";
      img.alt = cat.breed ? `${breedName(cat.breed)} cat, #${cat.id}` : `Cat ${cat.category === "photos" ? "photo" : "meme"} #${cat.id}`;
      img.onerror = () => {
        if (fallBack(img)) return;
        b.disabled = true;
        b.replaceChildren(`#${cat.id} unavailable`);
      };
      imgs.push(img);
      b.append(img);
      b.cat = cat;
      b.onclick = () => openViewer(b);
      grid.append(b);
    }
    status.textContent = page * PAGE_SIZE >= total ? "That's all the cats." : "";
    // Wait for these images (at most 10s) before loading the next page.
    await Promise.race([Promise.all(imgs.map(settled)), new Promise((r) => setTimeout(r, 10_000))]);
  } catch {
    if (g === gen) status.textContent = "Couldn't load cats. Reload the page to try again.";
  } finally {
    if (loadingGen === g) loadingGen = -1;
    // Re-observe so a still-visible sentinel loads the next page.
    if (g === gen && !status.textContent) (observer.unobserve(sentinel), observer.observe(sentinel));
  }
}

// Show a different list in the grid, from the start.
function setSource(url) {
  if (url === source) return;
  source = url;
  gen++;
  page = 0;
  total = Infinity;
  grid.replaceChildren();
  status.textContent = "";
  observer.unobserve(sentinel);
  observer.observe(sentinel);
}
const filterButtons = document.querySelectorAll("#filter button");
const pressOnly = (f) => {
  for (const o of filterButtons) {
    o.setAttribute("aria-pressed", o === f);
    o.classList.toggle("outline", o !== f);
  }
};
for (const f of filterButtons) {
  f.onclick = () => {
    pressOnly(f);
    breedSelect.value = "";
    breedInfo.hidden = true;
    setSource(f.dataset.source);
  };
}

// ---- Breeds: a dropdown, always shown, that shows one breed with its description
const breedSelect = document.getElementById("breed");
const breedInfo = document.getElementById("breed-info");
const breedName = (slug) => slug.replace(/-/g, " ").replace(/^./, (c) => c.toUpperCase());
const descriptions = {};
fetch("/api/breeds")
  .then((r) => (r.ok ? r.json() : Promise.reject()))
  .then(({ breeds }) => {
    for (const b of breeds) {
      descriptions[b.name] = b.description;
      breedSelect.append(new Option(`${breedName(b.name)} (${b.count})`, b.name));
    }
    breedSelect.hidden = breeds.length === 0;
  })
  .catch(() => {}); // no breeds: the dropdown stays hidden
breedSelect.onchange = () => {
  const b = breedSelect.value;
  if (!b) return filterButtons[0].click(); // "Any breed": back to all cats
  pressOnly(null);
  breedInfo.textContent = descriptions[b] || "";
  breedInfo.hidden = !descriptions[b];
  setSource(`/api/breeds/${b}`);
};

// ---- Viewer: the tile's image, with previous/next, copy link and download
let tile = null;
function openViewer(b) {
  tile = b;
  const { id } = b.cat;
  const img = b.querySelector("img");
  viewerImg.src = img.src; // the tile's working URL, local if the CDN failed
  viewerImg.alt = img.alt;
  caption.textContent = `#${id} · ${b.cat.breed ? breedName(b.cat.breed) : b.cat.category}`;
  const download = document.getElementById("download-link");
  download.href = local(img.src); // same origin, so the download attribute works
  download.download = `cat_${local(img.src).split("/").pop()}`;
  if (!viewer.open) viewer.showModal();
}
// The next or previous tile that still has an image.
function step(dir) {
  let b = tile;
  do b = dir > 0 ? b?.nextElementSibling : b?.previousElementSibling;
  while (b && b.disabled);
  if (b) {
    openViewer(b);
    b.scrollIntoView({ block: "nearest" });
  }
}
document.getElementById("prev-btn").onclick = () => step(-1);
document.getElementById("next-btn").onclick = () => step(1);
document.getElementById("close-btn").onclick = () => viewer.close();
document.getElementById("copy-link-btn").onclick = async (e) => {
  try {
    await navigator.clipboard.writeText(`${BASE}/cats/${tile.cat.id}`);
    e.target.textContent = "Copied";
  } catch {
    e.target.textContent = "Copy failed";
  }
  setTimeout(() => (e.target.textContent = "Copy link"), 1200);
};
viewer.addEventListener("keydown", (e) => {
  if (e.key === "ArrowLeft") step(-1);
  else if (e.key === "ArrowRight") step(1);
});
viewerImg.onerror = () => fallBack(viewerImg) || (caption.textContent = "This image couldn't be loaded.");
viewer.onclick = (e) => !e.target.closest(".viewer-actions") && viewer.close();
const sentinel = document.getElementById("sentinel");
const observer = new IntersectionObserver((e) => e[0].isIntersecting && loadMore(), { rootMargin: "800px" });
observer.observe(sentinel);
