// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// What the page of rule drafts and its Markdown copy show. It doesn't import astro:content,
// whose schema drops each field that it doesn't know, and so that a test can render it alone.

import { parse } from "yaml"
import { draftsNote, verificationLabel } from "./count"
import { inline, inlineMarkdown, type InlinePart } from "./inline"
import { link, page } from "./markdown"
import { compare, type Change, type Entry } from "./rule-changes"

export const draftsPath = "/knowledge/engineering/rules/drafts/"
export const title = "Rule drafts"
export const description = "These rules are in force on main, and the maintainer hasn't confirmed them yet."
export const unknown = "This build doesn't know which rules changed. To find out, run `node docs/rule-changes.mjs` in a full checkout, then build the site."
export const unchanged = "No rule has changed since the confirmed state."
export const draftTopics = "Every rule of these topics waits for an approval, because the topic is a draft."
export const unpublished = "Not on `main` yet"

/** A value is a list of items, and an item is a list of lines. */
export type Value = InlinePart[][][]

const repository = "https://github.com/tbhb-dev/afakt/"
const labels: Record<string, string> = {
  level: "Level", rule: "Rule", reason: "Reason", verification: "Verified by",
  "x-afakt-scope": "Scope", "x-afakt-exceptions": "Exceptions",
}
const prosaic = new Set(["rule", "reason", "x-afakt-scope"])

const text = (value: string): InlinePart => ({ kind: "text", value })
// Everything but a short text shows as JSON, so that no part of it gets lost.
const plain = (value: unknown): InlinePart => typeof value === "string" && !value.includes("\n")
  ? text(value) : { kind: "code", value: JSON.stringify(value) }

function show(name: string, value: unknown, topic: string, address?: string): Value | undefined {
  if (value === undefined) return undefined
  const prose = (value: unknown) => typeof value === "string"
    ? inline(value, `src/rules/${topic}.yaml`, address) : [plain(value)]
  if (prosaic.has(name)) return [[prose(value)]]
  if (name === "x-afakt-exceptions" && Array.isArray(value)) return value.map(one => [prose(one)])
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

function view(entry: Entry) {
  const address = addressOf(entry.topic)
  const href = entry.kind === "removed" ? undefined : entry.id === entry.topic ? address : `${address}#${entry.id}`
  return {
    id: entry.id, href,
    badge: { new: "New", changed: "Changed", removed: "Removed" }[entry.kind],
    day: entry.touches.at(-1)!.day,
    links: [...new Map(entry.touches.flatMap(links).map(one => [one.href, one])).values()],
    unpublished: entry.touches.some(({ commit }) => !commit),
    both: entry.kind === "changed",
    fields: entry.fields.map(({ name, before, now }) => ({
      label: labels[name] ?? name,
      // Old text gets no address, because its links may be gone.
      before: show(name, before, entry.topic),
      now: show(name, now, entry.topic, address),
    })),
  }
}

/** The page's content. Without a count, the build doesn't know which rules changed. */
export function drafts(output: string | undefined, files: Record<string, string>, confirmed: string) {
  const comparison = compare(output, files, confirmed)
  const today = new Map(Object.entries(files).map(([file, text]) => [file.replace(/\.yaml$/, ""), parse(text)]))
  // The entries are newest first, so the topics come in that order, too.
  const topics = Map.groupBy(comparison?.entries ?? [], ({ topic }) => topic)
  return {
    count: comparison?.entries.length,
    end: comparison && { label: comparison.end.slice(0, 9), hash: comparison.end, href: `${repository}commit/${comparison.end}` },
    topics: [...topics].map(([topic, entries]) => ({
      title: entries[0]!.title,
      href: today.has(topic) ? addressOf(topic) : undefined,
      entries: entries.map(view),
    })),
    unapproved: [...today].filter(([, data]) => data["x-afakt-rules-status"] === "draft")
      .map(([topic, data]) => ({ title: String(data.title), href: addressOf(topic) })),
  }
}

export type Drafts = ReturnType<typeof drafts>

export function siteDrafts() {
  const files = import.meta.glob<string>("../rules/**/*.yaml", { eager: true, query: "?raw", import: "default" })
  // The jobs that publish the site write this file with rule-changes.mjs.
  const output = import.meta.glob<string>("../../rule-changes.json", { eager: true, query: "?raw", import: "default" })
  const confirmed = import.meta.glob<string>("../../rules-confirmed.json", { eager: true, query: "?raw", import: "default" })
  const below = Object.entries(files).map(([path, text]) => [path.slice("../rules/".length), text])
  return drafts(Object.values(output)[0], Object.fromEntries(below), Object.values(confirmed)[0]!)
}

const markdownList = (value: Value, indent = "") =>
  value.map(item => `${indent}- ${item.map(inlineMarkdown).join(" — ")}`).join("\n")

export function draftsMarkdown({ count, end, topics, unapproved }: Drafts) {
  const entry = ({ id, href, badge, day, links, unpublished: local, both, fields }: ReturnType<typeof view>) => [
    `### ${link(id, href)}`,
    [badge, day, ...links.map(one => link(one.label, one.href)), local ? unpublished : undefined].filter(Boolean).join(" · "),
    ...fields.map(({ label, before, now }) => `**${label}**\n\n` + (both
      ? `- Before:\n${before ? markdownList(before, "  ") : "  - Not there"}\n- Now:\n${now ? markdownList(now, "  ") : "  - Not there"}`
      : markdownList(now ?? before!))),
  ].join("\n\n")
  return page(title, description, [
    ...count === undefined ? [unknown] : [
      draftsNote(count),
      `Confirm up to commit ${link(`\`${end!.hash}\``, end!.href)}.`,
      ...count ? [] : [unchanged],
    ],
    ...topics.flatMap(({ title, href, entries }) => [`## ${link(title, href)}`, ...entries.map(entry)]),
    ...unapproved.length ? [
      "## Draft topics", draftTopics, unapproved.map(({ title, href }) => `- ${link(title, href)}`).join("\n"),
    ] : [],
  ].join("\n\n"))
}
