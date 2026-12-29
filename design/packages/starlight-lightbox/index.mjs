// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { readdir, readFile, writeFile } from "node:fs/promises"
import { join } from "node:path"
import { fileURLToPath } from "node:url"
import { defaultTreeAdapter as tree, parse, serialize } from "parse5"

function attr(node, key) {
  return node?.attrs?.find(item => item.name === key)?.value
}

// Work on the final HTML so Astro has resolved asset URLs and D2 has assembled pictures.
function linkImages(parent, content = false) {
  let changed = false
  for (const node of parent.childNodes ?? []) {
    const classes = attr(node, "class")?.split(/\s+/) ?? []
    if (classes.includes("no-lightbox") || ["a", "button"].includes(node.tagName)) continue
    const picture = node.tagName === "picture"
    if (!content || (!picture && node.tagName !== "img")) {
      if (linkImages(node, content || classes.includes("sl-markdown-content"))) changed = true
      continue
    }
    const image = picture ? node.childNodes.find(child => child.tagName === "img") : node
    if (attr(image, "class")?.split(/\s+/).includes("no-lightbox")) continue
    const svg = picture && node.childNodes.find(child => attr(child, "type") === "image/svg+xml")
    const href = attr(svg, "data-light") || attr(image, "src")
    if (!href || !["http:", "https:", "data:"].includes(URL.parse(href, "https://docs.invalid")?.protocol)) continue
    const link = tree.createElement("a", node.namespaceURI, [
      { name: "href", value: href },
      { name: "data-lightbox", value: "" },
    ])
    tree.insertBefore(parent, link, node)
    tree.detachNode(node)
    tree.appendChild(link, node)
    changed = true
  }
  return changed
}

export default {
  name: "starlight-lightbox",
  hooks: {
    "config:setup"({ addIntegration, updateConfig, config }) {
      updateConfig({ customCss: [...(config.customCss ?? []), "@afakt/starlight-lightbox/dialog.css"] })
      addIntegration({
        name: "starlight-lightbox",
        hooks: {
          "astro:config:setup"({ injectScript }) {
            injectScript("page", 'import "@afakt/starlight-lightbox/client"')
          },
          async "astro:build:done"({ dir }) {
            const root = fileURLToPath(dir)
            for (const file of await readdir(root, { recursive: true })) {
              if (!file.endsWith(".html")) continue
              const path = join(root, file)
              const html = await readFile(path, "utf8")
              // Parsing costs much time, and most pages have nothing to link.
              if (!/<(img|image|picture)[\s/>]/i.test(html)) continue
              const page = parse(html)
              if (linkImages(page)) await writeFile(path, serialize(page))
            }
          },
        },
      })
    },
  },
}
