// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { execFileSync } from "node:child_process"
import { readFileSync } from "node:fs"
import { catalog, flatten } from "./catalog"
import trace from "./trace.json"
import cue from "./steps.cue?raw"
import redex from "./repair.rkt?raw"

export { trace, cue, redex, flatten }
export const graph = "/knowledge/engineering/architecture/workflow-engine/"
export const base = graph + "language/"
export const lead = "Explore the proposed workflow language. Inspect the fields of a step or follow a repair through two visits."
const rules = [
  ["INV-002", "A route stays in its graph. The graph checker must resolve each destination.", "check-the-definition"],
  ["INV-009", "Continuing as new preserves visit and attempt budgets. The repair trace alone cannot test recovery.", "check-execution-and-recovery"],
  ["INV-012", "Automatic storage preserves the type and behavior of ordinary values.", "check-execution-and-recovery"],
  ["INV-011", "Names and string comparisons are case-sensitive. Changing the case can change the destination.", "check-the-definition"],
]
export const links = [
  ["Follow the repair graph", "abstract-syntax/#example-repair-cycle"],
  ["Compare guard placement", "control-flow/#example-publish"],
  ["Explore the step lifecycle", "dynamic-semantics/#step-lifecycle"],
  ["Check the execution rules", "dynamic-semantics/"],
]
const repair: Record<string, { label: string; invalid: string; question: string }> = {
  call: { label: "fix",
    invalid: "Remove onLimit while keeping maxVisits. The checker requires a destination when the budget runs out.",
    question: "Which inputs must exist before the step guard runs?" },
  return: { label: "done",
    invalid: "Add a retry field to this return. The checker rejects it because a return invokes no operation.",
    question: "What can the caller observe when a nested graph returns? This example covers only the result." },
}

const examples = import.meta.glob<Record<string, unknown>>("./examples/*.json", { eager: true, import: "default" })
function schema() {
  if (!import.meta.env.DEV) return readFileSync("language-schema.json", "utf8")
  const bin = process.env.AFAKT_CUE!
  const cwd = "src/records/language"
  const files = Object.keys(examples)
  if (files.length) execFileSync(bin, ["vet", "-c", "-d", "#Step", "steps.cue", ...files], { cwd })
  return execFileSync(bin, ["def", "cue:", "-", "--out", "openapi+json"], { input: cue, encoding: "utf8", cwd })
}
export const steps = catalog(JSON.parse(schema()).components.schemas, examples).map(step => ({
  ...step, href: base + step.kind + "/", repair: Object.hasOwn(repair, step.kind) ? repair[step.kind] : undefined,
  invariants: rules.filter(([id]) => step.kind === "call" || id === "INV-011" || id === "INV-012"),
}))
