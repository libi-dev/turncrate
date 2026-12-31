// Exercise the actual browser entry points without a browser or npm packages.
const assert = require("node:assert/strict");
const fs = require("node:fs");
globalThis.crypto ??= require("node:crypto").webcrypto;
require("../web/wasm_exec.js");

async function check() {
  const go = new Go();
  const wasm = fs.readFileSync(require.resolve("../web/turncrate.wasm"));
  const { instance } = await WebAssembly.instantiate(wasm, go.importObject);
  go.run(instance);
  assert.ok(turncrateExtract("anything").error);
  let previous;
  for (const [project, day] of [["/work/api", "09"], ["/work/store", "08"], ["unknown", "10"]]) {
    const updates = [];
    const result = turncrateFind("HTTP 429", project, (...counts) => {
      updates.push(counts);
      if (previous) assert.ok(turncrateExtract(previous).error);
    });
    assert.deepEqual(updates.map(row => row[0]), [0, 1, 2, 3]);
    const [files, total, bytes, size] = updates.at(-1);
    assert.equal(files, total);
    assert.equal(bytes, size);
    assert.ok(bytes > 0);
    const path = result.paths.trim();
    assert.ok(path.startsWith("2026/04/" + day + "/"));
    assert.ok(!path.includes("\n"));
    const download = turncrateExtract(path);
    assert.match(download.text, /HTTP 429/);
    assert.equal(Buffer.byteLength(download.text), download.size);
    previous = path;
  }
  assert.ok(turncrateFind("", "", () => {}).error);
  assert.ok(turncrateExtract(previous).error);
  console.log("Verified WebAssembly project filters, progress and download gating");
}
check().catch(error => { console.error(error); process.exitCode = 1; });
