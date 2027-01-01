// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { execFileSync } from "node:child_process"
import { readFileSync } from "node:fs"
import { join } from "node:path"
import { catalog, flatten } from "./src/records/language/catalog.ts"

const cue = join(process.env.RUNFILES_DIR!, process.env.CUE_BIN!)
const source = readFileSync("docs/src/records/language/steps.cue", "utf8")
const example = JSON.parse(readFileSync("docs/src/records/language/examples/call.json", "utf8"))
const examples = { "./examples/call.json": example }
function read(input: string) {
  const output = execFileSync(cue, ["def", "cue:", "-", "--out", "openapi+json"], { input, encoding: "utf8" })
  return JSON.parse(output).components.schemas
}

const trial = source.replace(/#Step:.*$/m, "$& | #Pause")
  .replace("#Call: {", "#Call: {\n // State the reason.\n reason?: string\n") + `
// Wait before continuing.
#Pause: {
  // Select this step.
  kind!: "pause"
  duration!: #Duration
}
// Specify the duration.
#Duration: {
  // Wait this many seconds.
  seconds!: int & >=1 & <=50
}
`
const schema = read(trial)
const entries = catalog(schema, examples)
const call = entries.find(step => step.kind === "call")!
assert.equal(call.fields.find(f => f.key === "reason")?.optional, true)
assert.ok(!call.notes.some(f => f.key === "reason"))
const pause = entries.find(step => step.kind === "pause")!
assert.equal(pause.example, undefined)
assert.equal(pause.lead, "Wait before continuing.")
assert.equal(pause.fields.find(f => f.key === "duration")?.text, "Specify the duration.")
const seconds = flatten(pause.fields).find(f => f.path === "duration.seconds")!
assert.equal(seconds.text, "Wait this many seconds.")
assert.equal(seconds.optional, false)
assert.match(seconds.type, /minimum 1/)
assert.match(seconds.type, /maximum 50/)
assert.throws(() => catalog(schema, { "./examples/pause.json": example }), /must match/)
assert.throws(() => catalog(read(trial.replace("// Wait this many seconds.", "")), examples), /duration.seconds needs/)
assert.throws(() => catalog(read(trial.replace('"pause"', '"call"')), examples), /Duplicate step kind/)

// Every phase and example override must be reachable in a checked trace.
const directory = "docs/src/records/language/"
const phases = JSON.parse(readFileSync(directory + "phases.json", "utf8"))
const traces = JSON.parse(readFileSync(directory + "lifecycle.json", "utf8"))
const inventory = readFileSync("docs/src/content/docs/knowledge/engineering/architecture/workflow-engine/invariants.md", "utf8")
const seen = new Set<string>()
const cases = new Set<string>()
for (const name of Object.keys(traces)) {
  for (const { phase, attempts } of traces[name]) {
    seen.add(phase)
    cases.add(phase + "." + name + "." + attempts)
  }
}
assert.deepEqual(seen, new Set(Object.keys(phases)))
for (const id of seen) {
  const phase = phases[id]
  for (const inv of phase.invariants) assert.ok(inventory.includes("| " + inv + " |"), inv)
  for (const key of Object.keys(phase.example.cases ?? {})) assert.ok(cases.has(id + "." + key), key)
}
