// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { plugins } from "@citation-js/core"
import "@citation-js/plugin-csl"
import { parseFragment, serialize } from "parse5"
import { isWebURL } from "./citations.mjs"

export const bibliographyPath = "/knowledge/bibliography/"
export const title = "Bibliography"
export const description = "Sources for the knowledge base."
export const referenceId = key => "ref-" + key
export const text = value => ({ type: "text", value })
const link = (url, value) => ({ type: "link", url, children: [text(value)] })

function inline(node) {
  if (node.nodeName === "#text") return text(node.value)
  const children = node.childNodes.flatMap(inline)
  const url = node.attrs.find(attr => attr.name === "href")?.value
  node.attrs = []
  switch (node.tagName) {
    case "a":
      if (!isWebURL(url)) throw new Error("Invalid CSL link: " + url)
      node.attrs.push({ name: "href", value: url })
      return { type: "link", url, children }
    case "i": return { type: "emphasis", children }
    case "b": return { type: "strong", children }
    case "sup":
    case "sub":
    case "span": return children
    default: throw new Error("Unexpected CSL output: " + node.tagName)
  }
}

/** @returns {{id: string, html: string, children: unknown[]}[]} */
export function referenceEntries(records) {
  if (!records.length) return []
  const options = { template: "apa", format: "html", hyperlinks: true, asEntryArray: true }
  return plugins.output.format("bibliography", records, options).map(([key, html]) => {
    const entry = parseFragment(html).childNodes.find(node => node.tagName === "div")
    const children = entry.childNodes.flatMap(inline)
    return { id: referenceId(key), html: serialize(entry), children }
  })
}

export function referenceNodes(entries, markdown) {
  return entries.flatMap(({ id, children }) => [
    ...(markdown ? [{ type: "html", value: '<a id="' + id + '"></a>' }] : []),
    { type: "paragraph", data: { hProperties: { id } }, children },
  ])
}

export function citationNodes(citation, records, local) {
  const nodes = citation.items.map(({ key: id, locator }) => {
    const entry = citation.narrative
      ? { citationItems: [{ id }], properties: { mode: "composite", noteIndex: 0 } }
      : [{ id, ...(locator ? { suffix: ", " + locator } : {}) }]
    const others = records.filter(record => record.id !== id).map(record => record.id)
    const citationsPost = others.length ? [others] : undefined
    let label = plugins.output.format("citation", records, { template: "apa", entry, citationsPost })
    const authors = records.find(record => record.id === id).author
    if (citation.narrative && authors?.length === 2) label = label.replace(" & ", " and ")
    return link((local ? "" : bibliographyPath) + "#" + referenceId(id), citation.narrative ? label : label.slice(1, -1))
  })
  if (citation.narrative) return nodes
  return [text("("), ...nodes.flatMap((node, i) => i ? [text("; "), node] : [node]), text(")")]
}
