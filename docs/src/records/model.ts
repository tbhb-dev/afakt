// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { getCollection, getEntry, type CollectionEntry } from "astro:content"
import { status } from "@afakt/starlight-theme/status.mjs"
import { sentence } from "./sentence"

/** Where the list of requirements is. Each requirement's page is one level below it. */
const REQUIREMENTS = "/knowledge/engineering/requirements/"
export const DESCRIPTION = "What afakt has to do, and why."

/** Where the list of needs is. Each need has an anchor on it. */
const NEEDS = "/knowledge/product/needs/"
export const NEEDS_DESCRIPTION = "What people and agents need from afakt, and the requirements that come from each need."

type Origin = { kind: string; label: string; text: string; href?: string }
type Requirement = CollectionEntry<"requirements">

// The path from the whole down to the part, such as afakt, command-line tool, delete command.
async function partOf(title: string) {
  const systems = await getCollection("systems")
  const path: string[] = []
  let system = systems.find(({ data }) => data.title === title)
  while (system) {
    path.unshift(system.data.title)
    const parent = system.data["x-afakt-relations"]?.["part-of"][0]?.replace(/\.yaml$/, "")
    system = systems.find(({ id }) => id === parent)
  }
  if (!path.length) throw new Error(`No system is called "${title}"`)
  return path
}

const needText = ({ data }: CollectionEntry<"needs">) => `The ${data["x-afakt-need"].who} needs to ${data["x-afakt-need"]["needs-to"]}.`

// An origin is a record beside the requirements, or a Markdown page such as a threat.
async function origin(from: Requirement, link: string): Promise<Origin> {
  const path = new URL(link, `file:///requirements/${from.id}.yaml`).pathname
  const [, folder, id] = /^\/(\w+)\/(.+)\.(?:yaml|mdx?)$/.exec(path) ?? []
  if (folder === "needs") {
    const need = await getEntry("needs", id!)
    if (need) return { kind: "Need", label: need.data.title, text: needText(need), href: `${NEEDS}#${id}` }
  } else if (folder === "constraints") {
    const constraint = await getEntry("constraints", id!)
    if (constraint) {
      const { "imposed-by": by, fact } = constraint.data["x-afakt-constraint"]
      return { kind: "Constraint", label: `${by} ${fact}`, text: `${by} ${fact}.` }
    }
  } else if (folder === "requirements") {
    const other = await getEntry("requirements", id!)
    if (other) return { kind: "Requirement", label: id!, text: sentence(other.data["x-afakt-ears"]), href: `${REQUIREMENTS}${id}/` }
  } else if (folder === "content") {
    const page = await getEntry("docs", id!.replace(/^docs\//, ""))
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
    sentence: sentence(data["x-afakt-ears"]),
    reason: data["x-afakt-reason"],
    state,
    badge: status("Requirement", state),
    part: await partOf(data["x-afakt-ears"].system),
    origins: await Promise.all(data["x-afakt-relations"]["derived-from"].map(link => origin(entry, link))),
    verifications: Object.values(data["x-afakt-verification"]).map(({ method, level, platforms, shows }) => ({
      shows,
      how: `${method[0]!.toUpperCase()}${method.slice(1)} of ${level === "whole" ? "afakt as a whole" : "this part alone"}${platforms ? `, on ${new Intl.ListFormat("en").format(platforms)}` : ""}`,
    })),
  }
}

/** Every need by title, each with the requirements that come from it. */
export async function needs() {
  const requirements = await Promise.all((await getCollection("requirements")).map(requirement))
  return (await getCollection("needs")).map(need => {
    const href = `${NEEDS}#${need.id}`
    return {
      id: need.id,
      title: need.data.title,
      text: needText(need),
      badge: status("Need", need.data["x-afakt-need-status"]),
      requirements: requirements.filter(({ origins }) => origins.some(origin => origin.href === href)),
    }
  }).sort((a, b) => a.title.localeCompare(b.title))
}
