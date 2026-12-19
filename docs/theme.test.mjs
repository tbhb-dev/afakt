// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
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
  await page.goto(new URL("contributing/architecture/01-introduction-and-goals/", base).href)
  // Sidebar groups start collapsed, except the ones that hold the current page.
  const groups = await page.locator("#starlight__sidebar details").evaluateAll(all =>
    all.map(d => ({ open: d.open, current: !!d.querySelector('[aria-current="page"]') })))
  assert.ok(groups.length > 2, "Sidebar has groups")
  assert.deepEqual(groups.filter(g => g.open !== g.current), [], "Only groups holding the current page are open")
  const nav = page.getByRole("navigation", { name: "Breadcrumbs" })
  const items = nav.locator("ol > li")
  const labels = ["Contributing", "Architecture", "Introduction and goals"]
  // Contributing has no index. Its first page is the Architecture overview.
  const overview = "/contributing/architecture/"
  assert.deepEqual(await items.allTextContents(), [labels[0], "›" + labels[1], "›" + labels[2]])
  assert.equal(await nav.locator('span[aria-hidden="true"]').count(), 2)
  const links = await nav.getByRole("link").evaluateAll(nodes =>
    nodes.map(link => [link.textContent, link.getAttribute("href")]))
  assert.deepEqual(links, [[labels[0], overview], [labels[1], overview]])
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
      item: index === 2 ? new URL(page.url()).pathname : overview,
    })),
  })
  await page.addScriptTag({ content: axe.source })
  async function checkAccessibility() {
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
    // Search sits at the top of the sidebar, which narrow layouts show in the menu.
    const menu = page.locator("button.sl-menu-button")
    const narrow = await menu.isVisible()
    if (narrow) await menu.click()
    const search = page.locator(".sidebar-search site-search").getByRole("button", { name: /^Search\s*(Ctrl|⌘)\s*K$/i })
    assert.equal(await search.count(), 1, `Search label and shortcut at ${width}px`)
    if (narrow) await menu.click()

    const dialog = page.locator(".sidebar-search dialog")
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
  }
  await select.selectOption("auto")
  await page.locator('html[data-mode="light"]').waitFor()

  await page.goto(new URL("contributing/architecture/06-runtime-view/", base).href)
  for (const mode of ["light", "dark"]) {
    await select.selectOption(mode)
    const source = page.locator("picture[data-d2] source").first()
    const svg = await (await page.request.get(new URL(await source.getAttribute("srcset"), base).href)).text()
    for (const [property, slot] of [["fill", "B6"], ["stroke", "B1"]]) {
      const color = values[mode]["docs.diagram." + slot.toLowerCase()]
      assert.ok(svg.includes(`.${property}-${slot}{${property}:${color}}`), mode + " " + property)
    }
  }
  assert.deepEqual(errors, [], "Pages load without script errors")
} finally {
  await browser.close()
  await server.close()
}
