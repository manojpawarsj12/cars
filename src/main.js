// Page script: random cat card, code examples, infinite-scroll grid.
import "highlight.js/styles/github-dark.css";
import "./styles.css";
import hljs from "highlight.js/lib/core";
import bash from "highlight.js/lib/languages/bash";
import go from "highlight.js/lib/languages/go";
import javascript from "highlight.js/lib/languages/javascript";
import python from "highlight.js/lib/languages/python";
import rust from "highlight.js/lib/languages/rust";
import xml from "highlight.js/lib/languages/xml";

for (const [name, lang] of Object.entries({ bash, go, javascript, python, rust, xml })) hljs.registerLanguage(name, lang);

// The public address, from SITE_URL at build time, so the examples never show localhost.
const BASE = import.meta.env.SITE_URL;

// Images that get a src later are created here so the page never shows an empty <img>.
const outputImg = Object.assign(new Image(), { alt: "The cat returned by the request", className: "block w-full rounded-lg" });
const viewerImg = Object.assign(new Image(), { className: "mx-auto block max-h-[85dvh] max-w-[95vw] rounded-lg" });
document.getElementById("output-img-slot").append(outputImg);
document.getElementById("viewer-slot").append(viewerImg);
// The random cat is filled in by one /api/cats/random call (showRandom), not a second /cats/random request.
const randomImg = Object.assign(new Image(), {
  alt: "A random cat meme",
  className: "block h-[clamp(200px,45vh,440px)] w-full rounded-lg bg-bg object-contain transition-opacity motion-reduce:transition-none",
});
document.getElementById("random-slot").append(randomImg);

// ---- Code examples. "fetch" is the default and the only one runnable in the browser.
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
<img src="${BASE}/cats/42" alt="Cat meme #42">`,

  "curl": `# JSON for a random cat
curl ${BASE}/api/cats/random

# Download a random image (-L follows the redirect)
curl -L -o cat.jpg ${BASE}/cats/random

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
// highlight.js language for each example tab.
const LANGUAGES = { fetch: "javascript", HTML: "xml", curl: "bash", Python: "python", "Node.js": "javascript", Go: "go", Rust: "rust" };

function selectTab(name) {
  current = name;
  code.className = `language-${LANGUAGES[name]}`;
  code.textContent = examples[name];
  delete code.dataset.highlighted; // allow re-highlighting the same element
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
  await navigator.clipboard.writeText(examples[current]);
  e.target.textContent = "Copied";
  setTimeout(() => (e.target.textContent = "Copy"), 1200);
};

// "Run" performs the same request as the example and shows what came back.
runBtn.onclick = async () => {
  const out = document.getElementById("output");
  const json = document.getElementById("output-json");
  const img = outputImg;
  out.hidden = false;
  if (current === "HTML") {
    json.textContent = `<img src="${BASE}/cats/random">`;
    img.src = `${BASE}/cats/random?t=${Date.now()}`;
    return;
  }
  json.textContent = "Loading…";
  try {
    const res = await fetch(`${BASE}/api/cats/random`);
    if (!res.ok) throw new Error(res.status === 429 ? "Too many requests. Wait a minute." : `HTTP ${res.status}`);
    const cat = await res.json();
    json.textContent = JSON.stringify(cat, null, 2);
    img.src = cat.url;
  } catch (err) {
    json.textContent = "Request failed: " + err.message;
  }
};

// ---- Random cat card
const randomBtn = document.getElementById("random-btn");
const randomCard = document.getElementById("random-card");
async function showRandom() {
  const link = document.getElementById("random-link");
  // Loading state until the new image has actually loaded, not just the JSON.
  randomBtn.disabled = true;
  randomBtn.textContent = "Loading…";
  randomCard.setAttribute("aria-busy", "true");
  randomImg.classList.add("opacity-40");
  let failure = "Couldn't load a cat. Try again.";
  try {
    const res = await fetch("/api/cats/random");
    if (res.status === 429) failure = "Too many requests. Wait a minute and try again.";
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const cat = await res.json();
    randomImg.src = cat.url;
    await randomImg.decode();
    link.href = cat.url;
    link.textContent = `/cats/${cat.id}`;
  } catch {
    link.removeAttribute("href");
    link.textContent = failure;
  } finally {
    randomBtn.disabled = false;
    randomBtn.textContent = "Another cat";
    randomCard.removeAttribute("aria-busy");
    randomImg.classList.remove("opacity-40");
  }
}
randomBtn.onclick = showRandom;
showRandom();

// ---- Grid with infinite scroll
const grid = document.getElementById("grid");
const status = document.getElementById("status");
const viewer = document.getElementById("viewer");
// 100 is the API maximum: fewer requests while scrolling.
const PAGE_SIZE = 100;
let page = 0, total = Infinity, loading = false;

async function loadMore() {
  if (loading || page * PAGE_SIZE >= total) return;
  loading = true;
  try {
    const data = await (await fetch(`/api/cats?page=${page + 1}&limit=${PAGE_SIZE}`)).json();
    page++;
    total = data.total;
    document.getElementById("total").textContent = data.total.toLocaleString();
    for (const cat of data.cats) {
      const b = document.createElement("button");
      b.setAttribute("aria-label", `Open cat #${cat.id}`);
      b.className = "aspect-square overflow-hidden rounded-lg bg-surface";
      const img = document.createElement("img");
      img.className = "block size-full object-cover";
      img.src = cat.url;
      img.loading = "lazy";
      img.alt = `Cat meme #${cat.id}`;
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
  } catch {
    // Reload, not scroll: the scroll watcher only fires again once the grid moves.
    status.textContent = "Couldn't load cats. Reload the page to try again.";
  } finally {
    loading = false;
  }
}
viewer.onclick = () => viewer.close();
new IntersectionObserver((e) => e[0].isIntersecting && loadMore(), { rootMargin: "800px" })
  .observe(document.getElementById("sentinel"));
