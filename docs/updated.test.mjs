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
assert.deepEqual(stale([change("M", page("2026-12-19"), page("2026-12-20", "New."))]), [])
assert.deepEqual(stale([change("A", "", page("2026-12-20"))]), [])
assert.deepEqual(stale([change("R100", page("2026-12-19"), page("2026-12-19"))]), [])
assert.deepEqual(stale([change("R90", page("2026-12-19"), page("2026-12-20", "New."))]), [])
assert.match(stale([change("M", page("2026-12-19"), page("2026-12-19", "New."))])[0], /move updated past 2026-12-19/)
assert.match(stale([change("R90", page("2026-12-19"), page("2026-12-19", "New."))])[0], /move updated past/)
assert.match(stale([change("M", page("2026-12-20"), page("2026-12-19", "New."))])[0], /move updated past/)
assert.match(stale([change("A", "", page())])[0], /set updated/)
assert.match(stale([change("M", page(), page(undefined, "New."))])[0], /set updated/)
