// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The start page, its Markdown copy, and llms.txt all show this list.

import { getEntry } from "astro:content"
import { FAULTS_DESCRIPTION } from "./records/faults"
import { link } from "./records/markdown"
import { ruleListDescription, ruleListTitle } from "./records/rules"
import { base as termsPage, description as termsDescription, title as termsTitle } from "./terms/model"

type Page = { title: string; href: string; description: string }

export const title = "afakt documentation"
export const description = "How to run workloads with afakt, what each command does, and how afakt is designed and built."

async function doc(id: string): Promise<Page> {
  const entry = await getEntry("docs", id)
  if (!entry?.data.description) throw new Error(`The start page links to ${id}, which is missing or has no description`)
  return { title: entry.data.title, href: `/${id}/`, description: entry.data.description }
}

const docs = (folder: string, ids: string[]) => Promise.all(ids.map(id => doc(folder + id)))
const commands = "manual/reference/commands/"

/** The parts of the page, each with the pages that it links to. */
export const parts = async (): Promise<{ title: string; pages: Page[] }[]> => [
  {
    title: "Workloads",
    pages: [
      ...await docs("manual/explanation/", ["workloads", "workloads/storage"]),
      ...await docs(`${commands}afakt/`, ["afakt-workload.1", "afakt-workload-run.1", "afakt-workload-exec.1"]),
    ],
  },
  {
    title: "Commands",
    pages: [
      ...await docs(`${commands}afakt/`, ["afakt.1", "afakt-server.1", "afakt-worker.1", "afakt-secret.1", "afakt-config.1", "afakt.toml.5"]),
      await doc(`${commands}afaktup/afaktup.1`),
    ],
  },
  {
    title: "Knowledge base",
    pages: [
      { title: termsTitle, href: termsPage, description: termsDescription },
      { title: "Faults", href: "/knowledge/engineering/faults/", description: FAULTS_DESCRIPTION },
      { title: ruleListTitle, href: "/knowledge/engineering/rules/", description: ruleListDescription },
      ...await docs("knowledge/", ["engineering/architecture", "engineering/architecture/workloads", "design"]),
    ],
  },
]

/** The parts as Markdown, in the form that llmstxt.org describes. */
export const markdown = async () => (await parts())
  .map(({ title, pages }) => `## ${title}\n\n${pages.map(({ title, href, description }) => `- ${link(title, href)}: ${description}`).join("\n")}`)
  .join("\n\n")
