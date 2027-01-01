// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { satteri } from "@astrojs/markdown-satteri"
import react from "@astrojs/react"
import starlight from "@astrojs/starlight"
import asMarkdown from "@afakt/starlight-as-markdown"
import breadcrumbs from "@afakt/starlight-breadcrumbs"
import frontmatter from "@afakt/starlight-frontmatter"
import diagrams from "@afakt/starlight-d2"
import lightbox from "@afakt/starlight-lightbox"
import links from "@afakt/starlight-links"
import theme from "@afakt/starlight-theme"
import sidebar from "@afakt/starlight-sidebar"
import { parse } from "yaml"
import { satteriCitations } from "./src/bibliography/transform.mjs"
import inlineDiagrams from "./src/inline-diagrams.mjs"
import pagefindGuard from "./src/pagefind-guard.mjs"
import writeSearchIndex from "./src/pagefind-index.mjs"
import scopeDesignCss from "./src/scope-design-css.mjs"

const terms = {
  name: "terms",
  hooks: {
    "config:setup"({ config, updateConfig, addRouteMiddleware }) {
      updateConfig({ components: { ...config.components, MarkdownContent: "./src/components/TermContent.astro" } })
      addRouteMiddleware({ entrypoint: "./src/terms/middleware.ts", order: "post" })
    },
  },
}

export default {
  // Keep Starlight’s shared stylesheet linked on every built page.
  vite: {
    build: { cssCodeSplit: false },
    css: { postcss: { plugins: [scopeDesignCss()] } },
    // The design packages ship TypeScript sources, which Vite must transform.
    // Vite resolves the token file's ?url import after dependency optimization.
    optimizeDeps: { exclude: ["@afakt/tokens"] },
    ssr: { noExternal: ["@afakt/ui", "@afakt/tokens"] },
  },
  markdown: { processor: satteri({ features: { definitionList: true }, mdastPlugins: [satteriCitations] }) },
  integrations: [react(), inlineDiagrams(), pagefindGuard(), writeSearchIndex(starlight({
    title: "afakt",
    customCss: ["@afakt/tokens/tokens.css", "./src/diagram.css"],
    // Pages opt in to previous and next links with `prev` and `next` in frontmatter.
    pagination: false,
    routeMiddleware: ["./src/design-tabs.ts", "./src/page-dates.ts"],
    plugins: [
      frontmatter, links(parse), diagrams(parse), theme, lightbox, breadcrumbs, sidebar, terms,
      asMarkdown({ registry: "./src/markdown-components.mjs", transform: "./src/bibliography/transform.mjs" }),
    ],
  }))],
}
