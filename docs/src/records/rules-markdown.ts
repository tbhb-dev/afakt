// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Markdown copies of an area's rule list and of its topics.

import type { CollectionEntry } from "astro:content"
import { inlineMarkdown as prose } from "./inline"
import { link, page } from "./markdown"
import { list, remainingTitle, topic, topicPaths, verificationLabel, type Area } from "./rules"

export async function copies(area: Area) {
  return [
    { params: { path: undefined }, props: { entry: undefined as CollectionEntry<"rules"> | undefined } },
    ...(await topicPaths(area)).map(({ path, entry }) => ({ params: { path }, props: { entry } })),
  ]
}

type Check = Awaited<ReturnType<typeof topic>>["rules"][number]["verification"][number]
const checkText = ({ method, program, shows }: Check) =>
  `${verificationLabel[method]}${program ? ` \`${program}\`` : ""} — ${prose(shows)}`

/** The copy of one topic, or of the list if there's no entry. */
export async function copy(area: Area, entry?: CollectionEntry<"rules">) {
  if (!entry) {
    const { title, description, note, sections, remaining } = await list(area)
    return page(title, description, [
      note,
      ...(remaining.length ? [
        `## ${remainingTitle}`,
        "The list below doesn't include their rules.",
        remaining.map(({ title, href }) => `- ${link(title, href)}`).join("\n"),
      ] : []),
      ...sections.flatMap(({ title, href, rules }) => [
        `## ${link(title, href)}`,
        rules.map(rule => [
          `- ${link(rule.id, rule.href)} (${rule.level}) ${prose(rule.rule)}`,
          ...rule.verification.map(check => `  - ${checkText(check)}`),
        ].join("\n")).join("\n"),
      ]),
    ].join("\n\n"))
  }

  const { title, description, state, scope, rules, exceptions, related } = await topic(entry)
  return page(title, description, [
    `**Status:** ${state}`,
    "## Scope",
    prose(scope),
    ...rules.flatMap(rule => [
      `## ${rule.id}`,
      `**${rule.level}** — ${prose(rule.rule)}`,
      `**Reason** ${prose(rule.reason)}`,
      "**Verified by**",
      rule.verification.map(check => `- ${checkText(check)}`).join("\n"),
    ]),
    ...(exceptions.length ? ["## Exceptions", exceptions.map(parts => `- ${prose(parts)}`).join("\n")] : []),
    ...(related.length ? ["## Related", related.map(({ relation, title, href }) =>
      `- ${relation === "explained-by" ? "Explained by" : "See also"} ${link(title, href)}`).join("\n")] : []),
  ].join("\n\n"))
}
