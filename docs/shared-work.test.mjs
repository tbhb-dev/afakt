// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// What the build does once, however many pages ask. When one of these is done for each page or
// each diagram again, the build takes several times as long, and no page looks different.

import assert from "node:assert/strict"
import childProcess from "node:child_process"
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import { syncBuiltinESMExports } from "node:module"
import { basename, join, resolve } from "node:path"
import { pathToFileURL } from "node:url"
import asMarkdown from "@afakt/starlight-as-markdown"
import { createRenderer } from "@afakt/starlight-d2"
import { resolveLink } from "@afakt/starlight-links"
import { allCurrent, sidebarTree } from "@afakt/starlight-theme/sidebar-tree.mjs"
import { light, dark } from "@afakt/tokens/values"
import { createServer } from "vite"
import { parse } from "yaml"

// The records: each index reads its collection once in a build, and again each time in `astro dev`.
const system = { id: "afakt", data: { title: "afakt", description: "All.", "x-afakt-system-status": "current" } }
const requirement = {
  id: "one", filePath: "src/requirements/one.yaml",
  data: { "x-afakt-requirement-status": "draft", "x-afakt-ears": { system: "afakt" }, "x-afakt-relations": { "derived-from": [] }, "x-afakt-verification": {} },
}
const rows = { systems: [system], requirements: [requirement], docs: [] }
let reads
globalThis.readCollection = name => {
  reads[name] = (reads[name] ?? 0) + 1
  return rows[name]
}
const content = {
  name: "content",
  resolveId: id => id === "astro:content" ? "\0content" : undefined,
  load: id => id === "\0content" ? "export const getCollection = async name => globalThis.readCollection(name)\nexport const getEntry = async () => undefined" : undefined,
}
for (const [DEV, times] of [[false, 1], [true, 3]]) {
  reads = {}
  const server = await createServer({
    configFile: false, root: resolve("docs"), logLevel: "error", plugins: [content],
    define: { "import.meta.env.DEV": String(DEV) }, server: { middlewareMode: true, hmr: false, ws: false },
  })
  try {
    const faults = await server.ssrLoadModule("/src/records/faults.ts")
    const model = await server.ssrLoadModule("/src/records/model.ts")
    const terms = await server.ssrLoadModule("/src/terms/model.ts")
    const [whole] = await model.systems()
    reads = {}
    for (let page = 0; page < 3; page++) {
      await faults.faultsIn(whole)
      await model.index(whole)
      await terms.load()
    }
    // The faults and the terms each read the pages for their own index, and a build has read the systems already.
    assert.deepEqual(reads, DEV ? { docs: 2 * times, requirements: times, systems: 3 * times } : { docs: 2, requirements: 1 })
  } finally {
    await server.close()
  }
}

// The links: many of them name the same page, and its front matter is parsed once.
const folder = mkdtempSync(join(process.env.TEST_TMPDIR, "links-"))
writeFileSync(join(folder, "page.md"), "---\ntitle: Only once\n---\n")
let parses = 0
const count = text => (parses++, parse(text))
for (let link = 0; link < 3; link++) {
  assert.equal(resolveLink("page.md", pathToFileURL(join(folder, "from.md")), folder, "/", count), "/page/")
}
assert.equal(parses, 1)

// The diagrams: one thread draws all PNG files. Only D2 is a new process.
const started = []
for (const name of ["execFileSync", "spawnSync"]) {
  const run = childProcess[name]
  childProcess[name] = (file, ...rest) => (started.push(basename(file)), run(file, ...rest))
}
syncBuiltinESMExports()
const renderer = createRenderer({ directory: folder, palettes: { light, dark }, version: "test" })
const draw = source => renderer.render({ source, folder, location: line => "page.md:" + line }).images
const images = [...draw("a -> b"), ...draw("c -> d")]
renderer.finish()
const pngs = images.filter(image => image.endsWith(".png"))
assert.equal(pngs.length, 4)
for (const png of pngs) assert.equal(readFileSync(png).subarray(1, 4).toString(), "PNG")
assert.deepEqual([...new Set(started)], ["d2"])

// A PNG that can't be drawn fails the build.
const broken = mkdtempSync(join(process.env.TEST_TMPDIR, "broken-"))
const failing = createRenderer({ directory: broken, palettes: { light, dark }, version: "test" })
const [svg, png] = failing.render({ source: "e -> f", folder, location: line => "page.md:" + line }).images
failing.finish()
writeFileSync(svg, "not a drawing")
rmSync(png)
failing.render({ source: "e -> f", folder, location: line => "page.md:" + line })
assert.throws(() => failing.finish(), /-light\.svg: Error/)

// The sidebar: pages with the same entries render its tree once, and each shows its own current page.
const holds = entry => entry.type === "link" ? entry.isCurrent : entry.entries.some(holds)
const markup = entries => "<ul>" + entries.map(entry => entry.type === "link"
  ? `<a href="${entry.href}"${entry.isCurrent ? ' aria-current="page"' : ""}>${entry.label}</a>`
  : `<details${holds(entry) || !entry.collapsed ? " open" : ""} class="x"><summary>${entry.label} is open</summary>${markup(entry.entries)}</details>`
).join("") + "</ul>"
const entries = (current, last = "Three") => {
  const link = label => ({ type: "link", label, href: "/" + label, isCurrent: label === current, attrs: {} })
  const group = (label, ...entries) => ({ type: "group", label, collapsed: true, entries })
  return [link("One"), group("Outer", group("Inner", link("Two")), link(last)), { ...group("Shown"), collapsed: false }]
}
let renders = 0
const sidebar = tree => sidebarTree(tree, async () => (renders++, markup(allCurrent(tree))))
for (const current of ["One", "Two", "Three", "None"]) {
  assert.equal(await sidebar(entries(current)), markup(entries(current)), current)
}
assert.equal(renders, 1)
assert.equal(await sidebar(entries("Four", "Four")), markup(entries("Four", "Four")))
assert.equal(renders, 2)
await assert.rejects(sidebarTree(entries("One", "Five"), async () => "<ul></ul>"), /sidebar markup changed/)

// The Markdown copies: threads write them, and what one can't convert fails the build.
const site = pathToFileURL(mkdtempSync(join(process.env.TEST_TMPDIR, "copies-")) + "/")
const put = (file, text) => {
  mkdirSync(new URL("./", new URL(file, site)), { recursive: true })
  writeFileSync(new URL(file, site), text)
}
const shown = `<dl data-attributes="{&quot;status&quot;:&quot;Draft&quot;}"></dl>`
put("src/content/docs/page.md", "---\ntitle: Page\n---\nText.\n")
put("dist/page/index.html", shown)
put("dist/route/index.html", shown)
put("dist/route/index.md", "---\ntitle: Route\n---\n")
let copies
asMarkdown().hooks["config:setup"]({ addIntegration: integration => copies = integration.hooks, addRouteMiddleware() {} })
copies["astro:config:done"]({ config: { root: site, srcDir: new URL("src/", site), base: "/" } })
const write = () => copies["astro:build:done"]({ dir: new URL("dist/", site) })
await write()
for (const [copy, title] of [["page", "Page"], ["route", "Route"]]) {
  const text = readFileSync(new URL(`dist/${copy}/index.md`, site), "utf8")
  assert.ok(text.startsWith(`---\ntitle: ${title}\n`) && text.includes("\nstatus: Draft\n---\n"), text)
}
put("src/content/docs/broken.mdx", "---\ntitle: Broken\n---\n<Unknown />\n")
put("dist/broken/index.html", "")
await assert.rejects(write(), /broken\.mdx: Unregistered MDX component: Unknown/)
