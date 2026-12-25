// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { resolve } from "node:path"
import { pathToFileURL } from "node:url"
import { getCollection } from "astro:content"
import { dates } from "../../../../page-dates"
import { draftsMarkdown } from "../../../../terms/drafts"
import { load } from "../../../../terms/model"

export async function GET() {
  const { terms } = await load()
  const entries = new Map((await getCollection("docs")).map(entry => ["/" + entry.id + "/", entry]))
  const docsRoot = resolve("src/content/docs")
  const items = terms.filter(term => term.data["x-afakt-term-status"] === "draft").map(term => {
    const entry = entries.get(term.href)
    if (!entry) throw new Error("Missing term entry " + term.href)
    return {
      term,
      body: entry.body ?? "",
      fileURL: pathToFileURL(resolve(entry.filePath!)),
      docsRoot,
      updated: dates[entry.filePath?.replace(/^src\/content\/docs\//, "") ?? ""],
    }
  })
  return draftsMarkdown(items)
}
