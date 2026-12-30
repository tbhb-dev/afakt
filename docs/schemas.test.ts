// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { globSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { dirname, join } from "node:path"
import { runnerImport } from "vite"
import { readSchemas } from "./src/records/schemas.ts"

// The real files. Every one gets a page, and every `$ref` is a link to a definition on a page.
const files = Object.fromEntries(globSync(["api/*/v*/*.json", "api/*/*/v*/*.json"]).filter(file => !file.endsWith(".pkg.json")).map(file => [file.replaceAll("\\", "/").slice("api/".length), readFileSync(file, "utf8")]))

// The pages come from the build's own choice of files: Vite runs it over a copy of them. An output
// tree can also hold a Go package file beside the schemas.
const root = mkdtempSync(join(process.env.TEST_TMPDIR ?? tmpdir(), "schemas-"))
const write = (path: string, text: string) => {
  mkdirSync(dirname(join(root, path)), { recursive: true })
  writeFileSync(join(root, path), text)
}
for (const path of ["docs/src/records/once.ts", "docs/src/records/schemas.ts"]) write(path, readFileSync(path, "utf8"))
for (const [path, source] of Object.entries(files)) write(`api/${path}`, source)
write("api/guest/v1/v1.pkg.json", `{"ID": "@@//api/guest/v1:v1"}`)
write("api/server/secrets/v1/v1.pkg.json", `{"ID": "@@//api/server/secrets/v1:v1"}`)
const build = await runnerImport<typeof import("./src/records/schemas.ts")>(join(root, "docs/src/records/schemas.ts"), {
  configFile: false, logLevel: "silent", root: join(root, "docs"),
})
const schemas = await build.module.schemas()
assert.deepEqual(schemas.map(({ path }) => `${path}.json`).sort(), Object.keys(files).sort())
for (const api of ["Guest API", "Server API"]) assert.ok(schemas.some(({ apiName }) => apiName === api), api)
const anchors = new Set(schemas.flatMap(({ href, pieces }) => pieces.flatMap(({ id }) => id ? [`${href}#${id}`] : [])))
for (const { path, source, pieces, headings } of schemas) {
  assert.equal(pieces.map(({ text }) => text).join(""), source, path)
  assert.deepEqual(pieces.flatMap(({ id }) => id ?? []), Object.keys(JSON.parse(source).$defs), path)
  const links = pieces.flatMap(({ href }) => href ?? [])
  assert.equal(links.length, source.split('"$ref"').length - 1, path)
  for (const href of links) assert.ok(anchors.has(href), `${path}: ${href}`)
  assert.ok(headings.length, path)
}

// Made files, with the layout of the real ones.
const made = (title: string, $defs: object) => JSON.stringify({ title, $defs }, null, 2)
const to = ($ref: string) => ({ type: "object", properties: { one: { $ref } } })
const [shared, call, note] = readSchemas({
  "core/v1/shared.json": made("Shared", { Id: {}, Ids: { items: { $ref: "#/$defs/Id" } } }),
  "guest/v1/call.json": made("call, a request from the host", {
    CallParams: { description: "Calls.", properties: { more: { additionalProperties: { $ref: "#/$defs/Inner" } } } },
    CallResult: to("../../core/v1/shared.json#/$defs/Id"),
    Inner: {},
    Other: to("call.json#/$defs/Other"),
  }),
  "guest/v1/note.json": made("note, a notification from the guest", { NoteParams: to("call.json#/$defs/Inner") }),
})
const nav = (schema: typeof call) => schema!.headings.map(({ text }) => text)
assert.deepEqual(nav(shared), ["Ids"])
assert.deepEqual(nav(call), ["Request", "Result", "Other"])
assert.deepEqual(nav(note), ["Notification"])
assert.equal(call!.lead, "call, a request from the host. Calls.")
assert.equal(shared!.lead, "Shared")
assert.deepEqual(call!.names, ["CallParams", "CallResult", "Inner", "Other", "more", "one"])
assert.ok(call!.pieces.some(({ href }) => href === "/knowledge/engineering/schemas/core/v1/shared/#Id"))

for (const ref of ["#/$defs/Gone", "gone.json#/$defs/A", "#/$defs/constructor", "#/properties/A"]) {
  assert.throws(() => readSchemas({ "guest/v1/a.json": made("a", { A: to(ref) }) }), { message: `api/guest/v1/a.json: ${ref} points to nothing` })
}
console.log(`Read ${schemas.length} schema files`)
