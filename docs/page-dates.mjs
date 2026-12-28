// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Writes docs/page-dates.json, a map from each docs page to the day of its last change in Git.
// The jobs that publish the site run this before they build. Without the file, the site shows no dates.

import { execFileSync } from "node:child_process"
import { existsSync, readFileSync, writeFileSync } from "node:fs"

const folder = "docs/src/content/docs/"
const list = ".git-blame-ignore-revs"
const git = (...args) => execFileSync("git", args, { encoding: "utf8", maxBuffer: 1 << 30 })

const [root, shallow] = git("rev-parse", "--show-toplevel", "--is-shallow-repository").split("\n")
if (shallow !== "false") {
  console.error("This checkout is shallow, so the pages would get wrong dates. Run `git fetch --unshallow`, or set `fetch-depth: 0` for actions/checkout.")
  process.exit(1)
}
process.chdir(root)
const ignored = new Set(existsSync(list) ? readFileSync(list, "utf8").match(/^[0-9a-f]{40}/gm) : [])

const files = git("ls-tree", "-r", "-z", "--name-only", "HEAD", folder).split("\0").filter(path => /\.mdx?$/.test(path))
// The page of today that each path belongs to, at the commit that the loop below has reached.
const pages = new Map(files.map(path => [path, path]))
const newest = new Map()
// Changes of paths without a page: a deleted page, or an old path that the loop hasn't seen move yet.
const loose = new Map()
function change(path, time) {
  const [times, key] = pages.has(path) ? [newest, pages.get(path)] : [loose, path]
  times.set(key, Math.max(time, times.get(key) ?? 0))
}

// Newest first, and no commit before its children. For a merge, --remerge-diff lists only what someone
// changed in it by hand. So a merge of main into a branch gives no date to the pages that main changed.
const log = git("-c", "core.quotePath=false", "-c", "log.showSignature=false", "log", "--date-order", "--remerge-diff",
  "--name-status", "-M", "-l0", "--format=%H %ct", "--", folder)
let time
for (const line of log.split("\n")) {
  const commit = /^([0-9a-f]{40}) (\d+)$/.exec(line)
  if (commit) time = ignored.has(commit[1]) ? 0 : Number(commit[2])
  const [status, path, moved] = line.split("\t")
  if (!path) continue
  if (time && status !== "R100") change(moved ?? path, time)
  if (moved && pages.has(moved)) {
    pages.set(path, pages.get(moved))
    pages.delete(moved)
    // A branch can still change the old path after main moved the page.
    if (loose.has(path)) change(path, loose.get(path))
  }
  // Before that, the path was another page's.
  if (status === "A") loose.delete(path)
}

const dates = [...newest].map(([path, time]) => [path.slice(folder.length), new Date(time * 1000).toISOString().slice(0, 10)])
writeFileSync("docs/page-dates.json", JSON.stringify(Object.fromEntries(dates.sort()), null, 2) + "\n")
console.log(`Wrote the dates of ${dates.length} pages to docs/page-dates.json.`)
