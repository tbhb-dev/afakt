// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The API as the site shows it, read from the files under api/.

import { getCollection } from "astro:content"
import { parse } from "yaml"
import sidebar from "../content/docs/manual/reference/api/_sidebar.yaml?raw"

export const API = "/manual/reference/api/"
export const API_DESCRIPTION = "The resources and operations of afakt's API, by group."

/** The folder of a group's files, from where its README is. */
function folder(readme: string) {
  return readme.match(/api\/.+(?=\/README\.md$)/)![0]
}

/** The groups in the order of the sidebar. A group that only one of the two has stops the build. */
export async function apiGroups() {
  const labels = (parse(sidebar) as { pages: Record<string, string> }).pages
  const found = new Map((await getCollection("apiGroups")).map(entry => [entry.id, entry]))
  for (const name of new Set([...Object.keys(labels), ...found.keys()])) {
    if (labels[name] !== found.get(name)?.data.title) throw new Error(`API group ${name}: the title in its README and its label in the API's _sidebar.yaml must be the same`)
  }
  return Object.keys(labels).map(name => {
    const { data, filePath } = found.get(name)!
    return { name, href: `${API}${name}/`, folder: folder(filePath!), ...data }
  })
}
