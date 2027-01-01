// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

const sources = {
  rfc6901: {
    author: "Internet Engineering Task Force",
    year: "2013",
    title: "JavaScript Object Notation (JSON) Pointer",
    href: "https://www.rfc-editor.org/rfc/rfc6901.html#section-6",
    report: "RFC 6901",
    publisher: "RFC Editor",
  },
  "workflow-patterns": {
    author: "Russell, N. C., ter Hofstede, A. H. M., van der Aalst, W. M. P., & Mulyar, N. A.",
    shortAuthor: "Russell et al.",
    year: "2006",
    title: "Workflow control-flow patterns: a revised view",
    href: "https://research.tue.nl/p/en/research-outputs/workflow-control-flow-patterns-a-revised-view",
    report: "Report 06-22",
    publisher: "BPMcenter.org",
  },
}

export function citation(source, locator) {
  if (!Object.hasOwn(sources, source)) throw new Error("Unknown citation source: " + source)
  const { author, shortAuthor, year, title, href, report, publisher } = sources[source]
  return {
    id: "ref-" + source,
    label: `(${shortAuthor ?? author}, ${year}${locator ? ", " + locator : ""})`,
    prefix: `${author.endsWith(".") ? author : author + "."} (${year}). `,
    title,
    href,
    suffix: (report ? ` (${report})` : "") + "." + (publisher ? ` ${publisher}.` : ""),
  }
}
