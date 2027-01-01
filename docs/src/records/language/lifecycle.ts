// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import records from "./phases.json"
import paths from "./lifecycle.json"

// The checked traces supply order and successors. Group names only place
// phases in the diagram. Never use the order of JSON object properties.
type Variation = Partial<Record<"description" | "input" | "output" | "effect" | "failure", string>>
export const phases: Record<string, Omit<typeof records.entry, "constraint" | "execution" | "example"> & {
  example: typeof records.entry.example & Variation & { cases?: Record<string, Variation> }
  constraint: string | null
  execution: { input: string; output: string; failure: string; state?: string; effect?: string }
}> = records

export const groups: Record<string, string[]> = {}
export const next: Record<string, Set<string>> = {}
for (const path of Object.values(paths)) {
  path.forEach(({ phase }, index) => {
    const group = groups[phases[phase].group] ??= []
    if (!group.includes(phase)) group.push(phase)
    const targets = next[phase] ??= new Set()
    if (path[index + 1]) targets.add(path[index + 1].phase)
  })
}

export { paths }
