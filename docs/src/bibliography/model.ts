// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { getCollection } from "astro:content"
import { referenceEntries } from "./render.mjs"

export async function bibliographyEntries() {
  return referenceEntries((await getCollection("bibliography")).map(({ data }) => data))
}
