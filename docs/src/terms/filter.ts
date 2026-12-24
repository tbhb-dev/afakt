// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

export type Row = { names: string[]; text: string; areas: string[] }

export const fold = (value: string) =>
  value.normalize("NFKD").replace(/\p{M}/gu, "").toLowerCase().replace(/[\s-]+/g, " ").trim()

export function rank(row: Row, query: string, areas: string[]) {
  if (areas.length && !areas.some(area => row.areas.includes(area))) return -1
  const wanted = fold(query)
  if (!wanted) return 0
  const names = row.names.map(fold)
  const words = wanted.split(" ")
  if (names.includes(wanted)) return 0
  if (names.some(name => name.startsWith(wanted))) return 1
  if (names.some(name => words.every(word => name.includes(word)))) return 2
  const all = names.join(" ") + " " + fold(row.text)
  return words.every(word => all.includes(word)) ? 3 : -1
}
