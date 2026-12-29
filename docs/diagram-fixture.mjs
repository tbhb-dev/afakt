// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Renders Markdown with the diagram plugin, for a site that has only the given files.

import { mkdirSync, mkdtempSync, writeFileSync } from "node:fs"
import { dirname, join } from "node:path"
import { pathToFileURL } from "node:url"
import diagrams from "@afakt/starlight-d2"
import { satteri } from "@astrojs/markdown-satteri"
import { parse } from "yaml"

export async function fixtureSite(files) {
  const src = mkdtempSync(join(process.env.TEST_TMPDIR, "site-"))
  const at = name => join(src, "content/docs", name)
  for (const [name, text] of Object.entries(files)) {
    mkdirSync(dirname(at(name)), { recursive: true })
    writeFileSync(at(name), text)
  }
  const processor = satteri()
  let integration
  diagrams(parse).hooks["config:setup"]({ addIntegration: added => integration = added, updateConfig() {} })
  integration.hooks["astro:config:setup"]({
    command: "dev",
    config: { srcDir: pathToFileURL(src + "/"), base: "/", markdown: { processor } },
    createCodegenDir: () => pathToFileURL(src + "/codegen/"),
    updateConfig() {},
  })
  const renderer = await processor.createRenderer({ syntaxHighlight: false }, {})
  const render = async name => (await renderer.render(files[name], { fileURL: pathToFileURL(at(name)) })).code
  return { render, at }
}
