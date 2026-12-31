// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Markdown copy of the page of each object, for programs that read the docs.

import type { APIContext, InferGetStaticPropsType } from "astro"
import { inlineMarkdown } from "../../../../../records/inline"
import { anchor, page } from "../../../../../records/markdown"
import { objectDescription, objects, parts } from "../../../../../records/objects"

export async function getStaticPaths() {
  return (await objects()).map(object => ({ params: { object: object.id }, props: { object } }))
}

export async function GET({ props: { object } }: APIContext<InferGetStaticPropsType<typeof getStaticPaths>>) {
  const { id, title, badge, definitions, tables } = object
  const cell = (text: string) => inlineMarkdown(parts(text, id)).replaceAll("|", "\\|")
  const row = (cells: string[]) => `| ${cells.join(" | ")} |`
  return page(title, objectDescription(title), [
    `**Status:** ${badge.label}`,
    `Defined as ${definitions.map(cell).join(" and ")}.`,
    ...tables.map(({ title, columns, rows }) =>
      [
        `## ${title}`, "", row(columns), row(columns.map(() => "---")),
        ...rows.map(({ id, cells: [first = "", ...more] }) => row([(id ? anchor(id) : "") + cell(first), ...more.map(cell)])),
      ].join("\n")),
  ].join("\n\n"))
}
