// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Markdown copy of the page of each schema file, for programs that read the docs.

import type { APIContext, InferGetStaticPropsType } from "astro"
import { link, page } from "../../../../../records/markdown"
import { schemas } from "../../../../../records/schemas"

export async function getStaticPaths() {
  return (await schemas()).map(schema => ({ params: { schema: schema.path }, props: { schema } }))
}

export async function GET({ props: { schema } }: APIContext<InferGetStaticPropsType<typeof getStaticPaths>>) {
  return page(schema.name, schema.lead, [
    schema.apiName,
    schema.lead,
    link("Raw file at main", schema.raw),
    `\`\`\`json\n${schema.source.trimEnd()}\n\`\`\``,
  ].join("\n\n"))
}
