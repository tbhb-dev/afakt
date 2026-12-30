// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { mkdtempSync, readFileSync, readdirSync, writeFileSync } from "node:fs"
import { join } from "node:path"
import { pathToFileURL } from "node:url"
import { assemble } from "@afakt/starlight-d2/assemble"
import lightbox from "@afakt/starlight-lightbox"
import { light, dark } from "@afakt/tokens/values"
import axe from "axe-core"
import { parse, parseFragment, serialize } from "parse5"
import { preview } from "vite"
import { fixtureSite } from "./diagram-fixture.mjs"

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import("playwright")
const server = await preview({ build: { outDir: "dist" }, preview: { host: "127.0.0.1" } })
// Use the first page, in path order, with two or more D2 diagrams, so the viewer can page between them.
const target = readdirSync("dist", { recursive: true })
  .filter(path => path.endsWith("index.html")).sort()
  .find(path => readFileSync(join("dist", path), "utf8").split("<picture data-d2").length > 2)
assert.ok(target, "A page has two enlargeable diagrams")
const url = new URL(target.replace(/index\.html$/, ""), server.resolvedUrls.local[0]).href
const browser = await chromium.launch()
try {
  const plain = await browser.newPage({ javaScriptEnabled: false })
  await plain.goto(url)
  const links = plain.locator("a[data-lightbox]:has(picture[data-d2])")
  assert.ok(await links.count() >= 2,
    "The preview serves at least two linked D2 diagrams without JavaScript")
  const link = links.first()
  assert.equal(await link.getAttribute("href"), await link.locator("source").getAttribute("srcset"))
  await link.click()
  assert.match(plain.url(), /\.svg$/)
  await plain.close()

  for (const [colorScheme, values] of Object.entries({ light, dark })) {
    const page = await browser.newPage({
      colorScheme: colorScheme === "light" ? "dark" : "light",
      reducedMotion: "reduce",
      hasTouch: true,
    })
    await page.addInitScript(mode => localStorage.setItem("starlight-theme", mode), colorScheme)
    await page.goto(url)
    await page.locator(`html[data-theme="${colorScheme}"]`).waitFor()
    // Start from the first D2 diagram, so other images on the page can't shift the paging.
    const diagrams = page.locator("a[data-lightbox]:has(picture[data-d2])")
    const first = diagrams.first()
    // The viewer shows the second diagram's alt text after paging forward.
    const alts = diagrams.locator("img")
    const second = await alts.nth(1).getAttribute("alt")
    assert.notEqual(second, await alts.first().getAttribute("alt"), "The first two diagrams have different alt text")
    const dialog = page.getByRole("dialog", { name: "Image viewer" })
    const image = dialog.locator("img")
    const button = name => dialog.getByRole("button", { name, exact: true })
    const focused = locator => locator.evaluate(node => node === document.activeElement)
    const box = () => image.boundingBox()
    const key = value => page.keyboard.press(value)
    await first.press("Enter")
    await dialog.waitFor()
    assert.equal(await dialog.evaluate(node => getComputedStyle(node).display), "grid")
    assert.ok(await focused(button("Close")))
    // Let Chromium normalize token colors (including alpha) and durations to computed CSS.
    const expected = await page.evaluate(tokens => {
      const probe = document.body.appendChild(document.createElement("span"))
      probe.style.transitionProperty = "none"
      const color = name => {
        probe.style.color = tokens["docs." + name]
        return getComputedStyle(probe).color
      }
      probe.style.transitionDuration = tokens["docs.lightbox.motion"]
      const styles = {
        background: color("page.bg"),
        text: color("text.default"),
        backdrop: color("lightbox.backdrop"),
        control: color("lightbox.control.bg"),
        foreground: color("lightbox.control.fg"),
        border: color("lightbox.control.border"),
        hover: color("lightbox.control.hover.bg"),
        duration: getComputedStyle(probe).transitionDuration,
      }
      probe.remove()
      return styles
    }, values)
    const close = button("Close")
    assert.equal(await dialog.evaluate(node => getComputedStyle(node).backgroundColor), expected.background)
    assert.equal(await dialog.evaluate(node => getComputedStyle(node).color), expected.text)
    assert.equal(await dialog.evaluate(node => getComputedStyle(node, "::backdrop").backgroundColor), expected.backdrop)
    const style = property => close.evaluate((node, key) => getComputedStyle(node)[key], property)
    assert.equal(await style("backgroundColor"), expected.control)
    assert.equal(await style("color"), expected.foreground)
    assert.equal(await style("borderTopColor"), expected.border)
    assert.equal(await style("transitionDuration"), "0s")
    await close.hover()
    assert.equal(await style("backgroundColor"), expected.hover)
    await page.emulateMedia({ reducedMotion: "no-preference" })
    assert.equal(await style("transitionProperty"), "background-color")
    assert.equal(await style("transitionDuration"), expected.duration)
    await page.emulateMedia({ reducedMotion: "reduce" })
    await image.evaluate(node => node.decode())
    const src = await image.getAttribute("src")
    assert.ok(src.includes("-" + colorScheme + ".") && src.endsWith(".svg"))
    await page.addScriptTag({ content: axe.source })
    assert.deepEqual(await dialog.evaluate(async node => (await window.axe.run(node)).violations), [])

    const fit = await box()
    await key("+")
    await key("+")
    const large = await box()
    assert.ok(large.width > fit.width)
    assert.equal(await image.getAttribute("src"), src)
    await key("ArrowRight")
    await key("ArrowDown")
    const moved = await box()
    assert.ok(moved.x < large.x || moved.y < large.y)
    await key("-")
    assert.ok((await box()).width < large.width)
    await key("0")
    assert.equal((await box()).width, fit.width)
    await key("PageDown")
    assert.ok((await dialog.textContent()).includes(second))
    await key("PageUp")
    assert.equal(await image.getAttribute("src"), src)
    await key("Escape")
    await dialog.waitFor({ state: "hidden" })
    assert.ok(await focused(first))

    await first.press("Space")
    await button("Close").click()
    await first.click()
    await image.hover()
    await page.mouse.wheel(0, -500)
    await page.waitForFunction(width => document.querySelector(".afakt-lightbox img").width > width, fit.width + 1)
    const before = await box()
    const { width, height } = page.viewportSize()
    const x = width / 2
    const y = height / 2
    await page.mouse.move(x, y)
    await page.mouse.down()
    await page.mouse.move(x + 40, y + 40, { steps: 5 })
    await page.mouse.up()
    const after = await box()
    assert.ok(after.x > before.x || after.y > before.y)
    await button("Reset").click()

    const session = await page.context().newCDPSession(page)
    const touch = (type, touchPoints) => session.send("Input.dispatchTouchEvent", { type, touchPoints })
    await touch("touchStart", [{ x: x - 20, y }, { x: x + 20, y }])
    await touch("touchMove", [{ x: x - 60, y }, { x: x + 60, y }])
    await touch("touchEnd", [])
    assert.ok((await box()).width > fit.width)
    await button("Next").click()
    assert.ok((await dialog.textContent()).includes(second))
    await button("Previous").click()
    assert.equal(await image.getAttribute("src"), src)
    await page.mouse.click(1, 1)
    await dialog.waitFor({ state: "hidden" })
    assert.ok(await focused(first))
    await page.close()
  }
  // An enlarged tall diagram is never smaller than on the page. It opens at its top, and zooming out shows all of it.
  for (const width of [390, 1440]) {
    const page = await browser.newPage({ viewport: { width, height: 900 }, reducedMotion: "reduce" })
    await page.goto(new URL("knowledge/engineering/architecture/workloads/network-egress/", server.resolvedUrls.local[0]).href)
    const link = page.locator("a[data-lightbox]").first()
    const inPage = await link.locator("img").boundingBox()
    await link.click()
    const stage = page.locator(".afakt-lightbox div")
    const image = stage.locator("img")
    await image.evaluate(node => node.decode())
    const frame = await stage.boundingBox()
    const large = await image.boundingBox()
    assert.ok(large.width >= inPage.width - 4, `Enlarged from ${inPage.width} to ${large.width}px at ${width}px`)
    assert.ok(large.y >= frame.y - 4, `The top of the diagram shows at ${width}px`)
    for (let i = 0; i < 9; i++) await page.keyboard.press("-")
    const whole = await image.boundingBox()
    assert.ok(whole.x >= frame.x - 4 && whole.y >= frame.y - 4 &&
      whole.x + whole.width <= frame.x + frame.width + 4 && whole.y + whole.height <= frame.y + frame.height + 4,
    `Zooming out shows the whole diagram at ${width}px`)
    await page.close()
  }
  // Paging from a wide diagram back to a tall one shows its top, too.
  const paged = await browser.newPage({ viewport: { width: 1440, height: 844 }, reducedMotion: "reduce" })
  await paged.goto(new URL("knowledge/engineering/architecture/workloads/scheduling/", server.resolvedUrls.local[0]).href)
  await paged.locator("a[data-lightbox]").first().click()
  const picture = paged.locator(".afakt-lightbox img")
  for (const key of ["PageDown", "PageUp"]) {
    await picture.evaluate(node => node.decode())
    await paged.keyboard.press(key)
  }
  await picture.evaluate(node => node.decode())
  const [picked, view] = [await picture.boundingBox(), await paged.locator(".afakt-lightbox div").boundingBox()]
  assert.ok(picked.height > view.height, "The first diagram is taller than the window")
  assert.ok(Math.abs(picked.y - view.y) <= 4, "Paging back to a tall diagram shows its top")
  await paged.close()
  await linkedDiagram(browser, url)
} finally {
  await browser.close()
  await server.close()
}

// The page of a built diagram, with a fixture diagram that has a link in place of its text.
// It goes through the steps of the site's build: the plugin, the picture and the viewer's link.
async function linkedPage(shell) {
  const site = await fixtureSite({
    "page.md": "```d2\ndirection: right\nok: Running\nfault: Stopped {shape: hexagon; link: ./fault.md}\nok -> fault\n```\n",
    "fault.md": "---\ntitle: Installation unreadable\n---\n",
  })
  const body = parseFragment(await site.render("page.md"))
  // Astro gives the picture's image the size of the diagram.
  let size
  const embed = node => {
    const image = node.attrs?.find(attr => attr.name === "__astro_image_")
    if (image) {
      const { src, alt } = JSON.parse(image.value)
      const data = readFileSync(join(site.at(""), src))
      const type = src.endsWith(".svg") ? "svg+xml" : "png"
      node.attrs = [{ name: "src", value: `data:image/${type};base64,${data.toString("base64")}` }, { name: "alt", value: alt }]
      size ??= data.toString().match(/viewBox="0 0 (\d+) (\d+)"/)
      node.attrs.push({ name: "width", value: size[1] }, { name: "height", value: size[2] })
    }
    node.childNodes?.forEach(embed)
  }
  embed(body)
  assemble(body)
  const page = parse(shell)
  const fill = node => {
    if (node.attrs?.some(attr => attr.name === "class" && attr.value.split(" ").includes("sl-markdown-content"))) {
      node.childNodes = body.childNodes
      body.childNodes.forEach(child => child.parentNode = node)
    } else node.childNodes?.forEach(fill)
  }
  fill(page)
  const folder = mkdtempSync(join(process.env.TEST_TMPDIR, "page-"))
  writeFileSync(join(folder, "index.html"), serialize(page))
  let integration
  lightbox.hooks["config:setup"]({ addIntegration: added => integration = added, updateConfig() {}, config: {} })
  await integration.hooks["astro:build:done"]({ dir: pathToFileURL(folder + "/") })
  return readFileSync(join(folder, "index.html"), "utf8")
}

async function linkedDiagram(browser, built) {
  const html = await linkedPage(readFileSync(join("dist", new URL(built).pathname, "index.html"), "utf8"))
  const base = new URL(built).origin
  for (const width of [390, 1440]) {
    const page = await browser.newPage({ viewport: { width, height: 900 }, reducedMotion: "reduce" })
    await page.route(base + "/linked-diagram/", route => route.fulfill({ contentType: "text/html", body: html }))
    await page.route(base + "/fault/", route => route.fulfill({ contentType: "text/html", body: "<h1>The fault</h1>" }))
    await page.goto(base + "/linked-diagram/")
    const link = page.getByRole("link", { name: "Stopped: Installation unreadable" })
    const viewer = page.locator("a[data-lightbox]")
    assert.equal(await viewer.locator("[aria-label^=Stopped]").count(), 0, "The link is outside the viewer's link")
    // The script of the page has run once the viewer's link is a button.
    await page.locator("a[data-lightbox][role=button]").waitFor()
    // The hexagon is at the right end of the diagram, at half its height.
    const picture = await viewer.locator("img").boundingBox()
    const box = await link.boundingBox()
    assert.ok(box.x > picture.x + picture.width / 2 && box.x + box.width <= picture.x + picture.width + 1 &&
      box.y >= picture.y - 1 && box.y + box.height <= picture.y + picture.height + 1, `The link is on its box at ${width}px`)
    await page.addScriptTag({ content: axe.source })
    assert.deepEqual(await page.evaluate(async () =>
      (await window.axe.run(".sl-markdown-content")).violations.map(violation => violation.id)), [])
    // A click elsewhere opens the viewer.
    await page.mouse.click(picture.x + picture.width / 10, picture.y + picture.height / 2)
    const dialog = page.getByRole("dialog", { name: "Image viewer" })
    await dialog.waitFor()
    await page.keyboard.press("Escape")
    await dialog.waitFor({ state: "hidden" })
    // The viewer gives the focus back to its link, and the box's link is next.
    await page.waitForFunction(() => document.activeElement.matches("a[data-lightbox]"))
    await page.keyboard.press("Tab")
    assert.ok(await link.evaluate(node => node === document.activeElement))
    await page.keyboard.press("Enter")
    await page.waitForURL(base + "/fault/")
    await page.goBack()
    await link.click()
    await page.waitForURL(base + "/fault/")
    await page.close()
  }
}
