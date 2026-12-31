// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { existsSync, readdirSync, readFileSync } from "node:fs"
import { basename, join, resolve } from "node:path"
import { fileURLToPath } from "node:url"
import { generateId, relativePath } from "@afakt/starlight-links"
import { attributes } from "@afakt/starlight-theme/status.mjs"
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
        const settings = (existsSync(file) ? parse(readFileSync(file, "utf8")) : null) ?? {}
        if (settings.hidden) return []
        const label = settings.label ?? folderLabel(entry.name)
        const order = settings.order ?? Infinity
        if (settings.link) {
          const link = `/${relativePath(root, path)}/`
          // These stay with their folder's entry, so they follow its link however the siblings sort.
          const pages = Object.entries(settings.pages ?? {}).map(([part, label]) => ({ label, link: `${link}${part}/` }))
          if (settings.group) {
            return [{ name: entry.name, order, item: { label, collapsed: true, items: [{ label: "Overview", link }, ...pages] } }]
          }
          // Starlight gives the name of a group this class, so a list of records looks like a section.
          return [{ name: entry.name, order, item: { label, link, attrs: { class: "large" } }, pages }]
        }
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
      let state
      try {
        ({ state } = attributes(data))
      } catch (error) {
        throw new Error(`${path}: ${error.message}`)
      }
      const slug = generateId({ entry: relativePath(root, path), data }) || "index"
      return [{
        name: entry.name.replace(/\.mdx?$/, ""),
        order: order ?? (/^index\.mdx?$/.test(entry.name) ? -Infinity : Infinity),
        item: {
          slug,
          ...(label === undefined ? {} : { label }),
          ...(state?.mark ? { badge: { text: state.label, class: "page-mark" } } : {}),
        },
      }]
    })
  }
  const sorted = items => items.sort((a, b) => a.order === b.order
    ? collator.compare(a.name, b.name)
    : a.order - b.order).flatMap(({ item, pages = [] }) => [item, ...pages])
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
              if (!["add", "change", "unlink"].includes(event) || relativePath(root, path).startsWith("../")) return
              if (!page.test(basename(path)) && basename(path) !== "_sidebar.yaml") return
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
