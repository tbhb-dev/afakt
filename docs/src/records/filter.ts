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
}

/** Any chosen value in a group matches, every group has to match, and so does every word. */
export function matches(row: Row, { q, chosen }: Filter): boolean {
  const text = fold(row.text)
  return fold(q).split(" ").every(word => text.includes(word)) &&
    Object.entries(chosen).every(([name, values]) => !values.length || values.some(value => row.values[name]?.includes(value)))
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
