// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { inlineMarkdown } from "../../../../records/inline"
import { anchor, page } from "../../../../records/markdown"
import { objects, OBJECTS_DESCRIPTION, parts } from "../../../../records/objects"

export async function GET() {
  return page("Objects", OBJECTS_DESCRIPTION, (await objects()).map(({ id, title, badge, definitions, tables }) => {
    const cell = (text: string) => inlineMarkdown(parts(text, id)).replaceAll("|", "\\|")
    const row = (cells: string[]) => `| ${cells.join(" | ")} |`
    return [
      anchor(id),
      `## ${title}`,
      `**Status:** ${badge.label}`,
      `Defined as ${definitions.map(cell).join(" and ")}.`,
      ...tables.map(({ title, columns, rows }) =>
        [
          `### ${title}`, "", row(columns), row(columns.map(() => "---")),
          ...rows.map(({ id, cells: [first = "", ...more] }) => row([(id ? anchor(id) : "") + cell(first), ...more.map(cell)])),
        ].join("\n")),
    ].join("\n\n")
  }).join("\n\n"))
}
