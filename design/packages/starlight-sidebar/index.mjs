// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { existsSync, readdirSync, readFileSync } from "node:fs"
import { join, relative, resolve } from "node:path"
import { fileURLToPath } from "node:url"
import { generateId } from "@afakt/starlight-links"
import { parse } from "yaml"

const page = /^(?!_).*\.mdx?$/
const collator = new Intl.Collator("en")

function folderLabel(name) {
  return name.replaceAll("-", " ").replace(/^(\d+ )?./, prefix => prefix.toUpperCase())
}

export function buildSidebar(root) {
  function entries(dir) {
    return readdirSync(dir, { withFileTypes: true }).flatMap(entry => {
      const path = join(dir, entry.name)
      if (entry.isDirectory()) {
        const file = join(path, "_sidebar.yaml")
        const settings = existsSync(file) ? parse(readFileSync(file, "utf8")) : {}
        if (settings.hidden) return []
        const label = settings.label ?? folderLabel(entry.name)
        const order = settings.order ?? Infinity
        if (settings.link) return [{ name: entry.name, order, item: { label, link: `/${relative(root, path)}/` } }]
        const children = entries(path)
        if (!children.length) return []
        if (settings.flatten) return children
        return [{
          name: entry.name,
          order,
          item: { label, collapsed: true, items: sorted(children) },
        }]
      }
      if (!page.test(entry.name)) return []
      const frontmatter = /^---\r?\n([\s\S]*?)\r?\n---(?:\r?\n|$)/.exec(readFileSync(path, "utf8"))
      if (!frontmatter) throw new Error(`${path}: missing frontmatter`)
      const data = parse(frontmatter[1])
      const { label, order, hidden } = data.sidebar ?? {}
      if (hidden) return []
      const slug = generateId({ entry: relative(root, path), data }) || "index"
      return [{
        name: entry.name.replace(/\.mdx?$/, ""),
        order: order ?? (/^index\.mdx?$/.test(entry.name) ? -Infinity : Infinity),
        item: { slug, ...(label === undefined ? {} : { label }) },
      }]
    })
  }
  const sorted = items => items.sort((a, b) => a.order === b.order
    ? collator.compare(a.name, b.name)
    : a.order - b.order).map(({ item }) => item)
  return sorted(entries(root))
}

export default {
  name: "starlight-sidebar",
  hooks: {
    "config:setup"({ astroConfig, command, updateConfig, addIntegration }) {
      const root = resolve(fileURLToPath(new URL("content/docs/", astroConfig.srcDir)))
      const sidebar = buildSidebar(root)
      updateConfig({ sidebar })
      if (command !== "dev") return

      // Astro restarts when a registered watch file changes. Relay changes
      // in the tree to this watched path, including newly added files.
      addIntegration({
        name: "starlight-sidebar-watch",
        hooks: {
          "astro:config:setup"({ addWatchFile }) {
            addWatchFile(root)
          },
          "astro:server:setup"({ server, logger }) {
            const previous = JSON.stringify(sidebar)
            server.watcher.on("all", (event, path) => {
              if (!["add", "change", "unlink"].includes(event) || !path.startsWith(root + "/")) return
              if (!page.test(path.split("/").at(-1)) && !path.endsWith("/_sidebar.yaml")) return
              try {
                if (JSON.stringify(buildSidebar(root)) !== previous) server.watcher.emit("change", root)
              } catch (error) {
                // Editors can briefly leave a page or its settings incomplete.
                logger.warn(String(error))
              }
            })
          },
        },
      })
    },
  },
}
