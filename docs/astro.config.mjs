// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import react from "@astrojs/react"
import starlight from "@astrojs/starlight"
import asMarkdown from "@afakt/starlight-as-markdown"
import registry from "./src/markdown-components.mjs"
import breadcrumbs from "@afakt/starlight-breadcrumbs"
import frontmatter from "@afakt/starlight-frontmatter"
import diagrams from "@afakt/starlight-d2"
import lightbox from "@afakt/starlight-lightbox"
import links from "@afakt/starlight-links"
import theme from "@afakt/starlight-theme"
import { readdirSync } from "node:fs"
import { parse } from "yaml"
import scopeDesignCss from "./src/scope-design-css.mjs"

// Each folder under Components is a sidebar group. Starlight would label it with
// the folder name, so give it a sentence-case label instead.
const components = "development/design/components"
const componentGroups = readdirSync(new URL(`./src/content/docs/${components}/`, import.meta.url), { withFileTypes: true })
  .filter(entry => entry.isDirectory())
  .map(entry => entry.name)
  .sort()
  .map(name => ({
    label: name[0].toUpperCase() + name.slice(1).replaceAll("-", " "),
    collapsed: true,
    items: [{ autogenerate: { directory: `${components}/${name}`, collapsed: true } }],
  }))

export default {
  // Keep Starlight’s shared stylesheet linked on every built page.
  vite: {
    build: { cssCodeSplit: false },
    css: { postcss: { plugins: [scopeDesignCss()] } },
    // The design packages ship TypeScript sources, which Vite must transform.
    ssr: { noExternal: ["@afakt/ui", "@afakt/tokens"] },
  },
  integrations: [react(), starlight({
    title: "afakt",
    customCss: ["@afakt/tokens/tokens.css"],
    // Pages opt in to previous and next links with `prev` and `next` in frontmatter.
    pagination: false,
    sidebar: [
      {
        label: "Development",
        collapsed: true,
        items: [
          { label: "Architecture", collapsed: true, items: [{ autogenerate: { directory: "development/architecture", collapsed: true } }] },
          { label: "Standards", collapsed: true, items: [{ autogenerate: { directory: "development/standards", collapsed: true } }] },
          {
            label: "Design",
            collapsed: true,
            items: [
              { label: "Overview", slug: "development/design" },
              { label: "Design language", collapsed: true, items: [{ autogenerate: { directory: "development/design/design-language" } }] },
              { label: "Content engineering", collapsed: true, items: [{ autogenerate: { directory: "development/design/content-engineering", collapsed: true } }] },
              { label: "Data visualization", collapsed: true, items: [{ autogenerate: { directory: "development/design/data-visualization", collapsed: true } }] },
              { label: "Patterns", collapsed: true, items: [{ autogenerate: { directory: "development/design/patterns" } }] },
              { label: "Components", collapsed: true, items: [{ slug: components }, ...componentGroups] },
            ],
          },
        ],
      },
      {
        label: "Reference",
        collapsed: true,
        items: [{ label: "Policies", collapsed: true, items: [{ autogenerate: { directory: "reference/policies", collapsed: true } }] }],
      },
    ],
    routeMiddleware: "./src/design-tabs.ts",
    plugins: [
      frontmatter, links(parse), diagrams, theme, lightbox, breadcrumbs,
      asMarkdown({ origin: "https://docs.afakt.dev", registry }),
    ],
  })],
}
