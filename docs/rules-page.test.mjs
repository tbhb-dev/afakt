// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { readdirSync, readFileSync } from "node:fs"
import { dirname, join } from "node:path"
import { pathToFileURL } from "node:url"
import axe from "axe-core"
import { preview } from "vite"
import { parse } from "yaml"

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import("playwright")
const server = await preview({ build: { outDir: "dist" }, preview: { port: 0, host: "127.0.0.1" } })
const browser = await chromium.launch()
try {
  const topicsOf = area => readdirSync(`src/rules/${area}`, { recursive: true }).filter(file => file.endsWith(".yaml"))
    .map(file => ({ file, data: parse(readFileSync(join("src/rules", area, file), "utf8")) }))
    .map(({ file, data }) => ({ file, title: data.title, status: data["x-afakt-rules-status"], rules: data["x-afakt-rules"] ?? {} }))
  const idsOf = topics => topics.flatMap(({ rules }) => Object.keys(rules)).sort()
  // Each section of a list is a topic, and nothing else has a section.
  const titles = topics => topics.map(({ title }) => title).sort()
  const allFiles = topicsOf("engineering")
  const retiredFiles = allFiles.filter(({ status }) => status === "retired")
  assert.ok(retiredFiles.some(({ file }) => file === "required-files.yaml"))
  const files = allFiles.filter(({ status }) => status !== "retired")
  const total = idsOf(files).length
  const page = await browser.newPage({ viewport: { width: 375, height: 812 } })
  const errors = []
  page.on("pageerror", error => errors.push(error.message))
  const route = "knowledge/engineering/rules/"
  const list = new URL(route, server.resolvedUrls.local[0]).href
  const search = page.getByRole("search", { name: "Filter rules" })
  const topic = search.getByLabel("Topic")
  const level = search.getByLabel("Level")
  const verified = search.getByLabel("Verified by")
  const rows = page.locator("[data-rule]:visible")
  const ids = () => rows.evaluateAll(nodes => nodes.map(node => node.dataset.rule))
  const shell = (...numbers) => numbers.map(n => `shell-${String(n).padStart(3, "0")}`)
  const headings = async () => (await page.locator("[data-rule-catalog] h2").allTextContents()).sort()
  const fits = () => page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)
  const accessible = async () => {
    await page.evaluate(axe.source)
    const { violations } = await page.evaluate(() => axe.run())
    assert.deepEqual(violations.map(({ id, nodes }) => [id, nodes[0].html]), [])
  }

  await page.goto(list)
  const note = (await page.locator(".page-attributes dd").last().textContent()).trim()
  assert.equal(note, `${total} rules in ${files.length} topics`)
  assert.deepEqual(await headings(), titles(files))
  assert.deepEqual((await topic.locator("option").allTextContents()).slice(1).sort(), titles(files))
  assert.equal(await search.getByRole("status").textContent(), `${total} rules in this list`)
  assert.deepEqual((await ids()).sort(), idsOf(files))
  assert.ok(await fits())
  await accessible()
  await topic.selectOption({ label: "Shell" })
  for (const [label, want] of [
    ["Review only", shell(1, 2, 5, 6, 7, 8, 9, 10)],
    ["Program", shell(3, 4)],
    ["Review", shell(1, 2, 5, 6, 7, 8, 9, 10)],
    ["Any", shell(1, 2, 3, 4, 5, 6, 7, 8, 9, 10)],
  ]) {
    await verified.selectOption({ label })
    assert.deepEqual(await ids(), want)
    assert.equal(await search.getByRole("status").textContent(), `${want.length} of the ${total} rules in this list`)
  }
  await topic.selectOption({ label: "Standards" })
  assert.deepEqual(await ids(), [2, 3, 4, 5, 6, 7, 8, 9].map(n => `standards-00${n}`))
  await topic.selectOption({ label: "Shell" })
  await level.selectOption("must")
  assert.deepEqual(await ids(), shell(2, 3, 4, 5, 6, 7, 9))
  await level.selectOption("should")
  assert.deepEqual(await ids(), shell(1, 8, 10))
  await verified.selectOption({ label: "Program" })
  assert.equal(await rows.count(), 0)
  assert.equal(await search.getByRole("status").textContent(), `None of the ${total} rules in this list match`)
  await search.getByRole("button", { name: "Clear filters" }).click()
  assert.equal(await rows.count(), total)

  await page.goto(`${list}?level=must&verification=unknown`)
  assert.equal(await level.inputValue(), "must")
  assert.equal(await verified.inputValue(), "")
  await topic.selectOption({ label: "Shell" })
  await page.reload()
  await search.waitFor()
  assert.equal(await topic.inputValue(), "shell")
  assert.deepEqual(await ids(), shell(2, 3, 4, 5, 6, 7, 9))
  assert.equal(await page.locator('[data-rule="shell-005"] a').count(), 1)
  await rows.getByRole("link", { name: "shell-005" }).click()
  await page.waitForURL(`${list}shell/#shell-005`)
  assert.ok(await page.getByRole("heading", { name: "shell-005", exact: true }).isVisible())
  assert.ok(await fits())
  await accessible()
  await page.goBack()
  await search.waitFor()
  assert.deepEqual(await ids(), shell(2, 3, 4, 5, 6, 7, 9))
  // Same-document history changes also restore controls.
  await page.evaluate(() => history.pushState(null, "", "?topic=shell&level=should"))
  await page.evaluate(() => history.pushState(null, "", "?level=must"))
  await page.goBack()
  assert.deepEqual(await ids(), shell(1, 8, 10))

  // A topic below another one has its own rules, page, and copy.
  await page.goto(list)
  await search.waitFor()
  for (const [label, file] of [["Go", "go.yaml"], ["Go testing", "go/testing.yaml"]]) {
    await topic.selectOption({ label })
    assert.deepEqual(await ids(), idsOf(files.filter(topic => topic.file === file)))
  }
  await rows.getByRole("link", { name: "go-testing-025", exact: true }).click()
  await page.waitForURL(`${list}go/testing/#go-testing-025`)
  assert.ok(await page.getByRole("heading", { name: "go-testing-025", exact: true }).isVisible())
  await page.getByRole("main").getByRole("link", { name: "How to test Go code" }).click()
  await page.waitForURL("**/knowledge/engineering/guides/go-testing/")
  await page.goto(`${list}go/#go-013`)
  assert.ok(await page.getByRole("heading", { name: "go-013", exact: true }).isVisible())

  // If one topic names another in `see-also`, the page and the copy of each link the other once, by title.
  const records = new Map(readdirSync("src/rules", { recursive: true }).filter(file => file.endsWith(".yaml"))
    .map(file => [file, parse(readFileSync(join("src/rules", file), "utf8"))]))
  const seeAlso = new Map([...records.keys()].map(file => [file, new Set()]))
  const addressOf = file => `/knowledge/${file.replace("/", "/rules/").replace(/\.yaml$/, "/")}`
  for (const [file, { "x-afakt-relations": relations }] of records) {
    for (const link of relations?.["see-also"] ?? []) {
      const other = join(dirname(file), link)
      if (!records.has(other)) continue
      seeAlso.get(file).add(other)
      seeAlso.get(other).add(file)
    }
  }
  assert.ok([...seeAlso.values()].some(others => others.size))
  const plain = await browser.newPage({ javaScriptEnabled: false })
  for (const [file, others] of seeAlso) {
    const want = [...others].map(other => [records.get(other).title, addressOf(other)]).sort(([a], [b]) => a.localeCompare(b))
    const isTopic = ([, href]) => /^\/knowledge\/\w+\/rules\//.test(href)
    await plain.goto(new URL(addressOf(file), server.resolvedUrls.local[0]).href)
    const items = await plain.locator("section", { has: plain.locator("h2#related") }).getByRole("listitem")
      .evaluateAll(nodes => nodes.map(node => [node.textContent.trim(), node.querySelector("a").getAttribute("href")]))
    assert.deepEqual(items.filter(isTopic), want.map(([title, href]) => [`See also ${title}`, href]), `${file}: page`)
    assert.equal(await plain.locator('starlight-toc a[href="#related"]').count(), items.length ? 1 : 0, `${file}: table of contents`)
    const text = readFileSync(`dist${addressOf(file)}index.md`, "utf8").split("\n## Related\n")[1] ?? ""
    const copied = [...text.matchAll(/^- (.+) \[(.+)\]\((.+)\)$/gm)].map(([, words, title, href]) => [`${words} ${title}`, href])
    assert.deepEqual(copied.filter(isTopic), want.map(([title, href]) => [`See also ${title}`, `${href}index.md`]), `${file}: copy`)
  }

  // A retired topic stays reachable at its address and copy without obligations, levels, or verification text.
  for (const retired of retiredFiles) {
    const slug = retired.file.replace(/\.yaml$/, "")
    await page.goto(`${list}${slug}/`)
    assert.equal((await page.locator(".page-attributes .page-status-badge").textContent()).trim(), "Retired", `${slug}: status`)
    assert.deepEqual(await page.locator(".rule-topic h2").evaluateAll(nodes =>
      nodes.map(node => node.id).filter(id => !["scope", "exceptions", "related"].includes(id))), [], `${slug}: rule headings`)
    assert.equal(await page.locator(".rule-topic .page-status-badge").count(), 0, `${slug}: level badges`)
    assert.doesNotMatch(await page.locator(".rule-topic").textContent(), /Verified by/, `${slug}: verification`)
    assert.ok(await fits(), `${slug}: fits`)
    await accessible()
  }

  // Design has a list of its own, with only its rules.
  const design = new URL("knowledge/design/rules/", server.resolvedUrls.local[0]).href
  const designTopics = topicsOf("design").filter(({ status }) => status !== "retired")
  await page.goto(design)
  await search.waitFor()
  assert.deepEqual((await ids()).sort(), idsOf(designTopics))
  assert.deepEqual(await headings(), titles(designTopics))
  assert.ok(await fits())
  await accessible()
  // The keyboard alone filters the list and opens a rule.
  await topic.focus()
  await page.keyboard.press("h")
  const human = designTopics.find(({ file }) => file === "ux-cli-human.yaml").rules
  assert.deepEqual(await ids(), Object.keys(human).sort())
  await verified.selectOption({ label: "Program" })
  assert.deepEqual(await ids(), Object.keys(human).filter(id => human[id].verification.some(({ method }) => method === "test")).sort())
  await rows.getByRole("link", { name: "ux-cli-human-029", exact: true }).press("Enter")
  await page.waitForURL(`${design}ux-cli-human/#ux-cli-human-029`)
  assert.ok(await page.getByRole("heading", { name: "ux-cli-human-029", exact: true }).isVisible())
  assert.ok(await fits())
  await accessible()

  // Both lists link to the drafts, which the sidebar has below Rules. This build has no list of changes.
  for (const catalog of [list, design]) {
    await page.goto(catalog)
    await page.getByRole("main").getByRole("link", { name: "Rule drafts" }).click()
    await page.waitForURL(`${list}drafts/`)
  }
  assert.match(await page.getByRole("main").textContent(), /doesn't know which rules changed/)
  assert.doesNotMatch(await page.getByRole("main").textContent(), /No rule has changed/)
  const links = await page.locator("nav a").evaluateAll(nodes => nodes.map(node => node.getAttribute("href")))
  assert.equal(links[links.indexOf(`/${route}`) + 1], `/${route}drafts/`)
  await accessible()

  const noScript = await browser.newPage({ javaScriptEnabled: false })
  await noScript.goto(`${list}?topic=shell&level=should&verification=program`)
  assert.equal(await noScript.locator("[data-rule]:visible").count(), total)
  assert.ok(await noScript.locator("search[aria-label='Filter rules']").isHidden())

  const source = `/${route}`
  const copy = (path, list = route) => readFileSync(`dist/${list}${path}index.md`, "utf8")
  assert.ok(copy("").includes(`---\n\n${note}\n\n`))
  const copied = text => [...text.matchAll(/^## (?:\[(.+)\]\(.+\)|(.+))$/gm)].map(match => match[1] ?? match[2]).sort()
  assert.deepEqual(copied(copy("")), titles(files))
  assert.ok(copy("").includes(`- [shell-005](${source}shell/index.md#shell-005) (must) Remove scratch files on exit.`))
  assert.ok(copy("").includes(`- [shell-009](${source}shell/index.md#shell-009) (must) Explain each \`shellcheck disable\` comment.`))
  assert.match(copy("shell/"), /^## shell-005$/m)
  assert.match(copy("shell/"), /^## shell-009$/m)
  assert.match(copy("go/"), /^## go-013$/m)
  assert.match(copy("go/testing/"), /^## go-testing-025$/m)
  assert.doesNotMatch(copy("go/"), /^## go-testing-/m)
  for (const retired of retiredFiles) {
    const slug = retired.file.replace(/\.yaml$/, "")
    const retiredCopy = copy(`${slug}/`)
    assert.match(retiredCopy, /^\*\*Status:\*\* retired$/m, `${slug}: copy status`)
    assert.match(retiredCopy, /^## Scope$/m, `${slug}: copy scope`)
    assert.doesNotMatch(retiredCopy, /^## (?!Scope$|Exceptions$|Related$).+/m, `${slug}: copy rule headings`)
    assert.doesNotMatch(retiredCopy, /\*\*(?:must|should)\*\*|\*\*Verified by\*\*/, `${slug}: copy obligations`)
    assert.ok(!copy("").includes(`(${source}${slug}/index.md)`), `${slug}: omitted from list copy`)
  }
  for (const text of [copy(""), copy("shell/")]) {
    assert.match(text, /Program `\/\/:shellcheck_test` — The `shellcheck` run/)
  }
  // The other half of the old shell-005, which temporary-files-001 has now.
  assert.ok(!copy("shell/").includes("mktemp_test"))
  const designCopy = copy("", "knowledge/design/rules/")
  assert.deepEqual(copied(designCopy), titles(designTopics))
  assert.deepEqual([...designCopy.matchAll(/^- \[([\w-]+)\]\(\/knowledge\/design\/rules\//gm)].map(match => match[1]).sort(), idsOf(designTopics))
  assert.doesNotMatch(copy(""), /^- \[ux-cli-/m)
  assert.match(copy("ux-cli-agent/", "knowledge/design/rules/"), /^## ux-cli-agent-015$/m)
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
  await server.close()
}
