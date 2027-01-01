// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { readFileSync } from "node:fs"
import { fileURLToPath } from "node:url"
import { citationError, citationScanner, skipCitations, visitCitations } from "./citations.mjs"
import { citationNodes, referenceEntries, referenceNodes, text } from "./render.mjs"

function documentCitations(source, file, local) {
  const records = JSON.parse(readFileSync(new URL("../bibliography.json", import.meta.url), "utf8"))
  const byKey = new Map(records.map(record => [record.id, record]))
  const cited = new Set()
  return {
    collect(citations) {
      for (const { items } of citations) {
        for (const item of items) {
          if (!byKey.has(item.key)) throw new Error(citationError(source, file, item))
          cited.add(item.key)
        }
      }
    },
    replace(node, citations) {
      const available = local ? [...cited].map(key => byKey.get(key)) : records
      const result = []
      let end = 0
      for (const citation of citations) {
        if (citation.start > end) result.push(text(node.value.slice(end, citation.start)))
        result.push(...citationNodes(citation, available, local))
        end = citation.end
      }
      if (end < node.value.length) result.push(text(node.value.slice(end)))
      return result
    },
    references(markdown) {
      if (!local || !cited.size) return []
      const entries = referenceEntries([...cited].map(key => byKey.get(key)))
      return [{ type: "heading", depth: 2, children: [text("References")] }, ...referenceNodes(entries, markdown)]
    },
  }
}

export function satteriCitations({ source, fileURL, data }) {
  if (!source.includes("@")) return
  const file = fileURL ? fileURLToPath(fileURL) : "Markdown"
  const document = documentCitations(source, file, data.astro?.frontmatter?.bibliography !== false)
  const scanner = citationScanner(source)
  const found = []
  return {
    name: "bibliography",
    options: { position: true },
    html: scanner.html,
    text(node, ctx) {
      for (let parent = ctx.parent(node); parent; parent = ctx.parent(parent)) {
        if (skipCitations(parent)) return
      }
      const citations = scanner.text(node)
      if (!citations.length) return
      document.collect(citations)
      found.push([node, citations])
    },
    after(root, ctx) {
      for (const [node, citations] of found) ctx.replaceNode(node, document.replace(node, citations))
      const references = document.references(false)
      if (references.length) ctx.appendChild(root, references)
    },
  }
}

export default function markdownCitations(tree, { source, frontmatter, file }) {
  if (!source.includes("@")) return
  const document = documentCitations(source, file, frontmatter.bibliography !== false)
  const found = new Map()
  visitCitations(tree, source, (node, citations) => {
    document.collect(citations)
    found.set(node, citations)
  })
  function replace(node) {
    if (found.has(node)) return document.replace(node, found.get(node))
    if (node.children) node.children = node.children.flatMap(replace)
    return node
  }
  replace(tree)
  const references = document.references(true)
  if (!references.length) return
  // The HTML pipeline prints footnotes after the body. Keep their definitions last in the copy.
  const footnotes = tree.children.filter(node => node.type === "footnoteDefinition")
  tree.children = [...tree.children.filter(node => node.type !== "footnoteDefinition"), ...references, ...footnotes]
}
