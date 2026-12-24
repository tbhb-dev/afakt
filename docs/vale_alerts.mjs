// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

/** The number of alerts for each path in a list of "COUNT PATH" lines. */
const counts = text =>
  new Map([...text.matchAll(/^(\d+) (.+)$/gm)].map(([, count, path]) => [path, Number(count)]))

/** Lines of the Vale baseline that a change added or raised. `moved` has the old and new path of every moved file. */
export function raised(before, after, moved = new Map()) {
  const old = counts(before)
  for (const [from, to] of moved) if (old.has(from)) old.set(to, old.get(from))
  return [...counts(after)]
    .filter(([path, count]) => count > (old.get(path) ?? 0))
    .map(([path, count]) => `.vale/alerts.txt: ${path} may have ${old.get(path) ?? 0} alerts, not ${count}. Fix the page.`)
}
