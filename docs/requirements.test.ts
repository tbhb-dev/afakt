// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import { resolve } from "node:path"
import { pathToFileURL } from "node:url"
import { resolveLink } from "@afakt/starlight-links"
import { parse } from "yaml"
import { matches, read, write } from "./src/records/filter.ts"
import { sentence } from "./src/records/sentence.ts"
import { target } from "./src/records/target.ts"

const examples = parse(readFileSync("docs/src/records/sentences.yaml", "utf8"))
assert.ok(examples.length)
for (const { parts, sentence: want } of examples) assert.equal(sentence(parts), want)

const row = { text: "When a café closes, the delete command shall stop.", from: ["Need", "Threat"], status: "draft" }
const all = { q: "", from: [], status: [] }
for (const [filter, want] of [
  [{}, true],
  [{ q: "  DELETE cafe " }, true],
  [{ q: "delete workload" }, false],
  [{ from: ["Threat"] }, true],
  [{ from: ["Constraint", "Need"] }, true],
  [{ from: ["Constraint"] }, false],
  [{ status: ["approved"] }, false],
  [{ q: "stop", from: ["Need"], status: ["approved"] }, false],
] as const) assert.equal(matches(row, { ...all, ...filter } as typeof all), want, JSON.stringify(filter))

const filter = { q: "a b", from: ["Need", "Threat"], status: ["draft"] }
assert.deepEqual(read(write(filter)), filter)
assert.equal(write({ ...all, q: "  " }), "")

// The real docs folder, because the address of a system's page comes from its file.
const content = resolve("docs/src/content/docs")
const link = (url: string) => resolveLink(url, pathToFileURL(`${content}/a/b.md`), content, "/", parse)
assert.equal(link("../../../requirements/own-machine.yaml"), "/knowledge/engineering/requirements/own-machine/")
assert.equal(link("../../../requirements/supervisor/own-machine.yaml"), "/knowledge/engineering/requirements/supervisor/own-machine/")
assert.equal(link("../../../needs/easy-to-run.yaml"), "/knowledge/product/needs/#easy-to-run")
assert.equal(link("../../../constraints/macos-unix-socket-path.yaml"), "/knowledge/engineering/constraints/#macos-unix-socket-path")
assert.equal(link("../../../systems/afakt.yaml"), "/knowledge/engineering/systems/")
assert.equal(link("../../../systems/run-command.yaml"), "/knowledge/engineering/systems/command-line-tool/workload-commands/run-command/")
assert.match(link("../../../records/sentences.yaml")!, /^https:\/\/github\.com\//)

// Every kind of link that a requirement can come from.
const file = "src/requirements/supervisor/own-machine.yaml"
const docs = "../../content/docs/knowledge"
for (const [from, want] of [
  ["../../needs/easy-to-run.yaml", { collection: "needs", id: "easy-to-run" }],
  ["../../constraints/macos-unix-socket-path.yaml", { collection: "constraints", id: "macos-unix-socket-path" }],
  ["shutdown-writes.yaml", { collection: "requirements", id: "supervisor/shutdown-writes" }],
  [`${docs}/rfcs/0001-workload-storage/index.md`, { collection: "docs", id: "knowledge/rfcs/0001-workload-storage" }],
  [`${docs}/threats/example.md`, { collection: "docs", id: "knowledge/threats/example" }],
  ["https://www.rfc-editor.org/rfc/rfc8446/", { url: "https://www.rfc-editor.org/rfc/rfc8446/", name: "www.rfc-editor.org/rfc/rfc8446" }],
  ["../../../BUILD.bazel", undefined],
] as const) assert.deepEqual(target(file, from), want, from)
