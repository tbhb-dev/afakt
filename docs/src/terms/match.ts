// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Marks the uses of terms in a page's parsed HTML, for the cards of card.ts.

import { defaultTreeAdapter as adapter, html, type DefaultTreeAdapterTypes as Html } from "parse5"

/** Words that the site reads as one name. Without a term, they only keep a shorter name off them. */
export type Name = { text: string; term?: string; exact?: boolean }

type Page = { href: string; data: Record<string, any> }
export const slugOf = (href: string) => href.split("/").at(-2)!

/** The names of approved and draft terms, their admitted synonyms, and their approved aliases. */
export function namesOf(terms: Page[], aliases: (Page & { target: Page })[]): Name[] {
  const name = (text: string, term: Page, exact = !/\p{Ll}/u.test(text)): Name =>
    ({ text, term: term.data["x-afakt-everyday-word"] ? undefined : slugOf(term.href), exact })
  const live = (term: Page) => term.data["x-afakt-term-status"] !== "retired"
  return [
    ...terms.filter(live).flatMap(term => [
      name(term.data.title, term),
      ...term.data["x-afakt-synonyms"].filter((s: any) => s.status === "admitted").map((s: any) => name(s.label, term)),
    ]),
    ...aliases.filter(({ data, target }) => data["x-afakt-term-alias-status"] === "approved" &&
      data["x-afakt-alias-kind"] !== "former-name" && live(target))
      .map(({ data, target }) => name(data.title, target, true)),
  ]
}

// Inline elements that a name can run through.
const inline = new Set("abbr b cite del dfn em i ins mark q s small span strong time u var".split(" "))
// Their words stay unmarked, and still count for where a word starts and ends.
const quoted = new Set(["code", "kbd", "samp"])
// Nothing in these gets a card, not even a link.
const closed = new Set("astro-island button iframe label option picture pre script select style summary svg template textarea".split(" "))
const closedClasses = ["afakt-example", "expressive-code", "sr-only"]
const termPath = /^\/knowledge\/terms\/([a-z0-9-]+)\/?(#.*)?$/

const attr = (node: Html.Element, name: string) => node.attrs.find(attr => attr.name === name)?.value
const textOf = (node: Html.ChildNode): string => "childNodes" in node ? node.childNodes.map(textOf).join("") : "value" in node ? node.value : ""

/** `links` maps the last part of each term page's address, and of each alias page's, to its term. */
export function marker(names: Name[], links: Map<string, string>) {
  // A final y after a consonant is ies in the plural: activity, activities.
  const forms = names.flatMap(name => /[b-df-hj-np-tv-z]y$/.test(name.text)
    ? [name, { ...name, text: name.text.slice(0, -1) + "ies" }] : [name])
  const known = new Map(forms.map(name => [name.text.toLowerCase(), name]))
  const source = [...known.values()].map(name => name.text).sort((a, b) => b.length - a.length)
    .map(text => text.replace(/[.*+?^${}()|[\]\\/]/g, "\\$&").replaceAll(" ", "\\s+")).join("|")
  // A whole word: no part of a path, a file name, a flag, or a word with a hyphen.
  const pattern = new RegExp(`(?<![\\p{L}\\p{N}_\\-‐‑./\\\\@#=$~])(${source})(?:es|s)?(?![\\p{L}\\p{N}_])`, "giu")
  // Checked after the match, so that the words of a longer name never match a shorter one.
  const joined = /^[\-‐‑./\\@=:][\p{L}\p{N}_]/u

  /** Marks one page, and returns the terms that now have a card there. */
  return (tree: Html.DocumentFragment, path: string) => {
    const page = path.match(termPath)?.[1]
    const own = page && (links.get(page) ?? page)
    const used = new Set<string>(), section = new Set<string>()
    let text = "", split = 0
    let parts: { node: Html.TextNode; start: number }[] = []
    let quotes: { start: number; end: number; term?: string }[] = []
    const use = (term: string) => {
      const first = !section.has(term)
      section.add(term)
      used.add(term)
      return first
    }
    const linked = (node: Html.Element) => {
      const href = attr(node, "href")
      if (!href || !URL.canParse(href, "http://site" + path)) return
      const url = new URL(href, "http://site" + path)
      const slug = url.host === "site" ? url.pathname.match(termPath)?.[1] : undefined
      const term = slug && links.get(slug)
      if (!term || term === own) return
      node.attrs.push({ name: "data-term", value: term })
      used.add(term)
      return term
    }

    // A run is the text that a reader reads in one go: one paragraph, cell or item.
    function flush() {
      const wraps: { node: Html.TextNode; from: number; to: number; attrs: [string, string][] }[] = []
      let next = 0
      const passLinks = (end: number) => {
        for (; next < quotes.length && quotes[next]!.start < end; next++) if (quotes[next]!.term) use(quotes[next]!.term!)
      }
      for (const match of text.matchAll(pattern)) {
        const words = match[1]!.replace(/\s+/g, " ")
        const name = known.get(words.toLowerCase())
        const start = match.index, end = start + match[0].length
        if (!name?.term || name.term === own || (name.exact && words !== name.text)) continue
        if (joined.test(text.slice(end, end + 2))) continue
        if (quotes.some(quote => quote.start < end && quote.end > start)) continue
        passLinks(start)
        const first = use(name.term)
        const spans = parts.filter(part => part.start < end && part.start + part.node.value.length > start)
        const at = spans.length > 1 ? String(++split) : ""
        spans.forEach(({ node, start: offset }, index) => wraps.push({
          node, from: Math.max(0, start - offset), to: end - offset,
          attrs: [["data-term", name.term!], ...(first ? [["data-term-first", ""]] : []),
            ...(index ? [["data-term-rest", ""]] : []), ...(at ? [["data-term-at", at]] : [])] as [string, string][],
        }))
      }
      passLinks(Infinity)
      // From the last mark to the first, so that the earlier offsets in a node still hold.
      for (const { node, from, to, attrs } of wraps.reverse()) {
        const parent = node.parentNode!
        const span = adapter.createElement("span", html.NS.HTML, attrs.map(([name, value]) => ({ name, value })))
        adapter.insertText(span, node.value.slice(from, to))
        const tail = adapter.createTextNode(node.value.slice(to))
        node.value = node.value.slice(0, from)
        span.parentNode = tail.parentNode = parent
        parent.childNodes.splice(parent.childNodes.indexOf(node) + 1, 0, span, tail)
      }
      text = ""
      parts = []
      quotes = []
    }

    function walk(node: Html.ChildNode, prose: boolean) {
      if (node.nodeName === "#text") {
        if (prose) parts.push({ node: node as Html.TextNode, start: text.length })
        if (prose) text += (node as Html.TextNode).value
        return
      }
      if (!("tagName" in node)) return
      const tag = node.tagName
      const classes = attr(node, "class")?.split(/\s+/) ?? []
      // A footnote's number ends the run of text.
      if (tag === "sup") return flush()
      if (tag === "br") return void (text += "\n")
      if (closed.has(tag) || closedClasses.some(name => classes.includes(name)) ||
        node.attrs.some(({ name }) => name === "hidden" || name === "data-d2" || name === "data-d2-links")) return flush()
      if (tag === "a" || quoted.has(tag)) {
        const term = tag === "a" ? linked(node) : undefined
        if (!prose) return
        const start = text.length
        text += textOf(node) || "￼"
        quotes.push({ start, end: text.length, term })
        return
      }
      const through = inline.has(tag)
      if (!through) flush()
      if (tag === "h2" || tag === "h3") section.clear()
      // A heading's words get no card, and a link in it still does.
      const inside = prose && !/^h[1-6]$/.test(tag)
      for (const child of [...node.childNodes]) walk(child, inside)
      if (!through) flush()
    }

    // Each loop goes over a copy of the list, because a mark replaces the text node that it's in.
    for (const child of [...tree.childNodes]) walk(child, true)
    flush()
    return used
  }
}

/** Encodes a page's term cards in a script tag, escaping `<` so no definition can end it. */
export const cardScript = (cards: Record<string, unknown>) =>
  `<script type="application/json" data-term-cards>${JSON.stringify(cards).replaceAll("<", "\\u003c")}</script>`
