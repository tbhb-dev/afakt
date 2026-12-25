// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// What the page of rule drafts and its Markdown copy show. It doesn't import astro:content,
// whose schema drops each field that it doesn't know, and so that a test can render it alone.

import { existsSync, readFileSync } from "node:fs"
import { resolve } from "node:path"
import { fileURLToPath, pathToFileURL } from "node:url"
import { isDeepStrictEqual } from "node:util"
import { parse } from "yaml"
import { draftsNote, verificationLabel } from "./count"
import { inline, inlineMarkdown, proseLink, type InlinePart } from "./inline"
import { link, page } from "./markdown"
import { compare, type Change, type Entry } from "./rule-changes"
import { COMES_FROM, target } from "./target"

export const draftsPath = "/knowledge/engineering/rules/drafts/"
export const title = "Rule drafts"
export const description = "These rules are in force on main, and the maintainer hasn't confirmed them yet."
export const unknown = "This build doesn't know which rules changed. To find out, run `node docs/rule-changes.mjs` in a full checkout, then build the site."
export const unchanged = "No rule has changed since the confirmed state."
export const draftTopics = "Every rule of these topics waits for an approval, because the topic is a draft."
export const unpublished = "Not on `main` yet"

/** A value is a list of items, each with its lines and its 1-based place in a changed list. */
export type Value = { place?: number; lines: InlinePart[][] }[]

const repository = "https://github.com/tbhb-dev/afakt/"
const labels: Record<string, string> = {
  title: "Title", description: "Description", type: "Type",
  "x-afakt-id": "ID", "x-afakt-rules-status": "Status",
  "x-afakt-scope": "Scope", "x-afakt-exceptions": "Exceptions",
  "x-afakt-relations": "Relations", "x-afakt-retired-rules": "Retired rules",
  level: "Level", rule: "Rule", reason: "Reason", verification: "Verified by",
}
const relationLabels: Record<string, string> = {
  "explained-by": "Explained by", "see-also": "See also",
  "derived-from": COMES_FROM, "superseded-by": "Replaced by",
}
const prosaic = new Set(["rule", "reason", "x-afakt-scope"])
const diffed = new Set(["x-afakt-exceptions", "x-afakt-retired-rules", "x-afakt-relations", "verification"])

const text = (value: string) => ({ kind: "text" as const, value })
// Everything but a short text shows as JSON, so that no part of it gets lost.
const plain = (value: unknown): InlinePart => typeof value === "string" && !value.includes("\n")
  ? text(value) : { kind: "code", value: JSON.stringify(value) }

function relationItems(value: unknown): [string, unknown][] | undefined {
  if (!value || typeof value !== "object" || Array.isArray(value)) return undefined
  const items: [string, unknown][] = []
  for (const [relation, targets] of Object.entries(value as Record<string, unknown>).sort(([a], [b]) => a.localeCompare(b))) {
    if (!Array.isArray(targets)) return undefined
    for (const one of targets) items.push([relation, one])
  }
  return items
}

function asList(name: string, value: unknown): unknown[] | undefined {
  if (!diffed.has(name)) return undefined
  if (name === "x-afakt-relations") return relationItems(value)
  return Array.isArray(value) ? value : undefined
}

const placed = "The numbers in parentheses give each item's place in its list."

export function diffList<T>(before: T[], now: T[]) {
  const numbered = (items: T[]) => items.map((item, i) => ({ place: i + 1, item }))
  const old = numbered(before)
  const fresh = numbered(now)
  // For each old item that is still there, its place in the new list.
  const kept: number[] = []
  const removed = old.filter(({ item }) => {
    const place = now.findIndex((other, i) => !kept.includes(i) && isDeepStrictEqual(item, other))
    if (place !== -1) kept.push(place)
    return place === -1
  })
  const keptSet = new Set(kept)
  const added = fresh.filter((_, i) => !keptSet.has(i))
  // A place that doesn't rise means that items of both lists changed their order.
  if (kept.some((place, i) => i > 0 && place < kept[i - 1]!)) {
    const order = removed.length || added.length ? "The order changed, and items changed, too." : "Only the order changed."
    return { whole: true, before: old, now: fresh, note: `${order} ${placed}` }
  }
  const same = kept.length
  return { whole: false, before: removed, now: added, note: same ? `${same} ${same === 1 ? "other is" : "others are"} the same. ${placed}` : placed }
}

function relationTarget(value: unknown, file: string, today: Map<string, Record<string, unknown>>, address?: string): InlinePart[] {
  if (typeof value !== "string") return [plain(value)]
  if (address === undefined) return [text(value)]
  const href = proseLink(value, file, address)
  const to = target(file, value)
  let name: unknown
  if (to && "collection" in to) {
    if (to.collection === "rules") name = today.get(to.id)?.title
    else if (to.collection === "docs") {
      const path = fileURLToPath(new URL(value, pathToFileURL(resolve(file))))
      if (existsSync(path)) {
        const front = readFileSync(path, "utf8").split(/^---\s*$/m)[1]
        if (front) name = (parse(front) as Record<string, unknown> | null)?.title
      }
    }
  }
  return [{ kind: "link", href, label: [text(typeof name === "string" ? name : value)] }]
}

function showRelations(items: [string, unknown][], file: string, today: Map<string, Record<string, unknown>>, address?: string): InlinePart[][][] {
  return items.map(([relation, one]) =>
    [[text(`${relationLabels[relation] ?? relation} `), ...relationTarget(one, file, today, address)]])
}

function show(name: string, value: unknown, topic: string, today: Map<string, Record<string, unknown>>, address?: string): InlinePart[][][] | undefined {
  if (value === undefined) return undefined
  const file = `src/rules/${topic}.yaml`
  const prose = (value: unknown) => typeof value === "string"
    ? inline(value, file, address) : [plain(value)]
  if (prosaic.has(name)) return [[prose(value)]]
  if (name === "x-afakt-exceptions" && Array.isArray(value)) return value.map(one => [prose(one)])
  if (name === "x-afakt-retired-rules" && Array.isArray(value)) return value.map(one => [[plain(one)]])
  if (name === "x-afakt-relations") {
    const items = relationItems(value)
    if (items) return showRelations(items, file, today, address)
  }
  if (name === "verification" && Array.isArray(value)) {
    return value.map(({ method, program, shows, ...others }) => [
      [text(verificationLabel[method as "test"] ?? String(method)), ...program === undefined ? [] : [text(" "), { kind: "code" as const, value: String(program) }]],
      prose(shows),
      ...Object.entries(others).map(([name, value]) => [text(`${name}: `), plain(value)]),
    ])
  }
  return [[[plain(value)]]]
}

function links({ commit, pr }: Change) {
  if (!commit) return []
  return [pr ? { label: `#${pr}`, href: `${repository}pull/${pr}` } : { label: commit.slice(0, 9), href: `${repository}commit/${commit}` }]
}

const addressOf = (topic: string) => `/knowledge/${topic.replace("/", "/rules/")}/`

function view(entry: Entry, today: Map<string, Record<string, unknown>>) {
  const address = addressOf(entry.topic)
  const both = entry.kind === "changed"
  const href = entry.kind === "removed" ? undefined : entry.id === entry.topic ? address : `${address}#${entry.id}`
  return {
    id: entry.id, href,
    badge: { new: "New", changed: "Changed", removed: "Removed" }[entry.kind],
    day: entry.touches.at(-1)!.day,
    links: [...new Map(entry.touches.flatMap(links).map(one => [one.href, one])).values()],
    unpublished: entry.touches.some(({ commit }) => !commit),
    both,
    fields: entry.fields.map(({ name, before, now }) => {
      const beforeList = both ? asList(name, before) : undefined
      const nowList = both ? asList(name, now) : undefined
      const diff = beforeList && nowList ? diffList(beforeList, nowList) : undefined
      const side = (value: unknown, sideAddress?: string): Value | undefined => {
        if (diff) {
          const entries = value as { place: number; item: unknown }[]
          const raw = entries.map(({ item }) => item)
          const shown = name === "x-afakt-relations"
            ? showRelations(raw as [string, unknown][], `src/rules/${entry.topic}.yaml`, today, sideAddress)
            : show(name, raw, entry.topic, today, sideAddress)
          return shown?.map((lines, i) => ({ place: entries[i]!.place, lines }))
        }
        return show(name, value, entry.topic, today, sideAddress)?.map(lines => ({ lines }))
      }
      return {
        label: labels[name] ?? name,
        note: diff?.note,
        // Old text gets no address, because its links may be gone.
        before: side(diff ? diff.before : before),
        now: side(diff ? diff.now : now, address),
      }
    }),
  }
}

/** The page's content. Without a count, the build doesn't know which rules changed. */
export function drafts(output: string | undefined, files: Record<string, string>, confirmed: string) {
  const comparison = compare(output, files, confirmed)
  const today = new Map(Object.entries(files).map(([file, text]) => [file.replace(/\.yaml$/, ""), parse(text) as Record<string, unknown>]))
  // The entries come by topic, in the order that the page has.
  const topics = Map.groupBy(comparison?.entries ?? [], ({ topic }) => topic)
  return {
    count: comparison?.entries.length,
    end: comparison && { label: comparison.end.slice(0, 9), hash: comparison.end, href: `${repository}commit/${comparison.end}` },
    topics: [...topics].map(([topic, entries]) => ({
      title: entries[0]!.title,
      href: today.has(topic) ? addressOf(topic) : undefined,
      entries: entries.map(entry => view(entry, today)),
    })),
    unapproved: [...today].filter(([, data]) => data["x-afakt-rules-status"] === "draft")
      .map(([topic, data]) => ({ title: String(data.title), href: addressOf(topic) })),
  }
}

export type Drafts = ReturnType<typeof drafts>

export function siteDrafts() {
  const files = import.meta.glob<string>("../rules/**/*.yaml", { eager: true, query: "?raw", import: "default" })
  // Bazel builds read :rule_changes's output (which is `null` when absent). `astro dev` runs in the workspace.
  const output = import.meta.env.DEV
    ? import.meta.glob<string>("../../rule-changes.json", { eager: true, query: "?raw", import: "default" })
    : import.meta.glob<string>("../../rule-changes.build.json", { eager: true, query: "?raw", import: "default" })
  const confirmed = import.meta.glob<string>("../../rules-confirmed.json", { eager: true, query: "?raw", import: "default" })
  const below = Object.entries(files).map(([path, text]) => [path.slice("../rules/".length), text])
  return drafts(Object.values(output)[0], Object.fromEntries(below), Object.values(confirmed)[0]!)
}

const markdownList = (value: Value, indent = "") =>
  value.map(({ place, lines }) => `${indent}- ${place === undefined ? "" : `(${place}) `}${lines.map(inlineMarkdown).join(" — ")}`).join("\n")

export function draftsMarkdown({ count, end, topics, unapproved }: Drafts) {
  const side = (value?: Value) => value === undefined ? "  - Not there" : value.length === 0 ? "  - None" : markdownList(value, "  ")
  const entry = ({ id, href, badge, day, links, unpublished: local, both, fields }: ReturnType<typeof view>) => [
    `### ${link(id, href)}`,
    [badge, day, ...links.map(one => link(one.label, one.href)), local ? unpublished : undefined].filter(Boolean).join(" · "),
    ...fields.map(({ label, note, before, now }) => [`**${label}**`, ...note ? [note] : [], both
      ? `- Before:\n${side(before)}\n- Now:\n${side(now)}`
      : markdownList(now ?? before!)].join("\n\n")),
  ].join("\n\n")
  return page(title, description, [
    ...count === undefined ? [unknown] : [
      draftsNote(count),
      `This page shows the rules of \`main\` at commit ${link(`\`${end!.hash}\``, end!.href)}. A confirmation names this commit.`,
      ...count ? [] : [unchanged],
    ],
    ...topics.flatMap(({ title, href, entries }) => [`## ${link(title, href)}`, ...entries.map(entry)]),
    ...unapproved.length ? [
      "## Draft topics", draftTopics, unapproved.map(({ title, href }) => `- ${link(title, href)}`).join("\n"),
    ] : [],
  ].join("\n\n"))
}
