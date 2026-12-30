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
  const { name, title, description } = group
  return page(title, description, [
    "## Resources\n\nNone yet.",
    "## Operations\n\nNone yet.",
    link("Files at main", `https://github.com/tbhb-dev/afakt/tree/main/api/server/${name}/v1`),
  ].join("\n\n"))
}
