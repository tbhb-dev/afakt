// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Markdown copy of the page of each constraint, for programs that read the docs.

import type { APIContext, InferGetStaticPropsType } from "astro"
import { link, page } from "../../../../../records/markdown"
import { constraints, plain } from "../../../../../records/model"

export async function getStaticPaths() {
  return (await constraints()).map(constraint => ({ params: { constraint: constraint.id }, props: { constraint } }))
}

export async function GET({ props: { constraint } }: APIContext<InferGetStaticPropsType<typeof getStaticPaths>>) {
  const { id, title, imposedBy, platforms, sources, again, consequence, requirements } = constraint
  return page(plain(title), plain(consequence), [
    `**ID:** \`${id}\``,
    `**Imposed by:** ${imposedBy}`,
    `**Applies to:** ${platforms}`,
    `**Source:** ${sources.map(({ title, resource }) => link(title, resource)).join(", ")}`,
    `**When to check it again:** ${again}`,
    `## Consequence\n\n${consequence}`,
    `## Requirements\n\n${requirements.map(({ sentence, href }) => `- ${link(sentence, href)}`).join("\n") || "No requirements come from this yet."}`,
  ].join("\n\n"))
}
