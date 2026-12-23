// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

/** Where the list of requirements is. Each requirement's page is one level below it. */
export const REQUIREMENTS = "/knowledge/engineering/requirements/"
export const DESCRIPTION = "What afakt has to do, and why."

/** What the filter chooses. An empty list chooses everything. */
export interface Filter {
  q: string
  from: string[]
  part: string[]
  status: string[]
}
/** `part` is the path from the whole, such as "afakt/supervisor". */
export interface Row {
  text: string
  from: string[]
  part: string
  status: string
}

const plain = (text: string) => text.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase()

/** Any chosen value in a group matches, every group has to match, and so does every word. A part includes the parts inside it. */
export function matches(row: Row, { q, from, part, status }: Filter): boolean {
  const text = plain(row.text)
  return plain(q).split(/\s+/).every(word => text.includes(word)) &&
    (!from.length || from.some(kind => row.from.includes(kind))) &&
    (!part.length || part.some(path => `${row.part}/`.startsWith(`${path}/`))) &&
    (!status.length || status.includes(row.status))
}

export function read(search: string): Filter {
  const params = new URLSearchParams(search)
  return { q: params.get("q") ?? "", from: params.getAll("from"), part: params.getAll("part"), status: params.getAll("status") }
}

export function write({ q, ...groups }: Filter): string {
  const params = new URLSearchParams(q.trim() ? { q: q.trim() } : {})
  for (const [name, values] of Object.entries(groups)) for (const value of values) params.append(name, value)
  return params.size ? `?${params}` : ""
}
