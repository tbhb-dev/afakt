// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Markdown copies of each index and each requirement, for programs that read the docs.

import type { APIContext, InferGetStaticPropsType } from "astro"
import { getCollection } from "astro:content"
import { ORIGIN } from "../../../../../origin.mjs"
import { capital, index, requirement, systems } from "../../../../../records/model"
import { withArticle } from "../../../../../records/sentence"

export async function getStaticPaths() {
  return [
    ...(await systems()).map(system => ({ params: { path: system.path.slice(0, -1) || undefined }, props: { system, entry: undefined } })),
    ...(await getCollection("requirements")).map(entry => ({ params: { path: entry.id }, props: { system: undefined, entry } })),
  ]
}

const page = (title: string, description: string, body: string) =>
  new Response(`---\ntitle: ${JSON.stringify(title)}\ndescription: ${JSON.stringify(description)}\n---\n\n${body}\n`)

export async function GET({ props }: APIContext<InferGetStaticPropsType<typeof getStaticPaths>>) {
  const link = (text: string, href?: string) => href ? `[${text}](${new URL(href, ORIGIN).href})` : text
  if (props.system) {
    const { title, description } = props.system
    const sections = await index(props.system)
    return page(`Requirements for ${withArticle(title)}`, description, sections.flatMap(({ level, title, rows }) => [
      ...(level > 1 ? [`${"#".repeat(level)} ${capital(title)}`] : []),
      ...(rows.length ? [rows.map(({ sentence, href, badge }) => `- ${link(sentence, href)} (${badge.label})`).join("\n")] : []),
    ]).join("\n\n"))
  }
  const { sentence, reason, badge, part, origins, verifications } = await requirement(props.entry)
  return page(sentence, reason, [
    `**Status:** ${badge.label}`,
    `**Part of afakt:** ${part.map(({ title, href }) => link(title, href)).join(" › ")}`,
    `## Why\n\n${reason}`,
    `**Comes from:**\n\n${origins.map(({ kind, text, href }) => `- ${kind}: ${link(text, href)}`).join("\n")}`,
    `## Verification\n\n${verifications.map(({ shows, how }) => `- ${shows} (${how})`).join("\n") || "Nobody has written how to verify this yet."}`,
  ].join("\n\n"))
}
