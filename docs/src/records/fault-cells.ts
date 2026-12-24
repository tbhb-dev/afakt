// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// How the frontmatter of a fault reads in a table. //docs:faults_test compares each
// page's own table with these, so this file imports nothing from Astro.

export const word = (value: string) => (value[0]!.toUpperCase() + value.slice(1)).replaceAll("-", " ")

export function criticality(data: { "x-afakt-fault-severity": number; "x-afakt-fault-criticality": number }) {
  const score = data["x-afakt-fault-criticality"]
  return `${score}${data["x-afakt-fault-severity"] === 4 || score >= 6 ? ", critical" : ""}`
}

export const tested = (data: { "x-afakt-tests": { shows: string }[] }) =>
  [...new Set(data["x-afakt-tests"].map(({ shows }) => word(shows)))].sort().join(", ") || "No"
