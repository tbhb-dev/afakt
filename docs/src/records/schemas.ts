// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The JSON Schemas of the APIs, read from the files under api/ into what every page about them shows.

import { once } from "./once.ts"

/** The list of the schema files. The page of each file is below it, by its folder and name. */
export const SCHEMAS = "/knowledge/engineering/schemas/"
export const SCHEMAS_DESCRIPTION = "The JSON Schemas of afakt's guest API and server API, one page for each file."

/** The keywords that can hold a schema. api/lint.json allows no others. */
interface Node {
  $ref?: string
  description?: string
  properties?: Record<string, Node>
  items?: Node
  additionalProperties?: Node | boolean
  propertyNames?: Node
}
interface Source {
  title: string
  $defs: Record<string, Node>
}

/** A piece of a file's source. One with an `id` names a definition, and one with an `href` is a `$ref`. */
export interface Piece {
  text: string
  id?: string
  href?: string
}

/** The `$ref`s and the field names of a schema and of those inside it. */
function inside({ $ref, properties = {}, items, additionalProperties, propertyNames }: Node): { refs: string[]; fields: string[] } {
  const below = [...Object.values(properties), items, additionalProperties, propertyNames].filter(node => typeof node === "object").map(inside)
  return {
    refs: [...($ref ? [$ref] : []), ...below.flatMap(({ refs }) => refs)],
    fields: [...Object.keys(properties), ...below.flatMap(({ fields }) => fields)],
  }
}

// A definition's name is the only key with a capital at the second level of a file. The other mark is the value of a `$ref`.
const MARKS = /(?<=^ {4}")([A-Z][A-Za-z0-9]*)(?="\s*:)|(?<="\$ref"\s*:\s*")[^"]*/gm

/** The source as it is, cut at each definition's name and `$ref`. */
function pieces(source: string, links: Map<string, string>) {
  const all: Piece[] = []
  let end = 0
  for (const { 0: text, 1: id, index } of source.matchAll(MARKS)) {
    all.push({ text: source.slice(end, index) }, id ? { text, id } : { text, href: links.get(text) })
    end = index + text.length
  }
  return [...all, { text: source.slice(end) }]
}

/** Each file by its path below api/, such as `guest/v1/exec.json`. A `$ref` that points to no definition throws. */
export function readSchemas(files: Record<string, string>) {
  const read = new Map(Object.entries(files).map(([path, source]) => [path, { source, ...(JSON.parse(source) as Source) }]))
  const address = (path: string) => `${SCHEMAS}${path.replace(/\.json$/, "")}/`
  return [...read].sort(([a], [b]) => a.localeCompare(b)).map(([path, { source, title, $defs }]) => {
    const parts = path.split("/")
    const [api, file] = [parts[0]!, parts.at(-1)!]
    const links = new Map<string, string>()
    const used = new Set<string>()
    const fields: string[] = []
    for (const [name, definition] of Object.entries($defs)) {
      const found = inside(definition)
      fields.push(...found.fields)
      for (const ref of found.refs) {
        const { pathname, hash } = new URL(ref, `file:///${path}`)
        const to = pathname.slice(1)
        const target = hash.replace("#/$defs/", "")
        if (!Object.hasOwn(read.get(to)?.$defs ?? {}, target)) throw new Error(`api/${path}: ${ref} points to nothing`)
        links.set(ref, `${address(to)}#${target}`)
        if (to === path && target !== name) used.add(target)
      }
    }
    const definitions = Object.keys($defs)
    const params = definitions.find(name => name.endsWith("Params"))
    const kind = title.includes("notification") ? "Notification" : "Request"
    return {
      path: path.replace(/\.json$/, ""),
      name: file.replace(/\.json$/, ""),
      api,
      apiName: `${api[0]!.toUpperCase()}${api.slice(1)} API`,
      href: address(path),
      raw: `https://raw.githubusercontent.com/tbhb-dev/afakt/main/api/${path}`,
      title,
      lead: params ? `${title}. ${$defs[params]!.description}` : title,
      source,
      pieces: pieces(source, links),
      /** What a search of the list finds beside the name and title. */
      names: [...new Set([...definitions, ...fields])],
      /** The page's own nav: each definition that nothing else in the file uses. */
      headings: definitions.filter(name => !used.has(name)).map(slug => ({
        depth: 2, slug, text: slug.endsWith("Params") ? kind : slug.endsWith("Result") ? "Result" : slug,
      })),
    }
  })
}

export const schemas = once(async () => {
  // The build also sees its output tree, where rules_go can leave a package file, such as v1.pkg.json, beside the schemas.
  const files = import.meta.glob<string>(["../../../api/*/v*/*.json", "../../../api/*/*/v*/*.json", "!../../../api/**/*.pkg.json"], { eager: true, query: "?raw", import: "default" })
  return readSchemas(Object.fromEntries(Object.entries(files).map(([path, source]) => [path.slice("../../../api/".length), source])))
})

/** The files of each API, as the list groups them. */
export async function schemasByApi() {
  return [...Map.groupBy(await schemas(), ({ api }) => api)].map(([api, files]) => ({ api, title: files[0]!.apiName, files }))
}
