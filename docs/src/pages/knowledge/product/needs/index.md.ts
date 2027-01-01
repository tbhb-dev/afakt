// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { anchor, link, page } from "../../../../records/markdown"
import { needs, NEEDS_DESCRIPTION } from "../../../../records/model"

export async function GET() {
  return page("Needs", NEEDS_DESCRIPTION, (await needs()).map(({ id, href, title, text, badge, requirements }) => [
    anchor(id),
    `## ${link(title, href)}`,
    text,
    `**Status:** ${badge.label}`,
    requirements.map(({ sentence, href }) => `- ${link(sentence, href)}`).join("\n") || "No requirements come from this yet.",
  ].join("\n\n")).join("\n\n"))
}
