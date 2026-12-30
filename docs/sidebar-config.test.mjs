// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { spawnSync } from "node:child_process"
import { readdirSync } from "node:fs"
import { basename, join } from "node:path"

const cue = join(process.env.RUNFILES_DIR, process.env.CUE_BIN)
function vet(files, input) {
  const result = spawnSync(cue, ["vet", "-c", "docs/cue/definitions.cue", "docs/cue/sidebar.cue", ...files, "-d", "#SidebarFolder"], { input, encoding: "utf8" })
  if (result.error) throw result.error
  if (result.status !== 0) throw new Error(result.stderr)
}
const root = "docs/src/content/docs"
const files = readdirSync(root, { recursive: true })
  .filter(name => basename(name) === "_sidebar.yaml")
  .map(name => join(root, name))
assert.ok(files.length)
vet(files)
vet(["yaml:", "-"], "label: Example\norder: 1.5\nflatten: true\nhidden: false\n")
vet(["yaml:", "-"], "link: true\npages: {drafts: Rule drafts}\n")
vet(["yaml:", "-"], "link: true\ngroup: true\npages: {core: Core}\n")
assert.throws(() => vet(["yaml:", "-"], "group: true\n"), /link/)
for (const settings of ["pages: {drafts: Drafts}\n", "link: false\npages: {drafts: Drafts}\n"]) {
  assert.throws(() => vet(["yaml:", "-"], settings), /link/, settings)
}
assert.throws(() => vet(["yaml:", "-"], "unknown: true\n"), /unknown.*not allowed/)
console.log(`Validated ${files.length} sidebar configuration files with CUE`)
