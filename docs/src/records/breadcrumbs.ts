// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { defineRouteMiddleware, type StarlightRouteData } from "@astrojs/starlight/route-data"
import { REQUIREMENTS } from "./filter"

// Leads from a requirement's page back to the list. The sentence is already the title, so the last crumb is the name.
export const onRequest = defineRouteMiddleware(({ locals, url }) => {
  const id = url.pathname.startsWith(REQUIREMENTS) && url.pathname.slice(REQUIREMENTS.length).replace(/\/$/, "")
  if (!id) return
  const { starlightRoute: route } = locals as { starlightRoute: StarlightRouteData & { breadcrumbs?: { label: string; href: string }[] } }
  route.breadcrumbs = [
    { label: "Knowledge", href: REQUIREMENTS },
    { label: "Requirements", href: REQUIREMENTS },
    { label: id, href: url.pathname },
  ]
})
