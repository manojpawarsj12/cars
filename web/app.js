// Page script: the request builder, breed entries, quiz, cat of the day, the full plates. No build step; highlight.js comes from jsDelivr, pinned.
import hljs from "https://cdn.jsdelivr.net/npm/@highlightjs/cdn-assets@11.11.1/es/core.min.js";
import bash from "https://cdn.jsdelivr.net/npm/@highlightjs/cdn-assets@11.11.1/es/languages/bash.min.js";
import go from "https://cdn.jsdelivr.net/npm/@highlightjs/cdn-assets@11.11.1/es/languages/go.min.js";
import javascript from "https://cdn.jsdelivr.net/npm/@highlightjs/cdn-assets@11.11.1/es/languages/javascript.min.js";
import python from "https://cdn.jsdelivr.net/npm/@highlightjs/cdn-assets@11.11.1/es/languages/python.min.js";
import rust from "https://cdn.jsdelivr.net/npm/@highlightjs/cdn-assets@11.11.1/es/languages/rust.min.js";
import xml from "https://cdn.jsdelivr.net/npm/@highlightjs/cdn-assets@11.11.1/es/languages/xml.min.js";

for (const [name, lang] of Object.entries({ bash, go, javascript, python, rust, xml })) hljs.registerLanguage(name, lang);

const BASE = location.origin;
const $ = (id) => document.getElementById(id);
// This server's copy of an image: it has them all and can resize.
const fileOf = (url) => new URL(url, location.href).pathname.split("/").pop();
const local = (url) => `/images/${fileOf(url)}`;
// Swap a failed CDN image for this server's copy; false if already local.
const fallBack = (img) => {
  if (new URL(img.src).origin === location.origin) return false;
  img.src = local(img.src);
  return true;
};
// Waits on load/error, not decode(): Safari rejects decode() for images that did load.
const loaded = (img) => img.complete
  ? (img.naturalWidth ? Promise.resolve() : Promise.reject(new Error("image failed")))
  : new Promise((ok, fail) => {
    img.onload = ok;
    img.onerror = () => fail(new Error("image failed"));
  });
const decodeOrFallBack = async (img) => {
  try {
    await loaded(img);
  } catch (err) {
    if (!fallBack(img)) throw err;
    await loaded(img);
  }
  await img.decode().catch(() => {}); // only to avoid a half-painted swap
};
// Resolves once painted and at least 1s after start, so buttons can't be spammed.
const shown = (start) => Promise.all([
  new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))),
  new Promise((r) => setTimeout(r, 1000 - (Date.now() - start))),
]);
const getJSON = async (url) => {
  const res = await fetch(url);
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw Object.assign(new Error(body.error || `HTTP ${res.status}`), { status: res.status });
  return body;
};
const n = (x) => x.toLocaleString("en");
const title = (slug) => slug.replace(/-/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
const kb = (bytes) => `${n(Math.max(1, Math.round(bytes / 1024)))} KB`;
const nameOf = (cat) =>
  cat.breed ? title(cat.breed) : cat.coat ? `A ${title(cat.coat).toLowerCase()} cat` : cat.category === "memes" ? "A meme" : "A photograph";
const descriptions = {};
const descOf = (cat) => descriptions[cat.breed] || descriptions[cat.coat] || "";
async function copy(button, text) {
  const label = button.textContent;
  try {
    await navigator.clipboard.writeText(text);
    button.textContent = "Copied";
  } catch {
    button.textContent = "Copy failed";
  }
  setTimeout(() => (button.textContent = label), 1200);
}
function setForm(f, values) {
  for (const [k, v] of Object.entries(values)) {
    const el = f.elements[k];
    if (el instanceof RadioNodeList) for (const r of el) r.checked = r.value === v;
    else if (el) el.value = v;
  }
}
const filterQuery = (f) => {
  const q = new URLSearchParams();
  for (const k of ["category", "breed", "coat", "type"]) if (f[k]) q.set(k, f[k]);
  return q;
};

// ---- Dark or light: theme.js picked one before paint; the toggle switches and remembers it
const root = document.documentElement;
const themeBtn = $("theme-toggle");
function showTheme() {
  const other = root.dataset.theme === "light" ? "dark" : "light";
  themeBtn.textContent = `${title(other)} mode`;
  themeBtn.setAttribute("aria-label", `Switch to ${other} mode`);
  document.querySelector('meta[name="theme-color"]').content = getComputedStyle(root).getPropertyValue("--bg").trim();
}
themeBtn.onclick = () => {
  root.dataset.theme = root.dataset.theme === "light" ? "dark" : "light";
  root.dataset.saved = "";
  try {
    localStorage.setItem("theme", root.dataset.theme);
  } catch {} // not remembered, still switched
  showTheme();
};
// Follow the system until the visitor picks one.
matchMedia("(prefers-color-scheme: light)").addEventListener("change", (e) => {
  if ("saved" in root.dataset) return;
  root.dataset.theme = e.matches ? "light" : "dark";
  showTheme();
});
showTheme();

// ---- The request builder and Plate I
const form = $("builder");
const plate = $("plate");
const plateBox = $("plate-box");
const drawBtn = $("draw");
const sizeSet = $("size");
const sizeError = $("size-error");
const reqLink = $("req-url");
const PRESETS = [[250, 400], [425, 650], [512, 512], [1200, 400]];
let shownCat = null; // what Plate I shows: { cat, src, w, h, sized, stretch, response }

function readForm() {
  const f = Object.fromEntries(new FormData(form));
  f.json = f.returns === "json";
  // read directly: a disabled fieldset leaves these out of FormData
  f.width = form.elements.width.value.trim();
  f.height = form.elements.height.value.trim();
  f.fit = form.elements.fit.value;
  return f;
}
// Width and height: blank, or a whole number from 1 to 4000. Returns an error message or "".
function checkSize() {
  let msg = "";
  for (const name of ["width", "height"]) {
    const input = form.elements[name];
    const v = input.value.trim();
    const bad = v !== "" && !(/^\d+$/.test(v) && +v >= 1 && +v <= 4000);
    input.setAttribute("aria-invalid", bad);
    if (bad && !msg) msg = `${title(name)} must be a whole number from 1 to 4000, or blank.`;
  }
  sizeError.textContent = msg;
  sizeError.hidden = !msg;
  return msg;
}
// The request the form describes, as a path: what a program would send.
function requestPath(f) {
  const q = filterQuery(f);
  const qs = () => (q.size ? `?${q}` : "");
  if (f.json) return `/api/cats/random${qs()}`;
  if (f.width && f.height && f.fit === "cover") return `/cats/${f.width}/${f.height}${qs()}`; // the placeholder form
  if (f.width) q.set("width", f.width);
  if (f.height) q.set("height", f.height);
  if (f.width && f.height) q.set("fit", f.fit);
  return `/cats/random${qs()}`;
}
function updateRequest() {
  const f = readForm();
  sizeSet.disabled = f.json;
  for (const b of document.querySelectorAll(".presets button")) {
    b.setAttribute("aria-pressed", b.dataset.w === f.width && b.dataset.h === f.height);
  }
  if (checkSize() && !f.json) return null;
  const path = requestPath(f);
  reqLink.href = path;
  reqLink.textContent = BASE + path;
  return f;
}

// Draw the plate's frames: the cat at its size, solid; with a size chosen, the presets dashed behind it, all to one scale.
function layoutPlate() {
  if (!shownCat) return;
  const { w, h, sized } = shownCat;
  const frames = sized ? [...PRESETS, [w, h]] : [[w, h]];
  const bw = plateBox.clientWidth - 28, bh = plateBox.clientHeight - 44;
  const scale = Math.min(bw / Math.max(...frames.map((f) => f[0])), bh / Math.max(...frames.map((f) => f[1])), sized ? Infinity : 2);
  for (const el of plateBox.querySelectorAll(".frame")) {
    const fw = +el.dataset.w * scale, fh = +el.dataset.h * scale;
    Object.assign(el.style, {
      width: `${fw}px`, height: `${fh}px`,
      left: `${(plateBox.clientWidth - fw) / 2}px`, top: `${(plateBox.clientHeight - 16 - fh) / 2}px`,
    });
  }
}
new ResizeObserver(layoutPlate).observe(plateBox);

function renderPlate(entry, arriving) {
  shownCat = entry;
  const { cat, src, w, h, sized, stretch } = entry;
  const frames = [];
  if (sized) {
    for (const [pw, ph] of PRESETS) {
      if (pw === w && ph === h) continue;
      const d = Object.assign(document.createElement("div"), { className: "frame" });
      d.dataset.w = pw;
      d.dataset.h = ph;
      d.setAttribute("aria-hidden", "true");
      d.append(Object.assign(document.createElement("span"), { textContent: `${pw}×${ph}` }));
      frames.push(d);
    }
  }
  const cut = Object.assign(document.createElement("div"), { className: `frame cut${stretch ? " stretch" : ""}${arriving ? " arriving" : ""}` });
  cut.dataset.w = w;
  cut.dataset.h = h;
  const img = Object.assign(new Image(), { src, alt: `${nameOf(cat)}, cat number ${cat.id}` });
  cut.append(img, Object.assign(document.createElement("span"), { textContent: `${w} × ${h}` }));
  frames.push(cut);
  plateBox.replaceChildren(...frames);
  layoutPlate();
  $("plate-name").textContent = nameOf(cat);
  $("plate-meta").textContent = `No. ${cat.id} · ${cat.category} · ${cat.type} · ${kb(cat.size)}`;
  $("plate-desc").textContent = descOf(cat);
  $("response").textContent = entry.response;
}
function plateEmpty(heading, text) {
  shownCat = null;
  const p = Object.assign(document.createElement("p"), { className: "plate-empty" });
  p.append(Object.assign(document.createElement("strong"), { textContent: heading }), text);
  plateBox.replaceChildren(p);
  $("plate-name").textContent = "No specimen";
  $("plate-meta").textContent = "";
  $("plate-desc").textContent = "";
}

// Lately drawn: the last few specimens in the margin, fading with age; a click puts one back on the plate.
const recent = [];
function remember(entry) {
  recent.unshift(entry);
  recent.length = Math.min(recent.length, 7);
  $("margin-box").hidden = recent.length < 2;
  $("margin").replaceChildren(...recent.slice(1).map((e, i) => {
    const li = document.createElement("li");
    const b = document.createElement("button");
    b.type = "button";
    b.style.setProperty("--age", 1 - i * 0.14);
    b.setAttribute("aria-label", `Show again: ${nameOf(e.cat)}, number ${e.cat.id}`);
    b.append(Object.assign(new Image(), { src: e.src, alt: "" }));
    b.onclick = () => renderPlate(e, true);
    li.append(b);
    return li;
  }));
}

let busy = false, again = false;
async function draw() {
  const f = updateRequest();
  if (!f) return;
  if (busy) return void (again = true);
  busy = true;
  const start = Date.now();
  drawBtn.disabled = true;
  plate.setAttribute("aria-busy", "true");
  $("plate-meta").textContent = "Drawing a specimen…";
  try {
    const cat = await getJSON(`/api/cats/random?${filterQuery(f)}`);
    const size = new URLSearchParams();
    if (!f.json) {
      if (f.width) size.set("width", f.width);
      if (f.height) size.set("height", f.height);
      if (f.width && f.height) size.set("fit", f.fit);
    }
    const img = new Image();
    img.src = size.size ? `${local(cat.url)}?${size}` : cat.url;
    await decodeOrFallBack(img);
    const location = size.size ? `${BASE}${local(cat.url)}?${size}` : cat.url;
    const entry = {
      cat, src: img.src, w: img.naturalWidth, h: img.naturalHeight, sized: size.size > 0, stretch: f.fit === "stretch",
      response: f.json ? JSON.stringify(cat, null, 2) : `HTTP/1.1 302 Found\nLocation: ${location}\n\n(${cat.type}, cat number ${cat.id})`,
    };
    renderPlate(entry, true);
    remember(entry);
  } catch (err) {
    if (err.status === 404) plateEmpty("No such specimen.", " Nothing in the collection matches all of those. Loosen a filter and draw again.");
    else if (err.status === 429) plateEmpty("Too many requests.", " Wait a minute, then draw again.");
    else plateEmpty("The specimen got away.", " The request failed. Draw again to retry.");
  } finally {
    plate.removeAttribute("aria-busy");
    await shown(start);
    drawBtn.disabled = false;
    busy = false;
    if (again) {
      again = false;
      draw();
    }
  }
}
form.addEventListener("input", updateRequest);
form.addEventListener("change", draw);
form.addEventListener("submit", (e) => (e.preventDefault(), draw()));
for (const b of document.querySelectorAll(".presets button")) {
  b.onclick = () => {
    form.elements.width.value = b.dataset.w;
    form.elements.height.value = b.dataset.h;
    draw();
  };
}
drawBtn.onclick = draw;
$("copy-url").onclick = (e) => copy(e.currentTarget, reqLink.textContent);

// ---- Breeds, coats and counts, shared by the builder, the entries and the gallery filters
const labels = Promise.all(["breeds", "coats"].map((kind) =>
  getJSON(`/api/${kind}`).then((body) => [kind, body[kind]]).catch(() => [kind, []]),
)).then((pairs) => {
  for (const [kind, list] of pairs) {
    for (const l of list) descriptions[l.name] = l.description;
    for (const select of document.querySelectorAll(`select[data-labels="${kind}"]`)) {
      for (const l of list) select.append(new Option(`${title(l.name)} (${n(l.count)})`, l.name));
    }
    renderEntries($(kind === "breeds" ? "breed-list" : "coat-list"), kind === "breeds" ? "breed" : "coat", list);
  }
  if (shownCat) $("plate-desc").textContent = descOf(shownCat.cat); // the first plate may have beaten the descriptions
  // The entries just pushed everything below them down: put a #link's target back in view, unless the visitor has scrolled.
  if (location.hash && !scrolledByHand) document.getElementById(location.hash.slice(1))?.scrollIntoView();
});
let scrolledByHand = false;
for (const ev of ["wheel", "touchmove", "keydown"]) addEventListener(ev, () => (scrolledByHand = true), { once: true, passive: true });
getJSON("/api/stats").then((s) => {
  const values = { total: s.total, memes: s.categories.memes, photos: s.categories.photos, breeds: s.breeds, coats: s.coats };
  for (const el of document.querySelectorAll("[data-stat]")) {
    if (values[el.dataset.stat] != null) el.textContent = n(values[el.dataset.stat]);
  }
}).catch(() => {}); // the counts written in the HTML stay
draw();

// ---- Code examples
const examples = {
  "fetch": `// Get a random cat as JSON, then show the image
const res = await fetch("${BASE}/api/cats/random");
const cat = await res.json();
console.log(cat); // { id, category, breed, coat, type, size, url }

const img = document.createElement("img");
img.src = cat.url;
document.body.append(img);`,

  "HTML": `<!-- Images can be used directly. A new cat on every page load: -->
<img src="${BASE}/cats/random" alt="Random cat">

<!-- A placeholder cat, cropped to exactly 300 by 200 pixels: -->
<img src="${BASE}/cats/300/200" alt="Placeholder cat">

<!-- One breed only, 400 pixels wide: -->
<img src="${BASE}/cats/random?breed=maine-coon&width=400" alt="A Maine Coon">`,

  "curl": `# JSON for a random cat
curl ${BASE}/api/cats/random

# A random tuxedo cat, as JSON
curl "${BASE}/api/cats/random?coat=tuxedo"

# Download a random meme (-L follows the redirect)
curl -L -o cat.jpg "${BASE}/cats/random?category=memes"

# A breed, with its description and a sample photo
curl ${BASE}/api/breeds/bengal/info`,

  "Python": `import requests

cat = requests.get("${BASE}/api/cats/random", params={"breed": "siamese"}).json()
print(cat)  # {'id': ..., 'category': 'photos', 'breed': 'siamese', ...}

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
		ID    int    \`json:"id"\`
		Breed string \`json:"breed"\`
		Type  string \`json:"type"\`
		URL   string \`json:"url"\`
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
const LANGUAGES = { fetch: "javascript", HTML: "xml", curl: "bash", Python: "python", "Node.js": "javascript", Go: "go", Rust: "rust" };
const tabs = $("tabs");
const code = $("code");
const runBtn = $("run-btn");
let current = "fetch";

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
  b.type = "button";
  b.textContent = name;
  b.setAttribute("role", "tab");
  b.onclick = () => selectTab(name);
  tabs.append(b);
}
selectTab("fetch");
$("copy-btn").onclick = (e) => copy(e.currentTarget, examples[current]);

// "Run" sends the example's request and shows the result.
const outputImg = Object.assign(new Image(), { alt: "The cat returned by the request" });
$("output-img-slot").append(outputImg);
runBtn.onclick = async () => {
  const json = $("output-json");
  const start = Date.now();
  $("output").hidden = false;
  runBtn.disabled = true;
  outputImg.hidden = true;
  json.textContent = "Loading…";
  try {
    if (current === "HTML") {
      outputImg.src = `${BASE}/cats/300/200?t=${Date.now()}`;
      json.textContent = `<img src="${BASE}/cats/300/200">`;
    } else {
      const cat = await getJSON("/api/cats/random");
      json.textContent = JSON.stringify(cat, null, 2);
      outputImg.src = cat.url;
    }
    try {
      await decodeOrFallBack(outputImg);
      outputImg.hidden = false;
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

// ---- Of the breeds: an entry each, to draw one above or see them all below
function renderEntries(dl, kind, list) {
  dl.replaceChildren(...list.map((l) => {
    const div = Object.assign(document.createElement("div"), { className: "entry" });
    const dt = Object.assign(document.createElement("dt"), { textContent: title(l.name) });
    dt.append(Object.assign(document.createElement("small"), { textContent: `${n(l.count)} photos` }));
    const dd = document.createElement("dd");
    const actions = Object.assign(document.createElement("p"), { className: "entry-actions" });
    const drawOne = Object.assign(document.createElement("button"), { type: "button", textContent: "Draw one" });
    drawOne.onclick = () => {
      setForm(form, { category: "", breed: "", coat: "", [kind]: l.name });
      draw();
      document.querySelector(".frontispiece").scrollIntoView();
    };
    const seeAll = Object.assign(document.createElement("button"), { type: "button", textContent: "See all" });
    seeAll.onclick = () => {
      setForm(filters, { category: "", breed: "", coat: "", type: "", [kind]: l.name });
      applyFilters();
      $("plates").scrollIntoView();
    };
    actions.append(drawOne, seeAll);
    dd.append(Object.assign(document.createElement("p"), { textContent: l.description }), actions);
    div.append(dt, dd);
    return div;
  }));
}

// ---- An examination: name the breed
const quizBox = $("quiz-box");
const answers = $("answers");
const verdict = $("verdict");
let asked = 0, right = 0;
async function quiz() {
  const next = $("quiz-next");
  next.disabled = true;
  verdict.textContent = "";
  answers.replaceChildren();
  try {
    const q = await getJSON("/api/quiz");
    const img = Object.assign(new Image(), { src: q.image, alt: "A cat whose breed is the question" });
    await decodeOrFallBack(img);
    quizBox.replaceChildren(img);
    answers.replaceChildren(...q.choices.map((c) => {
      const b = Object.assign(document.createElement("button"), { type: "button", textContent: title(c) });
      b.onclick = () => {
        asked++;
        const ok = c === q.answer;
        if (ok) right++;
        for (const o of answers.children) {
          o.disabled = true;
          if (o === b && !ok) o.classList.add("wrong");
          if (o.textContent === title(q.answer)) o.classList.add("right");
        }
        verdict.replaceChildren(
          Object.assign(document.createElement("strong"), { textContent: ok ? "Correct." : `No: a ${title(q.answer)}.` }),
          ` ${descriptions[q.answer] || ""}`,
        );
        $("score").textContent = `${right} of ${asked} named correctly.`;
        next.focus();
      };
      return b;
    }));
  } catch {
    quizBox.replaceChildren(Object.assign(document.createElement("p"), { className: "plate-empty", textContent: "The examination couldn't be set. Try the next photo." }));
  } finally {
    next.disabled = false;
  }
}
$("quiz-next").onclick = quiz;
async function daily() {
  try {
    const cat = await getJSON("/api/cats/daily");
    const img = Object.assign(new Image(), { src: cat.url, alt: `${nameOf(cat)}, the cat of the day` });
    await decodeOrFallBack(img);
    $("daily-box").replaceChildren(img);
    $("daily-name").textContent = `The cat of the day: ${nameOf(cat).replace(/^A /, "a ")}`;
    $("daily-meta").textContent = `No. ${cat.id} · the same for everyone until midnight UTC`;
  } catch {
    $("daily-meta").textContent = "The cat of the day couldn't be loaded.";
  }
}
// Set the examination when it comes near, not with the page.
new IntersectionObserver((e, o) => {
  if (e[0].isIntersecting) (o.disconnect(), quiz(), daily());
}, { rootMargin: "600px" }).observe($("examination"));

// ---- The plates: every cat, filtered, with infinite scroll
const filters = $("filters");
const grid = $("grid");
const status = $("status");
const viewer = $("viewer");
const caption = $("viewer-caption");
const sentinel = $("sentinel");
const PAGE_SIZE = 100;
let page = 0, total = Infinity, source = "", gen = 0, loadingGen = -1;
const settled = (img) =>
  img.complete ? Promise.resolve() : new Promise((r) => (img.addEventListener("load", r), img.addEventListener("error", r)));

async function loadMore() {
  if (!source || loadingGen === gen || page * PAGE_SIZE >= total) return;
  const g = (loadingGen = gen); // a filter change bumps gen; this call's results are then dropped
  try {
    let data;
    try {
      data = await getJSON(`${source}${source.includes("?") ? "&" : "?"}page=${page + 1}&limit=${PAGE_SIZE}`);
    } catch (err) {
      if (err.status !== 404) throw err;
      data = { total: 0, cats: [] }; // no cats match
    }
    if (g !== gen) return;
    page++;
    total = data.total;
    $("count").textContent = total ? `${n(total)} ${total === 1 ? "plate" : "plates"}` : "";
    const imgs = [];
    for (const cat of data.cats) {
      const b = document.createElement("button");
      b.type = "button";
      b.setAttribute("aria-label", `Open ${nameOf(cat).toLowerCase()}, number ${cat.id}`);
      const img = Object.assign(document.createElement("img"), { src: cat.url, loading: "lazy", alt: "" });
      img.onerror = () => {
        if (fallBack(img)) return;
        b.disabled = true;
        b.replaceChildren(`No. ${cat.id} is missing`);
      };
      imgs.push(img);
      b.append(img, Object.assign(document.createElement("span"), { className: "no", textContent: `No. ${cat.id}` }));
      b.cat = cat;
      b.onclick = () => openViewer(b);
      grid.append(b);
    }
    status.textContent = total === 0 ? "No cats match those filters. Loosen one." : page * PAGE_SIZE >= total ? "That's every plate." : "";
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
const observer = new IntersectionObserver((e) => e[0].isIntersecting && loadMore(), { rootMargin: "800px" });
// Show the cats the filters describe, from the start.
function applyFilters() {
  const f = Object.fromEntries(new FormData(filters));
  const q = filterQuery(f);
  const url = `/api/cats${q.size ? `?${q}` : ""}`;
  const note = descriptions[f.breed] || descriptions[f.coat];
  $("gallery-note").textContent = note || "";
  $("gallery-note").hidden = !note;
  if (url === source) return;
  source = url;
  gen++;
  page = 0;
  total = Infinity;
  grid.replaceChildren();
  $("count").textContent = "";
  status.textContent = "";
  observer.unobserve(sentinel);
  observer.observe(sentinel);
}
filters.addEventListener("change", applyFilters);
filters.addEventListener("submit", (e) => e.preventDefault());
labels.finally(applyFilters);

// ---- Viewer: the tile's image, with previous/next, copy link and download
let tile = null;
const viewerImg = new Image();
$("viewer-slot").append(viewerImg);
function openViewer(b) {
  tile = b;
  const { cat } = b;
  const img = b.querySelector("img");
  viewerImg.src = img.src; // the tile's working URL, local if the CDN failed
  viewerImg.alt = `${nameOf(cat)}, cat number ${cat.id}`;
  caption.textContent = `No. ${cat.id} · ${nameOf(cat)} · ${cat.type} · ${kb(cat.size)}`;
  const download = $("download-link");
  download.href = local(img.src); // same origin, so the download attribute works
  download.download = `cat_${fileOf(img.src)}`;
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
$("prev-btn").onclick = () => step(-1);
$("next-btn").onclick = () => step(1);
$("close-btn").onclick = () => viewer.close();
$("copy-link-btn").onclick = (e) => copy(e.currentTarget, `${BASE}/cats/${tile.cat.id}`);
viewer.addEventListener("keydown", (e) => {
  if (e.key === "ArrowLeft") step(-1);
  else if (e.key === "ArrowRight") step(1);
});
viewerImg.onerror = () => fallBack(viewerImg) || (caption.textContent = "This image couldn't be loaded.");
viewer.onclick = (e) => e.target === viewer && viewer.close();
