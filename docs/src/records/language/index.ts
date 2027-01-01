// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import call from "./call.json"
import end from "./return.json"
import trace from "./trace.json"
import cue from "./steps.cue?raw"
import redex from "./repair.rkt?raw"

export { trace, cue, redex }
export const graph = "/knowledge/engineering/architecture/workflow-engine/"
export const base = graph + "language/"
export const lead = "Explore the proposed workflow language through a patch repair. Inspect the fields, follow a checked example and compare a retry with a new visit."
export const rules = [
  ["INV-002", "A route stays in its graph. The graph checker must resolve each destination.", "check-the-definition"],
  ["INV-009", "Continuing as new preserves visit and attempt budgets. The repair trace alone cannot test recovery.", "check-execution-and-recovery"],
  ["INV-011", "Names and string comparisons are case-sensitive. Changing the case can change the destination.", "check-the-definition"],
]
export const links = [
  ["Follow the repair graph", "abstract-syntax/#example-repair-cycle"],
  ["Compare guard placement", "control-flow/#example-publish"],
  ["Check the execution rules", "dynamic-semantics/"],
]
const description = ["string", "Give the reader a short explanation of the step.", "optional"]
const notes: Record<string, string[]> = {
  description,
  use: ["object", "Choose the operation before execution."],
  operation: ["string", "Name the operation the service provides. Its contract defines the inputs and results."],
  retry: ["object", "Limit attempts within each visit.", "optional"],
  maxAttempts: ["integer ≥ 1", "Count the first attempt. A value of 2 allows one retry."],
  maxVisits: ["integer ≥ 1", "Limit entries to this step across the graph execution. Supply onLimit with this field.", "optional"],
  onLimit: ["step name", "Route here instead of starting visit 4 in this example. Requires maxVisits.", "optional"],
  next: ["step name", "After a successful call, enter this step in the same graph."],
  outcome: ["string", "Give this result to the caller of the graph."],
}
export const steps = [
  { name: "Call", example: call, lead: "Invoke an operation. A retry starts another attempt in the current visit.",
    invalid: "Remove onLimit while keeping maxVisits. The checker requires a destination when the budget runs out.",
    question: "Should a skipped call spend a visit? Compare both guard placements below." },
  { name: "Return", example: end, lead: "End the current graph and give its outcome to the caller.",
    invalid: "Add a retry field to this return. The checker rejects it because a return invokes no operation.",
    question: "What can the caller observe when a nested graph returns? This example covers only the result." },
].map(step => {
  const kind = step.example.kind
  const fields = Object.entries(step.example).map(([key, value]) => {
    const [type, text, optional] = key === "kind" ? [JSON.stringify(kind), "Select the rule for this step."] : notes[key]
    const children = typeof value === "object" ? Object.keys(value).map(child => ({
      key: child, type: notes[child][0], text: notes[child][1],
    })) : []
    return { key, type, text, optional, children, value: JSON.stringify(value) }
  })
  return { ...step, fields, kind, href: base + kind + "/", invariants: rules.filter(([id]) => kind === "call" || id === "INV-011") }
})
