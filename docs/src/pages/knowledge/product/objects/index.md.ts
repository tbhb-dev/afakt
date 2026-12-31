// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { inlineMarkdown } from "../../../../records/inline"
import { link, page } from "../../../../records/markdown"
import { objectPage, objects, OBJECTS_DESCRIPTION, parts } from "../../../../records/objects"

export async function GET() {
  const rows = (await objects()).map(({ id, title, badge, definitions }) => {
    const defined = definitions.map(text => inlineMarkdown(parts(text, id)).replaceAll("|", "\\|")).join(" and ")
    return `| ${link(title, objectPage(id))} | ${defined} | ${badge.label} |`
  })
  return page("Objects", OBJECTS_DESCRIPTION, ["| Object | Defined as | Status |", "| --- | --- | --- |", ...rows].join("\n"))
}
