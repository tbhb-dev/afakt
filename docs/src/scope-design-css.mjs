// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The design system's style sheets style bare elements such as h1, p and a.
// Scope them to example frames, and to the portals the examples open, so
// they never restyle the docs pages.
const design = /\/(?:design\/packages|@afakt)\/(?:ui|views|fixtures)\//

// A leading body becomes the scope root, as a scoped selector never matches
// above it. A scoped selector never matches the root itself either, and a
// portal's root is the dialog or menu, so match it there as well.
function rescope(rule) {
  const selectors = rule.selectors.map((s) => s.replace(/:root\b/g, ":scope").replace(/^body(\.[\w-]+)?(?=\s|$)/, ":scope"))
  const roots = selectors.filter((s) => !s.includes(":scope")).map((s) => {
    const [, base, pseudo] = s.match(/^(.*?)((?:::[\w-]+(?:\([^)]*\))?)*)$/)
    return `:scope.afakt-portal:is(${base})${pseudo}`
  })
  rule.selectors = [...selectors, ...roots]
}

export default function scopeDesignCss() {
  return {
    postcssPlugin: "afakt-scope-design-css",
    Once(root, { AtRule }) {
      if (!design.test(root.source?.input.file ?? "")) return
      const scope = new AtRule({ name: "scope", params: "(.afakt-example, .afakt-portal)" })
      root.each((node) => {
        if (node.type === "atrule" && ["import", "charset", "layer", "font-face", "keyframes"].includes(node.name)) return
        if (node.type === "rule") rescope(node)
        else if (node.type === "atrule") node.walkRules(rescope)
        scope.append(node.clone())
        node.remove()
      })
      root.append(scope)
    },
  }
}
scopeDesignCss.postcss = true
