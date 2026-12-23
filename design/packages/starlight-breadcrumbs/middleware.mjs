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

// A page that isn't in the sidebar goes below the page above it, such as a record below its list.
// Its link becomes the current one, so that the sidebar stays open there.
function below(entries, path) {
  const up = path.replace(/[^/]+\/?$/, "")
  if (up === "/") return
  const crumbs = trail(entries, item => {
    if (item.href !== up) return false
    item.isCurrent = true
    return true
  })
  return crumbs && [...crumbs, { label: path.slice(up.length).replace(/\/$/, ""), href: path }]
}

export function onRequest({ locals, url }) {
  const route = locals.starlightRoute
  const crumbs = trail(route.sidebar, item => item.isCurrent) ?? below(route.sidebar, url.pathname) ?? [{ label: route.entry.data.title, href: url.pathname }]
  if (route.topic) {
    const { label, href, landingPage } = route.topic
    crumbs.unshift({ label, href: href ?? landingPage })
  }
  route.breadcrumbs = crumbs
}
