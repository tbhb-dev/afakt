// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The catalog of objects, as tables of text with Markdown links. The page and its Markdown copy draw the same ones.

import { getCollection, getEntry, type CollectionEntry } from "astro:content"
import { status } from "@afakt/starlight-theme/status.mjs"
import { inline } from "./inline"
import { target } from "./target"

export const OBJECTS = "/knowledge/product/objects/"
export const OBJECTS_DESCRIPTION = "The objects of the web UI: what each one is related to, what can be done with it, and what it shows."

type Fields = CollectionEntry<"objects">["data"]["x-afakt-object"]
type From = Fields["attributes"][string]["from"]
type Table = { columns: string[]; rows: string[][] }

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

async function tables(object: Fields): Promise<(Table & { title: string })[]> {
  const relationships = await Promise.all(Object.entries(object.relationships ?? {}).map(async ([name, one]) =>
    [await definition(one.to, name), one.count === "one" ? "One" : "Any number", one.says ?? "", from(one.from)]))
  const actions = Object.entries(object["calls-to-action"] ?? {}).map(([name, action]) =>
    [name, action.who === "anyone" ? "Anyone" : "The person who runs the server", action.says ?? "", action.command ? `\`${action.command}\`` : ""])
  const attributes = Object.entries(object.attributes).map(([name, attribute]) =>
    [name, attribute.kind === "core" ? "Core content" : "Metadata", from(attribute.from)])
  const values = Object.entries(object.attributes).filter(([, attribute]) => attribute.values).map(([name, attribute]) => ({
    title: `${name}: values`,
    columns: ["In the answer", "Words", "What it means", "Needs a person"],
    rows: Object.entries(attribute.values!).map(([value, one]) => [
      `\`${value}\``,
      one.help ? `[${one.words}](${one.help})` : one.words,
      one.means ?? "",
      (one["needs-person"] ?? "").replaceAll("-", " "),
    ]),
  }))
  const hidden = Object.entries(object["never-shown"] ?? {})
  return [
    { title: "Relationships", columns: ["Related to", "How many", "How", "Comes from"], rows: relationships },
    { title: "Calls to action", columns: ["Action", "Who", "What it does", "Command"], rows: actions },
    { title: "Attributes", columns: ["Attribute", "Kind", "Comes from"], rows: attributes },
    ...values,
    { title: "Never shown", columns: ["What", "Why"], rows: hidden },
  ].filter(table => table.rows.length)
}

/** Every object by title, with its tables. */
export async function objects() {
  const all = await Promise.all((await getCollection("objects")).map(async ({ id, data }) => ({
    id,
    title: data.title,
    badge: status("Object", data["x-afakt-object-status"]),
    definitions: await Promise.all(data["x-afakt-object"]["defined-in"].map(path => definition(path))),
    tables: await tables(data["x-afakt-object"]),
  })))
  return all.sort((a, b) => a.title.localeCompare(b.title))
}

/** A cell or a line of the catalog, with its links as the site's addresses. */
export const parts = (text: string, id: string) => text ? inline(text, `src/objects/${id}.yaml`, OBJECTS) : []
