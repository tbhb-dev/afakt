// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { mkdtempSync, readdirSync, readFileSync, writeFileSync } from "node:fs"
import path from "node:path"
import { test } from "node:test"
import { pathToFileURL } from "node:url"

const file = process.env.RENDERER_FILES.split(" ").find(name => name.endsWith("/render.mjs"))
const { createRenderer } = await import(pathToFileURL(path.join(process.env.RUNFILES_DIR, file)))

const temp = () => mkdtempSync(path.join(process.env.TEST_TMPDIR, "renderer-"))
const location = line => "page.md:" + line
const palettes = {
  light: { "docs.diagram.b6": "#aabbcc", "docs.text": "#010203" },
  dark: { "docs.diagram.b6": "#112233", "docs.text": "#010203" },
}

function setup() {
  const directory = temp()
  const drawn = []
  const rasterize = (svg, png) => {
    drawn.push(png)
    writeFileSync(png, readFileSync(svg))
  }
  return { directory, drawn, renderer: createRenderer({ directory, palettes, version: "stub", rasterize }) }
}

test("renders a diagram in both modes, once", () => {
  const { directory, drawn, renderer } = setup()
  const folder = temp()
  writeFileSync(path.join(folder, "shared.d2"), "imported\n")
  const diagram = { source: "...@shared\nimported -> b", folder, location }

  const { images, dependencies } = renderer.render(diagram)
  assert.deepEqual([...dependencies], [path.join(folder, "shared.d2")])
  const names = images.map(image => path.relative(directory, image).replace(/^[a-f0-9]{64}/, "HASH"))
  assert.deepEqual(names, ["HASH-light.svg", "HASH-light.png", "HASH-dark.svg", "HASH-dark.png"])
  assert.deepEqual(drawn, [images[1], images[3]])

  const [light, , dark] = images.map(image => readFileSync(image, "utf8"))
  assert.match(light, /imported/)
  assert.match(light, /#aabbcc/)
  assert.doesNotMatch(light, /#112233|#010203/)
  assert.match(dark, /#112233/)
  assert.doesNotMatch(dark, /#aabbcc|#010203/)

  assert.deepEqual(renderer.render(diagram).images, images)
  assert.equal(drawn.length, 2)
})

test("reports a syntax error with its line", () => {
  const { directory, renderer } = setup()
  assert.throws(() => renderer.render({ source: "a -> b\nb -> {", folder: temp(), location }), /^Error: page\.md:2 .*-:2:/s)
  assert.deepEqual(readdirSync(directory), [])
})

test("names the missing import of a failed render", () => {
  const { renderer } = setup()
  const folder = temp()
  assert.throws(() => renderer.render({ source: "...@later", folder, location }), error => {
    assert.deepEqual([...error.dependencies], [path.join(folder, "later.d2")])
    return true
  })
})
