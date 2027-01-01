// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { parseFragment } from "parse5"

export const keyPattern = "[A-Za-z0-9][A-Za-z0-9_-]*"
// The constitution uses the operator's GitHub handle in prose.
export const operatorHandle = "tbhb"
export const isWebURL = url => /^https?:\/\/[^\s]+$/i.test(url) && URL.canParse(url)
const token = new RegExp(
  "\\[(@[^\\]\\r\\n]+)\\]|(?<![\\p{L}\\p{M}\\p{N}_.+/@#%-])@(" + keyPattern + ")(?![\\w/-]|\\.\\w)", "gu",
)
const item = new RegExp("^\\s*@(" + keyPattern + ")(?:,\\s*(.+))?$")
const punctuation = /\\[\\[\]@&]|&(?:#[xX][a-fA-F0-9]{1,6}|#[0-9]{1,7}|[a-zA-Z][a-zA-Z0-9]+);|[\[\]@]/g

// Markdown removes escapes and decodes entities before a visitor sees text.
// Match the syntax characters in source order to retain their original offsets.
function sourceMarks(value, raw, offset) {
  const marks = []
  for (const match of raw.matchAll(punctuation)) {
    const literal = match[0]
    const char = literal.startsWith("&") ? parseFragment(literal).childNodes[0]?.value : literal.at(-1)
    if (["[", "]", "@"].includes(char)) marks.push({ char, literal: char === literal, offset: offset + match.index })
  }
  const positions = [...value.matchAll(/[\[\]@]/g)]
  if (positions.length !== marks.length || positions.some(([char], i) => char !== marks[i].char)) {
    return new Map()
  }
  return new Map(positions.map((match, i) => [match.index, marks[i]]))
}

function textCitations({ value, position }, source) {
  if (!position || !value.includes("@")) return []
  const { start, end } = position
  const marks = sourceMarks(value, source.slice(start.offset, end.offset), start.offset)
  return [...value.matchAll(token)].flatMap(match => {
    const [matched, cluster, key] = match
    if (key === operatorHandle) return []
    const start = match.index
    const end = start + matched.length
    if (!marks.get(start)?.literal || (cluster && !marks.get(end - 1)?.literal)) return []
    // A key also needs to start a token in source when Markdown split the text.
    if (!cluster && /[\p{L}\p{M}\p{N}_/@]/u.test(source[marks.get(start).offset - 1] ?? "")) return []
    let index = cluster ? start + 1 : start
    const items = (cluster ? cluster.split(";") : [matched]).map(value => {
      const at = marks.get(index + value.indexOf("@"))
      const parts = item.exec(value.trim())
      index += value.length + 1
      return at?.literal && parts && { key: parts[1], locator: parts[2], offset: at.offset }
    })
    return items.every(Boolean) ? [{ start, end, narrative: Boolean(key), items }] : []
  })
}

export const skipCitations = node => node.type === "link" || node.type === "linkReference" ||
  ((node.type === "mdxJsxTextElement" || node.type === "mdxJsxFlowElement") && ["a", "code", "pre"].includes(node.name))

export function citationScanner(source) {
  const tags = new Set()
  return {
    // Inline HTML in Markdown can make siblings that enclose the text of a link.
    html({ value }) {
      const tag = /^<(\/?)(a|code|pre)\b[^>]*>$/i.exec(value)
      if (!tag) return
      const name = tag[2].toLowerCase()
      if (tag[1]) tags.delete(name)
      else tags.add(name)
    },
    text(node) {
      return tags.size ? [] : textCitations(node, source)
    },
  }
}

export function citationError(source, file, { key, offset }) {
  const lines = source.slice(0, offset).split("\n")
  return file + ":" + lines.length + ":" + (lines.at(-1).length + 1) + ": unknown citation @" + key
}

export function visitCitations(tree, source, visit) {
  const scanner = citationScanner(source)
  function walk(node) {
    if (skipCitations(node)) return
    if (node.type === "html") scanner.html(node)
    if (node.type === "text") {
      const citations = scanner.text(node)
      if (citations.length) visit(node, citations)
    }
    node.children?.forEach(walk)
  }
  walk(tree)
}
