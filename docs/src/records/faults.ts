// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The faults, each joined with the system that handles it.

import { status } from "@afakt/starlight-theme/status.mjs"
import { getCollection } from "astro:content"
import { toString } from "mdast-util-to-string"
import gfm from "remark-gfm"
import markdown from "remark-parse"
import { unified } from "unified"
import { critical, criticality, tested, word } from "./fault-cells"
import { link } from "./markdown"
import { capital, systems } from "./model"
import { once } from "./once"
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

const parser = unified().use(markdown).use(gfm)
type Block = ReturnType<typeof parser.parse>["children"][number]

// A space between the blocks and cells keeps their words apart.
const words = (block: Block): string =>
  "children" in block && !["paragraph", "heading", "tableCell"].includes(block.type) ? block.children.map(child => words(child as Block)).join(" ") : toString(block, { includeHtml: false })

// A message has a space, a colon, or a hyphen, or is a code of the API such as LaunchNotFound, or is one of two words. Names of tools,
// and commands with an option, aren't messages.
const message = (code: string) => (/[ :-]/.test(code) || /^(?:[A-Z]+[a-z]+){2,}$/.test(code) || ["Killed", "timeout", "Timeout"].includes(code)) && !/^(?:afakt-|(?:\w+ )*-)/.test(code)
const quoted = (node: Block): string[] => node.type === "inlineCode" ? [node.value.trim()] : "children" in node ? node.children.flatMap(child => quoted(child as Block)) : []

/** What people see of a fault: the sections "Effect" and "Detection" of its page, as plain text, and the messages under "Detection". */
function seen(body: string) {
  let section = ""
  const text: string[] = []
  const messages: string[] = []
  for (const block of parser.parse(body).children) {
    if (block.type === "heading" && block.depth <= 2) section = toString(block)
    else if (["Effect", "Detection"].includes(section)) {
      text.push(words(block))
      if (section === "Detection") messages.push(...quoted(block).filter(message))
    }
  }
  return { seen: text.join(" "), messages: [...new Set(messages)] }
}

type System = Awaited<ReturnType<typeof systems>>[number]

/** Every fault, the most critical first. */
export const faults = once(async () => {
  const all = await systems()
  return (await getCollection("docs")).flatMap(({ id, data, filePath, body }) => {
    if (data.type !== "Fault") return []
    const [to] = data["x-afakt-relations"]["handled-by"]
    const found = target(filePath!, to)
    const system = found && "collection" in found && found.collection === "systems" ? all.find(system => system.id === found.id) : undefined
    if (!system) throw new Error(`${id}: handled-by names ${to}, which isn't a system`)
    return [{
      title: data.title,
      description: data.description,
      ...seen(body!),
      href: `/${id}/`,
      system,
      dormant: data["x-afakt-fault-dormant"],
      retired: data["x-afakt-fault-status"] === "retired",
      badge: status("Fault", data["x-afakt-fault-status"]),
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
})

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
