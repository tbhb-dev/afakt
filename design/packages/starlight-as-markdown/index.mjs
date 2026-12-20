// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { existsSync, readFileSync, readdirSync, writeFileSync } from "node:fs"
import { join } from "node:path"
import { fileURLToPath, pathToFileURL } from "node:url"
import { parse } from "parse5"
import { parse as yaml } from "yaml"
import { generateId, resolveLink } from "@afakt/starlight-links"
import { convert } from "./convert.mjs"

// Only consult HTML for the URLs Astro assigned to assets. Keep images with
// identical alt text in source order and exclude D2's generated pictures.
function assets(file) {
  const images = new Map()
  let tokens
  function visit(node) {
    const attrs = Object.fromEntries((node.attrs ?? []).map(a => [a.name, a.value]))
    if ("data-d2" in attrs) return
    if (node.tagName === "img") {
      const alt = attrs.alt ?? ""
      if (!images.has(alt)) images.set(alt, [])
      images.get(alt).push(attrs.src)
    }
    if (node.tagName === "a" && /\/tokens\.[\w-]+\.json$/.test(attrs.href)) tokens = attrs.href
    node.childNodes?.forEach(visit)
  }
  visit(parse(readFileSync(file, "utf8")))
  return (url, alt) => {
    const src = url === "tokenFile" ? tokens : images.get(alt ?? "")?.shift()
    if (src) return src
    if (/^(?:\/|\w+:)/.test(url)) return url
    throw new Error(file + ": no built asset for " + url)
  }
}

function build(config, dir, registry, origin) {
  const root = fileURLToPath(new URL("content/docs/", config.srcDir))
  for (const entry of readdirSync(root, { recursive: true })) {
    if (!/\.mdx?$/.test(entry)) continue
    const file = pathToFileURL(join(root, entry))
    const source = readFileSync(file, "utf8")
    const header = source.match(/^---\r?\n([\s\S]*?)\n---\s*/)
    const data = yaml(header[1])
    const id = generateId({ entry, data })
    const output = join(fileURLToPath(dir), id)
    const html = join(output, "index.html")
    if (!existsSync(html)) continue
    const page = new URL(join(config.base, id, "/"), config.site ?? origin)
    let lookup
    try {
      const result = convert(source.slice(header[0].length), {
        title: data.title, description: data.description, isMdx: entry.endsWith(".mdx"), registry,
        resolve: url => new URL(resolveLink(url, file, root, config.base, yaml) ?? url, page).href,
        diagram: url => readFileSync(new URL(url, file), "utf8"),
        image: (url, alt) => (lookup ??= assets(html))(url, alt),
      })
      writeFileSync(join(output, "index.md"), result)
    } catch (error) {
      throw new Error(entry + ": " + error.message, { cause: error })
    }
  }
}

export default function asMarkdown({ origin, registry } = {}) {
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
            "astro:build:done"({ dir }) { build(config, dir, registry, origin) },
          },
        })
      },
    },
  }
}

export { convert }
