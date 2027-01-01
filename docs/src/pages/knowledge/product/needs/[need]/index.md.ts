// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Markdown copy of the page of each need, for programs that read the docs.

import type { APIContext, InferGetStaticPropsType } from "astro"
import { link, page } from "../../../../../records/markdown"
import { capital, needs, plain } from "../../../../../records/model"

export async function getStaticPaths() {
  return (await needs()).map(need => ({ params: { need: need.id }, props: { need } }))
}

export async function GET({ props: { need } }: APIContext<InferGetStaticPropsType<typeof getStaticPaths>>) {
  const { id, title, who, text, requirements } = need
  return page(title, plain(text), [
    `**ID:** \`${id}\``,
    `**Who:** ${capital(who)}`,
    `## Need\n\n${text}`,
    `## Requirements\n\n${requirements.map(({ sentence, href }) => `- ${link(sentence, href)}`).join("\n") || "No requirements come from this yet."}`,
  ].join("\n\n"))
}
