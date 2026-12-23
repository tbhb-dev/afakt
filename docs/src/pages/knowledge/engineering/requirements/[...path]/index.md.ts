// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Markdown copies of the list and of each requirement, for programs that read the docs.

import type { APIContext, InferGetStaticPropsType } from "astro"
import { getCollection } from "astro:content"
import { link, page } from "../../../../../records/markdown"
import { DESCRIPTION, requirement } from "../../../../../records/model"

export async function getStaticPaths() {
  const entries = await getCollection("requirements")
  return [
    { params: { path: undefined }, props: { entries, list: true } },
    ...entries.map(entry => ({ params: { path: entry.id }, props: { entries: [entry], list: false } })),
  ]
}

export async function GET({ props }: APIContext<InferGetStaticPropsType<typeof getStaticPaths>>) {
  const rows = await Promise.all(props.entries.map(requirement))
  if (props.list) {
    return page("Requirements", DESCRIPTION, rows.map(({ sentence, href, part, badge }) => `- ${link(sentence, href)} (${part.join(" › ")}, ${badge.label})`).join("\n"))
  }
  const { sentence, reason, badge, part, origins, verifications } = rows[0]!
  return page(sentence, reason, [
    `**Status:** ${badge.label}`,
    `**Part of afakt:** ${part.join(" › ")}`,
    `## Why\n\n${reason}`,
    `**Comes from:**\n\n${origins.map(({ kind, text, href }) => `- ${kind}: ${link(text, href)}`).join("\n")}`,
    `## Verification\n\n${verifications.map(({ shows, how }) => `- ${shows} (${how})`).join("\n") || "Nobody has written how to verify this yet."}`,
  ].join("\n\n"))
}
