// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The parts that the Markdown copies of record pages share.

import { ORIGIN } from "../origin.mjs"

export const page = (title: string, description: string, body: string) =>
  new Response(`---\ntitle: ${JSON.stringify(title)}\ndescription: ${JSON.stringify(description)}\n---\n\n${body}\n`)

export const link = (text: string, href?: string) => href ? `[${text}](${new URL(href, ORIGIN).href})` : text
