// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Pure helpers for the draft-terms page and its Markdown copy.
// Kept free of astro:content so tests can render components without mocking it.

import { address, convert } from "@afakt/starlight-as-markdown"
import { resolveLink } from "@afakt/starlight-links"
import { parse } from "yaml"
import { link, page } from "../records/markdown"
import type { Term } from "./model"

const counted = (count: number, one: string, many = `${one}s`) => `${count} ${count === 1 ? one : many}`

export const draftsPath = "/knowledge/terms/drafts/"
export const draftsTitle = "Term drafts"
export const draftsDescription = "The maintainer hasn't approved these terms yet."
export const allApproved = "Every term is approved."
export const draftsNote = (count: number) => counted(count, "draft term", "draft terms")
export const draftsSentence = (count: number) =>
  ` lists ${draftsNote(count)} that ${count === 1 ? "waits" : "wait"} for approval.`

export const termSlug = (term: Term) => term.href.split("/").filter(Boolean).at(-1)!

const plain = (labels: string[]) => labels.map(label => ({ label, note: undefined }))

export function termGroups(term: Term) {
  const byState = (state: string) => term.data["x-afakt-synonyms"].filter(name => name.status === state)
  return [
    { title: "Short form", names: plain(term.shortForms) },
    { title: "Also called", names: byState("admitted") },
    { title: "Don't use", names: byState("deprecated") },
    { title: "Former name", names: plain(term.formerNames) },
  ].filter(group => group.names.length > 0)
}

/** Shifts h2-h5 headings down one level and prefixes ids and matching internal links outside code blocks. */
export function nestHtml(html: string, prefix: string): string {
  const parts = html.split(/(<pre\b[\s\S]*?<\/pre>|<code\b[\s\S]*?<\/code>)/gi)
  const ids = new Set<string>()
  for (let i = 0; i < parts.length; i += 2) {
    for (const match of parts[i]!.matchAll(/\bid="([^"]+)"/gi)) ids.add(match[1]!)
  }
  const prefixIds = (value: string) => value.split(/\s+/).map(id => ids.has(id) ? prefix + id : id).join(" ")
  for (let i = 0; i < parts.length; i += 2) {
    parts[i] = parts[i]!
      .replace(/<(\/?)h([2-5])(?=[\s>])/gi, (_, slash, level) => `<${slash}h${Number(level) + 1}`)
      .replace(/\b(id)="([^"]+)"/gi, (_, attr, value) => `${attr}="${prefix}${value}"`)
      .replace(/\b(aria-(?:labelledby|describedby))="([^"]+)"/gi, (_, attr, value) => `${attr}="${prefixIds(value)}"`)
      .replace(/\b(href)="#([^"]+)"/gi, (_, attr, value) => ids.has(value) ? `${attr}="#${prefix}${value}"` : `${attr}="#${value}"`)
  }
  return parts.join("")
}

const headingSlug = (text: string) =>
  text.replace(/`([^`]*)`/g, "$1").toLowerCase().replace(/[^\p{L}\p{M}\p{N}\p{Pc} -]/gu, "").replaceAll(" ", "-")

/** Shifts headings down one level and prefixes their anchors and matching links outside fenced code blocks. */
export function nestMarkdown(markdown: string, prefix: string): string {
  const lines = markdown.split("\n")
  const seen = new Map<string, number>()
  const ids = new Set<string>()
  const stepFence = (line: string, fence?: string) => {
    const mark = /^ {0,3}(`{3,}|~{3,})/.exec(line)
    if (!mark) return { fence, isFence: false }
    if (!fence) return { fence: mark[1]![0]!.repeat(mark[1]!.length), isFence: true }
    if (mark[1]![0] === fence[0] && mark[1]!.length >= fence.length) return { fence: undefined, isFence: true }
    return { fence, isFence: true }
  }
  let fence: string | undefined
  const shifted = lines.map(line => {
    const next = stepFence(line, fence)
    fence = next.fence
    if (fence || next.isFence) return line
    const heading = /^(#{1,5})( +)(.+)$/.exec(line)
    if (!heading) return line
    const base = headingSlug(heading[3]!.replace(/\s+#+\s*$/, "").trim())
    const count = seen.get(base) ?? 0
    seen.set(base, count + 1)
    const id = count ? `${base}-${count}` : base
    ids.add(id)
    return `<a id="${prefix}${id}"></a>\n\n#${heading[1]}${heading[2]}${heading[3]}`
  })
  fence = undefined
  return shifted.map(line => {
    const next = stepFence(line, fence)
    fence = next.fence
    if (fence || next.isFence) return line
    return line.replace(/\]\(#([^)\s]+)\)/g, (all, id) => ids.has(id) ? `](#${prefix}${id})` : all)
  }).join("\n")
}

export interface MarkdownDraftItem {
  term: Term
  body: string
  fileURL: URL
  docsRoot: string
  updated?: string
}

export function draftsMarkdown(items: MarkdownDraftItem[]) {
  if (items.length === 0) return page(draftsTitle, draftsDescription, allApproved)
  const sections = items.map(({ term, body, fileURL, docsRoot, updated }) => {
    const slug = termSlug(term)
    const converted = convert(body, {
      title: term.data.title,
      description: term.data.description,
      isMdx: false,
      resolve: (url: string) => address(resolveLink(url, fileURL, docsRoot, "/", parse) ?? url, term.href),
      diagram: () => "",
      image: (url: string) => url,
    }).replace(/^---\n[\s\S]*?\n---\n\n/, "").trim()
    const groups = termGroups(term)
    const parts: string[] = [
      `## ${link(term.data.title, term.href)}`,
      ...updated ? [`Last changed ${updated}`] : [],
      ...term.replacements.map(next => `Use ${link(next.data.title, next.href)} instead.`),
      term.data.description,
      ...groups.length ? [groups.map(({ title, names }) =>
        `- ${title}:\n` + names.map(({ label, note }) => `  - ${label}${note ? `: ${note}` : ""}`).join("\n"),
      ).join("\n")] : [],
      ...converted ? [nestMarkdown(converted, `${slug}--`)] : [],
      ...term.confusable.length ? [
        "### Not the same as\n\n" + term.confusable.map(other => `- ${link(other.data.title, other.href)}: ${other.data.description}`).join("\n"),
      ] : [],
      ...term.data.sources.length ? [
        "### Sources\n\n" + term.data.sources.map(source => `- ${link(source.title, source.resource)}`).join("\n"),
      ] : [],
      ...term.derivations.length ? [
        "### Derived from\n\n" + term.derivations.map(source => `- ${link(source.title, source.href)}`).join("\n"),
      ] : [],
    ]
    return parts.join("\n\n")
  })
  return page(draftsTitle, draftsDescription, [draftsNote(items.length), ...sections].join("\n\n"))
}
