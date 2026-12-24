// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Markdown copy of the index of faults, for programs that read the docs.

import { faultIndex, faultTable, FAULTS_DESCRIPTION, FAULTS_INTRODUCTION } from "../../../../records/faults"
import { link, page } from "../../../../records/markdown"
import { capital } from "../../../../records/model"

export async function GET() {
  const { groups, retired } = await faultIndex()
  return page("Faults", FAULTS_DESCRIPTION, [
    ...FAULTS_INTRODUCTION.map(parts => parts.map(part => typeof part === "string" ? part : link(...part)).join("")),
    ...groups.map(({ title, page, level, rows }) => [`${"#".repeat(level)} ${link(capital(title), page)}`, ...(rows.length ? [faultTable(rows, false)] : [])].join("\n\n")),
    ...(retired.length ? [`## Retired\n\nThese can't happen anymore.\n\n${faultTable(retired, true)}`] : []),
  ].join("\n\n"))
}
