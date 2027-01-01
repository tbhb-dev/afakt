// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

export function onRequest({ locals, url }) {
  if (locals.starlightRoute.entry.id === "404") return
  const href = url.pathname.replace(/\/?$/, "/index.md")
  locals.starlightRoute.head.push({ tag: "link", attrs: { rel: "alternate", type: "text/markdown", href } })
}
