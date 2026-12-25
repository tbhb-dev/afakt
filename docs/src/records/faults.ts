// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The faults, each joined with the system that handles it.

import { getCollection } from "astro:content"
import { critical, criticality, tested, word } from "./fault-cells"
import { link } from "./markdown"
import { capital, systems } from "./model"
import { target } from "./target"

export const FAULTS_DESCRIPTION = "The failure conditions that afakt can meet, and what it does about each one today."

const PROCESS = "/knowledge/processes/fault-management/fault-pages/"

/** The introduction of the index, one list for each paragraph. A pair is the text of a link and its address. */
export const FAULTS_INTRODUCTION: (string | [string, string])[][] = [
  ["A fault is a known failure condition, such as a full disk or a database that's down. To troubleshoot a problem, look here for what you see. Each fault has a page that says what harm it does, what afakt does about it today, and what to do when it happens."],
  ["The guide for fault pages says what the ", ["responses", `${PROCESS}#responses`], " and the ", ["criticality", `${PROCESS}#scores`], " mean."],
]

export const LEADS_TO = {
  "work-lost": "Someone loses work",
  exposed: "Someone gets data that they shouldn't have",
  "service-down": "The server or a worker is down",
  "cannot-start": "A workload doesn't start",
  "work-blocked": "Work can't continue",
  "wrong-answer": "afakt gives a wrong answer",
  "not-cleaned-up": "Something remains that should end",
  "cannot-stop": "Something can't be stopped",
  "computer-affected": "The rest of the computer suffers",
}

type System = Awaited<ReturnType<typeof systems>>[number]

/** Every fault, the most critical first. */
export async function faults() {
  const all = await systems()
  return (await getCollection("docs")).flatMap(({ id, data, filePath }) => {
    if (data.type !== "Fault") return []
    const [to] = data["x-afakt-relations"]["handled-by"]
    const found = target(filePath!, to)
    const system = found && "collection" in found && found.collection === "systems" ? all.find(system => system.id === found.id) : undefined
    if (!system) throw new Error(`${id}: handled-by names ${to}, which isn't a system`)
    return [{
      title: data.title,
      description: data.description,
      href: `/${id}/`,
      system,
      dormant: data["x-afakt-fault-dormant"],
      retired: data["x-afakt-fault-status"] === "retired",
      leadsTo: LEADS_TO[data["x-afakt-fault-leads-to"]],
      response: word(data["x-afakt-fault-response"]),
      score: data["x-afakt-fault-criticality"],
      criticality: criticality(data),
      tested: tested(data),
      /** What the filters of the catalog choose from. A fault is also in each system around its own. */
      values: {
        "leads-to": [data["x-afakt-fault-leads-to"]],
        system: system.part.map(({ id }) => id),
        response: [data["x-afakt-fault-response"]],
        criticality: critical(data) ? ["critical"] : [],
        tested: [data["x-afakt-tests"].length ? "yes" : "no"],
      },
    }]
  }).sort((a, b) => b.score - a.score || a.title.localeCompare(b.title))
}

export type Fault = Awaited<ReturnType<typeof faults>>[number]

const within = (whole: System, { system }: Fault) => system.part.some(({ page }) => page === whole.page)

/** The faults of a system and of the systems inside it, without the retired ones. */
export async function faultsIn(system: System) {
  return (await faults()).filter(fault => !fault.retired && within(system, fault))
}

/** The groups of the index: each system that has faults or contains one that does. Then come the retired faults. */
export async function faultIndex() {
  const all = await faults()
  const current = all.filter(fault => !fault.retired)
  return {
    count: current.length,
    groups: (await systems())
      .filter(system => current.some(fault => within(system, fault)))
      .map(system => ({ ...system, level: Math.max(2, system.part.length), rows: current.filter(fault => fault.system.page === system.page) })),
    retired: all.filter(fault => fault.retired),
  }
}

/** The Markdown copy of the table. */
export function faultTable(rows: Fault[], showSystem: boolean) {
  const line = (cells: string[]) => `| ${cells.join(" | ")} |`
  const head = ["Fault", ...(showSystem ? ["System"] : []), "Leads to", "Response", "Criticality", "Tested"]
  return [
    line(head),
    line(head.map(() => "---")),
    ...rows.map(({ title, href, dormant, system, leadsTo, response, criticality, tested }) => line([
      `${link(title, href)}${dormant ? " (not in use yet)" : ""}`,
      ...(showSystem ? [link(capital(system.title), system.page)] : []),
      leadsTo, response, criticality, tested,
    ])),
  ].join("\n")
}
