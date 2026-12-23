// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import { resolveLink } from "@afakt/starlight-links"
import { parse } from "yaml"
import { matches, read, write } from "./src/records/filter.ts"
import { sentence } from "./src/records/sentence.ts"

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

const link = (url: string) => resolveLink(url, new URL("file:///repo/docs/src/content/docs/a/b.md"), "/repo/docs/src/content/docs", "/", parse)
assert.equal(link("../../../requirements/own-machine.yaml"), "/knowledge/engineering/requirements/own-machine/")
assert.equal(link("../../../requirements/supervisor/own-machine.yaml"), "/knowledge/engineering/requirements/supervisor/own-machine/")
assert.equal(link("../../../needs/easy-to-run.yaml"), "/knowledge/product/needs/#easy-to-run")
assert.equal(link("../../../constraints/macos-unix-socket-path.yaml"), "/knowledge/engineering/constraints/#macos-unix-socket-path")
assert.match(link("../../../systems/afakt.yaml")!, /^https:\/\/github\.com\//)
