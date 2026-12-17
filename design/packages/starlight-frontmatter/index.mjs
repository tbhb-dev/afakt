// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import fs from "node:fs"
import path from "node:path"

function generate({ config, updateConfig }) {
  // GitHub needs the Markdown heading. Starlight already renders the title.
  config.markdown.processor.options.mdastPlugins.push(() => ({
    name: "page-title",
    heading(node, ctx) {
      if (node.depth === 1) ctx.removeNode(node)
    },
  }))


  // Bazel symlinks inputs into the sandbox. Resolve generated files inside it.
  updateConfig({ vite: { resolve: { alias: { "@fields": path.resolve(".cache") } } } })
  const source = fs.existsSync("frontmatter.schema.json")
    ? "frontmatter.schema.json"
    : "../rules/docs/schemas/frontmatter.schema.json"
  const schema = JSON.parse(fs.readFileSync(source, "utf8"))
  const fields = Object.entries(schema.properties).map(([key, field]) => {
    const type = field.enum ? `z.enum(${JSON.stringify(field.enum)})`
      : field.type === "string" ? "z.string()" : "z.unknown()"
    return `${key}: ${type}${schema.required.includes(key) ? "" : ".optional()"}`
  })
  fs.mkdirSync(".cache", { recursive: true })
  fs.copyFileSync(source, ".cache/schema.json")
  fs.writeFileSync(".cache/fields.mjs",
    `import { z } from "astro/zod"
export default z.strictObject({
${fields.join(",\n")},
slug: z.string().optional()
})
`)
}

export default {
  name: "frontmatter",
  hooks: {
    "config:setup"({ addIntegration }) {
      addIntegration({ name: "frontmatter", hooks: { "astro:config:setup": generate } })
    },
  },
}
