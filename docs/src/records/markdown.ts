// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The parts that the Markdown copies of record pages share.

import { copyLink } from "@afakt/starlight-links"

export const page = (title: string, description: string, body: string) =>
  new Response(`---\ntitle: ${JSON.stringify(title)}\ndescription: ${JSON.stringify(description)}\n---\n\n${body}\n`)

/** The ID of a record, which links use, right before its heading. */
export const anchor = (id: string) => `<a id="${id}"></a>`

export const link = (text: string, href?: string) => href ? `[${text}](${copyLink(href)})` : text
