// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import starlight from "@astrojs/starlight"
import frontmatter from "@afakt/frontmatter"
import links from "@afakt/links"
import { parse } from "yaml"

export default {
  integrations: [starlight({
    title: "afakt",
    sidebar: [
      { label: "Architecture", items: [{ autogenerate: { directory: "architecture" } }] },
      { label: "Standards", items: [{ autogenerate: { directory: "reference/standards" } }] },
    ],
    plugins: [frontmatter, links(parse)],
  })],
}
