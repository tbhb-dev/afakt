// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A link to a file or folder on GitHub names an exact commit. A branch or a tag can move,
// and then the link shows something other than what its writer read.

import assert from "node:assert/strict"
import { readdirSync, readFileSync } from "node:fs"
import { basename, join } from "node:path"

const file = /https?:\/\/(?:www\.)?(?:github\.com\/[^/\s]+\/[^/\s]+\/(?:blob|tree|raw|blame|edit)|raw\.githubusercontent\.com\/[^/\s]+\/[^/\s]+)\/([^/\s)>"'?#]+)[^\s)>"']*/gi

/** Each unpinned link in the text, with its line. */
function unpinned(text) {
  return text.split("\n").flatMap((line, i) => [...line.matchAll(file)]
    .filter(([, ref]) => !/^[0-9a-f]{40}$/.test(ref))
    .map(([url]) => ({ line: i + 1, url })))
}

const sha = "8d741a5de7ff4191bf97d57b9f54c2f6d4a15585"
for (const [text, count] of [
  [`resource: https://github.com/a/b/blob/${sha}/un.h`, 0],
  [`[one](https://github.com/a/b/blob/${sha}/c.md#L1-L3) and https://raw.githubusercontent.com/a/b/${sha}/c.md`, 0],
  ["https://github.com/a/b, https://github.com/a/b/pull/1 and https://github.com/a/b/releases/tag/v1", 0],
  ["resource: https://github.com/a/b/blob/main/un.h", 1],
  ["https://github.com/a/b/blob/v1.2.3/c.md", 1],
  [`https://github.com/a/b/blob/${sha.slice(0, 12)}/c.md`, 1],
  ["https://github.com/a/b/tree/main and https://raw.githubusercontent.com/a/b/main/c.md", 2],
]) assert.equal(unpinned(text).length, count, text)

const root = "docs/src"
const files = readdirSync(root, { recursive: true }).filter(name => basename(name) !== "_sidebar.yaml" && /\.(mdx?|yaml)$/.test(name))
assert.ok(files.length, `No pages under ${root}`)
for (const name of files) {
  for (const { line, url } of unpinned(readFileSync(join(root, name), "utf8"))) {
    console.error(`${join(root, name)}:${line}: ${url} doesn't name an exact commit. Press y on the GitHub page to get that link. For a file in this repository, use a relative link.`)
    process.exitCode = 1
  }
}
