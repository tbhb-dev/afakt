// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { mkdir, writeFile } from "node:fs/promises"
import { fileURLToPath } from "node:url"
import * as pagefind from "pagefind"
import rank from "./pagefind-ranking.mjs"

// Pagefind 1.5.2 answers writeFiles while files may still be unwritten, and
// Starlight then kills it, which leaves them empty or cut short. So replace
// Starlight's indexing step with one that takes the files from Pagefind's memory
// and writes them in the build. Pagefind 1.6.0 flushes them itself
// (https://github.com/CloudCannon/pagefind/pull/1272), but it needs BMI2.
// This step and the search box ignore Starlight's `pagefind` option, so the site
// doesn't set it. pagefind-ranking.mjs decides the order of the results.
export default function writeSearchIndex(starlight) {
  // Starlight's hook does nothing but index. Stop if an upgrade changes that.
  if (!String(starlight.hooks["astro:build:done"]).includes("starlightPagefind")) {
    throw new Error("Starlight's astro:build:done hook changed. Review pagefind-index.mjs.")
  }
  starlight.hooks["astro:build:done"] = async ({ dir, logger }) => {
    try {
      const { index } = check(await pagefind.createIndex())
      const { page_count } = check(await index.addDirectory({ path: fileURLToPath(dir) }))
      const { files } = check(await index.getFiles())
      // pagefind.js comes last, because pagefind-guard.mjs takes it as the sign of a complete index.
      for (const { path, content } of rank(files)) {
        const file = new URL(`pagefind/${path}`, dir)
        await mkdir(new URL("./", file), { recursive: true })
        await writeFile(file, content)
      }
      logger.info(`Wrote the search index of ${page_count} HTML files.`)
    } finally {
      await pagefind.close()
    }
  }
  return starlight
}

function check(response) {
  if (response.errors.length > 0) throw new Error(`Pagefind failed: ${response.errors.join("; ")}`)
  return response
}
