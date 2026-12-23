// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { mkdtempSync, readdirSync, readFileSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join, sep } from "node:path"
import { pathToFileURL } from "node:url"
import { gunzipSync } from "node:zlib"
import writeSearchIndex from "./src/pagefind-index.mjs"

const site = mkdtempSync(join(tmpdir(), "pagefind-index-"))
writeFileSync(join(site, "index.html"), '<html lang="en"><body><h1>Workloads</h1></body></html>')

const starlightPagefind = () => {}
const integration = writeSearchIndex({ hooks: { "astro:build:done": () => starlightPagefind() } })
await integration.hooks["astro:build:done"]({ dir: pathToFileURL(site + "/"), logger: { info() {} } })

// Every file is complete as soon as the hook returns.
const index = join(site, "pagefind")
const names = readdirSync(index, { recursive: true })
for (const folder of ["fragment", "index"]) assert.ok(names.some(name => name.startsWith(folder + sep)), folder)
assert.ok(names.includes("pagefind.js"))
for (const name of names.filter(name => /\.(pagefind|pf_\w+)$/.test(name))) {
  assert.ok(gunzipSync(readFileSync(join(index, name))).length > 0, name)
}

assert.throws(() => writeSearchIndex({ hooks: { "astro:build:done": () => {} } }), /hook changed/)
