// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { dirname, join } from "node:path"
import { buildSidebar } from "./index.mjs"

const root = mkdtempSync(join(tmpdir(), "sidebar-"))
function write(file, source) {
  const path = join(root, file)
  mkdirSync(dirname(path), { recursive: true })
  writeFileSync(path, source)
}
function page(file, sidebar = "") {
  write(file, `---\ntitle: Page\n${sidebar}---\n`)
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
  write("group/made-from-data/_sidebar.yaml", "link: true\n")
  page("z-last.md")
  page("z-last-child.md")
  const want = [
    { slug: "index", label: "Overview" },
    { slug: "first", label: "First" },
    group("Renamed", [{ slug: "group" }, { label: "Made from data", link: "/group/made-from-data/" }]),
    { slug: "second" },
    { slug: "flat/page" },
    group("0001 Workload storage", [{ slug: "flat/0001-workload-storage" }]),
    { slug: "z-last" },
    { slug: "z-last-child" },
  ]
  assert.deepEqual(buildSidebar(root), want)
  page("new-folder/index.md", "slug: custom\n")
  want.splice(-2, 0, group("New folder", [{ slug: "custom" }]))
  assert.deepEqual(buildSidebar(root), want)
  write("new-folder/_sidebar.yaml", "hidden: true\n")
  want.splice(-3, 1)
  assert.deepEqual(buildSidebar(root), want)
} finally {
  rmSync(root, { recursive: true, force: true })
}
