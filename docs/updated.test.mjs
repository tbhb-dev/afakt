// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { stale, updated } from "./updated.mjs"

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
assert.match(check([change("M", shared("2026-12-19T00:00:00Z"), shared("2026-12-19T00:00:00Z") + "New.\n")])[0], /move updated past/)
// The older list of contributors has no single date.
assert.equal(updated('---\ngenerated:\n  - at: "2026-12-20T00:00:00Z"\n---\n'), undefined)

// Only link targets changed.
const old = page("2026-12-01", 'import A from "../a.mjs"\n[a](../a.md#b) ![b](b.svg) <a href="/x/">c</a>\n\n[d]: ../d.md')
const moved = old.replaceAll("../", "../../e/").replace("b.svg", "f/b.svg").replace("/x/", "/y/")
assert.notEqual(old, moved)
assert.deepEqual(check([change("R90", old, moved)]), [])
assert.deepEqual(check([change("R90", shared("2026-12-01T00:00:00Z"), shared("2026-12-01T00:00:00Z").replace("index.md", "../index.md"))]), [])
assert.match(check([change("R90", old, moved.replace("[a]", "[new]"))])[0], /move updated past/)
