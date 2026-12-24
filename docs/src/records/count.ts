// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The wording of the counts on the list of rules. The page's script uses it, so it can't import the records.

const counted = (count: number, one: string) => `${count} ${one}${count === 1 ? "" : "s"}`

/** What the list covers, and how many topics it leaves out. */
export const listNote = (rules: number, topics: number, remaining: number) =>
  `${counted(rules, "rule")} in ${counted(topics, "topic")}` +
  (remaining ? `, and ${counted(remaining, "topic")} with a page of ${remaining === 1 ? "its" : "their"} own` : "")

/** How many rules of the list the filter shows. */
export function filterStatus(shown: number, total: number) {
  if (shown === total) return `${counted(total, "rule")} in this list`
  if (shown) return `${shown} of the ${total} rules in this list`
  return total === 1 ? "The only rule in this list doesn't match" : `None of the ${total} rules in this list match`
}
