// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The design system's style sheets style bare elements such as h1, p and a.
// Scope them to example frames so they never restyle the docs pages.
const design = /\/(?:design\/packages|@afakt)\/(?:ui|views|fixtures)\//

export default function scopeDesignCss() {
  return {
    postcssPlugin: "afakt-scope-design-css",
    Once(root, { AtRule }) {
      if (!design.test(root.source?.input.file ?? "")) return
      const scope = new AtRule({ name: "scope", params: "(.afakt-example)" })
      root.each((node) => {
        if (node.type === "atrule" && ["import", "charset", "layer", "font-face", "keyframes"].includes(node.name)) return
        if (node.type === "rule") node.selectors = node.selectors.map((s) => s.replace(/:root\b/g, ":scope").replace(/^body(\.[\w-]+)?$/, ":scope"))
        scope.append(node.clone())
        node.remove()
      })
      root.append(scope)
    },
  }
}
scopeDesignCss.postcss = true
