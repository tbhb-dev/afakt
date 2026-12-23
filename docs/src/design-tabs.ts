// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Component pages under the design section are folders of tab pages:
// index (Guidelines), specifications, code and accessibility. List each
// component once in the sidebar and give its pages their tabs.
import { defineRouteMiddleware, type StarlightRouteData } from "@astrojs/starlight/route-data"

type Entry = StarlightRouteData["sidebar"][number]
type Link = Extract<Entry, { type: "link" }>
export type Tab = { label: string; href: string; current: boolean }

/** Component tab slugs and labels in display order. */
export const TABS = [
  ["", "Guidelines"],
  ["specifications", "Specifications"],
  ["code", "Code"],
  ["accessibility", "Accessibility"],
] as const

/** Route prefixes for design pages. */
export const SECTIONS = ["/knowledge/design/"] as const

const trim = (href: string) => href.replace(/\/$/, "")

// A group is a component when it holds a Guidelines page and only tab pages
// of the design section.
function tabsOf(entries: Entry[]): Map<string, Link> | undefined {
  const links = entries.filter((e): e is Link => e.type === "link")
  if (!links.length || links.length !== entries.length) return
  if (!links.every((e) => SECTIONS.some(section => e.href.startsWith(section)))) return
  const base = links.map((e) => trim(e.href)).sort((a, b) => a.length - b.length)[0]
  const found = new Map<string, Link>()
  for (const link of links) {
    const href = trim(link.href)
    if (href !== base && !href.startsWith(base + "/")) return
    const rest = href.slice(base.length).replace(/^\//, "")
    if (!TABS.some(([slug]) => slug === rest)) return
    found.set(rest, link)
  }
  return found.has("") ? found : undefined
}

function collapse(entries: Entry[], path: string, out: { tabs?: Tab[] }): Entry[] {
  return entries.map((entry) => {
    if (entry.type !== "group") return entry
    const found = tabsOf(entry.entries)
    if (!found) return { ...entry, entries: collapse(entry.entries, path, out) }
    const index = found.get("")!
    const current = [...found.values()].some((e) => trim(e.href) === path)
    if (current) {
      out.tabs = TABS.filter(([slug]) => found.has(slug)).map(([slug, label]) => ({
        label,
        href: found.get(slug)!.href,
        current: trim(found.get(slug)!.href) === path,
      }))
    }
    return { ...index, isCurrent: current }
  })
}

// Every page shows the design section in its sidebar, so every page collapses
// the component groups. Only the section's own pages get tabs.
export const onRequest = defineRouteMiddleware((context) => {
  const path = trim(context.url.pathname)
  const { starlightRoute: route } = context.locals as { starlightRoute: StarlightRouteData & { tabs?: Tab[] } }
  const out: { tabs?: Tab[] } = {}
  route.sidebar = collapse(route.sidebar, path, out)
  if (out.tabs && SECTIONS.some(section => (path + "/").startsWith(section))) route.tabs = out.tabs
})
