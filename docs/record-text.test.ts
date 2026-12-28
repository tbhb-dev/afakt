// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Compares what `af kb query` shows for each record with the site's text of it.
import assert from "node:assert/strict"
import { execFileSync } from "node:child_process"
import { globSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { dirname, join, resolve } from "node:path"
import { parse, stringify } from "yaml"
import { text } from "./src/records/text.ts"
import texts from "./src/records/texts.json" with { type: "json" }

type Result = { path: string; type: string; title: string; description: string }

// `af --root` skips symbolic links, and a test's files are links. So this writes copies.
const root = mkdtempSync(join(process.env.TEST_TMPDIR ?? tmpdir(), "records-"))
function write(file: string, content: string) {
  mkdirSync(dirname(join(root, file)), { recursive: true })
  writeFileSync(join(root, file), content)
}
const records = globSync("docs/src/{constraints,needs,requirements,rules,systems}/**/*.yaml")
for (const file of [...records, ...globSync("docs/cue/*.cue"), ...globSync("rules/docs/schemas/*"), "docs/src/records/texts.json"]) write(file, readFileSync(file, "utf8"))

const examples: { parts: object; sentence: string }[] = parse(readFileSync("docs/src/records/sentences.yaml", "utf8"))
assert.ok(examples.length)
// Both programs read texts.json, so these find a mistake there or one that both make.
const fixed = [
  { type: "Constraint", data: { "x-afakt-constraint": { "imposed-by": "macOS", fact: "limits the path of a socket to 103 bytes" } }, want: ["macOS limits the path of a socket to 103 bytes", ""] },
  { type: "Need", data: { title: "Fast answers", "x-afakt-need": { who: "agent", "needs-to": "get each answer within a second" } }, want: ["Fast answers", "The agent needs to get each answer within a second."] },
]
fixed.forEach(({ type, data }, index) => write(`docs/src/needs/fixed-${index}.yaml`, stringify({ type, ...data })))
const example = (index: number) => `docs/src/requirements/example-${index}.yaml`
examples.forEach(({ parts }, index) =>
  write(example(index), stringify({ type: "Requirement", "x-afakt-id": `example-${index}`, "x-afakt-ears": parts })))

const af = resolve(process.env.RUNFILES_DIR!, process.env.AF_BIN!)
const answer = JSON.parse(execFileSync(af, ["kb", "query", "--json", "--all", "--root", root], { encoding: "utf8", maxBuffer: 2 ** 26 }))
assert.deepEqual(answer.unreadable, [])
const results = new Map<string, Result>(answer.results.map((result: Result) => [result.path, result]))

const compared = new Map<string, number>()
for (const file of records) {
  const data = parse(readFileSync(file, "utf8"))
  const { type } = data
  if (!(type in texts) && type !== "System") continue
  compared.set(type, (compared.get(type) ?? 0) + 1)
  const result = results.get(file)
  assert.ok(result, `${file} isn't in the answer`)
  const sentence = text(type, data)
  const want = type === "System" ? [data.title, data.description] : type === "Need" ? [data.title, sentence] : [sentence, ""]
  assert.ok(want[0] && (want[1] || want[0] === sentence), `${file} has no text`)
  assert.deepEqual([result.type, result.title, result.description], [type, ...want], file)
}
assert.deepEqual([...compared.keys()].sort(), [...Object.keys(texts), "System"].sort())

fixed.forEach(({ type, data, want }, index) => {
  const result = results.get(`docs/src/needs/fixed-${index}.yaml`)
  assert.deepEqual([result?.title, result?.description], want)
  assert.equal(text(type, data), want[1] || want[0])
})
examples.forEach(({ sentence }, index) => assert.equal(results.get(example(index))?.title, sentence))
console.log(`Compared ${[...compared].map(([type, count]) => `${type}: ${count}`).join(", ")}, examples: ${examples.length}`)
