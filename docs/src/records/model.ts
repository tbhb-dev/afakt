// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { getCollection, getEntry, type CollectionEntry } from "astro:content"
import { status } from "@afakt/starlight-theme/status.mjs"
import { once } from "./once"
import { target } from "./target"
import { text } from "./text"
import { how } from "./verification"

/** The index of the requirements for afakt. The other systems and the requirements are below it, in the folders of their files. */
const REQUIREMENTS = "/knowledge/engineering/requirements/"
/** Text from a record without its backticks, for places that show no markup. */
export const plain = (text: string) => text.replaceAll("`", "")
export const capital = (text: string) => (text === "afakt" ? text : text[0]!.toUpperCase() + text.slice(1))

/** Where the list of needs is. Each need has a page below it. */
const NEEDS = "/knowledge/product/needs/"
export const NEEDS_DESCRIPTION = "What people and agents need from afakt, and the requirements that come from each need."

/** Where the list of constraints is. Each constraint has a page below it. */
const CONSTRAINTS = "/knowledge/engineering/constraints/"
export const CONSTRAINTS_DESCRIPTION = "Limits from outside that afakt can't change, and the requirements that each limit causes."

type Origin = { kind: string; label: string; text: string; href?: string }
type Requirement = CollectionEntry<"requirements">

/** The page of afakt as a system. The pages of the other systems are below it, and nest as they do. */
const SYSTEMS = "/knowledge/engineering/systems/"

/** `href` is the index of its requirements, and `page` is the page of the system itself. */
type System = { id: string; path: string; title: string; description: string; state: string; href: string; page: string; part: { id: string; title: string; href: string; page: string }[] }

/** Each system, with the ones that it's a part of. A system comes right before its own parts. */
export const systems = once(async (): Promise<System[]> => {
  const all = await getCollection("systems")
  const partsOf = (up?: string, above?: System): System[] => all
    .filter(({ data }) => data["x-afakt-relations"]?.["part-of"][0]?.replace(/\.yaml$/, "") === up)
    .sort((a, b) => a.data.title.localeCompare(b.data.title))
    .flatMap(({ id, data: { title, description, "x-afakt-system-status": state } }) => {
      const path = above ? `${above.path}${id}/` : ""
      const href = REQUIREMENTS + path
      const page = SYSTEMS + path
      const system = { id, path, title, description, state, href, page, part: [...(above?.part ?? []), { id, title, href, page }] }
      return [system, ...partsOf(id, system)]
    })
  return partsOf()
})

/** Every requirement, joined. */
const requirements = once(async () => Promise.all((await getCollection("requirements")).map(requirement)))

/** What the index of a system shows: its requirements, then those of each system below it. Level 1 is the system itself. */
export async function index({ href, part }: System) {
  const rows = await requirements()
  const within = (whole: string, { part }: Pick<System, "part">) => part.some(system => system.href === whole)
  return (await systems())
    .filter(system => within(href, system) && (system.href === href || rows.some(row => within(system.href, row))))
    .map(system => ({ ...system, level: system.part.length - part.length + 1, rows: rows.filter(row => row.part.at(-1)!.href === system.href) }))
}

// An origin is another record, a Markdown page such as a threat or an RFC, or a web page.
async function origin(from: Requirement, link: string): Promise<Origin> {
  const to = target(from.filePath!, link)
  if (to && "url" in to) return { kind: "Web page", label: to.name, text: to.name, href: to.url }
  const { collection, id } = to ?? {}
  if (collection === "needs") {
    const need = await getEntry("needs", id!)
    if (need) return { kind: "Need", label: need.data.title, text: text("Need", need.data), href: `${NEEDS}${id}/` }
  } else if (collection === "constraints") {
    const constraint = await getEntry("constraints", id!)
    if (constraint) return { kind: "Constraint", label: text("Constraint", constraint.data), text: `${text("Constraint", constraint.data)}.`, href: `${CONSTRAINTS}${id}/` }
  } else if (collection === "requirements") {
    const other = await getEntry("requirements", id!)
    if (other) return { kind: "Requirement", label: id!, text: text("Requirement", other.data), href: `${REQUIREMENTS}${id}/` }
  } else if (collection === "docs") {
    const page = await getEntry("docs", id!)
    if (page) return { kind: page.data.type, label: page.data.title, text: page.data.title, href: `/${page.id}/` }
  }
  throw new Error(`${from.id} comes from ${link}, which doesn't exist`)
}

/** One requirement, joined with its part of afakt and its origins. */
export async function requirement(entry: Requirement) {
  const { data, id } = entry
  const state = data["x-afakt-requirement-status"]
  return {
    id,
    href: `${REQUIREMENTS}${id}/`,
    sentence: text("Requirement", data),
    reason: data["x-afakt-reason"],
    state,
    badge: status("Requirement", state),
    part: (await systems()).find(({ title }) => title === data["x-afakt-ears"].system)!.part,
    origins: await Promise.all(data["x-afakt-relations"]["derived-from"].map(link => origin(entry, link))),
    verifications: Object.values(data["x-afakt-verification"]).map(check => ({ shows: check.shows, how: how(check) })),
  }
}

/** Finds the requirements that come from the record at an address. */
async function causes() {
  const all = await requirements()
  return (href: string) => all.filter(({ origins }) => origins.some(origin => origin.href === href))
}

/** The label of a row of needs or constraints that counts the requirements which come from it. */
export const requirementCount = ({ length }: unknown[]) => length ? `${length} requirement${length === 1 ? "" : "s"}` : "No requirements yet"

/** Every need by title, each with the requirements that come from it. */
export const needs = once(async () => {
  const from = await causes()
  return (await getCollection("needs")).map(need => {
    const href = `${NEEDS}${need.id}/`
    const state = need.data["x-afakt-need-status"]
    return {
      id: need.id,
      href,
      title: need.data.title,
      who: need.data["x-afakt-need"].who,
      text: text("Need", need.data),
      state,
      badge: status("Need", state),
      requirements: from(href),
    }
  }).sort((a, b) => a.title.localeCompare(b.title))
})

/** Every constraint by its sentence, which starts with what imposes it, each with the requirements that come from it. */
export const constraints = once(async () => {
  const from = await causes()
  return (await getCollection("constraints")).map(constraint => {
    const href = `${CONSTRAINTS}${constraint.id}/`
    const state = constraint.data["x-afakt-constraint-status"]
    return {
      id: constraint.id,
      href,
      title: text("Constraint", constraint.data),
      imposedBy: constraint.data["x-afakt-constraint"]["imposed-by"],
      consequence: constraint.data["x-afakt-consequence"],
      systems: constraint.data["x-afakt-platforms"],
      platforms: new Intl.ListFormat("en").format(constraint.data["x-afakt-platforms"]),
      again: constraint.data["x-afakt-look-again"],
      sources: constraint.data.sources,
      state,
      badge: status("Constraint", state),
      requirements: from(href),
    }
  }).sort((a, b) => a.title.localeCompare(b.title))
})
