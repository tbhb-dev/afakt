// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A docs page whose content changes must move its date forward. The date is
// `updated`, or `generated.at` on a page with the knowledge base's fields.
// A rename keeps its date, and so does a page whose links only follow moved files.

import { posix } from "node:path"
import gfm from "remark-gfm"
import mdx from "remark-mdx"
import remark from "remark-parse"
import { unified } from "unified"
import { parse } from "yaml"

const markdown = unified().use(remark).use(gfm)

/** The date of the page's last change, or undefined when its frontmatter has none. */
export function updated(text) {
  const head = /^---\n([\s\S]*?)\n---/.exec(text)
  const data = head && parse(head[1])
  return /^\d{4}-\d{2}-\d{2}/.exec(data?.updated ?? data?.generated?.at ?? "")?.[0]
}

/** The site address of a docs page, without its trailing slash. */
function address(path) {
  const [, page] = /^docs\/src\/content\/docs\/(.+)\.mdx?$/.exec(path) ?? []
  return page === undefined ? undefined : ("/" + page).replace(/\/index$/, "")
}

/**
 * What the page says, for comparing two versions of it. Relative paths and site links
 * name files at their new places when those files moved.
 */
function content(text, path, moved, sites) {
  const target = url => {
    const [, site, suffix] = /^(\/(?!\/)[^#?]*)(.*)$/.exec(url) ?? []
    if (site) {
      const slash = site.endsWith("/") ? "/" : ""
      const destination = sites.get(slash ? site.slice(0, -1) : site)
      return destination === undefined ? url : destination + slash + suffix
    }
    const [, file, rest] = /^(?![/#]|\w+:)([^#?]+)(.*)$/.exec(url) ?? []
    if (!file) return url
    const full = posix.join(posix.dirname(path), file)
    return (moved.get(full) ?? full) + rest
  }
  const quoted = (code, before, resolve = target) =>
    code.replace(new RegExp(`(${before})(["'])([^"']+)\\2`, "g"), (_, start, quote, url) => start + quote + resolve(url) + quote)
  const clean = node => {
    const { position: _position, data: _data, ...rest } = node
    if (node.url) rest.url = target(node.url)
    if (node.type === "html") rest.value = quoted(node.value, "\\b(?:href|src)=")
    if (node.type === "mdxjsEsm") rest.value = quoted(node.value, "\\b(?:from|import)\\s+",
      specifier => /^(?:\.\.?\/)/.test(specifier) ? target(specifier) : specifier)
    if (node.attributes) {
      rest.attributes = node.attributes.map(({ type, name, value }) => ({
        type, name, value: /^(href|src)$/.test(name) && typeof value === "string" ? target(value) : value?.value ?? value,
      }))
    }
    if (node.children) rest.children = node.children.map(clean)
    return rest
  }
  const [head, front] = /^---\n([\s\S]*?)\n---/.exec(text) ?? ["", ""]
  const fields = JSON.stringify(parse(front), (_, value) =>
    typeof value === "string" && !value.startsWith("/") && /^[\w./-]+\.mdx?$/.test(value) ? target(value) : value)
  const parser = path.endsWith(".mdx") ? markdown().use(mdx) : markdown()
  return fields + JSON.stringify(clean(parser.parse(text.slice(head.length))))
}

/** The UTC date one day before a YYYY-MM-DD date. */
const dayBefore = day => new Date(Date.parse(day + "T00:00:00Z") - 86400000).toISOString().slice(0, 10)

function siteAddresses(moved) {
  const sites = new Map()
  for (const [from, to] of moved) {
    const oldAddress = address(from)
    const newAddress = address(to)
    if (oldAddress !== undefined && newAddress !== undefined) sites.set(oldAddress, newAddress)
  }
  return sites
}

// A page with many rewritten links can have low Git rename similarity.
// Confirm these candidates by comparing the entire page with its links resolved.
export function unchangedMove({ from, path, before, after }, moved) {
  const candidate = new Map(moved).set(from, path)
  const sites = siteAddresses(candidate)
  return content(before, from, candidate, sites) === content(after, path, candidate, sites)
}

/**
 * Pages that changed without a current `updated` date. Each change has the
 * git status (A, M or R<score>), its path, its old path in `from` if it moved, and the
 * page text before and after. `moved` has the old and new path of every moved file.
 * A date is current when it moved past the base's date, or when it stayed and
 * already matches the change: `today` (the head commit's UTC date) or the day before,
 * for an author west of UTC. No date may be later than `today`.
 *
 * In a merge group or a push, `today` is the merge commit's date, so a change
 * that keeps a same-day date fails if it merges two or more days later.
 */
export function stale(changes, today, moved = new Map()) {
  const sites = siteAddresses(moved)
  const failures = []
  for (const { status, path, from = path, before, after } of changes) {
    if (status !== "A" && content(before, from, moved, sites) === content(after, path, moved, sites)) continue
    const now = updated(after)
    const was = updated(before) ?? ""
    if (!now) failures.push(`${path}: set updated: "YYYY-MM-DD"`)
    else if (now > today) failures.push(`${path}: updated ${now} is later than this change, ${today}`)
    else if (status !== "A" && (now < was || (now === was && now < dayBefore(today)))) {
      failures.push(`${path}: content changed, so move updated past ${was}`)
    }
  }
  return failures
}
