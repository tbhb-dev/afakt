// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { light, dark } from "@afakt/tokens/values"
import expressiveCode from "./code.mjs"

// Composite typography tokens expose individual fields in the resolved values.
function typography(values) {
  const text = name => values["docs.text." + name]
  const headings = ["h1", "h2", "h3", "h4", "h5"]
  const sizes = suffix => headings.map(name =>
    `--sl-text-${name}: ${text(name + suffix).fontSize};`).join("\n")
  const fonts = suffix => headings.map(name =>
    `:is(main, .page-title-band) ${name} { font: var(--afakt-docs-text-${name}${suffix}); }`).join("\n")
  return `:root {
    --sl-font-system: ${text("body").fontFamily};
    --sl-font-system-mono: ${text("code").fontFamily};
    --sl-font: ${text("body").fontFamily};
    --sl-font-mono: ${text("code").fontFamily};
    --sl-text-2xs: ${text("code-small").fontSize};
    --sl-text-xs: ${text("body-small").fontSize};
    --sl-text-sm: ${text("body-small").fontSize};
    --sl-text-base: ${text("body").fontSize};
    --sl-text-body: ${text("body").fontSize};
    --sl-text-body-sm: ${text("body-small").fontSize};
    --sl-text-code: ${text("code").fontSize};
    --sl-text-code-sm: ${text("code-small").fontSize};
    --sl-line-height: ${text("body").lineHeight};
    --sl-text-lg: ${text("h5").fontSize};
    --sl-text-xl: ${text("h4").fontSize};
    --sl-text-2xl: ${text("h3").fontSize};
    --sl-text-3xl: ${text("h2").fontSize};
    --sl-text-4xl: ${text("h1").fontSize};
    --sl-text-5xl: ${text("h1-wide").fontSize};
    --sl-text-6xl: ${text("h1-wide").fontSize};
    --sl-text-h6: ${text("h5").fontSize};
    ${sizes("")}
  }
  ${fonts("")}
  @media (min-width: ${values["docs.breakpoint.medium"]}) {
    :root { ${sizes("-wide")} }
    ${fonts("-wide")}
  }`
}

// Observe before Starlight's inline ThemeProvider runs. Mutation observers
// run at the microtask checkpoint before the browser paints.
const sync = `(() => {
  document.addEventListener("DOMContentLoaded", () => {
    // Keyboard users need to reach tables and code blocks when they scroll horizontally.
    // Expressive Code would make its own code blocks focusable, but it also gives each one
    // role="region" with no name, and several unnamed regions fail axe's landmark-unique.
    // Setting tabindex here first makes it skip that.
    const scrollers = new ResizeObserver(entries => {
      for (const { target } of entries) {
        if (target.scrollWidth > target.clientWidth) target.tabIndex = 0
        else target.removeAttribute("tabindex")
      }
    })
    for (const element of document.querySelectorAll(".sl-markdown-content :is(table, .expressive-code pre):not([tabindex])")) {
      scrollers.observe(element)
    }
    // Separate Starlight’s platform-specific shortcut in the search button’s accessible name.
    const button = document.querySelector("site-search button[data-open-modal]")
    if (!button) return
    const label = button.querySelector("span[aria-hidden]")
    const labelText = label?.textContent?.trim()
    const keyNodes = [...button.querySelectorAll("kbd > kbd")].filter(key => key.textContent?.trim())
    const keys = keyNodes.map(key => key.textContent.trim())
    if (labelText && keys.length) {
      button.setAttribute("aria-label", labelText + ", " + keys.join(" "))
      // Whitespace between flex children keeps layout unchanged while separating visible text for axe.
      label.after(" ")
      for (const key of keyNodes.slice(0, -1)) key.after(" ")
    }
  })
  const root = document.documentElement
  const colors = ${JSON.stringify({ light: light["docs.page.bg"], dark: dark["docs.page.bg"] })}
  const apply = () => {
    const mode = root.dataset.theme
    if (!mode) return
    root.dataset.mode = mode
    // Starlight puts head scripts before head meta tags, so the tag may not be parsed yet.
    const meta = document.querySelector('meta[name="theme-color"]')
    if (meta) meta.content = colors[mode]
  }
  new MutationObserver(apply).observe(root, { attributes: true, attributeFilter: ["data-theme"] })
  apply()
  document.addEventListener("DOMContentLoaded", apply)
})()`

export default {
  name: "starlight-theme",
  hooks: {
    "config:setup"({ config, updateConfig }) {
      updateConfig({
        expressiveCode,
        components: {
          ...config.components,
          PageTitle: "@afakt/starlight-theme/PageTitle.astro",
          Sidebar: "@afakt/starlight-theme/Sidebar.astro",
          TwoColumnContent: "@afakt/starlight-theme/TwoColumnContent.astro",
        },
        customCss: [...(config.customCss ?? []), "@afakt/starlight-theme/theme.css"],
        head: [
          ...(config.head ?? []),
          { tag: "meta", attrs: { name: "theme-color", content: light["docs.page.bg"] } },
          { tag: "script", content: sync },
          { tag: "style", content: typography(light) },
        ],
      })
    },
  },
}
