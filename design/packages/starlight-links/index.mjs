// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { readFileSync } from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"

// Both the loader and visitor use the same ID even before the target loads.
export function generateId({ entry, data }) {
  return data.slug ?? entry.replace(/\.mdx?$/, "").replace(/(^|\/)index$/, "")
}

export default function links(parse) {
  function setup({ config }) {
    const root = fileURLToPath(new URL("content/docs/", config.srcDir))
    config.markdown.processor.options.mdastPlugins.push(({ fileURL }) => ({
      name: "links",
      link(node, ctx) {
        if (/^(?:[a-z]+:|\/|#)/i.test(node.url)) return
        const url = new URL(node.url, fileURL)
        const file = fileURLToPath(url)
        const entry = path.relative(root, file)
        let href
        if (entry.startsWith("../") || entry.endsWith(".dsl")) {
          href = "https://github.com/tbhb-dev/afakt/blob/main/" +
            path.relative(path.resolve(".."), file)
        } else if (entry.endsWith(".md")) {
          const source = readFileSync(file, "utf8")
          const data = parse(source.split(/^---\s*$/m)[1])
          const id = generateId({ entry, data })
          href = path.posix.join(config.base, id, "/")
        } else return
        ctx.replaceNode(node, [{ ...node, url: href + url.search + url.hash }])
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
