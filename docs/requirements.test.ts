// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import { resolveLink } from "@afakt/starlight-links"
import { parse } from "yaml"
import { sentence } from "./src/records/sentence.ts"

const examples = parse(readFileSync("docs/src/records/sentences.yaml", "utf8"))
assert.ok(examples.length)
for (const { parts, sentence: want } of examples) assert.equal(sentence(parts), want)

const link = (url: string) => resolveLink(url, new URL("file:///repo/docs/src/content/docs/a/b.md"), "/repo/docs/src/content/docs", "/", parse)
assert.equal(link("../../../requirements/own-machine.yaml"), "/knowledge/engineering/requirements/own-machine/")
assert.equal(link("../../../requirements/supervisor/own-machine.yaml"), "/knowledge/engineering/requirements/supervisor/own-machine/")
assert.equal(link("../../../needs/easy-to-run.yaml"), "/knowledge/product/needs/#easy-to-run")
assert.equal(link("../../../constraints/macos-unix-socket-path.yaml"), "/knowledge/engineering/constraints/#macos-unix-socket-path")
assert.match(link("../../../systems/afakt.yaml")!, /^https:\/\/github\.com\//)
