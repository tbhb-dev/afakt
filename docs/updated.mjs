// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A docs page whose content changes must move its date forward. The date is
// `updated`, or `generated.at` on a page with the knowledge base's fields.
// A rename keeps its date, and so does a change that touches only link targets.

import { parse } from "yaml"

/** The date of the page's last change, or undefined when its frontmatter has none. */
export function updated(text) {
  const head = /^---\n([\s\S]*?)\n---/.exec(text)
  const data = head && parse(head[1])
  return /^\d{4}-\d{2}-\d{2}/.exec(data?.updated ?? data?.generated?.at ?? "")?.[0]
}

/** The page without the targets of its links, images, imports and frontmatter paths. */
const words = text => text
  .replace(/(\]\(|^\[[^\]]+\]:\s*|\b(?:href|src|from|import)\s*=?\s*["'])[^\s"')]+/gm, "$1")
  .replace(/^---\n[\s\S]*?\n---/, head => head.replace(/[\w./-]+\.mdx?\b/g, ""))

/** The UTC date one day before a YYYY-MM-DD date. */
const dayBefore = day => new Date(Date.parse(day + "T00:00:00Z") - 86400000).toISOString().slice(0, 10)

/**
 * Pages that changed without a current `updated` date. Each change has the
 * git status (A, M or R<score>), its path, and the page text before and after.
 * A date is current when it moved past the base's date, or when it stayed and
 * already matches the change: `today` (the head commit's UTC date) or the day before,
 * for an author west of UTC. No date may be later than `today`.
 *
 * In a merge group or a push, `today` is the merge commit's date, so a change
 * that keeps a same-day date fails if it merges two or more days later.
 */
export function stale(changes, today) {
  const failures = []
  for (const { status, path, before, after } of changes) {
    if (status !== "A" && words(before) === words(after)) continue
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
