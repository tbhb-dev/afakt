// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import texts from "./texts.json" with { type: "json" }

type Piece = { readonly key: string; readonly before?: string; readonly between?: string; readonly after?: string; readonly bare?: string }

const pieces: Readonly<Record<string, readonly Piece[]>> = texts

/** The name of a system inside a sentence. */
export const withArticle = (system: string) => (system === "afakt" ? system : `the ${system}`)

/**
 * The text that the fields of a record make, by the pieces of its type in texts.json. Files hold only the fields, so the two can't differ.
 * `af kb query` has the same rules in internal/domain/kb/text.go, and //docs:record_text_test compares the two.
 */
export function text(type: string, data: object): string {
  let result = ""
  for (const { key, before = "", between = "", after = "", bare } of pieces[type] ?? []) {
    const field = key.split(".").reduce<any>((value, name) => value?.[name], data)
    const value = [field].flat().filter(item => typeof item === "string").join(between)
    if (!value) continue
    const lead = value === bare ? "" : before
    result += (result ? lead : lead.charAt(0).toUpperCase() + lead.slice(1)) + value + after
  }
  return result
}
