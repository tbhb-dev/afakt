// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import starlight from "@astrojs/starlight"
import breadcrumbs from "@afakt/starlight-breadcrumbs"
import frontmatter from "@afakt/starlight-frontmatter"
import diagrams from "@afakt/starlight-d2"
import lightbox from "@afakt/starlight-lightbox"
import links from "@afakt/starlight-links"
import theme from "@afakt/starlight-theme"
import { parse } from "yaml"

export default {
  // Keep Starlight’s shared stylesheet linked on every built page.
  vite: { build: { cssCodeSplit: false } },
  integrations: [starlight({
    title: "afakt",
    customCss: ["@afakt/tokens/tokens.css"],
    // Pages opt in to previous and next links with `prev` and `next` in frontmatter.
    pagination: false,
    sidebar: [
      {
        label: "Contributing",
        collapsed: true,
        items: [
          { label: "Architecture", collapsed: true, items: [{ autogenerate: { directory: "contributing/architecture", collapsed: true } }] },
          { label: "Standards", collapsed: true, items: [{ autogenerate: { directory: "contributing/standards", collapsed: true } }] },
        ],
      },
      {
        label: "Reference",
        collapsed: true,
        items: [{ label: "Policies", collapsed: true, items: [{ autogenerate: { directory: "reference/policies", collapsed: true } }] }],
      },
    ],
    plugins: [frontmatter, links(parse), diagrams, theme, lightbox, breadcrumbs],
  })],
}
