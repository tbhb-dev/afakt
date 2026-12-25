// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The tests of the built site see no dates, because only the published site has them.
// So this one renders the title of a page by itself, with a small list of dates.

import assert from "node:assert/strict"
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from "node:fs"
import { join, resolve } from "node:path"
import { experimental_AstroContainer as AstroContainer } from "astro/container"
import { getViteConfig } from "astro/config"
import { createServer } from "vite"

const root = mkdtempSync(join(process.env.TEST_TMPDIR, "site-"))
mkdirSync(join(root, "src"))
copyFileSync("docs/src/page-dates.ts", join(root, "src/page-dates.ts"))
symlinkSync(resolve("docs/node_modules"), join(root, "node_modules"))
writeFileSync(join(root, "page-dates.json"), '{"a/index.md": "2026-12-03"}\n')

const config = await getViteConfig({ root, server: { middlewareMode: true }, logLevel: "error" }, { root, configFile: false })({ command: "serve", mode: "test" })
const server = await createServer({ ...config, configFile: false })
try {
  const { onRequest } = await server.ssrLoadModule("/src/page-dates.ts")
  const { default: PageTitle } = await server.ssrLoadModule("@afakt/starlight-theme/PageTitle.astro")
  const container = await AstroContainer.create()
  async function title(page) {
    const starlightRoute = { entry: { filePath: "src/content/docs/" + page, data: { title: "A", type: "Reference", status: "stable" } } }
    await onRequest({ locals: { starlightRoute } }, () => {})
    return container.renderToString(PageTitle, { props: { inBand: true }, locals: { starlightRoute } })
  }
  const dated = await title("a/index.md")
  assert.match(dated, /<dt[^>]*>Updated<\/dt>\s*<dd[^>]*><time datetime="2026-12-03"[^>]*>Dec 3, 2026<\/time>/)
  // The Markdown copies read this.
  assert.match(dated, /data-attributes="[^"]*updated&quot;:&quot;2026-12-03&quot;/)
  const plain = await title("b.md")
  assert.match(plain, /Stable/)
  assert.doesNotMatch(plain, /Updated|updated|<time/)
} finally {
  await server.close()
  rmSync(root, { recursive: true, force: true })
}
