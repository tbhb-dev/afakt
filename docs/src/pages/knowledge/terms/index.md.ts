// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { link, page } from "../../../records/markdown"
import { compareTitles, description, load, title } from "../../../terms/model"

export async function GET() {
  const { terms, aliases } = await load()
  const all = [...terms, ...aliases].sort((a, b) => compareTitles(a.data.title, b.data.title))
  const lines = all.map(({ data, href }) => `- ${link(data.title, href)} — ${data.description}`)
  return page(title, description, lines.join("\n"))
}
