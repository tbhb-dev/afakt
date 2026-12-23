// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

export function onRequest({ locals, url }) {
  // A page without a content file, such as a list, has no Markdown copy.
  const { id, body } = locals.starlightRoute.entry
  if (id === "404" || !body) return
  const href = url.pathname.replace(/\/?$/, "/index.md")
  locals.starlightRoute.head.push({ tag: "link", attrs: { rel: "alternate", type: "text/markdown", href } })
}
