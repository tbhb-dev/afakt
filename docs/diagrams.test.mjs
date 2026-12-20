// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { readFileSync, readdirSync } from "node:fs"
import { renderPlan } from "@afakt/starlight-d2"
import { light, dark } from "@afakt/tokens/values"
import { parse } from "parse5"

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
