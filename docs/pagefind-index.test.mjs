// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { dirname, join, sep } from "node:path"
import { pathToFileURL } from "node:url"
import { gunzipSync } from "node:zlib"
import writeSearchIndex from "./src/pagefind-index.mjs"
import rank from "./src/pagefind-ranking.mjs"

const site = mkdtempSync(join(tmpdir(), "pagefind-index-"))
const write = (path, fields = "", text = "A lantern lights the harbor.") => {
  const file = join(site, path, "index.html")
  mkdirSync(dirname(file), { recursive: true })
  writeFileSync(file, `<html lang="en"><body><h1>Lanterns</h1><p${fields}>${text}</p></body></html>`)
}
const requirement = "knowledge/engineering/requirements/lantern"
for (const path of [requirement, "knowledge/design/lantern", "manual/lantern"]) write(path)
write("knowledge/terms/signal-fire", ` data-pagefind-meta="names[data-names]" data-names='["Signal-Fire"]'`)
write("knowledge/engineering/requirements/oil", "", "Old oil left in a lamp smells.")
write("manual/oil", "", "A lamp smells of oil. The old one left in a hurry.")

const starlightPagefind = () => {}
const integration = writeSearchIndex({ hooks: { "astro:build:done": () => starlightPagefind() } })
await integration.hooks["astro:build:done"]({ dir: pathToFileURL(site + "/"), logger: { info() {} } })

// Every file is complete as soon as the hook returns.
const index = join(site, "pagefind")
const names = readdirSync(index, { recursive: true })
for (const folder of ["fragment", "index"]) assert.ok(names.some(name => name.startsWith(folder + sep)), folder)
for (const name of ["pagefind.js", "pagefind-engine.js"]) assert.ok(names.includes(name), name)
for (const name of names.filter(name => /\.(pagefind|pf_\w+)$/.test(name))) {
  assert.ok(gunzipSync(readFileSync(join(index, name))).length > 0, name)
}

assert.throws(() => writeSearchIndex({ hooks: { "astro:build:done": () => {} } }), /hook changed/)

// Pagefind expects a browser.
globalThis.fetch = async url => new Response(readFileSync(new URL(String(url).split("?")[0])))
globalThis.document = { currentScript: null, querySelector: () => ({ getAttribute: () => "en" }) }
const { options, search } = await import(pathToFileURL(join(index, "pagefind.js")).href)
await options({ baseUrl: "/" })
const find = async term => Promise.all((await search(term)).results.map(async result => (await result.data()).url))

// Pages that match equally well: the manual, then a design, then a requirement.
const equal = (await find("harbor")).filter(url => !url.startsWith("/knowledge/terms/"))
assert.deepEqual(equal, ["/manual/lantern/", "/knowledge/design/lantern/", `/${requirement}/`])
// A name of a term finds its page first, whatever its case and hyphens.
assert.equal((await find("signal FIRE"))[0], "/knowledge/terms/signal-fire/")
// A phrase in quotes finds only the page that has it, although the other page counts more.
assert.deepEqual(await find('"old oil left in a lamp"'), ["/knowledge/engineering/requirements/oil/"])
assert.equal((await find("old oil left in a lamp"))[0], "/manual/oil/")

assert.throws(() => rank([]), /no pagefind\.js/)
const script = { path: "pagefind.js", content: "" }
assert.throws(() => rank([script]), /no pagefind-entry\.json/)
assert.throws(() => rank([script, { path: "pagefind-entry.json", content: "" }]), /no fragments/)
