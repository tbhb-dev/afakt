// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import starlight from "@astrojs/starlight"
import frontmatter from "@afakt/starlight-frontmatter"
import diagrams from "@afakt/starlight-d2"
import links from "@afakt/starlight-links"
import { parse } from "yaml"

export default {
  integrations: [starlight({
    title: "afakt",
    sidebar: [
      {
        label: "Contributing",
        items: [
          { label: "Architecture", items: [{ autogenerate: { directory: "contributing/architecture" } }] },
          { label: "Standards", items: [{ autogenerate: { directory: "contributing/standards" } }] },
        ],
      },
    ],
    plugins: [frontmatter, links(parse), diagrams],
  })],
}
