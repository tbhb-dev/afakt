// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Gives each page the day of its last change. docs/page-dates.mjs writes the file, and only for the published site.
import { defineRouteMiddleware, type StarlightRouteData } from "@astrojs/starlight/route-data"

const files = import.meta.glob<Record<string, string>>("../page-dates.json", { eager: true, import: "default" })

/** The days, by the path of the page below src/content/docs. */
export const dates = Object.values(files)[0] ?? {}

export const onRequest = defineRouteMiddleware(({ locals }) => {
  const { starlightRoute: route } = locals as { starlightRoute: StarlightRouteData & { updated?: string } }
  route.updated = dates[route.entry.filePath?.replace(/^src\/content\/docs\//, "") ?? ""]
})
