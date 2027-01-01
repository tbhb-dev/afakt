// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { page, link } from "../../../../../../../records/markdown"
import { steps, base, graph, links, trace, cue, redex } from "../../../../../../../records/language"

export function getStaticPaths() {
  return steps.map(step => ({ params: { kind: step.kind }, props: { step } }))
}
export function GET({ props: { step } }: { props: { step: typeof steps[number] } }) {
  return page(step.name, step.lead, [
    link("Language", base) + " · Draft", step.lead, "## Fields",
    ...step.fields.flatMap(f => [`- \`${f.key}\` (${f.type}, ${f.optional || "required"}) — ${f.text}`,
      ...f.children.map(c => `  - \`${c.key}\` (${c.type}, required) — ${c.text}`)]),
    "## Example", "\`\`\`json\n" + JSON.stringify(step.example, null, 2) + "\n\`\`\`", step.invalid,
    "## Semantics", ...trace.map(([state, text]) => "- \`" + state + "\` " + text), step.question,
    "## Invariants", ...step.invariants.map(([id, text]) => "- " + id + " — " + text),
    "## Source", "\`\`\`cue\n" + cue + "\`\`\`", "\`\`\`racket\n" + redex + "\`\`\`",
    "## Links", ...links.map(([name, path]) => "- " + link(name, graph + path)),
  ].join("\n\n"))
}
