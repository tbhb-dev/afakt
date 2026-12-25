// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// How the frontmatter of a fault reads in a table. //docs:faults_test compares each
// page's own table with these, so this file imports nothing from Astro.

export const word = (value: string) => (value[0]!.toUpperCase() + value.slice(1)).replaceAll("-", " ")

type Scores = { "x-afakt-fault-severity": number; "x-afakt-fault-criticality": number }

export const critical = (data: Scores) => data["x-afakt-fault-severity"] === 4 || data["x-afakt-fault-criticality"] >= 6
export const criticality = (data: Scores) => `${data["x-afakt-fault-criticality"]}${critical(data) ? ", critical" : ""}`

export const tested = (data: { "x-afakt-tests": { shows: string }[] }) =>
  [...new Set(data["x-afakt-tests"].map(({ shows }) => word(shows)))].sort().join(", ") || "No"
