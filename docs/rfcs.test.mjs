// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The rules for knowledge/rfcs that need more than one page: numbers, folders, and
// which RFC a page belongs to. docs/cue/rfc.cue checks each page by itself.

import assert from "node:assert/strict"
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { dirname, join, relative } from "node:path"
import { parse } from "yaml"

function check(root) {
  const failures = []
  const pages = new Map()
  for (const name of readdirSync(root, { recursive: true })) {
    if (!/\.mdx?$/.test(name)) continue
    const head = /^---\n([\s\S]*?)\n---/.exec(readFileSync(join(root, name), "utf8"))
    pages.set(name, (head && parse(head[1])) ?? {})
  }
  const numbers = new Map()
  for (const [name, data] of pages) {
    const [, folder, archived, number, rest] = /^(knowledge\/rfcs\/(archived\/)?(\d{4})-[a-z0-9]+(?:-[a-z0-9]+)*)\/(.+)$/.exec(name) ?? []
    const index = rest === "index.md"
    if ((data.type === "RFC") !== index) failures.push(`${name}: the index.md of a numbered folder has the type RFC, and no other page does`)
    if ((data.type === "RFC Page") !== (rest !== undefined && !index)) failures.push(`${name}: every other page in an RFC's folder has the type RFC Page, and no page outside one does`)
    if (data.type === "RFC Page" && folder) {
      const target = (data["x-afakt-relations"]?.["part-of"]?.[0] ?? "").replace(/^[./]+$/, "$&/index.md") // Dots name a folder's index.
      if (join(dirname(name), target) !== `${folder}/index.md` || !pages.has(`${folder}/index.md`)) {
        failures.push(`${name}: part-of must name ${relative(dirname(name), `${folder}/index.md`)}`)
      }
    }
    if (!index) continue
    if (data["x-afakt-label"] !== `RFC-${number}`) failures.push(`${name}: x-afakt-label must be RFC-${number}, like the folder`)
    if ((data["x-afakt-rfc-status"] === "retired") !== Boolean(archived)) failures.push(`${name}: an RFC is in archived/ exactly when it's retired`)
    if (numbers.has(number)) failures.push(`${name}: ${numbers.get(number)} already has the number ${number}. Take the next free one`)
    numbers.set(number, folder)
  }
  return failures
}

assert.deepEqual(check("docs/src/content/docs"), [])

const site = files => {
  const root = mkdtempSync(join(tmpdir(), "rfcs-"))
  for (const [name, head] of Object.entries(files)) {
    mkdirSync(dirname(join(root, name)), { recursive: true })
    writeFileSync(join(root, name), `---\n${head}\n---\n`)
  }
  return check(root)
}
const rfc = (number, state = "draft") => `type: RFC\nx-afakt-label: RFC-${number}\nx-afakt-rfc-status: ${state}`
const part = target => `type: RFC Page\nx-afakt-relations: {part-of: [${target}]}`
const good = {
  "guide.md": "type: Guide",
  "knowledge/rfcs/0001-disks/index.md": rfc("0001"),
  "knowledge/rfcs/0001-disks/limits.md": part("index.md"),
  "knowledge/rfcs/0001-disks/sizes.md": part("."),
  "knowledge/rfcs/0001-disks/research/reserve.md": part("../index.md"),
  "knowledge/rfcs/0001-disks/research/quotas.md": part(".."),
  "knowledge/rfcs/archived/0002-old/index.md": rfc("0002", "retired"),
}
assert.deepEqual(site(good), [])
for (const [files, want] of [
  [{ "knowledge/rfcs/0002-new/index.md": rfc("0002") }, /already has the number 0002/],
  [{ "knowledge/rfcs/0003-new/index.md": rfc("0004") }, /must be RFC-0003/],
  [{ "knowledge/rfcs/0003-new/index.md": rfc("0003", "retired") }, /exactly when it's retired/],
  [{ "knowledge/rfcs/archived/0003-new/index.md": rfc("0003") }, /exactly when it's retired/],
  [{ "knowledge/rfcs/0003-new/part.md": part("index.md") }, /part-of must name index\.md/],
  [{ "knowledge/rfcs/0001-disks/research/other.md": part("index.md") }, /part-of must name \.\.\/index\.md/],
  [{ "knowledge/rfcs/0001-disks/other.md": part("..") }, /part-of must name index\.md/],
  [{ "knowledge/rfcs/0001-disks/other.md": part("../archived/0002-old/index.md") }, /part-of must name index\.md/],
  [{ "knowledge/rfcs/0001-disks/other.md": "type: Guide" }, /has the type RFC Page/],
  [{ "knowledge/rfcs/3-new/index.md": rfc("0003") }, /numbered folder/],
  [{ "part.md": part("index.md") }, /no page outside/],
]) {
  const failures = site({ ...good, ...files })
  assert.equal(failures.length, 1, `${want}: ${failures.join("; ")}`)
  assert.match(failures[0], want)
}
