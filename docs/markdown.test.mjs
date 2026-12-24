// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { existsSync, readFileSync, readdirSync } from "node:fs"
import { convert } from "@afakt/starlight-as-markdown"
import { copyMarkdown, markdownURL } from "@afakt/starlight-as-markdown/client"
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
  if (!file.endsWith("/index.html")) continue
  const md = file.replace(/html$/, "md")
  assert.ok(read(file).includes('rel="alternate" type="text/markdown" href="/' + md + '"'), file)
  assert.match(read(md), /^---\ntitle: [\s\S]+?\ndescription: [\s\S]+?\n---\n/, md)
  assert.doesNotMatch(read(md), /^import .*\.astro"|^import .*\?raw"/m, md)
}

assert.match(page("knowledge/engineering/architecture"), /https:\/\/[^/]+\/knowledge\/engineering\/architecture\/02-constraints\//)
const asset = page("knowledge/engineering/architecture/03-context-and-scope").match(/!\[System context\]\((https:\/\/[^)]+)\)/)
assert.ok(asset && existsSync(root + new URL(asset[1]).pathname))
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
