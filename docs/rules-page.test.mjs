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
  const search = page.getByRole("searchbox", { name: "Search rules" })
  const result = page.locator(".catalog [role=status]")
  const clear = page.getByRole("button", { name: "Clear", exact: true })
  const box = (name, value) => page.locator(`.catalog input[name="${name}"][value="${value}"]`)
  const rows = page.locator(".catalog li:visible")
  const ids = () => rows.evaluateAll(nodes => nodes.map(node => JSON.parse(node.dataset.names)[0]))
  const shell = (...numbers) => numbers.map(n => `shell-${String(n).padStart(3, "0")}`)
  const headings = async () => (await page.locator(".catalog section[data-path] h2 a").allTextContents()).sort()
  const fits = () => page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)
  const accessible = async () => {
    await page.evaluate(axe.source)
    const { violations } = await page.evaluate(() => axe.run())
    assert.deepEqual(violations.map(({ id, nodes }) => [id, nodes[0].html]), [])
  }
  // A search shows the best matches, and this is the first one.
  const first = async id => {
    await search.fill(id)
    await page.waitForFunction(id => JSON.parse(document.querySelector(".catalog .best:not([hidden]) li")?.dataset.names ?? "[]")[0] === id, id)
  }
  // Each row says what its topic's file says: the sentence with its code, then the labels, and the status of a topic that isn't approved.
  const rowsSay = async (area, topics) => {
    const want = topics.flatMap(({ file, status, rules }) => Object.entries(rules).map(([id, { level, rule, verification }]) => {
      const methods = new Set(verification.map(({ method }) => method))
      const [program, review] = [methods.has("test"), methods.has("inspection")]
      const sentence = rule.replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
      return [id, {
        href: `/knowledge/${area}/rules/${file.replace(/\.yaml$/, "")}/#${id}`,
        sentence: sentence.replaceAll("`", "").trim(),
        code: [...sentence.matchAll(/`([^`]+)`/g)].map(match => match[1]),
        facts: [id, level === "must" ? "Must" : "Should", `Checked by ${program ? review ? "a program and review" : "a program" : "review"}`],
        badges: status === "approved" ? [] : [status === "draft" ? "Draft" : "In progress"],
      }]
    }))
    const shown = await page.locator(".catalog li").evaluateAll(nodes => nodes.map(node => [JSON.parse(node.dataset.names)[0], {
      href: node.querySelector("a").getAttribute("href"),
      sentence: node.querySelector("a").textContent.trim(),
      code: [...node.querySelectorAll("a code")].map(code => code.textContent),
      facts: [...node.querySelectorAll(".muted > :not([data-best])")].map(fact => fact.textContent),
      badges: [...node.querySelectorAll(".page-status-badge")].map(badge => badge.textContent.trim()),
    }]))
    assert.deepEqual(Object.fromEntries(shown), Object.fromEntries(want))
    assert.equal(shown.length, want.length)
  }

  await page.goto(list)
  const note = (await page.locator(".page-attributes dd").last().textContent()).trim()
  assert.equal(note, `${total} rules in ${files.length} topics`)
  assert.deepEqual(await headings(), titles(files))
  assert.equal(await result.textContent(), `All ${total} rules`)
  assert.deepEqual((await ids()).sort(), idsOf(files))
  assert.ok(files.some(({ status }) => status !== "approved"))
  await rowsSay("engineering", files)
  assert.ok(await fits())
  await accessible()
  // On this narrow screen, the filters start closed.
  assert.equal(await page.locator(".catalog fieldset:visible").count(), 0)
  await page.locator(".catalog summary").press("Enter")
  assert.deepEqual(await page.locator(".catalog legend").allTextContents(), ["Topic", "Level", "Checked by"])
  const options = name => page.locator(`.catalog fieldset[name="${name}"] label`)
    .evaluateAll(labels => labels.map(label => [label.querySelector("input").value, label.textContent.replace(/\d+$/, "").trim()]))
  assert.deepEqual(await options("level"), [["must", "Must"], ["should", "Should"]])
  assert.deepEqual(await options("verification"), [["program", "Program"], ["review", "Review"], ["review-only", "Review only"]])
  assert.deepEqual((await options("topic")).map(([, title]) => title).sort(), titles(files))
  assert.ok(await fits())
  await accessible()

  // A link filters the list. "Review only" leaves out the rules that a program checks too.
  await page.goto(`${list}?topic=shell`)
  assert.ok(await box("topic", "shell").isChecked())
  assert.deepEqual(await ids(), shell(1, 2, 3, 4, 5, 6, 7, 8, 9, 10))
  assert.equal(await result.textContent(), `10 of ${total} rules`)
  assert.deepEqual(await page.locator(".catalog h2:visible").allTextContents(), ["Shell 10"])
  await page.locator(".catalog summary").press("Enter")
  for (const [value, want] of [
    ["review-only", shell(1, 2, 5, 6, 7, 8, 9, 10)],
    ["program", shell(3, 4)],
    ["review", shell(1, 2, 5, 6, 7, 8, 9, 10)],
  ]) {
    await box("verification", value).check()
    assert.deepEqual(await ids(), want, value)
    assert.equal(await result.textContent(), `${want.length} of ${total} rules`)
    await box("verification", value).uncheck()
  }
  await box("level", "must").check()
  assert.deepEqual(await ids(), shell(2, 3, 4, 5, 6, 7, 9))
  await box("level", "must").uncheck()
  await box("level", "should").check()
  assert.deepEqual(await ids(), shell(1, 8, 10))
  await box("verification", "program").check()
  assert.equal(await rows.count(), 0)
  assert.equal(await result.textContent(), "No rules match")
  await clear.click()
  assert.equal(await rows.count(), total)
  assert.equal(page.url(), list)

  const program = idsOf(files).filter(id => files.some(({ rules }) => rules[id]?.verification.some(({ method }) => method === "test")))
  await page.goto(`${list}?verification=review-only`)
  assert.deepEqual((await ids()).sort(), idsOf(files).filter(id => !program.includes(id)))
  await page.goto(`${list}?level=must&verification=unknown`)
  await page.waitForURL(`${list}?level=must`)
  assert.ok(await box("level", "must").isChecked())

  // A rule's ID finds it first, also when other rows have its words.
  await page.goto(list)
  for (const id of ["bazel-001", "go-001", "shell-005"]) await first(id)
  assert.equal(page.url(), list)
  assert.ok(await rows.count() >= 1)
  assert.ok(await fits())
  await accessible()

  await page.goto(`${list}?topic=shell&level=must`)
  await page.reload()
  assert.deepEqual(await ids(), shell(2, 3, 4, 5, 6, 7, 9))
  await rows.locator(`a[href="/${route}shell/#shell-005"]`).click()
  await page.waitForURL(`${list}shell/#shell-005`)
  assert.ok(await page.getByRole("heading", { name: "shell-005", exact: true }).isVisible())
  assert.ok(await fits())
  await accessible()
  await page.goBack()
  await result.filter({ hasText: " of " }).waitFor()
  assert.deepEqual(await ids(), shell(2, 3, 4, 5, 6, 7, 9))

  // A topic below another one has its own rules, page, and copy. Its heading leaves them out of the upper one's number.
  for (const [value, title, file] of [["go", "Go", "go.yaml"], ["go/testing", "Go testing", "go/testing.yaml"]]) {
    await page.goto(`${list}?${new URLSearchParams({ topic: value })}`)
    const want = idsOf(files.filter(topic => topic.file === file))
    assert.deepEqual(await ids(), want)
    assert.deepEqual(await page.locator(".catalog h2:visible").allTextContents(), [`${title} ${want.length}`])
  }
  await rows.locator(`a[href="/${route}go/testing/#go-testing-025"]`).click()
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
  assert.equal(await result.textContent(), `All ${idsOf(designTopics).length} rules`)
  await rowsSay("design", designTopics)
  assert.ok(await fits())
  await accessible()
  await first("ux-cli-human-029")
  await clear.click()
  // The keyboard alone filters the list and opens a rule.
  await page.locator(".catalog summary").press("Enter")
  await box("topic", "ux-cli-human").press("Space")
  const human = designTopics.find(({ file }) => file === "ux-cli-human.yaml").rules
  assert.deepEqual(await ids(), Object.keys(human).sort())
  await box("verification", "program").press("Space")
  assert.deepEqual(await ids(), Object.keys(human).filter(id => human[id].verification.some(({ method }) => method === "test")).sort())
  await rows.locator('a[href$="#ux-cli-human-029"]').press("Enter")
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
  assert.equal(await noScript.locator(".catalog li:visible").count(), total)
  assert.equal(await noScript.locator(".catalog [role=status]").textContent(), `All ${total} rules`)
  assert.equal(await noScript.locator(".catalog :is(search, button, .best, [data-best]):visible").count(), 0)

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
