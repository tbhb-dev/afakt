// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

export interface Ears {
  where?: string
  while?: string[]
  when?: string
  if?: string
  system: string
  shall: string
}

export const withArticle = (system: string) => (system === "afakt" ? system : `the ${system}`)

/** The sentence that a requirement's EARS parts make. Files hold only the parts, so the two can't differ. */
export function sentence({ system, shall, ...ears }: Ears): string {
  const lead = [
    ears.where && `where ${ears.where}`,
    ears.while && `while ${ears.while.join(" and ")}`,
    ears.when && `when ${ears.when}`,
    ears.if && `if ${ears.if}`,
  ].filter(Boolean)
  const main = `${ears.if ? "then " : ""}${withArticle(system)} shall ${shall}.`
  const text = [...lead, main].join(", ")
  return text.startsWith("afakt") ? text : text[0]!.toUpperCase() + text.slice(1)
}
