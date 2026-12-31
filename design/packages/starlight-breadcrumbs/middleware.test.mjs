// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { onRequest } from "./middleware.mjs"

const link = (label, href, isCurrent = false) => ({ type: "link", label, href, isCurrent })

// The breadcrumbs of a page, and the links that are current afterward.
function visit(pathname, title, current, data) {
  const list = [link("Overview", "/records/", current === "/records/"), link("First", "/records/first/")]
  const sidebar = [{ type: "group", label: "Records", entries: list }]
  const starlightRoute = { sidebar, entry: { data: { title, ...data } } }
  onRequest({ locals: { starlightRoute }, url: new URL(pathname, "https://docs.invalid") })
  return {
    crumbs: starlightRoute.breadcrumbs.map(({ label, href }) => [label, href]),
    current: list.filter(item => item.isCurrent).map(item => item.href),
  }
}

const records = ["Records", "/records/"]
const overview = ["Overview", "/records/"]

// A listed page is current already.
assert.deepEqual(visit("/records/", "Records", "/records/"), { crumbs: [records, overview], current: ["/records/"] })

// Two levels below a listed page, which becomes the current one.
assert.deepEqual(visit("/records/first/disk-space/full/", "Full disk"), {
  crumbs: [records, ["First", "/records/first/"], ["Disk space", "/records/first/disk-space/"], ["Full disk", "/records/first/disk-space/full/"]],
  current: ["/records/first/"],
})

// A page that hides itself beside listed ones goes below their overview.
assert.deepEqual(visit("/records/secret/", "Hidden page"), {
  crumbs: [records, overview, ["Hidden page", "/records/secret/"]],
  current: ["/records/"],
})

// Folders without pages of their own get no link.
assert.deepEqual(visit("/records/guest/v1/exec/", "exec", undefined, { folderPages: false }).crumbs, [records, overview, ["exec", "/records/guest/v1/exec/"]])

// Nothing above the page is in the sidebar.
assert.deepEqual(visit("/elsewhere/page/", "Alone"), { crumbs: [["Alone", "/elsewhere/page/"]], current: [] })

// A title of more than 60 characters gives way to the name in the address.
for (const [length, label] of [[60, "x".repeat(60)], [61, "own-machine"]]) {
  assert.deepEqual(visit("/records/own-machine/", "x".repeat(length)).crumbs.at(-1), [label, "/records/own-machine/"])
}
