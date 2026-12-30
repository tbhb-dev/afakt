// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Markdown copy of the list of the API's groups, for programs that read the docs.

import { apiGroups, API_DESCRIPTION } from "../../../../records/api"
import { link, page } from "../../../../records/markdown"

export async function GET() {
  const groups = await apiGroups()
  const list = groups.map(({ href, title, description }) => `- ${link(title, href)}: ${description}`).join("\n")
  return page("API", API_DESCRIPTION, `${list}\n\nThe JSON Schemas of the API are in the ${link("schema catalog", "/knowledge/engineering/schemas/")}.`)
}
