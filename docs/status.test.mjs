// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Every status the frontmatter schema allows for a type has a meaning, so the
// status popover under each page title can explain it.

import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import { Ajv2020 } from "ajv/dist/2020.js"
import formats from "ajv-formats"
import { attributes, status, statuses } from "@afakt/starlight-theme/status.mjs"

const schema = JSON.parse(readFileSync("docs/frontmatter.schema.json", "utf8"))
const validate = formats(new Ajv2020({ strict: false, allErrors: true })).compile(schema)

// Collect every status value the schema names anywhere.
const values = new Set()
JSON.stringify(schema, (key, value) => {
  if (key === "status" && value && typeof value === "object") {
    for (const item of value.enum ?? [value.const]) if (typeof item === "string") values.add(item)
  }
  return value
})
assert.ok(values.size > 0, "The schema lists status values")

const missing = []
for (const type of schema.properties.type.enum) {
  for (const value of values) {
    // A status is allowed when the validator raises nothing about the status field.
    validate({ type, status: value })
    if ((validate.errors ?? []).some(error => error.instancePath === "/status")) continue
    try {
      status(type, value)
    } catch {
      missing.push(`${type}: ${value}`)
    }
  }
}
// The shared schema doesn't list the two term types. A type without an entry gets the
// page meanings, so check that each one has its own.
for (const type of ["Term", "Term Alias"]) {
  for (const value of ["draft", "approved", "retired"]) status(type, value)
  assert.match(status(type, "draft").meaning, /word/, type)
}
for (const type of ["Architecture", "Process", "Procedure", "Guide", "Rules", "RFC", "Fault"]) {
  for (const value of ["wip", "draft", "approved", "retired"]) status(type, value)
}
assert.match(status("Architecture", "draft").meaning, /may not match/)
assert.match(status("RFC", "draft").meaning, /decision/)
const marks = Object.entries(statuses).flatMap(([type, values]) =>
  Object.entries(values).filter(([, { mark }]) => mark).map(([value]) => `${type}: ${value}`))
assert.deepEqual(marks, ["Architecture: wip", "Architecture: draft", "Architecture Overview: draft"], "Statuses with a mark in the sidebar")
const generated = { at: "2026-12-22T19:00:00Z" }
assert.deepEqual(attributes({ type: "Term Alias", "x-afakt-term-alias-status": "retired", updated: "2026-12-21" }),
  { state: status("Term Alias", "retired"), updated: "2026-12-21" })
assert.deepEqual(attributes({ type: "Procedure", "x-afakt-procedure-status": "wip", generated }),
  { state: status("Procedure", "wip"), updated: "2026-12-22" })
assert.deepEqual(attributes({ type: "Reference", status: "stable", generated: [generated] }),
  { state: status("Reference", "stable"), updated: undefined })
assert.throws(() => status("Standard", "active"), /No meaning for status "active" on type "Standard"/)
assert.deepEqual(missing, [], "Statuses without a meaning in @afakt/starlight-theme/status.mjs")
