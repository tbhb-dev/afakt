// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { readFileSync, readdirSync } from "node:fs"
import { join } from "node:path"
import { pathToFileURL } from "node:url"
import axe from "axe-core"
import values from "@afakt/tokens/values.json" with { type: "json" }
import { preview } from "vite"

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import("playwright")
const server = await preview({ build: { outDir: "dist" }, preview: { host: "127.0.0.1" } })

const browser = await chromium.launch()
try {
  const page = await browser.newPage({ colorScheme: "light" })
  const errors = []
  page.on("pageerror", error => errors.push(error.message))
  const base = server.resolvedUrls.local[0]
  await page.goto(new URL("knowledge/engineering/architecture/01-introduction-and-goals/", base).href)
  assert.equal(await page.title(), "Introduction and goals | afakt")
  const pagefind = await page.request.get(new URL("pagefind/pagefind.js", base).href)
  assert.match(pagefind.headers()["content-type"] ?? "", /javascript/, "Preview serves the Pagefind search module")
  // Sidebar groups start collapsed, except the ones that hold the current page.
  const groups = await page.locator("#starlight__sidebar details").evaluateAll(all =>
    all.map(d => ({ open: d.open, current: !!d.querySelector('[aria-current="page"]') })))
  assert.ok(groups.length > 2, "Sidebar has groups")
  assert.deepEqual(groups.filter(g => g.open !== g.current), [], "Only groups holding the current page are open")
  const groupLabels = await page.locator("#starlight__sidebar details").evaluateAll(all =>
    all.map(d => [d.querySelector(":scope > summary")?.textContent.trim(), d.open]))
  assert.ok(!groupLabels.some(([label]) => label === "Development"), "Development group removed")
  const architectureItems = await page.locator("#starlight__sidebar details").evaluateAll(all =>
    all.filter(d => d.querySelector(":scope > summary")?.textContent.trim() === "Architecture")
      .map(d => [...d.querySelectorAll(":scope > ul > li")].map(li =>
        li.querySelector(":scope > a > span, :scope > details > summary")?.textContent.trim())))
  assert.deepEqual(architectureItems, [[
    "Overview", "Introduction and goals", "Constraints", "Context and scope", "Solution strategy",
    "Building block view", "Runtime view", "Deployment view", "Cross-cutting concepts", "Architecture decisions",
    "Quality requirements", "Risks and technical debt", "Agents", "Workloads", "Workspaces", "Artifacts",
    "Workflow engine", "Secrets", "MCP gateway", "MCP server", "Audit log", "FDIR", "Observability", "Web UI", "Alarms",
    "Events", "GitHub webhooks",
    "Project management", "Work management",
    "Incident management", "Problem management", "Change management", "Release management",
    "Service levels",
  ]])
  const sidebarItems = await page.locator("#starlight__sidebar").evaluate(sidebar => {
    const label = group => group.querySelector(":scope > summary")?.textContent.trim()
    const items = name => [...[...sidebar.querySelectorAll("details")].find(group => label(group) === name)
      .querySelectorAll(":scope > ul > li")]
      .map(li => li.querySelector(":scope > a")?.getAttribute("href") ?? label(li.querySelector(":scope > details")))
    return { design: items("Design"), engineering: items("Engineering") }
  })
  assert.equal(sidebarItems.design.indexOf("/knowledge/design/rules/"), sidebarItems.design.indexOf("Components") + 1)
  assert.deepEqual(sidebarItems.engineering.slice(0, 2), ["Architecture", "/knowledge/engineering/rules/"])
  const looks = await page.locator("#starlight__sidebar").evaluate(sidebar => {
    const look = element => (({ fontWeight, fontSize, color }) => `${fontWeight} ${fontSize} ${color}`)(getComputedStyle(element))
    const link = path => look(sidebar.querySelector(`a[href="/knowledge/${path}/"]`))
    return {
      section: look(sidebar.querySelector("ul ul summary .group-label > span")),
      catalogs: ["design/rules", "engineering/constraints", "engineering/faults", "engineering/requirements",
        "engineering/rules", "engineering/systems", "product/needs", "product/objects", "terms"].map(link),
      drafts: ["engineering/rules/drafts", "terms/drafts"].map(link),
    }
  })
  assert.deepEqual([...new Set(looks.catalogs)], [looks.section], "Lists of records look like sections in the sidebar")
  assert.ok(!looks.drafts.includes(looks.section), "Drafts look like pages in the sidebar")
  const nav = page.getByRole("navigation", { name: "Breadcrumbs" })
  const sections = page.getByRole("navigation", { name: "Page sections" })
  assert.equal(await sections.count(), 0)
  const items = nav.locator("ol > li")
  const labels = ["Knowledge", "Engineering", "Architecture", "Introduction and goals"]
  // Knowledge and Engineering have no index. Their first page is the Architecture overview.
  const overview = "/knowledge/engineering/architecture/"
  assert.deepEqual(await items.allTextContents(), [labels[0], "›" + labels[1], "›" + labels[2], "›" + labels[3]])
  assert.equal(await nav.locator('span[aria-hidden="true"]').count(), 3)
  const links = await nav.getByRole("link").evaluateAll(nodes =>
    nodes.map(link => [link.textContent, link.getAttribute("href")]))
  assert.deepEqual(links, [[labels[0], overview], [labels[1], overview], [labels[2], overview]])
  // The styles of another page, such as a requirement's, don't change the title.
  const titleFonts = await page.locator(".page-title-band h1").evaluate(title => {
    const probe = document.body.appendChild(document.createElement("p"))
    probe.style.font = "var(--afakt-docs-text-h1-wide)"
    const fonts = [title, probe].map(node => [getComputedStyle(node).fontSize, getComputedStyle(node).fontWeight])
    probe.remove()
    return fonts
  })
  assert.deepEqual(titleFonts[0], titleFonts[1], "The title has the font of a title")
  // The attributes row sits as far below the title as the breadcrumbs sit above it.
  const [above, below] = await page.evaluate(() => {
    const box = selector => document.querySelector(selector).getBoundingClientRect()
    const title = box(".page-title-band h1")
    return [title.top - box(".breadcrumbs").bottom, box(".page-attributes").top - title.bottom]
  })
  assert.equal(below, above, `Title gaps: ${above} above, ${below} below`)
  // The page's status sits under the title, and its explanation opens on click and on hover.
  const status = page.getByRole("button", { name: /^Status: Draft\./ })
  const details = page.locator("#page-status-details")
  assert.equal(await status.textContent(), "Draft")
  await status.click()
  assert.ok(await details.evaluate(node => node.matches(":popover-open")), "Clicking the status opens its explanation")
  assert.match(await details.textContent(), /building toward/)
  await page.keyboard.press("Escape")
  assert.ok(await details.evaluate(node => !node.matches(":popover-open")), "Escape closes the explanation")
  await page.mouse.move(0, 0)
  await status.hover()
  await details.waitFor({ state: "visible" })
  await page.mouse.move(0, 0)
  await details.waitFor({ state: "hidden" })
  // Enter and Space open the explanation from the keyboard, and a click elsewhere closes it.
  const open = () => details.evaluate(node => node.matches(":popover-open"))
  await status.focus()
  await page.keyboard.press("Enter")
  assert.ok(await open(), "Enter opens the explanation")
  await page.keyboard.press("Escape")
  await status.focus()
  await page.keyboard.press("Space")
  assert.ok(await open(), "Space opens the explanation")
  await page.locator(".page-title-band h1").click()
  assert.ok(!(await open()), "Clicking elsewhere closes the explanation")
  assert.equal(await page.locator(".page-attributes dt").last().textContent(), "Status")
  assert.equal(await nav.locator("[aria-current]").count(), 1)
  assert.equal(await items.last().getAttribute("aria-current"), "page")
  assert.equal(await items.last().locator("a").count(), 0)
  const schema = JSON.parse(await nav.locator('script[type="application/ld+json"]').textContent())
  assert.deepEqual(schema, {
    "@context": "https://schema.org",
    "@type": "BreadcrumbList",
    itemListElement: labels.map((name, index) => ({
      "@type": "ListItem",
      position: index + 1,
      name,
      item: index === labels.length - 1 ? new URL(page.url()).pathname : overview,
    })),
  })
  await page.addScriptTag({ content: axe.source })
  async function checkAccessibility() {
    // Wait until each overflowing code block is focusable, so axe can't race the script that does it.
    await page.waitForFunction(() => [...document.querySelectorAll(".expressive-code pre")]
      .every(pre => pre.scrollWidth <= pre.clientWidth || pre.hasAttribute("tabindex")))
    const violations = await page.evaluate(async () => (await window.axe.run()).violations)
    assert.deepEqual(violations.map(({ id, nodes }) => [id, nodes.map(n => n.target)]), [])
  }
  for (const width of [390, 1280]) {
    await page.setViewportSize({ width, height: 720 })
    assert.ok(await nav.isVisible())
    assert.ok(await nav.evaluate(node => {
      const band = node.closest(".page-title-band")
      return node.scrollWidth <= node.clientWidth &&
        node.getBoundingClientRect().bottom <= band.querySelector("h1").getBoundingClientRect().top
    }), `Breadcrumbs fit above the title at ${width}px`)
    await checkAccessibility()
    // Site search sits in the header at every width.
    const searchButton = page.locator("header site-search button[data-open-modal]")
    assert.equal(await searchButton.count(), 1, `Search button exists at ${width}px`)
    const searchNames = new Map([
      ["Control+K", "Search, Ctrl K"],
      ["Meta+K", "Search, ⌘ K"],
    ])
    const shortcut = await searchButton.getAttribute("aria-keyshortcuts")
    const expectedName = searchNames.get(shortcut)
    assert.ok(expectedName, `Unexpected search aria-keyshortcuts at ${width}px: ${shortcut}`)
    const search = page.locator("header site-search").getByRole("button", { name: expectedName, exact: true })
    assert.equal(await search.count(), 1, `Search label and shortcut at ${width}px`)
    assert.ok(await search.isVisible(), `Search button is visible at ${width}px`)
    assert.equal(await page.locator(".sidebar-content site-search").count(), 0, `No search in the sidebar at ${width}px`)
    if (width >= 800) {
      // The shortcut chip sits the same distance from the top, bottom, and end of the box.
      const insets = await search.evaluate(button => {
        const box = button.getBoundingClientRect()
        const chip = button.querySelector("kbd").getBoundingClientRect()
        const border = parseFloat(getComputedStyle(button).borderTopWidth)
        return [chip.top - box.top, box.bottom - chip.bottom, box.right - chip.right].map(n => Math.round(n - border))
      })
      assert.deepEqual(insets, Array(3).fill(insets[0]), `Search shortcut insets at ${width}px: ${insets}`)
    }

    const dialog = page.locator("header site-search dialog")
    for (const shortcut of ["Control+k", "Meta+k"]) {
      await page.keyboard.press(shortcut)
      assert.ok(await dialog.evaluate(node => node.open), `${shortcut} opens search at ${width}px`)
      assert.ok(await dialog.isVisible(), `Search is visible at ${width}px`)
      assert.ok(await dialog.evaluate(node => node.contains(document.activeElement)), `Search holds focus at ${width}px`)
      await page.keyboard.press("Escape")
      await dialog.waitFor({ state: "hidden" })
      assert.ok(await dialog.evaluate(node => !node.open), `Escape closes search at ${width}px`)
      await page.locator(".main-frame:not([inert])").waitFor()
    }
  }
  const select = page.locator("starlight-theme-select select").first()
  const start = await page.evaluate(() => performance.timeOrigin)
  for (const mode of ["light", "dark"]) {
    await select.selectOption(mode)
    await page.locator(`html[data-mode="${mode}"]`).waitFor()
    assert.equal(await page.evaluate(() => performance.timeOrigin), start)
    const tokens = values[mode]
    assert.equal(await page.locator('meta[name="theme-color"]').getAttribute("content"), tokens["docs.page.bg"])

    // The open menu button's icon keeps 3:1 against its fill (WCAG 1.4.11).
    await page.setViewportSize({ width: 390, height: 720 })
    const toggle = page.locator("button.sl-menu-button")
    await page.setViewportSize({ width: 1280, height: 720 })
    assert.equal(await toggle.isVisible(), false, "Menu button is visible on a wide screen")
    await page.setViewportSize({ width: 390, height: 720 })
    const offCenter = () => toggle.evaluate(button => {
      const center = box => [box.x + box.width / 2, box.y + box.height / 2]
      const [x, y] = center(button.getBoundingClientRect())
      const icon = [...button.querySelectorAll("svg")].find(svg => svg.getBoundingClientRect().width > 0)
      const [iconX, iconY] = center(icon.getBoundingClientRect())
      return Math.max(Math.abs(x - iconX), Math.abs(y - iconY))
    })
    assert.ok(await offCenter() < 1, `Menu icon is off center in ${mode}`)
    await toggle.click()
    assert.ok(await offCenter() < 1, `Close icon is off center in ${mode}`)
    const contrast = await toggle.evaluate(button => {
      const canvas = document.createElement("canvas").getContext("2d", { willReadFrequently: true })
      const rgb = color => {
        canvas.clearRect(0, 0, 1, 1)
        canvas.fillStyle = color
        canvas.fillRect(0, 0, 1, 1)
        return [...canvas.getImageData(0, 0, 1, 1).data.slice(0, 3)]
      }
      const luminance = color => {
        const [r, g, b] = rgb(color).map(v => v / 255).map(v => v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)
        return 0.2126 * r + 0.7152 * g + 0.0722 * b
      }
      const style = getComputedStyle(button)
      const [a, b] = [luminance(style.color), luminance(style.backgroundColor)].sort((x, y) => y - x)
      return (a + 0.05) / (b + 0.05)
    })
    assert.ok(contrast >= 3, `Open menu button icon contrast ${contrast.toFixed(2)} in ${mode}`)
    await page.keyboard.press("Escape")
    await page.locator("#starlight__sidebar:not(:popover-open)").waitFor({ state: "attached" })
    await page.locator(".main-frame:not([inert])").waitFor()
    await page.setViewportSize({ width: 1280, height: 720 })
    await checkAccessibility()

    const failures = await page.evaluate(tokens => {
      const failures = []
      if (!getComputedStyle(document.body).fontFamily.startsWith(tokens["docs.text.body"].fontFamily)) {
        failures.push("body font")
      }
      const probe = document.createElement("span")
      document.body.append(probe)
      function check(node, property, name) {
        probe.style.color = tokens["docs." + name]
        const expected = getComputedStyle(probe).color
        const actual = getComputedStyle(node)[property]
        if (expected !== actual) failures.push({ name, expected, actual })
      }
      check(document.body, "backgroundColor", "page.bg")
      check(document.body, "color", "text.default")
      const content = document.querySelector(".sl-markdown-content")
      check(content.querySelector('a[href*="quality-requirements"]'), "color", "text.accent")
      // The content corpus has no asides. Exercise Starlight's aside markup in place.
      for (const kind of ["note", "tip", "caution", "danger"]) {
        const aside = document.createElement("aside")
        aside.className = "starlight-aside starlight-aside--" + kind
        aside.innerHTML = '<p class="starlight-aside__title"><svg class="starlight-aside__icon"></svg></p>'
        content.append(aside)
        const prefix = "callout." + kind + "."
        check(aside, "backgroundColor", prefix + "bg")
        check(aside, "color", prefix + "fg")
        check(aside, "borderInlineStartColor", prefix + "border")
        check(aside.querySelector("svg"), "color", prefix + "icon")
        aside.remove()
      }
      probe.remove()
      return failures
    }, tokens)
    assert.deepEqual(failures, [])

    // The contents column lights up its divider beside the current entry.
    const current = page.locator('.right-sidebar-panel a[aria-current="true"]')
    await current.waitFor()
    const mark = await current.evaluate((link, tokens) => {
      const style = getComputedStyle(link)
      const before = getComputedStyle(link, "::before")
      const probe = document.createElement("span")
      document.body.append(probe)
      const color = name => {
        probe.style.color = tokens["docs.toc.item.current." + name]
        return getComputedStyle(probe).color
      }
      const result = {
        border: before.borderInlineStartColor === color("border"),
        text: style.color === color("fg"),
        fullHeight: before.height === style.height,
        onDivider: link.getBoundingClientRect().left + parseFloat(before.left) ===
          link.closest(".right-sidebar-container").getBoundingClientRect().left,
        heavier: Number(style.fontWeight) >
          Number(getComputedStyle(document.querySelector(".right-sidebar-panel a:not([aria-current])")).fontWeight),
      }
      probe.remove()
      return result
    }, tokens)
    assert.deepEqual(mark, { border: true, text: true, fullHeight: true, onDivider: true, heavier: true }, `Current contents entry in ${mode}`)
  }
  // The page opens with a heading. The top entry is current above it, and again after scrolling back.
  const entry = name => page.locator('.right-sidebar-panel a[aria-current="true"]', { hasText: new RegExp("^\\s*" + name) })
  await entry("Overview").waitFor()
  // Starlight drops its heading observers on a resize and rebuilds them 200 ms later, in an idle callback.
  await page.evaluate(() => setTimeout(() => requestIdleCallback(() => { window.headingsWatched = true }), 200))
  await page.waitForFunction(() => window.headingsWatched)
  await page.evaluate(() => document.getElementById("requirements-overview").scrollIntoView())
  await entry("Requirements overview").waitFor()
  await page.evaluate(() => window.scrollTo(0, 0))
  await entry("Overview").waitFor()
  // The contents label is only for screen readers.
  assert.equal(await page.getByRole("navigation", { name: "On this page" }).count(), 1)
  assert.equal(await page.locator(".right-sidebar-panel h2").evaluate(node => getComputedStyle(node).clipPath), "inset(50%)")
  await select.selectOption("auto")
  await page.locator('html[data-mode="light"]').waitFor()

  // The page margins, and every diagram on its own line, at a phone's and a desktop's width.
  const visit = path => page.goto(new URL(path, base).href)
  const fits = () => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)
  const egress = "knowledge/engineering/architecture/workloads/network-egress/"
  const inline = "manual/explanation/workloads/"
  const withDiagrams = readdirSync("dist", { recursive: true })
    .filter(path => path.endsWith("index.html") && readFileSync(join("dist", path), "utf8").includes("data-lightbox"))
    .map(path => path.replace(/index\.html$/, ""))
  assert.ok(withDiagrams.includes(egress), "The page about network egress has a diagram")
  const ratios = []
  for (const path of [inline, ...withDiagrams]) {
    await visit(path)
    for (const [width, padding] of [[390, "24px 16px"], [1440, "64px"]]) {
      await page.setViewportSize({ width, height: 900 })
      const { panel, column, diagrams } = await page.evaluate(() => {
        const content = document.querySelector(".sl-markdown-content")
        const size = node => [node.getBoundingClientRect().width, node.getBoundingClientRect().height]
        return {
          panel: getComputedStyle(content.closest(".content-panel")).padding,
          column: size(content)[0],
          diagrams: [...content.querySelectorAll(":scope > p > .diagram, :scope > p > a[data-lightbox] img, :scope > p > [data-d2-links] > a[data-lightbox] img")]
            .map(node => [...size(node), node.matches("img") ? Number(node.getAttribute("width")) : 624]),
        }
      })
      assert.equal(panel, padding, `Page margins of ${path} at ${width}px`)
      assert.ok(diagrams.length, `${path} has a diagram on its own line`)
      for (const [actual, height, drawn] of diagrams) {
        const expected = Math.min(column, drawn)
        assert.ok(Math.abs(actual - expected) <= 1, `A diagram of ${path} is ${actual}, not ${expected}px wide at ${width}px`)
        ratios.push(actual / height)
      }
    }
  }
  assert.ok(Math.min(...ratios) < 1 && Math.max(...ratios) > 2, "The diagrams include a tall and a wide one")
  await visit(inline)
  for (const width of [390, 1440]) {
    await page.setViewportSize({ width, height: 900 })
    const [frame, drawing] = await page.locator(".diagram").evaluate(node => [node.clientWidth, node.querySelector("svg").getBoundingClientRect().width])
    assert.ok(Math.abs(drawing - 624) <= 1, `The inline diagram is ${drawing}px wide in ${frame}px`)
    assert.ok(await fits(), `Only the inline diagram scrolls sideways at ${width}px`)
  }

  await page.setViewportSize({ width: 390, height: 844 })
  await visit("knowledge/design/components/actions/button/code/")
  assert.ok(await page.locator(".expressive-code .frame").first().evaluate(frame =>
    frame.querySelector(".copy").getBoundingClientRect().top >= frame.querySelector("pre").getBoundingClientRect().bottom),
  "The copy button is below the code on a phone")
  await visit("knowledge/terms/")
  await page.getByRole("searchbox", { name: "Search terms" }).fill("lease")
  await page.locator(".catalog [role=status]").filter({ hasText: /^\d+ of \d+ terms$/ }).waitFor()
  const match = await page.locator(".catalog .best a").first().boundingBox()
  assert.ok(match.y >= 0 && match.y + match.height <= 844, `The first match is on a phone's screen, at ${match.y}px`)
  await visit("knowledge/engineering/requirements/")
  const labelHeights = await page.locator(".catalog fieldset label:not([hidden])").evaluateAll(nodes => nodes.map(node => node.getBoundingClientRect().height))
  assert.ok(labelHeights.length && labelHeights.every(height => height >= 24), `Filter labels are 24px high: ${labelHeights}`)
  await page.setViewportSize({ width: 1024, height: 768 })
  await visit("knowledge/design/cli/waiting-and-progress/")
  assert.ok(await fits(), "Examples fit their columns at 1024px")

  const button = "/knowledge/design/components/actions/button/"
  await page.goto(new URL(button + "code/", base).href)
  assert.equal(await items.last().textContent(), "›Button")
  const tabs = sections.locator("ul > li > a")
  assert.deepEqual(await tabs.evaluateAll(nodes => nodes.map(link =>
    [link.textContent, link.getAttribute("href"), link.getAttribute("aria-current")])), [
    ["Guidelines", button, null],
    ["Code", button + "code/", "page"],
    ["Accessibility", button + "accessibility/", null],
  ])
  assert.deepEqual(await page.evaluate(() => {
    const example = getComputedStyle(document.querySelector(".afakt-example"))
    const frame = document.querySelector(".expressive-code .frame")
    return [getComputedStyle(frame.querySelector("pre")).borderTopLeftRadius, getComputedStyle(frame).boxShadow, example.borderTopLeftRadius]
  }).then(([code, shadow, example]) => [code === example, shadow]), [true, "none"], "Code blocks share the example corner and have no shadow")
  await page.addScriptTag({ content: axe.source })
  for (const width of [390, 1280]) {
    await page.setViewportSize({ width, height: 720 })
    assert.ok(await sections.isVisible())
    assert.ok(await sections.evaluate(node => {
      const band = node.closest(".page-title-band")
      const bounds = band.getBoundingClientRect()
      const strip = node.getBoundingClientRect()
      return strip.top >= band.querySelector("h1").getBoundingClientRect().bottom &&
        strip.left >= bounds.left && strip.right <= bounds.right && strip.bottom <= bounds.bottom &&
        bounds.right <= window.innerWidth
    }), `Page sections fit below the title at ${width}px`)
    assert.ok(await tabs.evaluateAll(links => links.every(link => link.offsetTop === links[0].offsetTop)))
    assert.ok(await tabs.nth(1).evaluate(link => parseFloat(getComputedStyle(link).borderBottomWidth) > 0))
    if (width === 390) {
      assert.ok(await sections.evaluate(node => {
        node.scrollLeft = node.scrollWidth
        return node.scrollLeft > 0 || node.scrollWidth <= node.clientWidth
      }), "Page sections fit or scroll horizontally")
    }
    await checkAccessibility()
  }

  await page.goto(new URL("knowledge/engineering/architecture/06-runtime-view/", base).href)
  for (const mode of ["light", "dark"]) {
    await select.selectOption(mode)
    const source = page.locator("picture[data-d2] source").first()
    const svg = await (await page.request.get(new URL(await source.getAttribute("srcset"), base).href)).text()
    // Every theme class the diagram uses takes its color from the docs diagram tokens.
    const rules = [...svg.matchAll(/\.(fill|stroke)-([A-Z]{1,2}\d)\{\1:([^;}]+)\}/g)]
    for (const property of ["fill", "stroke"]) {
      assert.ok(rules.some(([, used]) => used === property), `${mode} diagram has a ${property} class`)
    }
    for (const [rule, property, slot, color] of rules) {
      assert.equal(color, values[mode]["docs.diagram." + slot.toLowerCase()], `${mode} ${rule}`)
    }
  }

  // The start page shows at once and stays, and its Markdown copy and llms.txt link to the same pages.
  await page.goto(base)
  assert.equal(await page.locator("h1").textContent(), "afakt documentation")
  assert.equal(page.url(), base)
  assert.equal(await page.locator('meta[http-equiv="refresh"]').count(), 0)
  assert.equal(await nav.count(), 0, "The start page has no breadcrumbs")
  await page.addScriptTag({ content: axe.source })
  await checkAccessibility()
  const commands = "/manual/reference/commands/afakt/"
  const destinations = [
    "/manual/explanation/workloads/", "/manual/explanation/workloads/storage/",
    "/manual/guides/workloads/take-work-out/",
    ...["afakt-workload.1", "afakt-workload-run.1", "afakt-workload-exec.1"].map(name => `${commands}${name}/`),
    ...["afakt.1", "afakt-server.1", "afakt-worker.1", "afakt-secret.1", "afakt-config.1", "afakt.toml.5"].map(name => `${commands}${name}/`),
    "/manual/reference/commands/afaktup/afaktup.1/",
    "/knowledge/terms/", "/knowledge/engineering/faults/", "/knowledge/engineering/rules/",
    "/knowledge/engineering/architecture/", "/knowledge/engineering/architecture/workloads/", "/knowledge/design/",
  ]
  const get = async path => {
    const response = await page.request.get(new URL(path, base).href)
    assert.ok(response.ok(), path)
    return response.text()
  }
  const startPage = await get("/")
  const linked = {
    "/": await page.locator(".sl-markdown-content dt a").evaluateAll(links => links.map(link => link.getAttribute("href"))),
  }
  for (const copy of ["/index.md", "/llms.txt"]) {
    linked[copy] = [...(await get(copy)).matchAll(/^- \[[^\]]+\]\(([^)]+)\): \S/gm)].map(([, url]) => url)
  }
  for (const [from, paths] of Object.entries(linked)) {
    assert.deepEqual(paths, destinations.map(path => from === "/" ? path : `${path}index.md`), from)
    // The preview server answers with the start page when a page doesn't exist.
    for (const path of paths) assert.notEqual(await get(path), startPage, `${from} links to ${path}`)
  }
  assert.match(await get("/llms.txt"), /^# afakt documentation\n\n> \S.+\n\n## Workloads\n\n- \[/)
  const order = ["afakt secret", "afakt version", "afakt.toml", "afaktup", "afaktup version"]
  const names = await page.locator('#starlight__sidebar a[href^="/manual/reference/commands/"]').allTextContents()
  assert.deepEqual(names.map(name => name.trim()).filter(name => order.includes(name)), order)

  // The current entry of the sidebar and of the contents list is in view, and only the list scrolls for it.
  const reader = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  reader.on("pageerror", error => errors.push(error.message))
  const inView = (list, entry) => reader.waitForFunction(([list, entry]) => {
    const outer = document.querySelector(list).getBoundingClientRect()
    const inner = document.querySelector(`${list} ${entry}`)?.getBoundingClientRect()
    return inner?.height > 0 && inner.top >= outer.top && inner.bottom <= Math.min(outer.bottom, window.innerHeight)
  }, [list, entry], { timeout: 5000 })
  const sidebar = ["#starlight__sidebar", '[aria-current="page"]']
  const long = new URL("knowledge/engineering/architecture/workloads/vm-control-api/", base).href
  const toEnd = () => reader.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  await reader.goto(long)
  await inView(...sidebar)
  assert.equal(await reader.evaluate(() => window.scrollY), 0, "The page doesn't move on load")
  await toEnd()
  await reader.waitForFunction(() => document.querySelector(".right-sidebar").scrollTop > 0)
  await inView(".right-sidebar", 'starlight-toc [aria-current="true"]')

  // A group that the reader closes stays closed, until a page inside it loads.
  const group = reader.locator("#starlight__sidebar details", { has: reader.locator(`a[href="${new URL(long).pathname}"]`) }).last()
  const isOpen = () => group.evaluate(node => node.open)
  await group.locator(":scope > summary").click()
  await reader.evaluate(() => window.scrollTo(0, 0))
  await reader.locator('starlight-toc a[href="#_top"][aria-current="true"]').waitFor()
  assert.equal(await isOpen(), false, "The reader's closed group stays closed")
  await reader.reload()
  await inView(...sidebar)
  assert.equal(await isOpen(), true, "A reload opens the group of the current page")
  await reader.goto(new URL("knowledge/engineering/architecture/01-introduction-and-goals/", base).href)
  await inView(...sidebar)
  assert.equal(await isOpen(), false, "Another page leaves the closed group alone")
  await reader.goto(long)
  await inView(...sidebar)

  await reader.setViewportSize({ width: 390, height: 844 })
  await reader.goto(long)
  await reader.locator("button.sl-menu-button").click()
  await inView(...sidebar)
  await reader.keyboard.press("Escape")
  await reader.locator(".main-frame:not([inert])").waitFor()
  await toEnd()
  await reader.locator('mobile-starlight-toc a[aria-current="true"]:not([href="#_top"])').waitFor({ state: "attached" })
  await reader.locator("#starlight__mobile-toc > summary").click()
  await inView("mobile-starlight-toc .dropdown", '[aria-current="true"]')

  // The sidebar marks an unfinished architecture page with a ring on the line of its group, and with words for screen readers.
  const marker = await browser.newPage()
  marker.on("pageerror", error => errors.push(error.message))
  for (const [width, height] of [[1440, 900], [390, 844]]) {
    await marker.setViewportSize({ width, height })
    await marker.goto(new URL(overview, base).href)
    if (width < 800) await marker.locator("button.sl-menu-button").click()
    await marker.locator("#starlight__sidebar details").evaluateAll(all => all.forEach(node => { node.open = true }))
    const marked = marker.locator("#starlight__sidebar a:has(> .page-mark)")
    const found = await marked.evaluateAll(links => links.map(link => ({
      href: link.getAttribute("href"),
      label: link.querySelector("span").textContent.trim(),
      word: link.querySelector(".page-mark").textContent.trim(),
    })))
    // One link for each status, as long as a page has it.
    for (const { href, label } of new Map(found.map(link => [link.word, link])).values()) {
      const word = await marker.evaluate(async href => new DOMParser()
        .parseFromString(await (await fetch(href)).text(), "text/html").querySelector(".page-status-badge").textContent, href)
      const link = marker.locator(`#starlight__sidebar a[href="${href}"]`)
      assert.equal(await link.and(marker.getByRole("link", { name: `${label} ${word}`, exact: true })).count(), 1, `${href} has the name "${label} ${word}" at ${width}px`)
      const ring = await link.evaluate(link => {
        const mark = link.querySelector(".page-mark")
        const box = mark.getBoundingClientRect()
        const style = getComputedStyle(mark, "::before")
        const item = link.closest("li")
        return {
          size: [box.width, parseFloat(style.width), parseFloat(style.height)],
          border: parseFloat(style.borderTopWidth) > 0 && style.borderTopStyle === "solid",
          visible: ![style.backgroundColor, "rgba(0, 0, 0, 0)"].includes(style.borderTopColor),
          offLine: Math.abs(box.left + box.width / 2 - item.getBoundingClientRect().left - item.clientLeft / 2),
          line: item.clientLeft > 0,
          before: box.right <= link.getBoundingClientRect().left,
        }
      })
      assert.ok(ring.offLine < 0.5, `The ring of ${href} is ${ring.offLine}px beside the line at ${width}px`)
      delete ring.offLine
      assert.deepEqual(ring, { size: [8, 8, 8], border: true, visible: true, line: true, before: true }, `Ring of ${href} at ${width}px`)
    }
    const taller = await marked.evaluateAll(links => {
      const heights = links.map(link => link.getBoundingClientRect().height)
      links.forEach(link => link.querySelector(".page-mark").remove())
      return links.filter((link, index) => heights[index] > link.getBoundingClientRect().height).map(link => link.textContent.trim())
    })
    assert.deepEqual(taller, [], `Labels that a mark makes taller at ${width}px`)
  }

  // After the reply, only the service sees the late write.
  await reader.goto(new URL("knowledge/engineering/architecture/workflow-engine/computational-model/", base).href)
  const example = reader.getByRole("group", { name: "Choose a point in the example" })
  await example.getByRole("radio", { name: "3. Reply" }).check()
  const observations = example.locator("dl:visible dd")
  const reply = await observations.allTextContents()
  assert.deepEqual(reply.slice(1), ["Received A", "No write from B"])
  await reader.keyboard.press("ArrowRight")
  assert.deepEqual(await observations.allTextContents(), [reply[0], "Received A", "B's write committed"])

  // Browsers keep a file for a year, so its name has to change with its contents. Expressive Code's hashes are shorter.
  assert.match(readFileSync("dist/_headers", "utf8"), /^\/_astro\/\*\n {2}Cache-Control: public, max-age=31536000, immutable$/m)
  const unhashed = readdirSync("dist/_astro", { recursive: true, withFileTypes: true }).filter(entry => entry.isFile()).map(entry => entry.name).filter(name => !/\.[\w-]{8}(_\w+)?\.\w+$|^ec\.\w{5}\.\w+$/.test(name))
  assert.deepEqual(unhashed, [])
  assert.deepEqual(errors, [], "Pages load without script errors")
} finally {
  await browser.close()
  await server.close()
}
