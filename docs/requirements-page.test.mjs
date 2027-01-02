// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { globSync, readFileSync } from "node:fs"
import { basename, dirname, join, normalize } from "node:path"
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
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } })
  const errors = []
  page.on("pageerror", error => errors.push(error.message))
  const list = new URL("knowledge/engineering/requirements/", server.resolvedUrls.local[0]).href
  const rows = page.locator(".catalog li:visible")
  const result = page.locator(".catalog [role=status]")
  const search = page.getByRole("searchbox", { name: "Search requirements" })
  const accessible = async () => {
    await page.evaluate(axe.source)
    const { violations } = await page.evaluate(() => axe.run())
    assert.deepEqual(violations.map(({ id, nodes }) => [id, nodes[0].html]), [])
  }

  const record = file => parse(readFileSync(file, "utf8"))
  // The badge shows the status from the record, and a screen reader gets the same word.
  const checkBadge = async (kind, file) => {
    const status = record(file)[`x-afakt-${kind}-status`]
    const word = status === "wip" ? "In progress" : status[0].toUpperCase() + status.slice(1)
    const badge = page.getByRole("button", { name: `Status: ${word}. ` })
    assert.ok(await badge.isVisible(), file)
    assert.equal(await badge.textContent(), word, file)
  }

  const titleSize = () => page.locator("h1").evaluate(title => parseFloat(getComputedStyle(title).fontSize))
  await page.goto(list)
  const listSize = await titleSize()
  const total = await rows.count()
  assert.ok(total > 1)
  // The header has the number of requirements and the description of the system.
  const band = page.locator(".page-title-band")
  assert.ok(await band.getByText(`${total} requirements`, { exact: true }).isVisible())
  assert.match(await band.locator(".page-lead").textContent(), /^A software factory\. /)
  await accessible()

  // Text and an origin narrow the list, and the address keeps only the origin. A search shows one list of the best matches.
  assert.equal(await result.textContent(), `All ${total} requirements`)
  const headings = page.locator(".catalog :is(h2, h3, h4):visible")
  const before = await headings.allTextContents()
  await search.fill("delete remove")
  await result.filter({ hasText: / of / }).waitFor()
  const found = await rows.count()
  assert.ok(found > 0 && found < total)
  assert.equal(await result.textContent(), `${found} of ${total} requirements`)
  assert.equal(page.url(), list)
  assert.deepEqual(await headings.allTextContents(), ["Best matches"])
  await page.getByRole("checkbox", { name: /^Constraint/ }).check()
  assert.equal(await result.textContent(), "No requirements match")
  assert.equal(await page.locator(".catalog h2:visible").count(), 0)
  await search.fill("")
  await result.filter({ hasText: / of / }).waitFor()
  assert.equal(page.url(), `${list}?from=Constraint`)
  assert.ok(await page.getByRole("checkbox", { name: /^Constraint/ }).isChecked(), "Clearing the field keeps the filters")
  await page.getByRole("button", { name: "Clear", exact: true }).click()
  assert.deepEqual(await headings.allTextContents(), before)
  assert.equal(await rows.count(), total)
  assert.equal(page.url(), list)
  assert.ok(await search.evaluate(node => node === document.activeElement), "Clearing puts focus back in the field")

  // Going back brings back the search, the results, and the filter.
  await page.goto(`${list}?from=Need`)
  await search.fill("delete")
  // Only the best matches name the part, so this waits for the search.
  await rows.first().locator(".part").waitFor()
  const view = async () => [page.url(), await search.inputValue(), await result.textContent(), await rows.locator("a").evaluateAll(links => links.map(link => link.href)), await page.locator(".catalog input:checked").evaluateAll(boxes => boxes.map(box => box.value))]
  const kept = await view()
  assert.equal(kept[0], `${list}?from=Need`)
  assert.ok(kept[3].length > 0 && kept[3].length < total)
  await rows.locator("a").first().click()
  await page.waitForURL(kept[3][0])
  await page.goBack()
  await result.filter({ hasText: kept[2] }).waitFor()
  assert.deepEqual(await view(), kept)

  // An address with a filter applies it.
  await page.goto(`${list}?from=Need`)
  assert.ok(await page.getByRole("checkbox", { name: /^Need/ }).isChecked())
  assert.ok(await rows.count() < total)

  // On a phone, the filters start closed, and their control says how many are in use.
  await page.setViewportSize({ width: 390, height: 844 })
  await page.reload()
  assert.ok((await rows.first().boundingBox()).y < 2 * 844, "The first requirement is on the first two screens")
  assert.ok(await search.isVisible())
  const filters = page.locator(".catalog summary")
  assert.equal(await filters.textContent(), "Filters (1 in use)")
  assert.equal(await page.locator(".catalog fieldset:visible").count(), 0)
  await filters.press("Enter")
  assert.equal(await page.locator(".catalog fieldset:visible").count(), 3)
  await accessible()
  await page.setViewportSize({ width: 1280, height: 900 })

  await rows.getByRole("link", { name: /remove every file of the workload/ }).click()
  await page.waitForURL(`${list}command-line-tool/workload-commands/delete-command/delete-removes-files/`)
  assert.match(await page.locator("h1").textContent(), /^When a person deletes a workload, the delete command shall /)
  assert.ok(await titleSize() < listSize, "A sentence as the title has smaller text")
  assert.match(await page.locator("main").textContent(), /Need: The operator needs to /)
  await checkBadge("requirement", "src/requirements/command-line-tool/workload-commands/delete-command/delete-removes-files.yaml")
  // The sidebar has no link to this page, so it stays open at the list.
  const current = page.locator('.sidebar-content [aria-current="page"]:visible')
  assert.deepEqual(await current.allTextContents().then(all => all.map(text => text.trim())), ["Requirements"])
  await accessible()
  // The index of a system has the requirements of the systems below it too, under smaller headings.
  const breadcrumbs = page.getByRole("navigation", { name: "Breadcrumbs" })
  await breadcrumbs.getByRole("link", { name: "Command line tool", exact: true }).click()
  await page.waitForURL(`${list}command-line-tool/`)
  assert.equal(await page.locator("h1").textContent(), "Requirements for the command-line tool")
  assert.equal(await page.locator(".catalog").getByRole("heading", { level: 2, name: "Workload commands" }).count(), 1)
  assert.equal(await page.locator(".catalog").getByRole("heading", { level: 3, name: "Delete command" }).count(), 1)
  assert.ok(await rows.count() < total)
  assert.deepEqual(await current.allTextContents().then(all => all.map(text => text.trim())), ["Requirements"])
  await accessible()
  await breadcrumbs.getByRole("link", { name: "Requirements" }).click()
  await page.waitForURL(list)

  // A requirement leads to its need's page, and that page leads back.
  await page.goto(`${list}command-line-tool/workload-commands/delete-command/delete-removes-files/`)
  await page.getByRole("link", { name: /alongside whatever else runs there/ }).click()
  await page.waitForURL(/\/knowledge\/product\/needs\/desktop-and-commodity-compute\/$/)
  assert.deepEqual(await current.allTextContents().then(all => all.map(text => text.trim())), ["Needs"])
  await checkBadge("need", "src/needs/desktop-and-commodity-compute.yaml")
  await accessible()
  await page.locator("main").getByRole("link", { name: /remove every file of the workload/ }).click()
  await page.waitForURL(/\/delete-removes-files\/$/)

  // A constraint works the same way, and one with no requirements says so.
  await page.goto(`${list}supervisor/control-socket-path/`)
  await page.getByRole("link", { name: /^Go allows 103 bytes/ }).click()
  await page.waitForURL(/\/knowledge\/engineering\/constraints\/macos-unix-socket-path\/$/)
  assert.deepEqual(await current.allTextContents().then(all => all.map(text => text.trim())), ["Constraints"])
  await checkBadge("constraint", "src/constraints/macos-unix-socket-path.yaml")
  await accessible()
  assert.ok(await page.locator("main").getByRole("link", { name: /^XNU, / }).isVisible())
  await page.locator("main ul").getByRole("link").first().click()
  await page.waitForURL(/\/control-socket-path\/$/)
  await page.goto(new URL("/knowledge/engineering/constraints/aes-gcm-unique-nonce/", list).href)
  assert.ok(await page.getByText("No requirements come from this yet.", { exact: true }).isVisible())

  // Both lists keep their anchors and link each row to its record's page.
  await page.goto(new URL("/knowledge/product/needs/", list).href)
  await accessible()
  assert.match(await band.locator(".page-attributes").textContent(), /\d+ needs/)
  assert.equal(await page.locator("#desktop-and-commodity-compute a").getAttribute("href"), "/knowledge/product/needs/desktop-and-commodity-compute/")
  await page.goto(new URL("/knowledge/engineering/constraints/", list).href)
  await accessible()
  const limits = await page.locator(".catalog li").count()
  assert.equal(limits, globSync("src/constraints/*.yaml").length)
  assert.ok(await band.getByText(`${limits} constraint${limits === 1 ? "" : "s"}`, { exact: true }).isVisible())
  assert.equal(await page.locator("#macos-unix-socket-path a").getAttribute("href"), "/knowledge/engineering/constraints/macos-unix-socket-path/")
  // An old link to a record on a list still arrives, on a wide and a narrow screen.
  const size = page.viewportSize()
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 844 })
    for (const path of ["product/needs/#trust-finished-work", "engineering/constraints/#macos-unix-socket-path"]) {
      await page.goto("about:blank")
      await page.goto(new URL(`/knowledge/${path}`, list).href)
      await page.locator(".catalog search:not([hidden])").waitFor()
      const row = page.locator(path.slice(path.indexOf("#")))
      // The link itself is in the window, below the header that stays at the top.
      assert.ok(await row.locator("a").evaluate(link => {
        // A long link wraps, so take its first line.
        const { x, y, height } = link.getClientRects()[0]
        return link.contains(document.elementFromPoint(x + 1, y + height / 2)) && y < innerHeight
      }), `${path} at ${width}px`)
    }
  }
  await page.setViewportSize(size)

  // A requirement leads to the page of its system, which has the systems around it and a link to its requirements.
  await page.goto(`${list}command-line-tool/workload-commands/delete-command/delete-removes-files/`)
  await page.locator("main dd").getByRole("link", { name: "command-line tool", exact: true }).click()
  await page.waitForURL(/\/knowledge\/engineering\/systems\/command-line-tool\/$/)
  assert.equal(await page.locator("h1").textContent(), "Command-line tool")
  await checkBadge("system", "src/systems/command-line-tool.yaml")
  assert.deepEqual(await current.allTextContents().then(all => all.map(text => text.trim())), ["Systems"])
  assert.equal(await page.locator("main li li").getByRole("link", { name: "Delete command", exact: true }).count(), 1)
  await accessible()
  await page.locator("main").getByRole("link", { name: "afakt", exact: true }).click()
  await page.waitForURL(/\/knowledge\/engineering\/systems\/$/)
  assert.equal(await page.locator("h1").textContent(), "Systems")
  await accessible()
  await page.getByRole("link", { name: "all faults", exact: true }).click()
  await page.waitForURL(/\/knowledge\/engineering\/faults\/$/)
  await page.goBack()
  await page.getByRole("link", { name: "all requirements", exact: true }).click()
  await page.waitForURL(list)
  await page.getByRole("link", { name: "About afakt", exact: true }).click()
  await page.waitForURL(/\/knowledge\/engineering\/systems\/$/)

  // The Markdown copies have the same rows and the same parts of a page.
  const copy = path => readFileSync(`dist/knowledge/engineering/requirements/${path}index.md`, "utf8")
  assert.equal(copy("").match(/^- \[/gm).length, total)
  assert.match(copy("command-line-tool/"), /^## Workload commands\n\n[\s\S]*^### Delete command\n\n- \[/m)
  assert.match(copy(""), /\]\(\/knowledge\/engineering\/requirements\/command-line-tool\/workload-commands\/delete-command\/delete-removes-files\/index\.md\)/)
  assert.match(copy("command-line-tool/workload-commands/delete-command/delete-removes-files/"), /## Why[\s\S]+- Need: \[The operator needs to [\s\S]+## Verification\n\n- /)

  assert.match(readFileSync("dist/knowledge/engineering/constraints/index.md", "utf8"), /## \[Go allows 103 bytes for the path of a Unix socket on macOS\]\(\/knowledge\/engineering\/constraints\/macos-unix-socket-path\/index\.md\)\n\nA longer path fails [\s\S]+\*\*Source:\*\* \[XNU, [\s\S]+\n- \[/)
  assert.match(readFileSync("dist/knowledge/engineering/constraints/macos-unix-socket-path/index.md", "utf8"), /\*\*ID:\*\* `macos-unix-socket-path`[\s\S]+\*\*Imposed by:\*\* Go[\s\S]+## Consequence\n\nA longer path fails [\s\S]+## Requirements\n\n- \[/)
  assert.match(readFileSync("dist/knowledge/engineering/systems/index.md", "utf8"), /\n- \[Command-line tool\]\(\S+\): [\s\S]+\n  - \[Workload commands\]\(\S+\): [\s\S]+\n    - \[Delete command\]\(/)
  assert.match(readFileSync("dist/knowledge/product/needs/index.md", "utf8"), /## \[Easy to run\]\(\/knowledge\/product\/needs\/easy-to-run\/index\.md\)\n\nThe operator needs to [\s\S]+\n- \[When `create` ends/)
  assert.match(readFileSync("dist/knowledge/product/needs/easy-to-run/index.md", "utf8"), /\*\*ID:\*\* `easy-to-run`[\s\S]+\*\*Who:\*\* Operator[\s\S]+## Need\n\nThe operator needs to [\s\S]+## Requirements\n\n[\s\S]+\n- \[When `create` ends/)

  // Every need has its status and exactly the requirements that come from it, on the page and in the copy.
  const from = globSync("src/requirements/**/*.yaml").map(file => ({
    path: `/knowledge/engineering/${file.replace(/^src\//, "").replace(/\.yaml$/, "")}/`,
    origins: record(file)["x-afakt-relations"]["derived-from"].filter(link => link.endsWith(".yaml")).map(link => normalize(join(file, "..", link))),
  }))
  const sections = readFileSync("dist/knowledge/product/needs/index.md", "utf8").split(/^## /m).slice(1)
  const files = globSync("src/needs/*.yaml")
  assert.equal(sections.length, files.length)
  for (const file of files) {
    const id = basename(file, ".yaml")
    const { title, "x-afakt-need-status": status } = record(file)
    const want = from.filter(({ origins }) => origins.includes(file)).map(({ path }) => path).sort()
    // The row counts its requirements, and shows its status unless it's approved. The record's page links them.
    await page.goto(new URL("/knowledge/product/needs/", list).href)
    const row = page.locator(`.catalog li#${id}`)
    const count = want.length ? `${want.length} requirement${want.length === 1 ? "" : "s"}` : "No requirements yet"
    assert.equal(await row.getByText(count, { exact: true }).count(), 1, id)
    const badges = await row.locator(".page-status-badge").allTextContents()
    assert.deepEqual(badges.map(badge => badge.toLowerCase()), status === "approved" ? [] : [status], id)
    await page.goto(new URL(`/knowledge/product/needs/${id}/`, list).href)
    const paths = await page.locator(".sl-markdown-content ul a").evaluateAll(links => links.map(link => link.pathname))
    assert.deepEqual(paths.sort(), want, id)
    const copied = sections.find(text => text.toLowerCase().startsWith(`[${title.toLowerCase()}](`))
    assert.deepEqual([...copied.matchAll(/^- \[.*\]\(([^)]+)index\.md\)$/gm)].map(([, path]) => path).sort(), want, id)
    const own = readFileSync(`dist/knowledge/product/needs/${id}/index.md`, "utf8")
    assert.deepEqual([...own.matchAll(/^- \[.*\]\(([^)]+)index\.md\)$/gm)].map(([, path]) => path).sort(), want, `${id} own copy`)
  }

  // What each system should show, from the fault files and the systems themselves.
  const capital = text => text === "afakt" ? text : text[0].toUpperCase() + text.slice(1)
  const systems = new Map(globSync("src/systems/*.yaml").map(file => [file, record(file)]))
  const lineage = file => {
    const [up] = systems.get(file)["x-afakt-relations"]?.["part-of"] ?? []
    return up ? [...lineage(join(dirname(file), up)), file] : [file]
  }
  const address = file => `/knowledge/engineering/systems/${lineage(file).slice(1).map(part => `${basename(part, ".yaml")}/`).join("")}`
  const byTitle = (a, b) => systems.get(a).title.localeCompare(systems.get(b).title)
  // A system comes right before its own parts.
  const order = up => [...systems.keys()].filter(file => lineage(file).at(-2) === up).sort(byTitle).flatMap(file => [file, ...order(file)])
  const all = globSync("src/content/docs/knowledge/engineering/faults/*.md").map(file => {
    const data = parse(readFileSync(file, "utf8").split(/^---$/m)[1])
    const path = `/knowledge/engineering/faults/${basename(file, ".md")}/`
    return { path, title: data.title, score: data["x-afakt-fault-criticality"], dormant: data["x-afakt-fault-dormant"] === true,
      retired: data["x-afakt-fault-status"] === "retired", system: normalize(join(dirname(file), data["x-afakt-relations"]["handled-by"][0])) }
  }).sort((a, b) => b.score - a.score || a.title.localeCompare(b.title))
  const active = all.filter(fault => !fault.retired)
  const inside = file => active.filter(fault => lineage(fault.system).includes(file))
  // A dormant fault says so after its link.
  const listed = faults => faults.map(({ path, dormant }) => `${path}${dormant ? " (not in use yet)" : ""}`)
  const groups = order(undefined).filter(file => inside(file).length).map(file => ({
    level: Math.max(2, lineage(file).length), title: capital(systems.get(file).title), system: address(file),
    faults: listed(active.filter(fault => fault.system === file)),
  }))
  groups.push({ level: 2, title: "Retired", system: null, faults: listed(all.filter(fault => fault.retired)) })
  const copied = path => readFileSync(`dist${path}index.md`, "utf8")
  const rowsOf = text => [...text.matchAll(/^\| \[[^\]]*\]\(([^)]+)index\.md\)( \(not in use yet\))? \|/gm)].map(([, path, note = ""]) => path + note)

  const faultsCopy = copied("/knowledge/engineering/faults/")
  assert.deepEqual(faultsCopy.split(/^(?=##+ )/m).slice(1).map(text => {
    const [, level, title, url] = /^(#+) (?:\[([^\]]+)\]\(([^)]+)\)|Retired)/.exec(text)
    return { level: level.length, title: title ?? "Retired", system: url ? url.replace(/index\.md$/, "") : null, faults: rowsOf(text) }
  }), groups)
  const faultsPage = new URL("/knowledge/engineering/faults/", list).href
  await page.goto(faultsPage)
  // Each heading has the rows of the table or the list that follows it, if there's one before the next heading.
  const shown = () => page.locator(".sl-markdown-content").evaluate(content => {
    const found = []
    for (const node of content.querySelectorAll(":is(h2, h3, h4, h5, h6):not(.best *), table, .catalog section[data-path] ul")) {
      if (/^H\d$/.test(node.tagName)) {
        const link = node.querySelector("a:not([href^='#'])")
        // A heading of a catalog ends with the number of its rows.
        const title = node.textContent.replace(node.querySelector(".number")?.textContent ?? "", "").trim()
        found.push({ level: Number(node.tagName[1]), title, system: link?.getAttribute("href") ?? null, faults: [] })
      } else {
        found.at(-1).faults = [...node.querySelectorAll("tbody td:first-child, li")].map(row => row.querySelector("a"))
          .map(link => link.getAttribute("href") + (link.nextSibling?.nodeType === Node.TEXT_NODE ? link.nextSibling.data.trimEnd() : ""))
      }
    }
    return found
  })
  assert.deepEqual(await shown(), groups)
  assert.ok(await band.getByText(`${active.length} faults`, { exact: true }).isVisible())
  assert.equal(await page.getByRole("heading", { level: 3, name: /^Workload commands \d+$/ }).count(), 1)
  await accessible()

  // A fault leads to the page of its system, which lists it.
  const crash = page.locator("main").getByRole("link", { name: "The server process crashes", exact: true })
  await crash.click()
  await page.waitForURL(/\/faults\/server-crash\/$/)
  await page.locator("main table").getByRole("link", { name: "Server", exact: true }).click()
  await page.waitForURL(/\/knowledge\/engineering\/systems\/server\/$/)
  assert.equal(await crash.count(), 1)
  await accessible()

  for (const file of systems.keys()) assert.deepEqual(rowsOf(copied(address(file))), listed(inside(file)), file)
  for (const name of ["command-line-tool", "supervisor"]) {
    const file = `src/systems/${name}.yaml`
    await page.goto(new URL(address(file), list).href)
    assert.deepEqual((await shown()).find(({ title }) => title === "Faults").faults, listed(inside(file)), name)
  }
  const idle = [...systems.keys()].find(file => !inside(file).length)
  await page.goto(new URL(address(idle), list).href)
  assert.ok(await page.getByText("This system has no known faults yet.", { exact: true }).isVisible(), idle)

  // Each system but afakt is a row under the system that it's a part of, with its requirements counted.
  const systemList = new URL("/knowledge/engineering/systems/", list).href
  await page.goto(systemList)
  assert.equal(await page.locator(".catalog li").count(), systems.size - 1)
  for (const file of systems.keys()) {
    const up = lineage(file).at(-2)
    if (!up) continue
    const row = page.locator(`.catalog li:has(a[href="${address(file)}"])`)
    assert.equal(await row.getAttribute("data-path"), address(up).replace("/knowledge/engineering/systems/", ""), file)
    const own = globSync(`src/requirements/${address(file).replace("/knowledge/engineering/systems/", "")}**/*.yaml`).length
    const count = own ? `${own} requirement${own === 1 ? "" : "s"}` : "No requirements yet"
    assert.equal(await row.getByText(count, { exact: true }).count(), 1, file)
    const status = systems.get(file)["x-afakt-system-status"]
    const badges = await row.locator(".page-status-badge").allTextContents()
    assert.deepEqual(badges.map(badge => badge.toLowerCase()), status === "approved" ? [] : [status], file)
  }

  // The constraints' filter shows each name as the records write it.
  await page.goto(new URL("/knowledge/engineering/constraints/", list).href)
  const imposers = globSync("src/constraints/*.yaml").map(file => record(file)["x-afakt-constraint"]["imposed-by"].replaceAll("`", ""))
  const labels = await page.locator('.catalog input[name="imposed-by"]').evaluateAll(boxes => boxes.map(box => box.nextSibling.textContent.trim()))
  assert.deepEqual(labels.sort(), [...new Set(imposers)].sort())

  // Without scripts the whole list shows, and the filter doesn't.
  const plain = await browser.newPage({ javaScriptEnabled: false })
  await plain.goto(list)
  assert.equal(await plain.locator(".catalog li:visible").count(), total)
  assert.equal(await plain.locator(".catalog search:visible").count(), 0)
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
  await server.close()
}
