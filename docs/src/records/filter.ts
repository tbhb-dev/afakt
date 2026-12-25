// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The filter of a catalog. The page's script uses it, so it can't import the records.

import { fold } from "../terms/filter.ts"

/** The values in each group, by the group's name in the address. */
type Values = Record<string, string[]>
/** A search, and what's chosen in each group. An empty list chooses everything. */
export interface Filter {
  q: string
  chosen: Values
}
export interface Row {
  text: string
  values: Values
  /** Messages that a line from a terminal can have in it. */
  messages?: string[]
}

/** Any chosen value in a group matches, every group has to match, and so does every word. */
export function matches(row: Row, { q, chosen }: Filter): boolean {
  const text = fold(row.text)
  return fold(q).split(" ").every(word => text.includes(word)) &&
    Object.entries(chosen).every(([name, values]) => !values.length || values.some(value => row.values[name]?.includes(value)))
}

/**
 * The rows that a search and the filters choose. A search of three words or more that no text matches, such as a pasted
 * line, chooses the rows that quote the longest message in it.
 */
export function matchingRows<T extends Row>(rows: T[], filter: Filter): T[] {
  const { q, chosen } = filter
  if (q.trim().split(/\s+/).length <= 2) return rows.filter(row => matches(row, filter))
  // The filters come last, so that they can't turn up a weaker match.
  let found = rows.filter(row => matches(row, { q, chosen: {} }))
  if (!found.length) found = quoting(rows, fold(q))
  return found.filter(row => matches(row, { q: "", chosen }))
}

function quoting<T extends Row>(rows: T[], query: string): T[] {
  // A message counts only as whole words, so that "timeout" isn't in "mytimeout".
  const has = (message: string) => new RegExp(`(?<![\\p{L}\\p{N}_])${message.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}(?![\\p{L}\\p{N}_])`, "u").test(query)
  const lengths = new Map(rows.map(row => [row, Math.max(0, ...(row.messages ?? []).map(fold).filter(has).map(({ length }) => length))]))
  const longest = Math.max(0, ...lengths.values())
  return longest ? rows.filter(row => lengths.get(row) === longest) : []
}

export function read(search: string, names: string[]): Filter {
  const params = new URLSearchParams(search)
  return { q: params.get("q") ?? "", chosen: Object.fromEntries(names.map(name => [name, params.getAll(name)])) }
}

export function write({ q, chosen }: Filter): string {
  const params = new URLSearchParams(q.trim() ? { q: q.trim() } : {})
  for (const [name, values] of Object.entries(chosen)) for (const value of values) params.append(name, value)
  return params.size ? `?${params}` : ""
}
