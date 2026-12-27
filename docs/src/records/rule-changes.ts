// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Which rules differ from their confirmed state. docs/rule-changes.mjs writes what it reads.

import { createHash } from "node:crypto"
import { isDeepStrictEqual } from "node:util"
import { parse } from "yaml"

type Fields = Record<string, unknown>
/** A commit of main, or without one, what isn't on main yet. */
export type Change = { commit?: string; day?: string; pr?: number }
type Output = {
  end: string
  changes: (Change & { files: Record<string, [string | null, string | null]> })[]
  since: Record<string, number>
  checksum: string
}
export type Entry = {
  id: string
  kind: "new" | "changed" | "removed"
  topic: string
  title: string
  /** The fields that differ. A value is undefined where the field is absent. */
  fields: { name: string; before: unknown; now: unknown }[]
  touches: Change[]
}

type Found = { topic: string; title: string; value: Fields }

/** The rules by their ID, and each topic's own fields by the topic. */
function records(files: [string, string | null][]) {
  const found = new Map<string, Found>()
  for (const [file, text] of files) {
    if (text === null) continue
    const topic = file.replace(/\.yaml$/, "")
    const { "x-afakt-rules": rules, ...own } = parse(text) as Fields
    const title = String(own.title)
    found.set(topic, { topic, title, value: own })
    for (const [id, value] of Object.entries((rules ?? {}) as Record<string, Fields>)) found.set(id, { topic, title, value })
  }
  return found
}

// An unpublished change is the newest.
const day = ({ touches }: Entry) => touches.at(-1)!.day ?? "9999"

// The topics by their newest entry, and the entries of a topic by their own day. With the same day, by ID.
function newestFirst(entries: Entry[]) {
  const newest = new Map<string, string>()
  for (const entry of entries) if (day(entry) > (newest.get(entry.topic) ?? "")) newest.set(entry.topic, day(entry))
  return entries.sort((a, b) => newest.get(b.topic)!.localeCompare(newest.get(a.topic)!) || a.topic.localeCompare(b.topic) ||
    day(b).localeCompare(day(a)) || a.id.localeCompare(b.id))
}

/**
 * The entries to confirm, by the path of each rule file below src/rules.
 * Undefined means unknown: the script's output is missing, or isn't about these files.
 */
export function compare(output: string | undefined, files: Record<string, string>, confirmed: string) {
  if (output === undefined) return undefined
  const parsed = JSON.parse(output) as Output | null
  if (parsed === null) return undefined
  const { end, changes, since, checksum } = parsed
  const sorted = Object.entries(files).sort(([a], [b]) => a < b ? -1 : 1)
  if (createHash("sha256").update(JSON.stringify([sorted, confirmed])).digest("hex") !== checksum) return undefined

  const touched = new Map<string, { change: Change; was: Found | undefined }[]>()
  for (const [index, { files, ...change }] of changes.entries()) {
    // All files of a change together, so that a rule that only moves isn't touched.
    const [before, after] = ([0, 1] as const).map(side => records(Object.entries(files).map(([file, texts]) => [file, texts[side]])))
    for (const id of new Set([...before!.keys(), ...after!.keys()])) {
      const was = before!.get(id)
      if (index < (since[id] ?? since.all!) || isDeepStrictEqual(was?.value, after!.get(id)?.value)) continue
      touched.set(id, [...touched.get(id) ?? [], { change, was }])
    }
  }

  const today = records(sorted)
  const entries: Entry[] = []
  for (const [id, touches] of touched) {
    const [was, is] = [touches[0]!.was, today.get(id)]
    if (isDeepStrictEqual(was?.value, is?.value)) continue
    // A removed record was where its last change found it.
    const { topic, title } = is ?? touches.at(-1)!.was!
    const names = new Set([...Object.keys(was?.value ?? {}), ...Object.keys(is?.value ?? {})])
    entries.push({
      id, topic, title: today.get(topic)?.title ?? title,
      kind: !was ? "new" : !is ? "removed" : "changed",
      fields: [...names].map(name => ({ name, before: was?.value[name], now: is?.value[name] }))
        .filter(({ before, now }) => !isDeepStrictEqual(before, now)),
      touches: touches.map(({ change }) => change),
    })
  }
  return { end, entries: newestFirst(entries) }
}
