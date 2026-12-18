// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import { inflateSync } from "node:zlib"
import { renderPlan } from "@afakt/starlight-d2"
import { light, dark } from "@afakt/tokens/values"
import { parse } from "parse5"

const palettes = { light, dark }
const hash = values => renderPlan("v1", "a -> b", [], values).hash
for (const [mode, values] of Object.entries(palettes)) {
  const changed = { ...values, "docs.diagram.n1": values["docs.diagram.b6"] }
  assert.notEqual(hash({ ...palettes, [mode]: changed }), hash(palettes))
  const padded = { ...values, "docs.diagram.padding": values["space.32"] }
  assert.notEqual(hash({ ...palettes, [mode]: padded }), hash(palettes))
}

const root = "docs/dist"
const page = root + "/contributing/architecture/06-runtime-view/index.html"
const labels = []

function attrs(node) {
  return Object.fromEntries(node.attrs.map(({ name, value }) => [name, value]))
}

// D2 assigns opaque CSS family names. Read the embedded WOFF name table.
function fontNames(encoded) {
  const font = Buffer.from(encoded, "base64")
  assert.equal(font.toString("ascii", 0, 4), "wOFF")
  for (let i = 0; i < font.readUInt16BE(12); i++) {
    const entry = 44 + i * 20
    if (font.toString("ascii", entry, entry + 4) !== "name") continue
    const start = font.readUInt32BE(entry + 4)
    const length = font.readUInt32BE(entry + 8)
    const table = font.subarray(start, start + length)
    return (length < font.readUInt32BE(entry + 12) ? inflateSync(table) : table).toString("latin1")
  }
  assert.fail("Missing WOFF name table")
}

function checkStyles(diagram, values) {
  const names = [...diagram.matchAll(/font-woff;base64,([\w+/=]+)/g)].map(match => fontNames(match[1]))
  for (const face of ["Regular", "Bold"]) {
    assert.ok(names.some(name => name.includes("IBMPlexSans-" + face)), face)
  }
  const pixels = value => Math.round(parseFloat(value) * (value.endsWith("rem") ? 16 : 1))
  const stroke = pixels(values["docs.diagram.stroke-width"])
  const radius = pixels(values["docs.diagram.corner"])
  const shape = pixels(values["docs.diagram.shape-label"].fontSize)
  const edge = pixels(values["docs.diagram.connection-label"].fontSize)
  assert.match(diagram, new RegExp(`<rect [^>]*rx="${radius}"[^>]*style="stroke-width:${stroke};`))
  assert.match(diagram, new RegExp(`<path [^>]*class="connection [^>]*style="stroke-width:${stroke};`))
  assert.match(diagram, new RegExp(`<text [^>]*font-size:${shape}px">(AgentDispatcher|guest)<`))
  assert.match(diagram, new RegExp(`<text [^>]*font-size:${edge}px">(queued request|vsock)<`))
  // D2 expands bounds by half the outline on each side, rounded outward.
  const margin = pixels(values["docs.diagram.padding"]) + Math.ceil(stroke / 2)
  assert.ok(diagram.includes(`viewBox="-${margin} -${margin} `))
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
      checkStyles(diagram, palettes[theme])
      const slots = new Set()
      for (const [, slot, color] of diagram.matchAll(/\.(?:fill|stroke)-([A-Z]+\d+)\{(?:fill|stroke):([^}]+)}/g)) {
        assert.equal(color, palettes[theme]["docs.diagram." + slot.toLowerCase()], theme + " " + slot)
        slots.add(slot)
      }
      for (const slot of ["N1", "N7", "B1", "B6"]) assert.ok(slots.has(slot), slot)
      assert.equal(readFileSync(root + png[key]).subarray(0, 8).toString("hex"), "89504e470d0a1a0a")
    }
  }
  for (const child of node.childNodes ?? []) check(child)
}

check(parse(readFileSync(page, "utf8")))
assert.deepEqual(labels, [
  "AgentDispatcher queues a request for AgentLauncher",
  "The guest dials the host over vsock",
])
