// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The folder, membership, and size rules for knowledge/rfcs.
// docs/cue/rfc.cue checks each page's front matter and outline.

import assert from "node:assert/strict"
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, statSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join, posix, sep } from "node:path"
import { parse } from "yaml"

const { dirname } = posix

function countWords(body) {
  return body.match(/[\p{L}\p{Nd}][\p{L}\p{Nd}\p{M}]*/gu)?.length ?? 0
}

function check(root) {
  const failures = []
  function limit(path, count, cap, unit) {
    if (count <= cap) return
    const excess = count - cap
    failures.push(`${path}: ${count} ${unit}s (limit ${cap}). Cut ${excess} ${unit}${excess === 1 ? "" : "s"}`)
  }

  const pages = new Map()
  for (const entry of readdirSync(root, { recursive: true })) {
    const path = join(root, entry)
    if (!/\.mdx?$/.test(entry) || !statSync(path).isFile()) continue
    const name = entry.split(sep).join("/")
    const source = readFileSync(path, "utf8")
    const head = /^\uFEFF?---[ \t]*\r?\n([\s\S]*?)(?<=\n)---[ \t]*(?:\r?\n|$)/.exec(source)
    pages.set(name, { data: (head && parse(head[1])) ?? {}, source, body: source.slice(head?.[0].length ?? 0) })
  }
  const numbers = new Map()
  for (const [name, { data }] of pages) {
    const [, folder, archived, number, rest] = /^(knowledge\/rfcs\/(archived\/)?(\d{4})-[a-z0-9]+(?:-[a-z0-9]+)*)\/(.+)$/.exec(name) ?? []
    const index = rest === "index.md"
    if (["RFC", "Web UI RFC"].includes(data.type) !== index) failures.push(`${name}: the index.md of a numbered folder has the type RFC or Web UI RFC, and no other page does`)
    if ((data.type === "RFC Page") !== (rest !== undefined && !index)) failures.push(`${name}: every other page in an RFC's folder has the type RFC Page, and no page outside one does`)
    if (data.type === "RFC Page" && folder) {
      const target = (data["x-afakt-relations"]?.["part-of"]?.[0] ?? "").replace(/^[./]+$/, "$&/index.md") // Dots name a folder's index.
      if (posix.join(dirname(name), target) !== `${folder}/index.md` || !pages.has(`${folder}/index.md`)) {
        failures.push(`${name}: part-of must name ${posix.relative(dirname(name), `${folder}/index.md`)}`)
      }
    }
    if (!index) continue
    if (data["x-afakt-label"] !== `RFC-${number}`) failures.push(`${name}: x-afakt-label must be RFC-${number}, like the folder`)
    const web = data.type === "Web UI RFC"
    const status = data[web ? "x-afakt-web-ui-rfc-status" : "x-afakt-rfc-status"]
    const retired = status === "retired"
    if (retired !== Boolean(archived)) failures.push(`${name}: an RFC is in archived/ exactly when it's retired`)
    const members = [...pages].filter(([page]) => page.startsWith(`${folder}/`))
    // Closing an RFC removes its mockups, so only an open one has to show a frame.
    const frame = `<Mockup name="${folder.split("/").pop()}/`
    if (web && !retired && !members.some(([, { source }]) => source.includes(frame))) failures.push(`${name}: a page of a Web UI RFC shows one of its mockups`)
    if (numbers.has(number)) failures.push(`${name}: ${numbers.get(number)} already has the number ${number}. Take the next free one`)
    numbers.set(number, folder)

    // RFC 0034 applies at every status from 0034 on, and to earlier drafts and works in progress.
    if (Number(number) >= 34 || status === "wip" || status === "draft") {
      limit(folder, members.length, 4, "page")
      let total = 0
      for (const [path, { body }] of members) {
        const words = countWords(body)
        limit(path, words, path === name ? 1000 : 1500, "word")
        total += words
      }
      limit(folder, total, 3000, "word")
    }
  }
  return failures
}

assert.deepEqual(check("docs/src/content/docs"), [])

const site = files => {
  const root = mkdtempSync(join(tmpdir(), "rfcs-"))
  for (const [name, source] of Object.entries(files)) {
    mkdirSync(dirname(join(root, name)), { recursive: true })
    writeFileSync(join(root, name), source)
  }
  return check(root)
}
const frontmatter = head => `---\n${head}\n---\n`
const rfc = (number, state = "draft") => frontmatter(`type: RFC\nx-afakt-label: RFC-${number}\nx-afakt-rfc-status: ${state}`)
const part = target => frontmatter(`type: RFC Page\nx-afakt-relations: {part-of: [${target}]}`)
const screen = (number, state = "draft") => frontmatter(`type: Web UI RFC\nx-afakt-label: RFC-${number}\nx-afakt-web-ui-rfc-status: ${state}`)
const good = {
  "guide.md": frontmatter("type: Guide"),
  "knowledge/rfcs/0001-disks/index.md": rfc("0001", "approved"),
  "knowledge/rfcs/0001-disks/limits.md": part("index.md"),
  "knowledge/rfcs/0001-disks/sizes.md": part("."),
  "knowledge/rfcs/0001-disks/research/reserve.md": part("../index.md"),
  "knowledge/rfcs/0001-disks/research/quotas.md": part(".."),
  "knowledge/rfcs/archived/0002-old/index.md": rfc("0002", "retired"),
  "knowledge/rfcs/0005-screen/index.md": screen("0005"),
  "knowledge/rfcs/0005-screen/mockups.mdx": `${part("index.md")}<Mockup name="0005-screen/list" />`,
  "knowledge/rfcs/archived/0006-closed/index.md": screen("0006", "retired"),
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
  [{ "knowledge/rfcs/0001-disks/other.md": frontmatter("type: Guide") }, /has the type RFC Page/],
  [{ "knowledge/rfcs/3-new/index.md": rfc("0003") }, /numbered folder/],
  [{ "part.md": part("index.md") }, /no page outside/],
  [{ "knowledge/rfcs/0007-bare/index.md": screen("0007") }, /shows one of its mockups/],
  [{ "knowledge/rfcs/0007-done/index.md": screen("0007", "retired") }, /exactly when it's retired/],
]) {
  const failures = site({ ...good, ...files })
  assert.equal(failures.length, 1, `${want}: ${failures.join("; ")}`)
  assert.match(failures[0], want)
}

const words = count => "word ".repeat(count)
const folder = "knowledge/rfcs/0034-limits"
const overview = `${folder}/index.md`
const nested = `${folder}/details/options.mdx`
const overviewBody = `## École\n<!-- read-only -->\n\`e\u0301４\` [案](path)\n${words(994)}`
const fourPages = {
  [overview]: rfc("0034", "approved"),
  [nested]: part("../index.md"),
  [`${folder}/options.md`]: part("index.md"),
  [`${folder}/notes.md`]: part("index.md"),
  [`${folder}/mockup.tsx`]: words(3001),
}

for (const [files, ...want] of [
  [fourPages],
  [{ ...fourPages, [`${folder}/extra.md`]: part("index.md") }, `${folder}: 5 pages (limit 4). Cut 1 page`],
  [{ [overview]: (rfc("0034", "approved") + overviewBody).replaceAll("\n", "\r\n") }],
  [{ [overview]: rfc("0034", "approved") + overviewBody + "more" }, `${overview}: 1001 words (limit 1000). Cut 1 word`],
  [{ [overview]: rfc("0034"), [nested]: part("../index.md") + words(1500) }],
  [{ [overview]: rfc("0034"), [nested]: part("../index.md") + words(1501) }, `${nested}: 1501 words (limit 1500). Cut 1 word`],
  [{ ...fourPages, [nested]: part("../index.md") + words(1500), [`${folder}/notes.md`]: part("index.md") + words(1500) }],
  [{ ...fourPages, [overview]: rfc("0034") + "word", [nested]: part("../index.md") + words(1500), [`${folder}/notes.md`]: part("index.md") + words(1500) },
    `${folder}: 3001 words (limit 3000). Cut 1 word`],
  [{ "knowledge/rfcs/0033-early/index.md": rfc("0033", "approved") + words(3001) }],
  [{ "knowledge/rfcs/0033-early/index.md": rfc("0033") + words(1002) }, "knowledge/rfcs/0033-early/index.md: 1002 words (limit 1000). Cut 2 words"],
  [{ "knowledge/rfcs/0033-screen/index.md": screen("0033", "wip") + '<Mockup name="0033-screen/list" />' + words(1000) },
    "knowledge/rfcs/0033-screen/index.md: 1005 words (limit 1000). Cut 5 words"],
  [{ "knowledge/rfcs/archived/0034-old/index.md": rfc("0034", "retired") + words(1001) },
    "knowledge/rfcs/archived/0034-old/index.md: 1001 words (limit 1000). Cut 1 word"],
]) {
  assert.deepEqual(site(files), want)
}
