// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { join } from "node:path"
import { pathToFileURL } from "node:url"
import values from "@afakt/tokens/values.json" with { type: "json" }
import { preview } from "vite"

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import("playwright")
const server = await preview({ build: { outDir: "dist" }, preview: { port: 0, host: "127.0.0.1" } })

// Pin each exception to the winning selector, property and literal (or computed
// result for variable expressions). Group matching edges and gap axes.
const exceptions = {
  // The page fills the viewport and clears the fixed header and mobile contents bar.
  ".page": { "min-height": "100vh" },
  ".main-frame": { padding: "88px" },
  "[data-has-sidebar] .header": { padding: "88px" },
  ".sl-container": { width: "208px", "max-width": "220px" }, // Sidebar tracks available columns.
  main: { padding: "21.6px" }, // Bottom clearance scales with viewport height.
  // Keep the clipped accessible labels in the accessibility tree.
  ".sr-only": { width: "1px", height: "1px", margin: "-1px" },
  svg: { width: "1em", height: "1em" }, // Icons follow the surrounding type size.
  // Equal negative margins and padding expand the title hit area without shifting it.
  ".title-wrapper": { padding: "0.25rem", margin: "-0.25rem" },
  ".right-group, .social-icons": { gap: "1rem" }, // Header link separation.
  button: { padding: "0.5rem" }, // Keep the mobile menu touch target.
  // Preserve the native theme select's measured label width and overlaid icons.
  label: { gap: "0.25rem" },
  select: { padding: "26px", margin: "-8px", width: ["103.5px", "116px"] },
  // Keep mobile preferences and nested sidebar groups distinct at both widths.
  ".mobile-preferences": { "column-gap": "1rem", padding: "0.5rem" },
  ".sidebar-content": { gap: "1rem" },
  ".top-level > li + li": { margin: ["0.5rem", "0.75rem"] },
  ".right-sidebar": { margin: "-1px" }, // Overlap the divider, so the current entry's mark covers it.
  // Contents controls need room for the current heading, caret and inset focus ring.
  ".right-sidebar-panel h2": { margin: "0.5rem" },
  a: { padding: "0.25rem" },
  summary: { padding: ["0.5rem", "1rem"], gap: "0.5rem", "outline-offset": "-4px" },
  ".toggle": { padding: ["0.5rem", "0.75rem"], gap: "1rem", "line-height": "1" },
  // Keep heading permalinks aligned to the text at both heading sizes.
  ".sl-markdown-content .sl-heading-wrapper": { "line-height": "1.2" },
  ".sl-markdown-content .sl-heading-wrapper > :first-child:not([hidden])": { padding: ["30.17px", "34.48px"] },
  ".sl-markdown-content .sl-anchor-link": { margin: ["-23.17px", "-26.48px"] },
  ".sl-markdown-content .sl-anchor-icon > svg": { width: ["23.17px", "26.48px"] },
  // Retain the compact list rhythm, inline code baseline and table cell gutters.
  ".sl-markdown-content li + li:not(:where(.not-content *))": { margin: "0.25rem" },
  ".sl-markdown-content code:not(:where(.not-content *))": { margin: "-0.125rem" },
  ".sl-markdown-content :is(th, td):not(:where(.not-content *))": { padding: ["0.5rem", "1rem"] },
  ".meta": { "column-gap": "3rem", "row-gap": "0.75rem", margin: "3rem" }, // Separate footer metadata.
  // The search overlay reserves space for results and keeps viewport gutters.
  "button[data-open-modal]": { "max-width": "22rem", height: "2.5rem", gap: "0.5rem" },
  dialog: { margin: "4rem", width: "90%", "max-width": "40rem", "min-height": "15rem", "max-height": "calc(100% - 8rem)" },
  ".dialog-frame": { padding: ["1rem", "1.5rem"], gap: "1rem" },
  // Pagefind scales the field, icon and cancel controls together.
  "button[data-close-modal]": { padding: "0.25rem", height: "51.2px" },
  "#starlight__search .pagefind-ui__search-input": { width: "calc(100% - 80px)", "font-weight": "400" },
  ".pagefind-ui__search-input": { height: "51.2px", padding: ["43.2px", "56px"] },
  ".pagefind-ui__search-clear": { height: "46.4px" },
  // Copy controls share space with the code gutter and line indentation.
  ".expressive-code .copy": { gap: "0.25rem" },
  ".expressive-code .copy button": { width: "2rem", height: "2rem" },
  ".expressive-code .ec-line .code": { padding: "14.5px" },
  // The live example demonstrates the UI package's own button tokens.
  ".btn, :scope.afakt-portal.btn": { padding: "7px" },
  '.btn[data-primary="true"], :scope.afakt-portal.btn[data-primary="true"]': { "font-weight": "700" },
}

function audit({ tokens, exceptions }) {
  // Let Chromium cascade a non-inheriting rule number beside each longhand.
  // Map logical edges to their physical counterparts for these LTR pages.
  const foundations = [
    /^(min-|max-)?(width|height)$/,
    /^(margin|padding)-\w+$|^(column|row)-gap$/,
    /^font-(size|weight|family)$|^(line-height|letter-spacing)$/,
    /^border-(?!image).*(radius|width|color)$|^outline-(width|offset|color)$/,
    /^(.*-)?color$|^(fill|stroke|stroke-width)$/,
    /^(animation|transition)-(duration|delay|timing-function)$/,
  ]
  const properties = new Set()
  const rules = [null]
  function mark(list) {
    for (const rule of list) {
      if (rule.selectorText) {
        const style = rule.style
        for (const name of [...style]) {
          if (name.startsWith("--")) continue
          const prop = name.replace("inline-size", "width").replace("block-size", "height")
            .replace("inline-start", "left").replace("inline-end", "right")
            .replace("block-start", "top").replace("block-end", "bottom")
          if (!foundations.some(pattern => pattern.test(prop))) continue
          const marker = "--audit-" + prop
          if (!properties.has(prop)) {
            if (!window.cascadeMarkers.has(prop)) {
              CSS.registerProperty({ name: marker, syntax: "*", inherits: false })
              window.cascadeMarkers.add(prop)
            }
            properties.add(prop)
          }
          const id = rules.push([rule.selectorText, style.getPropertyValue(name)]) - 1
          style.setProperty(marker, String(id), style.getPropertyPriority(name))
        }
      }
      if (rule.cssRules) mark(rule.cssRules)
    }
  }
  window.cascadeMarkers ??= new Set()
  for (const sheet of document.styleSheets) mark(sheet.cssRules)

  const probe = document.createElement("div")
  probe.style.transitionProperty = "none"
  document.body.append(probe)
  const allowed = new Set()
  for (const token of new Set(tokens)) {
    for (const property of ["margin-left", "color", "font-weight", "font-family", "line-height", "transition-duration", "transition-timing-function"]) {
      if (!CSS.supports(property, token)) continue
      probe.style.setProperty(property, token, "important")
      allowed.add(probe.computedStyleMap().get(property).toString())
    }
  }
  probe.remove()
  const misses = new Map()
  for (const el of document.querySelectorAll("*")) {
    if (!el.checkVisibility()) continue
    const style = el.computedStyleMap()
    for (const prop of properties) {
      const rule = rules[style.get("--audit-" + prop)?.toString()]
      if (!rule) continue
      const [selector, source] = rule
      if (/^(inherit|currentcolor|revert|unset|initial)$/.test(source)) continue
      if (/^(border|outline)-.*width$/.test(prop) && style.get(prop.replace(/-width$/, "-style"))?.toString() === "none") continue
      const value = style.getAll(prop).join(", ")
      // Resets and intrinsic sizing don't set a foundation value.
      if (/^(0px|0s|normal|none|auto|max-content|initial|transparent|rgba\(0, 0, 0, 0\)|100%)$/.test(value)) continue
      // A winning literal is still a regression when it coincides with a token.
      // CSSOM returns an empty longhand for a shorthand containing a variable.
      const literal = source && !source.includes("var(")
      if (!literal && allowed.has(value)) continue
      // Starlight appends the system stack, which the theme also sets to the token.
      if (prop === "font-family" && [...allowed].some(font => value === font + ", " + font)) continue
      // Expressive Code syntax colors come from the editor palette, via inline variables.
      if (selector.includes(".expressive-code") && el.matches(".ec-line span[style]") &&
          (prop === "color" || prop === "text-decoration-color") && !literal &&
          ["rgb(32, 60, 37)", "rgb(13, 61, 56)", "rgb(194, 240, 194)", "rgb(173, 240, 221)"].includes(value)) continue
      const stable = selector.replaceAll(/\[data-astro-cid-[\w-]+\]|\.svelte-[\w-]+/g, "")
        .split(", .sl-markdown-content dt + dt")[0]
      const entry = exceptions[stable]
      const group = prop.replace(/^(padding|margin)-\w+$/, "$1").replace(/^(row|column)-gap$/, "gap")
      if ([entry?.[prop], entry?.[group]].flat().includes(literal ? source : value)) continue
      const key = [selector, prop, source, value].join(" | ")
      misses.set(key, el.localName + [...el.classList].map(c => "." + c).join(""))
    }
  }
  return [...misses]
}

const browser = await chromium.launch()
try {
  const misses = new Map()
  for (const mode of ["light", "dark"]) {
    const tokens = Object.entries(values[mode]).filter(([key]) => key.startsWith("docs."))
      .flatMap(([, value]) => typeof value === "object" ? Object.values(value) : value)
    const page = await browser.newPage({ colorScheme: mode })
    for (const width of [390, 1280]) {
      await page.setViewportSize({ width, height: 720 })
      for (const path of ["knowledge/terms/", "knowledge/terms/vm-image/", "knowledge/engineering/architecture/01-introduction-and-goals/", "knowledge/design/components/actions/button/code/"]) {
        const response = await page.goto(new URL(path, server.resolvedUrls.local[0]).href)
        assert.ok(response.ok(), path)
        if (path.endsWith("/code/")) await page.locator(".expressive-code pre").first().waitFor()
        await page.evaluate(() => document.fonts.ready)
        await page.locator('html[data-mode="' + mode + '"]').waitFor()
        async function check() {
          for (const [key, el] of await page.evaluate(audit, { tokens, exceptions })) {
            misses.set(key, [el, mode, width, path].join(" "))
          }
        }
        await check()
        if (width === 390) {
          await page.locator("button.sl-menu-button").click()
          await page.locator("#starlight__sidebar:popover-open").waitFor()
          await check()
          await page.keyboard.press("Escape")
          await page.locator(".main-frame:not([inert])").waitFor()
        }
        // Starlight sets up Pagefind when the page goes idle. Opening search before then leaves the dialog empty.
        await page.locator("#starlight__search .pagefind-ui__search-input").waitFor({ state: "attached" })
        await page.keyboard.press("Control+k")
        await page.locator("dialog[open] .pagefind-ui__search-input").waitFor()
        await check()
      }
    }
    await page.close()
  }
  for (const [key, detail] of misses) console.log("MISS", key, detail)
  assert.equal(misses.size, 0, "Winning declarations outside the docs tokens and allowlist")
} finally {
  await browser.close()
  await server.close()
}
