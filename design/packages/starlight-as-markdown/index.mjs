// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { existsSync, readFileSync, readdirSync, writeFileSync } from "node:fs"
import { availableParallelism } from "node:os"
import { basename, dirname, join } from "node:path"
import { fileURLToPath, pathToFileURL } from "node:url"
import { Worker } from "node:worker_threads"
import { parse, parseFragment } from "parse5"
import { parse as yaml, stringify } from "yaml"
import { copyLink, generateId, resolveLink } from "@afakt/starlight-links"
import { convert } from "./convert.mjs"

const attributes = node => Object.fromEntries((node.attrs ?? []).map(({ name, value }) => [name, value]))

// Find the URLs that Astro assigned to assets. Keep images with identical alt text
// in source order and exclude D2's generated pictures.
function assets(file, page) {
  let images
  let tokens
  function visit(node) {
    const attrs = attributes(node)
    if ("data-d2" in attrs) return
    if (node.tagName === "img") {
      const alt = attrs.alt ?? ""
      if (!images.has(alt)) images.set(alt, [])
      images.get(alt).push(attrs.src)
    }
    if (node.tagName === "a" && /\/tokens\.[\w-]+\.json$/.test(attrs.href)) tokens = attrs.href
    node.childNodes?.forEach(visit)
  }
  return (url, alt) => {
    if (!images) {
      images = new Map()
      visit(page())
    }
    const src = url === "tokenFile" ? tokens : images.get(alt ?? "")?.shift()
    if (src) return src
    if (/^(?:\/|\w+:)/.test(url)) return url
    throw new Error(file + ": no built asset for " + url)
  }
}

const text = value => ({ type: "text", value })
const paragraph = children => ({ type: "paragraph", children })
const list = items => ({
  type: "list", spread: false, children: items.map(children => ({ type: "listItem", spread: false, children })),
})
const inside = node => node.childNodes.flatMap(toMarkdown)

function unknown({ nodeName, parentNode }) {
  throw new Error(`can't convert <${nodeName}> in <${parentNode.nodeName}> to Markdown`)
}

function elements(node, ...names) {
  return node.childNodes.filter(child => {
    if (child.nodeName === "#text" && !child.value.trim()) return false
    return names.includes(child.nodeName) || unknown(child)
  })
}

// One value stays on the line of its name. Several values get a list of their own.
function row(node) {
  const [name, ...values] = elements(node, "dt", "dd").map(inside)
  return values.length === 1
    ? [paragraph([...name, text(": "), ...values[0]])]
    : [paragraph([...name, text(":")]), list(values.map(value => [paragraph(value)]))]
}

const converters = {
  "#text": ({ value }) => text(value.replace(/\s+/g, " ")),
  a: node => ({ type: "link", url: attributes(node).href, children: inside(node) }),
  dl: node => list(elements(node, "div").map(row)),
  h2: node => ({ type: "heading", depth: 2, children: inside(node) }),
  p: node => paragraph(inside(node)),
  section: node => elements(node, "dl", "h2", "p", "ul").map(toMarkdown),
  span: inside,
  ul: node => list(elements(node, "li").map(item => [paragraph(inside(item))])),
}

function toMarkdown(node) {
  return (converters[node.nodeName] ?? unknown)(node)
}

// The blocks that a component marked with data-markdown, before and after the page's own text.
export function marked(html) {
  const before = []
  const after = []
  let blocks = before
  function visit(node) {
    const attrs = attributes(node)
    if (attrs.class?.split(" ").includes("sl-markdown-content")) blocks = after
    else if ("data-markdown" in attrs) blocks.push(toMarkdown(node))
    else node.childNodes?.forEach(visit)
  }
  visit(html)
  return { before: before.flat(), after: after.flat() }
}

// A link starts at the root, so that it works on any site that serves the build.
export function address(url, page) {
  if (/^(?:[a-z][a-z\d+.-]*:|\/\/|#)/i.test(url)) return url
  const { pathname, search, hash } = new URL(url, new URL(page, "https://docs.invalid"))
  return copyLink(pathname + search + hash)
}

// The page's status and date, from the row below its title. This parses that one tag, not the page.
function shown(html) {
  const tag = /<[a-z][^<>]*\sdata-attributes="[^<>]*>/.exec(html)
  if (tag) return JSON.parse(attributes(parseFragment(tag[0]).childNodes[0])["data-attributes"])
}

function attributed(copy, html) {
  const found = shown(html)
  if (!found) return copy
  const fields = stringify(found, { lineWidth: 0 })
  return copy.replace("\n---\n", () => "\n" + fields + "---\n")
}

// Writes the copy of one content page, and returns its path. An entry without a page has none.
export function copyPage(entry, { root, dir, base }, registry, transform) {
  const file = pathToFileURL(join(root, entry))
  const source = readFileSync(file, "utf8")
  const header = source.match(/^---\r?\n([\s\S]*?)\n---\s*/)
  const data = yaml(header[1])
  const id = generateId({ entry, data })
  const output = join(dir, id)
  const html = join(output, "index.html")
  if (!existsSync(html)) return
  const page = join(base, id, "/")
  try {
    // Parse the built page only if it has something to take from it, and then only once.
    const built = readFileSync(html, "utf8")
    let tree
    const parsed = () => (tree ??= parse(built))
    const body = source.slice(header[0].length)
    const result = convert(body, {
      title: data.title, description: data.description, isMdx: entry.endsWith(".mdx"), registry,
      transform: transform && (tree => transform(tree, { source: body, frontmatter: data, file: entry })),
      ...(built.includes("data-markdown") ? marked(parsed()) : {}),
      resolve: url => address(resolveLink(url, file, root, base, yaml) ?? url, page),
      diagram: url => readFileSync(new URL(url, file), "utf8"),
      image: assets(html, parsed),
    })
    const copy = join(output, "index.md")
    writeFileSync(copy, attributed(result, built))
    return copy
  } catch (error) {
    throw new Error(entry + ": " + error.message, { cause: error })
  }
}

// Each page is converted alone, so each processor takes its share of them. One thread
// would need more time for this than all other steps after the pages.
function inThreads(entries, site, modules) {
  const count = Math.min(availableParallelism(), entries.length)
  return Promise.all(Array.from({ length: count }, (_, at) => new Promise((done, failed) => {
    const workerData = { entries: entries.filter((_, i) => i % count === at), site, modules }
    new Worker(new URL("./copies.mjs", import.meta.url), { workerData })
      .once("message", done)
      .once("error", failed)
      .once("exit", code => failed(new Error("A thread of the Markdown copies ended with code " + code)))
  })))
}

async function build(config, dir, { registry, transform }) {
  const site = { root: fileURLToPath(new URL("content/docs/", config.srcDir)), dir: fileURLToPath(dir), base: config.base }
  const entries = readdirSync(site.root, { recursive: true }).filter(entry => /\.mdx?$/.test(entry))
  const moduleURL = path => path && new URL(path, config.root).href
  const written = new Set((await inThreads(entries, site, { registry: moduleURL(registry), transform: moduleURL(transform) })).flat())
  // Astro routes write the other copies, and their pages show a status and a date too.
  for (const entry of readdirSync(site.dir, { recursive: true })) {
    const file = join(site.dir, entry)
    if (basename(entry) !== "index.md" || written.has(file)) continue
    writeFileSync(file, attributed(readFileSync(file, "utf8"), readFileSync(join(dirname(file), "index.html"), "utf8")))
  }
}

// Module paths are relative to the project. The transform receives the parsed page before component expansion.
export default function asMarkdown({ registry, transform } = {}) {
  return {
    name: "starlight-as-markdown",
    hooks: {
      "config:setup"({ addIntegration, addRouteMiddleware }) {
        addRouteMiddleware({ entrypoint: "@afakt/starlight-as-markdown/middleware", order: "post" })
        let config
        addIntegration({
          name: "starlight-as-markdown",
          hooks: {
            "astro:config:done"(context) { config = context.config },
            "astro:build:done": ({ dir }) => build(config, dir, { registry, transform }),
          },
        })
      },
    },
  }
}

export { convert }
export { writeMarkdown } from "./convert.mjs"
