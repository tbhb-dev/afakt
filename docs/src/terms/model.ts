// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { getCollection } from "astro:content"
import type { z } from "astro/zod"
import { once } from "../records/once"
import type { alias as aliasSchema, term as termSchema } from "./schema"

export const base = "/knowledge/terms/"
export const title = "Terms"
export const description = "Definitions of afakt's terms, with their short forms and other names."

type TermData = z.infer<typeof termSchema>
type AliasData = z.infer<typeof aliasSchema>
type Source = { title: string; href: string }
export type Term = {
  href: string; data: TermData; shortForms: string[]; formerNames: string[];
  confusable: Term[]; replacements: Term[]; derivations: Source[]
}
export type Alias = { href: string; data: AliasData; target: Term; replacements: Alias[] }
export const compareTitles = (a: string, b: string) => a.localeCompare(b, "en", { sensitivity: "base", numeric: true })
export const letter = (name: string) => /^[a-z]/i.test(name) ? name[0]!.toUpperCase() : "#"
export const areaLabel = (area: string) => area[0]!.toUpperCase() + area.slice(1).replaceAll("-", " ")
export const synonyms = (term: Term, state: string) => term.data["x-afakt-synonyms"].filter(name => name.status === state)

export const load = once(async () => {
  const entries = await getCollection("docs")
  const terms = new Map<string, Term>()
  const aliases = new Map<string, Alias>()
  const href = (id: string) => "/" + id + "/"
  const key = (id: string) => id.slice(base.length - 1) + ".md"
  const find = <T>(map: Map<string, T>, path: string) => {
    const row = map.get(path)
    if (!row) throw new Error("Missing term page " + path)
    return row
  }
  for (const { id, data } of entries) {
    if (!href(id).startsWith(base)) continue
    if (data.type === "Term") terms.set(key(id), {
      href: href(id), data, shortForms: [], formerNames: [], confusable: [], replacements: [], derivations: [],
    })
  }
  for (const { id, data } of entries) {
    if (href(id).startsWith(base) && data.type === "Term Alias") {
      const target = find(terms, data["x-afakt-relations"]["alias-of"][0]!)
      aliases.set(key(id), { href: href(id), data, target, replacements: [] })
      const names = data["x-afakt-alias-kind"] === "former-name" ? target.formerNames : target.shortForms
      names.push(data.title)
    }
  }
  for (const alias of aliases.values()) {
    alias.replacements = alias.data["x-afakt-relations"]["superseded-by"].map(path => find(aliases, path))
  }
  for (const term of terms.values()) {
    const relations = term.data["x-afakt-relations"]
    term.replacements = relations["superseded-by"].map(path => find(terms, path))
    for (const path of relations["distinct-from"]) {
      const other = find(terms, path)
      if (!term.confusable.includes(other)) term.confusable.push(other)
      if (!other.confusable.includes(term)) other.confusable.push(term)
    }
    term.derivations = relations["derived-from"].map(path => {
      if (path.startsWith("https://")) return { title: path, href: path }
      const relative = /^(\.|\.\.(\/\.\.)*)$/.test(path) ? path + "/index.md" : path
      const resolved = new URL(relative, "file://" + base).pathname
      const entry = entries.find(entry => "/" + entry.filePath?.replace(/^src\/content\/docs\//, "") === resolved)
      if (!entry) throw new Error("Missing derivation " + path)
      return { title: entry.data.title, href: href(entry.id) }
    })
  }
  const byTitle = (a: Term | Alias, b: Term | Alias) => compareTitles(a.data.title, b.data.title)
  for (const term of terms.values()) {
    term.shortForms.sort(compareTitles)
    term.formerNames.sort(compareTitles)
    term.confusable.sort(byTitle)
  }
  return { terms: [...terms.values()].sort(byTitle), aliases: [...aliases.values()].sort(byTitle) }
})
