// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The filter of a catalog. The page's script uses it, so it can't import the records.

/** The values in each group, by the group's name in the address. */
type Values = Record<string, string[]>
/** A search, and what's chosen in each group. An empty list chooses everything. */
export interface Filter {
  q: string
  chosen: Values
}
export interface Row {
  /** What the row is called. A match in a name ranks before one elsewhere. */
  names: string[]
  text: string
  values: Values
  /** Messages that a line from a terminal can have in it. */
  messages?: string[]
  /** A row that only leads to another one, such as “See …”. It shows only while nothing is searched or chosen. */
  pointer?: boolean
}

// A phone types curly apostrophes and quotation marks, and the pages have straight ones.
export const fold = (value: string) =>
  value.normalize("NFKD").replace(/\p{M}/gu, "").replace(/[‘’]/g, "'").replace(/[“”]/g, '"').toLowerCase().replace(/[\s-]+/g, " ").trim()

/** How well a row matches a search: 0 is best, and -1 isn't a match. */
export function rank({ names, text }: Pick<Row, "names" | "text">, q: string): number {
  const wanted = fold(q)
  if (!wanted) return 0
  const folded = names.map(fold)
  const words = wanted.split(" ")
  if (folded.includes(wanted)) return 0
  if (folded.some(name => name.startsWith(wanted))) return 1
  if (folded.some(name => words.every(word => name.includes(word)))) return 2
  const all = folded.join(" ") + " " + fold(text)
  return words.every(word => all.includes(word)) ? 3 : -1
}

/** Any chosen value in a group matches, every group has to match, and so does every word. */
export function matches(row: Pick<Row, "text" | "values">, { q, chosen }: Filter): boolean {
  const text = fold(row.text)
  return fold(q).split(" ").every(word => text.includes(word)) &&
    Object.entries(chosen).every(([name, values]) => !values.length || values.some(value => row.values[name]?.includes(value)))
}

/** The rows that a search and the filters choose, the best match first. */
export function matchingRows<T extends Row>(rows: T[], filter: Filter): T[] {
  // A row that only quotes a message has no tier, and those rows keep the order of the list.
  const tier = (row: Row) => {
    const found = rank(row, filter.q)
    return found < 0 ? 4 : found
  }
  const active = filter.q.trim() !== "" || Object.values(filter.chosen).some(values => values.length > 0)
  return chosenRows(active ? rows.filter(({ pointer }) => !pointer) : rows, filter).toSorted((a, b) => tier(a) - tier(b))
}

/** Finds the words of a search in the text of a row, in any case, and with straight or curly quotation marks. */
export function wordPattern(q: string): RegExp {
  const words = fold(q).split(" ").filter(Boolean).sort((a, b) => b.length - a.length)
    .map(word => word.replace(/[.*+?^${}()|[\]\\]/g, "\\$&").replace(/'/g, "['‘’]").replace(/"/g, '["“”]'))
  return new RegExp(words.join("|") || "(?!)", "giu")
}

/** A search of three words or more that no text matches, such as a pasted line, chooses the rows that quote the longest message in it. */
function chosenRows<T extends Row>(rows: T[], filter: Filter): T[] {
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

/** The part of an address that keeps the filters. It never has the search. */
export function write(chosen: Filter["chosen"]): string {
  const params = new URLSearchParams()
  for (const [name, values] of Object.entries(chosen)) for (const value of values) params.append(name, value)
  return params.size ? `?${params}` : ""
}
