// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { link, page } from "../../../records/markdown"
import { description, load, title } from "../../../terms/model"

export async function GET() {
  const { terms, aliases } = await load()
  const lines = [...terms, ...aliases].map(({ data, href }) => `- ${link(data.title, href)} — ${data.description}`)
  return page(title, description, lines.join("\n"))
}
