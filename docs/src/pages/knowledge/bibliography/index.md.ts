// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { writeMarkdown } from "@afakt/starlight-as-markdown"
import { bibliographyEntries } from "../../../bibliography/model"
import { description, referenceNodes, title } from "../../../bibliography/render.mjs"

export async function GET() {
  const children = referenceNodes(await bibliographyEntries(), true)
  return new Response(writeMarkdown({ type: "root", children }, { title, description }))
}
