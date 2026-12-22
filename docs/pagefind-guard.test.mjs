// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { spawnSync } from "node:child_process"
import { mkdirSync, mkdtempSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { pathToFileURL } from "node:url"

const guard = new URL("./src/pagefind-guard.mjs", import.meta.url).href

// Runs the guard's hooks for a build into outDir, then leaves a promise that
// never settles, as Starlight's indexing step does when the indexer crashes.
function build(outDir, code = "") {
  const script = `
    import pagefindGuard from ${JSON.stringify(guard)}
    const { hooks } = pagefindGuard()
    hooks["astro:config:done"]({ config: { outDir: new URL(${JSON.stringify(pathToFileURL(outDir + "/").href)}) } })
    hooks["astro:build:start"]()
    ${code}
    new Promise(() => {})
  `
  return spawnSync(process.execPath, ["--input-type=module", "-e", script], { encoding: "utf8" })
}

const missing = mkdtempSync(join(tmpdir(), "pagefind-guard-"))
const failed = build(missing)
assert.equal(failed.status, 1, failed.stderr)
assert.match(failed.stderr, /wrote no search index at .*pagefind\/pagefind\.js/)

const indexed = mkdtempSync(join(tmpdir(), "pagefind-guard-"))
mkdirSync(join(indexed, "pagefind", "fragment"), { recursive: true })
writeFileSync(join(indexed, "pagefind", "pagefind.js"), "export {}")
const passed = build(indexed)
assert.equal(passed.status, 0, passed.stderr)
assert.equal(passed.stderr, "")

writeFileSync(join(indexed, "pagefind", "fragment", "en.pf_fragment"), "")
const empty = build(indexed)
assert.equal(empty.status, 1, empty.stderr)
assert.match(empty.stderr, /empty search files: fragment.en\.pf_fragment/)

// A build that already failed keeps its own status.
const earlier = build(missing, "process.exitCode = 3")
assert.equal(earlier.status, 3, earlier.stderr)
