// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

/** How a requirement says where it comes from. It's the name that `docs/cue/relations.cue` gives to `derived-from`. */
export const COMES_FROM = "Comes from"

type Target = { url: string; name: string } | { collection: string; id: string }

/** What a link in the record at `file` leads to: a web page, or an entry of a collection. */
export function target(file: string, link: string): Target | undefined {
  if (link.startsWith("https://")) return { url: link, name: link.slice("https://".length).replace(/\/$/, "") }
  const path = new URL(link, `file:///${file}`).pathname
  const [, collection, id] = /^\/src\/(\w+)\/(.+)\.(?:yaml|mdx?)$/.exec(path) ?? []
  if (!collection) return
  return collection === "content" ? { collection: "docs", id: id!.replace(/^docs\//, "").replace(/\/index$/, "") } : { collection, id: id! }
}
