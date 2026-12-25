// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { execFileSync, spawnSync } from "node:child_process"
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { fileURLToPath } from "node:url"
import { raised } from "./vale_alerts.mjs"

// The Vale baseline only shrinks, and a line follows its file.
assert.deepEqual(raised("# Note\n3 a.md\n1 b.md\n", "2 a.md\n"), [])
assert.deepEqual(raised("3 a.md\n", "3 c.md\n", new Map([["a.md", "c.md"]])), [])
assert.match(raised("3 a.md\n", "4 a.md\n")[0], /a\.md may have 3 alerts, not 4/)
assert.match(raised("3 a.md\n", "3 a.md\n1 b.md\n")[0], /b\.md may have 0 alerts, not 1/)

// The check compares the lists of two commits.
const repo = mkdtempSync(join(tmpdir(), "vale-alerts-"))
try {
  const git = (...args) => execFileSync("git", ["-C", repo, ...args], { encoding: "utf8" }).trim()
  git("init", "-q")
  git("config", "user.name", "Test")
  git("config", "user.email", "test@example.com")
  git("config", "commit.gpgsign", "false")
  mkdirSync(join(repo, ".vale"))
  const commit = count => {
    writeFileSync(join(repo, ".vale/alerts.txt"), `${count} a.md\n`)
    git("add", ".")
    git("commit", "-qm", `${count} alerts`)
    return git("rev-parse", "HEAD")
  }
  const [three, four] = [commit(3), commit(4)]
  const check = (base, head) => spawnSync(process.execPath, [fileURLToPath(new URL("./vale_alerts_check.mjs", import.meta.url))], {
    encoding: "utf8", env: { ...process.env, BASE_SHA: base, GITHUB_SHA: head, GITHUB_WORKSPACE: repo },
  })
  assert.equal(check(four, three).status, 0)
  const failed = check(three, four)
  assert.equal(failed.status, 1)
  assert.match(failed.stderr, /a\.md may have 3 alerts, not 4/)
} finally {
  rmSync(repo, { recursive: true, force: true })
}
