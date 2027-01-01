// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { page, link } from "../../../../../../records/markdown"
import { lead, steps } from "../../../../../../records/language"

export function GET() {
  return page("Language", lead, [lead, ...steps.map(s => "- " + link(s.name, s.href) + " — " + s.lead)].join("\n\n"))
}
