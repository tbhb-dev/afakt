// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { existsSync, readdirSync, statSync } from "node:fs"
import { fileURLToPath } from "node:url"

// Pagefind's Node wrapper doesn't watch for its indexer process exiting. When
// the indexer crashes, Starlight's indexing step waits forever, Node runs out
// of work, and `astro build` exits 0 with no search index. Some builds also leave
// empty files in the index, and search can't load it. Fail the build in both cases.
export default function pagefindGuard() {
  let index
  return {
    name: "afakt-pagefind-guard",
    hooks: {
      "astro:config:done": ({ config }) => {
        index = new URL("pagefind/", config.outDir)
      },
      "astro:build:start": () => {
        process.on("exit", () => {
          if (process.exitCode) return
          const script = new URL("pagefind.js", index)
          if (!existsSync(script)) {
            console.error(`The build wrote no search index at ${fileURLToPath(script)}. Pagefind may have crashed.`)
            process.exitCode = 1
            return
          }
          const empty = readdirSync(index, { recursive: true }).filter(name => statSync(new URL(name, index)).size === 0)
          if (empty.length === 0) return
          console.error(`The build wrote empty search files: ${empty.join(", ")}. Build again.`)
          process.exitCode = 1
        })
      },
    },
  }
}
