// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { execFileSync, spawnSync } from "node:child_process"
import { mkdirSync, mkdtempSync, renameSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { fileURLToPath } from "node:url"
import { stale, updated } from "./updated.mjs"
import { raised } from "./vale_alerts.mjs"

// The Vale baseline only shrinks, and a line follows its file.
assert.deepEqual(raised("# Note\n3 a.md\n1 b.md\n", "2 a.md\n"), [])
assert.deepEqual(raised("3 a.md\n", "3 c.md\n", new Map([["a.md", "c.md"]])), [])
assert.match(raised("3 a.md\n", "4 a.md\n")[0], /a\.md may have 3 alerts, not 4/)
assert.match(raised("3 a.md\n", "3 a.md\n1 b.md\n")[0], /b\.md may have 0 alerts, not 1/)

const page = (date, body = "Text.") => `---\ntitle: Page\n${date ? `updated: "${date}"\n` : ""}---\n\n${body}\n`

assert.equal(updated(page("2026-12-20")), "2026-12-20")
assert.equal(updated(page()), undefined)
// Only the frontmatter counts.
assert.equal(updated(page(undefined, 'updated: "2026-12-20"')), undefined)

const change = (status, before, after) => ({ status, path: "docs/a.md", before, after })
const check = (changes, today = "2026-12-21") => stale(changes, today)
assert.deepEqual(check([change("M", page("2026-12-19"), page("2026-12-20", "New."))]), [])
assert.deepEqual(check([change("A", "", page("2026-12-20"))]), [])
assert.deepEqual(check([change("R100", page("2026-12-19"), page("2026-12-19"))]), [])
assert.deepEqual(check([change("R90", page("2026-12-19"), page("2026-12-20", "New."))]), [])
assert.match(check([change("M", page("2026-12-19"), page("2026-12-19", "New."))])[0], /move updated past 2026-12-19/)
assert.match(check([change("R90", page("2026-12-19"), page("2026-12-19", "New."))])[0], /move updated past/)
assert.match(check([change("M", page("2026-12-20"), page("2026-12-19", "New."))])[0], /move updated past/)
assert.match(check([change("A", "", page())])[0], /set updated/)
assert.match(check([change("M", page(), page(undefined, "New."))])[0], /set updated/)
// A page already dated today, or yesterday for an author west of UTC, is current.
assert.deepEqual(check([change("M", page("2026-12-21"), page("2026-12-21", "New."))]), [])
assert.deepEqual(check([change("M", page("2026-12-20"), page("2026-12-20", "New."))]), [])
// A date never moves backward, even inside that window.
assert.match(check([change("M", page("2026-12-22"), page("2026-12-21", "New."))], "2026-12-21")[0], /move updated past 2026-12-22/)
// No date may be later than the change, new page or not.
assert.match(check([change("M", page("2026-12-21"), page("2026-12-22", "New."))], "2026-12-21")[0], /later than this change/)
assert.match(check([change("M", page("2026-12-22"), page("2026-12-22", "New."))], "2026-12-21")[0], /later than this change/)
assert.match(check([change("A", "", page("2026-12-22"))], "2026-12-21")[0], /later than this change/)

// A page with the knowledge base's fields has its date in generated.at.
const shared = at => `---\ntitle: Page\ngenerated: {by: a/b, at: "${at}"}\nx-afakt-relations:\n  part_of: [index.md]\n---\n\nText.\n`
assert.equal(updated(shared("2026-12-20T23:00:00Z")), "2026-12-20")
assert.match(check([change("M", shared("2026-12-19T00:00:00Z"), shared("2026-12-19T00:00:00Z") + "New.\n")])[0], /move generated\.at past 2026-12-19/)
assert.match(check([change("A", "", shared("2026-12-22T00:00:00Z"))])[0], /generated\.at 2026-12-22 is later than/)
// Where a page has both, updated is its date.
const both = shared("2026-12-21T00:00:00Z").replace("---\n", '---\nupdated: "2026-12-19"\n')
assert.match(check([change("M", both, both + "New.\n")])[0], /move updated past 2026-12-19/)
// The older list of contributors has no single date.
assert.equal(updated('---\ngenerated:\n  - at: "2026-12-20T00:00:00Z"\n---\n'), undefined)

// Links that follow moved files, from a page that moved too.
const body = `import A from "../lib/a.mjs"

[a](a.md#b) ![b](b.svg) <Card href="a.md" /> [web](https://example.com/a.md) [^1]

[d]: ./a.md

[^1]: A note.

\`\`\`js
import x from "./a.md"
\`\`\`
`
const from = "docs/old/page.mdx"
const path = "docs/new/deep/page.mdx"
const moved = new Map([[from, path], ["docs/old/a.md", "docs/new/c.md"], ["docs/old/b.svg", "docs/new/deep/b.svg"]])
const old = page("2026-12-01", body).replace("title: Page", "title: Page\nrelated: [a.md]\ndescription: See a.md first.")
const now = old.replace("../lib/", "../../lib/").replace("(a.md#b)", "(../c.md#b)").replace('href="a.md"', 'href="../c.md"')
  .replace(": ./a.md", ": ../c.md").replace("[a.md]", "[../c.md]")
const move = after => stale([{ status: "R90", path, from, before: old, after }], "2026-12-21", moved)
assert.deepEqual(move(now), [])
// Everything else counts, also when it looks like a path.
for (const [a, b] of [
  ["../c.md#b", "../d.md#b"], ["../c.md#b", "../c.md#e"], ['href="../c.md"', 'href="../d.md"'], ["[../c.md]", "[../d.md]"],
  ["lib/a.mjs", "lib/b.mjs"], ['x from "./a.md"', 'x from "../c.md"'], ["example.com/a.md", "example.com/c.md"],
  ["See a.md", "See c.md"], ["A note", "../c.md"], ["[a]", "[new]"], ["(b.svg)", "(../b.svg)"],
]) {
  assert.ok(now.includes(a), a)
  assert.match(move(now.replace(a, b))[0] ?? "", /move updated past/, `${a} to ${b}`)
}
// HTML in a Markdown page.
const html = page("2026-12-01", '<a href="a.md">\n\n`href="a.md"`')
const file = { status: "M", path: "docs/old/page.md", before: html }
assert.deepEqual(stale([{ ...file, after: html.replace("a.md", "../new/c.md") }], "2026-12-21", moved), [])
assert.match(stale([{ ...file, after: html.replaceAll("a.md", "../new/c.md") }], "2026-12-21", moved)[0], /move updated past/)

// Site links to moved docs pages keep the query, heading and trailing slash.
const siteMoves = new Map([
  ["docs/src/content/docs/old/a.mdx", "docs/src/content/docs/new/b.md"],
  ["docs/src/content/docs/old/index.mdx", "docs/src/content/docs/new/index.mdx"],
  ["docs/src/content/docs/old/a.md.mdx", "docs/src/content/docs/new/b.md.mdx"],
])
const siteChange = (before, after, extension = "md") => stale([{
  status: "M", path: `docs/src/content/docs/page.${extension}`, before: page("2026-12-01", before), after: page("2026-12-01", after),
}], "2026-12-21", siteMoves)
for (const suffix of ["", "/", "#heading", "/#heading", "?q=1", "/?q=1#heading"]) {
  assert.deepEqual(siteChange(`[a](/old/a${suffix})`, `[a](/new/b${suffix})`), [])
  assert.deepEqual(siteChange(`[a](/old${suffix})`, `[a](/new${suffix})`), [])
}
for (const [before, after] of [
  ["[a](/old/a/)", "[a](/new/c/)"],
  ["[a](/old/a/#heading)", "[a](/new/b/#other)"],
  ["[a](/old/a/?q=1)", "[a](/new/b/?q=2)"],
  ["[a](/old/a/)", "[a](/new/b)"],
  ["[a](/old/a)", "[a](/new/b/)"],
  ["[a](/old/a/)", "[b](/new/b/)"],
  ["[a](/old/still/)", "[a](/new/still/)"],
  ["[a](/old/ab/)", "[a](/new/bb/)"],
  ["[a](https://example.com/old/a/)", "[a](https://example.com/new/b/)"],
  ["[a](//example.com/old/a/)", "[a](//example.com/new/b/)"],
]) {
  assert.match(siteChange(before, after)[0] ?? "", /move updated past/, `${before} to ${after}`)
}
for (const attribute of ["href", "src"]) {
  assert.deepEqual(siteChange(`<a ${attribute}="/old/a/">`, `<a ${attribute}="/new/b/">`), [])
  assert.deepEqual(siteChange(`<Card ${attribute}="/old/a/" />`, `<Card ${attribute}="/new/b/" />`, "mdx"), [])
}
const siteFront = page("2026-12-01").replace("title: Page", "title: Page\nrelated: [/old/a.md]")
assert.match(stale([change("M", siteFront, siteFront.replace("/old/a.md", "/new/b.md"))], "2026-12-21", siteMoves)[0], /move updated past/)

// Package imports keep their literal specifiers when the page moves.
for (const specifier of ["@afakt/ui", "react", "react/jsx-runtime", "#internal", "/old/a"]) {
  const imports = `import { X } from "${specifier}"\nimport '${specifier}'\n\n<X />`
  const before = page("2026-12-01", imports)
  const movedImport = after => stale([{ status: "R90", path, from, before, after }], "2026-12-21", moved)
  assert.deepEqual(movedImport(before), [])
  assert.match(movedImport(before.replace(specifier, "@afakt/other"))[0], /move updated past/)
}
// Explicit relative imports still follow moved files.
const relative = page("2026-12-01", 'import A from "./a.md"\nimport "../lib/a.mjs"\n\n<A />')
const relocated = relative.replace("./a.md", "../c.md").replace("../lib/", "../../lib/")
assert.deepEqual(stale([{ status: "R90", path, from, before: relative, after: relocated }], "2026-12-21", moved), [])

// Exercise Git's rename threshold with an overview whose links all move.
const repo = mkdtempSync(join(tmpdir(), "updated-"))
try {
  const git = (...args) => execFileSync("git", ["-C", repo, ...args], { encoding: "utf8" }).trim()
  git("init", "-q")
  git("config", "user.name", "Test")
  git("config", "user.email", "test@example.com")
  git("config", "commit.gpgsign", "false")
  const root = join(repo, "docs/src/content/docs")
  mkdirSync(join(root, "old"), { recursive: true })
  const overview = page("2026-12-01", "Choose a component by its task.\n\n" +
    Array.from({ length: 4 }, (_, i) => `- [Component ${i}](/old/component-details/)\n`).join(""))
  writeFileSync(join(root, "old/index.md"), overview)
  writeFileSync(join(root, "old/component-details.md"), page("2026-12-01", "Component details."))
  const referring = page("2026-12-01", "See the [overview](/old/).")
  writeFileSync(join(root, "referring.md"), referring)
  git("add", ".")
  git("commit", "-qm", "Before")
  const base = git("rev-parse", "HEAD")
  renameSync(join(root, "old"), join(root, "new"))
  writeFileSync(join(root, "new/index.md"), overview.replaceAll("/old/", "/new/"))
  writeFileSync(join(root, "referring.md"), referring.replace("/old/", "/new/"))
  git("add", "-A")
  git("commit", "-qm", "After")
  const head = git("rev-parse", "HEAD")
  assert.match(git("diff", "--name-status", "-M30%", base, head), /R0[34]\d\s+.*old\/index\.md\s+.*new\/index\.md/)
  const result = spawnSync(process.execPath, [fileURLToPath(new URL("./updated_check.mjs", import.meta.url))], {
    encoding: "utf8", env: { ...process.env, BASE_SHA: base, GITHUB_SHA: head, GITHUB_WORKSPACE: repo },
  })
  assert.equal(result.status, 0, result.stderr)
} finally {
  rmSync(repo, { recursive: true, force: true })
}
