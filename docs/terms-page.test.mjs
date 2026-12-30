// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { globSync, readFileSync } from "node:fs"
import { join, resolve } from "node:path"
import { pathToFileURL } from "node:url"
import { experimental_AstroContainer as AstroContainer } from "astro/container"
import { getViteConfig } from "astro/config"
import axe from "axe-core"
import { createServer, preview } from "vite"
import { read } from "./terms.mjs"

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import("playwright")
const server = await preview({ build: { outDir: "dist" }, preview: { port: 0, host: "127.0.0.1" } })
const base = new URL("knowledge/terms/", server.resolvedUrls.local[0]).href
const browser = await chromium.launch()
try {
  // The list in the order of the alphabet, as the files give it. A short form or a former name only leads to its term.
  const compareTitles = (a, b) => a.localeCompare(b, "en", { sensitivity: "base", numeric: true })
  const files = globSync("src/content/docs/knowledge/terms/*.md")
    .map(file => ({ file, ...read(file.replaceAll("\\", "/"), readFileSync(file, "utf8")) }))
    .sort((a, b) => compareTitles(a.data.title, b.data.title))
  const titles = files.map(({ data }) => data.title)
  const count = files.filter(({ data }) => data.type === "Term").length
  const pointers = files.filter(({ data }) => data.type === "Term Alias").map(({ data }) => data.title)
  assert.ok(pointers.includes("ACP"))
  const shownTitles = page => page.locator(".catalog li:visible .line a").allTextContents()

  const plain = await browser.newPage({ javaScriptEnabled: false })
  await plain.goto(base)
  const plainList = plain.locator(".catalog")
  assert.equal(await plain.getByRole("searchbox", { name: "Search terms" }).isVisible(), false)
  assert.equal(await plainList.getByRole("status").textContent(), `All ${count} terms`)
  assert.deepEqual(await shownTitles(plain), titles)
  await plainList.getByRole("link", { name: "writer lease", exact: true }).click()
  assert.equal(await plain.locator("h1").textContent(), "writer lease")
  await plain.goBack()
  assert.ok(await plainList.getByRole("link", { name: "writer lease", exact: true }).isVisible())
  console.log("Without JavaScript: alphabetical list, count and writer lease link work.")
  await plain.close()

  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } })
  const errors = []
  page.on("pageerror", error => errors.push(error.message))
  await page.goto(base)
  const field = page.getByRole("searchbox", { name: "Search terms" })
  const status = page.locator(".catalog").getByRole("status")
  const clear = page.getByRole("button", { name: "Clear", exact: true })
  const names = () => page.locator(".catalog .best li:visible .line a").allTextContents()
  const area = name => page.getByRole("group", { name: "Area" }).getByRole("checkbox", { name })
  const sessions = async () => {
    const more = page.getByRole("group", { name: "Area" }).getByRole("button", { name: /^Show \d+ more$/ })
    if (await more.isVisible()) await more.click()
    await area("Sessions").check()
  }
  const whole = async () => {
    await status.filter({ hasText: `All ${count} terms` }).waitFor()
    assert.deepEqual(await shownTitles(page), titles, "Every row is at its place")
    const letters = await page.locator(".catalog h2:visible").allTextContents()
    const terms = letter => files.filter(({ data }) => data.type === "Term" && data.title[0].toUpperCase() === letter).length
    assert.deepEqual(letters, [...new Set(titles.map(title => title[0].toUpperCase()))].map(letter => `${letter} ${terms(letter)}`))
  }
  // After the load, each “See …” row has its place, and no number counts it.
  await whole()
  const acp = page.locator(".catalog li").filter({ has: page.getByRole("link", { name: "ACP", exact: true }) })
  assert.match(await acp.textContent(), /See Agent Client Protocol/)
  const color = link => link.evaluate(node => getComputedStyle(node).color)
  assert.equal(await color(acp.locator(".short a")), await color(acp.locator(".line a")), "The link of a short text has the color of a row's link")

  await field.fill("lease")
  await status.filter({ hasText: /^\d+ of \d+ terms$/ }).waitFor()
  await sessions()
  assert.deepEqual(await names(), ["owner lease", "writer lease"])
  assert.equal(new URL(page.url()).search, "?area=sessions", "The search stays out of the address")
  await page.locator(".catalog .best").getByRole("link", { name: "writer lease" }).click()
  await page.waitForURL(base + "writer-lease/")
  assert.ok(await page.getByRole("heading", { name: "Not the same as" }).isVisible())
  await page.goBack()
  await status.filter({ hasText: `2 of ${count} terms` }).waitFor()
  assert.equal(await field.inputValue(), "lease")
  assert.equal(await area("Sessions").isChecked(), true)
  console.log("Lease search + Sessions: owner lease, writer lease; Back restores both.")

  await clear.click()
  await whole()
  assert.ok(await field.evaluate(node => node === document.activeElement))
  await field.fill("ACP")
  await status.filter({ hasText: /^\d+ of \d+ terms$/ }).waitFor()
  assert.equal((await names())[0], "Agent Client Protocol", "an exact alias ranks first")
  assert.deepEqual((await names()).filter(name => pointers.includes(name)), [], "A search finds no “See …” row")
  await field.fill("guest image")
  await page.locator(".catalog .best .line a").first().filter({ hasText: "VM image" }).waitFor()
  await field.fill("zzz")
  await status.filter({ hasText: "No terms match" }).waitFor()
  await field.fill("")
  await whole()

  // A link from before still works.
  await page.goto(base + "?q=lease&area=sessions")
  await status.filter({ hasText: `2 of ${count} terms` }).waitFor()
  assert.deepEqual(await names(), ["owner lease", "writer lease"])
  assert.equal(new URL(page.url()).search, "?area=sessions")
  await page.goto(base + "?area=sessions&area=agents")
  const tagged = files.filter(({ data }) => data.tags?.some(tag => tag === "sessions" || tag === "agents")).map(({ data }) => data.title)
  await status.filter({ hasText: `${tagged.length} of ${count} terms` }).waitFor()
  assert.deepEqual(await shownTitles(page), tagged)

  for (const path of ["", "acp/", "link-generation/", "vm-image/", "container-image/"]) {
    await page.goto(base + path)
    await page.evaluate(axe.source)
    assert.deepEqual((await page.evaluate(() => axe.run())).violations.map(({ id, nodes }) => [id, nodes[0].html]), [], path)
  }
  assert.ok(await page.getByRole("heading", { name: "Not the same as" }).isVisible())
  const sidebar = page.locator(".sidebar-content")
  assert.deepEqual(await sidebar.locator("[aria-current=page]").allTextContents().then(all => all.map(text => text.trim())), ["container image"])
  const termNav = await sidebar.locator("a").evaluateAll(nodes => nodes.map(node => node.getAttribute("href")))
  assert.deepEqual(termNav.slice(termNav.indexOf("/knowledge/terms/"), termNav.indexOf("/knowledge/terms/") + 2), ["/knowledge/terms/", "/knowledge/terms/drafts/"])
  await page.goto(new URL("knowledge/engineering/architecture/", server.resolvedUrls.local[0]).href)
  assert.equal(await sidebar.getByText("Agent Client Protocol").count(), 0)
  assert.equal(await sidebar.locator('a[href="/knowledge/terms/"]').count(), 1)
  const otherNav = await sidebar.locator("a").evaluateAll(nodes => nodes.map(node => node.getAttribute("href")))
  assert.equal(otherNav[otherNav.indexOf("/knowledge/terms/") + 1], "/knowledge/terms/drafts/")

  // Draft terms page: exact terms from disk in title order, full text, matching links, unique IDs, sidebar, accessibility.
  const norm = text => text.replaceAll("’", "'").replaceAll("‘", "'").replaceAll("“", '"').replaceAll("”", '"').replace(/\s+/g, " ").trim()
  const draftFiles = files.filter(({ data }) => data["x-afakt-term-status"] === "draft")
  await page.goto(base)
  await page.getByRole("main").getByRole("link", { name: "Term drafts" }).click()
  await page.waitForURL(base + "drafts/")
  const draftsNav = await sidebar.locator("a").evaluateAll(nodes => nodes.map(node => node.getAttribute("href")))
  assert.deepEqual(draftsNav.slice(draftsNav.indexOf("/knowledge/terms/"), draftsNav.indexOf("/knowledge/terms/") + 2), ["/knowledge/terms/", "/knowledge/terms/drafts/"])
  assert.deepEqual(await sidebar.locator("[aria-current=page]").allTextContents().then(all => all.map(text => text.trim())), ["Term drafts"])
  assert.equal(norm(await page.locator(".page-attributes dd").last().textContent()), `${draftFiles.length} ${draftFiles.length === 1 ? "draft term" : "draft terms"}`)
  const shownSlugs = await page.locator("[data-term-draft]").evaluateAll(nodes => nodes.map(node => node.dataset.termDraft))
  assert.deepEqual(shownSlugs, draftFiles.map(({ file }) => file.split("/").at(-1).replace(/\.md$/, "")))
  assert.equal(await page.locator(".term-drafts [data-pagefind-meta]").count(), 0)
  const dupIds = await page.evaluate(() => {
    const seen = new Set(), dupes = []
    for (const { id } of document.querySelectorAll("[id]")) {
      if (seen.has(id)) dupes.push(id)
      seen.add(id)
    }
    return dupes
  })
  assert.deepEqual(dupIds, [], "duplicate IDs on /knowledge/terms/drafts/")
  await page.evaluate(axe.source)
  assert.deepEqual((await page.evaluate(() => axe.run())).violations.map(({ id, nodes }) => [id, nodes[0].html]), [], "drafts/")
  const draftsMd = readFileSync("dist/knowledge/terms/drafts/index.md", "utf8")
  if (draftFiles.length === 0) {
    assert.equal(norm(await page.locator(".term-drafts").textContent()), "Every term is approved.")
    assert.match(draftsMd, /\n---\n\nEvery term is approved\.\n$/)
  }
  // The author's text and links in a body, without the link that Starlight adds to each heading.
  const authored = body => body.evaluate(node => {
    const copy = node.cloneNode(true)
    for (const added of copy.querySelectorAll(".sl-anchor-link")) added.remove()
    return { text: copy.textContent.replace(/\s+/g, " ").trim(), links: [...copy.querySelectorAll("a")].map(link => link.getAttribute("href")) }
  })
  for (const { file, data } of draftFiles) {
    const slug = file.split("/").at(-1).replace(/\.md$/, "")
    const article = page.locator(`[data-term-draft="${slug}"]`)
    assert.equal(await article.locator("> h2 a").getAttribute("href"), `/knowledge/terms/${slug}/`)
    assert.ok(norm(await article.locator(".term-definition").textContent()).includes(norm(data.description)), slug)
    const draft = await authored(article.locator(".term-body"))
    await page.goto(base + slug + "/")
    assert.ok(await page.locator(".page-status-badge", { hasText: "Draft" }).first().isVisible(), slug)
    const own = await authored(page.locator(".sl-markdown-content"))
    // The drafts page puts the term's slug before each link to a heading of the same body.
    const prefixed = url => url.replace(/^#/, `#${slug}--`)
    assert.equal(draft.text, own.text, `${slug} body text`)
    assert.deepEqual(draft.links, own.links.map(prefixed), `${slug} body links`)
    const ownMdLinks = [...readFileSync(`dist/knowledge/terms/${slug}/index.md`, "utf8").matchAll(/\]\(([^)]+)\)/g)].map(([, url]) => url)
    for (const url of ownMdLinks) assert.ok(draftsMd.includes(`](${prefixed(url)})`), `${slug} markdown link ${url}`)
    await page.goto(base + "drafts/")
  }
  await page.setViewportSize({ width: 375, height: 812 })
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "drafts/ mobile overflow")
  await page.setViewportSize({ width: 1280, height: 900 })
  console.log(`Term drafts: ${draftFiles.length} terms verified with matching text, links, unique IDs, sidebar, and axe.`)

  // Small fixture: no draft terms, and nested heading/anchor rewriting in TermEntry.
  const vite = await createServer({
    ...(await getViteConfig({
      root: process.cwd(),
      server: { middlewareMode: true },
      resolve: { alias: { yaml: resolve("node_modules/yaml/browser/index.js") } },
      logLevel: "error",
    }, { root: process.cwd(), configFile: false })({ command: "serve", mode: "test" })),
    configFile: false,
  })
  try {
    const { default: TermDrafts } = await vite.ssrLoadModule("/src/components/TermDrafts.astro")
    const { nestHtml, nestMarkdown } = await vite.ssrLoadModule("/src/terms/drafts.ts")
    const emptyHtml = await (await AstroContainer.create()).renderToString(TermDrafts, { props: { items: [] } })
    assert.match(emptyHtml, /Every term is approved\./)
    const nested = nestHtml('<h2 id="details">Details</h2><p>See <a href="#details">details</a> and <a href="/other/#x">other</a>.</p>', "alpha--")
    assert.equal(nested, '<h3 id="alpha--details">Details</h3><p>See <a href="#alpha--details">details</a> and <a href="/other/#x">other</a>.</p>')
    const nestedMd = nestMarkdown("## Details\n\nSee [details](#details) and [other](/other/index.md#x).", "alpha--")
    assert.equal(nestedMd, '<a id="alpha--details"></a>\n\n### Details\n\nSee [details](#alpha--details) and [other](/other/index.md#x).')

    // No term is retired or has a former name today, so made-up terms show those words.
    const { termCatalog } = await vite.ssrLoadModule("/src/terms/catalog.ts")
    const { default: Catalog } = await vite.ssrLoadModule("/src/components/Catalog.astro")
    const made = (title, state, more = {}) => ({
      href: `/${title}/`, shortForms: [], formerNames: [], replacements: [], ...more,
      data: { title, description: `About ${title}.`, tags: ["work"], "x-afakt-term-status": state, "x-afakt-synonyms": [] },
    })
    const next = made("new", "approved", { formerNames: ["before"] })
    const old = made("old", "retired", { replacements: [next] })
    const former = { href: "/before/", target: next, data: { title: "before", "x-afakt-alias-kind": "former-name" } }
    const html = await (await AstroContainer.create()).renderToString(Catalog, { props: { things: "terms", ...termCatalog([next, old], [former]) } })
    const words = html.replace(/<[^>]*>/g, " ").replace(/\s+/g, " ")
    assert.match(words, /All 2 terms .* B 0 before Now called new N 1 new About new\. Work Formerly: before O 1 old Retired About old\. Use new instead\. Work/)
    assert.match(html, /Use <a href="\/new\/">new<\/a> instead\./)
    assert.match(html, /Now called <a href="\/new\/">new<\/a>/)
  } finally {
    await vite.close()
  }

  await page.goto(base)
  const search = await page.evaluate(async () => {
    const { results } = await (await import("/pagefind/pagefind.js")).search("SVID")
    return Promise.all(results.map(async result => (await result.data()).url))
  })
  assert.equal(search[0], "/knowledge/terms/spiffe-verifiable-identity-document/")
  assert.ok(!search.includes("/knowledge/terms/") && !search.includes("/knowledge/terms/svid/"))
  // Starlight sets up Pagefind when the page goes idle. Opening search before then can leave the dialog empty.
  await page.locator("#starlight__search .pagefind-ui__search-input").waitFor({ state: "attached" })
  await page.keyboard.press("Control+k")
  await page.locator(".pagefind-ui__search-input").fill("SVID")
  const result = page.locator(".pagefind-ui__result").first().locator(".pagefind-ui__result-title a").first()
  await result.waitFor()
  assert.equal(await result.getAttribute("href"), search[0])
  await result.click()
  await page.waitForURL(base + "spiffe-verifiable-identity-document/")
  console.log("Site search SVID:", search[0])

  // One session with several searches. Starlight's own ranking numbers would put a requirement first for --rm.
  await page.goto(base)
  await page.locator("#starlight__search .pagefind-ui__search-input").waitFor({ state: "attached" })
  await page.keyboard.press("Control+k")
  const requirement = "/knowledge/engineering/requirements/command-line-tool/workload-commands/exec-command/exec-lost-output/"
  for (const [text, href, section] of [
    ["workload", "/knowledge/terms/workload/", "Knowledge › Terms"],
    ["exec", "/manual/reference/commands/afakt/afakt-workload-exec.1/", "Manual › Reference › Commands"],
    ["worker", "/knowledge/terms/worker/", "Knowledge › Terms"],
    ["--rm", "/manual/reference/commands/afakt/afakt-workload-run.1/", "Manual › Reference › Commands"],
    ["park", "/knowledge/terms/workspace-suspension/", "Knowledge › Terms"],
    ["exec-lost-output", requirement, "Knowledge › Engineering › Requirements"],
  ]) {
    await page.locator(".pagefind-ui__search-input").fill(text)
    await page.locator(".pagefind-ui__message").filter({ hasText: `for ${text}` }).waitFor()
    const first = page.locator(".pagefind-ui__result").first()
    await first.locator(".pagefind-ui__result-title a").first().waitFor()
    assert.equal(await first.locator(".pagefind-ui__result-title a").first().getAttribute("href"), href, text)
    const fields = (await first.locator(".pagefind-ui__result-tag:visible").allTextContents()).map(field => field.trim())
    assert.equal(fields.length, 1, `${text}: ${fields}`)
    assert.ok(fields[0].startsWith(`Section: ${section}`), `${text}: ${fields}`)
    if (text === "park") {
      const [title, excerpt] = await first.evaluate(node => [".pagefind-ui__result-title", ".pagefind-ui__result-inner > .pagefind-ui__result-excerpt"]
        .map(part => getComputedStyle(node.querySelector(part))).map(style => [style.backgroundColor, style.paddingInlineStart]))
      assert.deepEqual(excerpt, title, "An excerpt below the title is part of the card")
    }
    console.log(`Site search ${text}: ${href}, ${fields[0]}`)
  }
  await page.goto(base)
  for (const colorScheme of ["light", "dark"]) {
    await page.emulateMedia({ colorScheme })
    await page.setViewportSize({ width: 320, height: 720 })
    await page.reload()
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    await field.focus()
    await page.keyboard.press("Tab")
    assert.ok(await page.locator(".catalog summary").evaluate(node => node === document.activeElement))
  }
  const copy = await (await page.request.get(base + "index.md")).text()
  assert.match(copy, /\[writer lease\]\(\/knowledge\/terms\/writer-lease\/index\.md\)/)
  assert.deepEqual(errors, [])
  console.log("Phone layout, keyboard, Markdown copy and accessibility checks passed.")
} finally {
  await browser.close()
  await server.close()
}
