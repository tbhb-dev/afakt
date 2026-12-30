// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Markdown copy of the page of each group of the API, for programs that read the docs.

import type { APIContext, InferGetStaticPropsType } from "astro"
import { apiGroups } from "../../../../../records/api"
import { link, page } from "../../../../../records/markdown"

export async function getStaticPaths() {
  return (await apiGroups()).map(group => ({ params: { group: group.name }, props: { group } }))
}

export async function GET({ props: { group } }: APIContext<InferGetStaticPropsType<typeof getStaticPaths>>) {
  const { title, description, folder } = group
  return page(`${title} API`, description, [
    "## Resources\n\nNone yet.",
    "## Operations\n\nNone yet.",
    link("Files at main", `https://github.com/tbhb-dev/afakt/tree/main/${folder}`),
  ].join("\n\n"))
}
