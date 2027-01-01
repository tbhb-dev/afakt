// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Which words of a page get a term's card.

import assert from "node:assert/strict"
import { parseFragment, serialize } from "parse5"
import { cardScript, marker, namesOf } from "./src/terms/match.ts"

const page = (slug, data) => ({ href: `/knowledge/terms/${slug}/`, data })
const term = (title, more = {}) => page(title.toLowerCase().replaceAll(" ", "-"), {
  title, "x-afakt-term-status": "approved", "x-afakt-synonyms": [], ...more,
})
const agent = term("agent")
const spec = term("agent spec", { "x-afakt-term-status": "draft" })
const protocol = term("Agent Client Protocol", { "x-afakt-synonyms": [
  { label: "agent wire", status: "admitted" }, { label: "old wire", status: "deprecated" },
] })
const change = term("change", { "x-afakt-everyday-word": true })
const event = term("change event")
const retired = term("park", { "x-afakt-term-status": "retired" })
const policy = term("agent policy")
const terms = [agent, spec, protocol, change, event, retired, policy]
const alias = (title, target, kind = "initialism", status = "approved") => ({
  ...page(title.toLowerCase().replaceAll(" ", "-"), { title, "x-afakt-alias-kind": kind, "x-afakt-term-alias-status": status }), target,
})
const aliases = [alias("ACP", protocol), alias("link hub", agent, "former-name", "retired"), alias("AGT", agent, "initialism", "draft")]
const slugs = [...terms, ...aliases].map(({ href, target }) => [href.split("/").at(-2), (target?.href ?? href).split("/").at(-2)])
const mark = marker(namesOf(terms, aliases), new Map(slugs))

// The marked words as [word], then /term if the word isn't the term's name, and * for a first use.
function marked(html, path = "/a/") {
  const tree = parseFragment(html)
  mark(tree, path)
  return serialize(tree)
    .replace(/<span data-term="([^"]*)"([^>]*)>([^<]*)<\/span>/g, (_, slug, rest, word) =>
      `[${word}${slug === word.toLowerCase().replaceAll(" ", "-") ? "" : "/" + slug}${rest.includes("first") ? "*" : ""}]`)
    .replace(/<a href="([^"]*)" data-term="([^"]*)">/g, "<a $2>")
}

for (const [html, want, path] of [
  // The longest name wins, drafts included, and a name is a whole word.
  ["An agent spec, then an Agent.", "An [agent spec*], then an [Agent*]."],
  ["agents, agent's, agents' and agent wires", "[agents/agent*], [agent]'s, [agents/agent]' and [agent wires/agent-client-protocol*]"],
  ["agentes", "[agentes/agent*]"],
  // A plural in ies, which must not leave the card to the shorter name "agent".
  ["Agent policies and an agent policy", "[Agent policies/agent-policy*] and an [agent policy]"],
  ["agently reagent agent_id", "agently reagent agent_id"],
  ["ACP and ACPs, not acp or Acp", "[ACP/agent-client-protocol*] and [ACPs/agent-client-protocol], not acp or Acp"],
  ["a/agent agent/b agent.md x.agent --agent", "a/agent agent/b agent.md x.agent --agent"],
  ["agent-side, sub-agent, agent spec-like", "agent-side, sub-agent, agent spec-like"],
  ["The <code>x</code>-agent and agent<code>s</code>.", "The <code>x</code>-agent and agent<code>s</code>."],
  ["one agent. That's an agent<sup>1</sup>", "one [agent*]. That's an [agent]<sup>1</sup>"],
  ["agent<sup>1</sup>spec and agent<sup>2</sup> spec", "[agent*]<sup>1</sup>spec and [agent]<sup>2</sup> spec"],
  // A name that runs through elements, or over a line break, is still one name.
  ["agent <strong>spec</strong> and agent\nspec and agent<br>spec",
    "[agent /agent-spec*]<strong>[spec/agent-spec*]</strong> and [agent\nspec/agent-spec] and [agent/agent-spec]<br>[spec/agent-spec]"],
  ["agent <code>spec</code>", "agent <code>spec</code>"],
  // Former, retired and deprecated names don't count, nor do draft aliases and everyday words.
  ["link hub, park, old wire, AGT, change", "link hub, park, old wire, AGT, change"],
  ["a change event", "a [change event*]"],
  // The first use in each section.
  ["<p>agent agent</p><h2>agent</h2><p>agent</p><h4>x</h4><p>agent</p>",
    "<p>[agent*] [agent]</p><h2>agent</h2><p>[agent*]</p><h4>x</h4><p>[agent]</p>"],
  // Hidden HTML gets no mark and doesn't take a section's first use.
  ["<span hidden>agent</span> agent", '<span hidden="">agent</span> [agent*]'],
  ['<div hidden><a href="/knowledge/terms/agent/">agent</a></div> agent',
    '<div hidden=""><a href="/knowledge/terms/agent/">agent</a></div> [agent*]'],
  // A link by hand gets the card for every term, and counts as a use.
  ['<a href="/knowledge/terms/change/">changes</a> <a href="../knowledge/terms/park/#x">parks</a>',
    '<a change>changes</a> <a park>parks</a>'],
  ['<h3><a href="/knowledge/terms/acp/">ACP</a></h3> agent <a href="/knowledge/terms/agent/">it</a>',
    '<h3><a agent-client-protocol>ACP</a></h3> [agent*] <a agent>it</a>'],
  ['<a href="/knowledge/terms/agent/">it</a> then agent', '<a agent>it</a> then [agent]'],
  ['<a href="https://example.com/knowledge/terms/agent/">agent</a>', '<a href="https://example.com/knowledge/terms/agent/">agent</a>'],
  // A term's page doesn't mark its own term.
  ['agent, agent spec, <a href="/knowledge/terms/agent/">it</a>',
    'agent, [agent spec*], <a href="/knowledge/terms/agent/">it</a>', "/knowledge/terms/agent/"],
  // An alias's page doesn't mark the term that it stands for.
  ['ACP, Agent Client Protocol, agent, <a href="/knowledge/terms/agent-client-protocol/">it</a>',
    'ACP, Agent Client Protocol, [agent*], <a href="/knowledge/terms/agent-client-protocol/">it</a>', "/knowledge/terms/acp/"],
]) assert.equal(marked(html, path), want, html)

// Nothing in these gets a mark.
for (const html of [
  "<a href=\"/x/\">agent</a>", "<code>agent</code>", "<pre><span>agent</span></pre>", "<kbd>agent</kbd>", "<samp>agent</samp>",
  "<svg><text>agent</text></svg>", "<picture><span>agent</span></picture>", "<button>agent</button>", "<label>agent</label>",
  "<summary>agent</summary>", "<h1>agent</h1>", "<h6><em>agent</em></h6>", "<astro-island><p>agent</p></astro-island>",
  "<span data-d2>agent</span>", "<div data-d2-links><a href=\"/knowledge/terms/agent/\">agent</a></div>",
  "<figure class=\"afakt-example not-content\"><p>agent</p></figure>", "<div class=\"expressive-code\">agent</div>",
  "<span class=\"sr-only\">agent</span>",
]) assert.ok(!marked(html).includes("data-term=") && !marked(html).includes("[agent") && !marked(html).includes("<a agent>"), html)

// A definition with "<" can't end the script element.
const tricky = { agent: ["agent", [], "Uses </script><img onerror=1> and <!-- x -->.", [], ""] }
const scriptTree = parseFragment(cardScript(tricky))
assert.equal(scriptTree.childNodes.length, 1)
assert.equal(scriptTree.childNodes[0].tagName, "script")
assert.deepEqual(JSON.parse(scriptTree.childNodes[0].childNodes[0].value), tricky)
