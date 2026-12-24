// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { resolve } from "node:path"
import { pathToFileURL } from "node:url"
import { resolveLink } from "@afakt/starlight-links"
import remarkParse from "remark-parse"
import { unified } from "unified"
import { parse } from "yaml"
import { ORIGIN } from "../origin.mjs"

type Phrase = { kind: "text" | "code"; value: string }
export type InlinePart = Phrase | { kind: "link"; href: string; label: Phrase[] }

const parser = unified().use(remarkParse)

export function proseLink(value: string, file: string, page: string) {
  if (value.startsWith("#") || value.startsWith("?")) return new URL(value, new URL(page, ORIGIN)).href.slice(ORIGIN.length)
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

export function inline(text: string, file: string, page: string): InlinePart[] {
  const { children } = parser.parse(text)
  const [paragraph] = children
  const unexpected = (type: string): never => { throw new Error(`${file}: unsupported inline markup ${type}`) }
  if (children.length !== 1 || paragraph?.type !== "paragraph") return unexpected(paragraph?.type ?? "empty text")
  const phrase = (node: (typeof paragraph.children)[number]): Phrase => {
    if (node.type === "text") return { kind: "text", value: node.value }
    if (node.type === "inlineCode") return { kind: "code", value: node.value }
    return unexpected(node.type)
  }
  return paragraph.children.map(node => node.type === "link"
    ? { kind: "link", href: proseLink(node.url, file, page), label: node.children.map(phrase) }
    : phrase(node))
}

function phraseMarkdown({ kind, value }: Phrase) {
  if (kind === "text") return value.replace(/[\\`*_[\]<>~&]/g, "\\$&")
  const fence = "`".repeat(1 + Math.max(0, ...[...value.matchAll(/`+/g)].map(match => match[0].length)))
  const pad = /^`|`$|^ .* $/.test(value) ? " " : ""
  return fence + pad + value + pad + fence
}

export function inlineMarkdown(parts: InlinePart[]): string {
  return parts.map(part => part.kind === "link"
    ? `[${part.label.map(phraseMarkdown).join("")}](${new URL(part.href, ORIGIN).href.replace(/[()]/g, ch => ch === "(" ? "%28" : "%29")})`
    : phraseMarkdown(part)).join("")
}
