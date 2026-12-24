// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { getCollection, getEntry, type CollectionEntry } from "astro:content"
import { inline, proseLink } from "./inline"
import { target } from "./target"

type Area = "engineering" | "design"
type Rules = CollectionEntry<"rules">
export const ruleListTitle = "Rules"
export const ruleListDescription = "Repository rules and how to verify them."
export const remainingTitle = "Topics with a page of their own"
export const verificationLabel = { test: "Program", inspection: "Review" } as const
const catalog = (area: Area) => `/knowledge/${area}/rules/`

export async function topics(area: Area) {
  const entries = await getCollection("rules", ({ id }) => id.startsWith(`${area}/`))
  return entries.sort((a, b) => a.data.title.localeCompare(b.data.title) || a.id.localeCompare(b.id))
}

export async function topic({ id, data }: Rules) {
  const [area, ...parts] = id.split("/")
  const path = parts.join("/")
  const href = `${catalog(area as Area)}${path}/`
  const file = `src/rules/${id}.yaml`
  const prose = (value: string) => inline(value, file, href)
  const related = await Promise.all(Object.entries(data["x-afakt-relations"] ?? {}).flatMap(([relation, links]) =>
    links.map(async (value: string) => {
      const to = target(file, value)
      const entry = to && "collection" in to && (to.collection === "docs" || to.collection === "rules")
        ? await getEntry(to.collection, to.id) : undefined
      return { relation, title: entry?.data.title ?? value, href: proseLink(value, file, href) }
    })))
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

export async function unconverted(area: Area) {
  const entries = await getCollection("docs", ({ id, data }) => id.startsWith(catalog(area).slice(1)) && data.type === "Standard")
  return entries.map(({ id, data }) => ({ title: data.title, href: `/${id}/` }))
    .sort((a, b) => a.title.localeCompare(b.title) || a.href.localeCompare(b.href))
}
