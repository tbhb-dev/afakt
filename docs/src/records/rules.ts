// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { getCollection, getEntry, type CollectionEntry } from "astro:content"
import { status } from "@afakt/starlight-theme/status.mjs"
import { listNote } from "./count"
import { inline, proseLink } from "./inline"
import { target } from "./target"

export type Area = "engineering" | "design"
type Rules = CollectionEntry<"rules">
export const ruleList = {
  engineering: { title: "Rules", description: "Repository rules and how to verify them." },
  design: { title: "Design rules", description: "Rules for the design of afakt and how to verify them." },
}
const listAddress = (area: Area) => `/knowledge/${area}/rules/`

function address(id: string) {
  const [area, ...parts] = id.split("/")
  const path = parts.join("/")
  return { path, href: `${listAddress(area as Area)}${path}/` }
}

export async function topics(area: Area) {
  const entries = await getCollection("rules", ({ id }) => id.startsWith(`${area}/`))
  return entries.sort((a, b) => a.data.title.localeCompare(b.data.title) || a.id.localeCompare(b.id))
}

/** The topics of an area with the part of the address that each page adds to the list's. */
export async function topicPaths(area: Area) {
  return (await topics(area)).map(entry => ({ path: entry.id.slice(area.length + 1), entry }))
}

/** What the list of an area shows. */
export async function list(area: Area) {
  const active = (await topics(area)).filter(({ data }) => data["x-afakt-rules-status"] !== "retired")
  const sections = await Promise.all(active.map(topic))
  const note = listNote(sections.flatMap(({ rules }) => rules).length, sections.length)
  return { ...ruleList[area], sections, note }
}

const LEVELS = { must: "Must", should: "Should" }
const CHECKED_BY = { program: "Program", review: "Review", "review-only": "Review only" }

/** What the shared catalog shows for an area's list: the filters, and a section for each topic. */
export function catalog(topics: Awaited<ReturnType<typeof topic>>[]) {
  const titles = new Map(topics.map(({ path, title }) => [path, title]))
  return {
    groups: [
      { name: "topic", label: "Topic", text: (path: string) => titles.get(path)! },
      { name: "level", label: "Level", text: (level: string) => LEVELS[level as keyof typeof LEVELS] },
      { name: "verification", label: "Checked by", text: (by: string) => CHECKED_BY[by as keyof typeof CHECKED_BY] },
    ],
    // The catalog counts a section with those whose path starts with its own. The colon keeps "go" apart from "go/testing".
    sections: topics.map(({ path, href, title, state, rules }) => ({
      path: `${path}:`, level: 2, href, title,
      rows: rules.map(({ id, href, level, rule, verification }) => {
        const program = verification.some(({ method }) => method === "test")
        const review = verification.some(({ method }) => method === "inspection")
        return {
          href, names: [id], badge: status("Rules", state),
          title: rule.flatMap(part => part.kind === "link" ? part.label : part),
          facts: [id, LEVELS[level], `Checked by ${program ? review ? "a program and review" : "a program" : "review"}`],
          values: {
            topic: [path],
            level: [level],
            verification: [...(program ? ["program"] : []), ...(review ? ["review"] : []), ...(review && !program ? ["review-only"] : [])],
          },
        }
      }),
    })),
  }
}

/** The table of contents of a topic's page. */
export const topicHeadings = ({ rules, exceptions, related }: Awaited<ReturnType<typeof topic>>) => [
  { depth: 2, slug: "scope", text: "Scope" },
  ...rules.map(({ id }) => ({ depth: 2, slug: id, text: id })),
  ...(exceptions.length ? [{ depth: 2, slug: "exceptions", text: "Exceptions" }] : []),
  ...(related.length ? [{ depth: 2, slug: "related", text: "Related" }] : []),
]

/** The topics of both areas whose `see-also` names the topic `id`. */
async function linkedFrom(id: string) {
  return getCollection("rules", entry => (entry.data["x-afakt-relations"]?.["see-also"] ?? []).some((value: string) => {
    const to = target(`src/rules/${entry.id}.yaml`, value)
    return to && "collection" in to && to.collection === "rules" && to.id === id
  }))
}

export async function topic({ id, data }: Rules) {
  const { path, href } = address(id)
  const file = `src/rules/${id}.yaml`
  const prose = (value: string) => inline(value, file, href)
  const own = await Promise.all(Object.entries(data["x-afakt-relations"] ?? {}).flatMap(([relation, links]) =>
    links.map(async (value: string) => {
      const to = target(file, value)
      const entry = to && "collection" in to && (to.collection === "docs" || to.collection === "rules")
        ? await getEntry(to.collection, to.id) : undefined
      return { relation, title: entry?.data.title ?? value, href: proseLink(value, file, href) }
    })))
  const linked = new Set(own.map(({ href }) => href))
  const back = (await linkedFrom(id)).map(entry => ({ relation: "see-also", title: entry.data.title, href: address(entry.id).href }))
    .filter(({ href }) => !linked.has(href))
  const related = [
    ...own.filter(({ relation }) => relation !== "see-also"),
    ...[...own.filter(({ relation }) => relation === "see-also"), ...back].sort((a, b) => a.title.localeCompare(b.title)),
  ]
  return {
    path, href, title: data.title, description: data.description, state: data["x-afakt-rules-status"],
    scope: prose(data["x-afakt-scope"]),
    rules: Object.entries(data["x-afakt-rules"]).sort(([a], [b]) => a.localeCompare(b)).map(([id, rule]) => ({
      id, href: `${href}#${id}`, level: rule.level, rule: prose(rule.rule), reason: prose(rule.reason),
      verification: rule.verification.map(check => ({
        method: check.method, program: check.method === "test" ? check.program : undefined, shows: prose(check.shows),
      })),
    })),
    exceptions: (data["x-afakt-exceptions"] ?? []).map(prose),
    related,
  }
}
