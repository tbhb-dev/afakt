// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Section indexes have the sidebar label "Overview" (see docs/sidebar.test.mjs).
function landing(entries) {
  const index = entries.find(item => item.type === "link" && item.label === "Overview")
  if (index) return index.href
  for (const item of entries) {
    const href = item.type === "link" ? item.href : landing(item.entries)
    if (href) return href
  }
}

function trail(entries, found) {
  for (const item of entries) {
    if (item.type === "link") {
      if (found(item)) return [{ label: item.label, href: item.href }]
    } else {
      const children = trail(item.entries, found)
      if (children) return [{ label: item.label, href: landing(item.entries) }, ...children]
    }
  }
}

// A page that isn't in the sidebar goes below the nearest page above it that is, such as a record below its list.
// That includes a page that hides itself with `sidebar.hidden`.
// That link becomes the current one, so that the sidebar stays open there.
// The page has its title as the label, unless that's a long sentence, such as a requirement's.
// Each folder in between has a link too. A page whose folders have no pages says `folderPages: false`.
function below(entries, path, { title, folderPages = true }) {
  const rest = []
  for (let at = path; ; ) {
    const up = at.replace(/[^/]+\/?$/, "")
    if (up === "/" || up === at) return
    const folder = at.slice(up.length).replace(/\/$/, "")
    const words = folder.replaceAll("-", " ").replace(/^./, first => first.toUpperCase())
    if (at === path || folderPages) rest.unshift({ label: at !== path ? words : title.length <= 60 ? title : folder, href: at })
    const crumbs = trail(entries, item => {
      if (item.href !== up) return false
      item.isCurrent = true
      return true
    })
    if (crumbs) return [...crumbs, ...rest]
    at = up
  }
}

export function onRequest({ locals, url }) {
  if (url.pathname === "/") return
  const route = locals.starlightRoute
  const crumbs = trail(route.sidebar, item => item.isCurrent) ?? below(route.sidebar, url.pathname, route.entry.data) ?? [{ label: route.entry.data.title, href: url.pathname }]
  if (route.topic) {
    const { label, href, landingPage } = route.topic
    crumbs.unshift({ label, href: href ?? landingPage })
  }
  route.breadcrumbs = crumbs
}
