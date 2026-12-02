// Image dataset tools.
//   node scripts/cats.mjs check [dir]          validate images waiting in submissions/
//   node scripts/cats.mjs add [dir]            move them into the dataset and rebuild cats.json
//   node scripts/cats.mjs manifest             rebuild cats.json from the dataset
// The dataset folder is CATS_DIR (default archive/cats_from_memes).
import { readdirSync, readFileSync, renameSync, statSync, writeFileSync } from "node:fs";
import { extname, join } from "node:path";

const CATS_DIR = process.env.CATS_DIR || "archive/cats_from_memes";
const MAX_BYTES = 5 * 1024 * 1024;
const TYPES = { ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp" };
// The first bytes each type must start with, so a renamed non-image is rejected.
const MAGIC = {
  "image/jpeg": (b) => b[0] === 0xff && b[1] === 0xd8 && b[2] === 0xff,
  "image/png": (b) => b.subarray(0, 8).equals(Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])),
  "image/gif": (b) => b.subarray(0, 4).toString("latin1") === "GIF8",
  "image/webp": (b) => b.subarray(0, 4).toString("latin1") === "RIFF" && b.subarray(8, 12).toString("latin1") === "WEBP",
};

const num = (name) => parseInt(name.match(/\d+/)?.[0] ?? "0", 10);
const byNumberThenName = (a, b) => num(a) - num(b) || (a < b ? -1 : a > b ? 1 : 0);

// IDs are 1..N in file-name order, so they stay stable while files are only added at the end.
export function manifest(dir) {
  return readdirSync(dir)
    .filter((f) => TYPES[extname(f).toLowerCase()] && statSync(join(dir, f)).isFile())
    .sort(byNumberThenName)
    .map((file, i) => ({ id: i + 1, file, type: TYPES[extname(file).toLowerCase()], size: statSync(join(dir, file)).size }));
}

// Returns a list of problems; empty means every file is a valid image.
export function check(dir) {
  const problems = [];
  for (const f of readdirSync(dir)) {
    if (f === ".gitkeep") continue;
    const type = TYPES[extname(f).toLowerCase()];
    const path = join(dir, f);
    if (!type) { problems.push(`${f}: only .jpg, .jpeg, .png, .gif and .webp are accepted`); continue; }
    const size = statSync(path).size;
    if (size > MAX_BYTES) problems.push(`${f}: ${(size / 1048576).toFixed(1)} MB, the limit is 5 MB`);
    else if (!MAGIC[type](readFileSync(path))) problems.push(`${f}: not a real ${type} file`);
  }
  return problems;
}

function writeManifest() {
  const cats = manifest(CATS_DIR);
  writeFileSync("cats.json", JSON.stringify(cats, null, 1) + "\n");
  console.log(`wrote cats.json with ${cats.length} cats from ${CATS_DIR}`);
}

if (import.meta.url === `file://${process.argv[1]}`) {
  const [cmd, dir = "submissions"] = process.argv.slice(2);
  if (cmd === "manifest") {
    writeManifest();
  } else if (cmd === "check" || cmd === "add") {
    const problems = check(dir);
    if (problems.length) {
      console.error(problems.join("\n"));
      process.exit(1);
    }
    const files = readdirSync(dir).filter((f) => f !== ".gitkeep").sort();
    console.log(`${files.length} submission(s) OK`);
    if (cmd === "add" && files.length) {
      let next = Math.max(0, ...readdirSync(CATS_DIR).map(num)) + 1;
      for (const f of files) {
        const ext = extname(f).toLowerCase().replace(".jpeg", ".jpg");
        renameSync(join(dir, f), join(CATS_DIR, `${next}${ext}`));
        console.log(`${f} -> ${next}${ext}`);
        next++;
      }
      writeManifest();
    }
  } else {
    console.error("usage: node scripts/cats.mjs manifest | check [dir] | add [dir]");
    process.exit(2);
  }
}
