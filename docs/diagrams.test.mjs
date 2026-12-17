// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import { parse } from "parse5"

const root = "docs/dist"
const page = root + "/contributing/architecture/06-runtime-view/index.html"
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
      assert.match(readFileSync(root + svg[key], "utf8"), /<svg .*data-d2-version=/)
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
