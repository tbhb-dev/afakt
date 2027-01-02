// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { syncBuiltinESMExports } from "node:module"
import path, { dirname, join } from "node:path"
import { buildSidebar } from "./index.mjs"

const root = mkdtempSync(join(tmpdir(), "sidebar-"))
function write(file, source) {
  const path = join(root, file)
  mkdirSync(dirname(path), { recursive: true })
  writeFileSync(path, source)
}
function page(file, fields = "") {
  write(file, `---\ntitle: Page\n${fields}---\n`)
}
const group = (label, items) => ({ label, collapsed: true, items })
try {
  page("index.md", "sidebar: {label: Overview}\n")
  page("first.md", "sidebar: {order: 1, label: First}\n")
  write("group/_sidebar.yaml", "label: Renamed\norder: 2\n")
  page("group/index.mdx")
  page("second.md", "sidebar: {order: 3}\n")
  page("omit.md", "slug: hidden-page\nsidebar: {hidden: true}\n")
  write("private/_sidebar.yaml", "hidden: true\n")
  page("private/index.md")
  write("empty/image.svg", "<svg/>")
  write("flat/_sidebar.yaml", "flatten: true\n")
  page("flat/page.md", "sidebar: {order: 4}\n")
  page("flat/0001-workload-storage/index.md")
  write("group/made-from-data/_sidebar.yaml", "link: true\npages: {drafts: Drafts}\n")
  write("group/no-order/_sidebar.yaml", "link: true\n")
  write("z-data/_sidebar.yaml", "link: true\ngroup: true\npages: {core: Core}\n")
  page("z-last.md")
  page("z-last-child.md")
  const want = [
    { slug: "index", label: "Overview" },
    { slug: "first", label: "First" },
    group("Renamed", [
      { slug: "group" }, { label: "Made from data", link: "/group/made-from-data/", attrs: { class: "large" } },
      { label: "Drafts", link: "/group/made-from-data/drafts/" }, { label: "No order", link: "/group/no-order/", attrs: { class: "large" } },
    ]),
    { slug: "second" },
    { slug: "flat/page" },
    group("0001 Workload storage", [{ slug: "flat/0001-workload-storage" }]),
    group("Z data", [{ label: "Overview", link: "/z-data/" }, { label: "Core", link: "/z-data/core/" }]),
    { slug: "z-last" },
    { slug: "z-last-child" },
  ]
  assert.deepEqual(buildSidebar(root), want)
  page("new-folder/index.md", "slug: custom\n")
  want.splice(-3, 0, group("New folder", [{ slug: "custom" }]))
  assert.deepEqual(buildSidebar(root), want)
  write("new-folder/_sidebar.yaml", "hidden: true\n")
  want.splice(-4, 1)
  assert.deepEqual(buildSidebar(root), want)

  // While somebody writes the settings, the file can be empty or hold only a comment.
  for (const source of ["", "# label: Later\n"]) {
    write("zz-unset/_sidebar.yaml", source)
    page("zz-unset/index.md")
    assert.deepEqual(buildSidebar(root).at(-1), group("Zz unset", [{ slug: "zz-unset" }]), JSON.stringify(source))
  }
  rmSync(join(root, "zz-unset"), { recursive: true })

  // Windows separates folders with a backslash, and the addresses still need slashes.
  const { relative, sep } = path
  try {
    Object.assign(path, { relative: path.win32.relative, sep: path.win32.sep })
    syncBuiltinESMExports()
    assert.deepEqual(buildSidebar(root), want)
  } finally {
    Object.assign(path, { relative, sep })
    syncBuiltinESMExports()
  }

  // A page has a mark while its design may not match the code.
  for (const [status, badge] of [
    ["wip", { text: "In progress", class: "page-mark" }],
    ["draft", { text: "Draft", class: "page-mark" }],
    ["approved"],
    ["retired"],
  ]) {
    page("z-last.md", `type: Architecture\nx-afakt-architecture-status: ${status}\n`)
    assert.deepEqual(buildSidebar(root).at(-2), { slug: "z-last", ...(badge && { badge }) }, status)
  }
  page("z-last.md", "type: Architecture\nx-afakt-architecture-status: gone\n")
  assert.throws(() => buildSidebar(root), /z-last\.md: No meaning for status "gone"/)
  page("z-last.md")
} finally {
  rmSync(root, { recursive: true, force: true })
}
