// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A docs page whose content changes must move its frontmatter `updated` date
// forward. A pure rename keeps its date.

/** The page's `updated` date, or undefined when its frontmatter has none. */
export function updated(text) {
  const head = /^---\n([\s\S]*?)\n---/.exec(text)
  return head && /^updated:\s*["']?(\d{4}-\d{2}-\d{2})["']?\s*$/m.exec(head[1])?.[1]
}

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
    if (status === "R100") continue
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
