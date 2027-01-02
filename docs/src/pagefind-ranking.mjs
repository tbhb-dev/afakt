// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { gunzipSync } from "node:zlib"
import { fold } from "./records/filter.ts"

// How much a match counts, by the start of the page's address. Any other page counts 1.
const FACTORS = {
  // The manual of the contributors' tool stands before "/manual/", because the first start that fits wins.
  "/manual/reference/commands/af/": 1,
  "/manual/": 3.5,
  "/knowledge/engineering/rules/": 3.5,
  "/knowledge/engineering/requirements/": 0.5,
  // Needs and constraints are catalog records, ranked below manual and prose pages.
  "/knowledge/engineering/constraints/": 0.5,
  "/knowledge/product/needs/": 0.5,
  // The source of a schema repeats a name such as "exec" many times over, which would put it before the pages about it.
  "/knowledge/engineering/schemas/": 0.1,
}

// The search box loads pagefind.js and shows the results in the order that it returns.
// So Pagefind's own script moves to pagefind-engine.js, and this one puts its results in order.
const script = (names, factors) => `import { options as configure, search as find } from "./pagefind-engine.js"
export * from "./pagefind-engine.js"
const fold = ${fold}
const names = new Map(${JSON.stringify(names)})
const factors = new Map(${JSON.stringify(factors)})
// Starlight passes ranking numbers of its own, which find fewer answers than Pagefind's defaults.
export const options = ({ ranking, ...others } = {}) =>
  configure({ basePath: new URL("./", import.meta.url).href, ...others })
export async function search(term, options) {
  const found = await find(term, options)
  if (options?.sort) return found
  const exact = names.get(fold(term ?? "")) ?? []
  // The pages with that name come first, in their order.
  const score = result => {
    const at = exact.indexOf(result.id)
    return at < 0 ? result.score * (factors.get(result.id) ?? 1) : Number.MAX_VALUE / (at + 1)
  }
  found?.results.sort((a, b) => score(b) - score(a))
  return found
}
`

// Takes the files of a Pagefind index, and returns them with the ranking added.
export default function rank(files) {
  for (const name of ["pagefind.js", "pagefind-entry.json"]) {
    if (!files.some(({ path }) => path === name)) throw new Error(`Pagefind index has no ${name}.`)
  }
  const names = new Map()
  const factors = []
  let fragments = 0
  for (const { path, content } of files) {
    const id = /^fragment\/(.+)\.pf_fragment$/.exec(path)?.[1]
    if (!id) continue
    fragments++
    const { url, meta } = JSON.parse(gunzipSync(content).toString().replace(/^pagefind_dcd/, ""))
    for (const name of JSON.parse(meta.names ?? "[]").map(fold)) {
      const others = names.get(name) ?? []
      // A term explains its word, so it comes before a record with the same name.
      names.set(name, url.startsWith("/knowledge/terms/") ? [id, ...others] : [...others, id])
    }
    const start = Object.keys(FACTORS).find(start => url.startsWith(start))
    if (start) factors.push([id, FACTORS[start]])
  }
  if (fragments === 0) throw new Error("Pagefind index has no fragments.")
  return [
    ...files.map(({ path, content }) => ({ path: path === "pagefind.js" ? "pagefind-engine.js" : path, content })),
    { path: "pagefind.js", content: script([...names], factors) },
  ]
}
