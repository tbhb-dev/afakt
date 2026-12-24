// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import type { APIContext, InferGetStaticPropsType } from "astro"
import type { CollectionEntry } from "astro:content"
import { listNote } from "../../../../../records/count"
import { inlineMarkdown as prose } from "../../../../../records/inline"
import { link, page } from "../../../../../records/markdown"
import { remainingTitle, ruleListDescription, ruleListTitle, topic, topics, unconverted, verificationLabel } from "../../../../../records/rules"

export async function getStaticPaths() {
  return [
    { params: { path: undefined }, props: { entry: undefined as CollectionEntry<"rules"> | undefined } },
    ...(await topics("engineering")).map(entry => ({ params: { path: entry.id.slice("engineering/".length) }, props: { entry } })),
  ]
}

type Check = Awaited<ReturnType<typeof topic>>["rules"][number]["verification"][number]
const checkText = ({ method, program, shows }: Check) =>
  `${verificationLabel[method]}${program ? ` \`${program}\`` : ""} — ${prose(shows)}`

export async function GET({ props }: APIContext<InferGetStaticPropsType<typeof getStaticPaths>>) {
  if (!props.entry) {
    const sections = await Promise.all((await topics("engineering")).map(topic))
    const remaining = await unconverted("engineering")
    return page(ruleListTitle, ruleListDescription, [
      listNote(sections.flatMap(({ rules }) => rules).length, sections.length, remaining.length),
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

  const { title, description, state, scope, rules, exceptions, related } = await topic(props.entry)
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
