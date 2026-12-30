// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The catalog of objects, as tables of text with Markdown links. The page and its Markdown copy draw the same ones.

import { getCollection, getEntry, type CollectionEntry } from "astro:content"
import { status } from "@afakt/starlight-theme/status.mjs"
import { inline } from "./inline"
import { target } from "./target"

export const OBJECTS = "/knowledge/product/objects/"
export const OBJECTS_DESCRIPTION = "The objects of the web UI, each with a page of its own."
export const objectPage = (id: string) => `${OBJECTS}${id}/`
export const objectDescription = (title: string) => `${title}: what it's related to, what can be done with it, and what it shows.`

type From = CollectionEntry<"attributes">["data"]["x-afakt-attribute"]["from"]
type Row = { id?: string; cells: string[] }
type Table = { columns: string[]; rows: Row[] }

const from = (source?: From) =>
  !source ? "" : typeof source === "string" ? source : `\`${source.fields.join("`, `")}\` of \`${source.route}\``

/** A link to the term or system at `path`, which a record in the folder of the objects has. */
async function definition(path: string, label?: string) {
  const { collection, id } = target("src/objects/_.yaml", path) as { collection: "docs" | "systems"; id: string }
  const entry = await getEntry(collection, id)
  if (!entry) throw new Error(`src/objects: no page at ${path}`)
  const kind = collection === "systems" ? "system" : "term"
  return label ? `[${label}](${path})` : `[${entry.data.title}](${path}), a ${kind}`
}

const WHO = {
  anyone: "Anyone",
  operator: "The person who runs the server",
  creator: "Its creator",
  "operator-or-creator": "The person who runs the server, or its creator",
}

/** The records of one kind that are part of the object `object`, by title. */
async function partsOf<C extends "relationships" | "calls-to-action" | "attributes">(collection: C, object: string) {
  const all: CollectionEntry<C>[] = await getCollection(collection)
  return all.filter(({ data }) => data["x-afakt-relations"]["part-of"][0] === `../objects/${object}.yaml`)
    .sort((a, b) => a.data.title.localeCompare(b.data.title))
}

async function tables(id: string, object: CollectionEntry<"objects">["data"]["x-afakt-object"]): Promise<(Table & { title: string })[]> {
  const relationships = await Promise.all((await partsOf("relationships", id)).map(async ({ id, data }) => {
    const one = data["x-afakt-relationship"]
    const cells = [await definition(one.to, data.title), one.count === "one" ? "One" : "Any number", one.says ?? "", from(one.from)]
    return { id: `relationships-${id}`, cells }
  }))
  const actions = (await partsOf("calls-to-action", id)).map(({ id, data }) => {
    const action = data["x-afakt-call-to-action"]
    const who = WHO[action.who]
    return { id: `calls-to-action-${id}`, cells: [data.title, who, action.says ?? "", action.command ? `\`${action.command}\`` : ""] }
  })
  // Core content comes first.
  const attributes = (await partsOf("attributes", id))
    .sort((a, b) => a.data["x-afakt-attribute"].kind.localeCompare(b.data["x-afakt-attribute"].kind))
  const values = attributes.filter(({ data }) => data["x-afakt-attribute"].values).map(({ data }) => ({
    title: `${data.title}: values`,
    columns: ["In the answer", "Words", "What it means", "Needs a person"],
    rows: Object.entries(data["x-afakt-attribute"].values!).map(([value, one]) => ({
      cells: [
        `\`${value}\``,
        one.help ? `[${one.words}](${one.help})` : one.words,
        one.means ?? "",
        (one["needs-person"] ?? "").replaceAll("-", " "),
      ],
    })),
  }))
  const hidden = Object.entries(object["never-shown"] ?? {}).map(cells => ({ cells }))
  return [
    { title: "Relationships", columns: ["Related to", "How many", "How", "Comes from"], rows: relationships },
    { title: "Calls to action", columns: ["Action", "Who", "What it does", "Command"], rows: actions },
    {
      title: "Attributes",
      columns: ["Attribute", "Kind", "Comes from"],
      rows: attributes.map(({ id, data }) => {
        const attribute = data["x-afakt-attribute"]
        return { id: `attributes-${id}`, cells: [data.title, attribute.kind === "core" ? "Core content" : "Metadata", from(attribute.from)] }
      }),
    },
    ...values,
    { title: "Never shown", columns: ["What", "Why"], rows: hidden },
  ].filter(table => table.rows.length)
}

// The same ID that the Markdown copy of the page gets from the heading.
const slug = (heading: string) => heading.toLowerCase().replace(/[^\p{L}\p{M}\p{N}\p{Pc} -]/gu, "").replaceAll(" ", "-")

/** Every object by title, with its tables. */
export async function objects() {
  const all = await Promise.all((await getCollection("objects")).map(async ({ id, data }) => ({
    id,
    title: data.title,
    badge: status("Object", data["x-afakt-object-status"]),
    definitions: await Promise.all(data["x-afakt-object"]["defined-in"].map(path => definition(path))),
    state: data["x-afakt-object-status"],
    tables: (await tables(id, data["x-afakt-object"])).map(table => ({ ...table, slug: slug(table.title) })),
  })))
  return all.sort((a, b) => a.title.localeCompare(b.title))
}

/** A cell or a line of the catalog, with its links as the site's addresses. */
export const parts = (text: string, id: string) => text ? inline(text, `src/objects/${id}.yaml`, objectPage(id)) : []
