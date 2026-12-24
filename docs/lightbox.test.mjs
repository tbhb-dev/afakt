// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { readFileSync, readdirSync } from "node:fs"
import { join } from "node:path"
import { pathToFileURL } from "node:url"
import { light, dark } from "@afakt/tokens/values"
import axe from "axe-core"
import { preview } from "vite"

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
  await paged.goto(new URL("knowledge/engineering/architecture/workloads/vm-disks/", server.resolvedUrls.local[0]).href)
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
} finally {
  await browser.close()
  await server.close()
}
