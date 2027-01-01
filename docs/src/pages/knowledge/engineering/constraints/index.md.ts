// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { anchor, link, page } from "../../../../records/markdown"
import { constraints, CONSTRAINTS_DESCRIPTION } from "../../../../records/model"

export async function GET() {
  return page("Constraints", CONSTRAINTS_DESCRIPTION, (await constraints()).map(({ id, href, title, consequence, platforms, again, sources, badge, requirements }) => [
    anchor(id),
    `## ${link(title, href)}`,
    consequence,
    `**Status:** ${badge.label}`,
    `**Applies to:** ${platforms}`,
    `**Source:** ${sources.map(({ title, resource }) => link(title, resource)).join(", ")}`,
    `**When to check it again:** ${again}`,
    requirements.map(({ sentence, href }) => `- ${link(sentence, href)}`).join("\n") || "No requirements come from this yet.",
  ].join("\n\n")).join("\n\n"))
}
