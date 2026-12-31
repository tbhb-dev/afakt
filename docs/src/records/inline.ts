// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { resolve } from "node:path"
import { pathToFileURL } from "node:url"
import { copyLink, resolveLink } from "@afakt/starlight-links"
import remarkParse from "remark-parse"
import { unified } from "unified"
import { parse } from "yaml"

type Phrase = { kind: "text" | "code"; value: string }
export type InlinePart = Phrase | { kind: "link"; href: string; label: Phrase[] }

const parser = unified().use(remarkParse)

/** A record's text, whose only markup is code in backticks. */
export const phrases = (text: string): Phrase[] =>
  text.split(/`([^`]+)`/).map((value, i) => ({ kind: i % 2 ? "code" : "text", value }))

export function proseLink(value: string, file: string, page: string) {
  if (value.startsWith("#") || value.startsWith("?")) return page + value
  if (value.startsWith("/") || /^(https?|mailto):/i.test(value)) return value
  const root = resolve("src/content/docs")
  const from = pathToFileURL(resolve(file))
  const href = resolveLink(value, from, root, "/", parse)
  if (href) return href
  if (/^\.\.?($|\/)/.test(value) && /(?:\/|\.)$/.test(value)) {
    const index = resolveLink(`${value.replace(/\/$/, "")}/index.md`, from, root, "/", parse)
    if (index) return index
  }
  throw new Error(`${file}: cannot resolve inline link ${value}`)
}

/** Without a page, the text is an old one, whose links may be gone: their words stay, with the target behind them. */
export function inline(text: string, file: string, page?: string): InlinePart[] {
  const { children } = parser.parse(text)
  const [paragraph] = children
  const unexpected = (type: string): never => { throw new Error(`${file}: unsupported inline markup ${type}`) }
  if (children.length !== 1 || paragraph?.type !== "paragraph") return unexpected(paragraph?.type ?? "empty text")
  const phrase = (node: (typeof paragraph.children)[number]): Phrase => {
    if (node.type === "text") return { kind: "text", value: node.value }
    if (node.type === "inlineCode") return { kind: "code", value: node.value }
    return unexpected(node.type)
  }
  return paragraph.children.flatMap((node): InlinePart[] => node.type !== "link" ? [phrase(node)]
    : page === undefined ? [...node.children.map(phrase), { kind: "text", value: ` (${node.url})` }]
    : [{ kind: "link", href: proseLink(node.url, file, page), label: node.children.map(phrase) }])
}

function phraseMarkdown({ kind, value }: Phrase) {
  if (kind === "text") return value.replace(/[\\`*_[\]<>~&]/g, "\\$&")
  const fence = "`".repeat(1 + Math.max(0, ...[...value.matchAll(/`+/g)].map(match => match[0].length)))
  const pad = /^`|`$|^ .* $/.test(value) ? " " : ""
  return fence + pad + value + pad + fence
}

export function inlineMarkdown(parts: InlinePart[]): string {
  return parts.map(part => part.kind === "link"
    ? `[${part.label.map(phraseMarkdown).join("")}](${copyLink(part.href).replace(/[()]/g, ch => ch === "(" ? "%28" : "%29")})`
    : phraseMarkdown(part)).join("")
}
