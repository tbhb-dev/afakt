// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { readFileSync } from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"

// A path between two files as an address needs it, with forward slashes on Windows too.
export function relativePath(from, to, paths = path) {
  return paths.relative(from, to).replaceAll(paths.sep, "/")
}

// Both the loader and visitor use the same ID even before the target loads.
export function generateId({ entry, data }) {
  return data.slug ?? entry.replace(/\.mdx?$/, "").replace(/(^|\/)index$/, "")
}

// Many links name the same file, so this parses each text once. No caller changes the result.
const parsed = new Map()
function fields(text, parse) {
  if (!parsed.has(text)) parsed.set(text, parse(text))
  return parsed.get(text)
}

// A part of an object is shown on that object's page. The part's record says which object that is.
function owner(file, parse) {
  return path.posix.basename(fields(readFileSync(file, "utf8"), parse)["x-afakt-relations"]["part-of"][0], ".yaml")
}

// The page of a system is below that of the system it's part of. The page of the whole is the index.
function systemPath(file, parse) {
  const [up] = fields(readFileSync(file, "utf8"), parse)["x-afakt-relations"]?.["part-of"] ?? []
  return up ? path.posix.join(systemPath(path.resolve(path.dirname(file), up), parse), path.basename(file, ".yaml")) : ""
}

export function resolveLink(value, fileURL, root, base, parse) {
  if (/^(?:[a-z]+:|\/|#)/i.test(value)) return
  const url = new URL(value, fileURL)
  const file = fileURLToPath(url)
  const entry = relativePath(root, file)
  let href
  // These records are YAML files outside the docs folder. A requirement, a system and an object have a page. A part of an object has an anchor on the object's page, and a need and a constraint have one on a list.
  const [, record, name] = /^\.\.\/\.\.\/(requirements|needs|objects|relationships|calls-to-action|attributes|constraints|systems)\/(.+)\.yaml$/.exec(entry) ?? []
  const [, area, topic] = /^\.\.\/\.\.\/rules\/(engineering|design)\/(.+)\.yaml$/.exec(entry) ?? []
  if (area) {
    href = path.posix.join(base, "knowledge", area, "rules", topic, "/")
  } else if (record === "requirements") {
    href = path.posix.join(base, "knowledge/engineering/requirements", name, "/")
  } else if (record === "systems") {
    href = path.posix.join(base, "knowledge/engineering/systems", systemPath(file, parse), "/")
  } else if (record === "needs") {
    href = path.posix.join(base, "knowledge/product/needs", "/") + "#" + name
  } else if (record === "objects") {
    href = path.posix.join(base, "knowledge/product/objects", name, "/")
  } else if (["relationships", "calls-to-action", "attributes"].includes(record)) {
    href = path.posix.join(base, "knowledge/product/objects", owner(file, parse), "/") + "#" + record + "-" + name
  } else if (record === "constraints") {
    href = path.posix.join(base, "knowledge/engineering/constraints", "/") + "#" + name
  } else if (entry.startsWith("../") || entry.endsWith(".dsl")) {
    href = "https://github.com/tbhb-dev/afakt/blob/main/" +
      relativePath(path.resolve(".."), file)
  } else if (/\.mdx?$/.test(entry)) {
    const source = readFileSync(file, "utf8")
    const data = fields(source.split(/^---\s*$/m)[1], parse)
    const id = generateId({ entry, data })
    href = path.posix.join(base, id, "/")
  } else return
  return href + url.search + url.hash
}

// The address of a page becomes that of its Markdown copy. Assets, other sites, and anchors stay as they are.
export function copyLink(href) {
  return href.replace(/^(\/(?!\/)(?:[^?#]*\/)?)(?=[?#]|$)/, "$1index.md")
}

export default function links(parse) {
  function setup({ config }) {
    const root = fileURLToPath(new URL("content/docs/", config.srcDir))
    config.markdown.processor.options.mdastPlugins.push(({ fileURL }) => ({
      name: "links",
      link(node, ctx) {
        const url = resolveLink(node.url, fileURL, root, config.base, parse)
        if (url) ctx.replaceNode(node, [{ ...node, url }])
      },
    }))
  }

  return {
    name: "links",
    hooks: {
      "config:setup"({ addIntegration }) {
        addIntegration({ name: "links", hooks: { "astro:config:setup": setup } })
      },
    },
  }
}
