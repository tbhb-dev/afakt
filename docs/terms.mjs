// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { randomBytes } from "node:crypto"
import { dirname, join, normalize } from "node:path"
import { toString } from "mdast-util-to-string"
import gfm from "remark-gfm"
import markdown from "remark-parse"
import { unified } from "unified"
import { parse } from "yaml"

export const folder = "docs/src/content/docs/knowledge/terms/"
const parser = unified().use(markdown).use(gfm)
const alphabet = "0123456789abcdefghjkmnpqrstvwxyz"

export function newId() {
  const bytes = randomBytes(16)
  bytes.writeUIntBE(Date.now(), 0, 6)
  bytes[6] = (bytes[6] & 15) | 112
  bytes[8] = (bytes[8] & 63) | 128
  let value = BigInt("0x" + bytes.toString("hex"))
  let id = ""
  for (let i = 0; i < 26; i++, value >>= 5n) id = alphabet[Number(value & 31n)] + id
  return id
}

export const slug = title => title.normalize("NFKD").replace(/\p{M}/gu, "").toLowerCase()
  .replace(/['’]/g, "").replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "")

export function read(file, source) {
  if (file.endsWith(".yaml")) return { file, data: parse(source), links: [], text: "" }
  const header = /^---\r?\n([\s\S]*?)\r?\n---(?:\r?\n|$)/.exec(source)
  if (!header) throw new Error(file + ": missing frontmatter")
  const data = parse(header[1])
  const tree = parser.parse(source.slice(header[0].length))
  const definitions = new Map()
  const links = []
  const visit = (node, fn) => { fn(node); node.children?.forEach(child => visit(child, fn)) }
  visit(tree, node => {
    if (node.type === "definition" && !definitions.has(node.identifier)) definitions.set(node.identifier, node.url)
  })
  visit(tree, node => {
    if (node.type === "link") links.push(node.url)
    if (node.type === "linkReference") links.push(definitions.get(node.identifier))
  })
  return { file, data, links, text: tree.children.filter(node => node.type !== "definition").map(node => toString(node)).join("\n").trim() }
}


export function check(pages) {
  const failures = []
  const fail = (file, message) => failures.push(`${file}: ${message}`)
  const byFile = new Map(pages.map(page => [page.file, page]))
  const names = new Map(), ids = new Map(), distinctions = new Set()
  const isTerm = data => ["Term", "Term Alias"].includes(data.type)
  const targetPath = (file, path) => normalize(join(dirname(file), /^(\.|\.\.(\/\.\.)*)$/.test(path) ? join(path, "index.md") : path))
  const retired = data => data[`x-afakt-${data.type.toLowerCase().replaceAll(" ", "-")}-status`] === "retired"
  const target = (file, relation, path, type) => {
    const found = byFile.get(targetPath(file, path))
    if (![type].flat().includes(found?.data.type)) {
      fail(file, `${relation} names ${path}, which is ${found?.data.type ?? "missing"}. Name a ${[type].flat().join(" or a ")}.`)
      return
    }
    if (found.file === file) fail(file, `${relation} names this page itself`)
    return found
  }
  const claim = (file, name) => {
    const key = slug(name)
    const owner = names.get(key)
    if (owner) fail(file, `"${name}" is already a name in ${owner}`)
    else names.set(key, file)
  }
  for (const { file, data } of pages) {
    const inFolder = file.startsWith(folder)
    if (inFolder !== isTerm(data)) fail(file, "only Term and Term Alias pages belong in knowledge/terms/")
    const id = data["x-afakt-id"]
    if (isTerm(data) && !id) fail(file, `set x-afakt-id: ${newId()}`)
    if (id) {
      if (ids.has(id)) fail(file, `x-afakt-id duplicates ${ids.get(id)}; a new page takes ${newId()}`)
      else ids.set(id, file)
    }
    if (!isTerm(data)) continue
    const name = slug(data.title)
    if (!name || ["index", "drafts"].includes(name) || file !== folder + name + ".md") fail(file, `title gives ${name}.md; use a nonreserved slug and matching filename`)
    claim(file, data.title)
  }
  for (const { file, data, links, text } of pages.filter(page => isTerm(page.data))) {
    const relations = data["x-afakt-relations"] ?? {}
    const bodyLinks = links.map(path => targetPath(file, path.split("#")[0]))
    for (const path of relations["superseded-by"] ?? []) {
      const next = target(file, "superseded-by", path, data.type)
      if (next && retired(next.data)) fail(file, `${path} is retired too; name a live replacement`)
    }
    if (data.type === "Term") {
      for (const { label } of data["x-afakt-synonyms"] ?? []) claim(file, label)
      for (const path of relations["distinct-from"] ?? []) {
        const other = target(file, "distinct-from", path, "Term")
        if (!other) continue
        const pair = [file, other.file].sort().join("|")
        if (distinctions.has(pair)) fail(file, `distinct-from repeats the relation in ${path}`)
        distinctions.add(pair)
        if (!bodyLinks.includes(other.file)) fail(file, `link ${path} in the body and explain the distinction`)
      }
      for (const path of relations["derived-from"] ?? []) {
        if (!path.startsWith("https://")) target(file, "derived-from", path, ["RFC", "Web UI RFC"])
      }
      if (text.includes(data.description)) fail(file, "the body repeats the definition")
    } else {
      const path = relations["alias-of"]?.[0]
      const term = path && target(file, "alias-of", path, "Term")
      if (!term) {
        if (!path) fail(file, "set alias-of to a term")
        continue
      }
      if (bodyLinks.length !== 1 || bodyLinks[0] !== term.file) fail(file, "the body must link only to the term")
      if (text !== data.description) fail(file, "the body and description must be the same sentence")
      if (data["x-afakt-alias-kind"] !== "former-name" && retired(data) !== retired(term.data)) fail(file, `retirement must match ${path}`)
    }
  }
  return failures
}
