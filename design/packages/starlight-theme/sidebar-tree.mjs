// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The sidebars of two pages with the same entries differ only in which links are current and
// which groups are open. Rendering one for each page costs pages × links, so a tree is rendered
// once with all of them current and open, and each page leaves out what isn't so for it.

const trees = new Map()
// The attributes that a page can leave out. `open` is one only inside a `details` tag.
const MARKS = /( aria-current="page"| open(?<=<details[^<>]* open)(?=[\s=>]))/

export const allCurrent = entries => entries.map(entry => entry.type === "link"
  ? { ...entry, isCurrent: true }
  : { ...entry, collapsed: false, entries: allCurrent(entry.entries) })

// What one page shows of its tree. The key holds all else that the entries say.
function read(entries) {
  const current = []
  const open = []
  function visit(entries) {
    let holds = false
    const shown = entries.map(({ isCurrent, collapsed, entries: below, ...rest }) => {
      if (rest.type === "link") {
        current.push(isCurrent)
        holds ||= isCurrent
        return rest
      }
      const at = open.push(false) - 1
      const group = visit(below)
      open[at] = group.holds || !collapsed
      holds ||= group.holds
      return [rest, group.shown]
    })
    return { holds, shown }
  }
  return { key: JSON.stringify(visit(entries).shown), current, open }
}

// `render` returns the HTML of the tree of `allCurrent(entries)`.
export async function sidebarTree(entries, render) {
  const { key, current, open } = read(entries)
  let parts = trees.get(key)
  if (!parts) {
    parts = String(await render()).split(MARKS)
    const marks = parts.filter((_, i) => i % 2)
    const groups = marks.filter(mark => mark === " open").length
    if (groups !== open.length || marks.length - groups !== current.length) {
      throw new Error("Starlight's sidebar markup changed. Review sidebar-tree.mjs.")
    }
    trees.set(key, parts)
  }
  let link = 0
  let group = 0
  return parts.map((part, i) => i % 2 === 0 || (part === " open" ? open[group++] : current[link++]) ? part : "").join("")
}
