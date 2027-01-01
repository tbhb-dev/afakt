// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { existsSync, readFileSync, readdirSync, statSync } from "node:fs"
import { address, convert, marked } from "@afakt/starlight-as-markdown"
import { satteri } from "@astrojs/markdown-satteri"
import { copyMarkdown, markdownURL } from "@afakt/starlight-as-markdown/client"
import { copyLink } from "@afakt/starlight-links"
import { toString } from "mdast-util-to-string"
import { parse } from "parse5"
import remarkGfm from "remark-gfm"
import remarkParse from "remark-parse"
import { unified } from "unified"
import { parse as yaml } from "yaml"
import bibliography, { satteriCitations } from "./src/bibliography/transform.mjs"
import { inline } from "./src/inline-diagrams.mjs"
import registry from "./src/markdown-components.mjs"

const root = "docs/dist/"
const inlined = []
const read = file => readFileSync(root + file, "utf8")
const page = path => read(path + "/index.md")
for (const format of ["html", "md"]) {
  const retired = `knowledge/engineering/architecture/12-glossary/index.${format}`
  assert.equal(existsSync(root + retired), false, retired)
}
for (const file of readdirSync(root, { recursive: true })) {
  // A mockup is a screen in a frame, not a page with text to copy.
  if (!file.endsWith("/index.html") || file.startsWith("mockups/")) continue
  const md = file.replace(/html$/, "md")
  assert.ok(read(file).includes('rel="alternate" type="text/markdown" href="/' + md + '"'), file)
  assert.doesNotMatch(read(md), /^import .*\.astro"|^import .*\?raw"/m, md)
}

const markdown = unified().use(remarkParse).use(remarkGfm)
const nodes = node => [node, ...(node.childNodes ?? node.children ?? []).flatMap(nodes)]
const attribute = (node, name) => node.attrs?.find(attr => attr.name === name)?.value
const hasClass = name => node => attribute(node, "class")?.split(" ").includes(name)
const content = node => nodes(node).map(({ value = "" }) => value).join("")

// The IDs that a link to a copy can use: its headings, as Starlight names them, and its explicit anchors.
function anchorsIn(tree) {
  const seen = new Map()
  return new Set(nodes(tree).flatMap(node => {
    if (node.type === "html") return [...node.value.matchAll(/<a id="([^"]+)">/g)].map(([, id]) => id)
    if (node.type !== "heading") return []
    const slug = toString(node).toLowerCase().replace(/[^\p{L}\p{M}\p{N}\p{Pc} -]/gu, "").replaceAll(" ", "-")
    const count = seen.get(slug) ?? 0
    seen.set(slug, count + 1)
    return [count ? `${slug}-${count}` : slug]
  }))
}

const copies = new Map()
for (const file of readdirSync(root, { recursive: true }).filter(file => /(^|\/)index\.md$/.test(file))) {
  const [, header, body] = /^---\n([\s\S]+?\n)---\n([\s\S]*)$/.exec(read(file))
  const tree = markdown.parse(body)
  copies.set("/" + file, {
    data: yaml(header), tree, anchors: anchorsIn(tree),
    // Parsed at each use. Every page has the whole sidebar, so keeping all of them takes gigabytes.
    get html() { return parse(read(file.replace(/md$/, "html"))) },
  })
}

function checkLinks(from, tree) {
  for (const { type, url } of nodes(tree)) {
    if (!["link", "image", "definition"].includes(type)) continue
    const about = `${from}: ${url}`
    assert.ok(!url.startsWith("https://docs.afakt.dev"), about)
    if (/^(?:[a-z][a-z\d+.-]*:|\/\/)/i.test(url)) continue
    assert.match(url, /^[/#]/, about)
    const { pathname, hash } = new URL(url, "https://docs.invalid" + from)
    const [path, id] = [pathname, hash.slice(1)].map(decodeURIComponent)
    assert.ok(statSync(root + path, { throwIfNoEntry: false })?.isFile(), about)
    if (!id) continue
    const ids = path.endsWith(".html") ? new Set(nodes(parse(read(path))).map(node => attribute(node, "id"))) : copies.get(path)?.anchors
    assert.ok(ids?.has(id), about)
  }
}

for (const [file, { data, tree, html }] of copies) {
  assert.ok(data.title && data.description, file)
  checkLinks(file, tree)
  // The copy says what the row below the title of the page shows.
  const row = nodes(html).find(hasClass("page-attributes"))
  const shown = row ? nodes(row) : []
  const details = shown.find(hasClass("page-status-details"))
  const badge = shown.find(hasClass("page-status-badge"))
  assert.deepEqual([data.status, data["status-meaning"], data.updated], [
    badge && content(badge), details && content(details.childNodes.at(-1)),
    attribute(shown.find(({ tagName }) => tagName === "time") ?? {}, "datetime"),
  ], file)
}
checkLinks("/llms.txt", markdown.parse(read("llms.txt")))

const catalogPath = "/knowledge/bibliography/"
const catalog = copies.get(catalogPath + "index.md")
const works = JSON.parse(readFileSync("docs/src/bibliography.json", "utf8"))
const catalogIds = nodes(catalog.html).map(node => attribute(node, "id")).filter(id => id?.startsWith("ref-"))
assert.deepEqual(catalogIds.toSorted(), works.map(({ id }) => "ref-" + id).toSorted())
assert.deepEqual([...catalog.anchors].filter(id => id.startsWith("ref-")), catalogIds)
for (const [name, key, label] of [
  ["abstract-syntax", "rfc6901", "Bryan et al., 2013, sec. 6"],
  ["control-flow", "workflow-patterns", "Russell et al., 2006, pattern 4"],
]) {
  const file = `knowledge/engineering/architecture/workflow-engine/${name}`
  const copy = page(file)
  const html = nodes(copies.get("/" + file + "/index.md").html)
  if (name === "control-flow") {
    assert.ok(nodes(html.find(hasClass("sidebar-content"))).some(node => node.tagName === "a" && attribute(node, "href") === catalogPath), file)
  }
  const id = "ref-" + key
  const reference = html.find(node => attribute(node, "id") === id)
  const link = html.find(node => attribute(node, "href") === "#" + id)
  const footnote = html.find(node => attribute(node, "data-footnotes") !== undefined)
  assert.equal(content(link), label, file)
  assert.ok(html.indexOf(reference) < html.indexOf(footnote), file)
  const source = works.find(({ id }) => id === key).URL
  assert.ok(nodes(reference).some(node => attribute(node, "href") === source), file)
  assert.ok(copy.includes(`[${label}](#${id})`), file)
  assert.ok(copy.indexOf(`<a id="${id}"></a>`) < copy.indexOf("\n[^", copy.indexOf("\n## References")), file)
}

const citations = "Café 🪶 **notes** [@workflow-patterns, pattern 4] and @rfc6901.[^note] [@rfc6901]\n\n[^note]: A detail."
const citationRenderer = await satteri({ mdastPlugins: [satteriCitations] }).createRenderer({ syntaxHighlight: false }, {})
for (const local of [true, false]) {
  const frontmatter = { bibliography: local }
  const { code: html } = await citationRenderer.render(citations, { frontmatter })
  assert.ok(html.includes("Café 🪶 <strong>notes</strong>"))
  assert.ok(html.includes(`href="${local ? "" : catalogPath}#ref-workflow-patterns">Russell et al., 2006, pattern 4</a>`))
  assert.ok(html.includes(`href="${local ? "" : catalogPath}#ref-rfc6901">Bryan et al. (2013)</a>`))
  assert.equal((html.match(/id="ref-rfc6901"/g) ?? []).length, Number(local))
  if (local) assert.ok(html.indexOf('id="ref-rfc6901"') < html.indexOf('id="ref-workflow-patterns"'))
  for (const isMdx of [true, false]) {
    const result = convert(citations, {
      title: "Fixture", description: "Citation rendering", isMdx,
      resolve: url => address(url, "/fixture/"),
      transform: tree => bibliography(tree, { source: citations, frontmatter, file: "fixture" }),
    })
    assert.ok(result.includes(`[Bryan et al. (2013)](${local ? "" : catalogPath + "index.md"}#ref-rfc6901)`))
    assert.equal((result.match(/<a id="ref-rfc6901"><\/a>/g) ?? []).length, Number(local))
    assert.equal(result.includes("\n## References\n"), local)
  }
}
for (const source of ["[@unknown]", "@unknown"]) {
  await assert.rejects(citationRenderer.render(source, { frontmatter: { bibliography: false } }), /unknown citation @unknown/)
}

for (const [from, list, id] of [
  ["supervisor/control-socket-path", "engineering/constraints", "macos-unix-socket-path"],
  ["supervisor/shutdown-writes", "product/needs", "trust-finished-work"],
]) {
  const { anchors, html } = copies.get(`/knowledge/${list}/index.md`)
  assert.ok(page("knowledge/engineering/requirements/" + from).includes(`](/knowledge/${list}/index.md#${id})`), id)
  assert.match(page("knowledge/" + list), new RegExp(`^<a id="${id}"></a>\\n\\n## `, "m"))
  const main = nodes(html).find(hasClass("sl-markdown-content"))
  for (const { tagName, attrs } of nodes(main)) if (tagName === "h2") assert.ok(anchors.has(attribute({ attrs }, "id")), list)
}

// The copy of a term has the text and links that the page adds around the term's own text, in the same order.
const letters = text => text.replace(/[^\p{L}\p{N}]/gu, "")
for (const [file, copy] of copies) {
  if (!/^\/knowledge\/terms\/.+\/index\.md$/.test(file) || file === "/knowledge/terms/drafts/index.md") continue
  // Only the pages of terms, because reading `html` parses the page.
  const { data, tree, html } = copy
  const blocks = nodes(html).find(node => node.childNodes?.some(hasClass("sl-markdown-content"))).childNodes
    .filter(({ tagName }) => tagName && !["script", "footer"].includes(tagName))
  const own = blocks.findIndex(hasClass("sl-markdown-content"))
  const definition = blocks.flatMap(nodes).find(hasClass("term-definition"))
  if (definition) {
    assert.equal(content(definition), data.description, file)
    definition.childNodes = []
  }
  const [before, after] = [blocks.slice(0, own), blocks.slice(own + 1)].map(part => ({
    text: letters(part.map(content).join("")),
    urls: part.flatMap(nodes).filter(({ tagName }) => tagName === "a").map(node => copyLink(attribute(node, "href"))),
  }))
  const text = letters(toString(tree))
  const urls = nodes(tree).filter(({ type }) => type === "link").map(({ url }) => url)
  assert.ok(text.startsWith(before.text) && text.endsWith(after.text), file)
  assert.deepEqual(urls.slice(0, before.urls.length), before.urls, file)
  assert.deepEqual(urls.slice(urls.length - after.urls.length), after.urls, file)
}
const termDrafts = copies.get("/knowledge/terms/drafts/index.md")
assert.ok(termDrafts, "/knowledge/terms/drafts/index.md")
const draftsContainer = nodes(termDrafts.html).find(hasClass("term-drafts"))
assert.ok(draftsContainer, "term-drafts container")
// Starlight adds a link to each heading and a header to each code frame. The copy has a code block's title on its fence.
const added = node => hasClass("sl-anchor-link")(node) || (node.tagName === "figcaption" && hasClass("header")(node))
for (const node of nodes(draftsContainer)) node.childNodes &&= node.childNodes.filter(child => !added(child))
const draftsHtmlLinks = nodes(draftsContainer).filter(({ tagName }) => tagName === "a").map(node => copyLink(attribute(node, "href")))
const draftsMdLinks = nodes(termDrafts.tree).filter(({ type }) => type === "link").map(({ url }) => url)
assert.deepEqual(draftsMdLinks, draftsHtmlLinks, "/knowledge/terms/drafts/index.md links")
// The copy puts an empty anchor before each heading of a body. It isn't text.
const draftsMdText = toString(termDrafts.tree).replace(/<a id="[^"]+"><\/a>/g, "")
assert.ok(letters(draftsMdText).endsWith(letters(content(draftsContainer))), "/knowledge/terms/drafts/index.md text")
assert.match(page("knowledge/terms/session-attach"), /\n---\n\n- Also called: attach: As a verb\.\n\nafakt plans /)
assert.match(page("knowledge/terms/continuation-policy"), /\n---\n\n- Don't use: carry-over\n\nIts field is /)

const around = html => marked(parse(html))
const plain = { title: "Fixture", description: "A term.", resolve: url => address(url, "/terms/a/") }
assert.equal(convert("Own text.", { ...plain, ...around(`<p data-markdown>Use <a href="/terms/b/">b</a> instead.</p>
<div class="x sl-markdown-content"><p data-markdown>Own text.</p></div>
<section data-markdown><h2>Sources</h2> <ul><li><a href="https://example.org/">Example</a></li></ul></section>
<section data-markdown><h2>Names</h2><dl> <div><dt>Short form</dt><dd><span>AB</span></dd><dd><span>A.B.</span><span>: Old.</span></dd></div> <div><dt><a href="/terms/c/">c</a></dt><dd>Third.</dd></div></dl></section>`) }),
`---
title: Fixture
description: A term.
---

Use [b](/terms/b/index.md) instead.

Own text.

## Sources

- [Example](https://example.org/)

## Names

- Short form:
  - AB
  - A.B.: Old.
- [c](/terms/c/index.md): Third.
`)
assert.throws(() => around("<p data-markdown><em>A</em></p>"), /can't convert <em> in <p>/)
assert.throws(() => around("<dl data-markdown><dt>A</dt></dl>"), /can't convert <dt> in <dl>/)
for (const [url, want] of [
  ["../b/?q=1#c", "/terms/b/index.md?q=1#c"], ["?q=1", "/terms/a/index.md?q=1"], ["/", "/index.md"], ["/_astro/a.svg", "/_astro/a.svg"],
  ["#c", "#c"], ["//example.org/a/", "//example.org/a/"], ["https://example.org/a/", "https://example.org/a/"], ["mailto:a@example.org", "mailto:a@example.org"],
]) assert.equal(address(url, "/terms/a/"), want)

assert.match(page("knowledge/engineering/architecture"), /\]\(\/knowledge\/engineering\/architecture\/02-constraints\/index\.md\)/)
const asset = page("knowledge/engineering/architecture/03-context-and-scope").match(/!\[System context\]\((\/[^)]+)\)/)
assert.ok(asset && existsSync(root + asset[1]))
assert.match(page("knowledge/engineering/architecture/07-deployment-view"), /```d2\n# SPDX-[\s\S]+direction: right[\s\S]+\n```/)
// An inline diagram is markup on the page, with its description, and only the description here.
for (const file of readdirSync(root, { recursive: true }).filter(file => file.endsWith("/index.html"))) {
  for (const [, label] of read(file).matchAll(/<span class="diagram" tabindex="0" role="img" aria-label="([^"]+)"><svg /g)) {
    inlined.push(file)
    assert.ok(read(file.replace(/html$/, "md")).includes("Diagram: " + label.slice(0, 40)), file)
  }
}
assert.ok(inlined.includes("manual/explanation/workloads/index.html"))
assert.throws(() => inline("<svg></svg>", ""), /needs a description/)
assert.throws(() => inline("<svg>\n\n</svg>", "A"), /blank lines/)
assert.match(inline("<!-- x -->\n<svg></svg>", 'A "b" <c>'), /aria-label="A &quot;b&quot; &lt;c>"><svg><\/svg>/)

const button = page("knowledge/design/components/actions/button/code")
assert.match(button, /```tsx[\s\S]*function ButtonPrimary/)
assert.match(button, /\| `primary` +\| `boolean`/)
assert.match(page("knowledge/design/foundations/color"), /\| `color.fg.default` +\| `#\w{6}`/)
const times = page("knowledge/design/content/numbers-dates-and-times")
assert.ok(times.includes("UTC−04:00"))
assert.ok(times.includes("**Do**\n\n1 deployment"))

const options = {
  title: "Fixture", description: "Check every component.", registry, isMdx: true,
  resolve: url => new URL(url, "https://example.org/docs/").href,
  image: () => "/assets/photo.png", diagram: () => "a -> b",
}
assert.throws(() => convert("<Example><Missing /></Example>", options), /Unregistered MDX component: Missing/)

const result = convert(`import primary from "@afakt/ui/Button/ButtonPrimary.example.tsx?raw"
import ButtonPrimary from "@afakt/ui/Button/ButtonPrimary.example.tsx"
import source from "@afakt/ui/Button/Button.tsx?raw"

<Aside type="tip" title="Start here">
  Read this.
</Aside>

:::caution[Warning]
Keep this.
:::

<Tabs>
  <TabItem label="First">
    <Steps>
      1. Install
      2. Run
    </Steps>
  </TabItem>
</Tabs>

<CardGrid>
  <Card title="Guide">
    Read on.
  </Card>
  <LinkCard title="Next" href="next" description="Learn more" />
</CardGrid>

<DoDont rule="Choose">
  <Fragment slot="do"><Button>Save</Button></Fragment>
  <RetryLimitField slot="dont" guided={false} />
</DoDont>

<TermHelp term="Run" definition="One attempt" />

<AlarmBadge level="now" state="open" /> Disk full

<AlarmBadge level="today" state="shelved" /> Key expires

<IconButtonName label="Retry" />

<a href="/home">Home</a>

<img src="./photo.png" alt="Photo" />

![Graph](./graph.d2)

\`\`\`d2
c -> d
\`\`\`

<Example source={primary}>
  <ButtonPrimary />
</Example>

<PropsTable source={source} of="Button" />

<TokenTable prefix="space" />
`, options)

for (const expected of [
  "> **Start here**", "> Read this.", "> Warning", "> Keep this.", "**First**", "1. Install", "2. Run",
  "**Guide**", "Read on.", "[Next](https://example.org/docs/next) — Learn more",
  "**Choose**", "**Do**", "**Save**", "**Don’t**", "guided={false}", "Run — One attempt",
  "Now · Open Disk full", "Today · Shelved Key expires", "Retry", "[Home](https://example.org/home)", "![Photo](https://example.org/assets/photo.png)",
  "```d2\na -> b", "```d2\nc -> d", "function ButtonPrimary", "`primary`", "`space.",
]) assert.ok(result.includes(expected), expected + "\n" + result.slice(0, 900))
assert.doesNotMatch(result, /\?raw|<Example|<Aside|<Card/)

const href = "https://example.org/docs/index.md"
globalThis.document = { querySelector: () => ({ href }) }
globalThis.fetch = async url => {
  assert.equal(url, href)
  return new Response(result)
}
let copied
navigator.clipboard = { writeText: value => { copied = value } }
assert.equal(markdownURL(), href)
await copyMarkdown()
assert.equal(copied, result)
