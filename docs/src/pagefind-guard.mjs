// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { existsSync } from "node:fs"
import { fileURLToPath } from "node:url"

// Pagefind's Node wrapper doesn't watch for its indexer process exiting. When
// the indexer crashes, Starlight's indexing step waits forever, Node runs out
// of work, and `astro build` exits 0 with no search index. Fail the build then.
export default function pagefindGuard() {
  let index
  return {
    name: "afakt-pagefind-guard",
    hooks: {
      "astro:config:done": ({ config }) => {
        index = new URL("pagefind/pagefind.js", config.outDir)
      },
      "astro:build:start": () => {
        process.on("exit", () => {
          if (process.exitCode || existsSync(index)) return
          console.error(`The build wrote no search index at ${fileURLToPath(index)}. Pagefind may have crashed.`)
          process.exitCode = 1
        })
      },
    },
  }
}
