// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Markdown copies of each index and each requirement, for programs that read the docs.

import type { APIContext, InferGetStaticPropsType } from "astro"
import { getCollection } from "astro:content"
import { link, page } from "../../../../../records/markdown"
import { capital, index, requirement, systems } from "../../../../../records/model"
import { withArticle } from "../../../../../records/sentence"
import { COMES_FROM } from "../../../../../records/target"

export async function getStaticPaths() {
  return [
    ...(await systems()).map(system => ({ params: { path: system.path.slice(0, -1) || undefined }, props: { system, entry: undefined } })),
    ...(await getCollection("requirements")).map(entry => ({ params: { path: entry.id }, props: { system: undefined, entry } })),
  ]
}

export async function GET({ props }: APIContext<InferGetStaticPropsType<typeof getStaticPaths>>) {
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
    `**Part of afakt:** ${part.map(({ title, page }) => link(title, page)).join(" › ")}`,
    `## Why\n\n${reason}`,
    `**${COMES_FROM}:**\n\n${origins.map(({ kind, text, href }) => `- ${kind}: ${link(text, href)}`).join("\n")}`,
    `## Verification\n\n${verifications.map(({ shows, how }) => `- ${shows} (${how})`).join("\n") || "Nobody has written how to verify this yet."}`,
  ].join("\n\n"))
}
