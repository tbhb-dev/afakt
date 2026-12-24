// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Markdown copy of the page of each system, for programs that read the docs.

import type { APIContext, InferGetStaticPropsType } from "astro"
import { status } from "@afakt/starlight-theme/status.mjs"
import { faultsIn, faultTable } from "../../../../../records/faults"
import { link, page } from "../../../../../records/markdown"
import { capital, index, systems } from "../../../../../records/model"

export async function getStaticPaths() {
  return (await systems()).map(system => ({ params: { system: system.path.slice(0, -1) || undefined }, props: { system } }))
}

export async function GET({ props: { system } }: APIContext<InferGetStaticPropsType<typeof getStaticPaths>>) {
  const above = system.part.slice(0, -1)
  const inside = (await systems()).filter(({ part }) => part.slice(0, -1).some(({ page }) => page === system.page))
  const count = (await index(system)).reduce((sum, { rows }) => sum + rows.length, 0)
  const faults = await faultsIn(system)
  return page(capital(system.title), system.description, [
    system.description,
    `**Status:** ${status("System", system.state).label}`,
    ...(above.length ? [`**Part of:** ${above.map(({ title, page }) => link(title, page)).join(" › ")}`] : []),
    ...(inside.length ? [`## Contains\n\n${inside.map(({ title, description, page, part }) => `${"  ".repeat(part.length - system.part.length - 1)}- ${link(capital(title), page)}: ${description}`).join("\n")}`] : []),
    `## Requirements\n\n${count ? link(count === 1 ? "1 requirement" : `${count} requirements`, system.href) : "This system has no requirements yet."}`,
    `## Faults\n\n${faults.length ? faultTable(faults, inside.length > 0) : "This system has no known faults yet."}`,
  ].join("\n\n"))
}
