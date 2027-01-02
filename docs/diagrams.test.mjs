// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { readFileSync, readdirSync } from "node:fs"
import { renderPlan } from "@afakt/starlight-d2"
import { light, dark } from "@afakt/tokens/values"
import { parse } from "parse5"
import { fixtureSite } from "./diagram-fixture.mjs"

const palettes = { light, dark }
const hash = values => renderPlan("v1", "a -> b", [], values).hash
for (const [mode, values] of Object.entries(palettes)) {
  const changed = { ...values, "docs.diagram.n1": values["docs.diagram.b6"] }
  assert.notEqual(hash({ ...palettes, [mode]: changed }), hash(palettes))
}

const root = "docs/dist"
const labels = []

function attrs(node) {
  return Object.fromEntries(node.attrs.map(({ name, value }) => [name, value]))
}

function check(node) {
  if (node.tagName === "picture" && Object.hasOwn(attrs(node), "data-d2")) {
    const [source, image] = node.childNodes.filter(child => child.tagName)
    assert.equal(source.tagName, "source")
    assert.equal(image.tagName, "img")
    const svg = attrs(source)
    const png = attrs(image)
    labels.push(png.alt)
    assert.ok(Number(png.width) > 0 && Number(png.height) > 0)
    assert.equal(svg.type, "image/svg+xml")
    assert.equal(svg.srcset, svg["data-light"])
    assert.equal(png.src, png["data-light"])
    for (const theme of ["light", "dark"]) {
      const key = "data-" + theme
      assert.ok(svg[key].includes("-" + theme + "."))
      assert.ok(png[key].includes("-" + theme + "."))
      const diagram = readFileSync(root + svg[key], "utf8")
      assert.match(diagram, /<svg .*data-d2-version=/)
      const properties = new Set()
      for (const [, property, slot, color] of diagram.matchAll(/\.(fill|stroke)-([A-Z]+\d+)\{(?:fill|stroke):([^}]+)}/g)) {
        assert.equal(color, palettes[theme]["docs.diagram." + slot.toLowerCase()], theme + " " + slot)
        properties.add(property)
      }
      // Every diagram colors some shapes and lines from the theme.
      for (const property of ["fill", "stroke"]) assert.ok(properties.has(property), `${theme} ${property}`)
      assert.equal(readFileSync(root + png[key]).subarray(0, 8).toString("hex"), "89504e470d0a1a0a")
    }
  }
  for (const child of node.childNodes ?? []) check(child)
}

// Check every D2 diagram the site renders, whichever pages hold them.
const pages = readdirSync(root, { recursive: true }).filter(path => path.endsWith(".html"))
for (const path of pages) check(parse(readFileSync(root + "/" + path, "utf8")))
assert.ok(labels.length > 0, "The site renders D2 diagrams")
for (const label of labels) assert.ok((label ?? "").trim(), "Every diagram has alt text")

// A box with a link, on a site with only these pages. A link is relative to the file that holds its diagram.
const site = await fixtureSite({
  "flows/page.md": "```d2\nfault: Stopped {link: ../faults/stopped.md}\n```\n\n![Shared](../shared/deep/flow.d2)\n\n```d2\na -> b\n```\n",
  "faults/stopped.md": "---\ntitle: Installation unreadable\n---\n",
  "shared/deep/flow.d2": 'web: Web {link: "https://example.com/?a=1&b=2"}\nup: {link: ../../faults/stopped.md}\n',
  "flows/gone.md": "```d2\nx: {link: ../faults/gone.md}\n```\n",
  "flows/folder.md": "```d2\nx: {link: ../faults}\n```\n",
  "flows/edge.md": "```d2\na -> b: go {link: ../faults/stopped.md}\n```\n",
})
const rendered = await site.render("flows/page.md")
const anchors = [...rendered.matchAll(/<a href="([^"]*)" aria-label="([^"]*)"/g)].map(([, href, name]) => [href, name])
assert.deepEqual(anchors, [
  ["/faults/stopped/", "Stopped: Installation unreadable"],
  ["https://example.com/?a=1&amp;b=2", "Web: https://example.com/?a=1&amp;b=2"],
  ["/faults/stopped/", "up: Installation unreadable"],
])
assert.equal(rendered.split("data-d2-links").length, 3)
// A diagram without a link has nothing around or beside its picture.
assert.match(rendered, /<p><span data-d2>(<img [^>]*>){4}<\/span><\/p>/)
await assert.rejects(site.render("flows/gone.md"), /flows\/gone\.md:1 link "\.\.\/faults\/gone\.md": there's no file/)
await assert.rejects(site.render("flows/folder.md"), /link "\.\.\/faults": the site has no page/)
await assert.rejects(site.render("flows/edge.md"), /only a box can have a link/)

// Each shape's link has the shape's place and size. A curve's control points can reach a little past it.
const shapes = ["rectangle", "page", "parallelogram", "document", "cylinder", "queue", "package", "step", "callout",
  "stored-data", "person", "c4-person", "diamond", "oval", "hexagon", "cloud", "class", "sql-table", "code"]
const all = await fixtureSite({
  "page.md": "```d2\n" + shapes.map(shape => `a-${shape}: {shape: ${shape}; width: 200; height: 200; link: "#${shape}"}`).join("\n") + "\n```\n",
})
const code = await all.render("page.md")
const svg = readFileSync(all.at("") + "/" + code.match(/&quot;src&quot;:&quot;(.*?-light\.svg)/)[1], "utf8")
const [, width, height] = svg.match(/viewBox="0 0 (\d+) (\d+)"/).map(Number)
const boxes = [...code.matchAll(/<a href="#([^"]*)"[^>]*left:([\d.]+)%;top:([\d.]+)%;width:([\d.]+)%;height:([\d.]+)%/g)]
assert.deepEqual(boxes.map(box => box[1]), shapes)
let edge = 0
for (const [, shape, left, , w, h] of boxes) {
  assert.ok(Math.abs(w * width / 100 - 200) < 10 && Math.abs(h * height / 100 - 200) < 10, shape + " has its size")
  assert.ok(left * width / 100 >= edge, shape + " is beside the one before it")
  edge = left * width / 100 + w * width / 100
}
