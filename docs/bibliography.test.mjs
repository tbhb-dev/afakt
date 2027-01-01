// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import Ajv from "ajv"
import { isWebURL, keyPattern, operatorHandle } from "./src/bibliography/citations.mjs"

const schema = JSON.parse(readFileSync("docs/testdata/csl/csl-data.json", "utf8"))
const validate = new Ajv({ allErrors: true, strict: false }).compile(schema)
const key = new RegExp("^" + keyPattern + "$")
const nonempty = value => typeof value === "string" && Boolean(value.trim())

function problems(works) {
  if (!validate(works)) return validate.errors.map(error => `${error.instancePath || "/"} ${error.message}`)
  const errors = []
  const ids = new Set()
  for (const [index, work] of works.entries()) {
    const issue = message => errors.push(`/${index} (${work.id}) ${message}`)
    if (typeof work.id !== "string" || !key.test(work.id) || work.id === operatorHandle) issue("needs a usable citation key")
    if (ids.has(work.id)) issue("duplicates a citation key")
    ids.add(work.id)
    if (!nonempty(work.title)) issue("needs a title")
    if (!work.author?.length || work.author.some(name => ![name.literal, name.family, name.given].some(nonempty))) issue("needs named authors")
    const issued = work.issued
    if (!issued?.["date-parts"]?.[0]?.[0] && !nonempty(issued?.raw) && !nonempty(issued?.literal)) issue("needs an issued date")
    if (work.URL !== undefined && !isWebURL(work.URL)) issue("needs an HTTP or HTTPS URL")
  }
  return errors
}

const fixture = { id: "fixture", type: "report", title: "Example", author: [{ literal: "Example Group" }], issued: { "date-parts": [[2026]] } }
assert.deepEqual(problems([fixture]), [])
assert.match(problems([{}, fixture])[0], /required property/)
assert.match(problems([{ ...fixture, type: "unknown" }])[0], /allowed values/)
assert.match(problems([{ ...fixture, unrecognized: true }])[0], /additional properties/)
assert.match(problems([fixture, fixture])[0], /duplicates/)
for (const id of [3, "", "a b", operatorHandle]) assert.match(problems([{ ...fixture, id }])[0], /citation key/)
assert.match(problems([{ ...fixture, title: " " }])[0], /title/)
assert.match(problems([{ ...fixture, author: [{}] }])[0], /author/)
assert.match(problems([{ ...fixture, issued: {} }])[0], /issued/)
for (const URL of ["ftp://example.org/", "https://?", "https://:x"]) assert.match(problems([{ ...fixture, URL }])[0], /URL/)

const file = "docs/src/bibliography.json"
const works = JSON.parse(readFileSync(file, "utf8"))
assert.deepEqual(problems(works).map(problem => file + problem), [])
