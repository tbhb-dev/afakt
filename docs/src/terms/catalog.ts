// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { status } from "@afakt/starlight-theme/status.mjs"
import type { InlinePart } from "../records/inline"
import { areaLabel, compareTitles, letter, synonyms, type Alias, type Term } from "./model"

const plain = (value: string) => ({ kind: "text" as const, value })
const link = (href: string, label: string): InlinePart => ({ kind: "link", href, label: [plain(label)] })
const stateLabel = (state: string) => status("Term", state).label

function termRow(term: Term) {
  const state = term.data["x-afakt-term-status"]
  const labels = (kind: string) => synonyms(term, kind).map(name => name.label)
  const also = [...term.shortForms, ...labels("admitted")]
  const deprecated = labels("deprecated")
  const named = (start: string, names: string[]) => names.length ? [`${start}: ${names.join(", ")}`] : []
  return {
    href: term.href,
    title: term.data.title,
    names: [...also, ...term.formerNames, ...deprecated],
    text: [
      [plain(term.data.description)],
      ...term.replacements.map(next => [plain("Use "), link(next.href, next.data.title), plain(" instead.")]),
    ],
    badge: status("Term", state),
    facts: [term.data.tags.map(areaLabel).join(", "), ...named("Also", also), ...named("Formerly", term.formerNames), ...named("Don't use", deprecated)],
    part: "",
    values: { area: term.data.tags, status: [state] },
  }
}

/** A short form or a former name, which leads to its term. */
const aliasRow = ({ href, data, target }: Alias) => ({
  href,
  title: data.title,
  text: [[plain(data["x-afakt-alias-kind"] === "former-name" ? "Now called " : "See "), link(target.href, target.data.title)]],
  facts: [],
  part: "",
  values: {},
  pointer: true,
})

/** What the shared catalog shows for the list of terms: the filters, and a section for each letter. */
export function termCatalog(terms: Term[], aliases: Alias[]) {
  const entries = [...terms, ...aliases].sort((a, b) => compareTitles(a.data.title, b.data.title))
  return {
    groups: [
      { name: "area", label: "Area", text: areaLabel },
      { name: "status", label: "Status", text: stateLabel },
    ],
    sections: [...Map.groupBy(entries, ({ data }) => letter(data.title))].map(([title, entries]) => ({
      path: `${title}:`, level: 2, title,
      rows: entries.map(entry => "target" in entry ? aliasRow(entry) : termRow(entry)),
    })),
  }
}
