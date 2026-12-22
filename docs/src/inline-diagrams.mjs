// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Puts `![description](./name.diagram.svg)` into the page as markup. An SVG in an
// <img> can't read the page's design tokens, so it couldn't follow the theme toggle.
// diagram.css styles the classes that these files use.

import { readFileSync } from "node:fs"

const escape = text => text.replaceAll("&", "&amp;").replaceAll('"', "&quot;").replaceAll("<", "&lt;")

export function inline(svg, description) {
  if (!description?.trim()) throw new Error("A diagram needs a description")
  const markup = svg.slice(svg.indexOf("<svg")).trim()
  // Markdown ends an HTML block at a blank line.
  if (/\n\s*\n/.test(markup)) throw new Error("A diagram can't have blank lines")
  return `<span class="diagram" tabindex="0" role="img" aria-label="${escape(description)}">${markup}</span>`
}

export default () => ({
  name: "inline-diagrams",
  hooks: {
    "astro:config:setup"({ config }) {
      config.markdown.processor.options.mdastPlugins.push(({ fileURL }) => ({
        name: "inline-diagrams",
        image(node, ctx) {
          if (!/^\.\.?\/.*\.diagram\.svg$/.test(node.url)) return
          ctx.replaceNode(node, { type: "html", value: inline(readFileSync(new URL(node.url, fileURL), "utf8"), node.alt) })
        },
      }))
    },
  },
})
