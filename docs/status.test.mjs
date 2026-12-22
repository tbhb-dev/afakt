// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Every status the frontmatter schema allows for a type has a meaning, so the
// status popover under each page title can explain it.

import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import { Ajv2020 } from "ajv/dist/2020.js"
import formats from "ajv-formats"
import { status } from "@afakt/starlight-theme/status.mjs"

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
assert.deepEqual(missing, [], "Statuses without a meaning in @afakt/starlight-theme/status.mjs")
