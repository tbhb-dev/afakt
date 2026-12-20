// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A docs page whose content changes must move its frontmatter `updated` date
// forward. A pure rename keeps its date.

/** The page's `updated` date, or undefined when its frontmatter has none. */
export function updated(text) {
  const head = /^---\n([\s\S]*?)\n---/.exec(text)
  return head && /^updated:\s*["']?(\d{4}-\d{2}-\d{2})["']?\s*$/m.exec(head[1])?.[1]
}

/**
 * Pages that changed without a later `updated` date. Each change has the
 * git status (A, M or R<score>), its path, and the page text before and after.
 */
export function stale(changes) {
  const failures = []
  for (const { status, path, before, after } of changes) {
    if (status === "R100") continue
    const now = updated(after)
    if (!now) failures.push(`${path}: set updated: "YYYY-MM-DD"`)
    else if (status !== "A" && now <= (updated(before) ?? "")) {
      failures.push(`${path}: content changed, so move updated past ${updated(before)}`)
    }
  }
  return failures
}
