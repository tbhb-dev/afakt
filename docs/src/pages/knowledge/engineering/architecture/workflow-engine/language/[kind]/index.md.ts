// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { page, link } from "../../../../../../../records/markdown"
import { steps, base, graph, flatten, links, trace, cue, redex } from "../../../../../../../records/language"

export function getStaticPaths() {
  return steps.map(step => ({ params: { kind: step.kind }, props: { step } }))
}
export function GET({ props: { step } }: { props: { step: typeof steps[number] } }) {
  return page(step.name, step.lead, [
    link("Language", base) + " · Draft", step.lead, "## Fields",
    ...flatten(step.fields).map(f => `- \`${f.path}\` (${f.type}, ${f.optional ? "optional" : "required"}) — ${f.text}`),
    ...(step.example ? ["## Example", "\`\`\`json\n" + JSON.stringify(step.example, null, 2) + "\n\`\`\`"] : []),
    ...(step.repair ? [step.repair.invalid, "## Semantics", ...trace.map(([state, text]) => "- \`" + state + "\` " + text), step.repair.question] : []),
    "## Invariants", ...step.invariants.map(([id, text, hash]) => "- " + link(id, graph + "invariants/#" + hash) + " — " + text),
    "## Source", "\`\`\`cue\n" + cue + "\`\`\`", ...(step.repair ? ["\`\`\`racket\n" + redex + "\`\`\`"] : []),
    "## Links", ...links.map(([name, path]) => "- " + link(name, graph + path)),
  ].join("\n\n"))
}
