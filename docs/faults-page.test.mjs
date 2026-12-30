// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { globSync, readFileSync } from "node:fs"
import { basename, join } from "node:path"
import { pathToFileURL } from "node:url"
import axe from "axe-core"
import gfm from "remark-gfm"
import markdown from "remark-parse"
import { unified } from "unified"
import { preview } from "vite"
import { parse } from "yaml"
import { fold, matches, matchingRows } from "./src/records/filter.ts"

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import("playwright")

const above = new Map(globSync("src/systems/*.yaml").map(file => [
  basename(file, ".yaml"), parse(readFileSync(file, "utf8"))["x-afakt-relations"]?.["part-of"]?.[0]?.replace(/\.yaml$/, "")]))
const within = (system, whole) => system === whole || (above.has(system) && within(above.get(system), whole))
// The messages of a "Detection" section, chosen as the site chooses them but read by the test itself.
const parser = unified().use(markdown).use(gfm)
const code = node => node.type === "inlineCode" ? [node.value.trim()] : (node.children ?? []).flatMap(code)
const message = text => (/[ :-]/.test(text) || /^(?:[A-Z]+[a-z]+){2,}$/.test(text) || ["Killed", "timeout", "Timeout"].includes(text)) && !/^(?:afakt-|(?:\w+ )*-)/.test(text)
const faults = globSync("src/content/docs/knowledge/engineering/faults/*.md").map(file => {
  const source = readFileSync(file, "utf8")
  const data = parse(source.split(/^---$/m)[1])
  const get = name => data[`x-afakt-fault-${name}`]
  const detection = source.split("\n## Detection\n")[1].split("\n## ")[0].trim()
  return { path: `/knowledge/engineering/faults/${basename(file, ".md")}/`, detection, quotes: [...new Set(code(parser.parse(detection)).filter(message))], fenced: source.includes("``"), description: data.description, leadsTo: get("leads-to"), response: get("response"),
    critical: get("severity") === 4 || get("criticality") >= 6, tested: data["x-afakt-tests"].length > 0,
    wip: get("status") === "wip", draft: get("status") === "draft", retired: get("status") === "retired", system: basename(data["x-afakt-relations"]["handled-by"][0], ".yaml") }
})
const active = faults.filter(({ retired }) => !retired).length
const paths = test => faults.filter(test).map(({ path }) => path).sort()

const server = await preview({ build: { outDir: "dist" }, preview: { port: 0, host: "127.0.0.1" } })
const browser = await chromium.launch()
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } })
  const errors = []
  page.on("pageerror", error => errors.push(error.message))
  const list = new URL("knowledge/engineering/faults/", server.resolvedUrls.local[0]).href
  const rows = page.locator(".catalog li:visible")
  const result = page.locator(".catalog [role=status]")
  const search = page.getByRole("searchbox", { name: "Search faults" })
  const box = (group, name) => page.getByRole("group", { name: group }).getByRole("checkbox", { name })
  const listed = () => rows.locator("a").evaluateAll(links => links.map(link => link.pathname))
  const shown = async () => (await listed()).sort()
  // The search waits for a pause in typing, so the test lets that pass.
  await page.clock.install()
  const fill = async words => {
    await search.fill(words)
    await page.clock.runFor(200)
  }
  const accessible = async () => {
    await page.evaluate(axe.source)
    const { violations } = await page.evaluate(() => axe.run())
    assert.deepEqual(violations.map(({ id, nodes }) => [id, nodes[0].html]), [])
  }

  // A long group shows seven values. This shows the others.
  const expand = async () => {
    const more = page.getByRole("button", { name: /^Show \d+ more$/ })
    while (await more.count()) await more.first().click()
  }

  await page.goto(list)
  await expand()
  assert.deepEqual(await shown(), paths(() => true))
  assert.ok(await page.locator(".page-title-band").getByText(`${active} faults`, { exact: true }).isVisible())
  assert.deepEqual(await page.locator(".catalog legend").allTextContents(), ["Leads to", "System", "Response", "Criticality", "Tested"])
  assert.equal(await page.getByRole("group", { name: "Criticality" }).getByRole("checkbox").count(), 1)
  await accessible()

  // A row shows its status unless the fault is approved. A heading says which ones are retired, and a best match says it itself.
  const badges = () => rows.evaluateAll(all => Object.fromEntries(all.map(row => [row.querySelector("a").pathname,
    [...row.querySelectorAll(".page-status-badge")].filter(badge => badge.checkVisibility()).map(badge => badge.textContent.trim())])))
  const want = (listed, retired) => Object.fromEntries(listed.map(path => faults.find(fault => fault.path === path))
    .map(fault => [fault.path, fault.wip ? ["In progress"] : fault.draft ? ["Draft"] : fault.retired ? retired : []]))
  assert.deepEqual(await badges(), want(await listed(), []))
  await fill("the")
  const found = await listed()
  assert.ok(faults.some(({ path, retired }) => retired && found.includes(path)))
  assert.deepEqual(await badges(), want(found, ["Retired"]))
  await fill("")

  // Each group finds what the pages say. A system has the faults of the systems inside it.
  for (const [group, name, test] of [
    ["Leads to", /^A workload doesn't start/, ({ leadsTo }) => leadsTo === "cannot-start"],
    ["System", /^Command-line tool/, ({ system }) => within(system, "command-line-tool")],
    ["Response", /^Panic/, ({ response }) => response === "panic"],
    ["Criticality", /^Critical/, ({ critical }) => critical],
    ["Tested", /^Yes/, ({ tested }) => tested],
  ]) {
    await box(group, name).check()
    const want = paths(test)
    assert.ok(want.length > 0 && want.length < faults.length, group)
    assert.deepEqual(await shown(), want, group)
    // The result has the header's number, and counts the retired faults apart from it. The number beside the box leaves them out.
    const old = faults.filter(fault => fault.retired && test(fault)).length
    assert.equal(await box(group, name).locator("xpath=../span").textContent(), String(want.length - old), group)
    assert.equal(await result.textContent(), `${want.length - old} of ${active} faults${old ? ` and ${old} retired` : ""}`, group)
    await box(group, name).uncheck()
  }

  // The address keeps an effect and a system, by the keyboard alone, and "Clear" brings every fault back.
  await search.focus()
  for (const [group, name] of [["Leads to", /^A workload doesn't start/], ["System", /^Server/]]) {
    const wanted = await box(group, name).elementHandle()
    for (let i = 0; i < 40 && !await wanted.evaluate(node => node === document.activeElement); i++) await page.keyboard.press("Tab")
    await page.keyboard.press("Space")
  }
  const address = `${list}?leads-to=cannot-start&system=server`
  await page.waitForURL(url => url.href === address)
  const both = paths(({ leadsTo, system }) => leadsTo === "cannot-start" && within(system, "server"))
  assert.ok(both.length > 0)
  await page.reload()
  assert.equal(page.url(), address)
  assert.deepEqual(await shown(), both)
  assert.equal(await result.textContent(), `${both.length} of ${active} faults`)
  assert.deepEqual(await page.locator(".catalog h2:visible").allTextContents(), [`Server ${both.length}`])
  await accessible()
  await page.getByRole("button", { name: "Clear", exact: true }).press("Enter")
  assert.deepEqual(await shown(), paths(() => true))
  await page.waitForURL(url => url.href === list)

  // The browser's back button returns to the filtered list.
  await page.goto(address)
  await page.locator(`.catalog a[href="${both[0]}"]`).click()
  await page.waitForURL(new URL(both[0], list).href)
  await page.goBack()
  await page.waitForURL(address)
  await result.filter({ hasText: `${both.length} of ${active} faults` }).waitFor()
  assert.deepEqual(await shown(), both)
  assert.ok(await box("System", /^Server/).isChecked())
  await page.getByRole("button", { name: "Clear", exact: true }).click()

  // What people see finds a fault: words of its sections "Effect" and "Detection", an error's name, and a cell of a table.
  for (const [words, name] of [["disk full", "mac-disk-full"], ["mac-disk-full", "mac-disk-full"], ["the VM ended before its guest signed in", "guest-boot-fails"]]) {
    await fill(words)
    assert.ok((await shown()).includes(`/knowledge/engineering/faults/${name}/`), words)
  }
  // Each row has the messages that its page quotes under "Detection". A page without one says "None".
  await fill("")
  const built = await page.locator(".catalog li").evaluateAll(rows => rows.map(row => {
    // What only the best matches show isn't searched.
    const own = row.cloneNode(true)
    for (const extra of own.querySelectorAll("[data-best]")) extra.remove()
    return { path: row.querySelector("a").pathname, names: [row.querySelector("a").textContent], text: `${own.textContent} ${row.dataset.search}`, values: JSON.parse(row.dataset.values), messages: JSON.parse(row.dataset.messages ?? "[]") }
  }))
  const current = faults.filter(({ retired }) => !retired)
  for (const { path, detection, quotes } of current) {
    assert.deepEqual(built.find(row => row.path === path).messages, quotes, path)
    if (!quotes.length) assert.match(detection, /^None\b/, `${path} quotes no message, so its Detection starts with "None"`)
  }
  const diskFull = current.find(({ path }) => path.endsWith("/mac-disk-full/"))
  assert.ok(diskFull.quotes.includes("Free some space first. To see your workloads, run afakt workload list --local"), diskFull.path)

  // A pasted line with a message in it finds the pages that quote the message, and no others, in the order of the list.
  const quoted = Map.groupBy(current.flatMap(({ path, quotes }) => quotes.map(quote => ({ path, quote }))), ({ quote }) => fold(quote))
  for (const same of quoted.values()) {
    const line = `error: ${same[0].quote} 01map8cbkef4wrszn6k72yjkfd /tmp/run/server.log`
    await fill(line)
    assert.deepEqual(await listed(), built.map(({ path }) => path).filter(path => same.some(page => page.path === path)), line)
  }
  // Lines as a terminal prints them. The page to read is the first one.
  for (const [line, name] of [
    ["error: failure: server: AFAKT_POSTGRES_DIRECT_URL, else AFAKT_POSTGRES_URL: cannot open PostgreSQL database", "service-down-at-start"],
    ["error: failure: start event bus: cannot connect to NATS, check URL and AFAKT_NATS_CREDENTIALS_FILE", "service-down-at-start"],
    ["error: failure: dial Temporal: failed reaching server: context deadline exceeded while waiting for connections to become ready", "service-down-at-start"],
    ["error: failure: server: server-already-running: another afakt server uses this database (/tmp/example/run/server.db.lock)", "server-port-taken"],
    ["error: failure: server: listen on /tmp/example/s.sock: server-already-running: a program answers on this socket", "socket-left-behind"],
    ["error: failure: server: listen on 127.0.0.1:8080: listen tcp 127.0.0.1:8080: bind: address already in use", "server-port-taken"],
    ["error: failure: server: open store /tmp/example/run/server.db: open sqlite: file is not a database (26)", "database-file-damaged"],
    ["error: failure: server: listen on /tmp/example/s.sock: nothing answers on this socket, but afakt deletes only yours, in a folder of yours with mode 0700: check that no server uses it, then delete it", "socket-left-behind"],
    [`{"time":"2026-12-25T10:00:00Z","level":"WARN","msg":"secret recovery incomplete","error":"recover secrets: secret store unavailable"}`, "keychain-locked"],
    [`{"time":"2026-12-25T10:00:15Z","level":"ERROR","msg":"fault","fault":"server-folder-deleted","subject":"server.db.lock","state":"unresolved","since":"2026-12-25T10:00:15Z","tries":0,"last_error":"someone deleted or replaced this file, so stop the server and start it again","source":"database"}`, "server-folder-deleted"],
    ["error: failure: check: the release list has expired (valid until 2026-12-24T12:00:00Z, computer clock 2026-12-25T18:00:00Z; check the clock or wait for a renewed list): expired metadata error: timestamp.json is expired", "release-list-expired"],
  ]) {
    await fill(line)
    assert.equal((await listed())[0], `/knowledge/engineering/faults/${name}/`, line)
  }
  // A line that fits no page says so. A message counts only as whole words.
  for (const line of ["error: failure: no such quasar /tmp/42", "error: failure: run --rm /tmp/42", `{"time":"2026-12-25T10:00:00Z","level":"INFO","msg":"quasar aligned"}`, "error: mytimeout /tmp/42"]) {
    await fill(line)
    assert.deepEqual(await listed(), [], line)
    assert.equal(await result.textContent(), "No faults match", line)
  }
  // One or two words find what they found before, also with a filter. The best match comes first.
  const some = built.filter(({ values }) => values.system.includes("server"))
  assert.ok(some.length > 0 && some.length < built.length)
  await expand()
  for (const chosen of [{}, { system: ["server"] }, { system: ["server"], response: ["fail"] }]) {
    for (const [name, [value]] of Object.entries(chosen)) await page.locator(`.catalog input[name="${name}"][value="${value}"]`).check()
    for (const words of ["", "disk", "disk full", "server-already-running", "mac-disk-full", "listen on", "doesn't", "doesn’t", "zzz quasar"]) {
      await fill(words)
      assert.deepEqual(await shown(), built.filter(row => matches(row, { q: words, chosen })).map(({ path }) => path).sort(), `${words} ${JSON.stringify(chosen)}`)
      assert.deepEqual(await listed(), matchingRows(built, { q: words, chosen }).map(({ path }) => path), `${words} ${JSON.stringify(chosen)}`)
    }
    for (const input of (await page.locator(".catalog input:checked").all()).reverse()) await input.uncheck()
  }
  // A phone types a curly apostrophe.
  await fill("doesn't")
  const straight = await shown()
  assert.ok(straight.length > 0 && straight.length < faults.length)
  await fill("doesn’t")
  assert.deepEqual(await shown(), straight)
  // The search has the text that a reader sees, without the marks and addresses of the Markdown. Only a message in a double fence has a backtick itself.
  const texts = await page.locator(".catalog li").evaluateAll(rows => rows.map(row => [row.querySelector("a").pathname, row.dataset.search]))
  assert.deepEqual(texts.filter(([, text]) => /\*\*|\]\(|\.md\b|\| -|<!--/.test(text)), [])
  assert.deepEqual(texts.filter(([path, text]) => text.includes("`") && !faults.find(fault => fault.path === path).fenced), [])

  // The words of a description find its fault, which leads back to the catalog.
  const { path, description } = faults.find(({ path }) => path.endsWith("/server-crash/"))
  await fill(description)
  assert.ok((await shown()).includes(path))
  await page.locator(`.catalog a[href="${path}"]`).press("Enter")
  await page.waitForURL(new URL(path, list).href)
  await page.getByRole("navigation", { name: "Breadcrumbs" }).getByRole("link", { name: "Faults", exact: true }).click()
  await page.waitForURL(list)

  // What someone searched for stays out of the address. The filters stay in it, and clearing brings the whole list back.
  const clear = page.getByRole("button", { name: "Clear", exact: true })
  const view = async () => [await listed(), await page.locator(".catalog section:visible > :is(h2, h3, h4, h5, h6)").allTextContents(), await page.locator(".catalog fieldset span").allTextContents()]
  const whole = await view()
  for (const words of ["disk", "error: disk full quasar /tmp/private", "address already in use", "disk full"]) {
    await fill(words)
    assert.equal(page.url(), list, words)
    assert.equal(await search.inputValue(), words)
    assert.ok(await clear.isVisible(), words)
    const found = await listed()
    const old = found.filter(path => faults.find(fault => fault.path === path).retired).length
    assert.equal(await result.textContent(), found.length ? `${found.length - old} of ${active} faults${old ? ` and ${old} retired` : ""}` : "No faults match", words)
  }
  const pasted = "error: failure: server: listen on /tmp/example/s.sock: server-already-running: a program answers on this socket"
  // Going back brings it back anyway, and so does loading the page again.
  await fill(pasted)
  const [first] = await listed()
  await page.locator(`.catalog a[href="${first}"]`).click()
  await page.waitForURL(new URL(first, list).href)
  for (const again of [() => page.goBack(), () => page.reload()]) {
    await again()
    await result.filter({ hasText: / of / }).waitFor()
    assert.equal(page.url(), list)
    assert.equal(await search.inputValue(), pasted)
    assert.equal((await listed())[0], first)
  }
  // The link to the page itself starts again with the whole list.
  const [link] = await page.locator(`a[href="${new URL(list).pathname}"]:visible`).all()
  await Promise.all([page.waitForEvent("load"), link.click()])
  assert.equal(await search.inputValue(), "")
  assert.deepEqual(await listed(), built.map(({ path }) => path))
  await page.goto(`${list}?${new URLSearchParams({ q: pasted, system: "server" })}`)
  await page.waitForURL(`${list}?system=server`)
  assert.equal(await search.inputValue(), pasted)
  assert.deepEqual(await listed(), ["/knowledge/engineering/faults/socket-left-behind/"])
  // A filter that leaves out the page of the longest message doesn't turn up the page of a shorter one, such as "listen on".
  await box("Response", /^Fail/).check()
  assert.deepEqual(await listed(), [])
  assert.equal(page.url(), `${list}?system=server&response=fail`)
  await clear.click()
  assert.deepEqual(await view(), whole)
  assert.equal(page.url(), list)

  await fill("zzz")
  await result.filter({ hasText: "No faults match" }).waitFor()
  await clear.click()
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto(list)
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "No sideways scroll on a phone")
  // The filters start closed, below the search, and one key opens them.
  const filters = page.locator(".catalog summary")
  assert.ok((await rows.first().boundingBox()).y < 2 * 844, "The first fault is on the first two screens")
  assert.ok(await search.isVisible())
  assert.equal(await filters.textContent(), "Filters")
  assert.equal(await page.locator(".catalog fieldset:visible").count(), 0)
  await accessible()
  await search.focus()
  await page.keyboard.press("Tab")
  await page.keyboard.press("Enter")
  assert.equal(await page.locator(".catalog fieldset:visible").count(), 5)
  await accessible()
  for (let i = 0; i < 2; i++) {
    await page.keyboard.press("Tab")
    await page.keyboard.press("Space")
  }
  assert.equal(await filters.textContent(), "Filters (2 in use)")
  await filters.press("Enter")
  assert.equal(await page.locator(".catalog fieldset:visible").count(), 0)
  // A shared address keeps them closed, and says that they're in use.
  await page.goto(address)
  assert.equal(await filters.textContent(), "Filters (2 in use)")
  assert.equal(await page.locator(".catalog fieldset:visible").count(), 0)
  assert.deepEqual(await shown(), both)
  // A wide screen has the groups open and no control for them.
  await page.setViewportSize({ width: 1280, height: 900 })
  await page.locator(".catalog fieldset").last().waitFor()
  assert.equal(await filters.isVisible(), false)

  // Without scripts the whole list shows, and the filter doesn't.
  const plain = await browser.newPage({ javaScriptEnabled: false })
  await plain.goto(list)
  assert.equal(await plain.locator(".catalog li:visible").count(), faults.length)
  assert.equal(await plain.locator(".catalog search:visible").count(), 0)
  assert.ok(await plain.locator(".catalog").evaluate(catalog => catalog.lastElementChild.clientWidth === catalog.clientWidth), "The list has the full width")
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
  await server.close()
}
