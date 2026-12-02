import { test } from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { check, manifest } from "../scripts/cats.mjs";

const PNG = Buffer.from("89504e470d0a1a0a0000000d49484452", "hex");
const JPG = Buffer.from("ffd8ffe000104a464946", "hex");

function dir(files) {
  const d = mkdtempSync(join(tmpdir(), "cats-"));
  for (const [name, bytes] of Object.entries(files)) writeFileSync(join(d, name), bytes);
  return d;
}

test("manifest orders by number and skips non-images", () => {
  const d = dir({ "10.png": PNG, "2.jpg": JPG, "1.png": PNG, _headers: "x", "notes.txt": "x" });
  assert.deepEqual(manifest(d).map((c) => [c.id, c.file]), [[1, "1.png"], [2, "2.jpg"], [3, "10.png"]]);
});

test("check accepts real images and rejects everything else", () => {
  assert.deepEqual(check(dir({ "a.png": PNG, "b.JPEG": JPG, ".gitkeep": "" })), []);
  const problems = check(dir({ "fake.png": JPG, "notes.txt": "x", "huge.jpg": Buffer.concat([JPG, Buffer.alloc(6 * 1024 * 1024)]) }));
  assert.equal(problems.length, 3);
});
