// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Markdown copy of the list of schemas, for programs that read the docs.

import { link, page } from "../../../../records/markdown"
import { schemasByApi, SCHEMAS_DESCRIPTION } from "../../../../records/schemas"

export async function GET() {
  return page("Schemas", SCHEMAS_DESCRIPTION, [
    SCHEMAS_DESCRIPTION,
    ...(await schemasByApi()).map(({ title, files }) => `## ${title}\n\n${files.map(file => `- ${link(file.name, file.href)}: ${file.title}`).join("\n")}`),
  ].join("\n\n"))
}
