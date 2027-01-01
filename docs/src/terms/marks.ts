// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import type { DefaultTreeAdapterTypes as Html } from "parse5"
import { once } from "../records/once"
import { marker, namesOf, slugOf } from "./match"
import { load, type Term } from "./model"

const index = once(async () => {
  const { terms, aliases } = await load()
  const links = new Map([
    ...terms.map(term => [slugOf(term.href), slugOf(term.href)] as const),
    ...aliases.map(alias => [slugOf(alias.href), slugOf(alias.target.href)] as const),
  ])
  const notes: Record<string, string> = { draft: "Draft definition", retired: "Retired: don't use this word in new text." }
  // The order of card.ts: name, short forms, definition, the terms that it isn't, and a note on its state.
  const card = ({ data, shortForms, confusable }: Term) => [data.title, shortForms, data.description,
    confusable.map(other => [other.data.title, other.href]), notes[data["x-afakt-term-status"]] ?? ""]
  return { mark: marker(namesOf(terms, aliases), links), cards: new Map(terms.map(term => [slugOf(term.href), card(term)])) }
})

const skip = new Set(["/knowledge/terms/", "/knowledge/terms/drafts/"])

/** Marks the terms of one page, and returns the definitions that the page has to carry. */
export async function termMarks(path: string) {
  if (skip.has(path.endsWith("/") ? path : path + "/")) return undefined
  const { mark, cards } = await index()
  return (tree: Html.DocumentFragment) => {
    const used = mark(tree, path)
    if (!used.size) return ""
    const json = JSON.stringify(Object.fromEntries([...used].map(slug => [slug, cards.get(slug)])))
    return `<script type="application/json" data-term-cards>${json.replaceAll("<", "\\u003c")}</script>`
  }
}
