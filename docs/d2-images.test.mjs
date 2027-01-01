// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The image actions and the site's build give an image the same name, so the build draws no `.d2`
// file again. With another name, it would draw them all, take longer, and look the same.

import assert from "node:assert/strict"
import { mkdtempSync, readFileSync, readdirSync, writeFileSync } from "node:fs"
import { join, resolve } from "node:path"
import { pathToFileURL } from "node:url"
import diagrams from "@afakt/starlight-d2"
import { drawImages } from "@afakt/starlight-d2/images"
import { satteri } from "@astrojs/markdown-satteri"
import { parse } from "yaml"

const temporary = () => mkdtempSync(join(process.env.TEST_TMPDIR, "d2-"))

// The plugin, as in a build of the site, where //docs:d2-images are in `docs/d2-images`.
const root = pathToFileURL(resolve("docs") + "/")
const docs = new URL("src/content/docs/", root)
const codegen = temporary()
const processor = satteri()
let integration
diagrams(parse).hooks["config:setup"]({ addIntegration: added => integration = added, updateConfig() {} })
integration.hooks["astro:config:setup"]({
  command: "build",
  config: { root, srcDir: new URL("src/", root), base: "/", markdown: { processor } },
  createCodegenDir: () => pathToFileURL(codegen + "/"),
  updateConfig() {},
})
const finished = readdirSync(codegen).sort()
assert.ok(finished.length, "The plugin takes the finished images")

// Every page with a `.d2` file, without the diagrams in its fences.
const renderer = await processor.createRenderer({ syntaxHighlight: false }, {})
let pages = 0
for (const name of readdirSync(docs, { recursive: true })) {
  if (!name.endsWith(".md")) continue
  const text = readFileSync(new URL(name, docs), "utf8").replace(/^```d2[\s\S]*?^```/gm, "")
  if (!/\]\([^)]*\.d2\)/.test(text)) continue
  await renderer.render(text, { fileURL: new URL(name, docs) })
  pages++
}
integration.hooks["astro:build:start"]()
assert.ok(pages > 0)
assert.deepEqual(readdirSync(codegen).sort(), finished, "The build drew a diagram that had its images")

// An action sees only the files that the build file names, and says which other one a file imports.
const folder = temporary()
writeFileSync(join(folder, "a.d2"), "...@b\n")
writeFileSync(join(folder, "b.d2"), "x -> y\n")
const [a, b] = ["a.d2", "b.d2"].map(name => [name, join(folder, name)])
await assert.rejects(drawImages(temporary(), [a]), /a\.d2 imports b\.d2, which the build file doesn't declare/)
const drawn = temporary()
await drawImages(drawn, [a, b])
assert.equal(readdirSync(drawn).length, 4)
