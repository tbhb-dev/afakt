// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The API as the site shows it, read from the files under api/.

import { getCollection } from "astro:content"
import { parse } from "yaml"
import sidebar from "../content/docs/manual/reference/api/_sidebar.yaml?raw"

export const API = "/manual/reference/api/"
export const API_DESCRIPTION = "The resources and operations of afakt's API, by group."

/** The groups in the order of the sidebar. A group that only one of the two has stops the build. */
export async function apiGroups() {
  const labels = (parse(sidebar) as { pages: Record<string, string> }).pages
  const found = new Map((await getCollection("apiGroups")).map(({ id, data }) => [id, data]))
  for (const name of new Set([...Object.keys(labels), ...found.keys()])) {
    if (labels[name] !== found.get(name)?.title) throw new Error(`api/${name}: its README and the API's _sidebar.yaml name it differently`)
  }
  return Object.keys(labels).map(name => ({ name, href: `${API}${name}/`, ...found.get(name)! }))
}
