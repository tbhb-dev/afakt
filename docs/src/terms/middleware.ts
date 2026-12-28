// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { defineRouteMiddleware, type StarlightRouteData } from "@astrojs/starlight/route-data"
import { dates } from "../page-dates"
import { base, compareTitles, letter, load } from "./model"

type Entry = StarlightRouteData["sidebar"][number]
type Route = StarlightRouteData & { breadcrumbs: { label: string; href: string }[]; updated?: string }

export const onRequest = defineRouteMiddleware(async ({ locals, url }) => {
  const path = url.pathname.replace(/\/?$/, "/")
  if (!path.startsWith(base)) return
  const { starlightRoute: route } = locals as { starlightRoute: Route }
  const { terms, aliases } = await load()
  const link = (label: string, href: string): Entry => ({
    type: "link", label, href, isCurrent: path === href, badge: undefined, attrs: {},
  })
  const items = [...terms, ...aliases].sort((a, b) => compareTitles(a.data.title, b.data.title))
  const letters = Map.groupBy(items, item => letter(item.data.title))
  const draftsHref = base + "drafts/"
  const expand = (entries: Entry[]): Entry[] => entries.flatMap((entry): Entry[] => {
    if (entry.type === "group") return [{ ...entry, entries: expand(entry.entries) }]
    if (entry.type === "link" && entry.href === draftsHref) return []
    if (entry.type !== "link" || entry.href !== base) return [entry]
    const draftsEntry = entries.find(other => other.type === "link" && other.href === draftsHref)
    return [{
      type: "group", label: entry.label, collapsed: false, badge: undefined,
      entries: [
        link("Overview", base),
        ...(draftsEntry ? [link(draftsEntry.label, draftsHref)] : []),
        ...[...letters].map(([label, items]): Entry => ({
          type: "group", label, collapsed: !items.some(item => item.href === path), badge: undefined,
          entries: items.map(item => link(item.data.title, item.href)),
        })),
      ],
    }]
  })
  route.sidebar = expand(route.sidebar)
  if (path === base) route.updated = Object.keys(dates).filter(page => ("/" + page).startsWith(base)).map(page => dates[page]!).sort().at(-1)
  if (path !== base && route.breadcrumbs.length) route.breadcrumbs.at(-1)!.label = route.entry.data.title
  if (route.headings.length === 0) route.toc = undefined
  if (route.entry.data.type === "Term Alias") route.entry.data.pagefind = false
})
