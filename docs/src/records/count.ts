// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The wording of the pages of rules. The list's script uses it, so it can't import the records.

const counted = (count: number, one: string, many = `${one}s`) => `${count} ${count === 1 ? one : many}`

export const verificationLabel = { test: "Program", inspection: "Review" } as const

/** How many entries the page of rule drafts has. */
export const draftsNote = (entries: number) => counted(entries, "entry", "entries")

/** What follows the link to the rule drafts. Without a number, the build doesn't know it. */
export const draftsSentence = (entries?: number) => entries === undefined
  ? " lists the rules that wait for a confirmation."
  : ` lists ${draftsNote(entries)} that ${entries === 1 ? "waits" : "wait"} for a confirmation.`

/** What the list covers. */
export const listNote = (rules: number, topics: number) =>
  `${counted(rules, "rule")} in ${counted(topics, "topic")}`

/** How many rules of the list the filter shows. */
export function filterStatus(shown: number, total: number) {
  if (shown === total) return `${counted(total, "rule")} in this list`
  if (shown) return `${shown} of the ${total} rules in this list`
  return total === 1 ? "The only rule in this list doesn't match" : `None of the ${total} rules in this list match`
}
