// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A page shows a diagram as an image, where D2's links do nothing. This lays links
// over the image, at the places of the boxes in the rendered SVG.

import fs from "node:fs"
import { fileURLToPath, pathToFileURL } from "node:url"
import { resolveLink } from "@afakt/starlight-links"
import { parseFragment } from "parse5"

const attributes = node => Object.fromEntries((node.attrs ?? []).map(({ name, value }) => [name, value]))
const escape = text => text.replaceAll("&", "&amp;").replaceAll('"', "&quot;").replaceAll("<", "&lt;")
const words = node => node.nodeName === "#text" ? node.value : (node.childNodes ?? []).map(words).join("")

// Collects the outermost elements of one kind.
function find(node, tag, found = []) {
  for (const child of node.childNodes ?? []) {
    if (child.tagName === tag) found.push(child)
    else find(child, tag, found)
  }
  return found
}

// D2 writes paths with these commands only, all absolute. The control points of a
// curve are close enough to its edge for a place to click.
function path(data, dx, dy, xs, ys) {
  for (const [, command, rest] of data.matchAll(/([A-DF-Za-df-z])([^A-DF-Za-df-z]*)/g)) {
    const values = rest.split(/[\s,]+/).filter(Boolean).map(Number)
    if (command === "H") xs.push(...values.map(x => x + dx))
    else if (command === "V") ys.push(...values.map(y => y + dy))
    else if ("MLC".includes(command)) values.forEach((value, i) => i % 2 ? ys.push(value + dy) : xs.push(value + dx))
    else if (command !== "Z") throw new Error("Unknown path command in a D2 shape: " + command)
  }
}

// The points of every shape below a node. Text has no size in an SVG, so it adds none.
function measure(node, dx, dy, xs, ys) {
  for (const child of node.childNodes ?? []) {
    const attrs = attributes(child)
    const [, mx = 0, my = 0] = /^translate\(([-\d.]+)[ ,]+([-\d.]+)\)$/.exec(attrs.transform) ?? []
    const x = dx + Number(mx)
    const y = dy + Number(my)
    const number = name => Number(attrs[name] ?? 0)
    if (child.tagName === "g") {
      measure(child, x, y, xs, ys)
    } else if (["rect", "image", "svg"].includes(child.tagName)) {
      xs.push(x + number("x"), x + number("x") + number("width"))
      ys.push(y + number("y"), y + number("y") + number("height"))
    } else if (child.tagName === "ellipse") {
      xs.push(x + number("cx") - number("rx"), x + number("cx") + number("rx"))
      ys.push(y + number("cy") - number("ry"), y + number("cy") + number("ry"))
    } else if (child.tagName === "polygon") {
      attrs.points.trim().split(/[\s,]+/).forEach((value, i) => (i % 2 ? ys : xs).push(Number(value) + (i % 2 ? y : x)))
    } else if (child.tagName === "path") {
      path(attrs.d, x, y, xs, ys)
    }
  }
}

// The links of a rendered diagram, each with its box in percent of the image.
export function linkBoxes(svg) {
  // Most diagrams have no link, and parsing an SVG with its fonts costs time.
  if (!/<a[\s>]/.test(svg)) return []
  // The outer SVG sets the image's size. The one inside it sets where the shapes are.
  const [drawing] = find(find(parseFragment(svg), "svg")[0], "svg")
  const [left, top, width, height] = attributes(drawing).viewBox.split(" ").map(Number)
  const percent = value => Number((100 * value).toFixed(3))
  return find(drawing, "a").map(link => {
    const { href } = attributes(link)
    const xs = []
    const ys = []
    measure(link, 0, 0, xs, ys)
    if (!xs.length) throw new Error(`link "${href}": only a box can have a link, not a connection or a "text" shape`)
    const x = Math.min(...xs)
    const y = Math.min(...ys)
    return {
      href,
      label: find(link, "text").map(words).join(" ").trim(),
      left: percent((x - left) / width),
      top: percent((y - top) / height),
      width: percent((Math.max(...xs) - x) / width),
      height: percent((Math.max(...ys) - y) / height),
    }
  })
}

// A link is written like one in the Markdown of the file that holds the diagram.
function target(value, file, { root, base, parse }) {
  if (/^(?:[a-z]+:|\/|#)/i.test(value)) return { url: value, name: value }
  const from = pathToFileURL(file)
  const to = fileURLToPath(new URL(value, from))
  if (!fs.existsSync(to)) throw new Error(`link "${value}": there's no file ${to}`)
  const url = resolveLink(value, from, root, base, parse)
  if (!url) throw new Error(`link "${value}": the site has no page for ${to}`)
  const front = /\.mdx?$/.test(to) && fs.readFileSync(to, "utf8").split(/^---\s*$/m)[1]
  return { url, name: (front && parse(front)?.title) || url }
}

// The HTML of the links over a diagram, from the diagram's file and its rendered SVG.
export function overlay(svg, file, site) {
  return linkBoxes(svg).map(({ href, label, left, top, width, height }) => {
    const { url, name } = target(href, file, site)
    const style = `position:absolute;left:${left}%;top:${top}%;width:${width}%;height:${height}%`
    return `<a href="${escape(url)}" aria-label="${escape(label ? label + ": " + name : name)}" style="${style}"></a>`
  })
}
